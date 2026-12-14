// cx10-air-audio-probe v2: phase-0 read-only confirmation for
// Open8030 air-unit audio (fmt3 G.726LE 24kbps to ground r58).
// v2 fix: v1 dialed SSH silently for up to ~3 minutes with no
// progress output, so a missing USB gadget looked like a hang.
// v2 prints every step, checks local interfaces for the
// 192.168.2.0/24 USB gadget network, waits (with countdown) for
// the device to appear, classifies TCP/SSH failures, and logs
// from the start even on failure. No writes, no YES/y.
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

const version = "v4"

type runner interface{ run(cmd string) (string, error) }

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
	done := make(chan error, 1)
	go func() { done <- sess.Run(cmd) }()
	select {
	case err := <-done:
		return buf.String(), err
	case <-time.After(20 * time.Second):
		sess.Close()
		return buf.String(), fmt.Errorf("command timeout 20s")
	}
}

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

var checks = []struct{ title, cmd string }{
	{"identity", "uname -a; cat /usrdata/fpv/air/kestrel-air.version 2>&1; ps | grep -i kestrel | grep -v grep"},
	{"audio device nodes", "ls -l /dev/ai /dev/aenc /dev/adec /dev/ao /dev/acodec /dev/aio 2>&1"},
	{"audio kernel modules", "lsmod | grep -E 'ot_(aio|ai|ao|aenc|adec|acodec)' ; echo ---; lsmod | head -30"},
	{"audio ko files on unit", "ls /usrdata/fpv/ko_cv610_20s/ 2>/dev/null | grep -E 'aio|ai|ao|aenc|adec|acodec'; ls /lib/modules/*/ 2>/dev/null | grep -E 'aio|aenc|acodec' | head"},
	{"mpi libs", "ls -l /usrdata/fpv/air/lib/ 2>&1"},
	{"mpi audio symbols", "for f in /usrdata/fpv/air/lib/libss_mpi*.so; do echo \"-- $f\"; strings \"$f\" 2>/dev/null | grep -E '^ss_mpi_(ai|aenc|audio)_' | sort -u | head -20; done"},
	{"dmesg audio", "dmesg 2>/dev/null | grep -iE 'acodec|audio|aiao|ot_ai|ot_aenc' | head -30"},
	{"dev list", "ls /dev/ | tr '\\n' ' '; echo"},
}

func summarize(all string) []string {
	var s []string
	for _, n := range []string{"/dev/ai", "/dev/aenc", "/dev/acodec"} {
		if strings.Contains(all, n) && !strings.Contains(all, "cannot access '"+n) && !strings.Contains(all, "No such file") {
			s = append(s, n+" present-or-listed")
		} else {
			s = append(s, n+" CHECK log")
		}
	}
	if strings.Contains(all, "ss_mpi_ai_") || strings.Contains(all, "ss_mpi_aenc_") {
		s = append(s, "MPI audio symbols FOUND")
	} else {
		s = append(s, "MPI audio symbols NOT found (expected: subset lib, need SDK/shim)")
	}
	return s
}

// localIPv4s lists up interfaces with IPv4 addresses.
func localIPv4s() []string {
	var out []string
	ifaces, err := net.Interfaces()
	if err != nil {
		return []string{"(interface list failed: " + err.Error() + ")"}
	}
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if ok && ipnet.IP.To4() != nil {
				out = append(out, fmt.Sprintf("%s %s", ifc.Name, ipnet.IP.String()))
			}
		}
	}
	return out
}

// hasGadgetNet reports whether a local IPv4 in the target /24 exists
// (the air unit USB gadget gives the PC an address in 192.168.2.0/24).
func hasGadgetNet(host string) (bool, []string) {
	ips := localIPv4s()
	prefix := host
	if i := strings.LastIndex(host, "."); i > 0 {
		prefix = host[:i+1]
	}
	for _, s := range ips {
		if strings.Contains(s, " "+prefix) {
			return true, ips
		}
	}
	return false, ips
}

func classifyDialErr(err error) string {
	s := err.Error()
	switch {
	case strings.Contains(s, "refused"):
		return msgErrRefused
	case strings.Contains(s, "timeout") || strings.Contains(s, "deadline"):
		return msgErrTimeout
	case strings.Contains(s, "no route") || strings.Contains(s, "unreachable") || strings.Contains(s, "network is unreachable"):
		return msgErrNoRoute
	default:
		return s
	}
}

func main() {
	host := flag.String("host", "192.168.2.1", "air unit address")
	waitSec := flag.Int("wait", 120, "seconds to wait for the device")
	portFlag := flag.String("port", "", "serial port override (default: auto-detect by USB VID/PID)")
	flag.Parse()

	// Log from the very start so failures are captured too.
	exe, _ := os.Executable()
	name := fmt.Sprintf("cx10-air-audio-probe-%s.log", time.Now().Format("20060102-150405"))
	path := filepath.Join(filepath.Dir(exe), name)
	f, ferr := os.Create(path)
	var log io.Writer = os.Stdout
	if ferr == nil {
		defer f.Close()
		log = io.MultiWriter(os.Stdout, f)
	}
	defer func() {
		fmt.Print(msgPressEnter)
		bufio.NewReader(os.Stdin).ReadString('\n')
	}()

	fmt.Fprintf(log, "%s %s\n%s\n", msgTitle, version, msgReadOnly)
	fmt.Fprintf(log, "%s %s:22\n", msgTarget, *host)
	if ferr != nil {
		fmt.Fprintln(log, "log file failed:", ferr)
	}

	deadline := time.Now().Add(time.Duration(*waitSec) * time.Second)
	var client *ssh.Client
	attempt := 0
	switchSent := false
	for {
		attempt++
		remain := int(time.Until(deadline).Seconds())
		if remain < 0 {
			remain = 0
		}
		ok, ips := hasGadgetNet(*host)
		fmt.Fprintf(log, "\n[%s %d, %s %ds] %s\n", msgAttempt, attempt, msgRemain, remain, msgCheckNet)
		for _, s := range ips {
			fmt.Fprintln(log, "  ", s)
		}
		if len(ips) == 0 {
			fmt.Fprintln(log, "  ", msgNoIface)
		}
		if ok {
			fmt.Fprintln(log, msgGadgetFound)
		} else {
			fmt.Fprintln(log, msgGadgetMissing)
			if !switchSent {
				sent, serr := tryAutoNetworkSwitch(log, *portFlag)
				if serr != nil {
					fmt.Fprintf(log, "%s %v\n", msgAutoSwitchFail, serr)
				}
				if sent {
					switchSent = true
					fmt.Fprintln(log, msgAutoSwitchWait)
				}
			}
		}

		fmt.Fprintf(log, "%s %s:22 ...\n", msgDialing, *host)
		conn, err := net.DialTimeout("tcp", net.JoinHostPort(*host, "22"), 2*time.Second)
		if err != nil {
			fmt.Fprintf(log, "%s %s\n", msgDialFail, classifyDialErr(err))
		} else {
			fmt.Fprintln(log, msgTCPOK)
			cfg := &ssh.ClientConfig{
				User:            "root",
				Auth:            []ssh.AuthMethod{ssh.Password("root")},
				HostKeyCallback: ssh.InsecureIgnoreHostKey(),
				Timeout:         5 * time.Second,
			}
			conn.SetDeadline(time.Now().Add(8 * time.Second))
			sc, chans, reqs, herr := ssh.NewClientConn(conn, net.JoinHostPort(*host, "22"), cfg)
			if herr != nil {
				fmt.Fprintf(log, "%s %v\n", msgSSHFail, herr)
				conn.Close()
			} else {
				conn.SetDeadline(time.Time{})
				client = ssh.NewClient(sc, chans, reqs)
				fmt.Fprintln(log, msgSSHOK)
				break
			}
		}
		if time.Now().After(deadline) {
			fmt.Fprintf(log, "\n%s\n%s\n", msgNoConnect, msgHints)
			fmt.Fprintln(log, msgDone, path)
			return
		}
		fmt.Fprintf(log, "%s\n", msgRetryWait)
		time.Sleep(3 * time.Second)
	}
	defer client.Close()

	r := sshRunner{client}
	var all strings.Builder
	for i, c := range checks {
		fmt.Fprintf(log, "\n[%d/%d] %s", i+1, len(checks), c.title)
		all.WriteString(section(r, log, c.title, c.cmd))
	}
	fmt.Fprintf(log, "\n== %s\n", msgSummary)
	for _, line := range summarize(all.String()) {
		fmt.Fprintln(log, line)
	}
	fmt.Fprintln(log, msgDone, path)
}
