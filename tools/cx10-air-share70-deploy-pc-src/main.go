// cx10-air-audio-deploy phase2: deploy audio kestrel-air candidate.
// Auto-switches Lite+ to USB network mode, SSH backs up the original
// kestrel-air (kept for rollback), installs the embedded audio build
// (mic PCM -> G.726LE fmt3, cmd43-gated), reboots and verifies.
// Candidate, not hardware-verified.
package main

import (
	"bufio"
	"bytes"
	"crypto/md5"
	"crypto/sha256"
	_ "embed"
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

const version = "phase2-v7"

//go:embed kestrel-air-audio.bin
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
			if !switchSent {
				sent, serr := tryAutoNetworkSwitch(log, portFlag)
				if serr != nil {
					fmt.Fprintf(log, "%s %v\n", msgAutoSwitchFail, serr)
				}
				if sent {
					switchSent = true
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

const airDir = "/usrdata/fpv/air"
const backupName = "kestrel-air.pre-share70"

func sha256hex(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

func md5hex(b []byte) string { h := md5.Sum(b); return hex.EncodeToString(h[:]) }

// Small sentinel-terminated state reads. SSH output over the USB gadget
// truncates recurrently (empty output, err=nil); judge write outcomes by
// device state (size/md5), never by an echo string alone.
func readSize(client *ssh.Client, path string, log io.Writer) string {
	for i := 0; i < 10; i++ {
		o, err := runCmd(client, "wc -c < "+path+" 2>/dev/null; echo ENDSZ", nil, 10*time.Second)
		fmt.Fprintf(log, "[size %s attempt %d/10 err=%v raw=%q]\n", path, i+1, err, o)
		if !strings.Contains(o, "ENDSZ") {
			continue
		}
		for _, tok := range strings.Fields(o) {
			if tok == "ENDSZ" {
				continue
			}
			ok := len(tok) > 0
			for _, c := range tok {
				if c < '0' || c > '9' {
					ok = false
				}
			}
			if ok {
				return tok
			}
		}
		return ""
	}
	return ""
}

func readMD5(client *ssh.Client, path string, log io.Writer) string {
	for i := 0; i < 10; i++ {
		o, err := runCmd(client, "md5sum "+path+" 2>/dev/null; echo ENDMD5", nil, 10*time.Second)
		fmt.Fprintf(log, "[md5 %s attempt %d/10 err=%v raw=%q]\n", path, i+1, err, o)
		if !strings.Contains(o, "ENDMD5") {
			continue
		}
		for _, tok := range strings.Fields(o) {
			if len(tok) == 32 {
				if _, e := hex.DecodeString(tok); e == nil {
					return tok
				}
			}
		}
		return ""
	}
	return ""
}

// parseLsSize extracts the size field from a BusyBox `ls -l` line for
// backupName, e.g. "-rwxr-xr-x 1 root root 116600 Nov 29 2026 <path>".
// Returns "" when no such line / non-numeric size is present.
func parseLsSize(o string) string {
	for _, line := range strings.Split(o, "\n") {
		if !strings.Contains(line, backupName) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		tok := fields[4]
		ok := len(tok) > 0
		for _, c := range tok {
			if c < '0' || c > '9' {
				ok = false
			}
		}
		if ok {
			return tok
		}
	}
	return ""
}

// Alternate backup existence/size read via ls -l, used only when the
// wc -c read came back empty/zero. Blank/truncated SSH output is
// retried; a sentinel-terminated reply with no parseable size (e.g.
// "No such file") is definitive and returns "" at once.
func readBackupSizeAlt(client *ssh.Client, path string, log io.Writer) string {
	for i := 0; i < 10; i++ {
		o, err := runCmd(client, "ls -l "+path+" 2>&1; echo ENDLSB", nil, 10*time.Second)
		fmt.Fprintf(log, "[backup ls attempt %d/10 err=%v raw=%q]\n", i+1, err, o)
		if !strings.Contains(o, "ENDLSB") {
			continue
		}
		return parseLsSize(o)
	}
	return ""
}

// verifyDeploy judges the install by device state. The deployed
// binary's size AND md5 must both match exactly; mismatch or
// unreadable (empty) values after retries are a failure. The backup
// size is not part of that gate: v6 false-failed a verified deploy
// (size/md5 matched) solely because the backup-size SSH read returned
// blank 10/10 times. An unreadable/zero backup size is therefore a
// warning only, never a deploy failure.
func verifyDeploy(curSize, wantSize, curMD5, wantMD5, bakSize string) (ok bool, warning string) {
	if curSize == "" || curMD5 == "" || curSize != wantSize || curMD5 != wantMD5 {
		return false, ""
	}
	if bakSize == "" || bakSize == "0" {
		return true, msgBackupWarn
	}
	return true, ""
}

func main() {
	host := flag.String("host", "192.168.2.1", "air unit address")
	waitSec := flag.Int("wait", 120, "seconds to wait for the device")
	portFlag := flag.String("port", "", "serial port override")
	rollback := flag.Bool("rollback", false, "restore the backed-up original kestrel-air")
	flag.Parse()

	exe, _ := os.Executable()
	dir := filepath.Dir(exe)
	stamp := time.Now().Format("20060102-150405")
	logPath := filepath.Join(dir, fmt.Sprintf("cx10-air-share70-deploy-%s.log", stamp))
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
	boardTries := 10
	if serialBoard != "" {
		boardTries = 3
	} // serial identity already authoritative
	for i := 0; i < boardTries && board == ""; i++ {
		o, _ := runCmd(client, "echo BT=$(cat /usrdata/fpv/fpv_board_type /tmp/fpv_board_type 2>/dev/null | head -n 1); grep -m1 -o 'board_type=[0-9]*' /tmp/air.log 2>/dev/null; echo ENDBT", nil, 10*time.Second)
		fmt.Fprintf(log, "[board read %d/%d raw=%q]\n", i+1, boardTries, o)
		if !strings.Contains(o, "ENDBT") {
			continue
		}
		for _, tok := range strings.FieldsFunc(o, func(r rune) bool { return r == '=' || r == '\n' || r == '\r' || r == ' ' }) {
			if tok == "472" || tok == "482" || tok == "401" {
				board = tok
			}
		}
	}
	out, err := runCmd(client, "ls -l "+airDir+"/kestrel-air "+airDir+"/"+backupName+" 2>&1; echo ENDLS", nil, 20*time.Second)
	fmt.Fprint(log, out)
	if err != nil {
		fmt.Fprintf(log, "preflight failed: %v\n%s %s\n", err, msgDone, logPath)
		return
	}
	fmt.Fprintf(log, "board type parsed: %q (serial identity board: %q)\n", board, serialBoard)
	// Serial cmd60 identity is authoritative. SSH reads can return
	// empty from truncation; that must not abort a serial-confirmed
	// Lite+. A conflicting non-empty SSH board still aborts.
	if board == "" && serialBoard != "" {
		board = serialBoard
		fmt.Fprintf(log, "SSH board read empty; using serial identity board %q\n", board)
	}
	if board != "" && serialBoard != "" && board != serialBoard && !*rollback {
		fmt.Fprintf(log, "board conflict: SSH %q vs serial %q; aborting, nothing written.\n%s %s\n", board, serialBoard, msgDone, logPath)
		return
	}
	if board != "472" && !*rollback {
		fmt.Fprintf(log, "board type is not 472 (Lite+ has the microphone); aborting, nothing written.\n%s %s\n", msgDone, logPath)
		return
	}

	if *rollback {
		out, err = runCmd(client, "test -f "+airDir+"/"+backupName+" && cp "+airDir+"/"+backupName+" "+airDir+"/kestrel-air.new && chmod +x "+airDir+"/kestrel-air.new && mv "+airDir+"/kestrel-air.new "+airDir+"/kestrel-air && sync && echo ROLLBACK-OK && ls -l "+airDir+"/kestrel-air", nil, 30*time.Second)
		fmt.Fprint(log, out)
		if err != nil || !strings.Contains(out, "ROLLBACK-OK") {
			fmt.Fprintf(log, "rollback failed: %v\n%s %s\n", err, msgDone, logPath)
			return
		}
	} else {
		want := sha256hex(kestrelAirBin)
		fmt.Fprintf(log, "embedded kestrel-air: %d bytes sha256=%s\n", len(kestrelAirBin), want)
		fmt.Fprintln(log, msgUpload)
		out, err = runCmd(client, "cat > /tmp/kestrel-air-audio && ls -l /tmp/kestrel-air-audio && (sha256sum /tmp/kestrel-air-audio || md5sum /tmp/kestrel-air-audio)", bytes.NewReader(kestrelAirBin), 60*time.Second)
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
		// Trial-run the uploaded binary from /tmp before replacing the
		// installed one: --help exercises the loader and every vendor
		// library (BIND_NOW) without touching the camera pipeline.
		// v1/v2 shipped a hard-float build (ld-musl-armhf) that could not
		// even exec on this softfp unit; this gate catches that class.
		// v5 echoed the full --help text over SSH; the large output
		// truncated and took ENDTRIAL/TRIAL-RC with it, aborting a
		// good binary. Redirect help to a file on-device and return
		// only a small sentinel summary, with retries + raw logging.
		trialOK := false
		for i := 0; i < 10 && !trialOK; i++ {
			out, err = runCmd(client, "chmod +x /tmp/kestrel-air-audio; LD_LIBRARY_PATH="+airDir+"/lib /tmp/kestrel-air-audio --help >/tmp/trial.out 2>&1; echo TRIAL-RC=$?; echo IMU=$(grep -c -- --imu /tmp/trial.out); echo BYTES=$(wc -c </tmp/trial.out); echo ENDTRIAL", nil, 20*time.Second)
			fmt.Fprintf(log, "[trial %d/10 err=%v raw=%q]\n", i+1, err, out)
			if strings.Contains(out, "ENDTRIAL") && strings.Contains(out, "TRIAL-RC=0") && !strings.Contains(out, "IMU=0") && strings.Contains(out, "IMU=") {
				trialOK = true
			}
		}
		if !trialOK {
			fmt.Fprintf(log, "trial run in /tmp failed; aborting, installed kestrel-air untouched. err=%v\n%s %s\n", err, msgDone, logPath)
			return
		}
		fmt.Fprintln(log, "trial run OK (loader + vendor libs resolve); installing.")
		// Backup original once (never overwrite an existing backup), then
		// install atomically and sync.
		script := "set -e; cd " + airDir + "; " +
			"if [ ! -f " + backupName + " ]; then cp kestrel-air " + backupName + "; echo backup-created; else echo backup-exists; fi; " +
			"cp /tmp/kestrel-air-audio kestrel-air.new; chmod +x kestrel-air.new; " +
			"mv kestrel-air.new kestrel-air; sync; echo DEPLOY-OK; ls -l kestrel-air " + backupName
		out, err = runCmd(client, script, nil, 30*time.Second)
		fmt.Fprintf(log, "[deploy script err=%v raw=%q]\n", err, out)
		// Do not trust the DEPLOY-OK echo: v4 trial-OK then reported
		// "deploy failed: <nil>" purely from truncated SSH output.
		// Verify by device state; never blindly re-run the install.
		curSize := readSize(client, airDir+"/kestrel-air", log)
		curMD5 := readMD5(client, airDir+"/kestrel-air", log)
		bakSize := readSize(client, airDir+"/"+backupName, log)
		if bakSize == "" || bakSize == "0" {
			// Alternate read before warning; still not a gate (below).
			if alt := readBackupSizeAlt(client, airDir+"/"+backupName, log); alt != "" {
				bakSize = alt
			}
		}
		wantSize := fmt.Sprintf("%d", len(kestrelAirBin))
		wantMD5 := md5hex(kestrelAirBin)
		fmt.Fprintf(log, "DEPLOY state verify: size=%q (want %q) md5=%q (want %q) backupSize=%q\n", curSize, wantSize, curMD5, wantMD5, bakSize)
		if ok, warning := verifyDeploy(curSize, wantSize, curMD5, wantMD5, bakSize); ok {
			if warning != "" {
				fmt.Fprintln(log, warning)
			}
			fmt.Fprintln(log, "DEPLOY-OK (confirmed by device state)")
		} else {
			fmt.Fprintf(log, "deploy not confirmed by device state; not re-running install blindly. Check state above (backup size %q), then re-run this tool or rollback. err=%v\n%s %s\n", bakSize, err, msgDone, logPath)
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
