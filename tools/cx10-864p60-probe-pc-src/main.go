// cx10-864p60-probe v3: one-click zero-firmware-change probe whether the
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
//
// v2 safety gating (Dot critique, verified in v1 code): v1 discarded the
// backup step result and judged restore success by the air report alone,
// runChecked ignored the RC it appended, and monitors grepped the log
// tail, which can contain pre-probe 864p120 lines (stale false positive).
// v2 requires backup md5 == conf md5 (== preflight md5) before touching
// anything; restore success requires restored md5 == backup md5 AND conf
// readback 1536x864@120 AND fresh post-restore-start air report 864p120
// (marker/offset-bounded log reads, never stale tail); nonzero RC is an
// error; stop/start are verified by process state.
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

// parseRC extracts the sentinel RC runChecked appends. ok=false means the
// output is incomplete/truncated (sentinel missing or unparsable).
func parseRC(out string) (body string, rc int, ok bool) {
	idx := strings.LastIndex(out, "__CX10_END_RC=")
	if idx < 0 {
		return "", 0, false
	}
	rest := strings.TrimSpace(out[idx+len("__CX10_END_RC="):])
	// RC is the first token; anything after it is not part of the reply.
	if sp := strings.IndexAny(rest, " \t\r\n"); sp >= 0 {
		rest = rest[:sp]
	}
	n, err := strconv.Atoi(rest)
	if err != nil {
		return "", 0, false
	}
	return out[:idx], n, true
}

// runChecked runs cmd with a completion sentinel. Missing sentinel means
// truncated output over the lossy SSH link: re-read (commands used here
// are idempotent or read-only at retry points; a command whose sentinel
// arrived is never rerun). A nonzero RC is returned as an error with the
// body, so callers gate on it instead of ignoring it (v1 bug).
func runChecked(r runner, cmd string, log io.Writer) (string, error) {
	wrapped := "{ " + cmd + "; }; echo __CX10_END_RC=$?"
	for attempt := 1; attempt <= 5; attempt++ {
		out, err := r.run(wrapped)
		if body, rc, ok := parseRC(out); ok {
			if rc != 0 {
				return body, fmt.Errorf("command rc=%d: %s", rc, redact(cmd))
			}
			return body, nil
		}
		fmt.Fprintf(log, "retry %d (err=%v)\n", attempt, err)
		time.Sleep(600 * time.Millisecond)
	}
	return "", fmt.Errorf("output incomplete x5: %s", redact(cmd))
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
	initScript = "/etc/init.d/S60kestrel-gnd"
)

var reSkyKey = regexp.MustCompile(`sky_[0-9A-Fa-f]+`)

func redact(s string) string { return reSkyKey.ReplaceAllString(s, "sky_XXXX") }

// sectionE logs a command and its output and returns both, so no caller
// can silently discard a failed step (v1 discarded the backup result).
func sectionE(r runner, log io.Writer, title, cmd string) (string, error) {
	fmt.Fprintf(log, "\n== %s\n$ %s\n", title, redact(cmd))
	out, err := runChecked(r, cmd, log)
	if out != "" {
		fmt.Fprint(log, redact(out))
		if !strings.HasSuffix(out, "\n") {
			fmt.Fprintln(log)
		}
	}
	if err != nil {
		fmt.Fprintf(log, "(failed: %v)\n", err)
	}
	return out, err
}

var (
	reModel    = regexp.MustCompile(`(?i)CX10|F401|Goggles L|ascent-f401|goggles-l`)
	reRestored = regexp.MustCompile(`\[(sky_[0-9A-Fa-f]+)\] restored camera cfg: ch0=(\d+)x(\d+)@(\d+)`)
	reAirRep   = regexp.MustCompile(`air unit reports ch0=(\d+)x(\d+)@(\d+)`)
	reSetChn   = regexp.MustCompile(`SET_CHN_RES ch0 (\d+)x(\d+)@(\d+)`)
	reStat     = regexp.MustCompile(`frames=(\d+) lost=(\d+).*video=([0-9.]+) Mbps`)
	reConfLine = regexp.MustCompile(`(?m)^(sky_[0-9A-Fa-f]+)_ch0_(w|h|fps):\s*(\d+)\s*$`)
	reMD5Line  = regexp.MustCompile(`(?m)^([0-9a-fA-F]{32})[ \t]+\*?(\S+)\s*$`)
)

// confModes returns every sky unit's stored ch0 w/h/fps in conf text.
func confModes(conf string) map[string][3]int {
	vals := map[string]map[string]int{}
	for _, m := range reConfLine.FindAllStringSubmatch(conf, -1) {
		if vals[m[1]] == nil {
			vals[m[1]] = map[string]int{}
		}
		vals[m[1]][m[2]], _ = strconv.Atoi(m[3])
	}
	out := map[string][3]int{}
	for k, v := range vals {
		if v["w"] > 0 && v["h"] > 0 && v["fps"] > 0 {
			out[k] = [3]int{v["w"], v["h"], v["fps"]}
		}
	}
	return out
}

// confMode returns w,h,fps stored for key in receiver.conf text.
func confMode(conf, key string) (w, h, fps int, ok bool) {
	m, ok := confModes(conf)[key]
	return m[0], m[1], m[2], ok
}

// editScopeOK: after the sed, the linked unit must be 1536x864@60 and
// every other unit's stored mode must be byte-for-byte the preflight
// values (sed must not have touched anything else).
func editScopeOK(before, after map[string][3]int, key string) bool {
	if after[key] != [3]int{1536, 864, 60} {
		return false
	}
	if len(before) != len(after) {
		return false
	}
	for k, v := range before {
		if k == key {
			continue
		}
		if after[k] != v {
			return false
		}
	}
	return true
}

// parseMD5s maps path -> md5 from md5sum output. A truncated reply simply
// yields fewer entries; callers require the exact paths they need.
func parseMD5s(out string) map[string]string {
	m := map[string]string{}
	for _, mm := range reMD5Line.FindAllStringSubmatch(out, -1) {
		m[mm[2]] = strings.ToLower(mm[1])
	}
	return m
}

// backupOK: conf and backup md5 both present, equal, and equal to the
// preflight conf md5 when one was captured.
func backupOK(md5s map[string]string, preflightMD5 string) bool {
	conf, cok := md5s[confPath]
	bak, bok := md5s[backupPath]
	if !cok || !bok || conf == "" || conf != bak {
		return false
	}
	return preflightMD5 == "" || conf == preflightMD5
}

// restoreChecks is the v2 restore verdict: ALL three must hold. v1
// returned only the air report and merely logged the md5 result.
type restoreChecks struct {
	md5OK     bool // restored conf md5 == backup md5
	conf120OK bool // conf readback for linked key is 1536x864@120
	fresh120  bool // fresh post-restore-start air report 864p120
}

func (c restoreChecks) ok() bool { return c.md5OK && c.conf120OK && c.fresh120 }

func (c restoreChecks) failed() []string {
	var f []string
	if !c.md5OK {
		f = append(f, "conf-md5!=backup-md5")
	}
	if !c.conf120OK {
		f = append(f, "conf-readback!=1536x864@120")
	}
	if !c.fresh120 {
		f = append(f, "no-fresh-air-report-864p120")
	}
	return f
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

// currentMode returns the linked unit key (from the last restored-cfg
// line) and the CURRENT mode: the last mode event in log order among
// restored-cfg and air-report lines. Restored cfg is only printed at
// link time, so switching mode in the menu afterwards (720p60 ->
// 864p120, seen on hardware 2026-12-16) leaves it stale while the air
// report shows the real current mode; v2 checked restored only and
// falsely refused. An air report older than the last restored line is
// stale (previous link) and does not count.
func currentMode(logText string) (key string, w, h, fps int, ok bool) {
	restored := reRestored.FindAllStringSubmatchIndex(logText, -1)
	if len(restored) == 0 {
		return "", 0, 0, 0, false
	}
	last := restored[len(restored)-1]
	key = logText[last[2]:last[3]]
	w, _ = strconv.Atoi(logText[last[4]:last[5]])
	h, _ = strconv.Atoi(logText[last[6]:last[7]])
	fps, _ = strconv.Atoi(logText[last[8]:last[9]])
	for _, m := range reAirRep.FindAllStringSubmatchIndex(logText, -1) {
		if m[0] > last[0] {
			w, _ = strconv.Atoi(logText[m[2]:m[3]])
			h, _ = strconv.Atoi(logText[m[4]:m[5]])
			fps, _ = strconv.Atoi(logText[m[6]:m[7]])
		}
	}
	return key, w, h, fps, true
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

// ---- fresh-log reads (no stale tail) ----
//
// Before a kestrel start, captureFresh appends a unique marker to the
// kestrel log (kestrel is stopped at that point) and records inode+size.
// Polls then read only content after the marker; if the marker is gone
// the log was truncated/rotated on restart, so the whole current file is
// fresh. If appending the marker failed, polls fall back to byte offset:
// same inode and size >= recorded offset reads from the offset, while an
// inode change or shrink (rotation/truncation) reads from 0. Either way
// pre-start lines can never satisfy a post-start check.
type freshLog struct {
	marker   string
	markerOK bool
	inode    string
	size     int64 // -1 when unknown
}

const logGrepPat = `restored camera cfg|air unit reports ch0|SET_CHN_RES|Mbps video=`

// freshOffset decides where a poll starts reading. Pure for tests.
func freshOffset(recInode string, recSize int64, curInode string, curSize int64) int64 {
	if recSize < 0 || curSize < recSize {
		return 0 // unknown or truncated/rotated: whole file is fresh
	}
	if recInode != "" && curInode != "" && recInode != curInode {
		return 0 // rotated to a new file
	}
	return recSize
}

// parseLogMeta parses "MARKER_RC=<n>\n<size>\n<inode> <path>" capture
// output; missing fields stay zero/-1 rather than guessing.
func parseLogMeta(out string) (markerRC int, size int64, inode string) {
	markerRC, size = -1, -1
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "MARKER_RC="):
			markerRC, _ = strconv.Atoi(strings.TrimPrefix(line, "MARKER_RC="))
		case line == "":
		default:
			fields := strings.Fields(line)
			if len(fields) == 1 {
				if n, err := strconv.ParseInt(fields[0], 10, 64); err == nil {
					size = n
				}
			} else if len(fields) >= 2 {
				inode = fields[0]
			}
		}
	}
	return markerRC, size, inode
}

func captureFresh(r runner, log io.Writer, label string) freshLog {
	f := freshLog{
		marker: fmt.Sprintf("cx10-864p60-probe-v3-marker-%d", time.Now().UnixNano()),
		size:   -1,
	}
	// Final echo keeps RC 0 deliberately: every field is parsed and a
	// missing log/marker is handled by the offset fallback, not by RC.
	out, _ := sectionE(r, log, label+": fresh-log marker",
		"echo '"+f.marker+"' >> "+kestrelLog+" 2>/dev/null; echo MARKER_RC=$?; "+
			"wc -c < "+kestrelLog+" 2>/dev/null; ls -i "+kestrelLog+" 2>/dev/null; echo META_END")
	rc, size, inode := parseLogMeta(out)
	f.markerOK = rc == 0
	f.size, f.inode = size, inode
	fmt.Fprintf(log, "fresh-log: marker appended=%v size=%d inode=%s\n", f.markerOK, f.size, f.inode)
	return f
}

// poll returns only log lines written after captureFresh, filtered to the
// lines observe() understands. Pipelines end in tail (RC 0) on purpose:
// grep finding nothing yet is normal while waiting, not an error.
func (f freshLog) poll(r runner, log io.Writer, label string) string {
	var cmd string
	if f.markerOK {
		cmd = "if grep -aq '" + f.marker + "' " + kestrelLog + " 2>/dev/null; then " +
			"sed -n '/" + f.marker + "/,$p' " + kestrelLog + " 2>/dev/null | tail -n +2; " +
			"else cat " + kestrelLog + " 2>/dev/null; fi | grep -aE '" + logGrepPat + "' | tail -20"
		out, _ := sectionE(r, log, label, cmd)
		return out
	}
	meta, _ := sectionE(r, log, label+" (log meta)",
		"wc -c < "+kestrelLog+" 2>/dev/null; ls -i "+kestrelLog+" 2>/dev/null; echo META_END")
	_, curSize, curInode := parseLogMeta(meta)
	off := freshOffset(f.inode, f.size, curInode, curSize)
	cmd = fmt.Sprintf("dd if=%s bs=1 skip=%d 2>/dev/null | grep -aE '%s' | tail -20",
		kestrelLog, off, logGrepPat)
	out, _ := sectionE(r, log, label, cmd)
	return out
}

// ---- kestrel process state ----

// parseProcCount parses `ps | grep '[k]estrel-gnd' | wc -l` output.
// (grep -c would exit 1 on zero matches and false-block; wc exits 0.)
func parseProcCount(out string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(out))
	return n, err == nil
}

func kestrelCount(r runner, log io.Writer, label string) (int, bool) {
	out, err := sectionE(r, log, label, "ps | grep '[k]estrel-gnd' | wc -l")
	if err != nil {
		return 0, false
	}
	return parseProcCount(out)
}

// stopKestrel stops kestrel and verifies by process state that it is
// gone before anyone edits receiver.conf (a running kestrel could
// rewrite it). One re-stop after re-probing state; never blind-rerun.
func stopKestrel(r runner, log io.Writer, label string) bool {
	for attempt := 1; attempt <= 2; attempt++ {
		_, err := sectionE(r, log, label, initScript+" stop")
		if err != nil {
			fmt.Fprintf(log, "stop rc error (attempt %d): %v; judging by process state\n", attempt, err)
		}
		for i := 0; i < 4; i++ {
			if n, ok := kestrelCount(r, log, label+": process check"); ok && n == 0 {
				return true
			}
			time.Sleep(1 * time.Second)
		}
		fmt.Fprintf(log, "kestrel still running after stop attempt %d\n", attempt)
	}
	return false
}

// startKestrel starts kestrel and verifies a process appears. A nonzero
// start RC with a running process is logged and judged by state; no
// process is a failure the caller must surface.
func startKestrel(r runner, log io.Writer, label string) bool {
	_, err := sectionE(r, log, label, initScript+" start")
	if err != nil {
		fmt.Fprintf(log, "start rc error: %v; judging by process state\n", err)
	}
	for i := 0; i < 6; i++ {
		if n, ok := kestrelCount(r, log, label+": process check"); ok && n > 0 {
			return true
		}
		time.Sleep(1 * time.Second)
	}
	fmt.Fprintln(log, "kestrel process not running after start")
	return false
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

// grepLogTail is preflight-only (read-only state snapshot). Post-start
// monitors must use freshLog.poll, never this tail (stale lines).
const grepLogTail = "grep -aE '" + logGrepPat + "' " + kestrelLog + " 2>/dev/null | tail -"

func run(host string, monitorSec int, dryRun bool, console io.Writer) int {
	fmt.Fprintln(console, "========================================")
	fmt.Fprintln(console, msgTitle)
	fmt.Fprintln(console, msgIntro)
	fmt.Fprintln(console, msgRestore)
	fmt.Fprintln(console, "========================================")
	exe, _ := os.Executable()
	logName := filepath.Join(filepath.Dir(exe),
		"cx10-864p60-probe-v3-"+time.Now().Format("20060102-150405")+".log")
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

	model, _ := sectionE(r, log, "model/uptime",
		"cat /proc/device-tree/model 2>/dev/null; echo; cat /proc/device-tree/compatible 2>/dev/null | tr '\\0' ' '; echo; uptime")
	if !reModel.MatchString(model) {
		fmt.Fprintln(log, msgNotCX10)
		return 1
	}
	before, _ := sectionE(r, log, "before: mode/link", grepLogTail+"30")
	key, w, h, fps, ok := currentMode(before)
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
	conf, confErr := sectionE(r, log, "receiver.conf ch0 lines",
		"grep -E '^sky_[0-9A-Fa-f]+_ch0_(w|h|fps):' "+confPath+" 2>/dev/null; md5sum "+confPath)
	cw, ch, cfps, cok := confMode(conf, key)
	preflightMD5 := parseMD5s(conf)[confPath]
	if confErr != nil || !cok || cw != 1536 || ch != 864 || cfps != 120 || preflightMD5 == "" {
		fmt.Fprintln(log, msgConfMismatch)
		return 1
	}
	preModes := confModes(conf)
	fmt.Fprintf(log, "preflight OK: linked unit stored 1536x864@120, stats present, conf md5 captured\n")
	if dryRun {
		fmt.Fprintln(log, msgDryRunDone)
		fmt.Fprintf(log, "\n%s %s\n", msgDone, logName)
		return 0
	}

	// Backup first, and GATE on it: conf md5 must equal backup md5 and
	// the preflight md5 before kestrel is stopped or anything edited.
	// v1 discarded this result and proceeded regardless.
	bakOut, bakErr := sectionE(r, log, "backup receiver.conf",
		"cp "+confPath+" "+backupPath+" && sync && md5sum "+confPath+" "+backupPath)
	if bakErr != nil || !backupOK(parseMD5s(bakOut), preflightMD5) {
		fmt.Fprintln(log, msgBackupFailed)
		fmt.Fprintf(log, "\n%s %s\n", msgDone, logName)
		return 1
	}
	fmt.Fprintln(log, "backup verified: conf md5 == backup md5 == preflight md5")

	restore := func() bool {
		var checks restoreChecks
		stopped := stopKestrel(r, log, "restore: stop kestrel")
		if !stopped {
			fmt.Fprintln(log, "restore: kestrel did not stop; copy still attempted, checks below decide")
		}
		// Copy back, then verify md5 pair + conf readback. On mismatch,
		// re-probe actual state first; retry the copy at most once and
		// only if the re-probe still shows a mismatch.
		for attempt := 1; attempt <= 2; attempt++ {
			out, cpErr := sectionE(r, log, "restore: put backup back",
				"cp "+backupPath+" "+confPath+" && sync && md5sum "+confPath+" "+backupPath)
			md5s := parseMD5s(out)
			checks.md5OK = cpErr == nil && md5s[confPath] != "" && md5s[confPath] == md5s[backupPath]
			confOut, confErr := sectionE(r, log, "restore: conf readback",
				"grep -E '^"+key+"_ch0_(w|h|fps):' "+confPath)
			rw, rh, rfps, rok := confMode(confOut, key)
			checks.conf120OK = confErr == nil && rok && rw == 1536 && rh == 864 && rfps == 120
			fmt.Fprintf(log, "restore attempt %d: md5OK=%v conf120OK=%v\n", attempt, checks.md5OK, checks.conf120OK)
			if checks.md5OK && checks.conf120OK {
				break
			}
			if attempt == 2 {
				break
			}
			// Re-probe actual state before any retry (never blind-rerun):
			// the copy may have landed and only the reply was truncated.
			probe, _ := sectionE(r, log, "restore: re-probe state before retry",
				"md5sum "+confPath+" "+backupPath+"; grep -E '^"+key+"_ch0_(w|h|fps):' "+confPath)
			pm := parseMD5s(probe)
			pw, ph, pfps, pok := confMode(probe, key)
			if pm[confPath] != "" && pm[confPath] == pm[backupPath] &&
				pok && pw == 1536 && ph == 864 && pfps == 120 {
				checks.md5OK, checks.conf120OK = true, true
				fmt.Fprintln(log, "restore: re-probe shows backup already in place, no retry needed")
				break
			}
			if !stopped {
				stopped = stopKestrel(r, log, "restore: stop kestrel before retry")
			}
			fmt.Fprintln(log, "restore: re-probe still mismatched, retrying copy once")
		}
		fresh := captureFresh(r, log, "restore")
		started := startKestrel(r, log, "restore: start kestrel")
		if !started {
			fmt.Fprintln(log, msgStartFailed)
		}
		var ro observation
		end := time.Now().Add(40 * time.Second)
		for time.Now().Before(end) {
			time.Sleep(3 * time.Second)
			observe(fresh.poll(r, log, "restore monitor (fresh lines only)"), time.Now(), &ro)
			if ro.airRep120 {
				break
			}
		}
		// Fresh report only counts if kestrel actually stopped and was
		// restarted; a never-stopped instance reporting 120 proves nothing
		// about the restored config being loaded.
		checks.fresh120 = ro.airRep120 && stopped
		// Final conf readback: kestrel must not have rewritten the mode
		// on start. (md5 judged at copy time; a formatting rewrite by
		// kestrel would not by itself fail restore.)
		finalConf, finalErr := sectionE(r, log, "restore: final conf readback",
			"grep -E '^"+key+"_ch0_(w|h|fps):' "+confPath)
		fw, fh, ffps, fok := confMode(finalConf, key)
		if finalErr != nil || !fok || fw != 1536 || fh != 864 || ffps != 120 {
			checks.conf120OK = false
		}
		fmt.Fprintf(log, "restore checks: md5OK=%v conf120OK=%v freshAir120=%v\n",
			checks.md5OK, checks.conf120OK, checks.fresh120)
		if !checks.ok() {
			fmt.Fprintf(log, "%s (failed: %s)\n", msgRestoreUnverified, strings.Join(checks.failed(), ", "))
		}
		return checks.ok()
	}

	if !stopKestrel(r, log, "stop kestrel") {
		fmt.Fprintln(log, msgStopFailed)
		restored := restore()
		fmt.Fprintf(log, "\n%s %s\n", msgDone, logName)
		if !restored {
			return 2
		}
		return 1
	}
	_, editErr := sectionE(r, log, "set ch0_fps 120 -> 60 (linked unit only)",
		"sed -i 's/^"+key+"_ch0_fps:.*/"+key+"_ch0_fps: 60/' "+confPath+
			" && grep -E '^"+key+"_ch0_(w|h|fps):' "+confPath+" && sync")
	verify, verifyErr := sectionE(r, log, "verify conf before start",
		"grep -E '^sky_[0-9A-Fa-f]+_ch0_(w|h|fps):' "+confPath)
	if editErr != nil || verifyErr != nil || !editScopeOK(preModes, confModes(verify), key) {
		fmt.Fprintln(log, msgEditFailed)
		restored := restore()
		fmt.Fprintf(log, "\n%s %s\n", msgDone, logName)
		if !restored {
			return 2
		}
		return 1
	}
	fresh := captureFresh(r, log, "probe")
	if !startKestrel(r, log, "start kestrel (864p60 attempt)") {
		fmt.Fprintln(log, msgStartFailed)
		restored := restore()
		fmt.Fprintf(log, "\n%s %s\n", msgDone, logName)
		if !restored {
			return 2
		}
		return 1
	}

	var obs observation
	end := time.Now().Add(time.Duration(monitorSec) * time.Second)
	for time.Now().Before(end) {
		time.Sleep(3 * time.Second)
		observe(fresh.poll(r, log, "monitor 864p60 (fresh lines only)"), time.Now(), &obs)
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
