// cx10-air-audio-deploy phase2: deploy audio kestrel-air candidate.
// Auto-switches Lite+ to USB network mode, SSH backs up the original
// kestrel-air (kept for rollback), installs the embedded audio build
// (mic PCM -> G.726LE fmt3, cmd43-gated), reboots and verifies.
// Candidate, not hardware-verified.
package main

import (
	"bufio"
	"bytes"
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

const version = "rollback-v2"

var kestrelAirBin []byte

func runCmd(client *ssh.Client, cmd string, stdin io.Reader, timeout time.Duration) (string, error) {
	sess, err := client.NewSession()
	if err != nil {
		return "", err
	}
	defer sess.Close()
	var buf bytes.Buffer
	sess.Stdout = &buf
	sess.Stderr = &buf
	if stdin != nil {
		sess.Stdin = stdin
	}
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
	if err != nil {
		return []string{"(interface list failed: " + err.Error() + ")"}
	}
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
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
	case strings.Contains(s, "no route") || strings.Contains(s, "unreachable"):
		return msgErrNoRoute
	default:
		return s
	}
}

func connect(host string, waitSec int, portFlag string, log io.Writer) *ssh.Client {
	deadline := time.Now().Add(time.Duration(waitSec) * time.Second)
	attempt := 0
	switchSent := false
	var lastSwitch time.Time
	for {
		attempt++
		remain := int(time.Until(deadline).Seconds())
		if remain < 0 {
			remain = 0
		}
		ok, ips := hasGadgetNet(host)
		fmt.Fprintf(log, "\n[%s %d, %s %ds] %s\n", msgAttempt, attempt, msgRemain, remain, msgCheckNet)
		for _, s := range ips {
			fmt.Fprintln(log, "  ", s)
		}
		if ok {
			fmt.Fprintln(log, msgGadgetFound)
		} else {
			fmt.Fprintln(log, msgGadgetMissing)
			if !switchSent || time.Since(lastSwitch) > 25*time.Second {
				sent, serr := tryAutoNetworkSwitch(log, portFlag)
				if serr != nil {
					fmt.Fprintf(log, "%s %v\n", msgAutoSwitchFail, serr)
				}
				if sent {
					switchSent = true
					lastSwitch = time.Now()
					fmt.Fprintln(log, msgAutoSwitchWait)
				}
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
		if time.Now().After(deadline) {
			return nil
		}
		fmt.Fprintf(log, "%s\n", msgRetryWait)
		time.Sleep(3 * time.Second)
	}
}

// runSentinel runs a small command terminated by a sentinel echo and
// retries while output is truncated/empty (recurrent over the USB
// gadget SSH). Raw output of every attempt is logged quoted.
func runSentinel(client *ssh.Client, label, cmd, sentinel string, retries int, log io.Writer) (string, bool) {
	for i := 1; i <= retries; i++ {
		out, err := runCmd(client, cmd+"; echo "+sentinel, nil, 15*time.Second)
		fmt.Fprintf(log, "[%s attempt %d/%d err=%v raw=%q]\n", label, i, retries, err, out)
		if strings.Contains(out, sentinel) {
			return out, true
		}
		time.Sleep(500 * time.Millisecond)
	}
	return "", false
}

func fileSize(client *ssh.Client, path string, log io.Writer) (string, bool) {
	out, ok := runSentinel(client, "size "+path, "wc -c < "+path+" 2>/dev/null", "ENDSZ", 10, log)
	if !ok {
		return "", false
	}
	for _, tok := range strings.Fields(out) {
		if tok != "ENDSZ" {
			return tok, true
		}
	}
	return "", false
}

func fileMD5(client *ssh.Client, path string, log io.Writer) (string, bool) {
	out, ok := runSentinel(client, "md5 "+path, "md5sum "+path+" 2>/dev/null", "ENDMD5", 10, log)
	if !ok {
		return "", false
	}
	for _, tok := range strings.Fields(out) {
		if len(tok) == 32 {
			return tok, true
		}
	}
	return "", false
}

const airDir = "/usrdata/fpv/air"
const backupName = "kestrel-air.orig-phase2"

func sha256hex(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

func main() {
	host := flag.String("host", "192.168.2.1", "air unit address")
	waitSec := flag.Int("wait", 180, "seconds to wait for the device")
	portFlag := flag.String("port", "", "serial port override")
	rollback := flag.Bool("rollback", true, "restore the backed-up original kestrel-air")
	flag.Parse()

	exe, _ := os.Executable()
	dir := filepath.Dir(exe)
	stamp := time.Now().Format("20060102-150405")
	logPath := filepath.Join(dir, fmt.Sprintf("cx10-air-audio-rollback-%s.log", stamp))
	f, ferr := os.Create(logPath)
	var log io.Writer = os.Stdout
	if ferr == nil {
		defer f.Close()
		log = io.MultiWriter(os.Stdout, f)
	}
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
		if !strings.Contains(o, "ENDBT") {
			continue
		}
		for _, tok := range strings.FieldsFunc(o, func(r rune) bool { return r == '=' || r == '\n' || r == '\r' || r == ' ' }) {
			if tok == "472" || tok == "482" || tok == "401" {
				board = tok
			}
		}
	}
	curSize, _ := fileSize(client, airDir+"/kestrel-air", log)
	bakSize, bakOK := fileSize(client, airDir+"/"+backupName, log)
	fmt.Fprintf(log, "preflight sizes: kestrel-air=%q backup=%q backupReadable=%v\n", curSize, bakSize, bakOK)
	fmt.Fprintf(log, "board type parsed: %q\n", board)
	if board != "472" && !*rollback {
		fmt.Fprintf(log, "board type is not 472 (Lite+ has the microphone); aborting, nothing written.\n%s %s\n", msgDone, logPath)
		return
	}

	if *rollback {
		// Judge by device state, not by an echo string: v1's combined
		// command returned empty output with err=nil over truncated SSH
		// and was misjudged failed even if the restore had landed.
		if !bakOK || bakSize == "" || bakSize == "0" {
			fmt.Fprintf(log, "rollback failed: backup %s/%s not readable (size=%q); see raw attempts above\n%s %s\n", airDir, backupName, bakSize, msgDone, logPath)
			return
		}
		bakMD5, _ := fileMD5(client, airDir+"/"+backupName, log)
		curMD5, _ := fileMD5(client, airDir+"/kestrel-air", log)
		fmt.Fprintf(log, "preflight md5: kestrel-air=%q backup=%q\n", curMD5, bakMD5)
		if bakMD5 != "" && curMD5 == bakMD5 {
			fmt.Fprintln(log, "kestrel-air already equals backup (previous restore landed); skipping write, rebooting to activate.")
		} else {
			// cp step (idempotent; verify .new size if output is lost)
			cpOK := false
			for i := 0; i < 5 && !cpOK; i++ {
				out, ok := runSentinel(client, "cp-backup", "cp "+airDir+"/"+backupName+" "+airDir+"/kestrel-air.new && chmod +x "+airDir+"/kestrel-air.new; echo CPRC=$?", "ENDCP", 1, log)
				if ok && strings.Contains(out, "CPRC=0") {
					cpOK = true
					break
				}
				if sz, sok := fileSize(client, airDir+"/kestrel-air.new", log); sok && sz == bakSize {
					cpOK = true
				}
			}
			if !cpOK {
				fmt.Fprintf(log, "rollback failed: cp step not confirmed by state; see raw attempts above\n%s %s\n", msgDone, logPath)
				return
			}
			// mv step (verify current md5/size if output is lost)
			mvOK := false
			for i := 0; i < 5 && !mvOK; i++ {
				out, ok := runSentinel(client, "mv-new", "mv "+airDir+"/kestrel-air.new "+airDir+"/kestrel-air; echo MVRC=$?", "ENDMV", 1, log)
				if ok && strings.Contains(out, "MVRC=0") {
					mvOK = true
					break
				}
				if m, mok := fileMD5(client, airDir+"/kestrel-air", log); mok && bakMD5 != "" && m == bakMD5 {
					mvOK = true
					break
				}
				if sz, sok := fileSize(client, airDir+"/kestrel-air", log); sok && sz == bakSize {
					mvOK = true
				}
			}
			if !mvOK {
				fmt.Fprintf(log, "rollback failed: mv step not confirmed by state; see raw attempts above\n%s %s\n", msgDone, logPath)
				return
			}
		}
		// sync has no output; a normally-ended session is success.
		if _, serr := runCmd(client, "sync; echo ENDSYNC", nil, 20*time.Second); serr != nil {
			fmt.Fprintf(log, "sync note: %v (continuing to state verify)\n", serr)
		}
		finalSize, _ := fileSize(client, airDir+"/kestrel-air", log)
		finalMD5, _ := fileMD5(client, airDir+"/kestrel-air", log)
		fmt.Fprintf(log, "ROLLBACK state verify: size=%q (backup %q) md5=%q (backup %q)\n", finalSize, bakSize, finalMD5, bakMD5)
		if finalSize != bakSize || (bakMD5 != "" && finalMD5 != bakMD5) {
			fmt.Fprintf(log, "rollback failed: final state does not match backup\n%s %s\n", msgDone, logPath)
			return
		}
		fmt.Fprintln(log, "ROLLBACK-OK (confirmed by device state)")
	} else {
		want := sha256hex(kestrelAirBin)
		fmt.Fprintf(log, "embedded kestrel-air: %d bytes sha256=%s\n", len(kestrelAirBin), want)
		fmt.Fprintln(log, msgUpload)
		out, err := runCmd(client, "cat > /tmp/kestrel-air-audio && ls -l /tmp/kestrel-air-audio && (sha256sum /tmp/kestrel-air-audio || md5sum /tmp/kestrel-air-audio)", bytes.NewReader(kestrelAirBin), 60*time.Second)
		fmt.Fprint(log, out)
		if err != nil {
			fmt.Fprintf(log, "upload failed: %v\n%s %s\n", err, msgDone, logPath)
			return
		}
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
	if sz, ok := fileSize(client2, airDir+"/kestrel-air", log); ok {
		fmt.Fprintf(log, "post-reboot kestrel-air size=%q\n", sz)
	}
	runSentinel(client2, "ps-kestrel", "ps | grep -i kestrel | grep -v grep", "ENDPS", 5, log)
	runSentinel(client2, "air-log-tail", "tail -5 /tmp/air.log 2>/dev/null", "ENDTAIL", 5, log)
	fmt.Fprintf(log, "rollback done. Original kestrel-air restored; test the video link with the goggles in Open8030 mode.\n%s %s\n", msgDone, logPath)
}
