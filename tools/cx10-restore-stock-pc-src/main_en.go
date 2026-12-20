//go:build en

// cx10-install: CX10 fpvOS recovery 模式 SSH 一鍵安裝 (r13).
//
// 裝置現處 fpvOS recovery (USB 網路 192.168.3.1、SSH root/root 為
// fpvOS 公開預設、黑畫面正常).本工具內嵌新版 backend
//
//	(fpvos-update multicall binary, 含 whole-flash fallback)與
//
// board-401 .fwu, 流程: 等裝置 → SSH → 身份/掛載檢查 (正常運行中的 /persist 先 quiesce 卸載)→ 上傳 backend
// 到 /tmp 並核對 SHA-256 → backend preflight (唯讀, GPT/bank 判定)→
// 上傳 .fwu 並核對 SHA-256 → verify (解包驗證;install 內部也會再
// 驗一次)→ 顯示將寫入的 bank/offset 與風險 → 安全檢查全通過即直接
// install 並stream輸出 (不再要求 YES/y 確認, 使用者明確要求直接進行)
// → 成功後自動 reboot 並錄 UART boot log.
//
// 任一步失敗即停、不重試寫入.backend 本身的 GPT/bank/幾何/壞塊
// 檢查不放寬;本工具不繞過任何檢查.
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
	// 二分期間裝置可能跑 lou DTB (model 不同)or我們 DTB, 兩者皆為
	// 同一 CX10/board 401;GPT/bank/board_id 檢查不變.
	expectModelLou = "Caddx Goggles L (AR9311)"
)

// userappOffset 是 GPT 佈局的兩個 userapp bank 起始位址 (唯讀顯示用;
// 實際寫入位址由 backend 依 GPT 判定, 本工具不自行決定).
var userappOffset = [2]uint32{0x11a0000, 0x26a0000}

// remoteClient 是 SSH 執行介面, 測試以 mock 取代.
type remoteClient interface {
	// exec 執行指令 (stdin 可為上傳內容), 回傳合併輸出.
	exec(cmd string, stdin []byte) (string, error)
	// execStream 執行指令並把輸出即時stream到 w (install 用).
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
		return buf.String(), fmt.Errorf("Command timed out (10 min): %s", cmd)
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
		return fmt.Errorf("install timed out (30 min); do not cut power, record the screen and report")
	}
}

// SSH/USB 輸出截斷在實機是常態 (model 空白、QUIESCE_OK 遺失、
// mounts 缺 root 行皆曾發生).對策: 所有關鍵查詢以 sentinel 結尾
// 標記 (含 exit code)驗證完整性, 截斷就重讀, 絕不把截斷誤判為
// 內容不符.重讀僅限唯讀查詢與狀態驗證;寫入步驟不重跑, 改以
// 裝置端結果檔確認.
const sentinel = "__CX10_END_RC="

var (
	queryAttempts = 5
	queryInterval = 600 * time.Millisecond
)

// wrapSentinel 把指令包成結束時印 sentinel+exit code.注意 cmd
// 不可含 exit (會跳過 sentinel), 呼叫端需改寫成回傳碼形式.
func wrapSentinel(cmd string) string {
	return "{ " + cmd + "; }; echo " + sentinel + "$?"
}

// parseSentinel 從輸出尾端找 sentinel, 回傳其前內容與 exit code.
func parseSentinel(out string) (body string, rc int, ok bool) {
	i := strings.LastIndex(out, sentinel)
	if i < 0 {
		return out, 0, false
	}
	rest := strings.TrimSpace(out[i+len(sentinel):])
	// sentinel 後應只有 exit code 數字;多出內容視為不完整.
	n, err := strconv.Atoi(rest)
	if err != nil {
		return out, 0, false
	}
	return out[:i], n, true
}

// execQuery 執行唯讀查詢並驗證完整性: sentinel 缺失 (截斷)or
// rc==0 但 validate 不過 (內容截斷)就重讀, 最多 queryAttempts 次.
// sentinel 存在時 rc 為權威: rc!=0 是真失敗, 不重讀、交呼叫端判定.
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
					fmt.Fprintf(out, "%s: attempt %d read complete.\n", label, attempt)
				}
				return body, rc, nil
			}
		}
		if attempt < queryAttempts {
			fmt.Fprintf(out, "%s: attempt %d incomplete output (truncated?err=%v), re-reading...\n",
				label, attempt, err)
			time.Sleep(queryInterval)
		}
	}
	return lastBody, 0, fmt.Errorf("%s consecutive %d incomplete outputs (last err=%v, output: %q), stopping (nothing written)",
		label, queryAttempts, lastErr, strings.TrimSpace(lastBody))
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// checkEmbedded 核對內嵌檔與 build.sh 產生的 pin 常數 (embedded_hashes.go).
func checkEmbedded() error {
	if got := sha256Hex(embeddedBackend); got != wantBackendSHA256 {
		return fmt.Errorf("Embedded backend SHA-256 mismatch: %s != %s", got, wantBackendSHA256)
	}
	if got := sha256Hex(embeddedFirmware); got != wantFirmwareSHA256 {
		return fmt.Errorf("Embedded .fwu SHA-256 mismatch: %s != %s", got, wantFirmwareSHA256)
	}
	if len(embeddedFirmware) < 512 || string(embeddedFirmware[:8]) != "FPVOSUP1" {
		return fmt.Errorf("Embedded .fwu header is not FPVOSUP1")
	}
	le32 := func(off int) uint32 {
		return uint32(embeddedFirmware[off]) | uint32(embeddedFirmware[off+1])<<8 |
			uint32(embeddedFirmware[off+2])<<16 | uint32(embeddedFirmware[off+3])<<24
	}
	if le32(12) != 401 {
		return fmt.Errorf("Embedded .fwu board_id=%d, is not 401", le32(12))
	}
	if le32(88) != 1 || le32(20) != 2 {
		return fmt.Errorf("Embedded .fwu kind=%d count=%d, is not 1/2 (vendor restore package)", le32(88), le32(20))
	}
	return nil
}

var preflightRe = regexp.MustCompile(`stock=userapp([01]) fpvOS=userapp([01])`)

// parsePreflight 解析 backend preflight 輸出, 回傳 stock/fpvOS bank.
func parsePreflight(out string) (stock, fpvos int, err error) {
	m := preflightRe.FindStringSubmatch(out)
	if m == nil {
		return 0, 0, fmt.Errorf("preflight cannot parse output bank: %q", strings.TrimSpace(out))
	}
	stock = int(m[1][0] - '0')
	fpvos = int(m[2][0] - '0')
	if stock == fpvos {
		return 0, 0, fmt.Errorf("preflight bank error: stock and fpvOS both userapp%d", stock)
	}
	return stock, fpvos, nil
}

var virtualFS = map[string]bool{
	"rootfs": true, "tmpfs": true, "devtmpfs": true, "proc": true,
	"sysfs": true, "devpts": true, "configfs": true, "debugfs": true,
	"pstore": true,
}

// quiescibleMount 判斷掛載是否為正常 fpvOS 運行時預期存在、且可由
// update-helper clean 同款停服務流程安全卸載者: /persist (fpv_data
// UBIFS, S46kestrel-state)、/opt/kestrel (kestrel runtime squashfs)、
// /mnt/sd (S45ar9311-sd).backend 寫入範圍 (userapp bank/kernel/dtb)
// 不含 fpv_data, 但 backend 的 writable_ubi_detached 仍要求 fpv_data
// UBI 分離才肯 preflight/install, 所以不能只放寬檢查, 必須真的卸載.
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

// envState 是裝置執行環境分類.
type envState int

const (
	envRAM     envState = iota // recovery RAM root, 可直接安裝
	envRunning                 // 已安裝 fpvOS 正常運行, 須先進 recovery
)

// runningMount 判斷掛載是否為已安裝 fpvOS 正常運行時的預期掛載:
// overlay root (lower=/rom squashfs、upper=/overlay tmpfs)or squashfs
// root.原地寫入正在運行的 root bank 不安全 (backend 的
// writable_ubi_detached 也會因 root/persist UBI 附著拒絕), 必須走
// update-helper clean → reboot → recovery RAM 環境.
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

// classifyMounts 分類 /proc/mounts: 回傳環境與是否需要 quiesce.
// 未知持久掛載直接拒絕 (不動任何服務).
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
		return envRAM, false, fmt.Errorf("Unknown persistent storage mounted: %s on %s (%s);refusing to install", f[0], f[1], f[2])
	}
	if running {
		return envRunning, needQuiesce, nil
	}
	if !rootRAM {
		return envRAM, false, fmt.Errorf("Root filesystem is not rootfs/tmpfs, nor installed fpvOS overlay/squashfs root;refusing to install")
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

// readMounts 讀 /proc/mounts (sentinel＋root 行完整性驗證、截斷重讀).
// verbose 時把實際掛載內容與 root 行印入 log 供判讀.
func readMounts(c remoteClient, out io.Writer, verbose bool) (string, error) {
	mounts, rc, err := execQuery(c, out, "Read /proc/mounts", "cat /proc/mounts",
		func(body string) bool { return rootMountLine(body) != "" })
	if err != nil {
		return "", err
	}
	if rc != 0 {
		return "", fmt.Errorf("Read /proc/mounts failed rc=%d (output: %q), stopping (nothing written)",
			rc, strings.TrimSpace(mounts))
	}
	if verbose {
		fmt.Fprintf(out, "/proc/mounts: \n%sroot mount line: %s\n", mounts, rootMountLine(mounts))
	}
	return mounts, nil
}

// mountPresent 以狀態查詢確認某掛載點是否仍掛載 (截斷重讀).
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

// fpvDataUBIAttached 查 /sys/class/ubi 是否仍有 fpv_data 分割的 UBI 附著.
func fpvDataUBIAttached(c remoteClient, out io.Writer) (bool, error) {
	body, rc, err := execQuery(c, out, "Check UBI attach state", ubiListCmd, nil)
	if err != nil {
		return false, err
	}
	if rc != 0 {
		return false, fmt.Errorf("Check UBI attach statefailed rc=%d (output: %q)", rc, strings.TrimSpace(body))
	}
	for _, line := range strings.Split(body, "\n") {
		if f := strings.Fields(line); len(f) >= 2 && f[1] == "fpv_data" {
			return true, nil
		}
	}
	return false, nil
}

// checkMounts 複刻 update-helper 的 check_mounts (非 stock 路徑):
// quiesce 後只允許 RAM/虛擬檔案系統, 持久儲存仍掛載就拒絕.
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
			return fmt.Errorf("Persistent storage mounted: %s on %s (%s);refusing to install", f[0], f[1], f[2])
		}
	}
	if !rootOK {
		return fmt.Errorf("Root filesystem is not rootfs/tmpfs (not in fpvOS RAM environment?);refusing to install")
	}
	return nil
}

// quiesce 鏡像 update-helper clean 的停服務順序, 但拆成逐步執行、
// 每步以狀態驗證為準 (掛載消失、UBI 分離), 不依賴指令輸出文字:
// 實機曾發生腳本 exit 0 但 QUIESCE_OK 被 SSH 截斷而誤判失敗.
// 步驟指令輸出截斷但狀態正確即通過;狀態不對才失敗, log 印出
// 該步指令、exit code 與原始輸出.S46 只分離自己 attach 的 UBI;
// 若 fpv_data UBI 是 recovery 先 attach 的, /persist 卸載後補
// ubidetach (僅 fpv_data), 滿足 backend 的 UBI 分離要求.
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
			return false, point + " still mounted", nil
		}
		return true, point + " unmounted", nil
	}
}

var quiesceSteps = []quiesceStep{
	{"Stop kestrel (S60)",
		"[ ! -x /etc/init.d/S60kestrel-gnd ] || /etc/init.d/S60kestrel-gnd stop",
		// 行程檢查僅供 log 參考 (名稱不確定不擋流程);真正的閘門是
		// 後續 /opt/kestrel 與 /persist 卸載狀態.
		func(c remoteClient, out io.Writer) (bool, string, error) {
			body, _, err := execQuery(c, out, "Check kestrel process", "ps", nil)
			if err != nil {
				return true, "Process query incomplete (skipping, judging by mounts)", nil
			}
			for _, line := range strings.Split(body, "\n") {
				if strings.Contains(strings.ToLower(line), "kestrel") {
					return true, "kestrel process still present (warning, judging by mounts):" + strings.TrimSpace(line), nil
				}
			}
			return true, "No kestrel process", nil
		}},
	{"Unmount /opt/kestrel",
		`if awk '$2 == "/opt/kestrel" { f=1 } END { exit !f }' /proc/mounts; then umount /opt/kestrel; fi`,
		mountGone("/opt/kestrel")},
	{"Stop S46kestrel-state (unmount /persist)",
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
	{"Stop SD (S45ar9311-sd)",
		"[ ! -x /etc/init.d/S45ar9311-sd ] || /etc/init.d/S45ar9311-sd stop",
		mountGone("/mnt/sd")},
	{"Detach fpv_data UBI",
		`for u in /sys/class/ubi/ubi[0-9]*; do [ -f "$u/mtd_num" ] || continue; ` +
			`m=$(cat "$u/mtd_num"); [ "$(cat /sys/class/mtd/mtd$m/name 2>/dev/null)" = fpv_data ] || continue; ` +
			`echo "ubidetach ${u##*/} (fpv_data)"; ubidetach -d "${u##*ubi}" /dev/ubi_ctrl; done`,
		func(c remoteClient, out io.Writer) (bool, string, error) {
			attached, err := fpvDataUBIAttached(c, out)
			if err != nil {
				return false, "", err
			}
			if attached {
				return false, "fpv_data UBI still attached", nil
			}
			return true, "fpv_data UBI detached", nil
		}},
	{"sync", "sync", nil},
}

func runQuiesce(c remoteClient, out io.Writer) error {
	for _, st := range quiesceSteps {
		got, err := c.exec(wrapSentinel(st.cmd), nil)
		body, rc, ok := parseSentinel(got)
		if strings.TrimSpace(body) != "" {
			fmt.Fprintf(out, "[%s] output: %s", st.name, body)
			if !strings.HasSuffix(body, "\n") {
				fmt.Fprintln(out)
			}
		}
		if st.verify != nil {
			vok, note, verr := st.verify(c, out)
			if verr != nil || !vok {
				return fmt.Errorf("quiesce step '%s」status verification failed: %s (verify err=%v);"+
					"command: %s; exit code: %s; raw output: %q;reboot to restore normal operation",
					st.name, note, verr, st.cmd, rcText(rc, ok), strings.TrimSpace(got))
			}
			fmt.Fprintf(out, "[%s] status check: %s\n", st.name, note)
			continue
		}
		// sync has no output; sentinel loss to SSH truncation is normal
		// (r13: four false blocks, err always nil). A cleanly finished
		// SSH session (err==nil) means remote exit 0 and is authoritative;
		// only retry on err!=nil (idempotent, up to 5 tries).
		for tries := 1; !ok && err != nil && tries < 5; tries++ {
			fmt.Fprintf(out, "[%s] output truncated and session error (err=%v), re-running (idempotent)...\n", st.name, err)
			time.Sleep(queryInterval)
			got, err = c.exec(wrapSentinel(st.cmd), nil)
			body, rc, ok = parseSentinel(got)
			_ = body
		}
		if !ok && err == nil {
			fmt.Fprintf(out, "[%s] output truncated (no sentinel) but SSH session ended cleanly (exit 0); sync has no output, treating as done.\n", st.name)
			continue
		}
		if !ok || rc != 0 {
			return fmt.Errorf("quiesce step '%s」failed: command: %s; exit code: %s;err=%v; raw output: %q;reboot to restore normal operation",
				st.name, st.cmd, rcText(rc, ok), err, strings.TrimSpace(got))
		}
	}
	return nil
}

func rcText(rc int, ok bool) string {
	if !ok {
		return "unknown (output truncated)"
	}
	return strconv.Itoa(rc)
}

// upload 上傳檔案到裝置 /tmp 並核對裝置端 SHA-256.
func upload(c remoteClient, out io.Writer, name string, data []byte, remote string) error {
	fmt.Fprintf(out, "Upload %s (%d bytes, SHA-256 %s)to %s ...\n",
		name, len(data), sha256Hex(data), remote)
	if _, err := c.exec("cat > "+remote, data); err != nil {
		return fmt.Errorf("Upload %s failed: %v", name, err)
	}
	got, rc, err := execQuery(c, out, "Device-side sha256sum "+name,
		"chmod 755 "+remote+" && sha256sum "+remote,
		func(body string) bool {
			f := strings.Fields(body)
			return len(f) > 0 && len(f[0]) == 64
		})
	if err != nil {
		return err
	}
	if rc != 0 {
		return fmt.Errorf("Device-side sha256sum %s failed rc=%d (output: %s)", name, rc, strings.TrimSpace(got))
	}
	fields := strings.Fields(got)
	if len(fields) == 0 || fields[0] != sha256Hex(data) {
		return fmt.Errorf("Device-side %s SHA-256 mismatch: %q", name, strings.TrimSpace(got))
	}
	fmt.Fprintf(out, "%s Device-side SHA-256 verified.\n", name)
	return nil
}

// readResultFile 讀裝置端結果檔 (單一整數 exit code), 截斷重讀.
func readResultFile(c remoteClient, out io.Writer, path string) (int, error) {
	body, rc, err := execQuery(c, out, "Readresult file "+path, "cat "+path,
		func(b string) bool {
			_, e := strconv.Atoi(strings.TrimSpace(b))
			return e == nil
		})
	if err != nil {
		return 0, err
	}
	if rc != 0 {
		return 0, fmt.Errorf("Read %s failed rc=%d", path, rc)
	}
	return strconv.Atoi(strings.TrimSpace(body))
}

var (
	verifyPollAttempts = 60
	verifyPollInterval = 2 * time.Second
)

// runVerify runs backend verify in the background and reads the result
// files back with small queries. 2026-12-20 hardware: foreground verify
// lost its entire SSH output (incl. sentinel) 5/5; verify itself always
// prints. Same result-file pattern as clean/install; never skipped.
func runVerify(c remoteClient, out io.Writer) error {
	diag, _, derr := execQuery(c, out, "pre-verify diag",
		"df -k /tmp; ls -l "+remoteBackend+" "+remoteFirmware+"; head -3 /proc/meminfo",
		func(body string) bool { return strings.Contains(body, "/tmp") })
	if derr == nil {
		fmt.Fprintf(out, "pre-verify diag:\n%s", diag)
	} else {
		fmt.Fprintf(out, "pre-verify diag failed (not blocking verify): %v\n", derr)
	}
	clean, crc, err := execQuery(c, out, "clear verify result",
		"rm -f /tmp/cx10-verify.rc /tmp/cx10-verify.out; echo VERIFY_CLEANED",
		func(body string) bool { return strings.Contains(body, "VERIFY_CLEANED") })
	if err != nil || crc != 0 || !strings.Contains(clean, "VERIFY_CLEANED") {
		return fmt.Errorf("clear verify result failed rc=%d err=%v out=%q, stopping (nothing written)",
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
	fmt.Fprintf(out, "verify background start output: %q err=%v (loss does not affect verdict; result file decides)\n",
		strings.TrimSpace(startOut), startErr)
	pollCmd := "if [ -f /tmp/cx10-verify.rc ]; then echo VERIFY_DONE; " +
		"cat /tmp/cx10-verify.rc; cat /tmp/cx10-verify.out; " +
		"else echo VERIFY_RUNNING; fi"
	for i := 1; i <= verifyPollAttempts; i++ {
		body, prc, perr := execQuery(c, out, "verify result", pollCmd,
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
			fmt.Fprintf(out, "verify device output:\n%s", vout)
			if aerr != nil {
				return fmt.Errorf("verify rc unparsable %q, stopping (nothing written)", lines[0])
			}
			if vrc != 0 || !strings.Contains(vout, "integrity verified") {
				d, _, _ := execQuery(c, out, "verify failure diag",
					"df -k /tmp; ls -l /tmp/cx10-verify.out /tmp/cx10-verify.rc; dmesg | tail -20",
					nil)
				fmt.Fprintf(out, "verify failure diag:\n%s", d)
				return fmt.Errorf("verify failed rc=%d (see output above), stopping (nothing written)", vrc)
			}
			return nil
		}
		if i < verifyPollAttempts {
			time.Sleep(verifyPollInterval)
		}
	}
	d, _, _ := execQuery(c, out, "verify timeout diag",
		"ls -l /tmp/cx10-verify.out /tmp/cx10-verify.rc 2>&1; cat /tmp/cx10-verify.out 2>&1; ps | grep -i verify",
		nil)
	fmt.Fprintf(out, "verify timeout diag:\n%s", d)
	return fmt.Errorf("verify timeout (%d polls, no result file), stopping (nothing written); reboot restores normal operation",
		verifyPollAttempts)
}

// installFlow 是完整安裝流程;out 同時顯示與存 log.不讀使用者輸入:
// 安全檢查 (身份/掛載/hash/preflight/verify)全通過即直接寫入,
// 任一檢查失敗即停、不寫入.
// preflightOnly=true 時在 verify 後停下 (不寫入), 供先行檢查.
// 回傳 needRecovery=true 表示裝置是正常運行中的已安裝 fpvOS, 已觸發
// clean 並 reboot, 呼叫端應等 SSH 回到 recovery 後再跑一次本流程.
func installFlow(c remoteClient, out io.Writer, preflightOnly bool) (bool, error) {
	step := func(format string, args ...any) {
		fmt.Fprintf(out, "\n== "+format+"\n", args...)
	}

	step("Identity check (read-only)")
	model, rc, err := execQuery(c, out, "Read model", "cat /proc/device-tree/model",
		func(body string) bool { return strings.TrimRight(body, "\x00\n\r ") != "" })
	if err != nil {
		return false, err
	}
	if rc != 0 {
		return false, fmt.Errorf("Read model failed rc=%d (output: %q)", rc, strings.TrimSpace(model))
	}
	model = strings.TrimRight(model, "\x00\n\r ")
	fmt.Fprintf(out, "model: %s\n", model)
	if model != expectModel && model != expectModelLou {
		return false, fmt.Errorf("model mismatch (expected %q or %q);not CX10 fpvOS, stopping", expectModel, expectModelLou)
	}
	if mtd, _, err := execQuery(c, out, "Read /proc/mtd", "cat /proc/mtd",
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
		// 已安裝 fpvOS 正常運行: root 就在將被寫入的 bank 上, 原地更新
		// 不安全, backend 也會因 UBI 附著拒絕.走 fpvOS 既有更新路徑:
		// update-helper clean 停服務、寫控制區 clean 旗標 (exit 10),
		// reboot 後 init 消費旗標進 recovery RAM 環境, 再安裝.
		step("Detected installed fpvOS running normally")
		mark, mrc, err := execQuery(c, out, "running marker check",
			"test -f /etc/fpvos-nand-boot && test ! -e /run/fpvos-clean-boot && "+
				"test -x /usr/libexec/fpvos-update-backend && echo RUNNING_OK",
			func(body string) bool { return strings.Contains(body, "RUNNING_OK") })
		if err != nil || mrc != 0 || !strings.Contains(mark, "RUNNING_OK") {
			return false, fmt.Errorf("running marker checkfailed (/etc/fpvos-nand-boot、update-helper), stopping (nothing written): err=%v rc=%d %q",
				err, mrc, strings.TrimSpace(mark))
		}
		if preflightOnly {
			return false, fmt.Errorf("-preflight-only: device is in normal mode; update requires recovery first; no changes made")
		}
		fmt.Fprintln(out, "Update cannot write in place on the running system. Using the fpvOS mechanism:"+
			"Stop kestrel and services, sync settings, write clean flag, then reboot into recovery RAM, "+
			"Tool waits for SSH to return; writes directly after checks pass, no confirmation."+
			"If it fails midway, rebooting restores normal operation (clean flag affects only next boot).")
		// clean 是狀態變更不重跑;結果寫裝置端結果檔, 輸出截斷時查檔確認.
		cout, _ := c.exec("/usr/libexec/fpvos-update-backend clean > /tmp/cx10-clean.out 2>&1; "+
			"echo $? > /tmp/cx10-clean.rc; cat /tmp/cx10-clean.out", nil)
		fmt.Fprint(out, cout)
		crc, err := readResultFile(c, out, "/tmp/cx10-clean.rc")
		if err != nil || crc != 10 {
			return false, fmt.Errorf("update-helper clean did not confirm expected return 10 (rc=%d err=%v), stopping (firmware not written);reboot to restore normal operation", crc, err)
		}
		fmt.Fprintln(out, "clean flag written, rebooting into recovery (SSH will drop, normal)...")
		_, _ = c.exec("sync; /sbin/reboot || reboot", nil)
		return true, nil
	}
	if needQuiesce {
		step("Stop services and unmount persistent storage (quiesce, no NAND writes)")
		fmt.Fprintln(out, "Detected normal-mode mounts such as /persist. Install does not write fpv_data, "+
			"but backend requires UBI detached; following update-helper clean order: stop kestrel, sync, "+
			"Unmount /persist and detach UBI. Settings synced, will not be lost; reboot after cancelling to restore.")
		if err := runQuiesce(c, out); err != nil {
			return false, fmt.Errorf("quiesce failed, stopping (nothing written): %v", err)
		}
		mounts, err = readMounts(c, out, true)
		if err != nil {
			return false, err
		}
	}
	if err := checkMounts(mounts); err != nil {
		return false, err
	}
	fmt.Fprintln(out, "Mount check passed (RAM/virtual filesystems only).")

	step("Uploadnew backend")
	if err := upload(c, out, "backend", embeddedBackend, remoteBackend); err != nil {
		return false, err
	}

	step("backend preflight (read-only: GPT/bank/geometry check, no writes)")
	pre, prc, err := execQuery(c, out, "backend preflight", remoteBackend+" nand preflight",
		func(body string) bool { _, _, e := parsePreflight(body); return e == nil })
	fmt.Fprint(out, pre)
	if err != nil {
		return false, err
	}
	if prc != 0 {
		return false, fmt.Errorf("preflight failed rc=%d, stopping (nothing written)", prc)
	}
	stock, fpvos, err := parsePreflight(pre)
	if err != nil {
		return false, err
	}
	fmt.Fprintf(out, "Decision: stock=userapp%d (stock rootfs kept, not written), fpvOS at userapp%d (not written).\n",
		stock, fpvos)

	step("Uploadfirmware .fwu")
	if err := upload(c, out, "firmware.fwu", embeddedFirmware, remoteFirmware); err != nil {
		return false, err
	}

	step("verify (unpack and verify header/payload hash; install verifies again internally)")
	if err := runVerify(c, out); err != nil {
		return false, err
	}
	fmt.Fprintln(out, "verify passed.")

	if preflightOnly {
		fmt.Fprintln(out, "\n-preflight-only: stopping here, nothing written.")
		return false, nil
	}

	step("Write plan and risks (all checks passed, writing directly)")
	fmt.Fprintf(out, `Will write stock 18.21.17 (backend restore mode, bad-block check, RAM backup, post-write compare):
  - dtb          -> @0x1140000 (384 KiB, stock dtb)
  - kernel       -> @0xb40000 (6 MiB, stock OTRA kernel)
Not written: boot chain, GPT, stock userapp%d @0x%x (stock rootfs), fpvOS userapp%d, vendor-data.
After reboot the stock system should boot; fpvOS bank is kept for later reflash.
Risk: return-to-stock path not yet verified on hardware; power loss while writing
may corrupt kernel/dtb (stock rootfs unaffected, but device may not boot).
Note:
  1. Stable external power (not battery only), do not disturb USB cable
  2. Do not cut power, unplug, or close this window while writing
  3. Re-pairing may be needed after restore; official SD update can confirm integrity
`, stock, userappOffset[stock], fpvos)
	fmt.Fprintln(out, "All safety checks passed, starting write (no confirmation asked).")

	step("install (writing, do not cut power)")
	// 寫入只跑一次;結果寫裝置端結果檔, stream輸出截斷or連線異常時
	// 查檔確認成功與否, 絕不因輸出問題重跑寫入.
	streamErr := c.execStream("{ "+remoteBackend+" nand install "+remoteFirmware+
		"; echo $? > /tmp/cx10-install.rc; } 2>&1 | tee /tmp/cx10-install.out", out)
	irc, err := readResultFile(c, out, "/tmp/cx10-install.rc")
	if err != nil {
		return false, fmt.Errorf("install result unconfirmed (stream err=%v, checking result file err=%v).\n"+
			"Do not cut power, re-run this tool, or reboot; keep this log and report, "+
			"First confirm device state read-only with cx10-diag", streamErr, err)
	}
	if irc != 0 {
		return false, fmt.Errorf("install failed rc=%d (stream err=%v)\ndo not cut power or re-run this tool; keep this log and screen and report."+
			"backend on write failure, tries to restore affected regions from RAM backup", irc, streamErr)
	}
	if streamErr != nil {
		fmt.Fprintf(out, " (stream output error %v, but device result file confirms install success)\n", streamErr)
	}
	fmt.Fprintln(out, "install succeeded (confirmed by device result file).")

	// 寫完自動 reboot (不再詢問 y): reboot 前先開 UART, reboot 後
	// 自動錄 boot log (開不了只警告、不擋流程).
	rebootWithBootLog(out, func() {
		fmt.Fprintln(out, "Auto-rebooting (SSH will drop, normal)...")
		// reboot 後連線中斷, 錯誤可忽略.
		_, _ = c.exec("sync; /sbin/reboot || reboot", nil)
	}, false)
	fmt.Fprintln(out, "Expect fpvOS after reboot; if no picture, send the boot log for analysis, do not reflash repeatedly.")
	return false, nil
}

func main() {
	host := flag.String("host", "192.168.3.1", "CX10 recovery IP")
	port := flag.Int("port", 22, "SSH port")
	user := flag.String("user", "root", "SSH user")
	pass := flag.String("pass", "root", "SSH password (fpvOS recovery default)")
	waitSec := flag.Int("wait", 120, "Seconds to wait for device")
	preflightOnly := flag.Bool("preflight-only", false, "Identity/preflight/verify only, no writes")
	noPause := flag.Bool("no-pause", false, "Do not wait for Enter at end")
	flag.Parse()

	code := run(*host, *port, *user, *pass, time.Duration(*waitSec)*time.Second,
		*preflightOnly, os.Stdout)
	if !*noPause {
		fmt.Print("\nPress Enter to close...")
		bufio.NewReader(os.Stdin).ReadString('\n')
	}
	os.Exit(code)
}

func run(host string, port int, user, pass string, wait time.Duration,
	preflightOnly bool, console io.Writer) int {
	fmt.Fprintln(console, "========================================")
	fmt.Fprintf(console, " CX10 Restore Stock [English version] %s (%s)\n", variantTitle, releaseVersion)
	fmt.Fprintln(console, "========================================")
	if err := checkEmbedded(); err != nil {
		fmt.Fprintf(console, "Embeddedfile check failed: %v\n", err)
		return 1
	}
	fmt.Fprintf(console, "Embedded backend: %d bytes, SHA-256 %s\n", len(embeddedBackend), sha256Hex(embeddedBackend))
	fmt.Fprintf(console, "Embedded .fwu: %d bytes, SHA-256 %s\n", len(embeddedFirmware), sha256Hex(embeddedFirmware))
	fmt.Fprintln(console, variantNote)
	fmt.Fprintln(console, "Warning: stable external power, stock recovery image at hand, do not cut power or unplug while writing.")
	fmt.Fprintln(console, "Make sure CX10 is powered on (black screen is normal in recovery) and USB connected.")
	fmt.Fprintln(console, "Flow: safety checks (identity/mounts/hash/preflight/verify) all pass -> write directly, auto-reboot and record boot log, no YES/y confirmation; any check fails -> stop, no writes.")

	addr := net.JoinHostPort(host, fmt.Sprint(port))
	logPath, logFile, err := openLog()
	var sink io.Writer = console
	if err == nil {
		defer logFile.Close()
		sink = io.MultiWriter(console, logFile)
		fmt.Fprintf(console, "log saved to: %s\n", logPath)
	} else {
		fmt.Fprintf(console, "Cannot create log file (display only): %v\n", err)
	}
	// 最多兩輪: 第一輪若是正常運行中的已安裝 fpvOS, clean+reboot 進
	// recovery 後第二輪安裝;第二輪仍非 RAM 環境就停止, 不再重試.
	for attempt := 1; attempt <= 2; attempt++ {
		fmt.Fprintf(console, "Waiting for %s reachable (max %s)...\n", addr, wait)
		if err := waitTCP(addr, wait, console); err != nil {
			fmt.Fprintf(sink, "\nCannot connect to %s: %v\nCheck: power/USB, network adapter should get 192.168.3.x、unplug other Ascent devices.\n", addr, err)
			return 1
		}
		client, fingerprint, err := dialSSH(addr, user, pass, sink)
		if err != nil {
			fmt.Fprintf(sink, "SSH login failed: %v\n", err)
			return 1
		}
		fmt.Fprintf(console, "SSH logged in %s@%s (host key SHA256 fingerprint: %s)\n", user, addr, fingerprint)
		fmt.Fprintf(sink, "cx10-restore-stock %s host=%s user=%s hostkey=%s preflightOnly=%v attempt=%d\n",
			time.Now().Format(time.RFC3339), addr, user, fingerprint, preflightOnly, attempt)
		needRecovery, ferr := installFlow(sshRemote{client}, sink, preflightOnly)
		client.Close()
		if ferr != nil {
			fmt.Fprintf(sink, "\nStopping: %v\n", ferr)
			return 1
		}
		if !needRecovery {
			fmt.Fprintln(sink, "\nDone.")
			return 0
		}
		if attempt == 2 {
			fmt.Fprintln(sink, "\nStopping: reboot still not in recovery RAM after reboot; not retrying; keep the log and report, do not reflash repeatedly.")
			return 1
		}
		fmt.Fprintln(sink, "\nWaiting for device to reboot into recovery...")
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
			fmt.Fprintf(console, "  Still waiting for device (waited ~ %ds)...\n", attempt*2)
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
			// recovery 模式 host key 每次可能不同, 不驗證但記錄指紋.
			fingerprint = ssh.FingerprintSHA256(key)
			return nil
		},
		Timeout: 10 * time.Second,
	}
	var client *ssh.Client
	var err error
	// Let dropbear recover after the waitTCP probe connection closes.
	time.Sleep(1 * time.Second)
	for attempt := 1; attempt <= 20; attempt++ {
		client, err = ssh.Dial("tcp", addr, config)
		if err == nil {
			if attempt > 1 {
				fmt.Fprintf(log, "SSH succeeded on attempt %d.\n", attempt)
			}
			return client, fingerprint, nil
		}
		fmt.Fprintf(log, "SSH attempt %d/20 failed: %v, retrying...\n", attempt, err)
		// lou 系統上 handshake EOF 間歇出現 (dropbear 忙碌/截斷通道), 重試.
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
