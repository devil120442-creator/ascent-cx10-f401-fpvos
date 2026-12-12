//go:build en

package main

// UART 開機 log 自動錄製 (install / install-lou / install-lou-base /
// bisect 共用同一份 bootlog.go, 改版時四個目錄同步複製).
//
// 行為: 刷機完成 reboot 前先開 UART (COM 自動偵測、優先 COM23、
// 1,152,000 baud 8N1), 被動接收、不送任何字元 (避免打斷 U-Boot
// 倒數), 錄到 console/login prompt 且輸出安靜, or逾時 (預設 60s).
// boot log 直接寫入 install log 同一份檔案 (out 為 console+log
// MultiWriter), 不再另存 cx10-bootlog-*.log;並印關鍵行摘要.
// UART 開不了只警告、不擋刷機 (reboot 照常執行).
// 旗標: -uart-port COMx / -uart-baud / -bootlog-timeout 秒 / -no-bootlog

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"go.bug.st/serial"
)

var (
	bootlogPortFlag    string
	bootlogBaudFlag    int
	bootlogTimeoutFlag int
	bootlogOffFlag     bool
)

func init() {
	flag.StringVar(&bootlogPortFlag, "uart-port", "",
		"UART COM port (default auto-detect, prefer COM23)")
	flag.IntVar(&bootlogBaudFlag, "uart-baud", 1152000,
		"UART baud rate (default 1152000)")
	flag.IntVar(&bootlogTimeoutFlag, "bootlog-timeout", 60,
		"reboot record after boot log timeout seconds (default 60)")
	flag.BoolVar(&bootlogOffFlag, "no-bootlog", false,
		"reboot do not auto-record after UART boot log")
}

// uartPort 只含讀取面: 介面上就沒有 Write, 保證被動錄製不送字元.
type uartPort interface {
	Read(p []byte) (int, error)
	SetReadTimeout(t time.Duration) error
	Close() error
}

// 測試可注入的 seam.
var (
	listSerialPorts = serial.GetPortsList
	openSerialPort  = func(name string, baud int) (uartPort, error) {
		return serial.Open(name, &serial.Mode{
			BaudRate: baud,
			DataBits: 8,
			Parity:   serial.NoParity,
			StopBits: serial.OneStopBit,
		})
	}
	// prompt 出現後輸出安靜這麼久就結束錄製 (測試可縮短).
	bootlogQuiet = 3 * time.Second
)

// pickUARTPort: 旗標優先, 其次 COM23, 再來清單第一個, 都沒有就 COM23.
func pickUARTPort(flagPort string, ports []string) string {
	if flagPort != "" {
		return flagPort
	}
	for _, p := range ports {
		if strings.EqualFold(p, "COM23") {
			return p
		}
	}
	if len(ports) > 0 {
		return ports[0]
	}
	return "COM23"
}

var bootlogPromptMarkers = []string{
	"Please press Enter to activate this console",
	"login:",
	"fpvOS AR9311 NAND recovery",
}

func sawBootPrompt(data []byte) bool {
	for _, m := range bootlogPromptMarkers {
		if bytes.Contains(data, []byte(m)) {
			return true
		}
	}
	return false
}

// captureUARTBootLog 被動錄製: 即時 echo 到 out, prompt 出現且安靜
// bootlogQuiet 後結束, or逾時結束.回傳完整錄製內容.
func captureUARTBootLog(p uartPort, out io.Writer, timeout time.Duration) []byte {
	_ = p.SetReadTimeout(200 * time.Millisecond)
	var captured bytes.Buffer
	deadline := time.Now().Add(timeout)
	lastData := time.Now()
	tmp := make([]byte, 4096)
	for time.Now().Before(deadline) {
		n, err := p.Read(tmp)
		if n > 0 {
			lastData = time.Now()
			captured.Write(tmp[:n])
			_, _ = out.Write(tmp[:n])
		}
		if err != nil {
			fmt.Fprintf(out, "\n (UART read interrupted: %v)\n", err)
			break
		}
		if captured.Len() > 0 && sawBootPrompt(captured.Bytes()) &&
			time.Since(lastData) > bootlogQuiet {
			break
		}
	}
	return captured.Bytes()
}

var bootlogKeyRe = regexp.MustCompile(
	`(?i)panel|bias|backlight|strap|arlink|radio|decoder|wave5|` +
		`error|fail|panic|recovery|login:|ready|mmc|nand|starting kernel`)

// bootlogKeyLines 挑關鍵行 (panel/radio/decoder/error 等), 上限 60 行.
func bootlogKeyLines(log []byte) []string {
	var lines []string
	for _, line := range strings.Split(string(log), "\n") {
		line = strings.TrimRight(line, "\r\x00")
		if strings.TrimSpace(line) == "" {
			continue
		}
		if bootlogKeyRe.MatchString(line) {
			lines = append(lines, line)
			if len(lines) >= 60 {
				break
			}
		}
	}
	return lines
}

// rebootWithBootLog 在 reboot 前開 UART、reboot 後自動錄 boot log.
// manual=true 表示使用者自行reboot (rebootFn 不下指令, 提示使用者操作).
// UART 開不了只警告, rebootFn 照常執行, 不擋刷機流程.
func rebootWithBootLog(out io.Writer, rebootFn func(), manual bool) {
	if bootlogOffFlag {
		rebootFn()
		return
	}
	ports, _ := listSerialPorts()
	portName := pickUARTPort(bootlogPortFlag, ports)
	ser, err := openSerialPort(portName, bootlogBaudFlag)
	if err != nil {
		fmt.Fprintf(out, "Warning: cannot open UART %s (%v), skipping boot log recording, reboot proceeds.\n",
			portName, err)
		fmt.Fprintln(out, " (Check UART cable, close terminal software holding the COM port; "+
			"or specify -uart-port, -no-bootlog to disable recording)")
		rebootFn()
		return
	}
	defer func() { _ = ser.Close() }()

	// 清掉 reboot 前殘留輸出, 確保錄到的是這次開機.
	_ = ser.SetReadTimeout(200 * time.Millisecond)
	tmp := make([]byte, 4096)
	drainDeadline := time.Now().Add(600 * time.Millisecond)
	for time.Now().Before(drainDeadline) {
		n, rerr := ser.Read(tmp)
		if n == 0 || rerr != nil {
			break
		}
	}

	fmt.Fprintf(out, "\n== UART boot log recording (%s @ %d, passive receive, sends nothing, timeout %ds)\n",
		portName, bootlogBaudFlag, bootlogTimeoutFlag)
	if manual {
		fmt.Fprintln(out, "Please reboot the device now (power key or replug power); recording boot automatically...")
	}
	rebootFn()
	data := captureUARTBootLog(ser, out,
		time.Duration(bootlogTimeoutFlag)*time.Second)

	if len(data) == 0 {
		fmt.Fprintln(out, "\n (No UART output recorded: check UART cable connected、TX/RX not swapped, device powered)")
		return
	}
	fmt.Fprintf(out, "\n (boot log %d bytes merged into this install log, no separate file)\n", len(data))
	if keys := bootlogKeyLines(data); len(keys) > 0 {
		fmt.Fprintln(out, "----- boot log key-line summary -----")
		for _, line := range keys {
			fmt.Fprintln(out, line)
		}
		fmt.Fprintln(out, "-------------------------------")
	}
}
