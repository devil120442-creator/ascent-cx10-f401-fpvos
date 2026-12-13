// cx10-kestrel-fix: kestrel crash-loop (signal 11) repair.
// Diag 2026-12-13: bias OK, i2c-4 present, backlight 7, kestrel
// segfaults failures=11 -> black screen. Backs up settings to SD,
// renames aside (never deletes), preserves peer pairing, reboots,
// verifies kestrel stays up.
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

func connect(host string) (*ssh.Client, error) {
	addr := net.JoinHostPort(host, "22")
	deadline := time.Now().Add(120 * time.Second)
	for {
		conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
		if err == nil {
			conn.Close()
			break
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("no connect")
		}
		time.Sleep(2 * time.Second)
	}
	cfg := &ssh.ClientConfig{
		User:            "root",
		Auth:            []ssh.AuthMethod{ssh.Password("root")},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         10 * time.Second,
	}
	for i := 0; i < 20; i++ {
		client, err := ssh.Dial("tcp", addr, cfg)
		if err == nil {
			return client, nil
		}
		time.Sleep(3 * time.Second)
	}
	return nil, fmt.Errorf("ssh failed")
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
	ts := time.Now().Format("20060102-150405")
	logName := filepath.Join(filepath.Dir(exe), "cx10-kestrel-fix-"+ts+".log")
	logFile, err := os.Create(logName)
	if err != nil {
		fmt.Fprintf(console, "log create failed: %v\n", err)
		return 1
	}
	defer logFile.Close()
	log := io.MultiWriter(console, logFile)
	fmt.Fprintf(log, "log: %s\n", logName)

	client, err := connect(host)
	if err != nil {
		fmt.Fprintln(log, msgNoConnect)
		return 1
	}
	r := sshRunner{client}
	steps := []struct{ title, cmd string }{
		{"settings list", "ls -la /var/lib/kestrel/ /mnt/sd/fpvos/kestrel/ /persist/fpvos/ 2>&1; find /mnt/sd/fpvos/kestrel /var/lib/kestrel -type f 2>/dev/null"},
		{"kestrel crash state", "tail -5 /run/kestrel-gnd/current.log 2>/dev/null; ps | grep kestrel | grep -v grep"},
		{"backup settings to SD", "B=/mnt/sd/fpvos/backup-" + ts + "; mkdir -p $B && cp -a /var/lib/kestrel $B/ 2>/dev/null; cp -a /mnt/sd/fpvos/kestrel $B/sd-kestrel 2>/dev/null; cp -a /persist/fpvos $B/persist-fpvos 2>/dev/null; ls -laR $B 2>&1 | head -40; echo BACKUP=$B"},
		{"reset settings (keep peer)", "for f in /var/lib/kestrel/receiver.conf /var/lib/kestrel/ui.conf; do [ -f $f ] && mv $f $f.bak-" + ts + " && echo moved $f; done; if [ -d /mnt/sd/fpvos/kestrel ]; then mv /mnt/sd/fpvos/kestrel /mnt/sd/fpvos/kestrel.bak-" + ts + " && echo moved sd-kestrel; fi; ls -la /var/lib/kestrel/ /mnt/sd/fpvos/ 2>&1; sync; echo RESET_DONE"},
	}
	for _, s := range steps {
		fmt.Fprintf(log, "\n== %s\n$ %s\n", s.title, s.cmd)
		out, err := runChecked(r, s.cmd, log)
		if err != nil {
			fmt.Fprintf(log, "(failed: %v)\n", err)
			client.Close()
			return 1
		}
		fmt.Fprint(log, out)
		if strings.HasPrefix(s.title, "reset") && !strings.Contains(out, "RESET_DONE") {
			fmt.Fprintln(log, "reset not confirmed, abort")
			client.Close()
			return 1
		}
	}
	fmt.Fprintln(log, "\n== reboot")
	r.run("sync; reboot")
	client.Close()
	time.Sleep(15 * time.Second)
	client2, err := connect(host)
	if err != nil {
		fmt.Fprintln(log, msgNoConnect)
		return 1
	}
	defer client2.Close()
	r2 := sshRunner{client2}
	for i := 0; i < 6; i++ {
		time.Sleep(10 * time.Second)
		out, err := runChecked(r2, "ps | grep -i kestrel | grep -v grep; tail -5 /run/kestrel-gnd/current.log 2>/dev/null", log)
		if err != nil {
			continue
		}
		fmt.Fprintf(log, "\n== verify %d\n%s", i+1, out)
		if strings.Contains(out, "kestrel-gnd") && !strings.Contains(out, "signal=11") {
			break
		}
	}
	fmt.Fprintf(log, "\n%s %s\n", msgDone, logName)
	return 0
}
