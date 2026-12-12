//go:build !en

// cx10-radio-switch：CX10 radio firmware 切換備用工具（lou-base r6）。
//
// 主要切換方式是眼鏡選單 RADIO > VRX Radio Firmware（STOCK /
// OPEN8030）後重開機：r6 開機腳本 S43cx10-radio-fw 讀
// /var/lib/kestrel/receiver.conf 的 ar8030_firmware（0 stock、
// 1 Open8030）決定 S44 載 bb_demo 或 open8030。本工具為 PC 備用：
// SSH 顯示目前設定，選單切換時同時寫 receiver.conf 鍵值與
// /persist/fpvos/radio-fw 旗標（無 SD 時設定存 tmpfs、選單值重開機
// 即失，旗標是唯一持久來源），sync 後 reboot 並自動錄 boot log
// （併入同一份 log）。無確認流程，選單即執行；0 取消。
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
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

const (
	confPath = "/var/lib/kestrel/receiver.conf"
	flagPath = "/persist/fpvos/radio-fw"
)

// runner 抽象 SSH 指令執行，供測試注入 mock。
type runner interface {
	run(cmd string) (string, error)
}

// runChecked 以 sentinel 驗證輸出完整性，截斷自動重讀（唯讀查詢用）。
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

// parseConfValue 從 receiver.conf 內容取 ar8030_firmware 值（最後一筆）。
// 回傳 "0"/"1"，無此鍵或值異常回 ""。
func parseConfValue(conf string) string {
	val := ""
	for _, line := range strings.Split(conf, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "ar8030_firmware:") {
			val = strings.TrimSpace(strings.TrimPrefix(line, "ar8030_firmware:"))
		}
	}
	if val == "0" || val == "1" {
		return val
	}
	return ""
}

// effectiveSel 依 S43 優先序判讀下次開機選擇：conf > flag > open8030。
func effectiveSel(confVal, flagVal string) string {
	switch confVal {
	case "0":
		return "stock"
	case "1":
		return "open8030"
	}
	if flagVal == "stock" || flagVal == "open8030" {
		return flagVal
	}
	return "open8030"
}

func readState(r runner, log io.Writer) (confVal, flagVal, uploaded string, err error) {
	conf, err := runChecked(r, "cat "+confPath+" 2>/dev/null || echo __NOCONF__", log)
	if err != nil {
		return "", "", "", err
	}
	if !strings.Contains(conf, "__NOCONF__") {
		confVal = parseConfValue(conf)
	}
	out, err := runChecked(r, "cat "+flagPath+" 2>/dev/null || echo NONE", log)
	if err != nil {
		return "", "", "", err
	}
	flagVal = strings.TrimSpace(out)
	if flagVal == "NONE" {
		flagVal = ""
	}
	out, err = runChecked(r,
		"dmesg 2>/dev/null | grep -iE 'uploaded .*\\.img' | tail -n 1", log)
	if err != nil {
		return "", "", "", err
	}
	uploaded = strings.TrimSpace(out)
	return confVal, flagVal, uploaded, nil
}

// writeSel 寫 conf 鍵值 + persist 旗標並讀回驗證。先停 kestrel，
// 避免其背景 saver 把外部修改覆寫回去；寫完直接 reboot，不需重啟。
func writeSel(r runner, sel string, log io.Writer) error {
	confVal := "1"
	if sel == "stock" {
		confVal = "0"
	}
	if _, err := r.run("/etc/init.d/S60kestrel-gnd stop"); err != nil {
		fmt.Fprintf(log, "停 kestrel 回報 err=%v（繼續，以讀回驗證為準）\n", err)
	}
	cmd := fmt.Sprintf(
		"mkdir -p /var/lib/kestrel /persist/fpvos && "+
			"touch %s && "+
			"if grep -q '^ar8030_firmware:' %s; then "+
			"sed -i 's/^ar8030_firmware:.*/ar8030_firmware: %s/' %s; "+
			"else echo 'ar8030_firmware: %s' >> %s; fi && "+
			"printf %%s %s > %s && sync",
		confPath, confPath, confVal, confPath, confVal, confPath, sel, flagPath)
	if _, err := r.run(cmd); err != nil {
		fmt.Fprintf(log, "寫入指令回報 err=%v，以讀回驗證為準\n", err)
	}
	gotConf, gotFlag, _, err := readState(r, log)
	if err != nil {
		return err
	}
	if gotConf != confVal || gotFlag != sel {
		return fmt.Errorf("驗證失敗：conf=%q（預期 %q）flag=%q（預期 %q），未 reboot",
			gotConf, confVal, gotFlag, sel)
	}
	return nil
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
	fmt.Fprintln(console, " CX10 radio firmware 切換（lou-base r6 備用工具）")
	fmt.Fprintln(console, " 主要方式：眼鏡選單 RADIO > VRX Radio Firmware + 重開機")
	fmt.Fprintln(console, "========================================")
	exe, _ := os.Executable()
	logName := filepath.Join(filepath.Dir(exe),
		"cx10-radio-switch-"+time.Now().Format("20060102-150405")+".log")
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
			fmt.Fprintln(log, "連不上：檢查 USB 線/供電、Windows USB 網路驅動、介面卡應取得 192.168.3.200-209")
			return 1
		}
		time.Sleep(2 * time.Second)
	}
	cfg := &ssh.ClientConfig{
		User:            "root",
		Auth:            []ssh.AuthMethod{ssh.Password("root")},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         10 * time.Second,
	}
	client, err := ssh.Dial("tcp", addr, cfg)
	if err != nil {
		fmt.Fprintf(log, "SSH 登入失敗：%v\n", err)
		return 1
	}
	defer client.Close()
	r := sshRunner{client}

	model, err := runChecked(r, "cat /sys/firmware/devicetree/base/model 2>/dev/null || cat /proc/device-tree/model 2>/dev/null || echo UNKNOWN", log)
	if err != nil {
		fmt.Fprintf(log, "讀 model 失敗：%v\n", err)
		return 1
	}
	fmt.Fprintf(log, "model: %s\n", strings.TrimSpace(strings.TrimRight(model, "\x00")))
	if !strings.Contains(model, "CX10") && !strings.Contains(model, "F401") &&
		!strings.Contains(model, "Goggles L") {
		fmt.Fprintln(log, "停止：model 不符，不是 CX10 fpvOS")
		return 1
	}

	confVal, flagVal, uploaded, err := readState(r, log)
	if err != nil {
		fmt.Fprintf(log, "讀目前設定失敗：%v\n", err)
		return 1
	}
	confShow := confVal
	if confShow == "" {
		confShow = "無此鍵（預設 1）"
	}
	flagShow := flagVal
	if flagShow == "" {
		flagShow = "無旗標"
	}
	fmt.Fprintf(log, "選單設定 ar8030_firmware=%s；persist 旗標=%s；下次開機=%s\n",
		confShow, flagShow, effectiveSel(confVal, flagVal))
	if uploaded != "" {
		fmt.Fprintf(log, "本次開機實載：%s\n", uploaded)
	}
	fmt.Fprintln(log, "  1) STOCK（bb_demo，配原廠天空端）")
	fmt.Fprintln(log, "  2) OPEN8030（配 fpvOS 天空端）")
	fmt.Fprintln(log, "  0) 取消，不做任何變更")
	fmt.Fprint(log, "請輸入選項（選後直接寫入並 reboot 錄 log）：")

	reader := bufio.NewReader(stdin)
	line, _ := reader.ReadString('\n')
	var sel string
	switch strings.TrimSpace(line) {
	case "1":
		sel = "stock"
	case "2":
		sel = "open8030"
	default:
		fmt.Fprintln(log, "已取消，未做任何變更。")
		return 0
	}

	if err := writeSel(r, sel, log); err != nil {
		fmt.Fprintf(log, "切換失敗：%v\n", err)
		return 1
	}
	fmt.Fprintf(log, "已切換為 %s 並驗證、sync。reboot 中，等背光亮後 10-20 秒確認圖傳。\n", sel)
	rebootWithBootLog(log, func() { r.run("sync; reboot") }, false)
	return 0
}
