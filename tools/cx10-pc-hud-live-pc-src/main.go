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
// v15 replaces v14 (user: "completely unusable, VLC shows no
// picture"; then: "make a program using hardware decode").
// v14 relayed the TS over loopback HTTP to an external VLC
// and overlaid a transparent HUD window: on the user's PC VLC
// showed no picture at all, so the whole approach is dropped
// -- no external player, no relay, no overlay window. v15 is
// this program doing HW decode itself (embedded ffmpeg, own
// window, HUD composited in-process), fixing the two v13
// defects its log proved: (1) the QSV graph was
// "-hwaccel qsv" + "fps=60,format=bgra" with no
// -hwaccel_output_format and no hwdownload, so ffmpeg could
// not convert qsv surfaces to bgra ("Impossible to convert
// between the formats"), produced 0 frames, and the ladder
// walked d3d11va/dxva2/SW stall-reconnecting; v15 pins
// -hwaccel_output_format per path and downloads explicitly
// (hwdownload,format=nv12) before fps/format=bgra, so every
// HW path has a valid graph. (2) A decoder that fell behind
// filled the tee queue and the session was torn down and
// reconnected (the disconnect loop); v15 enqueue drops the
// oldest queued TS down to a low-water mark and jumps to
// the live edge instead -- lag never ends the session, only
// nodata / noframe (dead HW graph -> next ladder path) /
// frames-stopped watchdog does. Native resolution, alarms
// default OFF, crisp GDI status line: unchanged from v13.
// v16 fixes v15 "so laggy it is unusable" (user log
// 20261218-014308): QSV decode itself worked (first frame
// 1536x864), but hwdownload ran BEFORE the fps cap, so all
// 120 fps were downloaded as NV12 (~239 MB/s), converted to
// BGRA at 864p60 (~318 MB/s pipe), HUD-composited and
// GDI-downscaled to the 1109x624 window. The N3450 ran at
// ~93% of realtime: the tee queue filled and enqueue dropped
// ~1.1 MiB every ~5.5 s (42.7 MiB in 55 s), each drop a
// visible freeze/jump. Decode stays native resolution AND
// native rate; v16 cuts only display-side work: (1) frame
// dropping and scaling move BEFORE hwdownload -- QSV does
// framerate conversion + scale to the screen size on the GPU
// (vpp_qsv), d3d11va/dxva2/software drop with the fps filter
// first; (2) frames are downloaded/converted/piped at the
// DISPLAY size (source fitted into the primary screen, never
// upscaled: 864p on the user's 1280x720 screen downloads
// 720p60 NV12 ~83 MB/s, BGRA pipe ~221 MB/s, paint blits
// ~1:1 instead of GDI-scaling 864p every frame); (3) the HUD
// overlay renders/composites at display size. The status
// line shows NATIVE source size plus disp<display size> so
// the display fit is not mistaken for a decode downgrade.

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
	"strings"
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
	pix        []byte
	w          int
	h          int
	composited bool // HUD already blended (paint does it once)
}

//go:embed assets/ffmpeg.exe.zip
var embeddedFFmpegZip []byte

var (
	flagURL = flag.String("url", "http://192.168.3.1:8080/stream.ts", "live stream URL")
	flagHud = flag.Bool("hud", true, "draw HUD overlay")
	flagRes = flag.Int("res", 0, "start resolution: 0=native source size, 720 or 1080 manual scale (R cycles)")
	flagFps = flag.Int("fps", 30, "ignored: frame rate is native source rate (v12)")
)

type app struct {
	renderer *renderer

	mu       sync.Mutex
	overlay  []sparsePixel
	overlayW int
	overlayH int
	// Rotating sparse buffers: refreshOverlay writes the next
	// one while videoReader may still composite the published
	// one; three slots keep reuse from tearing the HUD.
	sparseBufs [3][]sparsePixel
	sparseIdx  int
	resMode    resMode // NATIVE / manual 720 / manual 1080
	screenW    int     // primary screen, 0 = unknown (log only in v9)
	screenH    int
	srcW       int // source size from HEVC SPS, 0 = not seen yet
	srcH       int
	sessionW   int // decode size of the running session
	sessionH   int
	decoding   bool               // decoders started (past the native pre-roll)
	fps60      bool               // true: 60 fps cap, false: 30 fps cap
	cancel     context.CancelFunc // cancels current session (R key / quit)
	status     string
	lastErr    string
	decodeMode string // qsv | d3d11va | dxva2 | "" (software)
	presentHz  int    // panel refresh; conversion cap (v13)
	hudOn      bool
	bfMode     int // 0 follow goggles, 1 off, 2 on
	muted      bool
	pkt        *hudPacket // packet currently drawn
	pending    []*hudPacket
	hudCount   int
	hudErrs    int
	dirty      bool
	alarms     *hudAlarms // selectable low-value alarms (v6)
	alarmSel   int
	alarmUI    bool // A-key settings panel open
	flashPh    bool

	frames    atomic.Int64
	fps       atomic.Int64 // decoded (post-conversion) fps
	presented atomic.Int64 // frames pulled for display
	showFps   atomic.Int64
	audioB    atomic.Int64 // PCM bytes this session (0 = no sound path)
	// restartGen increments when onSourceSize decides the
	// running session must restart at a new native size; the
	// session loop checks it after scanner.feed so the chunk
	// carrying the new SPS is never fed to the old decoder.
	restartGen atomic.Int64
	rxBytes    atomic.Int64 // bytes this session (0 = goggles not sending)
	lastRx     atomic.Int64 // unixnano of last byte this session
	lastFrm    atomic.Int64 // unixnano of last decoded frame
	frameCh    chan *videoFrame
	freeCh     chan []byte // recycled frame buffers (8.3 MB at 1080p)
	restart    chan struct{}
	intended   atomic.Bool // session ended by R key, not a failure
	quit       chan struct{}
	once       sync.Once
}

func (a *app) close() { a.once.Do(func() { close(a.quit) }) }

// resMode selects how the decode size is chosen.
type resMode int

const (
	resNative resMode = iota // decode at the source size (v9 default)
	res720                   // manual scale to 1280x720
	res1080                  // manual scale to 1920x1080
)

func (m resMode) String() string {
	switch m {
	case res720:
		return "720"
	case res1080:
		return "1080"
	}
	return "NATIVE"
}

// decodeSizeLocked is the effective decode size. NATIVE uses
// the SPS source size; before any SPS is seen it reports the
// 1280x720 fallback with known=false (the session pre-roll
// waits for the SPS instead of starting scaled).
func (a *app) decodeSizeLocked() (w, h int, known bool) {
	switch a.resMode {
	case res720:
		return frameW2, frameH2, true
	case res1080:
		return frameW, frameH, true
	}
	if a.srcW > 0 && a.srcH > 0 {
		return a.srcW, a.srcH, true
	}
	return frameW2, frameH2, false
}

// heavyLocked reports whether the effective decode size is
// above 720p (the stall-degrade ladder sheds it first).
func (a *app) heavyLocked() bool {
	w, h, _ := a.decodeSizeLocked()
	return w*h > frameW2*frameH2
}

// resolution returns the current decode size.
func (a *app) resolution() (int, int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	w, h, _ := a.decodeSizeLocked()
	return w, h
}

// displaySizeLocked is the size frames are downloaded,
// converted, piped and painted at (v16): the decode size
// fitted into the primary screen, never upscaled, even
// dimensions. Decode itself stays at the native source
// size/rate; this only bounds display-side pixel work to
// what the panel can show (864p on a 1280x720 screen ->
// 1280x720; on a 1920x1080 screen -> native 1536x864).
func (a *app) displaySizeLocked() (int, int) {
	w, h, _ := a.decodeSizeLocked()
	sw, sh := a.screenW, a.screenH
	if sw <= 0 || sh <= 0 {
		sw, sh = frameW, frameH
	}
	if w > sw {
		h = h * sw / w
		w = sw
	}
	if h > sh {
		w = w * sh / h
		h = sh
	}
	w &^= 1
	h &^= 1
	if w < 64 {
		w = 64
	}
	if h < 64 {
		h = 64
	}
	return w, h
}

func (a *app) displaySize() (int, int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.displaySizeLocked()
}

// cycleResolution steps NATIVE -> 720 -> 1080 -> NATIVE and
// restarts the session only when the effective decode size
// changes while decoders are running (ffmpeg must rescale;
// the overlay is dropped until re-rendered at the new size,
// sparse indices are size-specific). Before decoders start
// (native pre-roll / between sessions) the next decoder
// start simply picks the new mode, no reconnect flicker.
func (a *app) cycleResolution() {
	a.mu.Lock()
	bw, bh, _ := a.decodeSizeLocked()
	bdw, bdh := a.displaySizeLocked()
	a.resMode = (a.resMode + 1) % 3
	aw, ah, _ := a.decodeSizeLocked()
	adw, adh := a.displaySizeLocked()
	mode := a.resMode
	changed := bw != aw || bh != ah || bdw != adw || bdh != adh
	restart := changed && a.decoding
	if changed {
		a.overlay = nil
		a.pkt = nil
		a.pending = nil
	}
	a.dirty = true
	a.mu.Unlock()
	logf("resolution mode -> %s (decode %dx%d)", mode, aw, ah)
	if restart {
		a.restartSession()
	}
}

// onSourceSize records the HEVC SPS source size from the TS
// scanner. In NATIVE mode with decoders already running at a
// different size (air-unit mode change, or the pre-roll fell
// back to 720p before any SPS arrived), the session restarts
// once so ffmpeg decodes at the new native size. During the
// pre-roll nothing restarts: the buffered TS is flushed into
// decoders started at this size. Manual modes never restart
// (ffmpeg scales); the size is still shown in the status.
func (a *app) onSourceSize(w, h int) {
	a.mu.Lock()
	if a.srcW == w && a.srcH == h {
		a.mu.Unlock()
		return
	}
	a.srcW, a.srcH = w, h
	a.dirty = true
	restart := a.resMode == resNative && a.decoding &&
		(a.sessionW != w || a.sessionH != h)
	if restart {
		a.restartGen.Add(1)
	}
	if restart {
		a.overlay = nil
		a.pkt = nil
		a.pending = nil
	}
	a.mu.Unlock()
	logf("source resolution detected: %dx%d", w, h)
	if restart {
		logf("NATIVE decode -> %dx%d, restarting session", w, h)
		a.restartSession()
	}
}

// toggleFps is kept for the T key but no longer caps
// anything: v12 passes the source frame rate through
// unchanged (user rule), so there is nothing to toggle.
func (a *app) toggleFps() {
	logf("frame rate is native (source rate, no cap)")
}

func (a *app) fpsCapLocked() int {
	if a.fps60 {
		return 60
	}
	return 30
}

func (a *app) fpsCap() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.fpsCapLocked()
}

// restartSession ends the current session as an intended restart
// (fast reconnect, no escalation).
func (a *app) restartSession() {
	a.mu.Lock()
	cancel := a.cancel
	a.mu.Unlock()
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
	w, h := a.displaySize()

	// v13: status line is NOT baked into the overlay; paint
	// draws it with GDI at window resolution so it stays
	// crisp instead of downscaling with the picture.
	rgba := a.renderer.renderLiveAlarm(w, h, pkt, showBF, "",
		banner, settings, flash)
	a.mu.Lock()
	a.sparseIdx = (a.sparseIdx + 1) % len(a.sparseBufs)
	sparse := sparsePixelsInto(rgba, a.sparseBufs[a.sparseIdx])
	a.sparseBufs[a.sparseIdx] = sparse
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
	dw, dh, _ := a.decodeSizeLocked()
	res := fmt.Sprintf("%dx%d", dw, dh)
	if a.resMode == resNative {
		res = "NATIVE " + res
	}
	if pw, ph := a.displaySizeLocked(); pw != dw || ph != dh {
		res += fmt.Sprintf(" disp%dx%d", pw, ph)
	}
	if a.srcW > 0 {
		res += fmt.Sprintf(" src%dx%d", a.srcW, a.srcH)
	}
	dec := strings.ToUpper(a.decodeMode)
	if dec == "" {
		dec = "SW"
	}
	line := fmt.Sprintf("%s | %s | %s %d/%d fps RX %.1fMB AUD %.1fMB %s | %s%s | %s",
		a.status, hud, res, a.fps.Load(), a.showFps.Load(),
		float64(a.rxBytes.Load())/1048576,
		float64(a.audioB.Load())/1048576, dec, bf, mute, msgKeys)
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
	if *flagRes != 0 && *flagRes != 1080 && *flagRes != 720 {
		logf("-res must be 0 (native), 720 or 1080, got %d", *flagRes)
		os.Exit(2)
	}
	if *flagFps != 30 && *flagFps != 60 {
		logf("-fps must be 30 or 60, got %d", *flagFps)
		os.Exit(2)
	}
	alarms := newHudAlarms()
	alarms.load()
	screenW, screenH := screenSize()
	presentHz := screenRefreshHz()
	logf("primary screen detected: %dx%d @%dHz (decode native; conversion capped at panel rate)",
		screenW, screenH, presentHz)
	a := &app{
		renderer:  r,
		alarms:    alarms,
		hudOn:     *flagHud,
		resMode:   map[int]resMode{0: resNative, 720: res720, 1080: res1080}[*flagRes],
		fps60:     *flagFps == 60,
		screenW:   screenW,
		screenH:   screenH,
		presentHz: presentHz,
		status:    msgConnecting,
		frameCh:   make(chan *videoFrame, 1),
		freeCh:    make(chan []byte, 4),
		restart:   make(chan struct{}, 1),
		quit:      make(chan struct{}),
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
	var last, lastShown int64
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
			shown := a.presented.Load()
			a.showFps.Store(shown - lastShown)
			lastShown = shown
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
	activeLadder = detectDecodeLadder(ffmpeg)
	mode := activeLadder[0]
	var lastStall time.Time // last heavy-size stall (v11 resync)
	for {
		select {
		case <-a.quit:
			return
		default:
		}
		framesBefore := a.frames.Load()
		a.mu.Lock()
		a.decodeMode = mode
		a.mu.Unlock()
		err := a.session(ffmpeg, mode)
		select {
		case <-a.quit:
			return
		default:
		}
		gotFrames := a.frames.Load() > framesBefore
		degraded := false
		if !a.intended.Load() {
			// A session that stalls must not reconnect with the
			// settings that just failed (v6: 1080p60 on the
			// N3450 stuttered, the tee queue filled, the session
			// was torn down and reconnected identically because
			// escalation only ran with zero frames -- the
			// user's "disconnect/reconnect" loop). Degrade the
			// ladder instead. No bytes at all = goggles not
			// sending; changing decode settings cannot help.
			reason := sessionReason(err)
			var action, statusMsg string
			// v11: a first stall at a heavy native size
			// resyncs at the same size instead of shedding
			// to 720 (the user's 864p-shows-720 report);
			// only a repeat stall within 20 s degrades.
			allowResync := time.Since(lastStall) > 20*time.Second
			a.mu.Lock()
			mode, a.resMode, a.fps60, action, statusMsg = escalate(
				mode, a.resMode, a.fps60, reason,
				a.rxBytes.Load(), gotFrames, a.heavyLocked(),
				allowResync)
			if action != "" {
				a.overlay = nil
				a.dirty = true
				degraded = true
				if statusMsg != "" {
					a.lastErr = statusMsg
				}
			}
			a.mu.Unlock()
			if reason == "stalled" || reason == "decoder-stalled" {
				lastStall = time.Now()
			}
			if action != "" {
				logf("session %s (RX %d bytes, frames +%d); %s",
					reason, a.rxBytes.Load(),
					a.frames.Load()-framesBefore, action)
			}
		}
		if err != nil && !degraded {
			a.mu.Lock()
			a.lastErr = err.Error()
			a.dirty = true
			a.mu.Unlock()
		}
		a.setStatus(msgReconnecting)
		logf("session ended: %v (RX %d bytes, frames +%d); reconnecting",
			err, a.rxBytes.Load(), a.frames.Load()-framesBefore)
		delay := 2 * time.Second
		if a.intended.Swap(false) || degraded {
			// R/T key or auto-degrade: reconnect at once so the
			// lighter settings take over without a 2 s hole.
			delay = 300 * time.Millisecond
		}
		select {
		case <-a.quit:
			return
		case <-a.restart:
		case <-time.After(delay):
		}
	}
}

// sessionError carries a machine-readable failure reason so the
// session loop can degrade the right knob; Error() stays the
// human status text.
type sessionError struct {
	reason string // nodata | noframe | stalled | decoder-stalled
	msg    string
}

func (e *sessionError) Error() string { return e.msg }

func sessionReason(err error) string {
	if se, ok := err.(*sessionError); ok {
		return se.reason
	}
	return ""
}

// escalate decides the next decode attempt after a failed
// session. Pure for tests.
//
// noframe (bytes, zero frames): the decoder chain itself is
// stuck, so HW -> software first, then resolution, then fps.
// stalled / decoder-stalled (frames arrived, then the pipeline
// could not keep up -- the N3450 heavy-size case): shed load in
// order above-720p -> 720p -> 30 fps -> software decode, so the
// reconnect is always lighter than the session that failed.
// nodata / clean ends never degrade: the goggles not sending
// is not a PC load problem.
// hwLadder is the decode-path order (v13). v12 used
// -hwaccel auto and escalated straight to software when the
// session stalled; on the N3450 software HEVC 864p is ~41 fps
// (the user's stutter video, status SW). One HW path failing
// must not lose hardware decode entirely: try each explicit
// path before software. "" = software decode.
var hwLadder = []string{"qsv", "d3d11va", "dxva2", ""}

// detectDecodeLadder auto-detects which GPU hardware decode
// paths this machine's ffmpeg actually offers (-hwaccels),
// keeping the preference order above and always ending in
// software. Blindly trying qsv on a non-Intel GPU (or
// d3d11va where the driver lacks HEVC) wastes a stall cycle
// per dead path before reaching one that works; detection
// is logged so the status/log show what was found. Parse
// failure falls back to the full ladder (previous behaviour).
func detectDecodeLadder(ffmpeg string) []string {
	out, err := exec.Command(ffmpeg, "-hide_banner", "-hwaccels").Output()
	if err != nil {
		logf("hwaccel detect failed (%v); trying full ladder %v", err, hwLadder)
		return hwLadder
	}
	avail := map[string]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		avail[strings.TrimSpace(line)] = true
	}
	var ladder []string
	for _, m := range hwLadder {
		if m == "" || avail[m] {
			ladder = append(ladder, m)
		}
	}
	if len(ladder) == 0 {
		ladder = []string{""}
	}
	logf("GPU hw decode detected: %v (ffmpeg -hwaccels)", ladder)
	return ladder
}

// activeLadder is set once at startup from detection; tests
// use the full hwLadder default.
var activeLadder = hwLadder

func nextDecodeMode(cur string) string {
	for i, m := range activeLadder {
		if m == cur && i+1 < len(activeLadder) {
			return activeLadder[i+1]
		}
	}
	return ""
}

func decodeModeName(m string) string {
	if m == "" {
		return "software"
	}
	return strings.ToUpper(m)
}

func escalate(dec string, mode resMode, fps60 bool, reason string, rxBytes int64, gotFrames, effHeavy, allowResync bool) (string, resMode, bool, string, string) {
	// v12 user rule: whatever resolution and frame rate
	// come in, use exactly that. Escalation NEVER changes
	// mode or fps60; v13 walks the HW ladder
	// (qsv -> d3d11va -> dxva2 -> software) at the same
	// native size/rate, plus resyncing to dump a backlog.
	switch reason {
	case "noframe":
		if rxBytes < 256*1024 {
			return dec, mode, fps60, "", ""
		}
		if dec != "" {
			next := nextDecodeMode(dec)
			return next, mode, fps60, "retrying " + decodeModeName(next) + " decode (same native size/rate)", ""
		}
	case "stalled", "decoder-stalled":
		if allowResync {
			return dec, mode, fps60, "resyncing at same native size/rate (dumping backlog)", msgResyncNative
		}
		if dec != "" {
			next := nextDecodeMode(dec)
			return next, mode, fps60, "retrying " + decodeModeName(next) + " decode at same native size/rate", msgResyncNative
		}
		return dec, mode, fps60, "resyncing at same native size/rate (dumping backlog)", msgResyncNative
	}
	return dec, mode, fps60, "", ""
}

// teeQueueLimit bounds the video tee queue by bytes. The
// bound IS the steady-state delay whenever the decoder runs
// at or below realtime: the queue stays full and the picture
// sits that many bytes behind the live edge (v7 8 MiB ~2.7 s
// at 25 Mbps, v10 2 MiB ~0.7 s; the user still measured
// ~1 s total on v10 at the degraded 720p). v11 drops it to
// 768 KiB (~0.25 s at 25 Mbps) so a marginal decoder
// resyncs/degrades sooner instead of lagging further, with
// a startup grace: during the first teeGrace after the
// decoders start, the pre-roll flush and ffmpeg probing
// burst may exceed the bound up to teeHardLimit without
// tripping a stall -- otherwise the flush itself fills the
// queue and the next chunk degrades the native size before
// decoding even begins.
const (
	teeQueueLimit = 1536 << 10
	teeQueueLow   = 384 << 10
	teeHardLimit  = 4 << 20
	teeGrace      = 3 * time.Second
)

func teeStalled(queued int64, chunkLen int, age time.Duration) bool {
	if queued <= 0 {
		return false
	}
	if queued+int64(chunkLen) > teeHardLimit {
		return true
	}
	if age < teeGrace {
		return false
	}
	return queued+int64(chunkLen) > teeQueueLimit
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
	// Probe bounds: 1M (v5) -> 500k (v10) -> 200k/100k
	// (v11) plus -max_delay 0. Probing is not just startup
	// latency: frames that arrive during probing are
	// already old when output starts, and a decoder running
	// at realtime never drains that backlog, so the probe
	// window becomes permanent delay. Host drip test
	// (synthetic 1536x864@120 HEVC+AAC TS over a pipe at
	// realtime rate): first-frame lag 0.30 s at 500k/500k
	// -> 0.12 s at 200k/100k, identical video frame count
	// and audio PCM bytes. Still no nobuffer (v5).
	return []string{"-hide_banner", "-loglevel", "warning",
		"-fflags", "discardcorrupt", "-flags", "low_delay",
		"-probesize", "1000000", "-analyzeduration", "1000000",
		"-max_delay", "0"}
}

// videoFFmpegArgs: w/h are the DISPLAY size (v16: source
// fitted into the screen); decode itself is always at the
// native source resolution and rate. Frame dropping and
// scaling happen BEFORE hwdownload so only panel-rate,
// panel-size frames cross to the CPU: QSV does framerate
// conversion + scale on the GPU (vpp_qsv, the Frigate
// preset graph), d3d11va/dxva2/software drop with the fps
// filter first (fps passes hardware frames through; v13's
// failure was format=bgra conversion of qsv surfaces, not
// the fps filter). v15 downloaded all 120 fps as NV12
// (~239 MB/s at 864p) and converted 864p60 to BGRA
// (~318 MB/s pipe) for a 1109x624 window -- the N3450 ran
// below realtime and the tee queue dropped ~1.1 MiB every
// ~5.5 s (user log 20261218-014308).
// hwOutputFormat pins the hardware surface format per decode
// path so hwdownload has a defined source (v15; v13 omitted
// it and the qsv graph could not convert to bgra at all).
func hwOutputFormat(decMode string) string {
	switch decMode {
	case "qsv":
		return "qsv"
	case "d3d11va":
		return "d3d11"
	case "dxva2":
		return "dxva2_vld"
	}
	return ""
}

func videoFFmpegArgs(w, h, presentHz int, decMode string, native bool) []string {
	args := ffmpegInputArgs()
	if decMode != "" {
		args = append(args, "-hwaccel", decMode,
			"-hwaccel_output_format", hwOutputFormat(decMode))
	} else {
		// Software last resort: skip the deblocking loop
		// filter (small quality cost, real speed on the
		// N3450) and let ffmpeg use every core.
		args = append(args, "-threads", "0", "-skip_loop_filter", "all")
	}
	if presentHz < 24 || presentHz > 240 {
		presentHz = 60
	}
	var vf string
	switch decMode {
	case "qsv":
		vf = fmt.Sprintf("vpp_qsv=framerate=%d:w=%d:h=%d:format=nv12,hwdownload,format=nv12,format=bgra",
			presentHz, w, h)
	case "d3d11va", "dxva2":
		vf = fmt.Sprintf("fps=%d,hwdownload,format=nv12,scale=%d:%d:flags=fast_bilinear,format=bgra",
			presentHz, w, h)
	default:
		vf = fmt.Sprintf("fps=%d,scale=%d:%d:flags=fast_bilinear,format=bgra",
			presentHz, w, h)
	}
	return append(args, "-filter_threads", "4", "-i", "pipe:0",
		"-map", "0:v:0", "-an", "-vf", vf,
		"-fps_mode", "passthrough",
		"-flush_packets", "1",
		"-f", "rawvideo", "pipe:1")
}

func audioFFmpegArgs() []string {
	return append(ffmpegInputArgs(), "-i", "pipe:0",
		"-map", "0:a:0?", "-vn",
		"-af", "aresample=async=1:first_pts=0",
		"-flush_packets", "1",
		"-f", "s16le", "-ac", "2", "-ar", "48000", "pipe:1")
}

// decoderSet is the pair of ffmpeg decoders (video BGRA +
// audio PCM) plus their tee queues for one session. It is
// started lazily: in NATIVE mode the session pre-rolls until
// the SPS source size is known, because raw BGRA frames have
// no header and Go must know the frame size up front.
type decoderSet struct {
	vcmd, acmd  *exec.Cmd
	done        chan struct{}
	sink        audioSink
	vq, aq      chan []byte
	vQueued     atomic.Int64
	vPeak       atomic.Int64
	aqDrops     atomic.Int64
	dropped     atomic.Int64
	lastDropLog atomic.Int64
	startedAt   time.Time // for the tee startup grace (v11)
}

func (a *app) startDecoders(ffmpeg string, decMode string, w, h int, native bool) (*decoderSet, error) {
	d := &decoderSet{done: make(chan struct{}), startedAt: time.Now()}
	dw, dh := a.displaySize()
	vcmd := exec.Command(ffmpeg, videoFFmpegArgs(dw, dh, a.presentHz, decMode, native)...)
	acmd := exec.Command(ffmpeg, audioFFmpegArgs()...)
	hideConsole(vcmd)
	hideConsole(acmd)
	vin, err := vcmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	vout, err := vcmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	ain, err := acmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	aout, err := acmd.StdoutPipe()
	if err != nil {
		return nil, err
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
		return nil, err
	}
	d.vcmd = vcmd
	if err := acmd.Start(); err != nil {
		_ = vcmd.Process.Kill()
		_ = vcmd.Wait()
		return nil, err
	}
	d.acmd = acmd
	go a.videoReader(vout, d.done, dw, dh)
	d.sink = startAudio(a)
	go a.audioReader(aout, d.sink, d.done)
	// Tee queues: bounded by bytes (teeQueueLimit), not chunk
	// count, so bursts are absorbed instead of reconnecting;
	// sustained overload trips the bound and the session loop
	// auto-degrades instead of buffering unbounded latency.
	d.vq = make(chan []byte, 1024)
	// Audio queue deeper than v9's 128 chunks: dropping a TS
	// chunk for audio only corrupts the AAC PES sequence and
	// ffmpeg discards audio until it resyncs, which reads as
	// "no sound" while video plays. 512 chunks absorbs the
	// audio decoder's probe/startup lag; drops are counted
	// and logged at session end.
	d.aq = make(chan []byte, 512)
	go pipeWriter(vin, d.vq, d.done, func(n int) { d.vQueued.Add(-int64(n)) })
	go pipeWriter(ain, d.aq, d.done, nil)
	a.mu.Lock()
	a.sessionW, a.sessionH = w, h
	a.decoding = true
	a.mu.Unlock()
	logf("decoders started: decode %dx%d native=%v display %dx%d path=%s presentCap=%dHz", w, h, native, dw, dh, decodeModeName(decMode), a.presentHz)
	return d, nil
}

func (d *decoderSet) stop() {
	logf("video tee queue peak %.1f MiB (limit %d KiB), audio tee drops %d",
		float64(d.vPeak.Load())/1048576, teeQueueLimit>>10, d.aqDrops.Load())
	close(d.done)
	if d.sink != nil {
		d.sink.Close()
	}
	for _, cmd := range []*exec.Cmd{d.vcmd, d.acmd} {
		if cmd != nil && cmd.Process != nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}
}

// enqueue tees one TS chunk to both decoders. v15: it never
// fails the session for lag. Over the byte bound it drops
// the oldest queued chunks down to the low-water mark and
// jumps to the live edge (HEVC intra-refresh repairs the
// picture; AAC resyncs on the next PES) -- v13 returned
// false here, the session tore down and reconnected, and a
// decoder running below realtime looped disconnects forever.
// Returns false only if the chunk itself cannot be queued
// after draining (should not happen; kept for the caller).
func (d *decoderSet) enqueue(chunk []byte) bool {
	if d.vQueued.Load()+int64(len(chunk)) > teeQueueLimit {
		var dropped int64
		for d.vQueued.Load() > teeQueueLow {
			select {
			case old := <-d.vq:
				d.vQueued.Add(-int64(len(old)))
				dropped += int64(len(old))
			default:
				goto drained
			}
		}
	drained:
		if dropped > 0 {
			d.dropped.Add(dropped)
			if last := d.lastDropLog.Load(); time.Since(time.Unix(0, last)) > 5*time.Second {
				d.lastDropLog.Store(time.Now().UnixNano())
				logf("decoder behind: dropped %d TS bytes to live edge (total %.1f MiB), no reconnect",
					dropped, float64(d.dropped.Load())/1048576)
			}
		}
		// Audio queue: drop oldest half too, so sound does
		// not lag seconds behind the jumped picture.
		for len(d.aq) > 128 {
			select {
			case <-d.aq:
				d.aqDrops.Add(1)
			default:
				goto audioDrained
			}
		}
	audioDrained:
	}
	q := d.vQueued.Add(int64(len(chunk)))
	for {
		p := d.vPeak.Load()
		if q <= p || d.vPeak.CompareAndSwap(p, q) {
			break
		}
	}
	select {
	case d.vq <- chunk:
	default:
		d.vQueued.Add(-int64(len(chunk)))
		d.dropped.Add(int64(len(chunk)))
	}
	select {
	case d.aq <- chunk:
	default:
		d.aqDrops.Add(1)
	}
	return true
}

// Native pre-roll bounds: wait for the SPS before starting
// the decoders, but never hold the stream hostage -- no SPS
// in 2 s / 2 MiB (air unit not linked yet) starts scaled
// 720p, and a later SPS restarts once at the native size.
const (
	preRollTimeout = 2 * time.Second
	preRollLimit   = 2 << 20
)

// session runs one connection: HTTP TS in, ffmpeg video+audio out.
func (a *app) session(ffmpeg string, decMode string) error {
	a.setStatus(msgConnecting)
	a.rxBytes.Store(0)
	a.audioB.Store(0)
	gen0 := a.restartGen.Load()
	start := time.Now()
	a.lastRx.Store(0)
	a.lastFrm.Store(0)
	framesBefore := a.frames.Load()
	a.mu.Lock()
	a.decoding = false
	a.sessionW, a.sessionH = 0, 0
	// Keep the last confirmed source size across sessions
	// (v10): v9 cleared it here, so a late SPS restarted
	// every session (fallback 720p -> SPS -> restart ->
	// cleared again) -- the flicker / no-sound / huge-delay
	// loop Dot flagged. A stale size only matters if the
	// air unit changed mode while disconnected; the first
	// SPS of this session then differs and restarts once at
	// the correct size.
	a.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	a.cancel = cancel
	a.mu.Unlock()
	defer func() {
		cancel()
		a.mu.Lock()
		a.cancel = nil
		a.decoding = false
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
	logf("connecting %s (decode %s)", *flagURL, decodeModeName(decMode))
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

	scanner := newTSScanner(a.onHudPayload, a.onSourceSize)
	var dec *decoderSet
	defer func() {
		if dec != nil {
			dec.stop()
		}
	}()
	// startNow starts the decoders at the current mode's size
	// and flushes the pre-roll buffer into them as one chunk
	// (no keyframe is lost to the SPS wait).
	var preRoll []byte
	startNow := func() error {
		a.mu.Lock()
		w, h, known := a.decodeSizeLocked()
		native := a.resMode == resNative && known
		a.mu.Unlock()
		d, err := a.startDecoders(ffmpeg, decMode, w, h, native)
		if err != nil {
			return err
		}
		dec = d
		if len(preRoll) > 0 {
			chunk := preRoll
			preRoll = nil
			if !dec.enqueue(chunk) {
				return &sessionError{reason: "decoder-stalled", msg: msgStalled}
			}
		}
		return nil
	}
	// Manual modes and NATIVE with a remembered source size
	// know their size up front: no pre-roll, decoders (and
	// sound) start with the first bytes. Pre-roll only when
	// no SPS was ever seen.
	a.mu.Lock()
	_, _, known := a.decodeSizeLocked()
	manual := a.resMode != resNative || known
	a.mu.Unlock()
	if manual {
		if err := startNow(); err != nil {
			return err
		}
	}
	preRollDeadline := time.Now().Add(preRollTimeout)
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
				if a.restartGen.Load() != gen0 {
					// New native size: this chunk belongs
					// to the next session. Feeding it to
					// the old-size decoder mis-slices raw
					// BGRA frames (garbled flicker).
					return fmt.Errorf("source size changed, restarting at native size")
				}
				if dec == nil {
					preRoll = append(preRoll, chunk...)
					// Start as soon as THIS session's SPS is
					// known (not a stale size from before),
					// or when the pre-roll bounds hit.
					if scanner.srcW > 0 || len(preRoll) >= preRollLimit ||
						time.Now().After(preRollDeadline) {
						if scanner.srcW == 0 {
							logf("native pre-roll: no SPS in %d bytes, starting scaled 720p fallback",
								len(preRoll))
						}
						if err := startNow(); err != nil {
							return err
						}
					}
				} else if !dec.enqueue(chunk) {
					return &sessionError{
						reason: "decoder-stalled",
						msg:    msgStalled,
					}
				}
			}
		}
		if rerr != nil {
			scanner.flush()
			return fail(rerr)
		}
		// A silent stream (bytes stopped during pre-roll)
		// still starts the fallback decoders at the deadline
		// if reads keep returning; a fully silent stream is
		// ended by the nodata watchdog instead.
		if dec == nil && time.Now().After(preRollDeadline) && a.rxBytes.Load() > 0 {
			logf("native pre-roll: deadline, starting scaled 720p fallback")
			if err := startNow(); err != nil {
				return err
			}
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

func (a *app) videoReader(r io.Reader, done chan struct{}, w, h int) {
	frameSize := w * h * 4
	for {
		pix := a.frameBuffer(frameSize)
		if _, err := io.ReadFull(r, pix); err != nil {
			a.recycle(pix)
			return
		}
		// v13: no compositing here. The reader used to blend
		// the HUD into every decoded frame, including frames
		// the 60 Hz window timer then discarded unseen.
		// Paint composites only the frame it actually shows
		// (once, under the lock -- Dot v7/v9 sparse race).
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

func (a *app) audioReader(r io.Reader, sink audioSink, done chan struct{}) {
	buf := make([]byte, 3840) // 20 ms of 48 kHz stereo s16le (v11: was 100 ms)
	for {
		n, err := io.ReadFull(r, buf)
		if n > 0 {
			if a.audioB.Add(int64(n)) == int64(n) {
				logf("first audio PCM from decoder")
			}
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
