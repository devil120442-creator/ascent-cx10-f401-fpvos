// cx10-40mhz-bench: one-click 40MHz bench for CX10 lou-base.
//
// Preflight (read-only): identity variant, recent link stats, caps
// line. Then writes gear 5 to /tmp/bw.req over SSH (runtime experiment
// interface, not saved, auto-reverts after 3s without new picture),
// monitors the kestrel log for bandwidth gear / bw / link / video
// lines and prints a verdict. Candidate, not hardware-confirmed.
// Run only after r64 pairing is confirmed; bench, do not fly.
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
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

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
	reStat  = regexp.MustCompile(`mcs=(-?\d+) bw=([0-9.]+) MHz link=([0-9.]+) Mbps video=([0-9.]+) Mbps`)
	reGear  = regexp.MustCompile(`bandwidth gear (\d+) -> (\d+): air <- (-?\d+), ours -> (-?\d+)`)
	reCaps  = regexp.MustCompile(`caps: up to (\d+) MHz \(SET 22 -> (-?\d+)\)`)
	reModel = regexp.MustCompile(`(?i)CX10|F401|Goggles L|ascent-f401|goggles-l`)
)

type observation struct {
	gearSeen, kept, reverted bool
	maxBW, maxLink, maxVideo float64
	lastBW                   float64
	statLines                int
}

func observe(text string, o *observation) {
	for _, m := range reStat.FindAllStringSubmatch(text, -1) {
		bw, _ := strconv.ParseFloat(m[2], 64)
		link, _ := strconv.ParseFloat(m[3], 64)
		video, _ := strconv.ParseFloat(m[4], 64)
		o.statLines++
		o.lastBW = bw
		if bw > o.maxBW {
			o.maxBW = bw
		}
		if link > o.maxLink {
			o.maxLink = link
		}
		if video > o.maxVideo {
			o.maxVideo = video
		}
	}
	if reGear.MatchString(text) {
		o.gearSeen = true
	}
	if strings.Contains(text, "kept:") && strings.Contains(text, "pictures in 3 s") {
		o.kept = true
	}
	if strings.Contains(text, "no picture in 3 s - back to gear") {
		o.reverted = true
	}
}

func verdict(o observation) string {
	switch {
	case o.reverted:
		return msgReverted
	case !o.gearSeen:
		return msgNoGearLine
	case o.maxBW >= 40 && (o.maxLink > 26 || o.maxVideo > 26):
		return msgSuccess
	case o.maxBW >= 40:
		return msgKeptLow
	default:
		return msgStay20
	}
}

func main() {
	host := flag.String("host", "192.168.3.1", "device address")
	gear := flag.Int("gear", 5, "bandwidth gear 0..5 (5=40MHz)")
	monitor := flag.Int("monitor", 20, "seconds to monitor after writing bw.req")
	flag.Parse()
	if *gear < 0 || *gear > 5 {
		fmt.Println("gear must be 0..5")
		os.Exit(2)
	}
	code := run(*host, *gear, *monitor, os.Stdout)
	fmt.Println(msgPressEnter)
	bufio.NewReader(os.Stdin).ReadString('\n')
	os.Exit(code)
}

func run(host string, gear, monitorSec int, console io.Writer) int {
	fmt.Fprintln(console, "========================================")
	fmt.Fprintln(console, msgTitle)
	fmt.Fprintln(console, msgIntro)
	fmt.Fprintln(console, msgRevert)
	fmt.Fprintln(console, "========================================")
	exe, _ := os.Executable()
	logName := filepath.Join(filepath.Dir(exe),
		"cx10-40mhz-bench-"+time.Now().Format("20060102-150405")+".log")
	logFile, err := os.Create(logName)
	if err != nil {
		fmt.Fprintf(console, "log create failed: %v\n", err)
		return 1
	}
	defer logFile.Close()
	log := io.MultiWriter(console, logFile)
	fmt.Fprintf(log, "log: %s\ngear: %d\n", logName, gear)

	addr := net.JoinHostPort(host, "22")
	deadline := time.Now().Add(60 * time.Second)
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

	model := section(r, log, "model/uptime",
		"cat /proc/device-tree/model 2>/dev/null; echo; cat /proc/device-tree/compatible 2>/dev/null | tr '\\0' ' '; echo; uptime")
	if !reModel.MatchString(model) {
		fmt.Fprintln(log, msgNotCX10)
		return 1
	}
	before := section(r, log, "before: caps/paired/link stats",
		"grep -a 'caps: up to' "+kestrelLog+" 2>/dev/null | tail -5; grep -ai 'paired air units count' "+kestrelLog+" 2>/dev/null | tail -3; grep -a 'Mbps video=' "+kestrelLog+" 2>/dev/null | tail -5")
	var pre observation
	observe(before, &pre)
	if pre.statLines == 0 {
		fmt.Fprintln(log, msgNotLinked)
		return 1
	}
	fmt.Fprintf(log, "preflight: last bw=%.4g MHz max link=%.2f Mbps max video=%.2f Mbps\n",
		pre.lastBW, pre.maxLink, pre.maxVideo)
	if m := reCaps.FindAllStringSubmatch(before, -1); len(m) > 0 {
		fmt.Fprintf(log, "caps: up to %s MHz (SET 22 -> %s)\n", m[len(m)-1][1], m[len(m)-1][2])
	}

	// Single write: the runtime experiment interface. Judge by device
	// state (file consumed + gear line), never blindly rewrite.
	section(r, log, "write bw.req",
		fmt.Sprintf("echo %d > /tmp/bw.req; echo BWREQ_WRITTEN=%d; ls -la /tmp/bw.req 2>&1", gear, gear))

	var obs observation
	end := time.Now().Add(time.Duration(monitorSec) * time.Second)
	for time.Now().Before(end) {
		time.Sleep(2 * time.Second)
		out := section(r, log, "monitor",
			"grep -aE 'bandwidth gear|Mbps video=' "+kestrelLog+" 2>/dev/null | tail -8; ls /tmp/bw.req 2>&1")
		observe(out, &obs)
		// tail window may drop the gear line; check whole log once kept/reverted unknown
		if !obs.gearSeen || (!obs.kept && !obs.reverted) {
			full := section(r, log, "gear lines",
				"grep -a 'bandwidth gear' "+kestrelLog+" 2>/dev/null | tail -10")
			observe(full, &obs)
		}
		if obs.kept || obs.reverted {
			// keep monitoring a few more seconds for bitrate to settle
			if time.Until(end) > 8*time.Second {
				end = time.Now().Add(8 * time.Second)
			}
		}
	}
	final := section(r, log, "final link stats",
		"grep -a 'Mbps video=' "+kestrelLog+" 2>/dev/null | tail -10")
	observe(final, &obs)

	fmt.Fprintf(log, "\n== %s\n", msgSummary)
	fmt.Fprintf(log, "gear line seen: %v, kept: %v, reverted: %v\n", obs.gearSeen, obs.kept, obs.reverted)
	fmt.Fprintf(log, "max bw=%.4g MHz (bw_step 5=40), max link=%.2f Mbps, max video=%.2f Mbps, last bw=%.4g MHz\n",
		obs.maxBW, obs.maxLink, obs.maxVideo, obs.lastBW)
	fmt.Fprintln(log, verdict(obs))
	fmt.Fprintln(log, msgRevert)
	fmt.Fprintf(log, "\n%s %s\n", msgDone, logName)
	return 0
}
