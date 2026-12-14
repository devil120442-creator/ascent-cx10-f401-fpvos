// cx10-air-audio-deploy phase2: deploy audio kestrel-air candidate.
// Auto-switches Lite+ to USB network mode, SSH backs up the original
// kestrel-air (kept for rollback), installs the embedded audio build
// (mic PCM -> G.726LE fmt3, cmd43-gated), reboots and verifies.
// Candidate, not hardware-verified.
package main

import (
	"bufio"
	"bytes"
	_ "embed"
	"crypto/sha256"
	"encoding/hex"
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

const version = "phase2-v2"

//go:embed kestrel-air-audio.bin
var kestrelAirBin []byte

func runCmd(client *ssh.Client, cmd string, stdin io.Reader, timeout time.Duration) (string, error) {
	sess, err := client.NewSession()
	if err != nil { return "", err }
	defer sess.Close()
	var buf bytes.Buffer
	sess.Stdout = &buf
	sess.Stderr = &buf
	if stdin != nil { sess.Stdin = stdin }
	done := make(chan error, 1)
	go func() { done <- sess.Run(cmd) }()
	select {
	case err := <-done:
		return buf.String(), err
	case <-time.After(timeout):
		sess.Close()
		return buf.String(), fmt.Errorf("timeout %s", timeout)
	}
}

func localIPv4s() []string {
	var out []string
	ifaces, err := net.Interfaces()
	if err != nil { return []string{"(interface list failed: " + err.Error() + ")"} }
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 { continue }
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			if ipnet, ok := a.(*net.IPNet); ok && ipnet.IP.To4() != nil {
				out = append(out, fmt.Sprintf("%s %s", ifc.Name, ipnet.IP.String()))
			}
		}
	}
	return out
}

func hasGadgetNet(host string) (bool, []string) {
	ips := localIPv4s()
	prefix := host
	if i := strings.LastIndex(host, "."); i > 0 { prefix = host[:i+1] }
	for _, s := range ips {
		if strings.Contains(s, " "+prefix) { return true, ips }
	}
	return false, ips
}

func classifyDialErr(err error) string {
	s := err.Error()
	switch {
	case strings.Contains(s, "refused"): return msgErrRefused
	case strings.Contains(s, "timeout") || strings.Contains(s, "deadline"): return msgErrTimeout
	case strings.Contains(s, "no route") || strings.Contains(s, "unreachable"): return msgErrNoRoute
	default: return s
	}
}

func connect(host string, waitSec int, portFlag string, log io.Writer) *ssh.Client {
	deadline := time.Now().Add(time.Duration(waitSec) * time.Second)
	attempt := 0
	switchSent := false
	for {
		attempt++
		remain := int(time.Until(deadline).Seconds())
		if remain < 0 { remain = 0 }
		ok, ips := hasGadgetNet(host)
		fmt.Fprintf(log, "\n[%s %d, %s %ds] %s\n", msgAttempt, attempt, msgRemain, remain, msgCheckNet)
		for _, s := range ips { fmt.Fprintln(log, "  ", s) }
		if ok {
			fmt.Fprintln(log, msgGadgetFound)
		} else {
			fmt.Fprintln(log, msgGadgetMissing)
			if !switchSent {
				sent, serr := tryAutoNetworkSwitch(log, portFlag)
				if serr != nil { fmt.Fprintf(log, "%s %v\n", msgAutoSwitchFail, serr) }
				if sent { switchSent = true; fmt.Fprintln(log, msgAutoSwitchWait) }
			}
		}
		fmt.Fprintf(log, "%s %s:22 ...\n", msgDialing, host)
		conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, "22"), 2*time.Second)
		if err != nil {
			fmt.Fprintf(log, "%s %s\n", msgDialFail, classifyDialErr(err))
		} else {
			fmt.Fprintln(log, msgTCPOK)
			cfg := &ssh.ClientConfig{User: "root", Auth: []ssh.AuthMethod{ssh.Password("root")}, HostKeyCallback: ssh.InsecureIgnoreHostKey(), Timeout: 5 * time.Second}
			conn.SetDeadline(time.Now().Add(8 * time.Second))
			sc, chans, reqs, herr := ssh.NewClientConn(conn, net.JoinHostPort(host, "22"), cfg)
			if herr != nil {
				fmt.Fprintf(log, "%s %v\n", msgSSHFail, herr)
				conn.Close()
			} else {
				conn.SetDeadline(time.Time{})
				fmt.Fprintln(log, msgSSHOK)
				return ssh.NewClient(sc, chans, reqs)
			}
		}
		if time.Now().After(deadline) { return nil }
		fmt.Fprintf(log, "%s\n", msgRetryWait)
		time.Sleep(3 * time.Second)
	}
}


const airDir = "/usrdata/fpv/air"
const backupName = "kestrel-air.orig-phase2"

func sha256hex(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

func main() {
	host := flag.String("host", "192.168.2.1", "air unit address")
	waitSec := flag.Int("wait", 120, "seconds to wait for the device")
	portFlag := flag.String("port", "", "serial port override")
	rollback := flag.Bool("rollback", false, "restore the backed-up original kestrel-air")
	flag.Parse()

	exe, _ := os.Executable()
	dir := filepath.Dir(exe)
	stamp := time.Now().Format("20060102-150405")
	logPath := filepath.Join(dir, fmt.Sprintf("cx10-air-audio-deploy-%s.log", stamp))
	f, ferr := os.Create(logPath)
	var log io.Writer = os.Stdout
	if ferr == nil { defer f.Close(); log = io.MultiWriter(os.Stdout, f) }
	defer func() { fmt.Print(msgPressEnter); bufio.NewReader(os.Stdin).ReadString('\n') }()

	fmt.Fprintf(log, "%s %s\n%s\n", msgTitle, version, msgReadOnly)
	client := connect(*host, *waitSec, *portFlag, log)
	if client == nil {
		fmt.Fprintf(log, "\n%s\n%s\n%s %s\n", msgNoConnect, msgHints, msgDone, logPath)
		return
	}
	defer client.Close()

	// Identity / preflight: Lite+ board type, current binary present.
	// SSH output over the USB gadget truncates recurrently; a single
	// combined command can return empty and must not be read as
	// "not 472". Use small sentinel-terminated reads with retries.
	board := ""
	for i := 0; i < 10 && board == ""; i++ {
		o, _ := runCmd(client, "echo BT=$(cat /usrdata/fpv/fpv_board_type /tmp/fpv_board_type 2>/dev/null | head -n 1); grep -m1 -o 'board_type=[0-9]*' /tmp/air.log 2>/dev/null; echo ENDBT", nil, 10*time.Second)
		fmt.Fprint(log, o)
		if !strings.Contains(o, "ENDBT") { continue }
		for _, tok := range strings.FieldsFunc(o, func(r rune) bool { return r == '=' || r == '\n' || r == '\r' || r == ' ' }) {
			if tok == "472" || tok == "482" || tok == "401" { board = tok }
		}
	}
	out, err := runCmd(client, "ls -l "+airDir+"/kestrel-air "+airDir+"/"+backupName+" 2>&1; echo ENDLS", nil, 20*time.Second)
	fmt.Fprint(log, out)
	if err != nil { fmt.Fprintf(log, "preflight failed: %v\n%s %s\n", err, msgDone, logPath); return }
	fmt.Fprintf(log, "board type parsed: %q\n", board)
	if board != "472" && !*rollback {
		fmt.Fprintf(log, "board type is not 472 (Lite+ has the microphone); aborting, nothing written.\n%s %s\n", msgDone, logPath)
		return
	}

	if *rollback {
		out, err = runCmd(client, "test -f "+airDir+"/"+backupName+" && cp "+airDir+"/"+backupName+" "+airDir+"/kestrel-air.new && chmod +x "+airDir+"/kestrel-air.new && mv "+airDir+"/kestrel-air.new "+airDir+"/kestrel-air && sync && echo ROLLBACK-OK && ls -l "+airDir+"/kestrel-air", nil, 30*time.Second)
		fmt.Fprint(log, out)
		if err != nil || !strings.Contains(out, "ROLLBACK-OK") {
			fmt.Fprintf(log, "rollback failed: %v\n%s %s\n", err, msgDone, logPath); return
		}
	} else {
		want := sha256hex(kestrelAirBin)
		fmt.Fprintf(log, "embedded kestrel-air: %d bytes sha256=%s\n", len(kestrelAirBin), want)
		fmt.Fprintln(log, msgUpload)
		out, err = runCmd(client, "cat > /tmp/kestrel-air-audio && ls -l /tmp/kestrel-air-audio && (sha256sum /tmp/kestrel-air-audio || md5sum /tmp/kestrel-air-audio)", bytes.NewReader(kestrelAirBin), 60*time.Second)
		fmt.Fprint(log, out)
		if err != nil { fmt.Fprintf(log, "upload failed: %v\n%s %s\n", err, msgDone, logPath); return }
		if strings.Contains(out, "sha256") || len(out) > 0 {
			if !strings.Contains(out, want) && strings.Contains(out, "  /tmp/kestrel-air-audio") {
				// sha256sum present but hash differs: refuse to install.
				fmt.Fprintf(log, "uploaded hash mismatch, aborting, nothing installed.\n%s %s\n", msgDone, logPath)
				return
			}
		}
		// Backup original once (never overwrite an existing backup), then
		// install atomically and sync.
		script := "set -e; cd " + airDir + "; " +
			"if [ ! -f " + backupName + " ]; then cp kestrel-air " + backupName + "; echo backup-created; else echo backup-exists; fi; " +
			"cp /tmp/kestrel-air-audio kestrel-air.new; chmod +x kestrel-air.new; " +
			"mv kestrel-air.new kestrel-air; sync; echo DEPLOY-OK; ls -l kestrel-air " + backupName
		out, err = runCmd(client, script, nil, 30*time.Second)
		fmt.Fprint(log, out)
		if err != nil || !strings.Contains(out, "DEPLOY-OK") {
			fmt.Fprintf(log, "deploy failed: %v (original backup untouched if present)\n%s %s\n", err, msgDone, logPath)
			return
		}
	}

	fmt.Fprintln(log, "rebooting air unit...")
	runCmd(client, "sync; reboot", nil, 10*time.Second)
	client.Close()
	time.Sleep(5 * time.Second)
	client2 := connect(*host, 90, *portFlag, log)
	if client2 == nil {
		fmt.Fprintf(log, "air unit did not come back on SSH after reboot; check video link, log: %s\n", logPath)
		return
	}
	defer client2.Close()
	out, _ = runCmd(client2, "ls -l "+airDir+"/kestrel-air "+airDir+"/"+backupName+"; ps | grep -i kestrel | grep -v grep; tail -5 /tmp/air.log 2>/dev/null", nil, 20*time.Second)
	fmt.Fprint(log, out)
	fmt.Fprintf(log, "deploy done. Test: goggles Open8030 mode, DVR audio ON, record 30s speaking near the air unit; ground log should show fmt3 packets. Rollback: run this tool with -rollback.\n%s %s\n", msgDone, logPath)
}
