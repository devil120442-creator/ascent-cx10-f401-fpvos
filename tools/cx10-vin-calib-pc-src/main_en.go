//go:build en

// cx10-vin-calib：CX10 HUD RX SUPPLY 分壓比校準工具（lou-base r18）。
//
// 前置：眼鏡刷 lou-base r18 校準版（DTB temperature 節點
// artosyn,vin-channel=<1>、vin-ratio-permille=<1000>），此時
// ar9311_temp hwmon in0_input 顯示 ADC pin mV（非供電電壓）。
// 本工具 SSH（192.168.3.1，root/root 為 fpvOS 公開預設）多次讀
// in0_input 取平均，請使用者輸入電表量測的實際供電電壓 V，計算
// vin-ratio-permille = 供電mV / pin平均mV * 1000（四捨五入整數），
// 輸出結果並存 log。把 ratio 回報後做正式 r18（同腳本帶 ratio
// 參數重打包）。唯讀工具，不寫入裝置任何東西。
//
// SSH/USB 輸出截斷比照既有工具：sentinel 結尾標記驗證完整性，
// 截斷自動重讀（唯讀查詢，重讀安全）。
package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"io"
	"math"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

const (
	sampleCount    = 10
	sampleInterval = "0.5" // 裝置端 sleep 秒數
	minSamples     = 5
)

// runner 抽象 SSH 指令執行，供測試注入 mock。
type runner interface {
	run(cmd string) (string, error)
}

// runChecked 以 sentinel 驗證輸出完整性，截斷自動重讀（唯讀查詢用）。
func runChecked(r runner, cmd string, log io.Writer) (string, error) {
	wrapped := "{ " + cmd + ";}; echo __CX10_END_RC=$?"
	for attempt := 1; attempt <= 5; attempt++ {
		out, err := r.run(wrapped)
		if idx := strings.LastIndex(out, "__CX10_END_RC="); idx >= 0 {
			return out[:idx], nil
		}
		fmt.Fprintf(log, "attempt %d output incomplete (err=%v), re-reading...\n", attempt, err)
		time.Sleep(600 * time.Millisecond)
	}
	return "", fmt.Errorf("output incomplete 5 times in a row: %s", cmd)
}

// findHwmon 從 "路徑 名稱" 每行一筆的清單找 ar9311_temp 的 hwmon 目錄。
func findHwmon(list string) string {
	for _, line := range strings.Split(list, "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && f[1] == "ar9311_temp" &&
			strings.HasPrefix(f[0], "/sys/class/hwmon/") {
			return f[0]
		}
	}
	return ""
}

// parseSamples 解析每行一個整數 mV 的取樣輸出，忽略非數字行。
func parseSamples(out string) []int {
	var vals []int
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if v, err := strconv.Atoi(line); err == nil {
			vals = append(vals, v)
		}
	}
	return vals
}

// sampleStats 回傳平均、最小、最大、標準差（mV）。
func sampleStats(vals []int) (avg float64, min, max int, std float64) {
	min, max = vals[0], vals[0]
	sum := 0
	for _, v := range vals {
		sum += v
		if v < min {
			min = v
		}
		if v > max {
			max = v
		}
	}
	avg = float64(sum) / float64(len(vals))
	var sq float64
	for _, v := range vals {
		d := float64(v) - avg
		sq += d * d
	}
	std = math.Sqrt(sq / float64(len(vals)))
	return avg, min, max, std
}

// parseVoltageInput 解析使用者輸入的供電電壓：一般為 V（如 7.42）；
// 若數值 > 60 視為 mV（如 7420）並回傳 wasMV=true 供提示。
// 回傳供電 mV；範圍外或格式錯誤回 error。
func parseVoltageInput(s string) (mv float64, wasMV bool, err error) {
	s = strings.TrimSpace(s)
	s = strings.TrimSuffix(strings.TrimSuffix(s, "V"), "v")
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || v <= 0 {
		return 0, false, fmt.Errorf("cannot parse voltage %q (example: 7.42)", s)
	}
	if v > 60 {
		mv, wasMV = v, true
	} else {
		mv = v * 1000
	}
	if mv < 1000 || mv > 60000 {
		return 0, wasMV, fmt.Errorf("supply voltage %.0f mV out of sane range 1-60 V", mv)
	}
	return mv, wasMV, nil
}

// computeRatio 計算 vin-ratio-permille（四捨五入整數）與未捨入值。
func computeRatio(supplyMV, pinAvgMV float64) (int, float64) {
	raw := supplyMV / pinAvgMV * 1000
	return int(math.Round(raw)), raw
}

// parseDTPropHex 解析 od -An -tx1 輸出的 DT 屬性 bytes（big-endian
// u32 cell），回傳第一個 cell 值。
func parseDTPropHex(out string) (int, bool) {
	f := strings.Fields(out)
	if len(f) < 4 {
		return 0, false
	}
	val := 0
	for i := 0; i < 4; i++ {
		b, err := strconv.ParseUint(f[i], 16, 8)
		if err != nil {
			return 0, false
		}
		val = val<<8 | int(b)
	}
	return val, true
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
	host := flag.String("host", "192.168.3.1", "device address")
	flag.Parse()
	code := run(*host, os.Stdin, os.Stdout)
	fmt.Println("Press Enter to close...")
	bufio.NewReader(os.Stdin).ReadString('\n')
	os.Exit(code)
}

func run(host string, stdin io.Reader, console io.Writer) int {
	fmt.Fprintln(console, "========================================")
	fmt.Fprintln(console, " CX10 RX SUPPLY divider calibration (lou-base r18 calibration) [English version]")
	fmt.Fprintln(console, " Requires: r18 calibration build flashed, USB connected, stable supply")
	fmt.Fprintln(console, " Read-only tool, writes nothing to the device")
	fmt.Fprintln(console, "========================================")
	exe, _ := os.Executable()
	logName := filepath.Join(filepath.Dir(exe),
		"cx10-vin-calib-"+time.Now().Format("20060102-150405")+".log")
	logFile, err := os.Create(logName)
	if err != nil {
		fmt.Fprintf(console, "cannot create log: %v\n", err)
		return 1
	}
	defer logFile.Close()
	log := io.MultiWriter(console, logFile)
	fmt.Fprintf(log, "log: %s\n", logName)

	addr := net.JoinHostPort(host, "22")
	fmt.Fprintf(log, "waiting for %s (CX10 powered, USB connected)...\n", addr)
	deadline := time.Now().Add(120 * time.Second)
	for {
		conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
		if err == nil {
			conn.Close()
			break
		}
		if time.Now().After(deadline) {
			fmt.Fprintln(log, "cannot connect: check USB cable/power, Windows USB network driver, adapter should get 192.168.3.200-209")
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
		fmt.Fprintf(log, "SSH login failed: %v\n", err)
		return 1
	}
	defer client.Close()
	r := sshRunner{client}

	model, err := runChecked(r, "cat /sys/firmware/devicetree/base/model 2>/dev/null || cat /proc/device-tree/model 2>/dev/null || echo UNKNOWN", log)
	if err != nil {
		fmt.Fprintf(log, "failed to read model: %v\n", err)
		return 1
	}
	fmt.Fprintf(log, "model: %s\n", strings.TrimSpace(strings.TrimRight(model, "\x00")))
	if !strings.Contains(model, "CX10") && !strings.Contains(model, "F401") &&
		!strings.Contains(model, "Goggles L") {
		fmt.Fprintln(log, "stop: model mismatch, not a CX10 on fpvOS")
		return 1
	}

	// 確認 DTB vin 屬性（校準版應為 channel=1、ratio=1000）
	dtBase := "/proc/device-tree/soc/temperature@a108000"
	for _, prop := range []string{"artosyn,vin-channel", "artosyn,vin-ratio-permille"} {
		out, err := runChecked(r,
			"od -An -tx1 "+dtBase+"/"+prop+" 2>/dev/null || echo MISSING", log)
		if err != nil {
			fmt.Fprintf(log, "failed to read DT property %s: %v\n", prop, err)
			return 1
		}
		if v, ok := parseDTPropHex(out); ok {
			fmt.Fprintf(log, "DT %s = %d\n", prop, v)
			if prop == "artosyn,vin-ratio-permille" && v != 1000 {
				fmt.Fprintf(log, "note: current ratio=%d is not calibration 1000; in0_input is already scaled, multiply the computed ratio by %d/1000. Reflash the calibration build and re-measure.\n", v, v)
			}
		} else {
			fmt.Fprintf(log, "DT %s missing: not the r18 calibration build (or vin not enabled); flash cx10-install-lou-base-en.exe (r18 calibration) first\n", prop)
			return 1
		}
	}

	list, err := runChecked(r,
		"for d in /sys/class/hwmon/hwmon*; do echo \"$d $(cat $d/name 2>/dev/null)\"; done", log)
	if err != nil {
		fmt.Fprintf(log, "failed to list hwmon: %v\n", err)
		return 1
	}
	fmt.Fprintf(log, "hwmon list:\n%s", list)
	hwmon := findHwmon(list)
	if hwmon == "" {
		fmt.Fprintln(log, "ar9311_temp hwmon not found: vin not enabled; confirm r18 calibration build flashed and rebooted")
		return 1
	}
	in0 := hwmon + "/in0_input"
	fmt.Fprintf(log, "in0_input: %s\n", in0)

	fmt.Fprintf(log, "sampling in0_input %d times (%s s apart); do not change the supply meanwhile...\n",
		sampleCount, sampleInterval)
	sampleCmd := fmt.Sprintf(
		"i=0; while [ $i -lt %d]; do cat %s; sleep %s; i=$((i+1)); done",
		sampleCount, in0, sampleInterval)
	var vals []int
	for attempt := 1; attempt <= 3; attempt++ {
		out, err := runChecked(r, sampleCmd, log)
		if err != nil {
			fmt.Fprintf(log, "sampling failed: %v\n", err)
			return 1
		}
		vals = parseSamples(out)
		fmt.Fprintf(log, "round %d: %d samples: %v mV\n", attempt, len(vals), vals)
		if len(vals) >= minSamples {
			break
		}
		fmt.Fprintln(log, "too few valid samples, re-sampling...")
	}
	if len(vals) < minSamples {
		fmt.Fprintln(log, "stop: not enough valid samples; check device and re-run")
		return 1
	}
	avg, min, max, std := sampleStats(vals)
	fmt.Fprintf(log, "ADC pin: avg %.1f mV, min %d, max %d, std %.1f mV (%d samples)\n",
		avg, min, max, std, len(vals))
	if avg < 100 {
		fmt.Fprintln(log, "stop: pin average abnormally low (<100 mV); vin may not be enabled or wrong ADC channel; do not calibrate with this")
		return 1
	}
	if std > avg*0.05 {
		fmt.Fprintln(log, "note: sample spread >5%%, supply may be unstable; stabilize and re-measure")
	}

	fmt.Fprintln(log, "Now measure the goggles supply voltage with a multimeter (at the power input; do not change supply source/voltage).")
	fmt.Fprint(log, "Enter meter reading in V (example 7.42): ")
	reader := bufio.NewReader(stdin)
	line, _ := reader.ReadString('\n')
	supplyMV, wasMV, err := parseVoltageInput(line)
	if err != nil {
		fmt.Fprintf(log, "input error: %v\n", err)
		return 1
	}
	if wasMV {
		fmt.Fprintf(log, "input >60, treating as mV: %.0f mV\n", supplyMV)
	}
	ratio, raw := computeRatio(supplyMV, avg)
	fmt.Fprintln(log, "----------------------------------------")
	fmt.Fprintf(log, "supply voltage (meter): %.3f V (%.0f mV)\n", supplyMV/1000, supplyMV)
	fmt.Fprintf(log, "ADC pin average: %.1f mV\n", avg)
	fmt.Fprintf(log, "vin-ratio-permille = %.0f / %.1f * 1000 = %.1f -> %d\n",
		supplyMV, avg, raw, ratio)
	fmt.Fprintf(log, "expected HUD reading on final build: %.2f V\n", avg*float64(ratio)/1000/1000)
	if ratio < 1000 {
		fmt.Fprintln(log, "warning: ratio < 1000 means supply below pin voltage, impossible for a divider; check meter points/reading")
	}
	if ratio > 20000 {
		fmt.Fprintln(log, "warning: ratio > 20000 abnormally large; check meter reading and pin samples")
	}
	fmt.Fprintln(log, "----------------------------------------")
	fmt.Fprintf(log, "[REPORT] pin_avg=%.1f mV, supply=%.3f V, vin-ratio-permille=%d\n",
		avg, supplyMV/1000, ratio)
	fmt.Fprintf(log, "Report the [REPORT] line above together with log %s to build final r18.\n", logName)
	return 0
}
