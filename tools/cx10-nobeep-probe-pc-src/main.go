// cx10-nobeep-probe: one-click probe for the CX10 occasionally
// powering on with no beep and no boot.
//
// The failure leaves nothing to SSH into, so the tool watches from
// before power-on: UART output (1152000, passive, read-only) and the
// USB-network SSH port, cycle after cycle, until a no-boot is caught.
// Each cycle is classified by how far it got (nothing / U-Boot /
// kernel / init / booted), which is what separates a power-side fault
// from a boot-chain hang. On a successful cycle it also grabs bounded
// boot evidence over SSH (uptime, dmesg head/tail, kestrel log head,
// SD log listing) for comparison. Read-only on the device; candidate,
// not hardware-confirmed.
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
	"sync"
	"time"

	"go.bug.st/serial"
	"golang.org/x/crypto/ssh"
)

const (
	sshAddr     = "192.168.3.1:22"
	uartBaud    = 1152000
	watchWindow = 45 * time.Second
	cmdTimeout  = 12 * time.Second
)

// --- boot stage classification (pure, tested) ---

type bootStage int

const (
	stageNone bootStage = iota
	stageUBoot
	stageKernel
	stageInit
	stageBooted
)

func (s bootStage) String() string {
	switch s {
	case stageUBoot:
		return "uboot"
	case stageKernel:
		return "kernel"
	case stageInit:
		return "init"
	case stageBooted:
		return "booted"
	}
	return "none"
}

// classifyUART: how far a cycle's UART capture got. Markers are the
// stock/lou-base boot chain's own words; the furthest stage seen wins.
func classifyUART(data []byte) bootStage {
	if len(bytes.TrimSpace(data)) == 0 {
		return stageNone
	}
	stage := stageUBoot // any output at all is past the ROM/power stage
	for _, m := range []string{"Starting kernel", "Linux version", "Kernel command line"} {
		if bytes.Contains(data, []byte(m)) {
			stage = stageKernel
		}
	}
	for _, m := range []string{"Please press Enter to activate this console", "login:",
		"fpvOS AR9311 NAND recovery", "Run /init", "Freeing unused kernel"} {
		if bytes.Contains(data, []byte(m)) {
			stage = stageInit
		}
	}
	return stage
}

func verdict(stage bootStage, sshUp bool, uartBytes int) string {
	if sshUp {
		if uartBytes == 0 {
			return msgVerdictOKNoUART
		}
		return msgVerdictOK
	}
	switch stage {
	case stageNone:
		return msgVerdictNone
	case stageUBoot:
		return msgVerdictUBoot
	case stageKernel:
		return msgVerdictKernel
	default:
		return msgVerdictInit
	}
}

// pickUARTPort: flag first, then COM23, then the first port.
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
	return ""
}

// --- SSH evidence (bounded, sentinel-checked like the diag tools) ---

type runner interface{ run(cmd string) (string, error) }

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
	done := make(chan error, 1)
	go func() { done <- sess.Run(cmd) }()
	select {
	case err := <-done:
		return buf.String(), err
	case <-time.After(cmdTimeout):
		sess.Close()
		return buf.String(), fmt.Errorf("command timeout after %s", cmdTimeout)
	}
}

func runChecked(r runner, cmd string, log io.Writer) string {
	wrapped := "{ " + cmd + "; }; echo __CX10_END_RC=$?"
	for attempt := 1; attempt <= 5; attempt++ {
		out, err := r.run(wrapped)
		if idx := strings.LastIndex(out, "__CX10_END_RC="); idx >= 0 {
			return out[:idx]
		}
		fmt.Fprintf(log, "retry %d (err=%v)\n", attempt, err)
		if err != nil && strings.Contains(err.Error(), "command timeout") && attempt >= 2 {
			break
		}
		time.Sleep(600 * time.Millisecond)
	}
	return "(output incomplete x5)\n"
}

func section(r runner, log io.Writer, title, cmd string) {
	fmt.Fprintf(log, "\n== %s\n$ %s\n", title, cmd)
	out := runChecked(r, cmd, log)
	fmt.Fprint(log, out)
	if out != "" && !strings.HasSuffix(out, "\n") {
		fmt.Fprintln(log)
	}
}

func grabEvidence(log io.Writer) {
	cfg := &ssh.ClientConfig{
		User:            "root",
		Auth:            []ssh.AuthMethod{ssh.Password("root")},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         5 * time.Second,
	}
	var client *ssh.Client
	var err error
	for i := 0; i < 10; i++ {
		client, err = ssh.Dial("tcp", sshAddr, cfg)
		if err == nil {
			break
		}
		time.Sleep(time.Second)
	}
	if err != nil {
		fmt.Fprintf(log, "(SSH dial failed: %v)\n", err)
		return
	}
	defer client.Close()
	r := sshRunner{client}
	section(r, log, "identity/uptime",
		"cat /proc/device-tree/model 2>/dev/null; echo; uptime; date; cat /proc/cmdline")
	section(r, log, "dmesg head", "dmesg 2>/dev/null | head -40")
	section(r, log, "dmesg tail", "dmesg 2>/dev/null | tail -40")
	section(r, log, "kestrel log head", "head -40 /run/kestrel-gnd/current.log 2>/dev/null")
	section(r, log, "SD logs (newest 8)",
		"ls -lt /mnt/sd/fpvos/recordings/fpvOS_*.log 2>/dev/null | head -8; ls -lt /mnt/sd/fpvOS_*.log 2>/dev/null | head -8")
	section(r, log, "i2c/rtc/persist",
		"ls /dev/i2c-* 2>/dev/null; mount | grep -E 'persist|sd' ; ls /persist/fpvos 2>/dev/null | head")
}

// --- one watch cycle ---

type cycleResult struct {
	n         int
	stage     bootStage
	sshUp     bool
	sshAt     time.Duration
	uartAt    time.Duration // -1: never
	uartBytes int
	symptoms  string
}

func watchCycle(n int, uartFlag string, log io.Writer, console io.Writer) cycleResult {
	res := cycleResult{n: n, uartAt: -1}
	// UART passive capture.
	var mu sync.Mutex
	var captured bytes.Buffer
	uartDone := make(chan struct{})
	ports, _ := serial.GetPortsList()
	portName := pickUARTPort(uartFlag, ports)
	if portName == "" {
		fmt.Fprintf(console, msgUARTOff+"\n", fmt.Errorf("none listed"))
		fmt.Fprintf(log, msgUARTOff+"\n", fmt.Errorf("none listed"))
		close(uartDone)
	} else if p, err := serial.Open(portName, &serial.Mode{
		BaudRate: uartBaud, DataBits: 8, Parity: serial.NoParity, StopBits: serial.OneStopBit,
	}); err != nil {
		fmt.Fprintf(console, msgUARTOff+"\n", err)
		fmt.Fprintf(log, msgUARTOff+"\n", err)
		close(uartDone)
	} else {
		fmt.Fprintf(console, msgUARTOn+"\n", portName)
		fmt.Fprintf(log, msgUARTOn+"\n", portName)
		_ = p.SetReadTimeout(200 * time.Millisecond)
		go func() {
			defer close(uartDone)
			defer p.Close()
			tmp := make([]byte, 4096)
			deadline := time.Now().Add(watchWindow + 5*time.Second)
			for time.Now().Before(deadline) {
				nr, err := p.Read(tmp)
				if nr > 0 {
					mu.Lock()
					if captured.Len() == 0 {
						res.uartAt = time.Since(cycleStart)
						fmt.Fprintf(console, msgFirstUART+"\n", res.uartAt.Seconds())
					}
					captured.Write(tmp[:nr])
					mu.Unlock()
				}
				if err != nil {
					return
				}
			}
		}()
	}

	cycleStart = time.Now()
	fmt.Fprintln(console, msgWatching)
	fmt.Fprintf(log, "\n===== cycle %d watch start %s =====\n", n, cycleStart.Format("15:04:05"))
	// Poll SSH port; a stale previous boot must not count, so the user
	// powers on after Enter and we require the port to have been down
	// at watch start or to come up during the window. If it is already
	// up at start (previous cycle not powered off), say so in the log.
	downSeen := false
	for time.Since(cycleStart) < watchWindow {
		conn, err := net.DialTimeout("tcp", sshAddr, 800*time.Millisecond)
		if err != nil {
			downSeen = true
		} else {
			conn.Close()
			if downSeen {
				res.sshUp = true
				res.sshAt = time.Since(cycleStart)
				fmt.Fprintf(console, msgFirstTCP+"\n", res.sshAt.Seconds())
				break
			}
			fmt.Fprintln(log, "(SSH already up at watch start - previous boot still on? power off fully between cycles)")
			downSeen = true // count the next up after a down, or time out
			// keep watching: only a down->up transition counts
			for time.Since(cycleStart) < watchWindow {
				c2, e2 := net.DialTimeout("tcp", sshAddr, 800*time.Millisecond)
				if e2 != nil {
					break
				}
				c2.Close()
				time.Sleep(500 * time.Millisecond)
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	// Let UART flush a little past the SSH moment / window end.
	time.Sleep(2 * time.Second)
	mu.Lock()
	data := append([]byte(nil), captured.Bytes()...)
	mu.Unlock()
	res.uartBytes = len(data)
	res.stage = classifyUART(data)
	if res.sshUp {
		res.stage = stageBooted
		fmt.Fprintf(console, msgBootOK+"\n", n, res.sshAt.Seconds())
		fmt.Fprintf(log, msgBootOK+"\n", n, res.sshAt.Seconds())
	} else {
		fmt.Fprintf(console, msgBootFail+"\n", n)
		fmt.Fprintf(log, msgBootFail+"\n", n)
	}
	fmt.Fprintf(log, "stage=%s uart_bytes=%d uart_first=%v ssh_up=%v ssh_at=%v\n",
		res.stage, res.uartBytes, res.uartAt, res.sshUp, res.sshAt)
	fmt.Fprintln(console, verdict(res.stage, res.sshUp, res.uartBytes))
	fmt.Fprintln(log, verdict(res.stage, res.sshUp, res.uartBytes))
	if len(data) > 0 {
		fmt.Fprintf(log, "\n-- UART capture cycle %d (%d bytes) --\n", n, len(data))
		log.Write(data)
		if !bytes.HasSuffix(data, []byte("\n")) {
			fmt.Fprintln(log)
		}
		fmt.Fprintf(log, "-- end UART cycle %d --\n", n)
	}
	if res.sshUp {
		grabEvidence(log)
	}
	<-uartDoneOrTimeout(uartDone)
	return res
}

var cycleStart time.Time

func uartDoneOrTimeout(done chan struct{}) chan struct{} {
	// The UART goroutine ends on its own deadline; do not block the
	// next cycle on it beyond a short grace.
	out := make(chan struct{})
	go func() {
		select {
		case <-done:
		case <-time.After(6 * time.Second):
		}
		close(out)
	}()
	return out
}

func main() {
	uartFlag := flag.String("uart-port", "", "UART COM port (default auto, COM23 preferred)")
	flag.Parse()

	exe, _ := os.Executable()
	dir := filepath.Dir(exe)
	if dir == "" {
		dir = "."
	}
	logName := filepath.Join(dir, "cx10-nobeep-probe-"+time.Now().Format("20060102-150405")+".log")
	logFile, err := os.Create(logName)
	if err != nil {
		fmt.Println(err)
		return
	}
	defer logFile.Close()
	log := io.MultiWriter(logFile)
	console := os.Stdout

	fmt.Fprintln(console, msgTitle)
	fmt.Fprintln(console, msgIntro)
	fmt.Fprintln(log, msgTitle)
	fmt.Fprintln(log, "log:", logName)

	reader := bufio.NewReader(os.Stdin)
	var results []cycleResult
	for n := 1; ; n++ {
		fmt.Fprintf(console, msgCycleStart+"\n", n)
		line, _ := reader.ReadString('\n')
		if strings.EqualFold(strings.TrimSpace(line), "q") {
			break
		}
		res := watchCycle(n, *uartFlag, log, console)
		if !res.sshUp {
			fmt.Fprintln(console, msgAskSymptoms)
			s, _ := reader.ReadString('\n')
			res.symptoms = strings.TrimSpace(s)
			fmt.Fprintf(log, "symptoms cycle %d: %s\n", n, res.symptoms)
		}
		results = append(results, res)
	}
	ok, fail := 0, 0
	fmt.Fprintf(console, "\n%s: %d cycles\n", msgSummary, len(results))
	fmt.Fprintf(log, "\n%s: %d cycles\n", msgSummary, len(results))
	for _, r := range results {
		line := fmt.Sprintf("cycle %d: stage=%s ssh_up=%v uart_bytes=%d symptoms=%q",
			r.n, r.stage, r.sshUp, r.uartBytes, r.symptoms)
		fmt.Fprintln(console, line)
		fmt.Fprintln(log, line)
		if r.sshUp {
			ok++
		} else {
			fail++
		}
	}
	fmt.Fprintf(console, "boot ok %d / no-boot %d\n", ok, fail)
	fmt.Fprintf(log, "boot ok %d / no-boot %d\n", ok, fail)
	fmt.Fprintln(console, msgDone, logName)
	fmt.Fprint(console, msgPressEnter)
	_, _ = reader.ReadString('\n')
}
