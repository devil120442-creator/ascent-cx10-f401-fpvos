// cx10-black-diag2: CX10 r18-calib black-screen diagnostic (read-only).
//
// SSH (192.168.3.1, root/root = public fpvOS default) collects:
// i2c adapter/dev nodes, LCD bias regs (i2c-4 0x3e), panel ADC
// (i2c-1 0x54), hwmon in0/temp, DT vin props, kestrel panel log,
// dmesg vin/i2c lines, protemp/ADC regs via devmem READ only.
// No writes to the device. Sentinel-checked, truncated output
// auto re-read (read-only queries, safe to repeat).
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

type runner interface {
	run(cmd string) (string, error)
}

func runChecked(r runner, cmd string, log io.Writer) (string, error) {
	wrapped := "{ " + cmd + ";}; echo __CX10_END_RC=$?"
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

var diagCmds = []struct{ title, cmd string }{
	{"model/uptime/version", "cat /proc/device-tree/model; echo; uptime; cat /etc/os-release /etc/fpvos-version 2>/dev/null; ls -la /usr/bin/kestrel* /opt/kestrel 2>&1 | head -30; md5sum /usr/bin/kestrel-gnd /usr/bin/kestrel-hud 2>/dev/null"},
	{"kestrel run dir", "ls -laR /run/kestrel-gnd 2>&1 | head -60; ps aux 2>/dev/null || ps"},
	{"kestrel log FULL", "cat /run/kestrel-gnd/current.log 2>/dev/null"},
	{"kestrel log prev", "ls -la /run/kestrel-gnd/*.log* /var/log/kestrel* 2>/dev/null; for f in /run/kestrel-gnd/previous.log /run/kestrel-gnd/current.log.1; do [ -f $f ] && echo ==$f && cat $f; done"},
	{"settings contents", "for f in /var/lib/kestrel/receiver.conf /var/lib/kestrel/ui.conf /var/lib/kestrel/screen-clock-ppb /mnt/sd/fpvos/kestrel/receiver.conf /mnt/sd/fpvos/kestrel/ui.conf /persist/fpvos/radio-fw /etc/default/ar9311-radio; do echo ==$f; cat $f 2>&1; echo; done"},
	{"settings listing all", "ls -la /var/lib/kestrel/ /mnt/sd/fpvos/ /mnt/sd/fpvos/kestrel* /persist/ /persist/fpvos/ 2>&1; find /persist /mnt/sd/fpvos -maxdepth 3 -type f 2>/dev/null | head -60; mount | grep -E 'persist|kestrel|sd|var'"},
	{"core/segfault", "cat /proc/sys/kernel/core_pattern; ls -la /tmp/core* /var/lib/kestrel/core* /mnt/sd/core* ./core* 2>&1; dmesg 2>/dev/null | grep -iE 'segfault|kestrel|signal|oom|killed' | tail -30; grep -a -iE 'segfault|signal 11' /var/log/messages 2>/dev/null | tail -20"},
	{"mem/df", "free; df -h; cat /proc/meminfo | head -5"},
	{"hud/ipc", "ls -la /tmp/*.sock /run/*.sock /run/kestrel-gnd/* 2>&1; netstat -lnp 2>/dev/null | head -20; ls /dev/video* /dev/arlink* 2>&1"},
	{"dmesg tail", "dmesg 2>/dev/null | tail -40"},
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
		"cx10-black-diag2-"+time.Now().Format("20060102-150405")+".log")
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
	client, err := ssh.Dial("tcp", addr, cfg)
	if err != nil {
		fmt.Fprintf(log, "SSH failed: %v\n", err)
		return 1
	}
	defer client.Close()
	r := sshRunner{client}

	for _, c := range diagCmds {
		fmt.Fprintf(log, "\n== %s\n$ %s\n", c.title, c.cmd)
		out, err := runChecked(r, c.cmd, log)
		if err != nil {
			fmt.Fprintf(log, "(failed: %v)\n", err)
			continue
		}
		fmt.Fprint(log, out)
		if !strings.HasSuffix(out, "\n") {
			fmt.Fprintln(log)
		}
	}
	fmt.Fprintf(log, "\n%s %s\n", msgDone, logName)
	return 0
}
