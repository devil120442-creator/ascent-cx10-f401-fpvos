package main

// CX10 PC HUD live viewer: a standalone player (not VLC) for the
// goggles USB live stream. It connects to /stream.ts itself, tees
// the TS to two embedded-ffmpeg decoders (video raw BGRA + audio
// PCM), parses the HUD private PID 0x102, and draws the HUD with PC
// resources over the video -- the PC equivalent of Android v13.
// Keys: H HUD on/off, B Betaflight OSD follow/off/on, M mute,
// R resolution NATIVE/720/1080, T fps, A alarms, F fullscreen,
// Q/Esc quit.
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
// v6 added selectable low-value HUD alarms (A key).
// v7 fixes "picture but very stuttery, feels like disconnect /
// reconnect" on the N3450: v6 defaulted to 1920x1080@60, i.e.
// ffmpeg upscaled 864p to 1080p, pushed ~498 MB/s of BGRA
// through a pipe, Go composited the HUD, copied 8.3 MB into a
// DIB and GDI downscaled it to the 1366x768 panel -- far more
// than that CPU sustains. When the decoder fell behind, the
// 128-chunk tee queue filled and the session was torn down
// ("video decoder stalled"), then reconnected with the SAME
// settings because escalation only ran when zero frames had
// arrived: stutter -> reconnect -> stutter. v7 defaults to
// 1280x720@30 (~110 MB/s BGRA, near the panel size; R still
// selects 1080p, T toggles 30/60 fps), bounds the tee queue
// by bytes (8 MiB absorbs bursts instead of reconnecting),
// and auto-degrades 1080p -> 720p -> 30 fps -> software
// decode when a session stalls even after frames arrived, so
// a reconnect never repeats the settings that just failed.
// Overlay canvas/sparse buffers are reused (was ~37-83 MB/s
// of allocation at 10 Hz HUD rate) to cut GC pauses.
// v8 adds AUTO resolution (the new default): the user asked
// whether the PC can detect the resolution itself instead of
// pressing R. It detects both ends -- the primary screen size
// (GetSystemMetrics) and the source size (HEVC SPS parsed from
// the video PID in the TS scanner) -- and picks 1920x1080
// only when the screen can show it AND the source is above
// 720p; otherwise 1280x720. On the N3450's 1366x768 panel
// that is 720p (a 1080 frame would only be downscaled by GDI
// after costing 2.25x the pipe/GC load, the v7 stutter); on a
// 1080p monitor with an 864p/1080p air unit it is 1080p with
// the HUD at its 1:1 design size. A source mode change
// mid-stream re-evaluates and restarts the session once if
// the choice flips. R now cycles AUTO -> 720 -> 1080 -> AUTO
// (manual override still available); -res 0|720|1080 picks
// the start mode. Auto-degrade on stall sets a manual 720
// override instead of fighting AUTO back to 1080.
// v9 decodes at the native source size by default (user:
// "PC native decode", right after Android v19 native-size
// recording): 864p decodes 1536x864, 1080p 1920x1080, 720p
// 1280x720, with NO scale filter in ffmpeg -- the window
// letterboxes/downscales for display only, and the HUD is
// drawn at the native size. Raw BGRA frames have no header,
// so Go must know the size before ffmpeg starts: the session
// pre-rolls (buffers TS while the scanner looks for the SPS,
// up to 2 s / 4 MiB) and only then starts the decoders at
// the native size, flushing the buffered TS into them, so
// there is no reconnect and no lost keyframe. No SPS within
// the pre-roll (air unit not linked) falls back to 1280x720
// scaled, and a later SPS restarts the session once at the
// native size. R cycles NATIVE -> 720 -> 1080 -> NATIVE
// (manual scale overrides); -res 0|720|1080 (0=NATIVE).
// Native 864p30 BGRA is ~159 MB/s (720p30 ~110, 1080p30
// ~249): heavier than v8's 720p on the N3450, so the stall
// auto-degrade still drops to manual 720 (R back to NATIVE)
// instead of looping reconnects. Also fixes the two Dot v8
// findings native decode depends on: the SPS parser skipped
// reserved_zero_2bits even for single-layer streams, and
// the scanner rescanned a 4 KiB tail on every TS packet
// (now incremental, 3-byte start codes supported).
// v10 fixes "picture flickers, huge delay, no sound" on v9
// (N3450, native 864p). The three symptoms share one loop:
// v9 cleared the source size every session, so whenever the
// SPS arrived later than the 2 s / 2 MiB pre-roll the session
// started scaled 720p, the late SPS then restarted it at
// native, the next session cleared the size again and the
// cycle repeated -- every cycle is a visible reconnect
// flicker, kills the audio decoder/waveOut before sound
// establishes, and re-buffers seconds of TS (pre-roll + the
// 8 MiB tee queue, ~2.7 s at 25 Mbps) so the picture never
// catches the live edge. Dot's v9 review flagged exactly
// this late-SPS loop. v10 remembers the last confirmed
// source size across sessions and starts native immediately
// (pre-roll only when no size was ever seen; a genuinely
// different SPS still restarts once, and the chunk that
// carried it is no longer fed to the old-size decoder,
// which mis-sliced raw BGRA frames). Paint fills only the
// letterbox bars instead of blacking the whole client area
// before every StretchBlt (the black flash between frames
// on the slow GDI downscale). The tee queue drops 8 MiB ->
// 2 MiB and probing halves with -max_delay 0 /
// -flush_packets 1, so worst-case buffered delay is ~0.7 s
// instead of ~3 s and a decoder that cannot keep up
// degrades sooner instead of lagging further behind. Audio
// gets -vn, a deeper tee queue, first-PCM logging and an
// AUD counter in the status line so "no sound" is
// diagnosable from the window/log. Overlay compositing now
// holds the app lock (Dot v7/v9 sparse-buffer race).
// v11 fixes "no flicker, but ~1 s delay and the status line
// shows 720 while the air unit is 864p120" on v10 (screenshot:
// 1280x720@30 src1536x864, no NATIVE prefix). The source was
// detected correctly; the native session had auto-degraded to
// manual 720 after one decoder-stalled, and the backlog that
// filled the 2 MiB tee queue never drained at 720 either, so
// the picture sat ~1 s behind the live edge. Three causes:
// (1) one stall permanently shed the native size the user
// asked for, even a startup/probing burst; (2) the tee queue
// bound WAS the steady-state delay whenever the decoder ran
// at/below realtime; (3) per-frame CPU copies (paint copied
// every frame into a DIB before StretchBlt, and the fps
// filter could negotiate BGRA conversion of all 120 input
// fps before dropping to 30). v11: a first stall at a heavy
// native size resyncs at the SAME native size (dumping the
// backlog to the live edge) and only a repeat stall within
// 20 s degrades to manual 720, with the reason shown in the
// status line; the tee bound drops 2 MiB -> 768 KiB with a
// 3 s startup grace (hard cap 4 MiB) so the pre-roll flush
// and probing burst cannot trip a stall; paint blits
// StretchDIBits directly from the frame (no full-frame copy,
// GDI_ERROR checked, DIB+StretchBlt as logged fallback); HW
// decode drops frames before hwdownload (fps,hwdownload,...)
// so only kept frames are downloaded/converted; ffmpeg gets
// -thread_queue_size 4 and -fps_mode passthrough so output
// sync cannot buffer frames; audio chunks 100 ms -> 20 ms
// and the waveOut queue cap 0.5 s -> 0.3 s.
// v12 fixes "HUD but no picture, no sound" on v11 and follows
// the user's rule: whatever resolution and frame rate come
// in, use exactly that -- never auto-drop resolution or fps.
// Dot's v11 review flagged both suspects before the report:
// (1) probing 200k/100k can miss a late AAC stream or the
// parameter sets (audio PES arrives every 128 ms, so a
// 100 ms analyze window can end before the first audio PES;
// joining mid-GOP, the SPS can sit beyond 200 KB), leaving
// both decoders with nothing while the Go HUD scanner still
// draws; (2) the explicit hwdownload after -hwaccel auto is
// not guaranteed a hardware frame or a compatible software
// pixel format on the N3450, so the graph can produce no
// image at all. v12 restores the v5-known-good probing
// (1M/1M), removes hwdownload (back to the v10 graph),
// removes the fps drop filter and the 30/60 cap (source
// frames pass through at the source rate), removes
// -thread_queue_size 4, and escalation never changes
// resolution or fps again: a stall resyncs at the same
// native size/rate, a repeat stall only switches HW -> SW
// decode. Alarm defaults are all OFF (user request).
// v13 fixes "native 864p only 41 fps, software decode, stutter"
// (user video: status SW, 41 fps) plus the blurry status line.
// Cause chain: v12 converted EVERY source frame to BGRA
// (864p120 = ~637 MB/s through the pipe), composited the HUD
// on every frame and GDI-scaled at paint, although the panel
// refreshes at 60 Hz and the window timer already dropped
// half the frames unseen. That pipeline saturated the N3450,
// the tee queue filled, the session stalled and escalation
// dropped HW decode straight to software -- and software
// HEVC 864p on that CPU is ~41 fps, the reported stutter.
// v13 keeps native decode resolution AND native decode rate
// (the user rule) and cuts only work nobody can see:
// (1) explicit HW ladder qsv -> d3d11va -> dxva2 -> SW, so
// one HW path stalling no longer loses hardware decode
// entirely (was -hwaccel auto -> SW in one step);
// (2) an fps filter at the PANEL refresh rate sits before
// format=bgra, so download/BGRA conversion/pipe/composite
// only run on frames the panel can actually show (decode
// itself still runs at the full source rate in hardware);
// (3) HUD compositing moved from the reader (every decoded
// frame) to paint (only the frame actually shown, once);
// (4) the status line is drawn by GDI at window resolution
// after the blit instead of being baked into the native-size
// overlay and nearest-neighbour downscaled with the picture
// (the blurry bottom text). Status shows decoder/show fps
// and the actual decode path (QSV/D3D11VA/DXVA2/SW).
// v14 is a VLC-style architecture change (user: "use VLC-like
// streaming plus HUD drawing"; v13 still stuttered and kept
// disconnect/reconnecting on the N3450). The raw-BGRA pipe into
// Go + GDI software scaling is gone. The embedded ffmpeg has
// no SDL2 output device (checked its strings; --enable-sdl2
// there is ffplay-only), so v14 uses the proven player itself:
// installed VLC (mpv/ffplay fallback) does HW decode + GPU
// render + audio sync -- the exact PC-stream-v5 path confirmed
// smooth on this N3450. Go connects once (single viewer),
// relays the TS over a local HTTP socket to the player, parses
// the HUD PID, and draws the HUD in a transparent click-through
// layered window tracked over the player's video rect.
// Decoder lag NEVER tears the session down any more: the relay
// queue is byte-bounded and drops the oldest TS chunks to jump
// back to the live edge (HEVC intra-refresh recovers the
// picture, AAC resyncs) -- VLC's late-frame drop instead of
// v6-v13's stall -> reconnect loop. Reconnect only on no bytes
// (goggles off / viewer slot taken), player exit, or no player
// window. Closing the player window quits, like VLC. The
// embedded ffmpeg is gone too: exe is now a few MB.

import (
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
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Placeholder/overlay fallback size before the player window
// and source SPS are known (16:9 like every air-unit mode).
const (
	frameW2 = 1280
	frameH2 = 720
)

var (
	flagURL = flag.String("url", "http://192.168.3.1:8080/stream.ts", "live stream URL")
	flagHud = flag.Bool("hud", true, "draw HUD overlay")
	flagRes = flag.Int("res", 0, "ignored: native source resolution (v14, player renders)")
	flagFps = flag.Int("fps", 30, "ignored: native source frame rate (v14, player renders)")
)

type app struct {
	renderer *renderer

	mu sync.Mutex
	// HUD overlay RGBA rendered at the overlay window size
	// (v14 layered window over the player video window).
	overlayRGBA []byte
	overlayW    int // render size requested by the window thread
	overlayH    int
	overlayGen  int64 // bumped per render; window thread polls it
	screenW     int   // primary screen, 0 = unknown
	screenH     int
	srcW        int // source size from HEVC SPS, 0 = not seen yet
	srcH        int
	cancel      context.CancelFunc // cancels current session (quit)
	status      string
	lastErr     string
	decodeMode  string // qsv | d3d11va | dxva2 | "" (software)
	presentHz   int    // panel refresh; conversion cap (v13)
	hudOn       bool
	bfMode      int // 0 follow goggles, 1 off, 2 on
	muted       bool
	pkt         *hudPacket // packet currently drawn
	pending     []*hudPacket
	hudCount    int
	hudErrs     int
	dirty       bool
	alarms      *hudAlarms // selectable low-value alarms (v6)
	alarmSel    int
	alarmUI     bool // A-key settings panel open
	flashPh     bool

	dropBytes atomic.Int64 // TS bytes dropped to live edge this session
	rxBytes   atomic.Int64 // bytes this session (0 = goggles not sending)
	lastRx    atomic.Int64 // unixnano of last byte this session
	// Player window tracked by the window thread (by pid);
	// the session watchdog uses it as the "picture is up"
	// signal instead of decoded-frame counting (v14).
	playerPid   atomic.Int64
	playerSeen  atomic.Bool
	lastDropLog atomic.Int64
	// startPlayerFunc is a test hook (fake player, no process).
	startPlayerFunc func() (*playerSet, error)
	quit            chan struct{}
	once            sync.Once
}

func (a *app) close() { a.once.Do(func() { close(a.quit) }) }

// resolution returns the source size (native decode size in
// v14: player handles any size, no pre-roll, no restart on
// mode change); 1280x720 fallback before any SPS is seen, for
// status/aspect only.
func (a *app) resolution() (int, int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.srcW > 0 && a.srcH > 0 {
		return a.srcW, a.srcH
	}
	return frameW2, frameH2
}

// onSourceSize records the HEVC SPS source size from the TS
// scanner. v14 never restarts for it: the player window letterboxes
// whatever size arrives and the HUD overlay re-aspects.
func (a *app) onSourceSize(w, h int) {
	a.mu.Lock()
	if a.srcW == w && a.srcH == h {
		a.mu.Unlock()
		return
	}
	a.srcW, a.srcH = w, h
	a.dirty = true
	a.mu.Unlock()
	logf("source resolution detected: %dx%d", w, h)
}

// setOverlaySize is called by the window thread when the
// letterboxed video rect changes; refreshOverlay renders the
// HUD at exactly that size so it stays crisp (no scaling).
func (a *app) setOverlaySize(w, h int) {
	if w < 160 || h < 90 {
		return
	}
	a.mu.Lock()
	if a.overlayW != w || a.overlayH != h {
		a.overlayW, a.overlayH = w, h
		a.dirty = true
	}
	a.mu.Unlock()
}

// restartSession cancels the current session (quit path).
func (a *app) restartSession() {
	a.mu.Lock()
	cancel := a.cancel
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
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
	ow, oh := a.overlayW, a.overlayH
	a.mu.Unlock()
	if ow < 160 || oh < 90 {
		ow, oh = 1280, 720
	}
	// v14: render at the overlay window's exact size (the
	// letterboxed video rect), status line included, so the
	// layered window blits 1:1 with no scaling blur. The
	// renderer canvas is reused, so copy before publishing.
	rgba := a.renderer.renderLiveAlarm(ow, oh, pkt, showBF,
		a.statusLine(), banner, settings, flash)
	cp := make([]byte, len(rgba))
	copy(cp, rgba)
	a.mu.Lock()
	a.overlayRGBA = cp
	a.overlayW, a.overlayH = ow, oh
	a.overlayGen++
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
	res := "NATIVE"
	if a.srcW > 0 {
		res += fmt.Sprintf(" src%dx%d", a.srcW, a.srcH)
	}
	dec := strings.ToUpper(a.decodeMode)
	if dec == "" {
		dec = "PLAYER"
	}
	// No fps figure in v14: the player presents the picture and
	// Go no longer counts decoded frames (v13's X/Y fps were
	// conversion/timer counts, not panel presentation -- Dot).
	// RX/AUD/drop bytes are the honest liveness signals.
	line := fmt.Sprintf("%s | %s | %s %s RX %.1fMB drop %.1fMB | %s%s | %s",
		a.status, hud, res, dec,
		float64(a.rxBytes.Load())/1048576,
		float64(a.dropBytes.Load())/1048576, bf, mute, msgKeys)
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
	alarms := newHudAlarms()
	alarms.load()
	screenW, screenH := screenSize()
	presentHz := screenRefreshHz()
	logf("primary screen detected: %dx%d @%dHz (VLC-style: player HW decode + GPU render, HUD layered overlay)",
		screenW, screenH, presentHz)
	a := &app{
		renderer:  r,
		alarms:    alarms,
		hudOn:     *flagHud,
		screenW:   screenW,
		screenH:   screenH,
		presentHz: presentHz,
		status:    msgConnecting,
		quit:      make(chan struct{}),
	}
	go a.statusLoop()
	go a.overlayLoop()
	go a.sessionLoop()
	if err := runWindow(a); err != nil {
		logf("window: %v", err)
		os.Exit(1)
	}
	a.close()
}

// statusLoop marks the overlay dirty once a second so the
// status line age/RX/drop figures stay current.
func (a *app) statusLoop() {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-a.quit:
			return
		case <-t.C:
			a.mu.Lock()
			a.dirty = true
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

func (a *app) sessionLoop() {
	for {
		select {
		case <-a.quit:
			return
		default:
		}
		start := time.Now()
		err := a.session()
		select {
		case <-a.quit:
			return
		default:
		}
		reason := sessionReason(err)
		// v14: decoder lag never ends a session (relay queue
		// drops to the live edge; VLC drops late frames), so
		// endings are nodata (goggles off / viewer taken),
		// noframe (player window never appeared), and
		// player-exit. Exit after a healthy window = user
		// closed the player: quit, like VLC.
		if reason == "player-exit" && a.playerSeen.Load() &&
			time.Since(start) > 10*time.Second {
			logf("player window closed after %v; quitting", time.Since(start).Round(time.Second))
			a.close()
			return
		}
		if err != nil {
			a.mu.Lock()
			a.lastErr = err.Error()
			a.dirty = true
			a.mu.Unlock()
		}
		a.setStatus(msgReconnecting)
		logf("session ended: %v (RX %d bytes, drop %d bytes); reconnecting",
			err, a.rxBytes.Load(), a.dropBytes.Load())
		delay := 2 * time.Second
		if reason == "noframe" || reason == "player-exit" {
			delay = 300 * time.Millisecond
		}
		select {
		case <-a.quit:
			return
		case <-time.After(delay):
		}
	}
}

// sessionError carries a machine-readable failure reason;
// Error() stays the human status text.
type sessionError struct {
	reason string // nodata | noframe | player-exit
	msg    string
}

func (e *sessionError) Error() string { return e.msg }

func sessionReason(err error) string {
	if se, ok := err.(*sessionError); ok {
		return se.reason
	}
	return ""
}

// Relay queue bounds (v14). The queue absorbs player hiccups;
// when it fills (decoder slower than realtime, e.g. 864p120
// on the N3450), enqueue DROPS the oldest TS chunks down to
// the low-water mark instead of tearing the session down --
// VLC drops late frames and keeps playing; v6-v13 reconnected,
// which the user saw as disconnect loops. Dropping whole
// 188-byte-aligned chunks keeps TS sync; HEVC intra-refresh
// repairs the picture within its refresh period and AAC
// resyncs on the next PES. 3 MiB is ~1 s at 25 Mbps.
const (
	playerQueueLimit = 3 << 20
	playerQueueLow   = 768 << 10
)

// watchdogReason classifies a stuck session. Pure for tests.
// nodata: goggles accepted but sent nothing (USB Live OFF or
// the single viewer slot is taken). noframe: bytes flow but
// the player window never appeared. There is deliberately no
// "stalled" reason in v14: lag is handled by queue drops and
// VLC late-frame drop, never by reconnecting.
func watchdogReason(now, start, lastRx time.Time, rxBytes int64, windowSeen, playerExited bool) string {
	if playerExited {
		return "player-exit"
	}
	if lastRx.IsZero() || now.Sub(lastRx) > 4*time.Second {
		if now.Sub(start) > 4*time.Second {
			return "nodata"
		}
		return ""
	}
	if !windowSeen && rxBytes > 1<<20 && now.Sub(start) > 10*time.Second {
		return "noframe"
	}
	return ""
}

func watchdogMessage(reason string) string {
	switch reason {
	case "nodata":
		return msgNoData
	case "noframe":
		return msgNoFrame
	case "player-exit":
		return msgPlayerExit
	}
	return reason
}

// playerCandidates finds an installed VLC/mpv/ffplay (v14 is
// VLC-style streaming: the player does HW decode + GPU render
// + audio sync, exactly the path confirmed smooth on the
// user's N3450 as PC stream v5; Go relays the TS and draws
// HUD). VLC first (proven), then mpv, then ffplay.
func playerCandidates() [][2]string {
	var out [][2]string
	for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)", "ProgramW6432"} {
		if base := os.Getenv(env); base != "" {
			out = append(out, [2]string{"vlc", filepath.Join(base, "VideoLAN", "VLC", "vlc.exe")})
		}
	}
	out = append(out,
		[2]string{"vlc", `C:\Program Files\VideoLAN\VLC\vlc.exe`},
		[2]string{"vlc", `C:\Program Files (x86)\VideoLAN\VLC\vlc.exe`})
	for _, kind := range []string{"vlc", "mpv", "ffplay"} {
		if p, err := exec.LookPath(kind); err == nil {
			out = append(out, [2]string{kind, p})
		}
	}
	return out
}

func findPlayer() (string, string) {
	seen := map[string]bool{}
	for _, c := range playerCandidates() {
		if seen[c[1]] {
			continue
		}
		seen[c[1]] = true
		if st, err := os.Stat(c[1]); err == nil && !st.IsDir() {
			return c[0], c[1]
		}
	}
	return "", ""
}

// playerArgs: low-latency flags per player. VLC values are the
// PC-stream-v5 set the user confirmed OK on the N3450 (300 ms
// cache fixed audio, HW decode any, drop late frames).
// Pure for tests.
func playerArgs(kind, url string, winW, winH int) []string {
	switch kind {
	case "mpv":
		return []string{"--profile=low-latency", "--no-cache",
			"--hwdec=auto-safe", "--title=" + msgTitle,
			fmt.Sprintf("--geometry=%dx%d", winW, winH), url}
	case "ffplay":
		return []string{"-fflags", "nobuffer+discardcorrupt",
			"-flags", "low_delay", "-framedrop",
			"-hwaccel", "auto",
			"-probesize", "262144", "-analyzeduration", "1000000",
			"-max_delay", "0", "-window_title", msgTitle,
			"-x", fmt.Sprint(winW), "-y", fmt.Sprint(winH), url}
	default: // vlc
		return []string{"--network-caching=300", "--live-caching=300",
			"--file-caching=300",
			"--clock-jitter=0", "--clock-synchro=0",
			"--drop-late-frames", "--skip-frames",
			"--avcodec-hw=any", "--avcodec-threads=2",
			"--no-video-title-show", "--no-qt-privacy-ask",
			"--no-qt-error-dialogs", "--no-one-instance",
			"--no-spu",
			fmt.Sprintf("--width=%d", winW),
			fmt.Sprintf("--height=%d", winH), url}
	}
}

// relayWriter is the local HTTP connection VLC reads the TS
// from. Write blocks until VLC connects (queue bounds apply
// upstream) and drops the chunk on write error so a VLC
// reconnect never kills the relay writer.
type relayWriter struct {
	mu   sync.Mutex
	cond *sync.Cond
	conn net.Conn
	done chan struct{}
}

func newRelayWriter(done chan struct{}) *relayWriter {
	r := &relayWriter{done: done}
	r.cond = sync.NewCond(&r.mu)
	go func() {
		<-done
		r.mu.Lock()
		r.cond.Broadcast()
		r.mu.Unlock()
	}()
	return r
}

func (r *relayWriter) setConn(c net.Conn) {
	r.mu.Lock()
	if r.conn != nil {
		r.conn.Close()
	}
	r.conn = c
	r.cond.Broadcast()
	r.mu.Unlock()
}

func (r *relayWriter) Write(p []byte) (int, error) {
	r.mu.Lock()
	for r.conn == nil {
		select {
		case <-r.done:
			r.mu.Unlock()
			return 0, io.ErrClosedPipe
		default:
		}
		r.cond.Wait()
	}
	conn := r.conn
	r.mu.Unlock()
	if _, err := conn.Write(p); err != nil {
		r.mu.Lock()
		if r.conn == conn {
			r.conn = nil
		}
		r.mu.Unlock()
		conn.Close()
		logf("relay: player connection lost (%v); waiting for reconnect", err)
	}
	return len(p), nil
}

// playerSet is the VLC/mpv/ffplay child + local TS relay +
// bounded queue for one session.
type playerSet struct {
	cmd      *exec.Cmd
	done     chan struct{}
	exited   atomic.Bool
	q        chan []byte
	queued   atomic.Int64
	dropped  atomic.Int64
	listener net.Listener
	relay    *relayWriter
	app      *app
	kind     string
}

func (a *app) startPlayer() (*playerSet, error) {
	if a.startPlayerFunc != nil {
		return a.startPlayerFunc()
	}
	kind, path := findPlayer()
	if kind == "" {
		return nil, fmt.Errorf("%s", msgNoPlayer)
	}
	winW, winH := 1280, 720
	if a.screenW > 0 && a.screenH > 0 {
		winW = a.screenW - 32
		winH = winW * 9 / 16
		if winH > a.screenH-96 {
			winH = a.screenH - 96
			winW = winH * 16 / 9
		}
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	p := &playerSet{done: make(chan struct{}),
		q: make(chan []byte, 1024), listener: ln, app: a, kind: kind}
	p.relay = newRelayWriter(p.done)
	go p.serveRelay()
	url := fmt.Sprintf("http://%s/stream.ts", ln.Addr().String())
	cmd := exec.Command(path, playerArgs(kind, url, winW, winH)...)
	hideConsole(cmd)
	if err := cmd.Start(); err != nil {
		ln.Close()
		return nil, err
	}
	p.cmd = cmd
	a.playerPid.Store(int64(cmd.Process.Pid))
	a.mu.Lock()
	a.decodeMode = kind
	a.dirty = true
	a.mu.Unlock()
	go func() {
		err := cmd.Wait()
		p.exited.Store(true)
		logf("%s player exited: %v", kind, err)
	}()
	go pipeWriter(p.relay, p.q, p.done, func(n int) { p.queued.Add(-int64(n)) })
	logf("player started: %s %s relay %s window %dx%d (HW decode + GPU present, HUD overlay)",
		kind, path, url, winW, winH)
	return p, nil
}

// serveRelay accepts the player's HTTP connection(s) and
// hands each to the relay writer (latest wins).
func (p *playerSet) serveRelay() {
	for {
		conn, err := p.listener.Accept()
		if err != nil {
			return
		}
		go func(conn net.Conn) {
			br := bufio.NewReader(conn)
			// Read request headers (bounded, short deadline).
			conn.SetReadDeadline(time.Now().Add(5 * time.Second))
			for {
				line, err := br.ReadString('\n')
				if err != nil || line == "\r\n" || line == "\n" {
					break
				}
			}
			conn.SetReadDeadline(time.Time{})
			_, err := io.WriteString(conn,
				"HTTP/1.1 200 OK\r\nContent-Type: video/MP2T\r\n"+
					"Cache-Control: no-cache\r\nAccept-Ranges: none\r\n"+
					"Connection: close\r\n\r\n")
			if err != nil {
				conn.Close()
				return
			}
			logf("relay: player connected from %s", conn.RemoteAddr())
			p.relay.setConn(conn)
		}(conn)
	}
}

func (p *playerSet) stop() {
	logf("relay queue dropped %.1f MiB to live edge this session",
		float64(p.dropped.Load())/1048576)
	close(p.done)
	if p.listener != nil {
		p.listener.Close()
	}
	if p.cmd != nil && p.cmd.Process != nil && !p.exited.Load() {
		_ = p.cmd.Process.Kill()
	}
}

// enqueue feeds one TS chunk to the relay. It never blocks
// and never fails the session: over the byte bound it drops
// the oldest queued chunks down to the low-water mark (live
// edge jump) and counts them for the status line/log.
func (p *playerSet) enqueue(chunk []byte) {
	if p.queued.Load()+int64(len(chunk)) > playerQueueLimit {
		var dropped int64
		for p.queued.Load() > playerQueueLow {
			select {
			case old := <-p.q:
				p.queued.Add(-int64(len(old)))
				dropped += int64(len(old))
			default:
				goto drained
			}
		}
	drained:
		if dropped > 0 {
			p.dropped.Add(dropped)
			p.app.dropBytes.Add(dropped)
			if last := p.app.lastDropLog.Load(); time.Since(time.Unix(0, last)) > 5*time.Second {
				p.app.lastDropLog.Store(time.Now().UnixNano())
				logf("player behind: dropped %d TS bytes to live edge (total %.1f MiB), no reconnect",
					dropped, float64(p.dropped.Load())/1048576)
			}
		}
	}
	p.queued.Add(int64(len(chunk)))
	select {
	case p.q <- chunk:
	default:
		p.queued.Add(-int64(len(chunk)))
		p.dropped.Add(int64(len(chunk)))
		p.app.dropBytes.Add(int64(len(chunk)))
	}
}

// session runs one connection: HTTP TS in, tee to the ffmpeg
// player + HUD scanner. Ends only on nodata, player exit,
// no player window, HTTP error, or quit -- never on decoder lag.
func (a *app) session() error {
	a.setStatus(msgConnecting)
	a.rxBytes.Store(0)
	a.dropBytes.Store(0)
	a.playerSeen.Store(false)
	a.playerPid.Store(0)
	start := time.Now()
	a.lastRx.Store(0)
	ctx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	a.cancel = cancel
	a.lastErr = ""
	a.dirty = true
	a.mu.Unlock()
	defer func() {
		cancel()
		a.mu.Lock()
		a.cancel = nil
		a.mu.Unlock()
	}()
	go func() {
		select {
		case <-a.quit:
			cancel()
		case <-ctx.Done():
		}
	}()
	player, err := a.startPlayer()
	if err != nil {
		return err
	}
	defer player.stop()
	// Watchdog: nodata / no-window / player-exit end the
	// session so the loop can reconnect or walk the HW ladder,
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
				var lastRx time.Time
				if v := a.lastRx.Load(); v != 0 {
					lastRx = time.Unix(0, v)
				}
				if r := watchdogReason(now, start, lastRx,
					a.rxBytes.Load(), a.playerSeen.Load(),
					player.exited.Load()); r != "" {
					reason.Store(r)
					logf("watchdog: %s (RX %d bytes, windowSeen=%v)",
						r, a.rxBytes.Load(), a.playerSeen.Load())
					cancel()
					return
				}
			}
		}
	}()
	fail := func(err error) error {
		if r, ok := reason.Load().(string); ok && r != "" {
			return &sessionError{reason: r, msg: watchdogMessage(r)}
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
	logf("connecting %s (player %s)", *flagURL, player.kind)
	resp, err := client.Do(req)
	if err != nil {
		return fail(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fail(fmt.Errorf("HTTP %d", resp.StatusCode))
	}
	a.setStatus(msgLive)
	scanner := newTSScanner(a.onHudPayload, a.onSourceSize)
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
				player.enqueue(chunk) // drops to live edge, never blocks/fails
			}
		}
		if rerr != nil {
			scanner.flush()
			return fail(rerr)
		}
	}
}

func pipeWriter(w io.Writer, q chan []byte, done chan struct{}, onWrite func(int)) {
	for {
		select {
		case <-done:
			return
		case chunk := <-q:
			_, err := w.Write(chunk)
			if onWrite != nil {
				onWrite(len(chunk))
			}
			if err != nil {
				return
			}
		}
	}
}
