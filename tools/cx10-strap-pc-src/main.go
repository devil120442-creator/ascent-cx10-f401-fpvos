// cx10-strap：CX10 LCD strap（GPIO105/106/108）翻轉實驗一鍵工具。
//
// 背景（r24）：花屏為幾何正確、黃/紫色階化，符合 LVDS
// JEIDA/VESA mapping MSB 錯位；straps UPDN(105)/SHLR(106)/ROM(108)
// 功能未驗證，其中一隻可能為 LVDS format select。r24 韌體 S45
// 依 /persist/fpvos/strap105|106|108 旗標驅動（預設原廠 0/0/1）。
//
// 本工具 SSH 登入（192.168.3.1 root/root，fpvOS 公開預設），
// 顯示目前旗標，選單選一隻翻轉（或還原預設），寫旗標、sync、
// 確認後 reboot。SSH 輸出截斷韌性：sentinel 完整性驗證＋重讀，
// 寫入以讀回狀態驗證，不依賴輸出文字。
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

type strap struct {
	gpio    int
	name    string
	deflt   int
	current int // -1 = 旗標不存在（用預設）
}

func straps() []strap {
	return []strap{
		{105, "UPDN", 0, -1},
		{106, "SHLR", 0, -1},
		{108, "ROM", 1, -1},
	}
}

func (s strap) effective() int {
	if s.current < 0 {
		return s.deflt
	}
	return s.current
}

func (s strap) flagPath() string { return fmt.Sprintf("/persist/fpvos/strap%d", s.gpio) }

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

func readStraps(r runner, log io.Writer) ([]strap, error) {
	ss := straps()
	for i := range ss {
		out, err := runChecked(r, fmt.Sprintf("cat %s 2>/dev/null || echo NONE", ss[i].flagPath()), log)
		if err != nil {
			return nil, err
		}
		v := strings.TrimSpace(out)
		switch v {
		case "NONE", "":
			ss[i].current = -1
		case "0":
			ss[i].current = 0
		case "1":
			ss[i].current = 1
		default:
			return nil, fmt.Errorf("%s 內容異常 %q，停止", ss[i].flagPath(), v)
		}
	}
	return ss, nil
}

// writeStrap 寫旗標並讀回驗證；value<0 表示移除旗標（還原預設）。
func writeStrap(r runner, s strap, value int, log io.Writer) error {
	var cmd string
	if value < 0 {
		cmd = fmt.Sprintf("rm -f %s", s.flagPath())
	} else {
		cmd = fmt.Sprintf("mkdir -p /persist/fpvos && printf %%s %d > %s", value, s.flagPath())
	}
	if _, err := r.run(cmd); err != nil {
		// 輸出可能截斷；以讀回狀態為準，不直接判失敗。
		fmt.Fprintf(log, "寫入指令回報 err=%v，以讀回驗證為準\n", err)
	}
	ss, err := readStraps(r, log)
	if err != nil {
		return err
	}
	for _, got := range ss {
		if got.gpio == s.gpio && got.current != value {
			return fmt.Errorf("旗標驗證失敗：%s 預期 %d 實際 %d", s.flagPath(), value, got.current)
		}
	}
	if _, err := r.run("sync"); err != nil {
		fmt.Fprintf(log, "sync 回報 err=%v（冪等，繼續）\n", err)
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
	fmt.Fprintln(console, " CX10 LCD strap 翻轉實驗（r24）")
	fmt.Fprintln(console, "========================================")
	exe, _ := os.Executable()
	logName := filepath.Join(filepath.Dir(exe),
		"cx10-strap-"+time.Now().Format("20060102-150405")+".log")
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
	if !strings.Contains(model, "CX10") && !strings.Contains(model, "F401") {
		fmt.Fprintln(log, "停止：model 不符，不是 CX10 fpvOS")
		return 1
	}

	ss, err := readStraps(r, log)
	if err != nil {
		fmt.Fprintf(log, "讀 strap 旗標失敗：%v\n", err)
		return 1
	}
	fmt.Fprintln(log, "目前 strap（旗標/有效值，預設 105=0 106=0 108=1）：")
	for i, s := range ss {
		flagVal := "無旗標"
		if s.current >= 0 {
			flagVal = fmt.Sprint(s.current)
		}
		fmt.Fprintf(log, "  %d) GPIO%d %s：旗標=%s 有效=%d（翻轉→%d）\n",
			i+1, s.gpio, s.name, flagVal, s.effective(), 1-s.effective())
	}
	fmt.Fprintln(log, "  4) 還原全部預設（移除三個旗標）")
	fmt.Fprintln(log, "  0) 取消，不做任何變更")
	fmt.Fprint(log, "請輸入選項（建議依序試 1→2→3，每次只翻一隻）：")

	reader := bufio.NewReader(stdin)
	line, _ := reader.ReadString('\n')
	choice := strings.TrimSpace(line)
	var target *strap
	value := 0
	restoreAll := false
	switch choice {
	case "1", "2", "3":
		s := ss[choice[0]-'1']
		target = &s
		value = 1 - s.effective()
	case "4":
		restoreAll = true
	default:
		fmt.Fprintln(log, "已取消，未做任何變更。")
		return 0
	}

	if restoreAll {
		for _, s := range ss {
			if err := writeStrap(r, s, -1, log); err != nil {
				fmt.Fprintf(log, "還原 GPIO%d 失敗：%v\n", s.gpio, err)
				return 1
			}
		}
		fmt.Fprintln(log, "已還原預設（105=0 106=0 108=1）。")
	} else {
		if err := writeStrap(r, *target, value, log); err != nil {
			fmt.Fprintf(log, "寫旗標失敗：%v（未 reboot）\n", err)
			return 1
		}
		fmt.Fprintf(log, "已寫入 %s=%d 並驗證、sync。\n", target.flagPath(), value)
	}

	fmt.Fprint(log, "輸入 y 立即 reboot 生效，其他輸入稍後自行重開機：")
	line, _ = reader.ReadString('\n')
	if strings.TrimSpace(line) != "y" {
		fmt.Fprintln(log, "未 reboot；下次開機時 S45 會套用新 strap。")
		return 0
	}
	fmt.Fprintln(log, "reboot 中（SSH 將中斷，屬正常）。等背光亮後 10-20 秒看顏色並拍照。")
	r.run("sync; reboot")
	return 0
}
