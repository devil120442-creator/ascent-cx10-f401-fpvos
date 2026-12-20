//go:build !en

// cx10-install：CX10 fpvOS recovery 模式 SSH 一鍵安裝（r13）。
//
// 裝置現處 fpvOS recovery（USB 網路 192.168.3.1、SSH root/root 為
// fpvOS 公開預設、黑畫面正常）。本工具內嵌新版 backend
// （fpvos-update multicall binary，含 whole-flash fallback）與
// board-401 .fwu，流程：等裝置 → SSH → 身份/掛載檢查（正常運行中的 /persist 先 quiesce 卸載）→ 上傳 backend
// 到 /tmp 並核對 SHA-256 → backend preflight（唯讀，GPT/bank 判定）→
// 上傳 .fwu 並核對 SHA-256 → verify（解包驗證；install 內部也會再
// 驗一次）→ 顯示將寫入的 bank/offset 與風險 → 安全檢查全通過即直接
// install 並串流輸出（不再要求 YES/y 確認，使用者明確要求直接進行）
// → 成功後自動 reboot 並錄 UART boot log。
//
// 任一步失敗即停、不重試寫入。backend 本身的 GPT/bank/幾何/壞塊
// 檢查不放寬；本工具不繞過任何檢查。
package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

//go:embed embedded/backend
var embeddedBackend []byte

//go:embed embedded/firmware.fwu
var embeddedFirmware []byte

const (
	remoteBackend  = "/tmp/fpvos-update-restore"
	remoteFirmware = "/tmp/cx10-stock-restore.fwu"
	expectModel    = "Caddx Ascent Goggles F401 V2.0 (CX10)"
	// 二分期間裝置可能跑 lou DTB（model 不同）或我們 DTB，兩者皆為
	// 同一 CX10/board 401；GPT/bank/board_id 檢查不變。
	expectModelLou = "Caddx Goggles L (AR9311)"
)

// userappOffset 是 GPT 佈局的兩個 userapp bank 起始位址（唯讀顯示用；
// 實際寫入位址由 backend 依 GPT 判定，本工具不自行決定）。
var userappOffset = [2]uint32{0x11a0000, 0x26a0000}

// remoteClient 是 SSH 執行介面，測試以 mock 取代。
type remoteClient interface {
	// exec 執行指令（stdin 可為上傳內容），回傳合併輸出。
	exec(cmd string, stdin []byte) (string, error)
	// execStream 執行指令並把輸出即時串流到 w（install 用）。
	execStream(cmd string, w io.Writer) error
}

type sshRemote struct{ client *ssh.Client }

func (s sshRemote) exec(cmd string, stdin []byte) (string, error) {
	session, err := s.client.NewSession()
	if err != nil {
		return "", err
	}
	defer session.Close()
	var buf bytes.Buffer
	session.Stdout = &buf
	session.Stderr = &buf
	if stdin != nil {
		session.Stdin = bytes.NewReader(stdin)
	}
	done := make(chan error, 1)
	go func() { done <- session.Run(cmd) }()
	select {
	case err := <-done:
		return buf.String(), err
	case <-time.After(10 * time.Minute):
		session.Close()
		return buf.String(), fmt.Errorf("指令逾時（10 分鐘）：%s", cmd)
	}
}

func (s sshRemote) execStream(cmd string, w io.Writer) error {
	session, err := s.client.NewSession()
	if err != nil {
		return err
	}
	defer session.Close()
	session.Stdout = w
	session.Stderr = w
	done := make(chan error, 1)
	go func() { done <- session.Run(cmd) }()
	select {
	case err := <-done:
		return err
	case <-time.After(30 * time.Minute):
		session.Close()
		return fmt.Errorf("install 逾時（30 分鐘）；不要斷電，先記錄畫面並回報")
	}
}

// SSH/USB 輸出截斷在實機是常態（model 空白、QUIESCE_OK 遺失、
// mounts 缺 root 行皆曾發生）。對策：所有關鍵查詢以 sentinel 結尾
// 標記（含 exit code）驗證完整性，截斷就重讀，絕不把截斷誤判為
// 內容不符。重讀僅限唯讀查詢與狀態驗證；寫入步驟不重跑，改以
// 裝置端結果檔確認。
const sentinel = "__CX10_END_RC="

var (
	queryAttempts = 5
	queryInterval = 600 * time.Millisecond
)

// wrapSentinel 把指令包成結束時印 sentinel+exit code。注意 cmd
// 不可含 exit（會跳過 sentinel），呼叫端需改寫成回傳碼形式。
func wrapSentinel(cmd string) string {
	return "{ " + cmd + "; }; echo " + sentinel + "$?"
}

// parseSentinel 從輸出尾端找 sentinel，回傳其前內容與 exit code。
func parseSentinel(out string) (body string, rc int, ok bool) {
	i := strings.LastIndex(out, sentinel)
	if i < 0 {
		return out, 0, false
	}
	rest := strings.TrimSpace(out[i+len(sentinel):])
	// sentinel 後應只有 exit code 數字；多出內容視為不完整。
	n, err := strconv.Atoi(rest)
	if err != nil {
		return out, 0, false
	}
	return out[:i], n, true
}

// execQuery 執行唯讀查詢並驗證完整性：sentinel 缺失（截斷）或
// rc==0 但 validate 不過（內容截斷）就重讀，最多 queryAttempts 次。
// sentinel 存在時 rc 為權威：rc!=0 是真失敗，不重讀、交呼叫端判定。
func execQuery(c remoteClient, out io.Writer, label, cmd string,
	validate func(body string) bool) (string, int, error) {
	var lastBody string
	var lastErr error
	for attempt := 1; attempt <= queryAttempts; attempt++ {
		got, err := c.exec(wrapSentinel(cmd), nil)
		body, rc, ok := parseSentinel(got)
		lastBody, lastErr = body, err
		if ok {
			if rc != 0 {
				return body, rc, nil
			}
			if validate == nil || validate(body) {
				if attempt > 1 {
					fmt.Fprintf(out, "%s：第 %d 次讀取完整。\n", label, attempt)
				}
				return body, rc, nil
			}
		}
		if attempt < queryAttempts {
			fmt.Fprintf(out, "%s：第 %d 次輸出不完整（截斷？err=%v），重讀...\n",
				label, attempt, err)
			time.Sleep(queryInterval)
		}
	}
	return lastBody, 0, fmt.Errorf("%s 連續 %d 次輸出不完整（最後 err=%v，輸出：%q），停止（未寫入）",
		label, queryAttempts, lastErr, strings.TrimSpace(lastBody))
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// checkEmbedded 核對內嵌檔與 build.sh 產生的 pin 常數（embedded_hashes.go）。
func checkEmbedded() error {
	if got := sha256Hex(embeddedBackend); got != wantBackendSHA256 {
		return fmt.Errorf("內嵌 backend SHA-256 不符：%s != %s", got, wantBackendSHA256)
	}
	if got := sha256Hex(embeddedFirmware); got != wantFirmwareSHA256 {
		return fmt.Errorf("內嵌 .fwu SHA-256 不符：%s != %s", got, wantFirmwareSHA256)
	}
	if len(embeddedFirmware) < 512 || string(embeddedFirmware[:8]) != "FPVOSUP1" {
		return fmt.Errorf("內嵌 .fwu header 不是 FPVOSUP1")
	}
	le32 := func(off int) uint32 {
		return uint32(embeddedFirmware[off]) | uint32(embeddedFirmware[off+1])<<8 |
			uint32(embeddedFirmware[off+2])<<16 | uint32(embeddedFirmware[off+3])<<24
	}
	if le32(12) != 401 {
		return fmt.Errorf("內嵌 .fwu board_id=%d，不是 401", le32(12))
	}
	if le32(88) != 1 || le32(20) != 2 {
		return fmt.Errorf("內嵌 .fwu kind=%d count=%d，不是 1/2（原廠 restore 包）", le32(88), le32(20))
	}
	return nil
}

var preflightRe = regexp.MustCompile(`stock=userapp([01]) fpvOS=userapp([01])`)

// parsePreflight 解析 backend preflight 輸出，回傳 stock/fpvOS bank。
func parsePreflight(out string) (stock, fpvos int, err error) {
	m := preflightRe.FindStringSubmatch(out)
	if m == nil {
		return 0, 0, fmt.Errorf("preflight 輸出無法解析 bank：%q", strings.TrimSpace(out))
	}
	stock = int(m[1][0] - '0')
	fpvos = int(m[2][0] - '0')
	if stock == fpvos {
		return 0, 0, fmt.Errorf("preflight bank 異常：stock 與 fpvOS 同為 userapp%d", stock)
	}
	return stock, fpvos, nil
}

var virtualFS = map[string]bool{
	"rootfs": true, "tmpfs": true, "devtmpfs": true, "proc": true,
	"sysfs": true, "devpts": true, "configfs": true, "debugfs": true,
	"pstore": true,
}

// quiescibleMount 判斷掛載是否為正常 fpvOS 運行時預期存在、且可由
// update-helper clean 同款停服務流程安全卸載者：/persist（fpv_data
// UBIFS，S46kestrel-state）、/opt/kestrel（kestrel runtime squashfs）、
// /mnt/sd（S45ar9311-sd）。backend 寫入範圍（userapp bank/kernel/dtb）
// 不含 fpv_data，但 backend 的 writable_ubi_detached 仍要求 fpv_data
// UBI 分離才肯 preflight/install，所以不能只放寬檢查，必須真的卸載。
func quiescibleMount(dev, point, fstype string) bool {
	switch {
	case point == "/persist" && fstype == "ubifs" && strings.HasPrefix(dev, "/dev/ubi"):
		return true
	case point == "/opt/kestrel" && fstype == "squashfs":
		return true
	case point == "/mnt/sd" && (fstype == "vfat" || fstype == "exfat" || fstype == "ext4"):
		return true
	}
	return false
}

// envState 是裝置執行環境分類。
type envState int

const (
	envRAM     envState = iota // recovery RAM root，可直接安裝
	envRunning                 // 已安裝 fpvOS 正常運行，須先進 recovery
)

// runningMount 判斷掛載是否為已安裝 fpvOS 正常運行時的預期掛載：
// overlay root（lower=/rom squashfs、upper=/overlay tmpfs）或 squashfs
// root。原地寫入正在運行的 root bank 不安全（backend 的
// writable_ubi_detached 也會因 root/persist UBI 附著拒絕），必須走
// update-helper clean → reboot → recovery RAM 環境。
func runningMount(dev, point, fstype string) bool {
	switch {
	case point == "/" && fstype == "overlay":
		return true
	case point == "/" && fstype == "squashfs" &&
		(strings.HasPrefix(dev, "/dev/ubiblock") || strings.HasPrefix(dev, "/dev/loop")):
		return true
	case point == "/rom" && fstype == "squashfs":
		return true
	}
	return false
}

// classifyMounts 分類 /proc/mounts：回傳環境與是否需要 quiesce。
// 未知持久掛載直接拒絕（不動任何服務）。
func classifyMounts(mounts string) (state envState, needQuiesce bool, err error) {
	rootRAM, running := false, false
	for _, line := range strings.Split(mounts, "\n") {
		f := strings.Fields(line)
		if len(f) < 3 {
			continue
		}
		if f[1] == "/" && (f[2] == "rootfs" || f[2] == "tmpfs") {
			rootRAM = true
		}
		if virtualFS[f[2]] {
			continue
		}
		if quiescibleMount(f[0], f[1], f[2]) {
			needQuiesce = true
			continue
		}
		if runningMount(f[0], f[1], f[2]) {
			running = true
			continue
		}
		return envRAM, false, fmt.Errorf("未知持久儲存掛載中：%s on %s (%s)；拒絕安裝", f[0], f[1], f[2])
	}
	if running {
		return envRunning, needQuiesce, nil
	}
	if !rootRAM {
		return envRAM, false, fmt.Errorf("根檔案系統不是 rootfs/tmpfs，也不是已安裝 fpvOS 的 overlay/squashfs root；拒絕安裝")
	}
	return envRAM, needQuiesce, nil
}

func rootMountLine(mounts string) string {
	for _, line := range strings.Split(mounts, "\n") {
		if f := strings.Fields(line); len(f) >= 3 && f[1] == "/" {
			return line
		}
	}
	return ""
}

// readMounts 讀 /proc/mounts（sentinel＋root 行完整性驗證、截斷重讀）。
// verbose 時把實際掛載內容與 root 行印入 log 供判讀。
func readMounts(c remoteClient, out io.Writer, verbose bool) (string, error) {
	mounts, rc, err := execQuery(c, out, "讀 /proc/mounts", "cat /proc/mounts",
		func(body string) bool { return rootMountLine(body) != "" })
	if err != nil {
		return "", err
	}
	if rc != 0 {
		return "", fmt.Errorf("讀 /proc/mounts 失敗 rc=%d（輸出：%q），停止（未寫入）",
			rc, strings.TrimSpace(mounts))
	}
	if verbose {
		fmt.Fprintf(out, "/proc/mounts：\n%sroot 掛載行：%s\n", mounts, rootMountLine(mounts))
	}
	return mounts, nil
}

// mountPresent 以狀態查詢確認某掛載點是否仍掛載（截斷重讀）。
func mountPresent(c remoteClient, out io.Writer, point string) (bool, error) {
	mounts, err := readMounts(c, out, false)
	if err != nil {
		return false, err
	}
	for _, line := range strings.Split(mounts, "\n") {
		if f := strings.Fields(line); len(f) >= 3 && f[1] == point {
			return true, nil
		}
	}
	return false, nil
}

const ubiListCmd = `for u in /sys/class/ubi/ubi[0-9]*; do [ -f "$u/mtd_num" ] || continue; ` +
	`m=$(cat "$u/mtd_num"); echo "${u##*/} $(cat /sys/class/mtd/mtd$m/name 2>/dev/null)"; done`

// fpvDataUBIAttached 查 /sys/class/ubi 是否仍有 fpv_data 分割的 UBI 附著。
func fpvDataUBIAttached(c remoteClient, out io.Writer) (bool, error) {
	body, rc, err := execQuery(c, out, "查 UBI 附著狀態", ubiListCmd, nil)
	if err != nil {
		return false, err
	}
	if rc != 0 {
		return false, fmt.Errorf("查 UBI 附著狀態失敗 rc=%d（輸出：%q）", rc, strings.TrimSpace(body))
	}
	for _, line := range strings.Split(body, "\n") {
		if f := strings.Fields(line); len(f) >= 2 && f[1] == "fpv_data" {
			return true, nil
		}
	}
	return false, nil
}

// checkMounts 複刻 update-helper 的 check_mounts（非 stock 路徑）：
// quiesce 後只允許 RAM/虛擬檔案系統，持久儲存仍掛載就拒絕。
func checkMounts(mounts string) error {
	rootOK := false
	for _, line := range strings.Split(mounts, "\n") {
		f := strings.Fields(line)
		if len(f) < 3 {
			continue
		}
		if f[1] == "/" && (f[2] == "rootfs" || f[2] == "tmpfs") {
			rootOK = true
		}
		if !virtualFS[f[2]] {
			return fmt.Errorf("持久儲存掛載中：%s on %s (%s)；拒絕安裝", f[0], f[1], f[2])
		}
	}
	if !rootOK {
		return fmt.Errorf("根檔案系統不是 rootfs/tmpfs（不在 fpvOS RAM 環境？）；拒絕安裝")
	}
	return nil
}

// quiesce 鏡像 update-helper clean 的停服務順序，但拆成逐步執行、
// 每步以狀態驗證為準（掛載消失、UBI 分離），不依賴指令輸出文字：
// 實機曾發生腳本 exit 0 但 QUIESCE_OK 被 SSH 截斷而誤判失敗。
// 步驟指令輸出截斷但狀態正確即通過；狀態不對才失敗，log 印出
// 該步指令、exit code 與原始輸出。S46 只分離自己 attach 的 UBI；
// 若 fpv_data UBI 是 recovery 先 attach 的，/persist 卸載後補
// ubidetach（僅 fpv_data），滿足 backend 的 UBI 分離要求。
type quiesceStep struct {
	name   string
	cmd    string
	verify func(c remoteClient, out io.Writer) (bool, string, error) // ok, 說明, err
}

func mountGone(point string) func(remoteClient, io.Writer) (bool, string, error) {
	return func(c remoteClient, out io.Writer) (bool, string, error) {
		present, err := mountPresent(c, out, point)
		if err != nil {
			return false, "", err
		}
		if present {
			return false, point + " 仍掛載", nil
		}
		return true, point + " 已卸載", nil
	}
}

var quiesceSteps = []quiesceStep{
	{"停 kestrel（S60）",
		"[ ! -x /etc/init.d/S60kestrel-gnd ] || /etc/init.d/S60kestrel-gnd stop",
		// 行程檢查僅供 log 參考（名稱不確定不擋流程）；真正的閘門是
		// 後續 /opt/kestrel 與 /persist 卸載狀態。
		func(c remoteClient, out io.Writer) (bool, string, error) {
			body, _, err := execQuery(c, out, "查 kestrel 行程", "ps", nil)
			if err != nil {
				return true, "行程查詢不完整（略過，靠掛載狀態判定）", nil
			}
			for _, line := range strings.Split(body, "\n") {
				if strings.Contains(strings.ToLower(line), "kestrel") {
					return true, "仍見 kestrel 行程（警告，靠掛載狀態判定）：" + strings.TrimSpace(line), nil
				}
			}
			return true, "無 kestrel 行程", nil
		}},
	{"卸載 /opt/kestrel",
		`if awk '$2 == "/opt/kestrel" { f=1 } END { exit !f }' /proc/mounts; then umount /opt/kestrel; fi`,
		mountGone("/opt/kestrel")},
	{"停 S46kestrel-state（卸 /persist）",
		// 實機 r118：S46 stop exit 0 但 /persist 仍掛載（疊加掛載只卸
		// 一層或 umount 失敗未傳播）。sync 後迴圈卸載至消失（最多 5
		// 次），每次印佔用者診斷（fd/cwd/exe 指向 /persist 者）進 log，
		// 最終以掛載消失為準，不信任 exit code。
		`sync; [ ! -x /etc/init.d/S46kestrel-state ] || /etc/init.d/S46kestrel-state stop; ` +
			`i=0; while awk '$2 == "/persist" { f=1 } END { exit !f }' /proc/mounts && [ $i -lt 5 ]; do ` +
			`i=$((i+1)); echo "persist still mounted, unmount retry $i"; ` +
			`for d in /proc/[0-9]*; do for l in $d/fd/* $d/cwd $d/exe; do ` +
			`t=$(readlink "$l" 2>/dev/null); case "$t" in /persist|/persist/*) ` +
			`echo "holder $d $l -> $t $(cat $d/comm 2>/dev/null)";; esac; done; done; ` +
			`sync; umount /persist || sleep 1; done; ` +
			`awk '$2 == "/persist" { f=1 } END { exit f }' /proc/mounts`,
		mountGone("/persist")},
	{"sync", "sync", nil},
	{"停 SD（S45ar9311-sd）",
		"[ ! -x /etc/init.d/S45ar9311-sd ] || /etc/init.d/S45ar9311-sd stop",
		mountGone("/mnt/sd")},
	{"分離 fpv_data UBI",
		`for u in /sys/class/ubi/ubi[0-9]*; do [ -f "$u/mtd_num" ] || continue; ` +
			`m=$(cat "$u/mtd_num"); [ "$(cat /sys/class/mtd/mtd$m/name 2>/dev/null)" = fpv_data ] || continue; ` +
			`echo "ubidetach ${u##*/} (fpv_data)"; ubidetach -d "${u##*ubi}" /dev/ubi_ctrl; done`,
		func(c remoteClient, out io.Writer) (bool, string, error) {
			attached, err := fpvDataUBIAttached(c, out)
			if err != nil {
				return false, "", err
			}
			if attached {
				return false, "fpv_data UBI 仍附著", nil
			}
			return true, "fpv_data UBI 已分離", nil
		}},
	{"sync", "sync", nil},
}

func runQuiesce(c remoteClient, out io.Writer) error {
	for _, st := range quiesceSteps {
		got, err := c.exec(wrapSentinel(st.cmd), nil)
		body, rc, ok := parseSentinel(got)
		if strings.TrimSpace(body) != "" {
			fmt.Fprintf(out, "[%s] 輸出：%s", st.name, body)
			if !strings.HasSuffix(body, "\n") {
				fmt.Fprintln(out)
			}
		}
		if st.verify != nil {
			vok, note, verr := st.verify(c, out)
			if verr != nil || !vok {
				return fmt.Errorf("quiesce 步驟「%s」狀態驗證失敗：%s（verify err=%v）；"+
					"指令：%s；exit code：%s；原始輸出：%q；重開機可恢復正常運行",
					st.name, note, verr, st.cmd, rcText(rc, ok), strings.TrimSpace(got))
			}
			fmt.Fprintf(out, "[%s] 狀態確認：%s\n", st.name, note)
			continue
		}
		// 無狀態可驗的步驟（sync）：sync 本身無輸出，sentinel 被 SSH
		// 截斷是常態（r13 實機四次誤擋，err 皆為 nil）。SSH session
		// 正常結束（err==nil）即遠端 exit 0，是權威成功訊號，不因
		// sentinel 遺失誤判；只有 err!=nil 才重跑（冪等，最多 5 次）。
		for tries := 1; !ok && err != nil && tries < 5; tries++ {
			fmt.Fprintf(out, "[%s] 輸出截斷且 session 異常（err=%v），重跑（冪等）...\n", st.name, err)
			time.Sleep(queryInterval)
			got, err = c.exec(wrapSentinel(st.cmd), nil)
			body, rc, ok = parseSentinel(got)
			_ = body
		}
		if !ok && err == nil {
			fmt.Fprintf(out, "[%s] 輸出截斷（無 sentinel）但 SSH session 正常結束（exit 0），sync 無輸出，視為完成。\n", st.name)
			continue
		}
		if !ok || rc != 0 {
			return fmt.Errorf("quiesce 步驟「%s」失敗：指令：%s；exit code：%s；err=%v；原始輸出：%q；重開機可恢復正常運行",
				st.name, st.cmd, rcText(rc, ok), err, strings.TrimSpace(got))
		}
	}
	return nil
}

func rcText(rc int, ok bool) string {
	if !ok {
		return "未知（輸出截斷）"
	}
	return strconv.Itoa(rc)
}

// upload 上傳檔案到裝置 /tmp 並核對裝置端 SHA-256。
func upload(c remoteClient, out io.Writer, name string, data []byte, remote string) error {
	fmt.Fprintf(out, "上傳 %s（%d bytes，SHA-256 %s）到 %s ...\n",
		name, len(data), sha256Hex(data), remote)
	if _, err := c.exec("cat > "+remote, data); err != nil {
		return fmt.Errorf("上傳 %s 失敗：%v", name, err)
	}
	got, rc, err := execQuery(c, out, "裝置端 sha256sum "+name,
		"chmod 755 "+remote+" && sha256sum "+remote,
		func(body string) bool {
			f := strings.Fields(body)
			return len(f) > 0 && len(f[0]) == 64
		})
	if err != nil {
		return err
	}
	if rc != 0 {
		return fmt.Errorf("裝置端 sha256sum %s 失敗 rc=%d（輸出：%s）", name, rc, strings.TrimSpace(got))
	}
	fields := strings.Fields(got)
	if len(fields) == 0 || fields[0] != sha256Hex(data) {
		return fmt.Errorf("裝置端 %s SHA-256 不符：%q", name, strings.TrimSpace(got))
	}
	fmt.Fprintf(out, "%s 裝置端 SHA-256 核對通過。\n", name)
	return nil
}

// readResultFile 讀裝置端結果檔（單一整數 exit code），截斷重讀。
func readResultFile(c remoteClient, out io.Writer, path string) (int, error) {
	body, rc, err := execQuery(c, out, "讀結果檔 "+path, "cat "+path,
		func(b string) bool {
			_, e := strconv.Atoi(strings.TrimSpace(b))
			return e == nil
		})
	if err != nil {
		return 0, err
	}
	if rc != 0 {
		return 0, fmt.Errorf("讀 %s 失敗 rc=%d", path, rc)
	}
	return strconv.Atoi(strings.TrimSpace(body))
}

var (
	verifyPollAttempts = 60
	verifyPollInterval = 2 * time.Second
)

// runVerify 背景執行 backend verify，結果寫裝置端檔案再小查詢讀回。
// 2026-12-20 實機：verify 前景執行連續 5 次 SSH 輸出全空白（含
// sentinel，err=nil）安全停止；verify 本身成功印 integrity、失敗印
// stderr，都不該空白，判讀為長指令輸出整段遺失。比照 clean/install
// 結果檔模式：先小查詢清舊結果（防 stale 誤判），nohup 背景跑、
// stdout/stderr/rc/解包清單全進檔案，輪詢讀回；啟動指令輸出遺失
// 不影響判定，rc 檔存在才是完成證據。不跳 verify：rc!=0、缺
// integrity 字串或逾時都停止、不寫入，並印 df/dmesg 診斷。
func runVerify(c remoteClient, out io.Writer) error {
	diag, _, derr := execQuery(c, out, "verify 前診斷",
		"df -k /tmp; ls -l "+remoteBackend+" "+remoteFirmware+"; head -3 /proc/meminfo",
		func(body string) bool { return strings.Contains(body, "/tmp") })
	if derr == nil {
		fmt.Fprintf(out, "verify 前診斷：\n%s", diag)
	} else {
		fmt.Fprintf(out, "verify 前診斷讀取失敗（不擋 verify 本身）：%v\n", derr)
	}
	clean, crc, err := execQuery(c, out, "清 verify 舊結果",
		"rm -f /tmp/cx10-verify.rc /tmp/cx10-verify.out; echo VERIFY_CLEANED",
		func(body string) bool { return strings.Contains(body, "VERIFY_CLEANED") })
	if err != nil || crc != 0 || !strings.Contains(clean, "VERIFY_CLEANED") {
		return fmt.Errorf("清 verify 舊結果失敗 rc=%d err=%v 輸出：%q，停止（未寫入）",
			crc, err, strings.TrimSpace(clean))
	}
	startCmd := "nohup sh -c 'd=$(mktemp -d /tmp/cx10-verify.XXXXXX); " +
		"if [ -n \"$d\" ]; then chmod 700 \"$d\"; " +
		remoteBackend + " verify " + remoteFirmware + " \"$d\"; rc=$?; " +
		"echo \"verify rc=$rc\"; ls -l \"$d\"; rm -rf \"$d\"; " +
		"else rc=127; echo \"mktemp failed\"; fi; " +
		"echo $rc > /tmp/cx10-verify.rc' " +
		"> /tmp/cx10-verify.out 2>&1 < /dev/null & echo VERIFY_STARTED"
	startOut, startErr := c.exec(wrapSentinel(startCmd), nil)
	fmt.Fprintf(out, "verify 背景啟動輸出：%q err=%v（輸出遺失不影響判定，以結果檔為準）\n",
		strings.TrimSpace(startOut), startErr)
	pollCmd := "if [ -f /tmp/cx10-verify.rc ]; then echo VERIFY_DONE; " +
		"cat /tmp/cx10-verify.rc; cat /tmp/cx10-verify.out; " +
		"else echo VERIFY_RUNNING; fi"
	for i := 1; i <= verifyPollAttempts; i++ {
		body, prc, perr := execQuery(c, out, "verify 結果", pollCmd,
			func(b string) bool {
				return strings.Contains(b, "VERIFY_DONE") ||
					strings.Contains(b, "VERIFY_RUNNING")
			})
		if perr == nil && prc == 0 && strings.Contains(body, "VERIFY_DONE") {
			rest := body[strings.Index(body, "VERIFY_DONE")+len("VERIFY_DONE"):]
			lines := strings.SplitN(strings.TrimLeft(rest, "\r\n"), "\n", 2)
			vrc, aerr := strconv.Atoi(strings.TrimSpace(lines[0]))
			vout := ""
			if len(lines) > 1 {
				vout = lines[1]
			}
			fmt.Fprintf(out, "verify 裝置端輸出：\n%s", vout)
			if aerr != nil {
				return fmt.Errorf("verify rc 無法解析 %q，停止（未寫入）", lines[0])
			}
			if vrc != 0 || !strings.Contains(vout, "integrity verified") {
				d, _, _ := execQuery(c, out, "verify 失敗診斷",
					"df -k /tmp; ls -l /tmp/cx10-verify.out /tmp/cx10-verify.rc; dmesg | tail -20",
					nil)
				fmt.Fprintf(out, "verify 失敗診斷：\n%s", d)
				return fmt.Errorf("verify 失敗 rc=%d（輸出見上），停止（未寫入任何資料）", vrc)
			}
			return nil
		}
		if i < verifyPollAttempts {
			time.Sleep(verifyPollInterval)
		}
	}
	d, _, _ := execQuery(c, out, "verify 逾時診斷",
		"ls -l /tmp/cx10-verify.out /tmp/cx10-verify.rc 2>&1; cat /tmp/cx10-verify.out 2>&1; ps | grep -i verify",
		nil)
	fmt.Fprintf(out, "verify 逾時診斷：\n%s", d)
	return fmt.Errorf("verify 逾時（%d 次輪詢無結果檔），停止（未寫入）；重開機可恢復正常運行",
		verifyPollAttempts)
}

// installFlow 是完整安裝流程；out 同時顯示與存 log。不讀使用者輸入：
// 安全檢查（身份/掛載/hash/preflight/verify）全通過即直接寫入，
// 任一檢查失敗即停、不寫入。
// preflightOnly=true 時在 verify 後停下（不寫入），供先行檢查。
// 回傳 needRecovery=true 表示裝置是正常運行中的已安裝 fpvOS，已觸發
// clean 並 reboot，呼叫端應等 SSH 回到 recovery 後再跑一次本流程。
func installFlow(c remoteClient, out io.Writer, preflightOnly bool) (bool, error) {
	step := func(format string, args ...any) {
		fmt.Fprintf(out, "\n== "+format+"\n", args...)
	}

	step("身份檢查（唯讀）")
	model, rc, err := execQuery(c, out, "讀 model", "cat /proc/device-tree/model",
		func(body string) bool { return strings.TrimRight(body, "\x00\n\r ") != "" })
	if err != nil {
		return false, err
	}
	if rc != 0 {
		return false, fmt.Errorf("讀 model 失敗 rc=%d（輸出：%q）", rc, strings.TrimSpace(model))
	}
	model = strings.TrimRight(model, "\x00\n\r ")
	fmt.Fprintf(out, "model: %s\n", model)
	if model != expectModel && model != expectModelLou {
		return false, fmt.Errorf("model 不符（預期 %q 或 %q）；不是 CX10 fpvOS，停止", expectModel, expectModelLou)
	}
	if mtd, _, err := execQuery(c, out, "讀 /proc/mtd", "cat /proc/mtd",
		func(body string) bool { return strings.Contains(body, "mtd0:") }); err == nil {
		fmt.Fprintf(out, "/proc/mtd:\n%s", mtd)
	}
	mounts, err := readMounts(c, out, true)
	if err != nil {
		return false, err
	}
	state, needQuiesce, err := classifyMounts(mounts)
	if err != nil {
		return false, err
	}
	if state == envRunning {
		// 已安裝 fpvOS 正常運行：root 就在將被寫入的 bank 上，原地更新
		// 不安全，backend 也會因 UBI 附著拒絕。走 fpvOS 既有更新路徑：
		// update-helper clean 停服務、寫控制區 clean 旗標（exit 10），
		// reboot 後 init 消費旗標進 recovery RAM 環境，再安裝。
		step("偵測到已安裝 fpvOS 正常運行")
		mark, mrc, err := execQuery(c, out, "running 標記檢查",
			"test -f /etc/fpvos-nand-boot && test ! -e /run/fpvos-clean-boot && "+
				"test -x /usr/libexec/fpvos-update-backend && echo RUNNING_OK",
			func(body string) bool { return strings.Contains(body, "RUNNING_OK") })
		if err != nil || mrc != 0 || !strings.Contains(mark, "RUNNING_OK") {
			return false, fmt.Errorf("running 標記檢查失敗（/etc/fpvos-nand-boot、update-helper），停止（未寫入）：err=%v rc=%d %q",
				err, mrc, strings.TrimSpace(mark))
		}
		if preflightOnly {
			return false, fmt.Errorf("-preflight-only：裝置在正常運行模式，更新須先進 recovery；未做任何變更")
		}
		fmt.Fprintln(out, "更新不能在運行中的系統上原地寫入。將依 fpvOS 既有機制："+
			"停 kestrel 等服務、sync 設定、寫入 clean 旗標後重開機進 recovery RAM 環境，"+
			"工具會自動等 SSH 回來再繼續；安全檢查全通過後直接寫入，不再要求確認。"+
			"中途失敗時重開機即恢復正常運行（clean 旗標只影響下一次開機）。")
		// clean 是狀態變更不重跑；結果寫裝置端結果檔，輸出截斷時查檔確認。
		cout, _ := c.exec("/usr/libexec/fpvos-update-backend clean > /tmp/cx10-clean.out 2>&1; "+
			"echo $? > /tmp/cx10-clean.rc; cat /tmp/cx10-clean.out", nil)
		fmt.Fprint(out, cout)
		crc, err := readResultFile(c, out, "/tmp/cx10-clean.rc")
		if err != nil || crc != 10 {
			return false, fmt.Errorf("update-helper clean 未確認回傳預期的 10（rc=%d err=%v），停止（未寫入韌體）；重開機可恢復正常運行", crc, err)
		}
		fmt.Fprintln(out, "clean 旗標已寫入，reboot 進 recovery（SSH 將中斷，屬正常）...")
		_, _ = c.exec("sync; /sbin/reboot || reboot", nil)
		return true, nil
	}
	if needQuiesce {
		step("停服務並卸載持久儲存（quiesce，未寫入 NAND）")
		fmt.Fprintln(out, "偵測到正常運行中的 /persist 等掛載。安裝寫入範圍不含 fpv_data，"+
			"但 backend 要求 UBI 分離；依 update-helper clean 順序停 kestrel、sync、"+
			"卸載 /persist 並分離 UBI。設定已 sync，不會遺失；取消安裝後重開機即恢復。")
		if err := runQuiesce(c, out); err != nil {
			return false, fmt.Errorf("quiesce 失敗，停止（未寫入任何資料）：%v", err)
		}
		mounts, err = readMounts(c, out, true)
		if err != nil {
			return false, err
		}
	}
	if err := checkMounts(mounts); err != nil {
		return false, err
	}
	fmt.Fprintln(out, "掛載檢查通過（僅 RAM/虛擬檔案系統）。")

	step("上傳新版 backend")
	if err := upload(c, out, "backend", embeddedBackend, remoteBackend); err != nil {
		return false, err
	}

	step("backend preflight（唯讀：GPT/bank/幾何判定，不寫入）")
	pre, prc, err := execQuery(c, out, "backend preflight", remoteBackend+" nand preflight",
		func(body string) bool { _, _, e := parsePreflight(body); return e == nil })
	fmt.Fprint(out, pre)
	if err != nil {
		return false, err
	}
	if prc != 0 {
		return false, fmt.Errorf("preflight 失敗 rc=%d，停止（未寫入任何資料）", prc)
	}
	stock, fpvos, err := parsePreflight(pre)
	if err != nil {
		return false, err
	}
	fmt.Fprintf(out, "判定：stock=userapp%d（原廠 rootfs 保留不寫），fpvOS 在 userapp%d（不寫）。\n",
		stock, fpvos)

	step("上傳韌體 .fwu")
	if err := upload(c, out, "firmware.fwu", embeddedFirmware, remoteFirmware); err != nil {
		return false, err
	}

	step("verify（解包驗證 header/payload hash；install 內部會再驗一次）")
	if err := runVerify(c, out); err != nil {
		return false, err
	}
	fmt.Fprintln(out, "verify 通過。")

	if preflightOnly {
		fmt.Fprintln(out, "\n-preflight-only：到此停下，未寫入任何資料。")
		return false, nil
	}

	step("寫入計畫與風險（安全檢查全通過，直接寫入）")
	fmt.Fprintf(out, `將寫入原廠 18.21.17（backend restore 模式，寫前逐區壞塊檢查、RAM 備份、寫後比對）：
  - dtb          → @0x1140000（384 KiB，原廠 dtb）
  - kernel       → @0xb40000（6 MiB，原廠 OTRA kernel）
不寫：boot chain、GPT、stock userapp%d @0x%x（原廠 rootfs）、fpvOS userapp%d、vendor-data。
重開機後預期進入原廠系統；fpvOS bank 保留，日後可再刷 fpvOS。
風險：回原廠路徑未實機驗證；寫入中斷電可能損壞 kernel/dtb（stock rootfs 不受影響，
但裝置可能無法開機，需 USB RAM recovery 救援）。注意：
  1. 穩定外接供電（不要只靠電池），USB 線不要碰動
  2. 寫入中勿斷電、勿拔線、勿關閉本視窗
  3. 回原廠後配對/設定可能需重新配對；可再跑官方 SD 更新確認完整性
`, stock, userappOffset[stock], fpvos)
	fmt.Fprintln(out, "安全檢查全通過，開始寫入（不再要求確認）。")

	step("install（寫入中，勿斷電）")
	// 寫入只跑一次；結果寫裝置端結果檔，串流輸出截斷或連線異常時
	// 查檔確認成功與否，絕不因輸出問題重跑寫入。
	streamErr := c.execStream("{ "+remoteBackend+" nand install "+remoteFirmware+
		"; echo $? > /tmp/cx10-install.rc; } 2>&1 | tee /tmp/cx10-install.out", out)
	irc, err := readResultFile(c, out, "/tmp/cx10-install.rc")
	if err != nil {
		return false, fmt.Errorf("install 結果無法確認（串流 err=%v，查結果檔 err=%v）。\n"+
			"不要斷電、不要重跑本工具、不要重開機；保留本 log 回報，"+
			"先以 cx10-diag 唯讀確認裝置狀態", streamErr, err)
	}
	if irc != 0 {
		return false, fmt.Errorf("install 失敗 rc=%d（串流 err=%v）\n不要斷電、不要重跑本工具；保留本 log 與畫面回報。"+
			"backend 寫入失敗時會嘗試以 RAM 備份還原受影響區域", irc, streamErr)
	}
	if streamErr != nil {
		fmt.Fprintf(out, "（串流輸出異常 %v，但裝置端結果檔確認 install 成功）\n", streamErr)
	}
	fmt.Fprintln(out, "install 成功（裝置端結果檔確認）。")

	// 寫完自動 reboot（不再詢問 y）：reboot 前先開 UART，reboot 後
	// 自動錄 boot log（開不了只警告、不擋流程）。
	rebootWithBootLog(out, func() {
		fmt.Fprintln(out, "自動 reboot 中（SSH 連線將中斷，屬正常）...")
		// reboot 後連線中斷，錯誤可忽略。
		_, _ = c.exec("sync; /sbin/reboot || reboot", nil)
	}, false)
	fmt.Fprintln(out, "重開機後預期進入原廠系統（等背光亮後 10-20 秒）；若無畫面，把 boot log 傳回判讀，不要反覆刷入。")
	return false, nil
}

func main() {
	host := flag.String("host", "192.168.3.1", "CX10 recovery IP")
	port := flag.Int("port", 22, "SSH port")
	user := flag.String("user", "root", "SSH user")
	pass := flag.String("pass", "root", "SSH password (fpvOS recovery default)")
	waitSec := flag.Int("wait", 120, "等待裝置可連的秒數")
	preflightOnly := flag.Bool("preflight-only", false, "只做身份/preflight/verify，不寫入")
	noPause := flag.Bool("no-pause", false, "結束不等待 Enter")
	flag.Parse()

	code := run(*host, *port, *user, *pass, time.Duration(*waitSec)*time.Second,
		*preflightOnly, os.Stdout)
	if !*noPause {
		fmt.Print("\n按 Enter 關閉視窗...")
		bufio.NewReader(os.Stdin).ReadString('\n')
	}
	os.Exit(code)
}

func run(host string, port int, user, pass string, wait time.Duration,
	preflightOnly bool, console io.Writer) int {
	fmt.Fprintln(console, "========================================")
	fmt.Fprintf(console, " CX10 回原廠 %s（%s）\n", variantTitle, releaseVersion)
	fmt.Fprintln(console, "========================================")
	if err := checkEmbedded(); err != nil {
		fmt.Fprintf(console, "內嵌檔案檢查失敗：%v\n", err)
		return 1
	}
	fmt.Fprintf(console, "內嵌 backend：%d bytes，SHA-256 %s\n", len(embeddedBackend), sha256Hex(embeddedBackend))
	fmt.Fprintf(console, "內嵌 .fwu：%d bytes，SHA-256 %s\n", len(embeddedFirmware), sha256Hex(embeddedFirmware))
	fmt.Fprintln(console, variantNote)
	fmt.Fprintln(console, "警告：穩定外接供電、原廠復原映像在手、寫入中勿斷電勿拔線。")
	fmt.Fprintln(console, "請確認 CX10 已開機（黑畫面是 recovery 正常狀態）、USB 已連接。")
	fmt.Fprintln(console, "流程：安全檢查（身份/掛載/hash/preflight/verify）全通過即直接寫入、自動 reboot 錄 boot log，不再要求 YES/y 確認；任一檢查失敗即停、不寫入。")

	addr := net.JoinHostPort(host, fmt.Sprint(port))
	logPath, logFile, err := openLog()
	var sink io.Writer = console
	if err == nil {
		defer logFile.Close()
		sink = io.MultiWriter(console, logFile)
		fmt.Fprintf(console, "log 存到：%s\n", logPath)
	} else {
		fmt.Fprintf(console, "無法建立 log 檔（只顯示）：%v\n", err)
	}
	// 最多兩輪：第一輪若是正常運行中的已安裝 fpvOS，clean+reboot 進
	// recovery 後第二輪安裝；第二輪仍非 RAM 環境就停止，不再重試。
	for attempt := 1; attempt <= 2; attempt++ {
		fmt.Fprintf(console, "等待 %s 可連（最多 %s）...\n", addr, wait)
		if err := waitTCP(addr, wait, console); err != nil {
			fmt.Fprintf(sink, "\n連不上 %s：%v\n排查：供電/USB、網路介面卡應取得 192.168.3.x、拔除其他 Ascent 裝置。\n", addr, err)
			return 1
		}
		client, fingerprint, err := dialSSH(addr, user, pass, sink)
		if err != nil {
			fmt.Fprintf(sink, "SSH 登入失敗：%v\n", err)
			return 1
		}
		fmt.Fprintf(console, "SSH 已登入 %s@%s（host key SHA256 指紋：%s）\n", user, addr, fingerprint)
		fmt.Fprintf(sink, "cx10-restore-stock %s host=%s user=%s hostkey=%s preflightOnly=%v attempt=%d\n",
			time.Now().Format(time.RFC3339), addr, user, fingerprint, preflightOnly, attempt)
		needRecovery, ferr := installFlow(sshRemote{client}, sink, preflightOnly)
		client.Close()
		if ferr != nil {
			fmt.Fprintf(sink, "\n停止：%v\n", ferr)
			return 1
		}
		if !needRecovery {
			fmt.Fprintln(sink, "\n完成。")
			return 0
		}
		if attempt == 2 {
			fmt.Fprintln(sink, "\n停止：reboot 後仍不在 recovery RAM 環境，不再重試；保留 log 回報，勿反覆刷入。")
			return 1
		}
		fmt.Fprintln(sink, "\n等待裝置重開機進 recovery...")
		time.Sleep(5 * time.Second)
	}
	return 1
}

func waitTCP(addr string, wait time.Duration, console io.Writer) error {
	deadline := time.Now().Add(wait)
	attempt := 0
	for {
		attempt++
		conn, err := net.DialTimeout("tcp", addr, 3*time.Second)
		if err == nil {
			conn.Close()
			return nil
		}
		if time.Now().After(deadline) {
			return err
		}
		if attempt%5 == 0 {
			fmt.Fprintf(console, "  還在等裝置（已等約 %ds）...\n", attempt*2)
		}
		time.Sleep(2 * time.Second)
	}
}

func dialSSH(addr, user, pass string, log io.Writer) (*ssh.Client, string, error) {
	fingerprint := ""
	config := &ssh.ClientConfig{
		User: user,
		Auth: []ssh.AuthMethod{ssh.Password(pass)},
		HostKeyCallback: func(hostname string, remote net.Addr, key ssh.PublicKey) error {
			// recovery 模式 host key 每次可能不同，不驗證但記錄指紋。
			fingerprint = ssh.FingerprintSHA256(key)
			return nil
		},
		Timeout: 10 * time.Second,
	}
	var client *ssh.Client
	var err error
	// waitTCP 探測連線剛關閉，給 dropbear 一點時間恢復再 handshake。
	time.Sleep(1 * time.Second)
	for attempt := 1; attempt <= 20; attempt++ {
		client, err = ssh.Dial("tcp", addr, config)
		if err == nil {
			if attempt > 1 {
				fmt.Fprintf(log, "SSH 第 %d 次嘗試成功。\n", attempt)
			}
			return client, fingerprint, nil
		}
		fmt.Fprintf(log, "SSH 第 %d/20 次嘗試失敗：%v，重試...\n", attempt, err)
		// lou 系統上 handshake EOF 間歇出現（dropbear 忙碌/截斷通道），重試。
		time.Sleep(2 * time.Second)
	}
	return nil, fingerprint, err
}

func openLog() (string, *os.File, error) {
	name := "cx10-restore-stock-" + releaseVersion + "-" + time.Now().Format("20060102-150405") + ".log"
	dirs := []string{}
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Dir(exe))
	}
	if cwd, err := os.Getwd(); err == nil {
		dirs = append(dirs, cwd)
	}
	var lastErr error
	for _, dir := range dirs {
		path := filepath.Join(dir, name)
		f, err := os.Create(path)
		if err == nil {
			return path, f, nil
		}
		lastErr = err
	}
	return "", nil, lastErr
}
