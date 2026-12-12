// cx10-persist-check：CX10 /persist 殘留設定檢查一鍵工具（零刷機）。
//
// 背景：我們 build 的 S46 讀內部 UBIFS /persist/fpvos/kestrel/
// ui.conf + receiver.conf（跨刷機保留），lou 版用全新狀態。
// r25-r28（VO 值/GE2D/modeset 時機/runtime）全排除後，殘留
// 顯示設定是最強候選。本工具 SSH 讀出 persist 清單與兩份 conf
// 全文存 log、標出顯示相關鍵值；選單可備份改名（.bak-時間戳）
// + sync + reboot 驗證（全新狀態開機），也可還原最新備份。
//
// SSH 輸出截斷韌性比照既有工具：sentinel 完整性驗證＋重讀，
// 變更以讀回狀態驗證，不依賴輸出文字。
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
	"regexp"
	"sort"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

var confPaths = []string{
	"/persist/fpvos/kestrel/ui.conf",
	"/persist/fpvos/kestrel/receiver.conf",
}

// displayKeyRe 顯示/影像相關鍵名（大小寫不敏感）。
var displayKeyRe = regexp.MustCompile(`(?i)color|colour|display|video|panel|lvds|rgb|yuv|ycbcr|csc|gamma|bright|contrast|hue|satur|format|mode|resol|fps|codec|bitrate|vo_|dpi|dvp|bt1120|jeida|vesa|flip|mirror|rotat|scale|crop|osd|hud`)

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

// displayLines 挑出 conf 中顯示相關的鍵值行。
func displayLines(content string) []string {
	var hits []string
	for _, line := range strings.Split(content, "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") || strings.HasPrefix(t, ";") {
			continue
		}
		if displayKeyRe.MatchString(t) {
			hits = append(hits, t)
		}
	}
	return hits
}

// readConf 讀單一 conf 全文；不存在回 exists=false。
func readConf(r runner, path string, log io.Writer) (content string, exists bool, err error) {
	out, err := runChecked(r, fmt.Sprintf("if [ -f %s ]; then wc -c < %s; cat %s; else echo __MISSING__; fi", path, path, path), log)
	if err != nil {
		return "", false, err
	}
	if strings.TrimSpace(out) == "__MISSING__" {
		return "", false, nil
	}
	// 第一行是 wc -c 位元組數，用來核對全文完整性。
	nl := strings.Index(out, "\n")
	if nl < 0 {
		return "", false, fmt.Errorf("%s 輸出格式異常", path)
	}
	var size int
	if _, serr := fmt.Sscanf(strings.TrimSpace(out[:nl]), "%d", &size); serr != nil {
		return "", false, fmt.Errorf("%s 大小解析失敗：%q", path, out[:nl])
	}
	body := out[nl+1:]
	if len(body) != size {
		return "", false, fmt.Errorf("%s 全文不完整：預期 %d bytes 實際 %d（截斷）", path, size, len(body))
	}
	return body, true, nil
}

// backupConfs 把存在的 conf 改名為 .bak-<stamp>，讀回驗證。
func backupConfs(r runner, stamp string, log io.Writer) ([]string, error) {
	var moved []string
	for _, p := range confPaths {
		_, exists, err := readConf(r, p, log)
		if err != nil {
			return moved, err
		}
		if !exists {
			fmt.Fprintf(log, "%s 不存在，略過\n", p)
			continue
		}
		dst := p + ".bak-" + stamp
		if _, err := r.run(fmt.Sprintf("mv %s %s", p, dst)); err != nil {
			fmt.Fprintf(log, "mv 回報 err=%v，以讀回驗證為準\n", err)
		}
		out, err := runChecked(r, fmt.Sprintf("ls %s %s 2>&1", p, dst), log)
		if err != nil {
			return moved, err
		}
		if !strings.Contains(out, dst) || !strings.Contains(out, "No such") {
			return moved, fmt.Errorf("備份驗證失敗 %s → %s：%q", p, dst, out)
		}
		fmt.Fprintf(log, "已備份 %s → %s\n", p, dst)
		moved = append(moved, dst)
	}
	if _, err := r.run("sync"); err != nil {
		fmt.Fprintf(log, "sync 回報 err=%v（冪等，繼續）\n", err)
	}
	return moved, nil
}

// restoreConfs 還原每份 conf 最新（檔名最大）的 .bak-* 備份。
func restoreConfs(r runner, log io.Writer) error {
	for _, p := range confPaths {
		out, err := runChecked(r, fmt.Sprintf("ls %s.bak-* 2>/dev/null || true", p), log)
		if err != nil {
			return err
		}
		var baks []string
		for _, line := range strings.Split(out, "\n") {
			if t := strings.TrimSpace(line); t != "" {
				baks = append(baks, t)
			}
		}
		if len(baks) == 0 {
			fmt.Fprintf(log, "%s 無備份，略過\n", p)
			continue
		}
		sort.Strings(baks)
		src := baks[len(baks)-1]
		if _, err := r.run(fmt.Sprintf("mv %s %s", src, p)); err != nil {
			fmt.Fprintf(log, "mv 回報 err=%v，以讀回驗證為準\n", err)
		}
		_, exists, err := readConf(r, p, log)
		if err != nil {
			return err
		}
		if !exists {
			return fmt.Errorf("還原驗證失敗：%s 不存在", p)
		}
		fmt.Fprintf(log, "已還原 %s → %s\n", src, p)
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
	fmt.Fprintln(console, " CX10 /persist 殘留設定檢查（零刷機）")
	fmt.Fprintln(console, "========================================")
	exe, _ := os.Executable()
	logName := filepath.Join(filepath.Dir(exe),
		"cx10-persist-check-"+time.Now().Format("20060102-150405")+".log")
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

	model, err := runChecked(r, "cat /sys/firmware/devicetree/base/model 2>/dev/null || cat /proc/device-tree/model 2>/dev/null || echo UNKNOWN", log)
	if err != nil {
		fmt.Fprintf(log, "讀 model 失敗：%v\n", err)
		return 1
	}
	model = strings.TrimSpace(strings.TrimRight(model, "\x00"))
	fmt.Fprintf(log, "model: %s\n", model)
	if !strings.Contains(model, "CX10") && !strings.Contains(model, "F401") && !strings.Contains(model, "Goggles L") {
		fmt.Fprintln(log, "停止：model 不符，不是 CX10 fpvOS")
		return 1
	}

	// persist 掛載與目錄清單（唯讀）。
	for _, q := range []struct{ title, cmd string }{
		{"mount /persist", "mount | grep -i persist || echo '(no persist mount)'"},
		{"df /persist", "df -h /persist 2>&1 || true"},
		{"ls -laR /persist（上限 200 行）", "ls -laR /persist 2>&1 | head -200"},
	} {
		out, err := runChecked(r, q.cmd, log)
		if err != nil {
			fmt.Fprintf(log, "%s 失敗：%v\n", q.title, err)
			return 1
		}
		fmt.Fprintf(log, "\n== %s ==\n%s\n", q.title, strings.TrimRight(out, "\n"))
	}

	// 兩份 conf 全文＋顯示相關鍵值。
	anyExists := false
	for _, p := range confPaths {
		content, exists, err := readConf(r, p, log)
		if err != nil {
			fmt.Fprintf(log, "讀 %s 失敗：%v\n", p, err)
			return 1
		}
		if !exists {
			fmt.Fprintf(log, "\n== %s：不存在（全新狀態）==\n", p)
			continue
		}
		anyExists = true
		fmt.Fprintf(log, "\n== %s 全文（%d bytes）==\n%s\n", p, len(content), strings.TrimRight(content, "\n"))
		hits := displayLines(content)
		fmt.Fprintf(log, "-- %s 顯示相關鍵值（%d 行）--\n", p, len(hits))
		for _, h := range hits {
			fmt.Fprintf(log, "  %s\n", h)
		}
	}

	fmt.Fprintln(log, "\n選單：")
	fmt.Fprintln(log, "  1) 備份改名兩份 conf（.bak-時間戳）+ sync + reboot，以全新狀態驗證顏色")
	fmt.Fprintln(log, "  2) 還原最新備份 + sync + reboot")
	fmt.Fprintln(log, "  0) 結束，不做任何變更（log 已存）")
	fmt.Fprint(log, "請輸入選項：")
	reader := bufio.NewReader(stdin)
	line, _ := reader.ReadString('\n')
	choice := strings.TrimSpace(line)
	switch choice {
	case "1":
		if !anyExists {
			fmt.Fprintln(log, "兩份 conf 都不存在，已是全新狀態，無需備份。")
			return 0
		}
		fmt.Fprint(log, "確認備份改名？輸入 YES 繼續，其他取消：")
		line, _ = reader.ReadString('\n')
		if strings.TrimSpace(line) != "YES" {
			fmt.Fprintln(log, "已取消，未做任何變更。")
			return 0
		}
		stamp := time.Now().Format("20060102-150405")
		if _, err := backupConfs(r, stamp, log); err != nil {
			fmt.Fprintf(log, "備份失敗：%v（未 reboot；log 已存）\n", err)
			return 1
		}
	case "2":
		fmt.Fprint(log, "確認還原最新備份？輸入 YES 繼續，其他取消：")
		line, _ = reader.ReadString('\n')
		if strings.TrimSpace(line) != "YES" {
			fmt.Fprintln(log, "已取消，未做任何變更。")
			return 0
		}
		if err := restoreConfs(r, log); err != nil {
			fmt.Fprintf(log, "還原失敗：%v（未 reboot；log 已存）\n", err)
			return 1
		}
	default:
		fmt.Fprintln(log, "結束，未做任何變更。請把 log 傳回判讀。")
		return 0
	}

	fmt.Fprint(log, "輸入 y 立即 reboot 生效，其他輸入稍後自行重開機：")
	line, _ = reader.ReadString('\n')
	if strings.TrimSpace(line) != "y" {
		fmt.Fprintln(log, "未 reboot；下次開機套用。")
		return 0
	}
	fmt.Fprintln(log, "reboot 中（SSH 將中斷，屬正常）。等背光亮後 10-20 秒看顏色並拍照。")
	r.run("sync; reboot")
	return 0
}
