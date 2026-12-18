// cx10-pacing-capture: one-click 120->60 pacing baseline bench for
// the CX10 (Dot option 3), replacing manual SSH per segment.
//
// kestrel's ltrace only runs when the app was started with
// --trace-dir DIR (app/ascent_main.cpp: ltrace::start only when the
// option is non-empty; the native Ascent build does not default it).
// So preflight first scans /proc/*/cmdline: kestrel running without
// --trace-dir is a first-class stop - evidence log saved, no req
// written, nothing restarted or flashed. Only when the scan is
// inconclusive does it fall back to a req probe in /tmp, guarded by
// pre-state size/mtime so a stale ltrace.bin cannot pass as fresh.
//
// Per segment (720p60, 864p60, 864p120, 864p120 repeat): prompt for
// mode + fixed conditions, 3 s countdown, record ltrace.bin
// size/mtime, write "20" to DIR/ltrace.req, wait the 20 s capture
// plus up to 15 s for the bin to change and the req to be consumed,
// download the bin over SSH validating byte count against the remote
// stat (SSH truncation is recurrent on this device; retry 3x), then
// run the embedded analyzer (faithful port of cx10-pacing-analyze.py)
// into report.txt. Read-only on the device except ltrace.req, which
// is removed again if it is not consumed. Candidate, host-tested
// only, not hardware-confirmed.
package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

const (
	defaultAddr  = "192.168.3.1:22"
	cmdTimeout   = 12 * time.Second
	dlTimeout    = 60 * time.Second
	captureSecs  = 20
	pollExtra    = 15 * time.Second
	scanSentinel = "__CX10_SCAN_DONE__"
)

// --- pure helpers (tested) ---

// parseTraceDirArg extracts DIR from "--trace-dir DIR" or
// "--trace-dir=DIR" in one cmdline's fields; "" when absent.
func parseTraceDirArg(fields []string) string {
	for i, f := range fields {
		if f == "--trace-dir" && i+1 < len(fields) {
			return fields[i+1]
		}
		if strings.HasPrefix(f, "--trace-dir=") {
			return strings.TrimPrefix(f, "--trace-dir=")
		}
	}
	return ""
}

// validTraceDir: absolute path with a shell-safe charset only. The
// value comes from the device cmdline and goes back into shell
// commands, so anything exotic is refused, never quoted around.
func validTraceDir(dir string) bool {
	if !strings.HasPrefix(dir, "/") || strings.Contains(dir, "..") {
		return false
	}
	for _, c := range dir {
		ok := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' ||
			c >= '0' && c <= '9' || strings.ContainsRune("/_.-", c)
		if !ok {
			return false
		}
	}
	return true
}

// parseCmdlineScan reads the preflight scan output (one
// "PID <cmdline fields>" line per matching process, then the
// sentinel). The scanning shell's own cmdline contains the search
// strings, so lines carrying the scan script are dropped. Returns
// whether a kestrel process was seen, its --trace-dir ("" if none),
// whether the scan completed, and the kept evidence lines.
func parseCmdlineScan(out string) (kestrel bool, traceDir string, complete bool, lines []string) {
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.Contains(line, scanSentinel) {
			complete = true
			continue
		}
		if !strings.HasPrefix(line, "PID ") {
			continue
		}
		if strings.Contains(line, "/proc/[0-9]") || strings.Contains(line, "cmdline") && strings.Contains(line, "for ") {
			continue // the scan shell itself
		}
		lines = append(lines, line)
		fields := strings.Fields(strings.TrimPrefix(line, "PID "))
		if len(fields) < 2 {
			continue
		}
		argv := fields[1:] // fields[0] is the pid
		isKestrel := strings.Contains(filepath.Base(argv[0]), "kestrel")
		if isKestrel {
			kestrel = true
		}
		if dir := parseTraceDirArg(argv); dir != "" && (isKestrel || traceDir == "") {
			traceDir = dir
			if isKestrel {
				// Prefer the kestrel process's own dir; keep scanning
				// only for evidence, later non-kestrel dirs won't win.
				kestrel = true
			}
		}
	}
	return kestrel, traceDir, complete, lines
}

// validateDownload: a trace bin is complete only when the byte count
// matches the remote stat exactly and holds whole 56-byte records.
func validateDownload(got, want int64) error {
	if want <= 0 {
		return fmt.Errorf("remote size %d", want)
	}
	if got != want {
		return fmt.Errorf("got %d bytes, remote %d bytes", got, want)
	}
	if got%recSize != 0 {
		return fmt.Errorf("size %d not a multiple of %d", got, recSize)
	}
	return nil
}

type binState struct {
	size  int64 // -1: absent
	mtime int64 // unix seconds, 0 unknown
	req   bool
}

func (s binState) changedFrom(pre binState) bool {
	return s.size >= 0 && (s.size != pre.size || s.mtime != pre.mtime)
}

// parseBinState reads the stat probe: size, mtime, req=0/1 lines.
func parseBinState(out string) (binState, bool) {
	st := binState{size: -1}
	nums := []int64{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "req=") {
			st.req = line == "req=1"
			continue
		}
		if n, err := strconv.ParseInt(line, 10, 64); err == nil {
			nums = append(nums, n)
		}
	}
	if len(nums) < 2 {
		return st, false
	}
	st.size, st.mtime = nums[0], nums[1]
	return st, true
}

// --- SSH runner (sentinel-checked, like the other CX10 tools) ---

type runner interface {
	run(cmd string, timeout time.Duration) (string, error)
	runBinary(cmd string, timeout time.Duration) ([]byte, error)
}

type sshRunner struct{ client *ssh.Client }

func (s sshRunner) session(cmd string, timeout time.Duration, binary bool) ([]byte, error) {
	sess, err := s.client.NewSession()
	if err != nil {
		return nil, err
	}
	defer sess.Close()
	var buf, errBuf bytes.Buffer
	sess.Stdout = &buf
	if binary {
		sess.Stderr = &errBuf
	} else {
		sess.Stderr = &buf
	}
	done := make(chan error, 1)
	go func() { done <- sess.Run(cmd) }()
	select {
	case err := <-done:
		if err != nil && errBuf.Len() > 0 {
			err = fmt.Errorf("%v (%s)", err, strings.TrimSpace(errBuf.String()))
		}
		return buf.Bytes(), err
	case <-time.After(timeout):
		sess.Close()
		return buf.Bytes(), fmt.Errorf("command timeout after %s", timeout)
	}
}

func (s sshRunner) run(cmd string, timeout time.Duration) (string, error) {
	b, err := s.session(cmd, timeout, false)
	return string(b), err
}

func (s sshRunner) runBinary(cmd string, timeout time.Duration) ([]byte, error) {
	return s.session(cmd, timeout, true)
}

// runChecked retries until the end sentinel arrives; SSH output
// truncation on this device otherwise silently drops the tail.
func runChecked(r runner, cmd string, log io.Writer) string {
	wrapped := "{ " + cmd + "; }; echo __CX10_END_RC=$?"
	for attempt := 1; attempt <= 5; attempt++ {
		out, err := r.run(wrapped, cmdTimeout)
		if idx := strings.LastIndex(out, "__CX10_END_RC="); idx >= 0 {
			return out[:idx]
		}
		fmt.Fprintf(log, "retry %d (err=%v)\n", attempt, err)
		if err != nil && strings.Contains(err.Error(), "command timeout") && attempt >= 2 {
			break
		}
		time.Sleep(600 * time.Millisecond)
	}
	return "(output incomplete x5)\n"
}

func section(r runner, log io.Writer, title, cmd string) string {
	fmt.Fprintf(log, "\n== %s\n$ %s\n", title, cmd)
	out := runChecked(r, cmd, log)
	fmt.Fprint(log, out)
	if out != "" && !strings.HasSuffix(out, "\n") {
		fmt.Fprintln(log)
	}
	return out
}

func statBin(r runner, dir string, log io.Writer) binState {
	cmd := fmt.Sprintf("f='%s/ltrace.bin'; if [ -f \"$f\" ]; then wc -c < \"$f\"; stat -c %%Y \"$f\" 2>/dev/null || echo 0; else echo -1; echo 0; fi; if [ -e '%s/ltrace.req' ]; then echo req=1; else echo req=0; fi",
		dir, dir)
	out := runChecked(r, cmd, log)
	st, ok := parseBinState(out)
	if !ok {
		fmt.Fprintf(log, "stat probe unparsable: %q\n", out)
		return binState{size: -1}
	}
	return st
}

// downloadBin fetches DIR/ltrace.bin, validating against a fresh
// remote stat each try. Returns the data (best partial on failure)
// and whether it validated complete.
func downloadBin(r runner, dir string, log io.Writer, say func(string, ...any)) ([]byte, bool) {
	var best []byte
	for try := 1; try <= 3; try++ {
		st := statBin(r, dir, log)
		data, err := r.runBinary(fmt.Sprintf("cat '%s/ltrace.bin'", dir), dlTimeout)
		fmt.Fprintf(log, "download try %d: got=%d remote=%d err=%v\n", try, len(data), st.size, err)
		if len(data) > len(best) {
			best = data
		}
		if err == nil && validateDownload(int64(len(data)), st.size) == nil {
			return data, true
		}
		if try < 3 {
			say(msgDownloadRetry, len(data), st.size, try+1)
			time.Sleep(time.Second)
		}
	}
	return best, false
}

// --- main flow ---

type segment struct {
	mode string
	run  int
}

var segments = []segment{
	{"720p60", 1}, {"864p60", 1}, {"864p120", 1}, {"864p120", 2},
}

type app struct {
	reader *bufio.Reader
	log    io.Writer // log.txt
	report io.Writer // report.txt
}

func (a *app) say(format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	fmt.Fprintln(os.Stdout, line)
	fmt.Fprintln(a.log, line)
}

// rep writes to console, report and log (analysis, summaries).
func (a *app) rep(format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	fmt.Fprintln(os.Stdout, line)
	fmt.Fprintln(a.report, line)
	fmt.Fprintln(a.log, line)
}

func (a *app) readLine() (string, bool) { // line, eof
	s, err := a.reader.ReadString('\n')
	return strings.TrimSpace(s), err != nil && s == ""
}

func main() {
	analyzeFile := flag.String("analyze", "", "analyze an existing ltrace.bin and exit")
	panelHz := flag.Float64("panel-hz", 60, "panel refresh for interval buckets")
	addr := flag.String("host", defaultAddr, "goggles SSH address")
	flag.Usage = func() { fmt.Println(msgAnalyzeUsage) }
	flag.Parse()

	if *analyzeFile != "" {
		data, err := os.ReadFile(*analyzeFile)
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		fmt.Print(analyzeTrace(data, *panelHz).Text)
		return
	}
	os.Exit(run(*addr, *panelHz))
}

func run(addr string, panelHz float64) int {
	exe, _ := os.Executable()
	base := filepath.Dir(exe)
	if base == "" {
		base = "."
	}
	folder := filepath.Join(base, "cx10-pacing-capture-"+time.Now().Format("20060102-150405"))
	if err := os.MkdirAll(folder, 0o755); err != nil {
		// Exe dir not writable (e.g. Program Files): fall back to cwd.
		folder = "cx10-pacing-capture-" + time.Now().Format("20060102-150405")
		if err := os.MkdirAll(folder, 0o755); err != nil {
			fmt.Println(err)
			return 1
		}
	}
	logFile, err := os.Create(filepath.Join(folder, "log.txt"))
	if err != nil {
		fmt.Println(err)
		return 1
	}
	defer logFile.Close()
	reportFile, err := os.Create(filepath.Join(folder, "report.txt"))
	if err != nil {
		fmt.Println(err)
		return 1
	}
	defer reportFile.Close()

	a := &app{reader: bufio.NewReader(os.Stdin), log: logFile, report: reportFile}
	fmt.Fprintln(os.Stdout, msgTitle)
	fmt.Fprintln(os.Stdout, msgIntro)
	fmt.Fprintln(logFile, msgTitle)
	fmt.Fprintf(logFile, "folder: %s\nstarted: %s\n", folder, time.Now().Format(time.RFC3339))
	fmt.Fprintln(reportFile, msgTitle)
	fmt.Fprintf(reportFile, "started: %s\nconditions: Max BW 20MHz, HUD redraw 10Hz, USB live/gallery/PC screen OFF, props off, same pan scene\n",
		time.Now().Format(time.RFC3339))

	finish := func(code int, done bool) int {
		if done {
			a.say(msgDone)
		} else {
			a.say(msgStoppedEarly)
		}
		a.say("  %s", folder)
		fmt.Fprint(os.Stdout, msgPressEnter)
		a.readLine()
		return code
	}

	// Preflight: connect (retry), evidence, trace-dir decision.
	a.say(msgConnecting, addr)
	cfg := &ssh.ClientConfig{
		User:            "root",
		Auth:            []ssh.AuthMethod{ssh.Password("root")},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         5 * time.Second,
	}
	var client *ssh.Client
	var dialErr error
	for i := 0; i < 10; i++ {
		client, dialErr = ssh.Dial("tcp", addr, cfg)
		if dialErr == nil {
			break
		}
		time.Sleep(time.Second)
	}
	if dialErr != nil {
		a.rep(msgSSHFail, dialErr)
		return finish(1, false)
	}
	defer client.Close()
	r := sshRunner{client}
	a.say(msgSSHOK)
	section(r, logFile, "identity/uptime",
		"cat /proc/device-tree/model 2>/dev/null; echo; uptime; date; cat /proc/cmdline")
	section(r, logFile, "processes", "ps w 2>/dev/null || ps")
	scanOut := section(r, logFile, "cmdline scan (kestrel / trace-dir)",
		"for d in /proc/[0-9]*; do if [ -r \"$d/cmdline\" ]; then c=$(tr '\\0' ' ' < \"$d/cmdline\"); case \"$c\" in *kestrel*|*trace-dir*) echo \"PID ${d#/proc/} $c\";; esac; fi; done; echo "+scanSentinel)
	kestrel, traceDir, complete, lines := parseCmdlineScan(scanOut)
	fmt.Fprintf(logFile, "scan: complete=%v kestrel=%v trace_dir=%q kept_lines=%d\n",
		complete, kestrel, traceDir, len(lines))
	fmt.Fprintf(reportFile, "preflight: kestrel=%v trace_dir=%q scan_complete=%v\n",
		kestrel, traceDir, complete)

	dir := traceDir
	switch {
	case traceDir != "" && !validTraceDir(traceDir):
		a.rep(msgTraceBadDir, traceDir)
		return finish(1, false)
	case traceDir != "":
		a.say(msgTraceFound, traceDir)
	case complete && kestrel:
		// First-class stop: running build has no trace. No req, no
		// restart, no flash - evidence only.
		section(r, logFile, "ltrace files in /tmp (evidence)", "ls -l /tmp/ltrace.* 2>/dev/null; echo done")
		a.rep(msgTraceAbsent)
		return finish(1, false)
	default:
		reason := "no kestrel process matched"
		if !complete {
			reason = "scan output incomplete"
		}
		dir = "/tmp"
		a.rep(msgTraceUnknown, reason)
	}
	section(r, logFile, "ltrace files (pre-state)", fmt.Sprintf("ls -l '%s/ltrace.bin' '%s/ltrace.req' 2>/dev/null; echo done", dir, dir))

	// Segments.
	var summary []string
	stopped := false
segLoop:
	for i, seg := range segments {
		for {
			a.rep(msgSegmentHead, i+1, seg.mode, seg.run)
			a.say(msgSegmentPrompt, seg.mode)
			line, eof := a.readLine()
			if eof || strings.EqualFold(line, "q") {
				stopped = true
				break segLoop
			}
			for n := 3; n >= 1; n-- {
				a.say(msgCountdown, n)
				time.Sleep(time.Second)
			}
			pre := statBin(r, dir, logFile)
			fmt.Fprintf(logFile, "segment %s run %d pre-state: size=%d mtime=%d req=%v\n",
				seg.mode, seg.run, pre.size, pre.mtime, pre.req)
			out := runChecked(r, fmt.Sprintf("printf '20\\n' > '%s/ltrace.req' && echo __REQ_OK__", dir), logFile)
			if !strings.Contains(out, "__REQ_OK__") {
				a.rep(msgReqWriteFail, strings.TrimSpace(out))
				summary = append(summary, fmt.Sprintf("%s run%d: req write failed", seg.mode, seg.run))
				stopped = true
				break segLoop
			}
			a.say(msgCapturing)
			for waited := 0; waited < captureSecs; waited += 5 {
				time.Sleep(5 * time.Second)
				fmt.Fprintf(os.Stdout, "  %d/%ds\n", waited+5, captureSecs)
			}
			a.say(msgWaitingBin)
			var st binState
			deadline := time.Now().Add(pollExtra)
			for {
				st = statBin(r, dir, logFile)
				if !st.req && st.changedFrom(pre) {
					break
				}
				if time.Now().After(deadline) {
					break
				}
				time.Sleep(2 * time.Second)
			}
			fmt.Fprintf(logFile, "segment %s run %d post-state: size=%d mtime=%d req=%v\n",
				seg.mode, seg.run, st.size, st.mtime, st.req)
			if st.req || !st.changedFrom(pre) {
				if st.req {
					// Not consumed: trace not enabled. Remove our req
					// and stop - later segments would fail the same way.
					runChecked(r, fmt.Sprintf("rm -f '%s/ltrace.req'; echo removed", dir), logFile)
					a.rep(msgReqNotConsumed)
					summary = append(summary, fmt.Sprintf("%s run%d: req not consumed, trace not enabled", seg.mode, seg.run))
					stopped = true
					break segLoop
				}
				a.rep(msgBinStale)
				summary = append(summary, fmt.Sprintf("%s run%d: bin unchanged", seg.mode, seg.run))
				line, eof := a.readLine()
				if eof || strings.EqualFold(line, "q") {
					stopped = true
					break segLoop
				}
				break // next segment
			}

			name := fmt.Sprintf("pacing-%s-%d.bin", seg.mode, seg.run)
			if st.size == 0 {
				_ = os.WriteFile(filepath.Join(folder, name), nil, 0o644)
				a.rep(msgEmptyTrace, 0, 0)
				summary = append(summary, fmt.Sprintf("%s run%d: empty trace", seg.mode, seg.run))
				line, eof := a.readLine()
				if !eof && strings.EqualFold(line, "r") {
					continue
				}
				if eof || strings.EqualFold(line, "q") {
					stopped = true
					break segLoop
				}
				break
			}
			data, completeDl := downloadBin(r, dir, logFile, a.say)
			if !completeDl {
				partial := strings.TrimSuffix(name, ".bin") + ".partial.bin"
				_ = os.WriteFile(filepath.Join(folder, partial), data, 0o644)
				a.rep(msgDownloadBad, partial)
				if len(data) >= recSize {
					a.rep("partial analysis (untrustworthy):\n%s", analyzeTrace(data, panelHz).Text)
				}
				summary = append(summary, fmt.Sprintf("%s run%d: partial download %d bytes", seg.mode, seg.run, len(data)))
				line, eof := a.readLine()
				if eof || strings.EqualFold(line, "q") {
					stopped = true
					break segLoop
				}
				break
			}
			if err := os.WriteFile(filepath.Join(folder, name), data, 0o644); err != nil {
				a.rep("save failed: %v", err)
				stopped = true
				break segLoop
			}
			a.say(msgSegmentSaved, name, len(data))
			res := analyzeTrace(data, panelHz)
			a.rep("%s", res.Text)
			summary = append(summary, fmt.Sprintf(
				"%s run%d: %s pictures=%d flips=%d repeats=%d repeat_rate=%.1f%% late=%d presented=%.1f%%",
				seg.mode, seg.run, name, res.Pictures, res.Flips, res.Repeats,
				res.RepeatRate*100, res.Late, res.PresentedRatio*100))
			if res.Pictures == 0 || res.Flips == 0 {
				a.rep(msgEmptyTrace, res.Pictures, res.Flips)
				line, eof := a.readLine()
				if !eof && strings.EqualFold(line, "r") {
					continue
				}
				if eof || strings.EqualFold(line, "q") {
					stopped = true
					break segLoop
				}
				break
			}
			a.say(msgAskNote)
			note, _ := a.readLine()
			fmt.Fprintf(reportFile, "note %s run%d: %s\n", seg.mode, seg.run, note)
			fmt.Fprintf(logFile, "note %s run%d: %s\n", seg.mode, seg.run, note)
			break // next segment
		}
	}

	a.rep(msgSummaryHead)
	for _, s := range summary {
		a.rep(msgSummaryLine, "segment", s)
	}
	fmt.Fprintf(reportFile, "trace_dir=%s stopped_early=%v\n", dir, stopped)
	return finish(0, !stopped)
}
