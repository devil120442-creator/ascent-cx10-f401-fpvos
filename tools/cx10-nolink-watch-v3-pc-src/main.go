// cx10-nolink-watch v3: read-only watch for "cannot link to the
// air unit / keeps rebooting" plus "still recording after the
// aircraft powered off" (CX10, 2026-12-17 reports on r89).
// v3 fixes the v2 verdict holes Dot flagged: boot comparison
// keeps the last successful sample across SSH failures (a reboot
// during an SSH gap is no longer missed) and boot_id is printed;
// recording growth is judged per same filename only (switching
// to a bigger file is not growth); link/dvr log lines count only
// when newly seen after the first-sample baseline, so old tail
// lines cannot fake a relink or an armed trigger, and recording
// vs link coexistence needs the new link-up inside a rec-open
// window. A timestamped event timeline aligns REC start/stop,
// link events and boot changes against the user's noted
// power-off time.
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
	recFile  string
	recSize  int64
	recFD    string
	dvrTail  string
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
		case "REC":
			// name:size:mtime
			parts := strings.Split(v, ":")
			if len(parts) >= 2 {
				s.recFile = parts[0]
				s.recSize, _ = strconv.ParseInt(parts[1], 10, 64)
			}
		case "RECFD":
			s.recFD = v
		case "DVR":
			s.dvrTail = v
		}
	}
	return s
}

func shortBoot(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

// newLines returns tail lines not in seen, adding them to seen.
// The first sample only seeds the baseline: lines already in the
// log tail before the watch started are never counted as events.
func newLines(tail string, seen map[string]bool, baseline bool) []string {
	var out []string
	for _, ln := range strings.Split(tail, "|") {
		ln = strings.TrimSpace(ln)
		if ln == "" || seen[ln] {
			continue
		}
		seen[ln] = true
		if !baseline {
			out = append(out, ln)
		}
	}
	return out
}

func isLinkUp(ln string) bool {
	l := strings.ToLower(ln)
	return strings.Contains(l, "linked") || strings.Contains(l, "link up")
}

// classify turns the sample series into verdict lines, then a
// timestamped event timeline. Reboot/kestrel/SSH-loss are counted
// independently: the last successful sample is kept across SSH
// failures, so success -> SSH fail -> different boot_id still
// counts as a reboot, with the SSH gap reported separately.
func classify(samples []sample) []string {
	var v, timeline []string
	boots, pids, sshLoss := 0, 0, 0
	anySSH := false
	var lastOK *sample
	sshDown := false
	seenLink, seenDVR := map[string]bool{}, map[string]bool{}
	baselineDone := false
	recOpenNow, recWasOpen := false, false
	recGrowing, recSwitched := false, false
	newLinkUp, linkUpWhileRec := false, false
	newArmed := false
	var prevRecFile string
	var prevRecSize int64 = -1
	for i := range samples {
		s := &samples[i]
		ts := s.at.Format("15:04:05")
		if !s.sshOK {
			if lastOK != nil && !sshDown {
				sshLoss++
				timeline = append(timeline, fmt.Sprintf("[%s] %s", ts, msgEvSSHDown))
			}
			sshDown = true
			continue
		}
		anySSH = true
		if sshDown && lastOK != nil {
			timeline = append(timeline, fmt.Sprintf("[%s] %s", ts, msgEvSSHBack))
		}
		sshDown = false
		if lastOK != nil {
			if (s.bootID != "" && lastOK.bootID != "" && s.bootID != lastOK.bootID) ||
				(s.uptimeS > 0 && lastOK.uptimeS > 0 && s.uptimeS < lastOK.uptimeS-1) {
				boots++
				timeline = append(timeline, fmt.Sprintf("[%s] "+msgEvBoot, ts, shortBoot(lastOK.bootID), shortBoot(s.bootID)))
			} else if s.pid != "" && lastOK.pid != "" && s.pid != lastOK.pid {
				pids++
				timeline = append(timeline, fmt.Sprintf("[%s] "+msgEvPid, ts, lastOK.pid, s.pid))
			}
		}
		// Recording: growth only within the same filename.
		if s.recFile != "" {
			if prevRecFile != "" && s.recFile != prevRecFile {
				recSwitched = true
				timeline = append(timeline, fmt.Sprintf("[%s] "+msgEvRecSwitch, ts, s.recFile))
				prevRecSize = -1
			}
			if prevRecSize >= 0 && s.recFile == prevRecFile && s.recSize > prevRecSize {
				recGrowing = true
			}
			prevRecFile, prevRecSize = s.recFile, s.recSize
		}
		recWasOpen = recOpenNow
		recOpenNow = s.recFD != "" && s.recFD != "0"
		if recOpenNow && !recWasOpen && baselineDone {
			timeline = append(timeline, fmt.Sprintf("[%s] %s", ts, msgEvRecOpen))
		}
		if !recOpenNow && recWasOpen {
			timeline = append(timeline, fmt.Sprintf("[%s] %s", ts, msgEvRecClose))
		}
		// Link/dvr events: only lines newly seen after baseline.
		for _, ln := range newLines(s.linkTail, seenLink, !baselineDone) {
			timeline = append(timeline, fmt.Sprintf("[%s] link: %s", ts, ln))
			if isLinkUp(ln) {
				newLinkUp = true
				if recOpenNow || recWasOpen {
					linkUpWhileRec = true
				}
			}
		}
		for _, ln := range newLines(s.dvrTail, seenDVR, !baselineDone) {
			timeline = append(timeline, fmt.Sprintf("[%s] dvr: %s", ts, ln))
			if strings.Contains(ln, "armed") {
				newArmed = true
			}
		}
		baselineDone = true
		lastOK = s
	}
	switch {
	case !anySSH:
		v = append(v, msgVerdictNoSSH)
	default:
		if boots > 0 {
			v = append(v, fmt.Sprintf(msgVerdictReboot, boots))
		}
		if pids > 0 {
			v = append(v, fmt.Sprintf(msgVerdictKestrelRestart, pids))
		}
		if sshLoss > 0 {
			v = append(v, fmt.Sprintf(msgVerdictSSHLoss, sshLoss))
		}
		if boots == 0 && pids == 0 && sshLoss == 0 {
			v = append(v, msgVerdictStableNoLink)
		}
	}
	// Recording vs link. Growth means writes were flushed to the
	// same file, not proof of new frames at that instant; a file
	// switch alone is not growth. Link-up counts only from new
	// log lines after the baseline, and coexistence only when
	// that new link-up fell inside a rec-open window.
	switch {
	case recGrowing && !newLinkUp:
		v = append(v, msgVerdictRecGrowingNoLink)
	case recOpenNow && !recGrowing && !newLinkUp:
		v = append(v, msgVerdictRecOpenNoLink)
	case linkUpWhileRec:
		v = append(v, msgVerdictRecOpenLinkUp)
	}
	if recSwitched {
		v = append(v, msgVerdictRecSwitched)
	}
	if newArmed {
		v = append(v, msgVerdictNewArmed)
	}
	if len(timeline) > 0 {
		v = append(v, msgTimeline)
		v = append(v, timeline...)
	}
	return v
}

const probeCmd = `echo UPTIME=$(cat /proc/uptime); ` +
	`echo BOOTID=$(cat /proc/sys/kernel/random/boot_id 2>/dev/null); ` +
	`echo PID=$(pidof kestrel-gnd 2>/dev/null || pgrep -f kestrel-gnd | head -1); ` +
	`echo PAIRED=$(ls /var/lib/kestrel/peer 2>/dev/null | wc -l); ` +
	`echo SETTINGS=$(grep -hE 'pc_screen|usb_stream|hud_refresh|radio|rec_on_arm|record' /persist/fpvos/kestrel/*.conf /var/lib/kestrel/*.conf 2>/dev/null | tr '\n' ';'); ` +
	`echo LINK=$(tail -n 300 /run/kestrel-gnd/current.log 2>/dev/null | grep -iE 'searching|handshake|link state|link up|link down|peer|paired|keyframe' | tail -3 | tr '\n' '|'); ` +
	`echo REC=$(f=$(ls -t /media/dvr/*.mp4 2>/dev/null | head -1); if [ -n "$f" ]; then echo "$f:$(stat -c %s "$f" 2>/dev/null):$(stat -c %Y "$f" 2>/dev/null)"; fi); ` +
	`echo RECFD=$(ls -l /proc/$(pidof kestrel-gnd 2>/dev/null | cut -d' ' -f1)/fd 2>/dev/null | grep -c mp4); ` +
	`echo DVR=$(tail -n 300 /run/kestrel-gnd/current.log 2>/dev/null | grep -E 'dvr:|DVR:' | tail -3 | tr '\n' '|')`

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
		"cx10-nolink-watch-v3-"+time.Now().Format("20060102-150405")+".log")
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
			fmt.Fprintf(log, "[%s] uptime=%.0fs boot=%s pid=%s paired=%s settings=%s rec=%s:%d recfd=%s dvr=%s link=%s\n",
				s.at.Format("15:04:05"), s.uptimeS, shortBoot(s.bootID), s.pid, s.paired, s.settings, s.recFile, s.recSize, s.recFD, s.dvrTail, s.linkTail)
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
