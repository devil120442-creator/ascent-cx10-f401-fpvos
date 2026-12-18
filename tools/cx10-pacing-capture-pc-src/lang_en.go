//go:build en

package main

const (
	msgTitle = " CX10 120->60 pacing one-click capture (candidate, not hardware-confirmed)"
	msgIntro = ` Purpose: Dot option 3, the 120->60 pacing baseline bench, without
 manual SSH. The tool guides 4 segments (720p60, 864p60, 864p120,
 864p120 repeat); each writes an ltrace request, waits 20 s, downloads
 the trace and analyzes it on the spot into a timestamped folder.
 Read-only rule: it only writes DIR/ltrace.req (and removes its own req
 on failure). It never restarts the app, flashes, or changes settings.
 If the running build was not started with --trace-dir, the tool stops
 and saves an evidence log - that is the intended stop condition, not a
 tool failure. Whether to build a trace-enabled candidate is your call;
 the tool does not do it for you.

 Before starting:
 1. Goggles on, air unit linked with picture, USB cable to the PC.
 2. SYSTEM > USB live / USB gallery / PC screen all OFF (the interlock
    pauses USB networking and SSH 192.168.3.1 will not connect).
 3. Props off. Fixed conditions throughout: Max BW 20 MHz, HUD redraw
    10 Hz, same recording state, same horizontal pan scene. Note the
    start voltage and report it with the folder.
 4. Per segment, set the mode as prompted, confirm conditions, press
    Enter; after a 3 s countdown the 20 s capture runs - keep the same
    pan motion. Type q + Enter to stop at any prompt.`
	msgConnecting     = "Connecting SSH %s ..."
	msgSSHFail        = "SSH unreachable (%v). Check: goggles on and booted (~18 s+), USB cable seated, SYSTEM > USB live / USB gallery / PC screen all OFF (interlock pauses USB networking). Fix and rerun. Evidence saved in the folder."
	msgSSHOK          = "SSH connected. Capturing evidence (model / processes / cmdline)..."
	msgTraceFound     = "Found --trace-dir: %s (using that directory, not a hardcoded /tmp)"
	msgTraceAbsent    = "STOP: the kestrel process is running but its cmdline has no --trace-dir, so ltrace is not enabled in the running build. The tool wrote no req, restarted nothing, flashed nothing. Evidence (model/ps/cmdline) is in the log. Next step - whether to build a trace-enabled candidate - is your decision; do not flash an unconfirmed build just to measure."
	msgTraceUnknown   = "WARNING: cmdline scan inconclusive (%s). Falling back to a req probe in /tmp: if the first segment's req is not consumed, the tool removes it and stops, read as trace not enabled."
	msgTraceBadDir    = "STOP: --trace-dir value is unsafe or not absolute (%q); nothing written. Evidence saved in the log - please report it."
	msgSegmentHead    = "\n===== Segment %d/4: %s (run %d) ====="
	msgSegmentPrompt  = "Set %s and confirm: Max BW 20 MHz, HUD redraw 10 Hz, USB live/gallery/PC screen OFF, props off, air unit picture up, same pan scene. Press Enter to start (q to stop)..."
	msgCountdown      = "Countdown %d..."
	msgCapturing      = "Capturing 20 s: keep the same pan motion, do not switch modes or open menus..."
	msgWaitingBin     = "Waiting for ltrace.bin to be written (up to 15 s more)..."
	msgReqWriteFail   = "Writing ltrace.req failed (%v). Segment aborted; check SSH/USB and rerun the tool."
	msgReqNotConsumed = "STOP: ltrace.req was not consumed and ltrace.bin did not change - trace is not enabled (running build not started with --trace-dir, or wrong directory). The tool removed its own req; nothing was restarted or flashed. Evidence in log/report; whether to build a trace-enabled candidate is your decision."
	msgBinStale       = "The req was consumed but ltrace.bin did not change (write failure or read-only directory?). No data this segment. Enter for next segment, q to stop..."
	msgDownloadRetry  = "Download incomplete (got %d bytes, remote %d bytes), retry %d/3..."
	msgDownloadBad    = "Download still incomplete after 3 tries (SSH truncation is a known issue on this device). Partial file kept as %s and marked partial; its analysis is not trustworthy. Enter for next segment, q to stop..."
	msgEmptyTrace     = "This trace is empty or has no picture events (pictures=%d flips=%d): the air unit may not be linked / no picture. Confirm live picture in the goggles first. Type r to redo this segment, Enter for next, q to stop..."
	msgSegmentSaved   = "Saved %s (%d bytes, completeness verified)"
	msgAskNote        = "Block count + subjective feel this segment? One line + Enter (e.g. 3 slightly stuttery), or Enter to skip:"
	msgSummaryHead    = "\n===== Summary ====="
	msgSummaryLine    = "%s: %s"
	msgDone           = "Done. Zip the whole folder and send it back (report.txt + log.txt + pacing-*.bin):"
	msgStoppedEarly   = "Stopped early. Zip the whole folder and send it back (partial captures still help):"
	msgPressEnter     = "Press Enter to close..."
	msgAnalyzeUsage   = "Usage: cx10-pacing-capture-en.exe [-analyze TRACE.bin] (no args = one-click capture)"
)
