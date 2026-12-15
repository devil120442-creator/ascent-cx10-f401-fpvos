// cx10-120fps-diag: one-click read-only diagnostic for 120fps stutter
// on CX10 lou-base r72+.
//
// SSH (read-only, writes nothing on device): identity, refresh-sync
// setting, screen-lock/pacing lines, link stats, Stats/latency lines.
// Monitors the kestrel log for a window while the user watches 120fps,
// parses pacing counters (held dropped / replaced / late), frame/link
// stats deltas (lost/damaged/resent/stalled, video/link/SNR) and prints
// a verdict separating pacing, decode/RF loss and frame-spacing causes.
// Candidate, not hardware-confirmed.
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
		if err != nil && strings.Contains(err.Error(), "command timeout") && attempt >= 2 {
			break
		}
		time.Sleep(600 * time.Millisecond)
	}
	return "", fmt.Errorf("output incomplete x5: %s", cmd)
}

// Per-command hard timeout: a single slow device command (e.g. a grep
// wandering into large files on SD) must never hang the whole tool.
// On timeout the session is closed, which kills the remote command.
const cmdTimeout = 12 * time.Second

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
		return buf.String(), fmt.Errorf("command timeout after %s (session closed, remote command killed)", cmdTimeout)
	}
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
	reModel  = regexp.MustCompile(`(?i)CX10|F401|Goggles L|ascent-f401|goggles-l`)
	rePacing = regexp.MustCompile(`cx10 pacing \[(\d+):1\]: in order (\d+)s \(held dropped (\d+), replaced (\d+), late (\d+)\)`)
	reStat   = regexp.MustCompile(`frames=(\d+) lost=(\d+).*mcs=(-?\d+) bw=([0-9.]+) MHz link=([0-9.]+) Mbps video=([0-9.]+) Mbps.*snr=([0-9.]+)dB freq=(\d+).*damaged=(\d+)/(\d+) resent=(\d+)/(\d+) stalled=(\d+)`)
)

type pacingSample struct{ ratio, inOrder, heldDropped, replaced, late int }

type statSample struct {
	frames, lost, damaged, resent, stalled int64
	mcs, freq                              int
	bw, link, video, snr                   float64
}

type observation struct {
	pacing     []pacingSample
	stats      []statSample
	trimHeld   bool
	syncLines  int
	statsLines int
	seen       map[string]bool
}

func (o *observation) observe(text string) {
	if o.seen == nil {
		o.seen = map[string]bool{}
	}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || o.seen[line] {
			continue
		}
		o.seen[line] = true
		if strings.Contains(line, "trim held at 0") {
			o.trimHeld = true
		}
		if m := rePacing.FindStringSubmatch(line); m != nil {
			p := pacingSample{}
			p.ratio, _ = strconv.Atoi(m[1])
			p.inOrder, _ = strconv.Atoi(m[2])
			p.heldDropped, _ = strconv.Atoi(m[3])
			p.replaced, _ = strconv.Atoi(m[4])
			p.late, _ = strconv.Atoi(m[5])
			o.pacing = append(o.pacing, p)
		}
		if m := reStat.FindStringSubmatch(line); m != nil {
			s := statSample{}
			s.frames, _ = strconv.ParseInt(m[1], 10, 64)
			s.lost, _ = strconv.ParseInt(m[2], 10, 64)
			s.mcs, _ = strconv.Atoi(m[3])
			s.bw, _ = strconv.ParseFloat(m[4], 64)
			s.link, _ = strconv.ParseFloat(m[5], 64)
			s.video, _ = strconv.ParseFloat(m[6], 64)
			s.snr, _ = strconv.ParseFloat(m[7], 64)
			s.freq, _ = strconv.Atoi(m[8])
			s.damaged, _ = strconv.ParseInt(m[9], 10, 64)
			s.resent, _ = strconv.ParseInt(m[11], 10, 64)
			s.stalled, _ = strconv.ParseInt(m[13], 10, 64)
			o.stats = append(o.stats, s)
		}
		low := strings.ToLower(line)
		if strings.Contains(low, "display_lock") || strings.Contains(low, "refresh sync") ||
			strings.Contains(low, "sync:") || strings.Contains(low, "lead") {
			o.syncLines++
		}
		if strings.Contains(low, "p50") || strings.Contains(low, "p99") ||
			strings.Contains(low, "spacing") || strings.Contains(low, "latency") ||
			strings.Contains(low, "smooth") {
			o.statsLines++
		}
	}
}

func verdict(o observation) string {
	if len(o.pacing) == 0 {
		return msgNoPacing
	}
	held, repl, late, inOrder := 0, 0, 0, 0
	for _, p := range o.pacing {
		held += p.heldDropped
		repl += p.replaced
		late += p.late
		inOrder += p.inOrder
	}
	var dLost, dDamaged, dStalled int64
	if len(o.stats) >= 2 {
		a, b := o.stats[0], o.stats[len(o.stats)-1]
		dLost, dDamaged, dStalled = b.lost-a.lost, b.damaged-a.damaged, b.stalled-a.stalled
	}
	switch {
	case dLost > 0 || dStalled > 0 || dDamaged > 20:
		return msgRFOrDecode
	case late > 30:
		return msgLateFlip
	case repl > 30:
		return msgReplaced
	case held > 0 && inOrder == 0:
		return msgPacingNotInOrder
	default:
		return msgPacingOKSpacing
	}
}

func summarize(log io.Writer, o observation) {
	held, repl, late, inOrder := 0, 0, 0, 0
	ratio := 0
	for _, p := range o.pacing {
		held += p.heldDropped
		repl += p.replaced
		late += p.late
		inOrder += p.inOrder
		ratio = p.ratio
	}
	fmt.Fprintf(log, "pacing samples=%d ratio=%d:1 in_order_s=%d held_dropped=%d replaced=%d late=%d trim_held=%v\n",
		len(o.pacing), ratio, inOrder, held, repl, late, o.trimHeld)
	if len(o.stats) > 0 {
		a, b := o.stats[0], o.stats[len(o.stats)-1]
		minVideo, maxVideo, minSNR := b.video, b.video, b.snr
		for _, s := range o.stats {
			if s.video < minVideo {
				minVideo = s.video
			}
			if s.video > maxVideo {
				maxVideo = s.video
			}
			if s.snr < minSNR {
				minSNR = s.snr
			}
		}
		fmt.Fprintf(log, "link samples=%d frames_delta=%d lost_delta=%d damaged_delta=%d resent_delta=%d stalled_delta=%d\n",
			len(o.stats), b.frames-a.frames, b.lost-a.lost, b.damaged-a.damaged, b.resent-a.resent, b.stalled-a.stalled)
		fmt.Fprintf(log, "last mcs=%d bw=%.4gMHz link=%.2fMbps video=%.2fMbps (min %.2f max %.2f) snr=%.1fdB (min %.1f) freq=%d\n",
			b.mcs, b.bw, b.link, b.video, minVideo, maxVideo, b.snr, minSNR, b.freq)
	} else {
		fmt.Fprintln(log, "link samples=0 (no picture/link stats in window)")
	}
	fmt.Fprintf(log, "sync/lead lines=%d stats/latency/spacing lines=%d\n", o.syncLines, o.statsLines)
	fmt.Fprintln(log, verdict(o))
}

func main() {
	host := flag.String("host", "192.168.3.1", "device address")
	monitor := flag.Int("monitor", 30, "seconds to monitor (watch 120fps during this)")
	flag.Parse()
	code := run(*host, *monitor, os.Stdout)
	fmt.Println(msgPressEnter)
	bufio.NewReader(os.Stdin).ReadString('\n')
	os.Exit(code)
}

func run(host string, monitorSec int, console io.Writer) int {
	fmt.Fprintln(console, "========================================")
	fmt.Fprintln(console, msgTitle)
	fmt.Fprintln(console, msgIntro)
	fmt.Fprintln(console, "========================================")
	exe, _ := os.Executable()
	logName := filepath.Join(filepath.Dir(exe),
		"cx10-120fps-diag-v2-"+time.Now().Format("20060102-150405")+".log")
	logFile, err := os.Create(logName)
	if err != nil {
		fmt.Fprintf(console, "log create failed: %v\n", err)
		return 1
	}
	defer logFile.Close()
	log := io.MultiWriter(console, logFile)
	fmt.Fprintf(log, "log: %s\nmonitor: %ds\n", logName, monitorSec)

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
		"cat /proc/device-tree/model 2>/dev/null; echo; cat /proc/device-tree/compatible 2>/dev/null | tr '\\0' ' '; echo; uptime; date")
	if !reModel.MatchString(model) {
		fmt.Fprintln(log, msgNotCX10)
		return 1
	}
	var obs observation
	obs.observe(section(r, log, "refresh-sync setting",
		"find /persist/fpvos /mnt/sd/fpvos -maxdepth 2 -type f -size -256k 2>/dev/null | head -40 | while read f; do grep -aH 'display_lock' \"$f\" 2>/dev/null; done | head -20; tail -n 3000 "+kestrelLog+" 2>/dev/null | grep -aiE 'refresh sync|display_lock|sync.*lead|lead.*sync' | tail -20"))
	obs.observe(section(r, log, "screen lock / pacing (history)",
		"tail -n 3000 "+kestrelLog+" 2>/dev/null | grep -aE 'screen lock|cx10 pacing|trim held' | tail -30"))

	fmt.Fprintf(log, "\n%s\n", msgWatchNow)
	end := time.Now().Add(time.Duration(monitorSec) * time.Second)
	for time.Now().Before(end) {
		time.Sleep(5 * time.Second)
		obs.observe(section(r, log, "monitor pacing/link",
			"tail -n 3000 "+kestrelLog+" 2>/dev/null | grep -aE 'cx10 pacing|screen lock' | tail -10; tail -n 3000 "+kestrelLog+" 2>/dev/null | grep -a 'Mbps video=' | tail -3"))
	}
	obs.observe(section(r, log, "stats/latency/spacing lines",
		"tail -n 3000 "+kestrelLog+" 2>/dev/null | grep -aiE 'p50|p99|spacing|latency|smooth|shown|decoded|skipped|keyframe' | tail -30"))
	obs.observe(section(r, log, "diag tail",
		"tail -n 3000 "+kestrelLog+" 2>/dev/null | grep -aE 'ar8030: diag' | tail -10"))
	obs.observe(section(r, log, "final pacing/link",
		"tail -n 3000 "+kestrelLog+" 2>/dev/null | grep -aE 'cx10 pacing|screen lock' | tail -20; tail -n 3000 "+kestrelLog+" 2>/dev/null | grep -a 'Mbps video=' | tail -10"))

	fmt.Fprintf(log, "\n== %s\n", msgSummary)
	summarize(log, obs)
	fmt.Fprintf(log, "\n%s %s\n", msgDone, logName)
	return 0
}
