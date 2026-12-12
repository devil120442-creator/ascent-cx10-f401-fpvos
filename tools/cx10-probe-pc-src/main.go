// cx10-probe — CX10 實機唯讀探測：電腦端一鍵程式（Windows .exe）
//
// 雙擊執行後選模式（直接 Enter = 開機 log 擷取）：
//  完整探測（需登入）：連 UART、等 shell、把內嵌的 cx10-probe.sh
//    經 UART 傳到眼鏡 /tmp（base64 分段，大小/MD5 核對）、
//    執行探測、即時顯示、存 log、印摘要。
//  開機 log 擷取（免登入）：被動錄製斷電重開的完整開機輸出
//    （全程不送任何字元，避免打斷 U-Boot 倒數），存 log 並
//    挑出關鍵行摘要。
// COM port 自動尋找（優先 COM23；1,152,000 baud 8N1），
// 結束後停住等按 Enter 才關閉視窗。
//
// 前置：眼鏡用原廠 18.21.17 正常開機、畫面亮著；UART 線接好；
// 先關閉佔用 COM port 的終端機軟體（PuTTY / TeraTerm 等）。
// 探測本身全部唯讀：不寫 NAND、不改 GPIO 方向或值、不刷機。
//
// 進階參數（命令列）：-port COM5  -baud 1152000  -script 路徑
// 同目錄放 cx10-probe.sh 時優先使用檔案版，否則用內嵌版。
package main

import (
	"bufio"
	"bytes"
	"crypto/md5"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.bug.st/serial"
	"golang.org/x/term"
)

//go:embed probe.sh
var embeddedScript []byte

const (
	promptMarker = "CX10PROMPT> "
	remoteB64    = "/tmp/cx10-probe.b64"
	remoteSh     = "/tmp/cx10-probe.sh"
	remoteLog    = "/tmp/cx10-probe.log"
	chunkSize    = 512
)

// portIface 是本程式用到的串口介面（真實 serial.Port 直接滿足）。
type portIface interface {
	Read(p []byte) (int, error)
	Write(p []byte) (int, error)
	SetReadTimeout(t time.Duration) error
	Close() error
}

// device 是 UART shell 通道：送命令、等 prompt marker、串流輸出。
type device struct {
	port    portIface
	buf     []byte
	session bytes.Buffer
}

func (d *device) readAvailable(wait time.Duration) []byte {
	_ = d.port.SetReadTimeout(200 * time.Millisecond)
	deadline := time.Now().Add(wait)
	var got []byte
	tmp := make([]byte, 4096)
	for time.Now().Before(deadline) {
		n, err := d.port.Read(tmp)
		if n > 0 {
			got = append(got, tmp[:n]...)
			d.buf = append(d.buf, tmp[:n]...)
		}
		if err != nil {
			break
		}
	}
	if len(got) > 0 {
		d.session.Write(got)
	}
	return got
}

// readUntil 讀到 needle 出現或逾時。回傳 (是否找到, needle 之前的文字)。
func (d *device) readUntil(needle string, timeout time.Duration, stream bool) (bool, string) {
	deadline := time.Now().Add(timeout)
	startLen := len(d.buf)
	printed := startLen
	for time.Now().Before(deadline) {
		if idx := bytes.Index(d.buf[startLen:], []byte(needle)); idx >= 0 {
			end := startLen + idx
			if stream && end > printed {
				fmt.Print(string(d.buf[printed:end]))
			}
			text := string(d.buf[startLen:end])
			d.buf = d.buf[end+len(needle):]
			return true, text
		}
		got := d.readAvailable(200 * time.Millisecond)
		if stream && len(got) > 0 {
			fmt.Print(string(got))
			printed = len(d.buf)
		}
	}
	text := string(d.buf[startLen:])
	d.buf = nil
	return false, text
}

func (d *device) sendLine(line string) {
	_, _ = d.port.Write([]byte(line + "\n"))
}

// cmd 送一條命令，等 prompt marker 回來，回傳命令輸出。
func (d *device) cmd(line string, timeout time.Duration) (string, error) {
	d.buf = nil
	d.sendLine(line)
	ok, text := d.readUntil(promptMarker, timeout, false)
	if !ok {
		return "", fmt.Errorf("命令逾時未回 prompt：%s", line)
	}
	return text, nil
}

var stdinReader = bufio.NewReader(os.Stdin)

func readConsoleLine() string {
	line, _ := stdinReader.ReadString('\n')
	return strings.TrimSpace(line)
}

// waitForShell 等裝置進到 shell：處理開機中、login prompt、已在 shell。
func waitForShell(d *device, timeout time.Duration) bool {
	fmt.Println("等待眼鏡 shell（若還在開機，請等它開完；畫面要亮著）...")
	deadline := time.Now().Add(timeout)
	d.sendLine("")
	lastData := time.Now()
	for time.Now().Before(deadline) {
		got := d.readAvailable(500 * time.Millisecond)
		if len(got) > 0 {
			lastData = time.Now()
			text := string(got)
			fmt.Print(text)
			if strings.Contains(text, "login:") {
				fmt.Print("\n裝置要求登入，帳號 [root]: ")
				user := readConsoleLine()
				if user == "" {
					user = "root"
				}
				d.sendLine(user)
				time.Sleep(500 * time.Millisecond)
				got2 := d.readAvailable(time.Second)
				if bytes.Contains(got2, []byte("assword")) {
					fmt.Print("密碼（無密碼直接 Enter）: ")
					pw, err := term.ReadPassword(int(os.Stdin.Fd()))
					fmt.Println()
					if err != nil {
						// 主控台不支援遮罩輸入時退回明文讀取
						d.sendLine(readConsoleLine())
					} else {
						d.sendLine(string(pw))
					}
				}
				lastData = time.Now()
				continue
			}
		}
		// 輸出安靜下來後，設定 prompt marker 確認在 shell
		if time.Since(lastData) > 2*time.Second {
			d.buf = nil
			d.sendLine("export PS1='" + promptMarker + "'")
			if ok, _ := d.readUntil(promptMarker, 5*time.Second, false); ok {
				fmt.Println("\n已進 shell。")
				return true
			}
			d.sendLine("")
			lastData = time.Now()
		}
	}
	return false
}

// transferScript base64 分段傳輸 + 解碼 + 大小/MD5 核對。
func transferScript(d *device, script []byte) bool {
	expectSize := len(script)
	sum := md5.Sum(script)
	expectMD5 := hex.EncodeToString(sum[:])
	b64 := base64.StdEncoding.EncodeToString(script)
	var chunks []string
	for i := 0; i < len(b64); i += chunkSize {
		end := i + chunkSize
		if end > len(b64) {
			end = len(b64)
		}
		chunks = append(chunks, b64[i:end])
	}

	out, err := d.cmd("command -v base64 || echo NO_BASE64", 15*time.Second)
	if err != nil {
		fmt.Println(err)
		return false
	}
	if strings.Contains(out, "NO_BASE64") {
		fmt.Println("裝置上沒有 base64 指令，無法自動傳輸。")
		fmt.Println("請改用 microSD 方式：把 cx10-probe.sh 放卡上，")
		fmt.Println("在 shell 跑 sh /usrdata/record/cx10-probe.sh")
		return false
	}

	sizeRe := regexp.MustCompile(`\d+`)
	md5Re := regexp.MustCompile(`\b[0-9a-f]{32}\b`)
	for attempt := 1; attempt <= 2; attempt++ {
		fmt.Printf("傳輸 cx10-probe.sh（%d bytes，%d 段，第 %d 次）...\n",
			expectSize, len(chunks), attempt)
		failed := false
		for i, chunk := range chunks {
			redir := ">>"
			if i == 0 {
				redir = ">"
			}
			if _, err := d.cmd(fmt.Sprintf("echo '%s' %s %s", chunk, redir, remoteB64),
				10*time.Second); err != nil {
				fmt.Println(err)
				failed = true
				break
			}
		}
		if failed {
			continue
		}
		if _, err := d.cmd("base64 -d "+remoteB64+" > "+remoteSh, 15*time.Second); err != nil {
			fmt.Println(err)
			continue
		}
		sizeOut, _ := d.cmd("wc -c < "+remoteSh, 15*time.Second)
		gotSize := -1
		if m := sizeRe.FindString(sizeOut); m != "" {
			gotSize, _ = strconv.Atoi(m)
		}
		md5Out, _ := d.cmd("md5sum "+remoteSh+" 2>/dev/null || echo NO_MD5", 15*time.Second)
		gotMD5 := md5Re.FindString(md5Out)
		fmt.Printf("  裝置端大小：%d（預期 %d）\n", gotSize, expectSize)
		if gotMD5 != "" {
			fmt.Printf("  裝置端 MD5：%s（預期 %s）\n", gotMD5, expectMD5)
		}
		if gotSize == expectSize && (gotMD5 == "" || gotMD5 == expectMD5) {
			fmt.Println("傳輸核對通過。")
			return true
		}
		if attempt == 1 {
			fmt.Println("核對不符，重傳一次...")
		} else {
			fmt.Println("核對不符，放棄。")
		}
	}
	return false
}

func exeDir() string {
	exe, err := os.Executable()
	if err != nil {
		wd, _ := os.Getwd()
		return wd
	}
	return filepath.Dir(exe)
}

func loadScript(explicit string) ([]byte, string) {
	candidates := []string{}
	if explicit != "" {
		candidates = append(candidates, explicit)
	}
	candidates = append(candidates,
		filepath.Join(exeDir(), "cx10-probe.sh"),
		"cx10-probe.sh")
	for _, p := range candidates {
		if data, err := os.ReadFile(p); err == nil {
			return data, p
		}
	}
	return embeddedScript, "內嵌版本"
}

func pickPort(flagPort string) string {
	if flagPort != "" {
		return flagPort
	}
	ports, err := serial.GetPortsList()
	if err == nil && len(ports) > 0 {
		for _, p := range ports {
			if strings.EqualFold(p, "COM23") {
				return p
			}
		}
		if len(ports) == 1 {
			return ports[0]
		}
		fmt.Println("找到多個串口：", strings.Join(ports, ", "))
		fmt.Print("請輸入眼鏡的 COM port（直接 Enter 用第一個）: ")
		choice := readConsoleLine()
		if choice != "" {
			return choice
		}
		return ports[0]
	}
	return "COM23"
}

type options struct {
	port    string
	baud    int
	script  string
	out     string
	timeout int
	bootlog bool
	probe   bool
}

func openPort(opts options) (serial.Port, string, error) {
	portName := pickPort(opts.port)
	mode := &serial.Mode{
		BaudRate: opts.baud,
		DataBits: 8,
		Parity:   serial.NoParity,
		StopBits: serial.OneStopBit,
	}
	ser, err := serial.Open(portName, mode)
	if err != nil {
		return nil, portName, err
	}
	fmt.Printf("已連上 %s @ %d 8N1\n", portName, opts.baud)
	return ser, portName, nil
}

func runProbe(opts options) int {
	script, source := loadScript(opts.script)
	fmt.Printf("探測腳本來源：%s（%d bytes）\n", source, len(script))

	ser, portName, err := openPort(opts)
	if err != nil {
		fmt.Printf("無法開啟 %s：%v\n", portName, err)
		fmt.Println("檢查：眼鏡已開機、UART 線接好、終端機軟體已關閉" +
			"（COM port 被佔用）、port 號正確。")
		return 1
	}

	dev := &device{port: ser}
	echoOff := false
	defer func() {
		if echoOff {
			dev.sendLine("stty echo")
			time.Sleep(300 * time.Millisecond)
		}
		_ = ser.Close()
	}()

	if !waitForShell(dev, 120*time.Second) {
		fmt.Println("等不到 shell。檢查：眼鏡是否開機完成、畫面亮著、" +
			"TX/RX 是否接反、電平是否 1.8V、baud 是否正確。")
		return 1
	}

	if _, err := dev.cmd("stty -echo", 15*time.Second); err != nil {
		fmt.Println(err)
		return 1
	}
	echoOff = true

	if !transferScript(dev, script) {
		return 1
	}

	fmt.Print("\n開始探測（輸出即時顯示，約一分鐘）...\n\n")
	dev.buf = nil
	dev.sendLine("sh " + remoteSh + " " + remoteLog + "; echo PROBE_EXIT=$?")
	ok, output := dev.readUntil(promptMarker,
		time.Duration(opts.timeout)*time.Second, true)
	if !ok {
		fmt.Printf("\n探測逾時（%d 秒），已收到部分輸出。\n", opts.timeout)
	}

	outPath := opts.out
	if outPath == "" {
		outPath = filepath.Join(exeDir(),
			"cx10-probe-result-"+time.Now().Format("20060102-150405")+".log")
	}
	if err := os.WriteFile(outPath, dev.session.Bytes(), 0644); err != nil {
		fmt.Println("log 存檔失敗：", err)
	} else {
		abs, _ := filepath.Abs(outPath)
		fmt.Println("\n完整輸出已存：", abs)
	}

	if idx := strings.LastIndex(output, "摘要"); idx >= 0 {
		fmt.Println("\n----- 摘要 -----")
		fmt.Println(strings.TrimSpace(output[idx:]))
	}
	fmt.Println("\n請把 log 檔內容整段貼回，並人工補兩句：" +
		"頭追是否正常、AV-in 是否有作用。")
	return 0
}

// 開機 log 擷取的結束條件（測試可調整）
var (
	bootLogQuiet   = 5 * time.Second   // login 出現後安靜這麼久就結束
	bootLogTimeout = 180 * time.Second // 總擷取上限
)

// captureBootLog 被動擷取開機輸出：全程不送任何字元到裝置
// （避免打斷 U-Boot 倒數），直到 login 提示出現且輸出安靜，
// 或逾時，或使用者按 Enter 提前結束。回傳擷取到的完整文字。
func captureBootLog(d *device, stop <-chan struct{}) string {
	var captured bytes.Buffer
	deadline := time.Now().Add(bootLogTimeout)
	lastData := time.Now()
	sawLogin := false
	for time.Now().Before(deadline) {
		select {
		case <-stop:
			return captured.String()
		default:
		}
		got := d.readAvailable(300 * time.Millisecond)
		if len(got) > 0 {
			lastData = time.Now()
			captured.Write(got)
			fmt.Print(string(got))
			if bytes.Contains(captured.Bytes(), []byte("login:")) {
				sawLogin = true
			}
		}
		if sawLogin && time.Since(lastData) > bootLogQuiet {
			break
		}
		// 沒看到 login 但長時間完全沒輸出：多半沒上電或接錯
		if captured.Len() == 0 && time.Since(lastData) > 60*time.Second {
			fmt.Println("\n（60 秒沒有任何輸出：確認眼鏡已上電、" +
				"UART 線接好、TX/RX 未接反。）")
			break
		}
	}
	return captured.String()
}

var bootLogKeyRe = regexp.MustCompile(
	`(?i)linux version|memory:|dram|ddr|mtd|nand|spi-nand|partition|` +
		`mpu|invensense|adv7280|i2c|bridge|gm8827|mmc|kernel command line|` +
		`cpu:|machine model|of:|clk|pwm|gpio`)

// keyLines 從 boot log 挑出與移植相關的關鍵行。
func keyLines(log string) []string {
	var out []string
	for _, line := range strings.Split(log, "\n") {
		line = strings.TrimRight(line, "\r")
		if bootLogKeyRe.MatchString(line) {
			out = append(out, line)
		}
	}
	return out
}

func runBootLog(opts options) int {
	ser, portName, err := openPort(opts)
	if err != nil {
		fmt.Printf("無法開啟 %s：%v\n", portName, err)
		fmt.Println("檢查：UART 線接好、終端機軟體已關閉" +
			"（COM port 被佔用）、port 號正確。")
		return 1
	}
	defer func() { _ = ser.Close() }()
	dev := &device{port: ser}

	fmt.Println("\n開機 log 擷取（免登入，全程不送任何指令到眼鏡）")
	fmt.Println("步驟：")
	fmt.Println("  1. 先將眼鏡斷電（拔掉電源）")
	fmt.Println("  2. 回到這裡按 Enter")
	fmt.Println("  3. 立刻將眼鏡上電，程式會自動錄完整開機過程")
	fmt.Println("錄到 login 提示且輸出安靜後自動結束；也可按 Enter 提前結束。")
	fmt.Print("\n眼鏡已斷電後，按 Enter 開始擷取...")
	_ = readConsoleLine()
	// 清掉斷電前殘留的緩衝，確保錄到的是這次開機
	dev.buf = nil
	dev.readAvailable(300 * time.Millisecond)
	dev.session.Reset()
	fmt.Println("擷取中，請上電...")

	stop := make(chan struct{})
	go func() {
		_, _ = stdinReader.ReadString('\n')
		close(stop)
	}()
	log := captureBootLog(dev, stop)

	outPath := opts.out
	if outPath == "" {
		outPath = filepath.Join(exeDir(),
			"cx10-bootlog-"+time.Now().Format("20060102-150405")+".log")
	}
	if err := os.WriteFile(outPath, []byte(log), 0644); err != nil {
		fmt.Println("log 存檔失敗：", err)
	} else {
		abs, _ := filepath.Abs(outPath)
		fmt.Printf("\n開機 log 已存：%s（%d bytes）\n", abs, len(log))
	}

	keys := keyLines(log)
	if len(keys) > 0 {
		fmt.Println("\n----- 關鍵行摘要 -----")
		for _, line := range keys {
			fmt.Println(line)
		}
	}
	fmt.Println("\n請把 log 檔內容整段貼回。")
	return 0
}

func main() {
	var opts options
	flag.StringVar(&opts.port, "port", "", "串口（預設自動找，優先 COM23）")
	flag.IntVar(&opts.baud, "baud", 1152000, "baud rate（預設 1152000）")
	flag.StringVar(&opts.script, "script", "",
		"cx10-probe.sh 路徑（預設找同目錄，找不到用內嵌版）")
	flag.StringVar(&opts.out, "out", "", "結果 log 路徑（預設存 .exe 同目錄）")
	flag.IntVar(&opts.timeout, "timeout", 300, "探測執行逾時秒數（預設 300）")
	flag.BoolVar(&opts.bootlog, "bootlog", false, "開機 log 擷取模式（免登入）")
	flag.BoolVar(&opts.probe, "probe", false, "完整探測模式（需登入）")
	flag.Parse()

	code := 0
	switch {
	case opts.bootlog:
		code = runBootLog(opts)
	case opts.probe:
		code = runProbe(opts)
	default:
		// 雙擊執行：選單（直接 Enter = 開機 log 擷取，免登入）
		fmt.Println("CX10 實機量測")
		fmt.Println("  1. 完整探測（需登入帳密）")
		fmt.Println("  2. 開機 log 擷取（免登入）")
		fmt.Print("請選擇 [2]: ")
		if readConsoleLine() == "1" {
			code = runProbe(opts)
		} else {
			code = runBootLog(opts)
		}
	}
	// 雙擊執行（無參數）時停住視窗，讓使用者看完結果
	if len(os.Args) <= 1 {
		fmt.Print("\n按 Enter 關閉視窗...")
		_, _ = stdinReader.ReadString('\n')
	}
	os.Exit(code)
}
