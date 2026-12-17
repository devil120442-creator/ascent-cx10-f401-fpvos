// cx10-nolink-watch: read-only watch for "cannot link to the air
// unit / keeps rebooting" (CX10, 2026-12-17 report on r89).
//
// Polls the goggles over USB SSH every 5 s for 3 minutes: uptime,
// boot_id, kestrel pid, paired-peer count, pc_screen/usb_stream/
// hud_refresh settings, and the newest link/searching/handshake
// log lines. Classifies what actually repeats: whole-goggles
// reboot (boot_id/uptime reset), kestrel restart only (pid
// change), SSH/USB loss only, or a stable goggles that simply
// never links (pairing/radio-mode/air-unit side). Writes nothing
// to the goggles; one log file to send back.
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
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

type sample struct {
	at       time.Time
	sshOK    bool
	uptimeS  float64
	bootID   string
	pid      string
	paired   string
	settings string
	linkTail string
	err      string
}

func parseSample(out string, at time.Time) sample {
	s := sample{at: at, sshOK: true}
	for _, line := range strings.Split(out, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		switch k {
		case "UPTIME":
			s.uptimeS, _ = strconv.ParseFloat(strings.Fields(v + " 0")[0], 64)
		case "BOOTID":
			s.bootID = v
		case "PID":
			s.pid = v
		case "PAIRED":
			s.paired = v
		case "SETTINGS":
			s.settings = v
		case "LINK":
			s.linkTail = v
		}
	}
	return s
}

// classify turns the sample series into verdict lines.
func classify(samples []sample) []string {
	var v []string
	boots, pids, sshLoss := 0, 0, 0
	var prev *sample
	for i := range samples {
		s := &samples[i]
		if prev != nil && prev.sshOK && s.sshOK {
			if (s.bootID != "" && prev.bootID != "" && s.bootID != prev.bootID) ||
				(s.uptimeS > 0 && prev.uptimeS > 0 && s.uptimeS < prev.uptimeS-1) {
				boots++
			} else if s.pid != "" && prev.pid != "" && s.pid != prev.pid {
				pids++
			}
		}
		if prev != nil && prev.sshOK && !s.sshOK {
			sshLoss++
		}
		prev = s
	}
	anySSH := false
	for _, s := range samples {
		anySSH = anySSH || s.sshOK
	}
	switch {
	case !anySSH:
		v = append(v, msgVerdictNoSSH)
	case boots > 0:
		v = append(v, fmt.Sprintf(msgVerdictReboot, boots))
	case pids > 0:
		v = append(v, fmt.Sprintf(msgVerdictKestrelRestart, pids))
	case sshLoss > 0:
		v = append(v, fmt.Sprintf(msgVerdictSSHLoss, sshLoss))
	default:
		v = append(v, msgVerdictStableNoLink)
	}
	return v
}

const probeCmd = `echo UPTIME=$(cat /proc/uptime); ` +
	`echo BOOTID=$(cat /proc/sys/kernel/random/boot_id 2>/dev/null); ` +
	`echo PID=$(pidof kestrel-gnd 2>/dev/null || pgrep -f kestrel-gnd | head -1); ` +
	`echo PAIRED=$(ls /var/lib/kestrel/peer 2>/dev/null | wc -l); ` +
	`echo SETTINGS=$(grep -hE 'pc_screen|usb_stream|hud_refresh|radio' /persist/fpvos/kestrel/*.conf /var/lib/kestrel/*.conf 2>/dev/null | tr '\n' ';'); ` +
	`echo LINK=$(tail -n 200 /run/kestrel-gnd/current.log 2>/dev/null | grep -iE 'searching|handshake|link up|link down|peer|paired|keyframe' | tail -3 | tr '\n' '|')`

func dial(host string) (*ssh.Client, error) {
	cfg := &ssh.ClientConfig{
		User:            "root",
		Auth:            []ssh.AuthMethod{ssh.Password("root")},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         4 * time.Second,
	}
	return ssh.Dial("tcp", net.JoinHostPort(host, "22"), cfg)
}

func probe(host string) sample {
	at := time.Now()
	client, err := dial(host)
	if err != nil {
		return sample{at: at, err: err.Error()}
	}
	defer client.Close()
	sess, err := client.NewSession()
	if err != nil {
		return sample{at: at, err: err.Error()}
	}
	defer sess.Close()
	var buf bytes.Buffer
	sess.Stdout = &buf
	sess.Stderr = &buf
	// Sentinel + one reread: SSH output over CX10 USB truncates.
	for attempt := 0; attempt < 3; attempt++ {
		buf.Reset()
		_ = sess.Run(probeCmd + "; echo __CX10_END__")
		if strings.Contains(buf.String(), "__CX10_END__") {
			return parseSample(buf.String(), at)
		}
		sess2, err := client.NewSession()
		if err != nil {
			break
		}
		sess.Close()
		sess = sess2
		sess.Stdout = &buf
		sess.Stderr = &buf
	}
	return sample{at: at, err: "truncated output"}
}

func main() {
	host := flag.String("host", "192.168.3.1", "goggles address")
	seconds := flag.Int("seconds", 180, "watch duration")
	flag.Parse()
	code := run(*host, *seconds, os.Stdout)
	fmt.Println(msgPressEnter)
	bufio.NewReader(os.Stdin).ReadString('\n')
	os.Exit(code)
}

func run(host string, seconds int, console io.Writer) int {
	exe, _ := os.Executable()
	logName := filepath.Join(filepath.Dir(exe),
		"cx10-nolink-watch-"+time.Now().Format("20060102-150405")+".log")
	logFile, err := os.Create(logName)
	if err != nil {
		fmt.Fprintf(console, "log: %v\n", err)
		return 1
	}
	defer logFile.Close()
	log := io.MultiWriter(console, logFile)
	fmt.Fprintln(log, msgTitle)
	fmt.Fprintln(log, msgIntro)
	fmt.Fprintf(log, "log: %s\n", logName)

	var samples []sample
	deadline := time.Now().Add(time.Duration(seconds) * time.Second)
	for {
		s := probe(host)
		samples = append(samples, s)
		if s.sshOK {
			fmt.Fprintf(log, "[%s] uptime=%.0fs pid=%s paired=%s settings=%s link=%s\n",
				s.at.Format("15:04:05"), s.uptimeS, s.pid, s.paired, s.settings, s.linkTail)
		} else {
			fmt.Fprintf(log, "[%s] SSH FAIL %s\n", s.at.Format("15:04:05"), s.err)
		}
		if time.Now().After(deadline) {
			break
		}
		time.Sleep(5 * time.Second)
	}
	fmt.Fprintln(log, "\n== "+msgSummary+" ==")
	for _, line := range classify(samples) {
		fmt.Fprintf(log, "- %s\n", line)
	}
	fmt.Fprintln(log, msgDone, logName)
	return 0
}
