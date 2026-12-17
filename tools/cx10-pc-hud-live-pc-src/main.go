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

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"flag"
	"fmt"
	"io"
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
	res1080  bool      // true: 1920x1080, false: 1280x720
	body     io.Closer // current session HTTP body, closed to restart
	status   string
	hudOn    bool
	bfMode   int // 0 follow goggles, 1 off, 2 on
	muted    bool
	pkt      *hudPacket // packet currently drawn
	pending  []*hudPacket
	hudCount int
	hudErrs  int
	dirty    bool

	frames   atomic.Int64
	fps      atomic.Int64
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
	a.dirty = true
	body := a.body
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
	if body != nil {
		body.Close()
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
	a.mu.Unlock()
	status := a.statusLine()
	w, h := a.resolution()

	rgba := a.renderer.renderLive(w, h, pkt, showBF, status)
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
	return fmt.Sprintf("%s | %s | %s %d fps | %s%s | %s", a.status, hud, res, a.fps.Load(), bf, mute, msgKeys)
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
	if *flagRes != 1080 && *flagRes != 720 {
		logf("-res must be 1080 or 720, got %d", *flagRes)
		os.Exit(2)
	}
	a := &app{
		renderer: r,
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
		err := a.session(ffmpeg, hwaccel)
		select {
		case <-a.quit:
			return
		default:
		}
		if hwaccel && !a.intended.Load() && a.frames.Load() == framesBefore {
			// Hardware decode may be unavailable on this PC;
			// retry in software instead of looping on failure.
			hwaccel = false
			logf("no frames with hwaccel; retrying software decode")
		}
		a.setStatus(msgReconnecting)
		logf("session ended: %v; reconnecting", err)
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

// session runs one connection: HTTP TS in, ffmpeg video+audio out.
func (a *app) session(ffmpeg string, hwaccel bool) error {
	a.setStatus(msgConnecting)
	client := &http.Client{}
	req, err := http.NewRequest("GET", *flagURL, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	a.mu.Lock()
	a.body = resp.Body
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		if a.body == resp.Body {
			a.body = nil
		}
		a.mu.Unlock()
	}()
	a.setStatus(msgLive)
	w, h := a.resolution()

	videoArgs := []string{"-hide_banner", "-loglevel", "error",
		"-fflags", "nobuffer+discardcorrupt", "-flags", "low_delay"}
	if hwaccel {
		videoArgs = append(videoArgs, "-hwaccel", "auto")
	}
	videoArgs = append(videoArgs, "-i", "pipe:0",
		"-map", "0:v:0",
		"-vf", fmt.Sprintf("fps=60,scale=%d:%d:flags=bilinear,format=bgra", w, h),
		"-f", "rawvideo", "pipe:1")
	audioArgs := []string{"-hide_banner", "-loglevel", "error",
		"-fflags", "nobuffer+discardcorrupt", "-flags", "low_delay",
		"-i", "pipe:0",
		"-map", "0:a:0?",
		"-af", "aresample=async=1:first_pts=0",
		"-f", "s16le", "-ac", "2", "-ar", "48000", "pipe:1"}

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
					return fmt.Errorf("video decoder stalled")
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
			return rerr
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
		a.frames.Add(1)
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
