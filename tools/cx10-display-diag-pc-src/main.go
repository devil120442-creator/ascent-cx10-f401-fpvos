// cx10-display-diag：CX10 fpvOS 顯示黑畫面一鍵唯讀診斷。
//
// 雙擊執行後自動等待 192.168.3.1:22、SSH 登入 root/root（fpvOS
// 公開預設），逐條執行顯示相關唯讀診斷（dmesg、I2C、GPIO、PWM、
// framebuffer/DRM、backlight、kestrel），輸出同時顯示並存成
// cx10-display-diag-YYYYMMDD-HHMMSS.log（exe 旁）。判讀見
// display-bringup.md。
//
// 全程唯讀：不寫 GPIO/I2C 暫存器、不匯出 GPIO、不改設定、
// 不重啟裝置。i2cdetect 用 -r（read byte 探測），i2cget 只讀。
// 不掛 debugfs（mount 是狀態改變）：GPIO/DRM debugfs 只在已掛載
// 時讀；主要證據改讀 S45 寫的 /tmp/cx10-panel.log 與 sysfs。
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

type diagCommand struct {
	title string
	cmd   string
}

// diagnosticCommands 是全部要跑的唯讀指令。新增指令前先確認唯讀，
// main_test.go 會檢查不得含寫入/重啟/格式化關鍵字。
func diagnosticCommands() []diagCommand {
	return []diagCommand{
		{"系統版本", "uname -a"},
		{"kernel cmdline", "cat /proc/cmdline"},
		{"MTD 分割表", "cat /proc/mtd"},
		{"dmesg 全文", "dmesg"},
		{"dmesg 顯示相關行", "dmesg | grep -iE 'drm|vo|bt1120|dpi|panel|bridge|gm8827|backlight|pwm|i2c|fb|display|lcd|kestrel|ascent-f401'"},
		{"I2C bus 清單與裝置", i2cListScript},
		{"每條 I2C bus i2cdetect（唯讀 -r）", i2cDetectScript},
		{"GM8827C 候選 0x39 與 bias 0x3e 暫存器讀值", i2cRegsScript},
		{"GPIO 狀態（debugfs / 已匯出 sysfs，只讀）", gpioScript},
		{"PWM 狀態", pwmScript},
		{"backlight sysfs", backlightScript},
		{"framebuffer / DRM 狀態", fbDrmScript},
		{"S45 開機 panel log（/tmp/cx10-panel.log）", "cat /tmp/cx10-panel.log 2>/dev/null || echo NO_PANEL_LOG_S45_NOT_RUN"},
		{"S45 panel 腳本 status（唯讀）", "ls -la /etc/init.d/S45ascent-f401-panel 2>/dev/null; /etc/init.d/S45ascent-f401-panel status 2>&1"},
		{"inittab S45 呼叫檢查", "grep -n S45ascent-f401-panel /etc/inittab 2>/dev/null || echo NO_S45_IN_INITTAB"},
		{"kestrel 行程與 log", kestrelScript},
		{"顯示相關裝置節點", "ls -la /dev/dri/ /dev/fb* /dev/i2c-* /dev/video* 2>/dev/null"},
		{"掛載與行程摘要", "mount; ps | head -40"},
	}
}

// i2cListScript 列出 i2c adapter 與已綁定裝置（sysfs 唯讀），
// 並標出 0x1208000（原廠 i2c4，bias 0x3e / GM8827C 候選 0x39 所在）。
const i2cListScript = `ls -la /dev/i2c-* 2>/dev/null
echo "--- adapters ---"
for d in /sys/bus/i2c/devices/i2c-*; do
  [ -d "$d" ] || continue
  printf '%s name=' "$(basename "$d")"
  cat "$d/name" 2>/dev/null || echo '?'
  printf '  device path: '
  readlink -f "$d/device" 2>/dev/null || echo '?'
done
echo "--- bound devices ---"
ls /sys/bus/i2c/devices/ 2>/dev/null
for d in /sys/bus/i2c/devices/*-*; do
  [ -d "$d" ] || continue
  printf '%s name=' "$(basename "$d")"
  cat "$d/name" 2>/dev/null || echo '?'
  printf '  driver: '
  readlink -f "$d/driver" 2>/dev/null || echo '(none)'
done
command -v i2cdetect i2cget 2>/dev/null || echo "i2c-tools NOT FOUND"`

// i2cDetectScript 對每條 bus 跑 i2cdetect -y -r（read-byte 探測，
// 原廠 run.sh 亦用 -r）。無 i2cdetect 時只列 sysfs（不自寫探測
// 避免對未知裝置送非預期交易）。
const i2cDetectScript = `if ! command -v i2cdetect >/dev/null 2>&1; then
  echo "NO_I2CDETECT; sysfs devices only:"
  ls /sys/bus/i2c/devices/ 2>/dev/null
  exit 0
fi
for d in /sys/bus/i2c/devices/i2c-*; do
  [ -d "$d" ] || continue
  bus=$(basename "$d" | sed 's/^i2c-//')
  echo "== i2cdetect -y -r $bus"
  i2cdetect -y -r "$bus" 2>&1
done`

// i2cRegsScript 讀 bias 0x3e regs 0x00/0x01（應為 0x14/0x14）與
// GM8827C 候選 0x39 的 detect 區。GM8827C 暫存器是 16-bit 位址，
// i2cget 的 8-bit reg 讀法不等價，僅作應答/原始值參考；權威判讀
// 是 dmesg 的 gm8827c driver detect 行（ID 應為 0x4401）。
// 只在 0x1208000 那條 bus（原廠 i2c4）上讀，找不到就逐 bus 試 0x3e。
const i2cRegsScript = `if ! command -v i2cget >/dev/null 2>&1; then
  echo "NO_I2CGET"
  exit 0
fi
bus=""
for d in /sys/bus/i2c/devices/i2c-*; do
  [ -d "$d" ] || continue
  if readlink -f "$d/device" 2>/dev/null | grep -q '1208000'; then
    bus=$(basename "$d" | sed 's/^i2c-//')
  fi
done
echo "i2c4 (0x1208000) bus number: ${bus:-NOT FOUND}"
if [ -n "$bus" ]; then
  echo "== bias 0x3e reg 0x00 (expect 0x14)"
  i2cget -y "$bus" 0x3e 0x00 2>&1
  echo "== bias 0x3e reg 0x01 (expect 0x14)"
  i2cget -y "$bus" 0x3e 0x01 2>&1
  echo "== candidate 0x39 reg 0x00 byte read (reference only)"
  i2cget -y "$bus" 0x39 0x00 2>&1
  echo "== candidate 0x39 reg 0x00 word read (reference only)"
  i2cget -y "$bus" 0x39 0x00 w 2>&1
fi
echo "--- dmesg gm8827c detect line ---"
dmesg | grep -i gm8827 || echo "(no gm8827c line in dmesg)"`

// gpioScript 只讀：debugfs gpio dump（若掛載且可讀）+ 已匯出
// sysfs gpio 的 direction/value。不匯出新 GPIO（匯出是狀態改變）。
// 關注腳位：17 VS_EN、19 VCC_EN、20 PDWN(主)、68 PDWN(候選)、
// 105 UPDN、106 SHLR、107 STBYB、108 ROM、109 RST。
const gpioScript = `echo "--- /sys/kernel/debug/gpio ---"
cat /sys/kernel/debug/gpio 2>&1 | head -200
echo "--- gpiochips ---"
for c in /sys/class/gpio/gpiochip*; do
  [ -d "$c" ] || continue
  printf '%s label=' "$(basename "$c")"
  cat "$c/label" 2>/dev/null
  printf ' base='
  cat "$c/base" 2>/dev/null
  printf ' ngpio='
  cat "$c/ngpio" 2>/dev/null
  echo
done
echo "--- exported gpios (read only, no new export) ---"
for g in /sys/class/gpio/gpio[0-9]*; do
  [ -d "$g" ] || continue
  printf '%s direction=' "$(basename "$g")"
  cat "$g/direction" 2>/dev/null
  printf ' value='
  cat "$g/value" 2>/dev/null
  echo
done
echo "--- gpio consumers / hogs in dmesg ---"
dmesg | grep -iE 'gpio|hog' | head -40`

// pwmScript 讀 pwmchip 與已匯出 pwm channel 狀態（不匯出新 channel）。
// 背光應為 pwmchip0/pwm5 period 20000 duty 19000 enable 1，
// 或經 pwm-backlight 由 backlight sysfs 呈現。
const pwmScript = `for c in /sys/class/pwm/pwmchip*; do
  [ -d "$c" ] || continue
  echo "== $(basename "$c") npwm=$(cat "$c/npwm" 2>/dev/null)"
  ls "$c" 2>/dev/null
  for p in "$c"/pwm[0-9]*; do
    [ -d "$p" ] || continue
    echo "-- $(basename "$p")"
    for f in period duty_cycle enable polarity; do
      printf '   %s=' "$f"
      cat "$p/$f" 2>/dev/null || echo '(unreadable)'
    done
  done
done
ls /sys/class/pwm/ 2>/dev/null || echo "no /sys/class/pwm"`

const backlightScript = `for b in /sys/class/backlight/*; do
  [ -d "$b" ] || continue
  echo "== $(basename "$b")"
  for f in brightness max_brightness actual_brightness bl_power type scale; do
    printf '   %s=' "$f"
    cat "$b/$f" 2>/dev/null || echo '(unreadable)'
  done
done
ls /sys/class/backlight/ 2>/dev/null || echo "no /sys/class/backlight"`

// fbDrmScript 讀 graphics/fb sysfs 與 DRM 狀態；modetest 只跑
// 查詢模式（-c connector、-p planes、-e encoders），不做 modeset。
const fbDrmScript = `echo "--- /sys/class/graphics ---"
ls -la /sys/class/graphics/ 2>/dev/null || echo "no graphics class"
for f in /sys/class/graphics/fb[0-9]*; do
  [ -d "$f" ] || continue
  echo "== $(basename "$f") name=$(cat "$f/name" 2>/dev/null)"
  for a in modes mode virtual_size bits_per_pixel blank state; do
    printf '   %s=' "$a"
    cat "$f/$a" 2>/dev/null || echo '(unreadable)'
  done
done
echo "--- drm-class ---"
ls /sys/class/drm/ 2>/dev/null || echo "no-drm-class"
for d in /sys/class/drm/card*-*; do
  [ -d "$d" ] || continue
  echo "== $(basename "$d") status=$(cat "$d/status" 2>/dev/null) enabled=$(cat "$d/enabled" 2>/dev/null)"
  echo "   modes:"
  cat "$d/modes" 2>/dev/null | head -10
done
echo "--- modetest (query only) ---"
if command -v modetest >/dev/null 2>&1; then
  modetest -M artosyn-vo -c 2>&1 | head -60
  modetest -M artosyn-vo -p 2>&1 | head -60
else
  echo "NO_MODETEST"
fi
echo "--- debugfs-dri ---"
ls /sys/kernel/debug/dri/ 2>/dev/null || echo "no-debugfs-dri"
cat /sys/kernel/debug/dri/0/state 2>/dev/null | head -80`

const kestrelScript = `ps | grep -iE 'kestrel|gnd' | grep -v grep
echo "--- kestrel log candidates ---"
ls -la /tmp/*.log /var/log/* 2>/dev/null | head -30
for f in /tmp/kestrel.log /var/log/kestrel.log /tmp/S60kestrel-gnd.log; do
  if [ -f "$f" ]; then
    echo "== tail $f"
    tail -50 "$f"
  fi
done
echo "--- init scripts ---"
ls /etc/init.d/ 2>/dev/null`

func main() {
	host := flag.String("host", "192.168.3.1", "CX10 fpvOS IP")
	port := flag.Int("port", 22, "SSH port")
	user := flag.String("user", "root", "SSH user")
	pass := flag.String("pass", "root", "SSH password (fpvOS default)")
	waitSec := flag.Int("wait", 120, "等待裝置可連的秒數")
	noPause := flag.Bool("no-pause", false, "結束不等待 Enter")
	flag.Parse()

	code := run(*host, *port, *user, *pass, time.Duration(*waitSec)*time.Second, os.Stdout)
	if !*noPause {
		fmt.Print("\n按 Enter 關閉視窗...")
		bufio.NewReader(os.Stdin).ReadString('\n')
	}
	os.Exit(code)
}

func run(host string, port int, user, pass string, wait time.Duration, console io.Writer) int {
	fmt.Fprintln(console, "========================================")
	fmt.Fprintln(console, " CX10 fpvOS 顯示黑畫面一鍵唯讀診斷")
	fmt.Fprintln(console, "========================================")
	fmt.Fprintln(console, "請確認：")
	fmt.Fprintln(console, "  1. CX10 已開機進 fpvOS（螢幕黑畫面正是要診斷的狀態）")
	fmt.Fprintln(console, "  2. USB 線已連接電腦，穩定外接供電")
	fmt.Fprintln(console, "  3. 電腦網路介面卡應自動取得 192.168.3.x 位址")
	fmt.Fprintf(console, "等待 %s:%d 可連（最多 %s）...\n", host, port, wait)

	addr := net.JoinHostPort(host, fmt.Sprint(port))
	if err := waitTCP(addr, wait, console); err != nil {
		fmt.Fprintf(console, "\n連不上 %s：%v\n", addr, err)
		fmt.Fprintln(console, "排查提示：")
		fmt.Fprintln(console, "  - 確認 USB 線與供電，眼鏡有開機聲")
		fmt.Fprintln(console, "  - Windows 裝置管理員看有沒有新的網路介面卡；")
		fmt.Fprintln(console, "    若出現未知裝置，可能需要 RNDIS/CDC 網路驅動")
		fmt.Fprintln(console, "  - 該介面卡應取得 192.168.3.200-209 位址；")
		fmt.Fprintln(console, "    若是 169.254.x.x，把介面卡設為自動取得 IP 後重插 USB")
		fmt.Fprintln(console, "  - 拔除其他 Ascent 裝置，避免連錯台")
		return 1
	}
	fmt.Fprintln(console, "裝置可連，SSH 登入中...")

	client, fingerprint, err := dialSSH(addr, user, pass)
	if err != nil {
		fmt.Fprintf(console, "SSH 登入失敗：%v\n", err)
		return 1
	}
	defer client.Close()
	fmt.Fprintf(console, "SSH 已登入 %s@%s（host key SHA256 指紋：%s）\n", user, addr, fingerprint)

	logPath, logFile, err := openLog()
	if err != nil {
		fmt.Fprintf(console, "無法建立 log 檔：%v（只顯示不存檔）\n", err)
	} else {
		defer logFile.Close()
		fmt.Fprintf(console, "診斷輸出存到：%s\n", logPath)
	}
	var sink io.Writer = console
	if logFile != nil {
		sink = io.MultiWriter(console, logFile)
	}

	fmt.Fprintf(sink, "cx10-display-diag %s host=%s user=%s hostkey=%s\n",
		time.Now().Format(time.RFC3339), addr, user, fingerprint)

	failed := 0
	for _, dc := range diagnosticCommands() {
		fmt.Fprintf(sink, "\n===== %s =====\n$ %s\n", dc.title, dc.cmd)
		out, err := runSSHCommand(client, dc.cmd, 60*time.Second)
		if len(bytes.TrimSpace(out)) == 0 && err == nil {
			// 2026-12-12 log 多段空白（uname/dmesg/i2c 段）：疑似
			// USB 網路/SSH session 輸出遺失。空輸出重試一次並標記，
			// 避免把「沒收到」誤判成「裝置沒輸出」。
			fmt.Fprintln(sink, "[輸出空白，重試一次]")
			out, err = runSSHCommand(client, dc.cmd, 60*time.Second)
		}
		sink.Write(out)
		if len(out) == 0 || out[len(out)-1] != '\n' {
			fmt.Fprintln(sink)
		}
		if err != nil {
			failed++
			fmt.Fprintf(sink, "[指令結束狀態：%v]\n", err)
		}
	}

	fmt.Fprintln(sink, "\n===== 診斷完成 =====")
	if logPath != "" {
		fmt.Fprintf(console, "\n完成。請把 log 檔傳回：%s\n", logPath)
	} else {
		fmt.Fprintln(console, "\n完成（log 未存檔，請複製上方輸出傳回）。")
	}
	if failed > 0 {
		fmt.Fprintf(console, "（%d 條指令非正常結束，輸出已記錄，不影響其他診斷）\n", failed)
	}
	return 0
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

func dialSSH(addr, user, pass string) (*ssh.Client, string, error) {
	fingerprint := ""
	config := &ssh.ClientConfig{
		User: user,
		Auth: []ssh.AuthMethod{ssh.Password(pass)},
		HostKeyCallback: func(hostname string, remote net.Addr, key ssh.PublicKey) error {
			// host key 不驗證但記錄指紋（裝置身分以指紋比對）。
			fingerprint = ssh.FingerprintSHA256(key)
			return nil
		},
		Timeout: 10 * time.Second,
	}
	client, err := ssh.Dial("tcp", addr, config)
	if err != nil {
		return nil, fingerprint, err
	}
	return client, fingerprint, nil
}

func runSSHCommand(client *ssh.Client, cmd string, timeout time.Duration) ([]byte, error) {
	session, err := client.NewSession()
	if err != nil {
		return nil, err
	}
	defer session.Close()
	var buf bytes.Buffer
	session.Stdout = &buf
	session.Stderr = &buf
	done := make(chan error, 1)
	go func() { done <- session.Run(cmd) }()
	select {
	case err := <-done:
		return buf.Bytes(), err
	case <-time.After(timeout):
		session.Close()
		return buf.Bytes(), fmt.Errorf("逾時 %s", timeout)
	}
}

func openLog() (string, *os.File, error) {
	name := "cx10-display-diag-" + time.Now().Format("20060102-150405") + ".log"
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

// bannedSubstrings 是唯讀檢查的禁用關鍵字（小寫比對）。
// 2>/dev/null 是允許的 stderr 丟棄，不在此列；裸的 ">" 轉向禁用。
var bannedSubstrings = []string{
	"install", "clean", "reboot", "poweroff", "halt", "shutdown",
	"mkfs", "flash_erase", "nandwrite", "nanddump", "ubiformat",
	"ubiupdatevol", "ubimkvol", "ubirmvol", "mtd_debug erase",
	"dd of=", "rm ", "rm\t", "mv ", "cp ", "insmod", "rmmod",
	"modprobe", "sysctl -w", "echo >", "printf >", "tee ",
	"chmod", "chown", "kill ", "killall", "format",
	"i2cset", "gpio/export", "pwm/export", "vo -s",
	"brightness >", "value >", "direction >",
}

func checkReadOnly(cmds []diagCommand) error {
	for _, dc := range cmds {
		lower := strings.ToLower(dc.cmd)
		// 先移除允許的丟棄/合併 stderr，再檢查裸轉向。
		stripped := strings.ReplaceAll(lower, "2>/dev/null", "")
		stripped = strings.ReplaceAll(stripped, ">/dev/null", "")
		stripped = strings.ReplaceAll(stripped, "2>&1", "")
		if strings.Contains(stripped, ">") {
			return fmt.Errorf("指令 %q 含輸出轉向，疑似寫入", dc.title)
		}
		for _, banned := range bannedSubstrings {
			if strings.Contains(lower, banned) {
				return fmt.Errorf("指令 %q 含禁用關鍵字 %q", dc.title, banned)
			}
		}
	}
	return nil
}
