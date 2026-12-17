package main

// CX10 PC HUD live viewer: a standalone player (not VLC) for the
// goggles USB live stream. It connects to /stream.ts itself, tees
// the TS to two embedded-ffmpeg decoders (video raw BGRA + audio
// PCM), parses the HUD private PID 0x102, and draws the HUD with PC
// resources over the video -- the PC equivalent of Android v13.
// Keys: H HUD on/off, B Betaflight OSD follow/off/on, M mute,
// R resolution 1920x1080 <-> 1280x720, F fullscreen, Q/Esc quit.
// v2 defaults to 1080p60; R drops back to 720p60 for weak PCs
// (the N3450 laptop panel is 1366x768, where a 1080 frame is only
// downscaled by GDI and buys no picture quality).
// v3 fixes "no picture": the HTTP request had no timeout or
// cancel, so a connection the goggles accepted but never fed
// (USB Live rolled back OFF, or the single viewer slot taken)
// blocked Body.Read forever -- static grey window, no reconnect,
// and the hardware-decode fallback never ran because it only
// triggered when a session ended. Now every session has dial /
// header timeouts, a cancel, and a first-frame/idle watchdog;
// bytes-but-no-frames escalates HW decode -> software -> 720p,
// ffmpeg stderr goes to the log, and the status line shows RX
// bytes + decode mode + the last error so the failure stage is
// visible in the window instead of a blank picture.
// v4 fixes the all-white window photographed on v3: NULL class
// background + StretchDIBits-only paint meant a failed blit left
// a silent white client area. Paint now fills black, blits via a
// DIB section + StretchBlt (StretchDIBits only as logged
// fallback), draws the status line with GDI text while there is
// no frame, and logs the first paint/blit result.
// v5 fixes "HUD but no picture" (user guessed 864p unsupported):
// it is not resolution-specific. Both ffmpeg decoders were fed
// TS over a pipe with -fflags nobuffer, and ffmpeg then never
// finishes probing the pipe stream -- zero video frames and
// zero audio at 720p, 864p and 1080p alike (reproduced on host
// with a synthetic 1536x864@120 HEVC TS; the same args on a
// file input work, which is why earlier host tests passed).
// The HUD still drew because the Go TS scanner parses PID
// 0x102 independently of ffmpeg, and the HW->SW->720 escalation
// kept nobuffer in every attempt so it could never recover.
// v5 drops nobuffer and bounds probing explicitly instead
// (probesize/analyzeduration 1M), keeping discardcorrupt and
// low_delay; first frame ~0.6-1.1 s in the host drip test.

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	_ "embed"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

// Display resolutions (both 16:9, matching every air-unit mode).
// frameW/frameH are the 1080p default; the 720p fallback keeps the
// raw BGRA pipe at ~221 MB/s instead of ~498 MB/s at 1080p60.
const (
	frameW  = 1920
	frameH  = 1080
	frameW2 = 1280
	frameH2 = 720
)

type videoFrame struct {
	pix []byte
	w   int
	h   int
}

//go:embed assets/ffmpeg.exe.zip
var embeddedFFmpegZip []byte

var (
	flagURL = flag.String("url", "http://192.168.3.1:8080/stream.ts", "live stream URL")
	flagHud = flag.Bool("hud", true, "draw HUD overlay")
	flagRes = flag.Int("res", 1080, "start resolution height: 1080 or 720 (R toggles)")
)

type app struct {
	renderer *renderer

	mu       sync.Mutex
	overlay  []sparsePixel
	overlayW int
	overlayH int
	res1080  bool               // true: 1920x1080, false: 1280x720
	cancel   context.CancelFunc // cancels current session (R key / quit)
	status   string
	lastErr  string
	decodeHW bool
	hudOn    bool
	bfMode   int // 0 follow goggles, 1 off, 2 on
	muted    bool
	pkt      *hudPacket // packet currently drawn
	pending  []*hudPacket
	hudCount int
	hudErrs  int
	dirty    bool
	alarms   *hudAlarms // selectable low-value alarms (v6)
	alarmSel int
	alarmUI  bool // A-key settings panel open
	flashPh  bool

	frames   atomic.Int64
	fps      atomic.Int64
	rxBytes  atomic.Int64 // bytes this session (0 = goggles not sending)
	lastRx   atomic.Int64 // unixnano of last byte this session
	lastFrm  atomic.Int64 // unixnano of last decoded frame
	frameCh  chan *videoFrame
	freeCh   chan []byte // recycled frame buffers (8.3 MB at 1080p)
	restart  chan struct{}
	intended atomic.Bool // session ended by R key, not a failure
	quit     chan struct{}
	once     sync.Once
}

func (a *app) close() { a.once.Do(func() { close(a.quit) }) }

// resolution returns the current display size.
func (a *app) resolution() (int, int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.res1080 {
		return frameW, frameH
	}
	return frameW2, frameH2
}

// toggleResolution flips 1080p <-> 720p and restarts the session so
// ffmpeg rescales; the overlay is dropped until re-rendered at the
// new size (sparse pixel indices are size-specific).
func (a *app) toggleResolution() {
	a.mu.Lock()
	a.res1080 = !a.res1080
	a.overlay = nil
	a.pkt = nil
	a.pending = nil
	a.dirty = true
	cancel := a.cancel
	w, h := frameW2, frameH2
	if a.res1080 {
		w, h = frameW, frameH
	}
	a.mu.Unlock()
	logf("resolution -> %dx%d, restarting session", w, h)
	a.intended.Store(true)
	select {
	case a.restart <- struct{}{}:
	default:
	}
	if cancel != nil {
		cancel()
	}
}

// recycle returns a frame buffer for reuse; non-blocking.
func (a *app) recycle(pix []byte) {
	if pix == nil {
		return
	}
	select {
	case a.freeCh <- pix:
	default:
	}
}

func (a *app) frameBuffer(size int) []byte {
	select {
	case pix := <-a.freeCh:
		if len(pix) == size {
			return pix
		}
	default:
	}
	return make([]byte, size)
}

func (a *app) setStatus(s string) {
	a.mu.Lock()
	if a.status != s {
		a.status = s
		a.dirty = true
	}
	a.mu.Unlock()
}

func (a *app) onHudPayload(payload []byte, ptsUs int64) {
	pkt, err := parseHudPacket(payload, ptsUs)
	a.mu.Lock()
	defer a.mu.Unlock()
	if err != nil {
		a.hudErrs++
		return
	}
	a.hudCount++
	// Delay HUD ~250 ms so it does not lead the decoded picture
	// (decode + pipe latency), mirroring the Android PTS schedule.
	a.pending = append(a.pending, pkt)
	if len(a.pending) > 20 {
		a.pending = a.pending[len(a.pending)-20:]
	}
}

// refreshOverlay applies due HUD packets and re-renders when needed.
func (a *app) refreshOverlay() {
	a.mu.Lock()
	now := time.Now()
	changed := a.dirty
	for len(a.pending) > 0 && now.Sub(a.pending[0].received) >= 250*time.Millisecond {
		a.pkt = a.pending[0]
		a.pending = a.pending[1:]
		changed = true
	}
	// Stale HUD clears after 2.5 s (goggles stopped sending).
	if a.pkt != nil && now.Sub(a.pkt.received) > 2500*time.Millisecond {
		a.pkt = nil
		changed = true
	}
	// Low-value alarms follow the drawn packet; the banner
	// flashes at 2 Hz and beeps every 2 s while active.
	banner := a.alarms.evaluate(a.pkt)
	if banner != "" {
		phase := (now.UnixMilli()/500)%2 == 0
		if phase != a.flashPh {
			a.flashPh = phase
			changed = true
		}
		if a.alarms.sound && now.Sub(a.alarms.lastBeep) >= 2*time.Second {
			a.alarms.lastBeep = now
			go beepAlarm()
		}
	}
	if !changed {
		a.mu.Unlock()
		return
	}
	a.dirty = false
	pkt := a.pkt
	if !a.hudOn {
		pkt = nil
	}
	showBF := false
	if pkt != nil {
		switch a.bfMode {
		case 0:
			showBF = pkt.bfEnabled
		case 2:
			showBF = true
		}
	}
	banner = a.alarms.banner
	flash := a.flashPh
	var settings []string
	if a.alarmUI {
		settings = a.alarms.settingsLines(a.alarmSel)
	}
	a.mu.Unlock()
	status := a.statusLine()
	w, h := a.resolution()

	rgba := a.renderer.renderLiveAlarm(w, h, pkt, showBF, status,
		banner, settings, flash)
	sparse := sparsePixels(rgba)
	a.mu.Lock()
	a.overlay = sparse
	a.overlayW, a.overlayH = w, h
	a.mu.Unlock()
}

func (a *app) statusLine() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	hud := msgHudWaiting
	if a.pkt != nil {
		hud = fmt.Sprintf("HUD seq=%d age=%dms err=%d", a.pkt.sequence,
			time.Since(a.pkt.received).Milliseconds(), a.hudErrs)
	}
	if !a.hudOn {
		hud = msgHudOff
	}
	bf := []string{msgBFFollow, msgBFOff, msgBFOn}[a.bfMode]
	mute := ""
	if a.muted {
		mute = " " + msgMuted
	}
	res := "1280x720"
	if a.res1080 {
		res = "1920x1080"
	}
	dec := "SW"
	if a.decodeHW {
		dec = "HW"
	}
	line := fmt.Sprintf("%s | %s | %s %d fps RX %.1fMB %s | %s%s | %s",
		a.status, hud, res, a.fps.Load(),
		float64(a.rxBytes.Load())/1048576, dec, bf, mute, msgKeys)
	if a.lastErr != "" {
		line += " | " + a.lastErr
	}
	return line
}

var logMu sync.Mutex
var logFile *os.File

func logf(format string, args ...any) {
	s := time.Now().Format("15:04:05 ") + fmt.Sprintf(format, args...)
	fmt.Println(s)
	logMu.Lock()
	if logFile != nil {
		fmt.Fprintln(logFile, s)
	}
	logMu.Unlock()
}

func main() {
	flag.Parse()
	name := "cx10-pc-hud-live-" + time.Now().Format("20060102-150405") + ".log"
	if f, err := os.Create(name); err == nil {
		logFile = f
		defer f.Close()
	}
	r, err := newRenderer()
	if err != nil {
		logf("renderer: %v", err)
		os.Exit(1)
	}
	ffmpeg, err := findFFmpeg()
	if err != nil {
		logf("ffmpeg: %v", err)
		os.Exit(1)
	}
	logf("ffmpeg: %s", ffmpeg)
	if out, err := exec.Command(ffmpeg, "-version").Output(); err == nil {
		logf("%s", bytes.SplitN(out, []byte("\n"), 2)[0])
	} else {
		logf("ffmpeg -version failed: %v (stale/corrupt ffmpeg?)", err)
	}
	if *flagRes != 1080 && *flagRes != 720 {
		logf("-res must be 1080 or 720, got %d", *flagRes)
		os.Exit(2)
	}
	alarms := newHudAlarms()
	alarms.load()
	a := &app{
		renderer: r,
		alarms:   alarms,
		hudOn:    *flagHud,
		res1080:  *flagRes == 1080,
		status:   msgConnecting,
		frameCh:  make(chan *videoFrame, 2),
		freeCh:   make(chan []byte, 4),
		restart:  make(chan struct{}, 1),
		quit:     make(chan struct{}),
	}
	go a.fpsLoop()
	go a.overlayLoop()
	go a.sessionLoop(ffmpeg)
	if err := runWindow(a); err != nil {
		logf("window: %v", err)
		os.Exit(1)
	}
	a.close()
}

func (a *app) fpsLoop() {
	var last int64
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-a.quit:
			return
		case <-t.C:
			n := a.frames.Load()
			a.fps.Store(n - last)
			last = n
			a.mu.Lock()
			a.dirty = true // status line fps/age
			a.mu.Unlock()
		}
	}
}

func (a *app) overlayLoop() {
	t := time.NewTicker(50 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-a.quit:
			return
		case <-t.C:
			a.refreshOverlay()
		}
	}
}

func (a *app) sessionLoop(ffmpeg string) {
	hwaccel := true
	for {
		select {
		case <-a.quit:
			return
		default:
		}
		framesBefore := a.frames.Load()
		a.mu.Lock()
		a.decodeHW = hwaccel
		a.mu.Unlock()
		err := a.session(ffmpeg, hwaccel)
		select {
		case <-a.quit:
			return
		default:
		}
		gotFrames := a.frames.Load() > framesBefore
		if !a.intended.Load() {
			// Bytes flowing but no decoded frame = decoder stage
			// is stuck (hwaccel surface / scale chain on this PC):
			// escalate HW -> software -> 720p instead of looping
			// on a blank window. No bytes at all = goggles not
			// sending (USB Live OFF / viewer slot taken); changing
			// the decoder cannot help, just reconnect and say so.
			var action string
			a.mu.Lock()
			hwaccel, a.res1080, action = escalate(hwaccel, a.res1080,
				a.rxBytes.Load(), gotFrames)
			if action != "" {
				a.overlay = nil
				a.dirty = true
			}
			a.mu.Unlock()
			if action != "" {
				logf("no frames despite %d RX bytes; %s",
					a.rxBytes.Load(), action)
			}
		}
		if err != nil {
			a.mu.Lock()
			a.lastErr = err.Error()
			a.dirty = true
			a.mu.Unlock()
		}
		a.setStatus(msgReconnecting)
		logf("session ended: %v (RX %d bytes, frames +%d); reconnecting",
			err, a.rxBytes.Load(), a.frames.Load()-framesBefore)
		delay := 2 * time.Second
		if a.intended.Swap(false) {
			delay = 200 * time.Millisecond // R key: reconnect at once
		}
		select {
		case <-a.quit:
			return
		case <-a.restart:
		case <-time.After(delay):
		}
	}
}

// escalate decides the next decode attempt after a session that
// received bytes but produced no frame. Pure for tests.
func escalate(hw, res1080 bool, rxBytes int64, gotFrames bool) (bool, bool, string) {
	if gotFrames || rxBytes < 256*1024 {
		return hw, res1080, ""
	}
	if hw {
		return false, res1080, "retrying software decode"
	}
	if res1080 {
		return false, false, "dropping to 1280x720"
	}
	return hw, res1080, ""
}

// watchdogReason classifies a stuck session. Pure for tests.
// nodata: goggles accepted but sent nothing (USB Live OFF or the
// single viewer slot is taken). noframe: bytes flow, decoder
// produces nothing. stalled: frames stopped mid-stream.
func watchdogReason(now, start, lastRx, lastFrame time.Time, frames int64) string {
	if lastRx.IsZero() || now.Sub(lastRx) > 4*time.Second {
		if now.Sub(start) > 4*time.Second {
			return "nodata"
		}
		return ""
	}
	if frames == 0 && now.Sub(start) > 6*time.Second {
		return "noframe"
	}
	if frames > 0 && !lastFrame.IsZero() && now.Sub(lastFrame) > 5*time.Second {
		return "stalled"
	}
	return ""
}

func watchdogMessage(reason string) string {
	switch reason {
	case "nodata":
		return msgNoData
	case "noframe":
		return msgNoFrame
	case "stalled":
		return msgStalled
	}
	return reason
}

// ffmpeg input args shared by both decoders. NEVER add
// -fflags nobuffer here: with TS arriving over a pipe, ffmpeg
// then never finishes probing and produces zero frames/audio
// at any resolution (v1-v4 "HUD but no picture"; the same args
// on a file input work, so file-based host tests miss it).
// Bound probing explicitly instead so startup stays ~1 s.
// Pure for tests.
func ffmpegInputArgs() []string {
	return []string{"-hide_banner", "-loglevel", "warning",
		"-fflags", "discardcorrupt", "-flags", "low_delay",
		"-probesize", "1000000", "-analyzeduration", "1000000"}
}

func videoFFmpegArgs(w, h int, hwaccel bool) []string {
	args := ffmpegInputArgs()
	if hwaccel {
		args = append(args, "-hwaccel", "auto")
	}
	return append(args, "-i", "pipe:0",
		"-map", "0:v:0",
		"-vf", fmt.Sprintf("fps=60,scale=%d:%d:flags=bilinear,format=bgra", w, h),
		"-f", "rawvideo", "pipe:1")
}

func audioFFmpegArgs() []string {
	return append(ffmpegInputArgs(), "-i", "pipe:0",
		"-map", "0:a:0?",
		"-af", "aresample=async=1:first_pts=0",
		"-f", "s16le", "-ac", "2", "-ar", "48000", "pipe:1")
}

// session runs one connection: HTTP TS in, ffmpeg video+audio out.
func (a *app) session(ffmpeg string, hwaccel bool) error {
	a.setStatus(msgConnecting)
	a.rxBytes.Store(0)
	start := time.Now()
	a.lastRx.Store(0)
	a.lastFrm.Store(0)
	framesBefore := a.frames.Load()
	ctx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	a.cancel = cancel
	a.mu.Unlock()
	defer func() {
		cancel()
		a.mu.Lock()
		a.cancel = nil
		a.mu.Unlock()
	}()
	// Watchdog: a session that yields no bytes / no frames must
	// end so the loop can reconnect or escalate the decoder,
	// instead of blocking in Body.Read on a blank window.
	var reason atomic.Value // string
	go func() {
		t := time.NewTicker(500 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-t.C:
				var lastRx, lastFrm time.Time
				if v := a.lastRx.Load(); v != 0 {
					lastRx = time.Unix(0, v)
				}
				if v := a.lastFrm.Load(); v != 0 {
					lastFrm = time.Unix(0, v)
				}
				if r := watchdogReason(now, start, lastRx, lastFrm,
					a.frames.Load()-framesBefore); r != "" {
					reason.Store(r)
					logf("watchdog: %s (RX %d bytes, frames +%d)",
						r, a.rxBytes.Load(), a.frames.Load()-framesBefore)
					cancel()
					return
				}
			}
		}
	}()
	fail := func(err error) error {
		if r, ok := reason.Load().(string); ok && r != "" {
			return fmt.Errorf("%s", watchdogMessage(r))
		}
		return err
	}
	transport := &http.Transport{
		DialContext: (&net.Dialer{
			Timeout: 2 * time.Second}).DialContext,
		ResponseHeaderTimeout: 3 * time.Second,
		DisableKeepAlives:     true,
	}
	client := &http.Client{Transport: transport}
	req, err := http.NewRequestWithContext(ctx, "GET", *flagURL, nil)
	if err != nil {
		return err
	}
	logf("connecting %s (decode %s)", *flagURL,
		map[bool]string{true: "HW", false: "SW"}[hwaccel])
	resp, err := client.Do(req)
	if err != nil {
		return fail(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fail(fmt.Errorf("HTTP %d", resp.StatusCode))
	}
	a.mu.Lock()
	a.lastErr = ""
	a.dirty = true
	a.mu.Unlock()
	a.setStatus(msgLive)
	w, h := a.resolution()

	videoArgs := videoFFmpegArgs(w, h, hwaccel)
	audioArgs := audioFFmpegArgs()

	vcmd := exec.Command(ffmpeg, videoArgs...)
	acmd := exec.Command(ffmpeg, audioArgs...)
	hideConsole(vcmd)
	hideConsole(acmd)
	vin, err := vcmd.StdinPipe()
	if err != nil {
		return err
	}
	vout, err := vcmd.StdoutPipe()
	if err != nil {
		return err
	}
	ain, err := acmd.StdinPipe()
	if err != nil {
		return err
	}
	aout, err := acmd.StdoutPipe()
	if err != nil {
		return err
	}
	// ffmpeg stderr was discarded before v3, so a decoder that
	// failed at startup left no trace. Log it (capped per session).
	if verr, err := vcmd.StderrPipe(); err == nil {
		go logFFmpegStderr("ffmpeg-video", verr)
	}
	if aerr, err := acmd.StderrPipe(); err == nil {
		go logFFmpegStderr("ffmpeg-audio", aerr)
	}
	if err := vcmd.Start(); err != nil {
		return err
	}
	defer func() { _ = vcmd.Process.Kill(); _ = vcmd.Wait() }()
	if err := acmd.Start(); err != nil {
		return err
	}
	defer func() { _ = acmd.Process.Kill(); _ = acmd.Wait() }()

	done := make(chan struct{})
	defer close(done)
	go a.videoReader(vout, done, w, h)
	sink := startAudio(a)
	go audioReader(aout, sink, done)
	defer sink.Close()

	// Tee queues: if a decoder stalls, restart the session rather
	// than buffering unbounded latency.
	vq := make(chan []byte, 128)
	aq := make(chan []byte, 128)
	go pipeWriter(vin, vq, done)
	go pipeWriter(ain, aq, done)

	scanner := newTSScanner(a.onHudPayload)
	buf := make([]byte, 0, 188*512)
	tmp := make([]byte, 65536)
	for {
		select {
		case <-a.quit:
			return nil
		default:
		}
		n, rerr := resp.Body.Read(tmp)
		if n > 0 {
			if a.rxBytes.Add(int64(n)) == int64(n) {
				logf("first bytes from goggles")
			}
			a.lastRx.Store(time.Now().UnixNano())
			buf = append(buf, tmp[:n]...)
			whole := len(buf) / 188 * 188
			if whole > 0 {
				chunk := make([]byte, whole)
				copy(chunk, buf[:whole])
				buf = append(buf[:0], buf[whole:]...)
				// Resync if the stream did not start on a packet.
				if chunk[0] != 0x47 {
					if i := bytes.IndexByte(chunk, 0x47); i > 0 {
						chunk = chunk[i:]
						chunk = chunk[:len(chunk)/188*188]
					}
				}
				scanner.feed(chunk)
				select {
				case vq <- chunk:
				default:
					return fail(fmt.Errorf("video decoder stalled"))
				}
				select {
				case aq <- chunk:
				default:
					// Audio decoder lagging: drop for audio only,
					// it resyncs on the next PES.
				}
			}
		}
		if rerr != nil {
			scanner.flush()
			return fail(rerr)
		}
	}
}

func logFFmpegStderr(tag string, r io.Reader) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 65536), 65536)
	n := 0
	for sc.Scan() {
		n++
		if n <= 50 {
			logf("%s: %s", tag, sc.Text())
		} else if n == 51 {
			logf("%s: (further lines suppressed)", tag)
		}
	}
}

func pipeWriter(w io.Writer, q chan []byte, done chan struct{}) {
	for {
		select {
		case <-done:
			return
		case chunk := <-q:
			if _, err := w.Write(chunk); err != nil {
				return
			}
		}
	}
}

func (a *app) videoReader(r io.Reader, done chan struct{}, w, h int) {
	frameSize := w * h * 4
	for {
		pix := a.frameBuffer(frameSize)
		if _, err := io.ReadFull(r, pix); err != nil {
			a.recycle(pix)
			return
		}
		a.mu.Lock()
		overlay := a.overlay
		match := a.overlayW == w && a.overlayH == h
		a.mu.Unlock()
		if overlay != nil && match {
			compositeBGRA(pix, overlay)
		}
		if a.frames.Add(1) == 1 {
			logf("first decoded frame %dx%d", w, h)
		}
		a.lastFrm.Store(time.Now().UnixNano())
		frame := &videoFrame{pix: pix, w: w, h: h}
		select {
		case a.frameCh <- frame:
		default:
			// Drop the oldest queued frame; live view must not lag.
			select {
			case old := <-a.frameCh:
				a.recycle(old.pix)
			default:
			}
			select {
			case a.frameCh <- frame:
			default:
				a.recycle(pix)
			}
		}
		select {
		case <-done:
			return
		default:
		}
	}
}

func audioReader(r io.Reader, sink audioSink, done chan struct{}) {
	buf := make([]byte, 19200) // 100 ms of 48 kHz stereo s16le
	for {
		n, err := io.ReadFull(r, buf)
		if n > 0 {
			sink.Write(buf[:n])
		}
		if err != nil {
			return
		}
		select {
		case <-done:
			return
		default:
		}
	}
}

// findFFmpeg: beside exe, PATH, then the embedded build extracted
// once to the temp cache (single-file delivery, no downloads).
func findFFmpeg() (string, error) {
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), "ffmpeg.exe")
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, nil
		}
	}
	if p, err := exec.LookPath("ffmpeg"); err == nil {
		return p, nil
	}
	dir := filepath.Join(os.TempDir(), "cx10-pc-hud-live")
	dst := filepath.Join(dir, "ffmpeg.exe")
	if st, err := os.Stat(dst); err == nil && st.Size() > 10<<20 {
		return dst, nil
	}
	zr, err := zip.NewReader(bytes.NewReader(embeddedFFmpegZip), int64(len(embeddedFFmpegZip)))
	if err != nil {
		return "", err
	}
	for _, f := range zr.File {
		if filepath.Base(f.Name) != "ffmpeg.exe" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return "", err
		}
		defer rc.Close()
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
		tmp := dst + ".tmp"
		out, err := os.Create(tmp)
		if err != nil {
			return "", err
		}
		if _, err := io.Copy(out, rc); err != nil {
			out.Close()
			return "", err
		}
		if err := out.Close(); err != nil {
			return "", err
		}
		if err := os.Rename(tmp, dst); err != nil {
			return "", err
		}
		logf("extracted embedded ffmpeg to %s", dst)
		return dst, nil
	}
	return "", fmt.Errorf("embedded ffmpeg.exe missing")
}
