// cx10-key-diag v2：CX10 前板按鍵一鍵診斷（唯讀、零刷機）。
//
// 背景：lou-base r3 前板 ADC 硬體路徑全通（/dev/i2c-1=1202000、
// 0x54 放開 raw=0、按住 OK raw=0x0690 mV=1354 key=ok），按鍵仍
// 無反應。v1 的 log grep（key|button|input|i2c）抓不到
// "panel: ADC=..." 那行，無法分辨：(a) 實際跑的不是 dev
// runtime、(b) flock /dev/i2c-1 被占、(c) panel 開啟失敗。
//
// 靜態分析（lou rootfs）：S60kestrel-gnd 無條件
// mount -t squashfs -o loop,ro /usr/share/kestrel/runtime.squashfs
// /opt/kestrel（已是 mountpoint 才跳過），不驗 runtime.sha256、
// 無 SD override/fallback；r2/r3 .fwu rootfs 內 runtime.squashfs
// 已驗為 dev 版 1dcac6e8…。所以裝置上只要 rootfs 是 r3，
// /opt/kestrel 就是 dev runtime；v2 直接在裝置上驗 hash 與
// current.log 全文定案。全部存單一 log 檔，尾附本地判讀摘要。
package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

// 已知 runtime / exe hash（判讀用）。
const (
	devRuntimeSHA = "1dcac6e8443c43bcd95da924c5b8ab1545b71da59d6255e41fe2789f830a9d0d" // dev runtime（含 gnd401），r2/r3 換入
	louRuntimeSHA = "e161f3870888cec6438baecba097a99e73550a2930a32eda9718087d1ed52a2d" // lou 原版 runtime
	devExeSHA     = "30e5a9daf405f2c729bf31b4b573f6fe4b7ceb8127df1eacf238e3a45b38d1da" // dev kestrel-gnd（strip 後預期值）
)

type runner interface{ run(cmd string) (string, error) }

// runChecked sentinel 驗證完整性，截斷重讀（唯讀查詢）。
func runChecked(r runner, cmd string, log io.Writer) (string, error) {
	wrapped := "{ " + cmd + "; }; echo __CX10_END_RC=$?"
	for attempt := 1; attempt <= 5; attempt++ {
		out, err := r.run(wrapped)
		if idx := strings.LastIndex(out, "__CX10_END_RC="); idx >= 0 {
			return out[:idx], nil
		}
		fmt.Fprintf(log, "第 %d 次輸出不完整（err=%v），重讀...\n", attempt, err)
		time.Sleep(600 * time.Millisecond)
	}
	return "", fmt.Errorf("連續 5 次輸出不完整：%s", cmd)
}

// keyTable 原廠前板 ADC 按鍵表（board-401/keys.json，±89mV）。
var keyTable = []struct {
	name string
	mv   int
}{
	{"rec", 400}, {"esc", 600}, {"up", 800}, {"left", 1000},
	{"right", 1200}, {"ok", 1400}, {"down", 1600}, {"match", 1800},
}

// decodeMV raw 2 bytes BE → mV 與最接近按鍵（容差 89mV 外回 ""）。
func decodeMV(raw int) (int, string) {
	mv := int(float64((raw>>4)&0xff) * 12.9)
	best, bestDiff := "", 1<<30
	for _, k := range keyTable {
		d := mv - k.mv
		if d < 0 {
			d = -d
		}
		if d < bestDiff {
			best, bestDiff = k.name, d
		}
	}
	if bestDiff > 89 {
		return mv, ""
	}
	return mv, best
}

// parseI2CTransfer 解析 i2ctransfer 輸出 "0x12 0x34" → raw。
func parseI2CTransfer(out string) (int, bool) {
	f := strings.Fields(strings.TrimSpace(out))
	if len(f) < 2 {
		return 0, false
	}
	hi, err1 := strconv.ParseInt(strings.TrimPrefix(f[0], "0x"), 16, 32)
	lo, err2 := strconv.ParseInt(strings.TrimPrefix(f[1], "0x"), 16, 32)
	if err1 != nil || err2 != nil {
		return 0, false
	}
	return int(hi)<<8 | int(lo), true
}

// verdict 本地判讀：依裝置回傳文字分類，回傳結論行。
func verdict(runtimeOut, logOut string) []string {
	var v []string
	switch {
	case strings.Contains(runtimeOut, devRuntimeSHA):
		v = append(v, "runtime.squashfs = dev 版（1dcac6e8…，含 gnd401）：r2/r3 rootfs 已生效，假設 (a) 排除。")
	case strings.Contains(runtimeOut, louRuntimeSHA):
		v = append(v, "runtime.squashfs = lou 原版（e161f387…）：裝置跑的不是 r2/r3 rootfs（刷錯 bank 或未生效），假設 (a) 成立。")
	default:
		v = append(v, "runtime.squashfs hash 兩者皆非：看上方 sha256sum 原始輸出判讀。")
	}
	if strings.Contains(runtimeOut, devExeSHA) {
		v = append(v, "/opt/kestrel/bin/kestrel-gnd = dev exe（strip 後預期 hash 相符）。")
	}
	switch {
	case strings.Contains(logOut, "panel: ADC=ready LINK=n/a"):
		v = append(v, "current.log 有 panel: ADC=ready LINK=n/a：gnd401 已開啟 /dev/i2c-1 並取得 flock，問題在 poll/decode/事件消費，不在開啟。")
	case strings.Contains(logOut, "panel: ADC=unavailable LINK=n/a"):
		v = append(v, "current.log 有 panel: ADC=unavailable LINK=n/a：gnd401 有跑但 open 或 flock /dev/i2c-1 失敗（假設 b/c），看 fuser/fd 段。")
	case strings.Contains(logOut, "panel: no front panel known"):
		v = append(v, "current.log 有 panel: no front panel known：board_is compatible 未命中，DTB compatible 不是 caddx,ascent-f401。")
	case strings.Contains(logOut, "panel: ADC="):
		v = append(v, "current.log 有 panel: ADC= 行但非 gnd401 格式（可能是 gnd485 LINK=ready/unavailable）：compatible 命中了別的板。")
	case strings.Contains(logOut, "INPUT "):
		v = append(v, "current.log 有 INPUT 行但無任何 panel: 行：跑的不是含 gnd401 的 dev runtime，或 panel 未建構。")
	default:
		v = append(v, "current.log 無 INPUT/panel 行：kestrel 可能未正常啟動，看全文與 dmesg。")
	}
	if strings.Contains(logOut, "panel: key=") {
		v = append(v, "current.log 有 panel: key= 事件：按鍵事件有產生，問題在 UI 消費端。")
	}
	if strings.Contains(logOut, "panel: ADC read failed") {
		v = append(v, "current.log 有 panel: ADC read failed：I2C_RDWR 讀取失敗（bus/address/時序問題）。")
	}
	return v
}

type sshRunner struct{ client *ssh.Client }

func (s sshRunner) run(cmd string) (string, error) {
	sess, err := s.client.NewSession()
	if err != nil {
		return "", err
	}
	defer sess.Close()
	var buf bytes.Buffer
	sess.Stdout = &buf
	sess.Stderr = &buf
	err = sess.Run(cmd)
	return buf.String(), err
}

func main() {
	host := flag.String("host", "192.168.3.1", "裝置位址")
	flag.Parse()
	code := run(*host, os.Stdin, os.Stdout)
	fmt.Println("按 Enter 關閉...")
	bufio.NewReader(os.Stdin).ReadString('\n')
	os.Exit(code)
}

func run(host string, stdin io.Reader, console io.Writer) int {
	fmt.Fprintln(console, "========================================")
	fmt.Fprintln(console, " CX10 前板按鍵診斷 v2（唯讀、零刷機）")
	fmt.Fprintln(console, "========================================")
	exe, _ := os.Executable()
	logName := filepath.Join(filepath.Dir(exe),
		"cx10-key-diag-"+time.Now().Format("20060102-150405")+".log")
	logFile, err := os.Create(logName)
	if err != nil {
		fmt.Fprintf(console, "無法建立 log：%v\n", err)
		return 1
	}
	defer logFile.Close()
	log := io.MultiWriter(console, logFile)
	fmt.Fprintf(log, "log: %s\n", logName)

	addr := net.JoinHostPort(host, "22")
	fmt.Fprintf(log, "等待 %s（CX10 開機、USB 連接）...\n", addr)
	deadline := time.Now().Add(120 * time.Second)
	for {
		conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
		if err == nil {
			conn.Close()
			break
		}
		if time.Now().After(deadline) {
			fmt.Fprintln(log, "連不上：檢查 USB 線/供電、介面卡應取得 192.168.3.200-209")
			return 1
		}
		time.Sleep(2 * time.Second)
	}
	var client *ssh.Client
	cfg := &ssh.ClientConfig{
		User:            "root",
		Auth:            []ssh.AuthMethod{ssh.Password("root")},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         10 * time.Second,
	}
	for attempt := 1; attempt <= 5; attempt++ {
		client, err = ssh.Dial("tcp", addr, cfg)
		if err == nil {
			break
		}
		fmt.Fprintf(log, "SSH 第 %d 次失敗（%v），重試...\n", attempt, err)
		time.Sleep(2 * time.Second)
	}
	if err != nil {
		fmt.Fprintf(log, "SSH 登入失敗：%v\n", err)
		return 1
	}
	defer client.Close()
	r := sshRunner{client}
	reader := bufio.NewReader(stdin)

	// 收集判讀用原始輸出。
	collected := map[string]string{}
	ask := func(title, cmd string) string {
		out, err := runChecked(r, cmd, log)
		if err != nil {
			fmt.Fprintf(log, "\n== %s 失敗：%v ==\n", title, err)
			return ""
		}
		fmt.Fprintf(log, "\n== %s ==\n%s\n", title, strings.TrimRight(out, "\n"))
		collected[title] = out
		return out
	}

	ask("基本", "date; uptime; uname -a; cat /proc/cmdline; echo ---; cat /proc/device-tree/model 2>/dev/null | tr '\\0' '\\n'; cat /proc/device-tree/compatible 2>/dev/null | tr '\\0' ' '; echo")
	// runtime 來源：mount 來源、rootfs 內 squashfs hash、實際 exe hash 與字串標記。
	ask("runtime 來源與 hash",
		"mount | grep -E 'kestrel|squashfs'; grep -E 'kestrel|squashfs' /proc/mounts; "+
			"mountpoint /opt/kestrel; ls -la /usr/share/kestrel/ /opt/kestrel/bin/ 2>&1; "+
			"echo --- runtime.sha256 內容:; cat /usr/share/kestrel/runtime.sha256 2>&1; "+
			"echo --- 實際 hash:; sha256sum /usr/share/kestrel/runtime.squashfs /opt/kestrel/bin/kestrel-gnd 2>&1; "+
			"echo --- exe 字串標記:; strings /opt/kestrel/bin/kestrel-gnd 2>/dev/null | grep -E 'panel:|ascent-f401|goggles-l|/dev/i2c-' | head -20")
	// 程序與 fd：誰占著 /dev/i2c-1（flock 假設 b）。
	ask("kestrel 程序與 /dev/i2c-1 占用",
		"ps w 2>/dev/null | grep -iE 'kestrel' | grep -v grep; echo ---; "+
			"for p in $(pidof kestrel-gnd 2>/dev/null); do echo \"pid=$p exe=$(readlink /proc/$p/exe)\"; "+
			"tr '\\0' '\\n' < /proc/$p/environ 2>/dev/null | grep -iE 'kestrel|panel'; "+
			"ls -l /proc/$p/fd 2>/dev/null | grep -E 'i2c|input|gpio'; done; echo --- fuser:; "+
			"fuser /dev/i2c-1 2>&1; echo --- lsof:; lsof 2>/dev/null | grep -E 'i2c|COMMAND' | head -20; "+
			"echo --- fd 掃描:; for d in /proc/[0-9]*/fd; do ls -l $d 2>/dev/null | grep -q 'i2c-1' && echo \"$d $(cat ${d%/fd}/comm 2>/dev/null)\"; done; echo fd-scan-done")
	// current.log 全文（過大時尾 2000 行）+ previous.log 關鍵行。
	ask("kestrel current.log 全文",
		"wc -c -l /run/kestrel-gnd/current.log 2>&1; ls -la /run/kestrel-gnd/ 2>&1; echo ---; "+
			"if [ $(wc -c < /run/kestrel-gnd/current.log 2>/dev/null || echo 0) -lt 400000 ]; then cat /run/kestrel-gnd/current.log; else tail -n 2000 /run/kestrel-gnd/current.log; fi; "+
			"echo --- previous.log panel/input 行:; grep -E 'panel:|INPUT' /run/kestrel-gnd/previous.log 2>/dev/null | head -20; echo prev-done")
	ask("dmesg", "dmesg 2>/dev/null | grep -iE 'i2c|panel|kestrel' | head -40; echo --- tail:; dmesg 2>/dev/null | tail -60")
	ask("DTB aliases 與 i2c 節點",
		"ls /proc/device-tree/aliases/ 2>/dev/null; for f in /proc/device-tree/aliases/i2c*; do [ -e \"$f\" ] && echo \"$f = $(tr '\\0' '\\n' < $f)\"; done; echo ---; "+
			"ls -l /dev/i2c* 2>&1; for d in /sys/bus/i2c/devices/i2c-*; do echo \"$d -> $(readlink -f $d/device 2>/dev/null)\"; done; "+
			"ls /sys/bus/i2c/drivers/ 2>/dev/null")

	busesOut := ask("i2c bus 清單", "ls -d /sys/bus/i2c/devices/i2c-* 2>/dev/null")
	var buses []string
	for _, line := range strings.Split(busesOut, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			buses = append(buses, strings.TrimPrefix(filepath.Base(t), "i2c-"))
		}
	}
	for _, b := range buses {
		ask("i2cdetect -y "+b, fmt.Sprintf("i2cdetect -y %s 2>&1", b))
	}

	// 0x54 採樣：先放開、再按住 OK（原廠 protocol）。
	sample := func(label string) {
		fmt.Fprintf(log, "\n-- 0x54 採樣（%s）--\n", label)
		for _, b := range buses {
			cmd := fmt.Sprintf("for i in 1 2 3 4 5 6; do i2ctransfer -y %s w1@0x54 0x00 r2 2>&1; sleep 0.2; done", b)
			out, err := runChecked(r, cmd, log)
			if err != nil {
				fmt.Fprintf(log, "bus %s 採樣失敗：%v\n", b, err)
				continue
			}
			for _, line := range strings.Split(out, "\n") {
				t := strings.TrimSpace(line)
				if t == "" {
					continue
				}
				if raw, ok := parseI2CTransfer(t); ok {
					mv, key := decodeMV(raw)
					fmt.Fprintf(log, "bus %s raw=0x%04x mV=%d key=%q\n", b, raw, mv, key)
				} else {
					fmt.Fprintf(log, "bus %s %s\n", b, t)
				}
			}
		}
	}
	fmt.Fprintln(log, "\n請放開所有按鍵，按 Enter 採樣...")
	reader.ReadString('\n')
	sample("放開")
	fmt.Fprintln(log, "\n請按住 OK 鍵不放，按 Enter 採樣（採樣中保持按住約 3 秒）...")
	reader.ReadString('\n')
	sample("按住 OK")

	// 採樣後再看 log：按住期間有沒有 panel: key= 事件進來。
	ask("採樣後 current.log 尾段",
		"tail -n 60 /run/kestrel-gnd/current.log 2>/dev/null; echo --- panel 行:; grep -E 'panel:' /run/kestrel-gnd/current.log 2>/dev/null | tail -20; echo --- fuser:; fuser /dev/i2c-1 2>&1")

	fmt.Fprintln(log, "\n== 本地判讀摘要 ==")
	for _, line := range verdict(collected["runtime 來源與 hash"],
		collected["kestrel current.log 全文"]+collected["採樣後 current.log 尾段"]) {
		fmt.Fprintf(log, "- %s\n", line)
	}
	fmt.Fprintln(log, "\n完成。請把這份 log 傳回判讀。")
	return 0
}
