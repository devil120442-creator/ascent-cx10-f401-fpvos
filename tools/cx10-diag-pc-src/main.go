// cx10-diag：CX10 fpvOS recovery 模式一鍵唯讀診斷。
//
// 雙擊執行後自動等待 192.168.3.1:22、SSH 登入 root/root（fpvOS 復原
// 模式公開預設），逐條執行唯讀診斷指令，輸出同時顯示並存成
// cx10-diag-YYYYMMDD-HHMMSS.log（exe 旁）。
//
// 全程唯讀：不寫 NAND、不改設定、不重啟裝置。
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
		{"分割表 (partitions)", "cat /proc/partitions"},
		{"裝置節點", "ls -la /dev/mtd* /dev/ubi* 2>/dev/null"},
		{"MTD sysfs 幾何", mtdSysfsScript},
		{"GPT 候選區域 hexdump（唯讀）", gptDumpScript},
		{"updater backend 探測（唯讀）", backendProbeScript},
		{"掛載", "mount"},
		{"磁碟空間", "df"},
		{"記憶體", "free"},
		{"行程", "ps"},
		{"環境變數", "env"},
		{"kernel log（最後 100 行）", "dmesg | tail -100"},
	}
}

// mtdSysfsScript 逐一讀每個 mtd 的 name/size/erasesize/writesize/
// oobsize/type/flags（sysfs 唯讀）。
const mtdSysfsScript = `for d in /sys/class/mtd/mtd[0-9]*; do
  [ -d "$d" ] || continue
  echo "== $d"
  for f in name size erasesize writesize oobsize type flags; do
    printf '%s=' "$f"
    cat "$d/$f" 2>/dev/null || echo '(read failed)'
  done
done`

// gptDumpScript 唯讀 dump GPT 候選區域。
//
// backend 假設整顆 NAND offset 0x100000 與 0x140000 各有一份
// 0x4400 bytes 的 GPT record。整顆裝置名未知佈局下不確定，因此：
//   1. 每個 mtd 分割 dump 開頭 0x1000（找 GPT header/簽章）；
//   2. mtd0（通常為 boot-protected，offset 0 起、涵蓋上述兩處）
//      在 0x100000 與 0x140000 各 dump 0x4400；
//   3. 任一分割若名稱像整顆 flash（spi-nand/nand/flash/all）且
//      大小足夠，同樣在兩處 dump 0x4400。
// dd 只讀（if= 分割裝置、輸出到 pipe），bs/count 明確。
const gptDumpScript = `hexdump_cmd=""
if command -v hexdump >/dev/null 2>&1; then
  hexdump_cmd="hexdump -C"
elif command -v od >/dev/null 2>&1; then
  hexdump_cmd="od -A x -t x1z -v"
fi
if [ -z "$hexdump_cmd" ]; then
  echo "NO_HEXDUMP_OR_OD"
  exit 0
fi
echo "hexdump tool: $hexdump_cmd"
for d in /sys/class/mtd/mtd[0-9]*; do
  [ -d "$d" ] || continue
  dev="/dev/$(basename "$d")"
  name=$(cat "$d/name" 2>/dev/null)
  size=$(cat "$d/size" 2>/dev/null)
  echo "== $dev name=$name size=$size head 0x1000"
  dd if="$dev" bs=1024 count=4 2>/dev/null | $hexdump_cmd
done
dump_gpt() {
  dev="$1"
  label="$2"
  for off_kb in 1024 1280; do
    echo "== $label $dev offset=$((off_kb * 1024)) (0x$(printf '%x' $((off_kb * 1024)))) len=0x4400"
    dd if="$dev" bs=1024 skip=$off_kb count=17 2>/dev/null | $hexdump_cmd
  done
}
if [ -e /dev/mtd0 ]; then
  dump_gpt /dev/mtd0 "mtd0-assumed-whole-flash-base"
fi
for d in /sys/class/mtd/mtd[0-9]*; do
  [ -d "$d" ] || continue
  name=$(cat "$d/name" 2>/dev/null)
  size=$(cat "$d/size" 2>/dev/null)
  case "$name" in
    *spi-nand*|*nand*|*flash*|all)
      if [ "$size" -ge 1327104 ] 2>/dev/null; then
        dump_gpt "/dev/$(basename "$d")" "whole-flash-candidate"
      fi
      ;;
  esac
done
echo "GPT_DUMP_DONE"`

// backendProbeScript 只探測 fpvos-update-backend 的唯讀子命令：
// 先 --help/help，help 有提到 status 才跑 status。
// 不跑 install/clean/reboot/verify（verify 需參數且語意未確認）。
const backendProbeScript = `found=""
for p in /usr/libexec/fpvos-update-backend /usr/sbin/fpvos-update-backend /usr/bin/fpvos-update-backend; do
  if [ -x "$p" ]; then
    found="$p"
    break
  fi
done
if [ -z "$found" ]; then
  echo "BACKEND_NOT_FOUND"
  ls -la /usr/libexec/ 2>/dev/null
  exit 0
fi
echo "backend: $found"
ls -la "$found"
help_out=$("$found" --help 2>&1)
echo "--- --help ---"
echo "$help_out"
echo "--- help ---"
"$found" help 2>&1
case "$help_out" in
  *status*)
    echo "--- status ---"
    "$found" status 2>&1
    ;;
  *)
    echo "(help 未提及 status，不執行其他子命令)"
    ;;
esac`

func main() {
	host := flag.String("host", "192.168.3.1", "CX10 recovery IP")
	port := flag.Int("port", 22, "SSH port")
	user := flag.String("user", "root", "SSH user")
	pass := flag.String("pass", "root", "SSH password (fpvOS recovery default)")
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
	fmt.Fprintln(console, " CX10 fpvOS recovery 一鍵唯讀診斷")
	fmt.Fprintln(console, "========================================")
	fmt.Fprintln(console, "請確認：")
	fmt.Fprintln(console, "  1. CX10 已開機（黑畫面是 recovery 模式正常狀態）")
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

	fmt.Fprintf(sink, "cx10-diag %s host=%s user=%s hostkey=%s\n",
		time.Now().Format(time.RFC3339), addr, user, fingerprint)

	failed := 0
	for _, dc := range diagnosticCommands() {
		fmt.Fprintf(sink, "\n===== %s =====\n$ %s\n", dc.title, dc.cmd)
		out, err := runSSHCommand(client, dc.cmd, 60*time.Second)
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
			// recovery 模式 host key 每次可能不同，不驗證但記錄指紋。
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
	name := "cx10-diag-" + time.Now().Format("20060102-150405") + ".log"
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
