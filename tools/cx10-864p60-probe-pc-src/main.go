// cx10-864p60-probe: one-click zero-firmware-change probe whether the
// current air unit directly accepts 1536x864@60.
//
// Mechanism (verified in kestrel-gnd source, work-rebase tree):
// load_sky_config() reads sky_<MAC>_ch0_w/h/fps from receiver.conf into
// mode_w/h/fps, and apply_video_mode() sends SET_CHN_RES with exactly
// those values after the handshake -- the same path --ar8030-mode uses,
// which the CX10 launcher does not pass. check_air_modes() only matches
// known kFpvModes entries, so 1536x864@60 is not replaced by a fallback.
// So: back up receiver.conf, stop kestrel, set only the linked unit's
// ch0_fps 120 -> 60, restart kestrel, watch ack / air-reported ch0 /
// decoded frames rate, then ALWAYS restore the backup and restart and
// verify 864p120 is back. Bench only, do not fly. Candidate, not
// hardware-confirmed.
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

type runner interface {
	run(cmd string) (string, error)
}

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
		return buf.String(), fmt.Errorf("ssh command timeout 20s")
	}
}

const (
	kestrelLog = "/run/kestrel-gnd/current.log"
	confPath   = "/var/lib/kestrel/receiver.conf"
	backupPath = "/tmp/cx10-864p60-probe-backup.conf"
)

var reSkyKey = regexp.MustCompile(`sky_[0-9A-Fa-f]+`)

func redact(s string) string { return reSkyKey.ReplaceAllString(s, "sky_XXXX") }

func section(r runner, log io.Writer, title, cmd string) string {
	fmt.Fprintf(log, "\n== %s\n$ %s\n", title, redact(cmd))
	out, err := runChecked(r, cmd, log)
	if err != nil {
		fmt.Fprintf(log, "(failed: %v)\n", err)
		return ""
	}
	fmt.Fprint(log, redact(out))
	if out != "" && !strings.HasSuffix(out, "\n") {
		fmt.Fprintln(log)
	}
	return out
}

var (
	reModel    = regexp.MustCompile(`(?i)CX10|F401|Goggles L|ascent-f401|goggles-l`)
	reRestored = regexp.MustCompile(`\[(sky_[0-9A-Fa-f]+)\] restored camera cfg: ch0=(\d+)x(\d+)@(\d+)`)
	reAirRep   = regexp.MustCompile(`air unit reports ch0=(\d+)x(\d+)@(\d+)`)
	reSetChn   = regexp.MustCompile(`SET_CHN_RES ch0 (\d+)x(\d+)@(\d+)`)
	reStat     = regexp.MustCompile(`frames=(\d+) lost=(\d+).*video=([0-9.]+) Mbps`)
	reConfLine = regexp.MustCompile(`(?m)^(sky_[0-9A-Fa-f]+)_ch0_(w|h|fps):\s*(\d+)\s*$`)
)

// confMode returns w,h,fps stored for key in receiver.conf text.
func confMode(conf, key string) (w, h, fps int, ok bool) {
	vals := map[string]int{}
	for _, m := range reConfLine.FindAllStringSubmatch(conf, -1) {
		if m[1] == key {
			vals[m[2]], _ = strconv.Atoi(m[3])
		}
	}
	w, h, fps = vals["w"], vals["h"], vals["fps"]
	return w, h, fps, w > 0 && h > 0 && fps > 0
}

// lastRestored returns key,w,h,fps of the last restored-camera-cfg line.
func lastRestored(logText string) (key string, w, h, fps int, ok bool) {
	ms := reRestored.FindAllStringSubmatch(logText, -1)
	if len(ms) == 0 {
		return "", 0, 0, 0, false
	}
	m := ms[len(ms)-1]
	w, _ = strconv.Atoi(m[2])
	h, _ = strconv.Atoi(m[3])
	fps, _ = strconv.Atoi(m[4])
	return m[1], w, h, fps, true
}

type sample struct {
	at     time.Time
	frames uint64
	video  float64
}

type observation struct {
	setChn60    bool // SET_CHN_RES 1536x864@60 sent
	notAcked    bool
	airRep60    bool // air unit reports ch0=1536x864@60
	airRep120   bool
	airRepOther string
	samples     []sample
}

func observe(text string, now time.Time, o *observation) {
	for _, m := range reSetChn.FindAllStringSubmatch(text, -1) {
		if m[1] == "1536" && m[2] == "864" && m[3] == "60" {
			o.setChn60 = true
		}
	}
	if strings.Contains(text, "SET_CHN_RES not acknowledged") {
		o.notAcked = true
	}
	for _, m := range reAirRep.FindAllStringSubmatch(text, -1) {
		switch {
		case m[1] == "1536" && m[2] == "864" && m[3] == "60":
			o.airRep60 = true
		case m[1] == "1536" && m[2] == "864" && m[3] == "120":
			o.airRep120 = true
		default:
			o.airRepOther = m[1] + "x" + m[2] + "@" + m[3]
		}
	}
	// Only the newest stat line per poll: frames is cumulative.
	if ms := reStat.FindAllStringSubmatch(text, -1); len(ms) > 0 {
		m := ms[len(ms)-1]
		frames, _ := strconv.ParseUint(m[1], 10, 64)
		video, _ := strconv.ParseFloat(m[3], 64)
		if n := len(o.samples); n == 0 || o.samples[n-1].frames != frames {
			o.samples = append(o.samples, sample{at: now, frames: frames, video: video})
		}
	}
}

// fpsRate estimates decoded pictures/s from cumulative frames samples
// spanning at least minSpan; ok=false when not enough span.
func fpsRate(samples []sample, minSpan time.Duration) (float64, bool) {
	if len(samples) < 2 {
		return 0, false
	}
	first, last := samples[0], samples[len(samples)-1]
	span := last.at.Sub(first.at)
	if span < minSpan || last.frames <= first.frames {
		return 0, false
	}
	return float64(last.frames-first.frames) / span.Seconds(), true
}

func verdict(o observation, rate float64, rateOK bool) string {
	switch {
	case !o.setChn60:
		return msgNoSetChn
	case o.airRep60 && rateOK && rate >= 45 && rate <= 75:
		return msgAccepted60
	case o.airRep60:
		return msgAckOnly
	case o.notAcked:
		return msgRejected
	case o.airRep120 && rateOK && rate > 90:
		return msgStay120
	case o.airRepOther != "":
		return msgOtherMode + o.airRepOther
	default:
		return msgInconclusive
	}
}

func main() {
	host := flag.String("host", "192.168.3.1", "device address")
	monitor := flag.Int("monitor", 45, "seconds to monitor the 864p60 attempt")
	dryRun := flag.Bool("dry-run", false, "preflight only, write nothing")
	flag.Parse()
	code := run(*host, *monitor, *dryRun, os.Stdout)
	fmt.Println(msgPressEnter)
	bufio.NewReader(os.Stdin).ReadString('\n')
	os.Exit(code)
}

func connect(host string, log io.Writer) (*ssh.Client, error) {
	addr := net.JoinHostPort(host, "22")
	deadline := time.Now().Add(60 * time.Second)
	for {
		conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
		if err == nil {
			conn.Close()
			break
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("tcp %s unreachable", addr)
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
	var err error
	for attempt := 1; attempt <= 20; attempt++ {
		client, err = ssh.Dial("tcp", addr, cfg)
		if err == nil {
			return client, nil
		}
		fmt.Fprintf(log, "SSH retry %d (err=%v)\n", attempt, err)
		time.Sleep(2 * time.Second)
	}
	return nil, err
}

const grepLog = "grep -aE 'restored camera cfg|air unit reports ch0|SET_CHN_RES|Mbps video=' " + kestrelLog + " 2>/dev/null | tail -"

func run(host string, monitorSec int, dryRun bool, console io.Writer) int {
	fmt.Fprintln(console, "========================================")
	fmt.Fprintln(console, msgTitle)
	fmt.Fprintln(console, msgIntro)
	fmt.Fprintln(console, msgRestore)
	fmt.Fprintln(console, "========================================")
	exe, _ := os.Executable()
	logName := filepath.Join(filepath.Dir(exe),
		"cx10-864p60-probe-"+time.Now().Format("20060102-150405")+".log")
	logFile, err := os.Create(logName)
	if err != nil {
		fmt.Fprintf(console, "log create failed: %v\n", err)
		return 1
	}
	defer logFile.Close()
	log := io.MultiWriter(console, logFile)
	fmt.Fprintf(log, "log: %s\ndry-run: %v\n", logName, dryRun)

	client, err := connect(host, log)
	if err != nil {
		fmt.Fprintln(log, msgNoConnect)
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
	before := section(r, log, "before: mode/link", grepLog+"30")
	key, w, h, fps, ok := lastRestored(before)
	if !ok || w != 1536 || h != 864 || fps != 120 {
		fmt.Fprintln(log, msgNot864p120)
		return 1
	}
	var pre observation
	observe(before, time.Now(), &pre)
	if len(pre.samples) == 0 {
		fmt.Fprintln(log, msgNotLinked)
		return 1
	}
	conf := section(r, log, "receiver.conf ch0 lines",
		"grep -E '^sky_[0-9A-Fa-f]+_ch0_(w|h|fps):' "+confPath+" 2>/dev/null; md5sum "+confPath)
	cw, ch, cfps, cok := confMode(conf, key)
	if !cok || cw != 1536 || ch != 864 || cfps != 120 {
		fmt.Fprintln(log, msgConfMismatch)
		return 1
	}
	fmt.Fprintf(log, "preflight OK: linked unit stored 1536x864@120, stats present\n")
	if dryRun {
		fmt.Fprintln(log, msgDryRunDone)
		fmt.Fprintf(log, "\n%s %s\n", msgDone, logName)
		return 0
	}

	// Backup first; every later step restores from it.
	section(r, log, "backup receiver.conf",
		"cp "+confPath+" "+backupPath+" && md5sum "+confPath+" "+backupPath)
	restore := func() bool {
		section(r, log, "restore: stop kestrel", "/etc/init.d/S60kestrel-gnd stop; echo STOP_RC=$?")
		out := section(r, log, "restore: put backup back",
			"cp "+backupPath+" "+confPath+" && sync && md5sum "+confPath+" "+backupPath)
		section(r, log, "restore: start kestrel", "/etc/init.d/S60kestrel-gnd start; echo START_RC=$?")
		// Verify by device state: 864p120 reported again or frames moving.
		var ro observation
		end := time.Now().Add(40 * time.Second)
		for time.Now().Before(end) {
			time.Sleep(3 * time.Second)
			t := section(r, log, "restore monitor", grepLog+"20")
			observe(t, time.Now(), &ro)
			if ro.airRep120 {
				break
			}
		}
		md5s := regexp.MustCompile(`(?m)^([0-9a-f]{32})\s`).FindAllStringSubmatch(out, -1)
		md5ok := len(md5s) >= 2 && md5s[0][1] == md5s[1][1]
		fmt.Fprintf(log, "restore: air reports 864p120 again: %v (conf md5 == backup md5: %v)\n", ro.airRep120, md5ok)
		if !ro.airRep120 {
			fmt.Fprintln(log, msgRestoreUnverified)
		}
		return ro.airRep120
	}

	section(r, log, "stop kestrel", "/etc/init.d/S60kestrel-gnd stop; echo STOP_RC=$?; ps | grep -c '[k]estrel-gnd'")
	section(r, log, "set ch0_fps 120 -> 60 (linked unit only)",
		"sed -i 's/^"+key+"_ch0_fps:.*/"+key+"_ch0_fps: 60/' "+confPath+
			"; grep -E '^"+key+"_ch0_(w|h|fps):' "+confPath+"; sync")
	verify := section(r, log, "verify conf before start",
		"grep -E '^sky_[0-9A-Fa-f]+_ch0_(w|h|fps):' "+confPath)
	vw, vh, vfps, vok := confMode(verify, key)
	if !vok || vw != 1536 || vh != 864 || vfps != 60 {
		fmt.Fprintln(log, msgEditFailed)
		restore()
		return 1
	}
	section(r, log, "start kestrel (864p60 attempt)", "/etc/init.d/S60kestrel-gnd start; echo START_RC=$?")

	var obs observation
	end := time.Now().Add(time.Duration(monitorSec) * time.Second)
	for time.Now().Before(end) {
		time.Sleep(3 * time.Second)
		t := section(r, log, "monitor 864p60", grepLog+"20")
		observe(t, time.Now(), &obs)
	}
	rate, rateOK := fpsRate(obs.samples, 9*time.Second)
	fmt.Fprintf(log, "\n== %s\n", msgSummary)
	fmt.Fprintf(log, "SET_CHN_RES 1536x864@60 sent: %v, not acknowledged: %v\n", obs.setChn60, obs.notAcked)
	fmt.Fprintf(log, "air reports 864@60: %v, 864@120: %v, other: %q\n", obs.airRep60, obs.airRep120, obs.airRepOther)
	if rateOK {
		fmt.Fprintf(log, "decoded frames rate: %.1f fps (cumulative frames delta)\n", rate)
	} else {
		fmt.Fprintf(log, "decoded frames rate: not enough samples\n")
	}
	fmt.Fprintln(log, verdict(obs, rate, rateOK))

	restored := restore()
	fmt.Fprintf(log, "\n%s %s\n", msgDone, logName)
	if !restored {
		return 2
	}
	return 0
}
