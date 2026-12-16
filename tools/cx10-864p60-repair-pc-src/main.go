// cx10-864p60-repair: one-click repair for a 864p60 probe run that was
// interrupted by power loss before its restore step.
//
// Cause: the probe sets sky_<MAC>_ch0_fps 120 -> 60 in
// /var/lib/kestrel/receiver.conf (persisted on /persist) and restores it
// at the end; its backup lives in /tmp, which a reboot wipes. Power cut
// mid-probe therefore leaves 1536x864@60 stored. That mode is not in
// kestrel-gnd's kFpvModes table (720p60/90/100, 864p120/144,
// 1080p60/100), load_sky_config() matches no menu entry for it, and the
// IMAGE > Video Mode row shows blank; check_air_modes() also only
// matches table entries, so no fallback replaces it.
//
// Repair: read-only preflight first (model, conf ch0 lines, md5, log
// tail). Only exact 1536x864@60 entries are touched, back to
// 1536x864@120. Backup is written beside receiver.conf on /persist and
// md5-gated before anything else; if kestrel cannot be confirmed
// stopped, nothing is overwritten (Dot's restore-stop warning). After
// the edit the scope is verified (only the target fps changed), kestrel
// is restarted, and fresh log lines are watched for a restored/air
// 864p120 report. No air report is not a failure by itself (air unit
// may be off): conf readback 120 + kestrel running is the repair
// verdict, the fresh report is the on-air confirmation. Candidate, not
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
	"sort"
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
// body, so callers gate on it instead of ignoring it.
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
	// Beside receiver.conf on /persist, not /tmp: a reboot must not wipe
	// the only copy of the pre-repair config (that is how the probe's
	// backup was lost).
	backupPath = confPath + ".pre-864repair"
	initScript = "/etc/init.d/S60kestrel-gnd"
)

var reSkyKey = regexp.MustCompile(`sky_[0-9A-Fa-f]+`)

func redact(s string) string { return reSkyKey.ReplaceAllString(s, "sky_XXXX") }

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
	reConfLine = regexp.MustCompile(`(?m)^(sky_[0-9A-Fa-f]+)_ch0_(w|h|fps):\s*(\d+)\s*$`)
	reMD5Line  = regexp.MustCompile(`(?m)^([0-9a-fA-F]{32})[ \t]+\*?(\S+)\s*$`)
)

// knownModes mirrors kestrel-gnd kFpvModes (radio/ar8030_sky.cpp). A
// stored mode outside this table matches no menu entry.
var knownModes = map[[3]int]bool{
	{1280, 720, 60}:  true, // 720p60
	{1280, 720, 90}:  true, // 720p90 (P1 Air)
	{1280, 720, 120}: true, // 720p100 (wire 120)
	{1536, 864, 120}: true, // 864p120
	{1536, 864, 144}: true, // 864p144
	{1920, 1080, 60}: true, // 1080p60
	{1920, 1080, 120}: true, // 1080p100 (wire 120)
}

var probeResidue = [3]int{1536, 864, 60}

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

// diagnose splits stored modes into probe residue (exact 1536x864@60,
// the only thing this tool repairs) and other unknown modes (reported,
// never guessed at).
func diagnose(modes map[string][3]int) (targets, unknown []string) {
	for k, v := range modes {
		switch {
		case v == probeResidue:
			targets = append(targets, k)
		case !knownModes[v]:
			unknown = append(unknown, k)
		}
	}
	sort.Strings(targets)
	sort.Strings(unknown)
	return targets, unknown
}

// repairScopeOK: every target must now be 1536x864@120 and every other
// unit's stored mode must be unchanged.
func repairScopeOK(before, after map[string][3]int, targets []string) bool {
	if len(before) != len(after) {
		return false
	}
	isTarget := map[string]bool{}
	for _, k := range targets {
		isTarget[k] = true
		if after[k] != [3]int{1536, 864, 120} {
			return false
		}
	}
	for k, v := range before {
		if !isTarget[k] && after[k] != v {
			return false
		}
	}
	return true
}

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

// freshSeen reports whether fresh log text shows the repaired mode being
// loaded (restored cfg) or reported by the air unit, and whether any
// 864@60 line still appears.
func freshSeen(text string) (seen120, seen60 bool) {
	for _, m := range reRestored.FindAllStringSubmatch(text, -1) {
		if m[2] == "1536" && m[3] == "864" && m[4] == "120" {
			seen120 = true
		}
		if m[2] == "1536" && m[3] == "864" && m[4] == "60" {
			seen60 = true
		}
	}
	for _, m := range reAirRep.FindAllStringSubmatch(text, -1) {
		if m[1] == "1536" && m[2] == "864" && m[3] == "120" {
			seen120 = true
		}
		if m[1] == "1536" && m[2] == "864" && m[3] == "60" {
			seen60 = true
		}
	}
	return seen120, seen60
}

// ---- fresh-log reads (no stale tail), same mechanism as the probe ----

type freshLog struct {
	marker   string
	markerOK bool
	inode    string
	size     int64 // -1 when unknown
}

const logGrepPat = `restored camera cfg|air unit reports ch0|SET_CHN_RES|Mbps video=`

func freshOffset(recInode string, recSize int64, curInode string, curSize int64) int64 {
	if recSize < 0 || curSize < recSize {
		return 0
	}
	if recInode != "" && curInode != "" && recInode != curInode {
		return 0
	}
	return recSize
}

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
		marker: fmt.Sprintf("cx10-864p60-repair-marker-%d", time.Now().UnixNano()),
		size:   -1,
	}
	out, _ := sectionE(r, log, label+": fresh-log marker",
		"echo '"+f.marker+"' >> "+kestrelLog+" 2>/dev/null; echo MARKER_RC=$?; "+
			"wc -c < "+kestrelLog+" 2>/dev/null; ls -i "+kestrelLog+" 2>/dev/null; echo META_END")
	rc, size, inode := parseLogMeta(out)
	f.markerOK = rc == 0
	f.size, f.inode = size, inode
	fmt.Fprintf(log, "fresh-log: marker appended=%v size=%d inode=%s\n", f.markerOK, f.size, f.inode)
	return f
}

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

// stopKestrel verifies by process state that kestrel is gone. Callers
// must not overwrite receiver.conf unless this returns true: a running
// kestrel could rewrite it, and an unconfirmed stop is not a stop.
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
	dryRun := flag.Bool("dry-run", false, "preflight only, write nothing")
	flag.Parse()
	code := run(*host, *dryRun, os.Stdout)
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

const grepLogTail = "grep -aE '" + logGrepPat + "' " + kestrelLog + " 2>/dev/null | tail -"

func run(host string, dryRun bool, console io.Writer) int {
	fmt.Fprintln(console, "========================================")
	fmt.Fprintln(console, msgTitle)
	fmt.Fprintln(console, msgIntro)
	fmt.Fprintln(console, "========================================")
	exe, _ := os.Executable()
	logName := filepath.Join(filepath.Dir(exe),
		"cx10-864p60-repair-"+time.Now().Format("20060102-150405")+".log")
	logFile, err := os.Create(logName)
	if err != nil {
		fmt.Fprintf(console, "log create failed: %v\n", err)
		return 1
	}
	defer logFile.Close()
	log := io.MultiWriter(console, logFile)
	fmt.Fprintf(log, "log: %s\ndry-run: %v\n", logName, dryRun)
	done := func(code int) int {
		fmt.Fprintf(log, "\n%s %s\n", msgDone, logName)
		return code
	}

	client, err := connect(host, log)
	if err != nil {
		fmt.Fprintln(log, msgNoConnect)
		return done(1)
	}
	defer client.Close()
	r := sshRunner{client}

	model, _ := sectionE(r, log, "model/uptime",
		"cat /proc/device-tree/model 2>/dev/null; echo; cat /proc/device-tree/compatible 2>/dev/null | tr '\\0' ' '; echo; uptime")
	if !reModel.MatchString(model) {
		fmt.Fprintln(log, msgNotCX10)
		return done(1)
	}
	sectionE(r, log, "before: mode/link log tail", grepLogTail+"30")
	conf, _ := sectionE(r, log, "receiver.conf ch0 lines",
		"ls -l "+confPath+" 2>&1; grep -E '^sky_[0-9A-Fa-f]+_ch0_(w|h|fps):' "+confPath+" 2>/dev/null; md5sum "+confPath+" 2>/dev/null; echo CONF_END")
	modes := confModes(conf)
	preflightMD5 := parseMD5s(conf)[confPath]
	if len(modes) == 0 || preflightMD5 == "" {
		fmt.Fprintln(log, msgConfEmpty)
		return done(1)
	}
	for k, v := range modes {
		fmt.Fprintf(log, "stored %s ch0=%dx%d@%d known=%v\n", redact(k), v[0], v[1], v[2], knownModes[v])
	}
	targets, unknown := diagnose(modes)
	if len(unknown) > 0 {
		fmt.Fprintf(log, "unknown stored modes (not probe residue, not touched): %s\n",
			redact(strings.Join(unknown, ",")))
	}
	if len(targets) == 0 {
		if len(unknown) > 0 {
			fmt.Fprintln(log, msgUnknownMode)
			return done(1)
		}
		fmt.Fprintln(log, msgAlreadyOK)
		return done(0)
	}
	fmt.Fprintf(log, "probe residue found: %d unit(s) stored 1536x864@60\n", len(targets))
	if dryRun {
		fmt.Fprintln(log, msgDryRunDone)
		return done(0)
	}

	// Backup beside the conf on /persist, md5-gated before kestrel is
	// stopped or anything edited.
	bakOut, bakErr := sectionE(r, log, "backup receiver.conf",
		"cp "+confPath+" "+backupPath+" && sync && md5sum "+confPath+" "+backupPath)
	if bakErr != nil || !backupOK(parseMD5s(bakOut), preflightMD5) {
		fmt.Fprintln(log, msgBackupFailed)
		return done(1)
	}
	fmt.Fprintln(log, "backup verified: conf md5 == backup md5 == preflight md5")

	if !stopKestrel(r, log, "stop kestrel") {
		// Unconfirmed stop: do not overwrite. receiver.conf is untouched;
		// only the backup copy was written.
		fmt.Fprintln(log, msgStopFailed)
		return done(1)
	}

	var sed strings.Builder
	sed.WriteString("sed -i")
	for _, k := range targets {
		fmt.Fprintf(&sed, " 's/^%s_ch0_fps:.*/%s_ch0_fps: 120/'", k, k)
	}
	sed.WriteString(" " + confPath + " && sync")
	_, editErr := sectionE(r, log, "repair ch0_fps 60 -> 120 (residue units only)", sed.String())
	verify, verifyErr := sectionE(r, log, "verify conf after repair",
		"grep -E '^sky_[0-9A-Fa-f]+_ch0_(w|h|fps):' "+confPath)
	if editErr != nil || verifyErr != nil || !repairScopeOK(modes, confModes(verify), targets) {
		fmt.Fprintln(log, msgEditFailed)
		// Kestrel is confirmed stopped, so rolling back cannot race it.
		rbOut, rbErr := sectionE(r, log, "rollback to backup",
			"cp "+backupPath+" "+confPath+" && sync && md5sum "+confPath+" "+backupPath)
		rbMD5 := parseMD5s(rbOut)
		fmt.Fprintf(log, "rollback md5 match: %v\n",
			rbErr == nil && rbMD5[confPath] != "" && rbMD5[confPath] == rbMD5[backupPath])
		startKestrel(r, log, "start kestrel after rollback")
		return done(2)
	}
	fmt.Fprintln(log, "repair verified in conf: residue now 1536x864@120, other units unchanged")

	fresh := captureFresh(r, log, "repair")
	started := startKestrel(r, log, "start kestrel")
	if !started {
		fmt.Fprintln(log, msgStartFailed)
	}
	seen120, seen60 := false, false
	end := time.Now().Add(30 * time.Second)
	for started && time.Now().Before(end) {
		time.Sleep(3 * time.Second)
		a, b := freshSeen(fresh.poll(r, log, "monitor (fresh lines only)"))
		seen120 = seen120 || a
		seen60 = seen60 || b
		if seen120 {
			break
		}
	}
	// Final conf readback: kestrel must not have rewritten the mode back.
	finalConf, finalErr := sectionE(r, log, "final conf readback",
		"grep -E '^sky_[0-9A-Fa-f]+_ch0_(w|h|fps):' "+confPath)
	confOK := finalErr == nil && repairScopeOK(modes, confModes(finalConf), targets)
	fmt.Fprintf(log, "repair checks: conf120OK=%v kestrelRunning=%v fresh864p120=%v fresh864p60=%v\n",
		confOK, started, seen120, seen60)
	switch {
	case confOK && started && seen120 && !seen60:
		fmt.Fprintln(log, msgFixedVerified)
		return done(0)
	case confOK && started && !seen60:
		fmt.Fprintln(log, msgFixedNoAir)
		return done(0)
	default:
		fmt.Fprintln(log, msgFixUnverified)
		return done(2)
	}
}
