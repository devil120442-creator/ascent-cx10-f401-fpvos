// cx10-link-diag-fetch: one-click fetch of the lou-base r44 link
// diagnostic log (read-only, no YES/y).
//
// Goggles on USB, double-click: SSH 192.168.3.1 root/root (public
// fpvOS default), collect ar8030: diag lines (chunked, sentinel
// checked, truncated output auto re-read), rcS boot uptime lines,
// paired count lines and the kestrel log tail into one file next to
// the exe, then print a summary. No writes to the device.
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
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

type runner interface {
	run(cmd string) (string, error)
}

// runChecked wraps cmd with an end sentinel; missing sentinel means
// the SSH output was truncated, so re-read (read-only, safe).
func runChecked(r runner, cmd string, log io.Writer) (string, error) {
	wrapped := "{ " + cmd + "; }; echo __CX10_END_RC=$?"
	for attempt := 1; attempt <= 5; attempt++ {
		out, err := r.run(wrapped)
		if idx := strings.LastIndex(out, "__CX10_END_RC="); idx >= 0 {
			return out[:idx], nil
		}
		fmt.Fprintf(log, "retry %d (err=%v)\n", attempt, err)
		time.Sleep(600 * time.Millisecond)
	}
	return "", fmt.Errorf("output incomplete x5: %s", cmd)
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

const kestrelLog = "/run/kestrel-gnd/current.log"

func section(r runner, log io.Writer, title, cmd string) string {
	fmt.Fprintf(log, "\n== %s\n$ %s\n", title, cmd)
	out, err := runChecked(r, cmd, log)
	if err != nil {
		fmt.Fprintf(log, "(failed: %v)\n", err)
		return ""
	}
	fmt.Fprint(log, out)
	if out != "" && !strings.HasSuffix(out, "\n") {
		fmt.Fprintln(log)
	}
	return out
}

var (
	reDiagCount  = regexp.MustCompile(`(?m)^DIAG_COUNT=(\d+)`)
	reDmesgCount = regexp.MustCompile(`(?m)^DMESG_COUNT=(\d+)`)
	rePeerIdx    = regexp.MustCompile(`peer=(\d+)/(\d+)`)
	rePairedN    = regexp.MustCompile(`paired air units count=(\d+)`)
)

func summarize(diag, paired, boot, i2cDmesg string) string {
	lines := strings.Count(strings.TrimSpace(diag), "\n") + 1
	if strings.TrimSpace(diag) == "" {
		lines = 0
	}
	peers := map[string]bool{}
	for _, m := range rePeerIdx.FindAllStringSubmatch(diag, -1) {
		peers[m[1]] = true
	}
	peerList := make([]string, 0, len(peers))
	for p := range peers {
		peerList = append(peerList, p)
	}
	sort.Strings(peerList)
	count := func(sub string) int { return strings.Count(diag, sub) }
	var b strings.Builder
	fmt.Fprintf(&b, "diag lines: %d\n", lines)
	fmt.Fprintf(&b, "peer idx seen: %s\n", strings.Join(peerList, ","))
	fmt.Fprintf(&b, "first video: %d, reopen: %d, handshake: %d, silent_check: %d\n",
		count("first video"), count("reopen"), count("handshake"), count("silent"))
	fmt.Fprintf(&b, "paired lines: %d\n", strings.Count(strings.TrimSpace(paired), "\n")+boolInt(strings.TrimSpace(paired) != ""))
	if m := rePairedN.FindAllStringSubmatch(paired, -1); len(m) > 0 {
		fmt.Fprintf(&b, "paired count (last): %s\n", m[len(m)-1][1])
	}
	fmt.Fprintf(&b, "boot segment lines: %d\n", strings.Count(boot, "cx10-diag boot"))
	fmt.Fprintf(&b, "dmesg i2c/deferred lines: %d\n", strings.Count(strings.TrimSpace(i2cDmesg), "\n")+boolInt(strings.TrimSpace(i2cDmesg) != ""))
	if lines == 0 {
		b.WriteString(msgNoDiag + "\n")
	}
	return b.String()
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func main() {
	host := flag.String("host", "192.168.3.1", "device address")
	flag.Parse()
	code := run(*host, os.Stdout)
	fmt.Println(msgPressEnter)
	bufio.NewReader(os.Stdin).ReadString('\n')
	os.Exit(code)
}

func run(host string, console io.Writer) int {
	fmt.Fprintln(console, "========================================")
	fmt.Fprintln(console, msgTitle)
	fmt.Fprintln(console, msgReadOnly)
	fmt.Fprintln(console, "========================================")
	exe, _ := os.Executable()
	logName := filepath.Join(filepath.Dir(exe),
		"cx10-link-diag-"+time.Now().Format("20060102-150405")+".log")
	logFile, err := os.Create(logName)
	if err != nil {
		fmt.Fprintf(console, "log create failed: %v\n", err)
		return 1
	}
	defer logFile.Close()
	log := io.MultiWriter(console, logFile)
	fmt.Fprintf(log, "log: %s\n", logName)

	addr := net.JoinHostPort(host, "22")
	deadline := time.Now().Add(120 * time.Second)
	for {
		conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
		if err == nil {
			conn.Close()
			break
		}
		if time.Now().After(deadline) {
			fmt.Fprintln(log, msgNoConnect)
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
	var client *ssh.Client
	for attempt := 1; attempt <= 20; attempt++ {
		client, err = ssh.Dial("tcp", addr, cfg)
		if err == nil {
			break
		}
		fmt.Fprintf(log, "SSH retry %d (err=%v)\n", attempt, err)
		time.Sleep(2 * time.Second)
	}
	if err != nil {
		fmt.Fprintf(log, "SSH failed: %v\n", err)
		return 1
	}
	defer client.Close()
	r := sshRunner{client}

	section(r, log, "model/uptime", "cat /proc/device-tree/model 2>/dev/null; echo; uptime; ls -la /run/kestrel-gnd/ 2>&1; wc -c -l "+kestrelLog+" 2>&1")
	// r49 deferred_probe_timeout=1 had no effect; verify the parameter
	// actually reached the kernel (U-Boot env may override DTB bootargs).
	section(r, log, "kernel cmdline / DTB bootargs",
		"echo '--- /proc/cmdline:'; cat /proc/cmdline 2>&1; echo; echo '--- /proc/device-tree/chosen/bootargs:'; cat /proc/device-tree/chosen/bootargs 2>&1; echo")
	paired := section(r, log, "paired", "grep -ai 'paired' "+kestrelLog+" 2>/dev/null | tail -20")
	// r47+: rcS writes segment lines to /run/cx10-boot.log (tmpfs);
	// older builds only echoed to console, so keep the grep fallback.
	boot := section(r, log, "rcS boot uptime",
		"cat /run/cx10-boot.log 2>/dev/null; grep -a 'cx10-diag boot' /var/log/messages "+kestrelLog+" 2>/dev/null; dmesg 2>/dev/null | grep -a 'cx10-diag boot'")
	// i2c late-appearance diagnosis (r48: /dev/i2c-1 and /dev/i2c-4
	// only appeared at uptime 23.66s): distinguish driver probe
	// deferred vs module loaded late vs mdev node created late.
	i2cDmesg := section(r, log, "dmesg i2c/deferred probe",
		"dmesg 2>/dev/null | grep -aiE 'i2c|deferred|probe of .* failed|regulator|pinctrl' | head -300")
	// Full dmesg in chunks of 300 lines (SSH truncation guard), so the
	// event that finally triggers i2c probe around uptime 23.6s is visible.
	dmesgCount := section(r, log, "dmesg count", "echo DMESG_COUNT=$(dmesg 2>/dev/null | wc -l)")
	dtotal := 0
	if m := reDmesgCount.FindStringSubmatch(dmesgCount); m != nil {
		dtotal, _ = strconv.Atoi(m[1])
	}
	for start := 1; start <= dtotal; start += 300 {
		end := start + 299
		section(r, log, fmt.Sprintf("dmesg full %d-%d", start, end),
			fmt.Sprintf("dmesg 2>/dev/null | sed -n '%d,%dp'", start, end))
	}
	section(r, log, "devices_deferred",
		"ls -la /sys/kernel/debug/ 2>&1 | head -20; echo ---; cat /sys/kernel/debug/devices_deferred 2>&1; echo ---; mount | grep -i debugfs")
	section(r, log, "lsmod", "lsmod 2>&1; echo ---; grep -aiE 'i2c|pinctrl|regulator' /proc/modules 2>/dev/null")
	section(r, log, "i2c sysfs/dev nodes",
		"ls -la /sys/bus/i2c/devices/ 2>&1; echo ---; for d in /sys/bus/i2c/devices/*; do echo \"$d -> $(readlink $d 2>/dev/null) name=$(cat $d/name 2>/dev/null)\"; done; echo ---; ls -la /dev/i2c* 2>&1; echo ---; ls /sys/bus/i2c/drivers/ 2>&1")

	// Diag lines in chunks of 200 so one SSH reply stays small.
	countOut := section(r, log, "diag count",
		"echo DIAG_COUNT=$(grep -ac 'ar8030: diag' "+kestrelLog+" 2>/dev/null)")
	total := 0
	if m := reDiagCount.FindStringSubmatch(countOut); m != nil {
		total, _ = strconv.Atoi(m[1])
	}
	var diag strings.Builder
	const chunk = 200
	for start := 1; start <= total; start += chunk {
		end := start + chunk - 1
		out := section(r, log, fmt.Sprintf("ar8030 diag %d-%d", start, end),
			fmt.Sprintf("grep -a 'ar8030: diag' %s 2>/dev/null | sed -n '%d,%dp'", kestrelLog, start, end))
		diag.WriteString(out)
	}
	section(r, log, "kestrel log tail", "tail -200 "+kestrelLog+" 2>/dev/null")
	section(r, log, "ar8030 logs", "for f in /var/log/ar8030-boot.log /var/log/ar8030-chip.log; do echo \"--- $f:\"; tail -n 60 $f 2>&1; done")

	fmt.Fprintf(log, "\n== %s\n%s", msgSummary, summarize(diag.String(), paired, boot, i2cDmesg))
	fmt.Fprintf(log, "\n%s %s\n", msgDone, logName)
	return 0
}
