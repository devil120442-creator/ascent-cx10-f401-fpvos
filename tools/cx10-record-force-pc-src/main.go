// cx10-record-force: CX10 recording diagnostic + SSH force-trigger.
//
// v2: wait for video_fps>0 (up to ~60 s) before force-triggering, so a
// no-picture run is judged [NO-VIDEO] (correct anti-mispress block),
// never a recording-path or dead-key fault; FORCE-DEAD-KEY is reported
// only when video was present, the key count rose and no record: toggle
// line appeared. The write test uses a unique filename and safely
// removes a stale regular-file .cx10-write-test (exact path only), and
// WRITE-SKIP verdicts name the actual skip reason.
//
// r28 still does not record. This tool first collects the same evidence
// as cx10-record-diag, then bypasses the front panel entirely:
//
//	kestrel-gnd --control /run/kestrel-gnd/control --send-key record
//
// On r29+ Key::Record in Live calls apply_receiver("record") exactly
// like the panel REC button; on r28 and earlier it fell through the
// controller silently (keys count rises, recording stays 0, no
// "record: toggle" log line) -- the tool detects and reports that.
// If the socket trigger does not start recording, it then waits 20 s
// for a physical REC press while polling status/log, which separates
// a dead panel (no panel: key=rec line) from a dead recording path
// (toggle logged, no file). A recording it started is stopped again
// after ~10 s; a recording already running is left alone.
//
// Background: lou-base r26 still does not record. The recordings dir is
// decided once at kestrel start by usr/bin/kestrel-gnd-run: SD rw-mounted
// at /mnt/sd and /mnt/sd/fpvos/recordings creatable (and on-card) ->
// --recordings /mnt/sd/fpvos/recordings, else /run/kestrel-gnd/no-sd/
// recordings with storage_ready=false. S45ar9311-sd mounts only when
// exactly one supported filesystem (vfat/exfat/ext4) exists on the card.
//
// SSH (192.168.3.1, root/root = public fpvOS default) collects mount
// state, partitions/blkid, dmesg mmc lines, kestrel cmdline (actual
// --recordings value), DVR settings, recordings listing and kestrel
// log recording lines. The only write is a 1MB test file inside the
// recordings dir (unique name, deleted immediately; a stale regular
// .cx10-write-test at that exact path is removed first), and only when
// /mnt/sd is really rw-mounted (never into the RAM rootfs). Peer/pairing
// files are not
// read; no MAC/serial is printed. Sentinel-checked output, truncated
// reads auto-retried, connection failures retried.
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

// runChecked wraps cmd with an end sentinel; SSH output over the CX10
// USB link truncates recurrently, so a missing sentinel means re-read.
// All commands here are read-only or self-cleaning, safe to repeat.
func runChecked(r runner, cmd string, log io.Writer) (string, error) {
	wrapped := "{ " + cmd + ";}; echo __CX10_END_RC=$?"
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

type diagCmd struct{ key, title, cmd string }

var diagCmds = []diagCmd{
	{"sys", "model/date/uptime", "cat /proc/device-tree/model 2>/dev/null; echo; date; uptime"},
	{"mounts", "mounts /mnt/sd + df", "grep ' /mnt/sd ' /proc/mounts || echo 'NO /mnt/sd MOUNT'; echo ---; df -h /mnt/sd 2>&1; echo ---; mountpoint /mnt/sd 2>&1"},
	{"dirs", "ls -la /mnt/sd tree", "ls -la /mnt/sd 2>&1; echo ---; ls -la /mnt/sd/fpvos 2>&1; echo ---; ls -la /mnt/sd/fpvos/recordings 2>&1 | head -60"},
	{"blk", "block devices / blkid", "ls -l /dev/mmcblk* 2>&1; echo ---; command -v lsblk >/dev/null && lsblk 2>&1 || echo 'no lsblk'; echo ---; for d in /dev/mmcblk*; do echo \"== $d\"; blkid \"$d\" 2>&1; done; echo ---; cat /proc/partitions"},
	{"dmesg", "dmesg mmc/sd/exfat (last 50)", "dmesg 2>/dev/null | grep -iE 'mmc|exfat|vfat|ext4|sdhci|card' | tail -50"},
	{"kestrel", "kestrel ps + cmdline (--recordings)", "ps 2>/dev/null | grep -i kestrel | grep -v grep; echo ---; for p in /proc/[0-9]*/cmdline; do c=$(tr '\\0' ' ' < \"$p\" 2>/dev/null); case \"$c\" in *kestrel*) echo \"$p: $c\";; esac; done"},
	{"dvrconf", "receiver.conf DVR lines", "ls -l /var/lib/kestrel/receiver.conf 2>&1; grep -aiE 'dvr|cx10_dvr|record' /var/lib/kestrel/receiver.conf 2>&1 || echo 'no dvr/record lines (or file missing)'"},
	{"writetest", "write test 1MB (deleted after)", writeTestCmd},
	{"reclist", "recordings listing (max 50)", "echo '== /mnt/sd/fpvos/recordings'; ls -lat /mnt/sd/fpvos/recordings 2>&1 | head -51; echo \"count=$(ls /mnt/sd/fpvos/recordings 2>/dev/null | wc -l)\"; echo '== /run/kestrel-gnd/no-sd/recordings'; ls -lat /run/kestrel-gnd/no-sd/recordings 2>&1 | head -20"},
	{"klog", "kestrel log recording lines (last 50)", "ls -la /run/kestrel-gnd/ 2>&1; echo ---; grep -aiE 'record|dvr|screen-record|storage' /run/kestrel-gnd/current.log 2>/dev/null | tail -50; echo '--- tail current.log'; tail -30 /run/kestrel-gnd/current.log 2>/dev/null; echo '--- SD/kestrel in /var/log/messages'; grep -aE 'SD:|recording' /var/log/messages 2>/dev/null | tail -20"},
	{"panel", "panel/i2c state", "ls -l /dev/i2c-* 2>&1; echo ---; grep -aE 'panel:|record:|screen-record|auto-record' /run/kestrel-gnd/current.log 2>/dev/null | tail -30; echo ---; ps 2>/dev/null | grep -c '[k]estrel-gnd --'"},
	{"radio", "/etc/default/ar9311-radio", "cat /etc/default/ar9311-radio 2>&1 || echo 'MISSING /etc/default/ar9311-radio'; ls /etc/default/ 2>&1"},
}

// Only write in the whole tool. Guarded: runs only when /mnt/sd is a
// real rw mount and the recordings dir already exists (no mkdir, so a
// missing dir is reported, not silently created). Uses a unique test
// filename so a leftover from an earlier run cannot skip the test; a
// stale .cx10-write-test is removed only at that exact path and only
// when it is a regular file, not a symlink/dir (those are kept and
// reported). Always removes the file it created.
const writeTestCmd = `d=/mnt/sd/fpvos/recordings; stale="$d/.cx10-write-test"; f="$d/.cx10-write-test-$$"; ` +
	`if ! awk '$2=="/mnt/sd" && $4 ~ /(^|,)rw(,|$)/{found=1} END{exit !found}' /proc/mounts; then echo 'WRITE_TEST=SKIP not-rw-mounted'; ` +
	`elif [ ! -d "$d" ]; then echo 'WRITE_TEST=SKIP recordings-dir-missing'; ` +
	`else if [ -e "$stale" ] || [ -L "$stale" ]; then ` +
	`if [ -f "$stale" ] && [ ! -L "$stale" ]; then ls -l "$stale"; rm -f -- "$stale"; echo "WRITE_TEST_STALE_CLEANED=removed=$( [ -e "$stale" ] && echo NO || echo yes)"; ` +
	`else echo 'WRITE_TEST_STALE=kept-not-regular-file'; ls -ld "$stale"; fi; fi; ` +
	`if [ -e "$f" ] || [ -L "$f" ]; then echo 'WRITE_TEST=SKIP test-file-already-exists'; ls -ld "$f"; ` +
	`else dd if=/dev/zero of="$f" bs=1024 count=1024 2>&1; rc=$?; ls -l "$f" 2>&1; sync; rm -f -- "$f"; echo "WRITE_TEST_RC=$rc removed=$( [ -e "$f" ] && echo NO || echo yes)"; fi; fi`

var (
	reMountSD = regexp.MustCompile(`(?m)^\S+ /mnt/sd (\S+) (\S+)`)
	reBlkType = regexp.MustCompile(`TYPE="(vfat|exfat|ext4)"`)
	reDFUse   = regexp.MustCompile(`(?m)(\d+)%\s+/mnt/sd\s*$`)
	reWriteRC = regexp.MustCompile(`WRITE_TEST_RC=(\d+)`)
	reRecArg  = regexp.MustCompile(`--recordings\s+(\S+)`)
)

// verdict turns the collected sections into a cause/fix summary.
// Lines carry [CODE] tags identical in both languages.
func verdict(out map[string]string) []string {
	var v []string
	mounts, blk, kestrel, wt := out["mounts"], out["blk"], out["kestrel"], out["writetest"]

	m := reMountSD.FindStringSubmatch(mounts)
	mountedRW := false
	if m == nil {
		v = append(v, vNoMount)
		nFS := len(reBlkType.FindAllString(blk, -1))
		switch {
		case nFS >= 2:
			v = append(v, fmt.Sprintf(vMultiFS, nFS))
		case regexp.MustCompile(`mmcblk[0-9]`).MatchString(blk):
			v = append(v, vNoFS)
		default:
			v = append(v, vNoCard)
		}
	} else if strings.HasPrefix(m[2], "ro") || strings.Contains(m[2], ",ro,") || strings.Contains(m[2], ",ro ") {
		v = append(v, vMountRO)
	} else {
		mountedRW = true
		v = append(v, vMountRW+" ("+m[1]+")")
	}
	if u := reDFUse.FindStringSubmatch(mounts); u != nil {
		if pct, _ := strconv.Atoi(u[1]); pct >= 99 {
			v = append(v, vFull)
		}
	}

	arg := reRecArg.FindStringSubmatch(kestrel)
	argOK := false
	switch {
	case arg == nil:
		v = append(v, vArgMissing)
	case strings.Contains(arg[1], "no-sd"):
		v = append(v, vArgNoSD)
	case arg[1] == "/mnt/sd/fpvos/recordings":
		argOK = true
		v = append(v, vArgSD)
	default:
		v = append(v, "[REC-DIR-OTHER] --recordings = "+arg[1])
	}

	writeOK := false
	// Skip reasons must match the actual WRITE_TEST=SKIP line; a stale
	// leftover test file is not "SD not mounted / dir missing".
	switch {
	case strings.Contains(wt, "WRITE_TEST=SKIP not-rw-mounted"):
		v = append(v, vWriteSkipNotRW)
	case strings.Contains(wt, "WRITE_TEST=SKIP recordings-dir-missing"):
		v = append(v, vWriteSkipDirMissing)
	case strings.Contains(wt, "WRITE_TEST=SKIP test-file-already-exists"):
		v = append(v, vWriteSkipExists)
	case strings.Contains(wt, "WRITE_TEST=SKIP"):
		v = append(v, vWriteSkipUnknown)
	default:
		if rc := reWriteRC.FindStringSubmatch(wt); rc != nil && rc[1] == "0" {
			writeOK = true
			v = append(v, vWriteOK)
		} else {
			v = append(v, vWriteFail)
		}
	}
	if strings.Contains(wt, "WRITE_TEST_STALE_CLEANED=removed=yes") {
		v = append(v, vWriteStaleCleaned)
	}
	if strings.Contains(wt, "WRITE_TEST_STALE=kept-not-regular-file") {
		v = append(v, vWriteStaleKept)
	}

	if mountedRW && argOK && writeOK {
		v = append(v, vAllStorageOK)
	}
	return v
}

func main() {
	host := flag.String("host", "192.168.3.1", "device address")
	flag.Parse()
	code := run(*host, os.Stdout)
	fmt.Println(msgPressEnter)
	bufio.NewReader(os.Stdin).ReadString('\n')
	os.Exit(code)
}

func run(host string, console io.Writer) int {
	fmt.Fprintln(console, "========================================")
	fmt.Fprintln(console, msgTitle)
	fmt.Fprintln(console, msgReadOnly)
	fmt.Fprintln(console, "========================================")
	exe, _ := os.Executable()
	logName := filepath.Join(filepath.Dir(exe),
		"cx10-record-force-v2-"+time.Now().Format("20060102-150405")+".log")
	logFile, err := os.Create(logName)
	if err != nil {
		fmt.Fprintf(console, "log create failed: %v\n", err)
		return 1
	}
	defer logFile.Close()
	log := io.MultiWriter(console, logFile)
	fmt.Fprintf(log, "log: %s\n", logName)

	addr := net.JoinHostPort(host, "22")
	cfg := &ssh.ClientConfig{
		User:            "root",
		Auth:            []ssh.AuthMethod{ssh.Password("root")},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         10 * time.Second,
	}
	// Connection retry: USB network may still be coming up.
	var client *ssh.Client
	deadline := time.Now().Add(120 * time.Second)
	for {
		client, err = ssh.Dial("tcp", addr, cfg)
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			fmt.Fprintf(log, "%s (last err: %v)\n", msgNoConnect, err)
			return 1
		}
		fmt.Fprintf(log, "connect retry... (%v)\n", err)
		time.Sleep(2 * time.Second)
	}
	defer client.Close()
	r := sshRunner{client}

	outs := map[string]string{}
	for _, c := range diagCmds {
		fmt.Fprintf(log, "\n== %s\n$ %s\n", c.title, c.cmd)
		out, err := runChecked(r, c.cmd, log)
		if err != nil {
			fmt.Fprintf(log, "(failed: %v)\n", err)
			continue
		}
		outs[c.key] = out
		fmt.Fprint(log, out)
		if !strings.HasSuffix(out, "\n") {
			fmt.Fprintln(log)
		}
	}
	forceVerdict := forceRecord(r, log)
	fmt.Fprintf(log, "\n== %s\n", msgVerdict)
	for _, line := range forceVerdict {
		fmt.Fprintln(log, line)
	}
	for _, line := range verdict(outs) {
		fmt.Fprintln(log, line)
	}
	fmt.Fprintf(log, "\n%s %s\n", msgDone, logName)
	return 0
}

const sendKey = "/opt/kestrel/bin/kestrel-gnd --control /run/kestrel-gnd/control --send-key "

var (
	reRecording = regexp.MustCompile(`\brecording=(\d)`)
	reScene     = regexp.MustCompile(`\bscene=(\d)`)
	reVideoFPS  = regexp.MustCompile(`\bvideo_fps=(\d+)`)
	reKeys      = regexp.MustCompile(`\bkeys=(\d+)`)
)

func statusField(out string, re *regexp.Regexp) string {
	if m := re.FindStringSubmatch(out); m != nil {
		return m[1]
	}
	return "?"
}

func sendStatus(r runner, log io.Writer, label string) string {
	out, err := runChecked(r, sendKey+"status 2>&1", log)
	fmt.Fprintf(log, "[status %s] err=%v %s\n", label, err, strings.TrimSpace(out))
	return out
}

func logTail(r runner, log io.Writer, label string) string {
	out, _ := runChecked(r, "grep -aE 'panel:|record:|screen-record|auto-record|Recording|No video|storage unavailable|Playback busy' /run/kestrel-gnd/current.log 2>/dev/null | tail -20; echo ---; ls -lat /mnt/sd/fpvos/recordings 2>&1 | head -8", log)
	fmt.Fprintf(log, "[log %s]\n%s\n", label, out)
	return out
}

var sleepFn = time.Sleep

func videoFPS(status string) int {
	n, err := strconv.Atoi(statusField(status, reVideoFPS))
	if err != nil {
		return 0
	}
	return n
}

// waitForVideo polls status until video_fps>0. Recording is correctly
// blocked with no picture (video_fresh=0), so triggering before the
// air unit links only produces a misleading failure. Production:
// 30 polls x 2 s = ~60 s for the user to power the air unit.
func waitForVideo(r runner, log io.Writer, initial string, maxPolls int, interval time.Duration) (string, bool) {
	if videoFPS(initial) > 0 {
		return initial, true
	}
	fmt.Fprintln(log, msgWaitVideo)
	status := initial
	for i := 0; i < maxPolls; i++ {
		sleepFn(interval)
		status = sendStatus(r, log, "waiting video")
		if statusField(status, reRecording) == "1" || videoFPS(status) > 0 {
			fmt.Fprintln(log, msgVideoReady)
			return status, true
		}
	}
	return status, false
}

// classifyForceFailure decides why a socket trigger did not record.
// [NO-VIDEO] is the primary verdict whenever there was no picture;
// [FORCE-DEAD-KEY] (pre-r29 controller fall-through) requires video
// present, the key count rising, and no record: toggle line in the
// log lines written after the trigger (tail must be post-trigger only,
// so stale lines from earlier presses cannot mislead).
func classifyForceFailure(tail, keysBefore, keysAfter string, fpsBefore, fpsAfter int) string {
	switch {
	case fpsBefore <= 0 && fpsAfter <= 0, strings.Contains(tail, "No video link"):
		return vNoVideo
	case strings.Contains(tail, "storage unavailable"):
		return vForceNoStorage
	case strings.Contains(tail, "Playback busy"):
		return vForcePlayback
	case !strings.Contains(tail, "record: toggle") && keysAfter != keysBefore && keysAfter != "?":
		return vForceDeadKey
	default:
		return vForceUnknown
	}
}

// logMark returns the current kestrel log line count, so later reads
// only see lines written after this point.
func logMark(r runner, log io.Writer) int {
	out, _ := runChecked(r, "wc -l < /run/kestrel-gnd/current.log 2>/dev/null || echo 0", log)
	n, _ := strconv.Atoi(strings.TrimSpace(out))
	return n
}

func logTailSince(r runner, log io.Writer, label string, mark int) string {
	cmd := "grep -aE 'panel:|record:|screen-record|auto-record|Recording|No video|storage unavailable|Playback busy' /run/kestrel-gnd/current.log 2>/dev/null | tail -20; echo ---; ls -lat /mnt/sd/fpvos/recordings 2>&1 | head -8"
	if mark > 0 {
		cmd = fmt.Sprintf("sed -n '%d,$p' /run/kestrel-gnd/current.log 2>/dev/null | grep -aE 'panel:|record:|screen-record|auto-record|Recording|No video|storage unavailable|Playback busy' | tail -20; echo ---; ls -lat /mnt/sd/fpvos/recordings 2>&1 | head -8", mark+1)
	}
	out, _ := runChecked(r, cmd, log)
	fmt.Fprintf(log, "[log %s]\n%s\n", label, out)
	return out
}

// forceRecord triggers recording over SSH, observes, stops what it
// started, and falls back to watching for a physical REC press.
func forceRecord(r runner, log io.Writer) []string {
	var v []string
	fmt.Fprintf(log, "\n== %s\n", msgForceTitle)
	before := sendStatus(r, log, "before")
	if statusField(before, reRecording) == "1" {
		return []string{vAlreadyRecording}
	}
	if s := statusField(before, reScene); s == "2" || s == "3" {
		fmt.Fprintln(log, msgGalleryWarn)
	}
	// No picture yet: wait ~60 s for the air unit instead of firing a
	// trigger that is correctly blocked and then misjudged.
	before, hasVideo := waitForVideo(r, log, before, 30, 2*time.Second)
	if statusField(before, reRecording) == "1" {
		return []string{vAlreadyRecording}
	}
	if !hasVideo {
		logTail(r, log, "no video after wait")
		return []string{vNoVideo}
	}
	fpsBefore := videoFPS(before)
	keysBefore := statusField(before, reKeys)
	mark := logMark(r, log)
	out, err := runChecked(r, sendKey+"record 2>&1", log)
	fmt.Fprintf(log, "[send-key record] err=%v %s\n", err, strings.TrimSpace(out))
	sleepFn(3 * time.Second)
	mid := sendStatus(r, log, "3s after force")
	if statusField(mid, reRecording) == "1" {
		v = append(v, vForceOK)
		sleepFn(7 * time.Second)
		sendStatus(r, log, "10s after force")
		logTail(r, log, "while recording")
		out, err = runChecked(r, sendKey+"record 2>&1", log)
		fmt.Fprintf(log, "[send-key record stop] err=%v %s\n", err, strings.TrimSpace(out))
		sleepFn(3 * time.Second)
		after := sendStatus(r, log, "after stop")
		if statusField(after, reRecording) == "0" {
			v = append(v, vForceStopped)
		} else {
			v = append(v, vForceStopFail)
		}
		logTail(r, log, "after stop")
		return v
	}
	// Socket trigger did not start recording. Judge only from log
	// lines written after the trigger, with the video state known.
	tail := logTailSince(r, log, "after failed force", mark)
	v = append(v, classifyForceFailure(tail, keysBefore, statusField(mid, reKeys), fpsBefore, videoFPS(mid)))
	if v[len(v)-1] == vNoVideo {
		return v // no picture: a REC watch would only repeat the block
	}
	// Physical REC watch: separates dead panel from dead record path.
	fmt.Fprintln(log, msgPressREC)
	mark = logMark(r, log)
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		sleepFn(2 * time.Second)
		st := sendStatus(r, log, "waiting REC")
		if statusField(st, reRecording) == "1" {
			v = append(v, vPanelOK)
			sleepFn(5 * time.Second)
			logTail(r, log, "panel recording")
			out, err := runChecked(r, sendKey+"record 2>&1", log)
			fmt.Fprintf(log, "[send-key record stop] err=%v %s\n", err, strings.TrimSpace(out))
			sleepFn(3 * time.Second)
			if statusField(sendStatus(r, log, "after stop"), reRecording) == "0" {
				v = append(v, vForceStopped)
			} else {
				v = append(v, vPanelStopManual)
			}
			logTail(r, log, "final")
			return v
		}
	}
	tail = logTailSince(r, log, "after REC wait", mark)
	switch {
	case strings.Contains(tail, "panel: key=rec") && strings.Contains(tail, "No video link"):
		v = append(v, vNoVideo)
	case strings.Contains(tail, "panel: key=rec"):
		v = append(v, vPanelSeenNoRecord)
	default:
		v = append(v, vPanelNotSeen)
	}
	return v
}
