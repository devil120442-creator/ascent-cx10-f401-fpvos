// cx10-link-diag：CX10 圖傳連線一鍵診斷（唯讀、零刷機）。
//
// 背景：lou-base r4 畫面/按鍵正常，選單 VRX Radio Firmware 已選
// Open8030，天空端 Lite+ 官方 fpvOS beta1（改版號刷入），連上後
// 斷、HUD 幾秒消失無影像。已知嫌疑：lou rootfs 實際載入 stock
// bb_demo（非 open8030），選單選擇可能未生效 → 兩端 radio firmware
// 不匹配（官方 TROUBLESHOOTING 已知問題：Open8030/Artosyn 混搭
// 畫面損壞或不到）。
//
// 本工具 SSH 眼鏡（192.168.3.1）收集：kestrel log、ar8030 boot/chip
// log、設定檔實際值、/lib/firmware 內容與 hash、arlink 狀態、
// dmesg radio 行；天空端若 USB 連接（192.168.2.1）一併讀 fpvos-diag。
// 兩段快照：先現況，提示開天空端重現後再抓 log 尾段。單一 log，
// 尾附本地判讀摘要。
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

func dialSSH(host string, log io.Writer) (*ssh.Client, error) {
	addr := net.JoinHostPort(host, "22")
	cfg := &ssh.ClientConfig{
		User:            "root",
		Auth:            []ssh.AuthMethod{ssh.Password("root")},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         8 * time.Second,
	}
	var lastErr error
	for attempt := 1; attempt <= 5; attempt++ {
		client, err := ssh.Dial("tcp", addr, cfg)
		if err == nil {
			return client, nil
		}
		lastErr = err
		fmt.Fprintf(log, "SSH %s 第 %d 次失敗（%v），重試...\n", addr, attempt, err)
		time.Sleep(2 * time.Second)
	}
	return nil, lastErr
}

// verdict 本地判讀：依收集文字分類。
func verdict(settings, firmware, kestrelLog, ar8030Log string) []string {
	var v []string
	low := strings.ToLower(settings + firmware + kestrelLog + ar8030Log)
	switch {
	case strings.Contains(low, "bb_demo") && !strings.Contains(low, "open8030.img"):
		v = append(v, "眼鏡實際 radio firmware 只有 stock bb_demo、無 open8030.img：選單選 Open8030 未生效，兩端不匹配（天空端 fpvOS=Open8030）。修法：眼鏡補 open8030.img/json 載入路徑，或天空端回原廠。")
	case strings.Contains(low, "open8030"):
		v = append(v, "眼鏡有 open8030 痕跡：看 ar8030-boot.log 確認實際上傳的是哪個 firmware 檔。")
	default:
		v = append(v, "未見 bb_demo/open8030 明確痕跡：看 /lib/firmware 清單與 ar8030-boot.log 原始輸出。")
	}
	for _, kw := range []struct{ k, msg string }{
		{"handshake", "log 有 HANDSHAKE：鏈路通但天空端未回應握手，官方建議 power-cycle 天空端。"},
		{"waiting for keyframe", "log 有 WAITING FOR KEYFRAME：已連但解不出畫面，查天線/距離/影像模式。"},
		{"searching", "log 有 SEARCHING：無 radio link，查配對/供電/天線。"},
		{"link up", "log 有 LINK UP：鏈路曾建立，看之後斷開原因行。"},
		{"overheat", "log 有 overheat：天空端過熱降功率/斷連，改善散熱與供電。"},
		{"temperature", "log 有 temperature 行：核對天空端溫度是否過高。"},
	} {
		if strings.Contains(low, kw.k) {
			v = append(v, kw.msg)
		}
	}
	return v
}

func main() {
	host := flag.String("host", "192.168.3.1", "眼鏡位址")
	air := flag.String("air", "192.168.2.1", "天空端位址（USB 連接時）")
	flag.Parse()
	code := run(*host, *air, os.Stdin, os.Stdout)
	fmt.Println("按 Enter 關閉...")
	bufio.NewReader(os.Stdin).ReadString('\n')
	os.Exit(code)
}

func run(host, air string, stdin io.Reader, console io.Writer) int {
	fmt.Fprintln(console, "========================================")
	fmt.Fprintln(console, " CX10 圖傳連線診斷（唯讀、零刷機）")
	fmt.Fprintln(console, "========================================")
	exe, _ := os.Executable()
	logName := filepath.Join(filepath.Dir(exe),
		"cx10-link-diag-"+time.Now().Format("20060102-150405")+".log")
	logFile, err := os.Create(logName)
	if err != nil {
		fmt.Fprintf(console, "無法建立 log：%v\n", err)
		return 1
	}
	defer logFile.Close()
	log := io.MultiWriter(console, logFile)
	fmt.Fprintf(log, "log: %s\n", logName)

	client, err := dialSSH(host, log)
	if err != nil {
		fmt.Fprintf(log, "眼鏡 SSH 連不上（%s）：檢查 USB 線/供電、介面卡應取得 192.168.3.200-209\n", host)
		return 1
	}
	defer client.Close()
	r := sshRunner{client}
	reader := bufio.NewReader(stdin)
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

	ask("基本", "date; uptime; uname -a; cat /proc/device-tree/model 2>/dev/null | tr '\\0' '\\n'; cat /proc/device-tree/compatible 2>/dev/null | tr '\\0' ' '; echo")
	ask("radio 設定實際值",
		"echo --- kestrel-gnd.yaml:; cat /etc/kestrel/kestrel-gnd.yaml 2>&1; "+
			"echo --- persist conf:; cat /persist/fpvos/kestrel/ui.conf /persist/fpvos/kestrel/receiver.conf 2>&1; "+
			"echo --- 設定檔搜尋:; ls -la /etc/kestrel/ /persist/fpvos/kestrel/ 2>&1; "+
			"grep -riE 'radio|channel|power|firmware|8030|video|bitrate' /etc/kestrel/ /persist/fpvos/kestrel/ 2>/dev/null | head -40")
	ask("radio firmware 檔案",
		"ls -la /lib/firmware/ 2>&1; echo --- hash:; sha256sum /lib/firmware/* 2>/dev/null; "+
			"echo --- 載入路徑搜尋:; grep -riE 'bb_demo|open8030|chagall' /etc/init.d/ /etc/inittab /usr/sbin/ /lib/firmware/*.json 2>/dev/null | head -30")
	ask("arlink 狀態",
		"ls -l /dev/arlink* 2>&1; lsmod 2>/dev/null | grep -iE 'arlink|ar8030|wave5|mmc'; "+
			"ps w 2>/dev/null | grep -iE 'kestrel|bb_|arlink' | grep -v grep; "+
			"cat /sys/class/thermal/thermal_zone*/temp 2>/dev/null")
	ask("ar8030 log",
		"for f in /var/log/ar8030-boot.log /var/log/ar8030-chip.log; do echo \"--- $f:\"; tail -n 120 $f 2>&1; done")
	ask("kestrel log（快照1）",
		"wc -c -l /run/kestrel-gnd/current.log /var/log/kestrel-gnd.log 2>&1; echo ---; "+
			"tail -n 300 /run/kestrel-gnd/current.log 2>/dev/null || tail -n 300 /var/log/kestrel-gnd.log 2>/dev/null")
	ask("dmesg radio 行", "dmesg 2>/dev/null | grep -iE 'arlink|ar8030|radio|mmc|sdio|wave5' | tail -50")

	fmt.Fprintln(log, "\n請開啟天空端（電池供電、天線裝好、靠近眼鏡），等它連上又斷（約 30 秒），按 Enter 抓第二段...")
	reader.ReadString('\n')
	ask("kestrel log（快照2，重現後）",
		"tail -n 300 /run/kestrel-gnd/current.log 2>/dev/null || tail -n 300 /var/log/kestrel-gnd.log 2>/dev/null; "+
			"echo --- ar8030-chip 尾段:; tail -n 60 /var/log/ar8030-chip.log 2>&1")

	// 天空端（USB 連接時才有；連不上只記錄不失敗）。
	fmt.Fprintf(log, "\n== 天空端 %s（USB 連接時）==\n", air)
	if conn, err := net.DialTimeout("tcp", net.JoinHostPort(air, "22"), 3*time.Second); err == nil {
		conn.Close()
		if ac, err := dialSSH(air, log); err == nil {
			ar := sshRunner{ac}
			for _, q := range []struct{ t, c string }{
				{"天空端基本", "date; uptime; uname -a; cat /proc/device-tree/model 2>/dev/null | tr '\\0' '\\n'"},
				{"天空端 fpvos-diag", "fpvos-diag 2>&1 | head -120"},
				{"天空端 radio/溫度", "ls -la /usrdata/fpv/air/open8030/ 2>&1; cat /sys/class/thermal/thermal_zone*/temp 2>/dev/null; dmesg 2>/dev/null | tail -40"},
			} {
				out, err := runChecked(ar, q.c, log)
				if err != nil {
					fmt.Fprintf(log, "\n== %s 失敗：%v ==\n", q.t, err)
					continue
				}
				fmt.Fprintf(log, "\n== %s ==\n%s\n", q.t, strings.TrimRight(out, "\n"))
			}
			ac.Close()
		} else {
			fmt.Fprintf(log, "天空端 SSH 失敗：%v\n", err)
		}
	} else {
		fmt.Fprintln(log, "天空端未以 USB 連接（正常，跳過）。要讀天空端 diag 請 USB 接 PC 後重跑。")
	}

	fmt.Fprintln(log, "\n== 本地判讀摘要 ==")
	for _, line := range verdict(collected["radio 設定實際值"], collected["radio firmware 檔案"],
		collected["kestrel log（快照1）"]+collected["kestrel log（快照2，重現後）"], collected["ar8030 log"]) {
		fmt.Fprintf(log, "- %s\n", line)
	}
	fmt.Fprintln(log, "\n完成。請把這份 log 傳回判讀。")
	return 0
}
