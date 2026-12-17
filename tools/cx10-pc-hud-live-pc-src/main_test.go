package main

import (
	"encoding/binary"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// encodeHudCurrent builds a minimal current-layout hud_v1 payload.
func encodeHudCurrent() []byte {
	var b []byte
	flag := func(v bool) {
		if v {
			b = append(b, 1)
		} else {
			b = append(b, 0)
		}
	}
	u32 := func(v uint32) { b = binary.LittleEndian.AppendUint32(b, v) }
	frac := func(f float32) { u32(math.Float32bits(f)) }
	text := func(s string) {
		b = binary.LittleEndian.AppendUint16(b, uint16(len(s)))
		b = append(b, s...)
	}
	flag(true)  // enabled
	flag(true)  // details
	flag(false) // showStatus
	u32(0)      // theme
	text("READY")
	for i := 0; i < 2; i++ {
		flag(true) // visible
		flag(i == 0)
		flag(true)
		flag(true)  // armed
		flag(false) // primaryBlinkDim
		for j := 0; j < 8; j++ {
			frac(0.5)
		}
		text("16.8")
		text("V")
		text("3.5")
		text("A")
		text("ARMED")
		text("SNR")
		text("PWR")
		text("detail1")
		text("detail2")
	}
	flag(false)                                // simulated
	b = binary.LittleEndian.AppendUint16(b, 0) // metrics
	b = append(b, 10)                          // textScale
	for i := 0; i < 2; i++ {
		text("tail1")
		text("tail2")
		text("")    // recFailed
		text("")    // stateOld
		flag(true)  // recording
		flag(true)  // recDot
		flag(false) // wifi
		flag(false) // debug
		frac(1)     // armFront
		for j := 0; j < 7; j++ {
			b = append(b, 0) // alerts
		}
	}
	b = append(b, 0) // arenaStyle canopy
	return b
}

func encodePacket(hud []byte) []byte {
	grid := make([]byte, 53*20*2)
	grid[0] = 'A'
	clock := "22:47"
	p := make([]byte, 36)
	copy(p, "CX10HUD1")
	p[8] = 1
	p[9] = 3 // osdFresh + bfEnabled
	binary.LittleEndian.PutUint32(p[12:], 42)
	binary.LittleEndian.PutUint64(p[16:], 123456)
	binary.LittleEndian.PutUint32(p[24:], uint32(len(hud)))
	binary.LittleEndian.PutUint32(p[28:], uint32(len(grid)))
	binary.LittleEndian.PutUint16(p[32:], uint16(len(clock)))
	p = append(p, hud...)
	p = append(p, grid...)
	p = append(p, clock...)
	return p
}

func TestParseHudPacket(t *testing.T) {
	pkt, err := parseHudPacket(encodePacket(encodeHudCurrent()), 1000)
	if err != nil {
		t.Fatal(err)
	}
	if pkt.sequence != 42 || !pkt.osdFresh || !pkt.bfEnabled || pkt.clock != "22:47" {
		t.Fatalf("header mismatch: %+v", pkt)
	}
	if pkt.hud.panels[0].primary != "16.8" || !pkt.hud.panels[0].recording ||
		pkt.hud.panels[0].recordingText != "REC" {
		t.Fatalf("panel mismatch: %+v", pkt.hud.panels[0])
	}
	if pkt.grid == nil || pkt.grid[0] != 'A' {
		t.Fatal("grid missing")
	}
	bad := encodePacket(encodeHudCurrent())
	bad[0] = 'X'
	if _, err := parseHudPacket(bad, 0); err == nil {
		t.Fatal("bad magic accepted")
	}
}

func tsPacket(pid int, pusi bool, payload []byte) []byte {
	p := make([]byte, 188)
	for i := range p {
		p[i] = 0xff
	}
	p[0] = 0x47
	p[1] = byte(pid >> 8)
	if pusi {
		p[1] |= 0x40
	}
	p[2] = byte(pid)
	// adaptation field stuffing so payload ends at 188
	afLen := 183 - len(payload)
	p[3] = 0x30 // adaptation + payload
	p[4] = byte(afLen)
	copy(p[5+afLen:], payload)
	return p
}

func pes(streamID byte, pts90k int64, payload []byte) []byte {
	pesLen := 3 + 5 + len(payload)
	h := []byte{0, 0, 1, streamID, byte(pesLen >> 8), byte(pesLen), 0x80, 0x80, 5}
	v := pts90k
	h = append(h,
		byte(0x20|((v>>30)&7)<<1|1),
		byte(v>>22),
		byte(((v>>15)&0x7f)<<1|1),
		byte(v>>7),
		byte((v&0x7f)<<1|1))
	return append(h, payload...)
}

func TestTSScannerHud(t *testing.T) {
	payload := encodePacket(encodeHudCurrent())
	full := pes(0xBD, 90000, payload) // PTS 1 s
	var got [][]byte
	var gotPTS int64
	s := newTSScanner(func(p []byte, pts int64) {
		got = append(got, p)
		gotPTS = pts
	}, nil)
	// Split PES across TS packets.
	s.feed(tsPacket(hudPID, true, full[:100]))
	s.feed(tsPacket(0x100, true, pes(0xE0, 90000, []byte{1, 2, 3})))
	for rest := full[100:]; len(rest) > 0; {
		n := 180
		if n > len(rest) {
			n = len(rest)
		}
		s.feed(tsPacket(hudPID, false, rest[:n]))
		rest = rest[n:]
	}
	s.flush()
	if len(got) != 1 {
		t.Fatalf("hud packets = %d", len(got))
	}
	if string(got[0]) != string(payload) {
		t.Fatal("payload mismatch")
	}
	if gotPTS != 1000000 {
		t.Fatalf("pts = %d us", gotPTS)
	}
	if s.videoPTS != 1000000 {
		t.Fatalf("video pts = %d", s.videoPTS)
	}
}

func TestRenderAndComposite(t *testing.T) {
	r, err := newRenderer()
	if err != nil {
		t.Fatal(err)
	}
	pkt, err := parseHudPacket(encodePacket(encodeHudCurrent()), 0)
	if err != nil {
		t.Fatal(err)
	}
	rgba := r.renderLive(frameW, frameH, pkt, true, "status")
	sparse := sparsePixels(rgba)
	if len(sparse) < 1000 {
		t.Fatalf("overlay too empty: %d px", len(sparse))
	}
	frame := make([]byte, frameW*frameH*4)
	compositeBGRA(frame, sparse)
	nonzero := 0
	for _, v := range frame {
		if v != 0 {
			nonzero++
		}
	}
	if nonzero == 0 {
		t.Fatal("composite produced nothing")
	}
	// Waiting state still renders the status strip.
	rgba = r.renderLive(frameW, frameH, nil, false, "waiting")
	if len(sparsePixels(rgba)) == 0 {
		t.Fatal("waiting overlay empty")
	}
}

func TestResolutionNativeAndCycle(t *testing.T) {
	// NATIVE before any SPS: 720 fallback, not known.
	a := &app{resMode: resNative, status: "live",
		alarms: newHudAlarms(),
		freeCh: make(chan []byte, 4), restart: make(chan struct{}, 1)}
	if w, h := a.resolution(); w != 1280 || h != 720 {
		t.Fatalf("NATIVE unknown source = %dx%d, want 1280x720 fallback", w, h)
	}
	// SPS during pre-roll (decoders not started): size becomes
	// native, no restart (buffered TS flushes into decoders
	// started at this size).
	a.onSourceSize(1536, 864)
	if w, h := a.resolution(); w != 1536 || h != 864 {
		t.Fatalf("NATIVE 864p = %dx%d, want 1536x864", w, h)
	}
	select {
	case <-a.restart:
		t.Fatal("restart on SPS during pre-roll")
	default:
	}
	if line := a.statusLine(); !contains(line, "NATIVE 1536x864") ||
		!contains(line, "src1536x864") {
		t.Fatalf("status line missing NATIVE/source: %s", line)
	}
	if !a.heavyLocked() {
		t.Fatal("native 864p must count as heavy for degrade")
	}
	// Decoders running at native 864p; source mode change to
	// 1080p restarts once at the new native size.
	a.decoding = true
	a.sessionW, a.sessionH = 1536, 864
	a.onSourceSize(1920, 1080)
	if w, h := a.resolution(); w != 1920 || h != 1080 {
		t.Fatalf("NATIVE 1080p = %dx%d", w, h)
	}
	select {
	case <-a.restart:
	default:
		t.Fatal("no restart on native source change while decoding")
	}
	a.sessionW, a.sessionH = 1920, 1080
	// R: NATIVE -> manual 720 (size changes, decoding: restart).
	a.overlay = []sparsePixel{{idx: 0, a: 255}}
	a.cycleResolution()
	if a.resMode != res720 {
		t.Fatalf("after R mode=%v want 720", a.resMode)
	}
	if w, h := a.resolution(); w != 1280 || h != 720 {
		t.Fatalf("manual 720 = %dx%d", w, h)
	}
	if a.overlay != nil {
		t.Fatal("overlay not cleared on resolution change")
	}
	select {
	case <-a.restart:
	default:
		t.Fatal("no restart signal on resolution change")
	}
	if !a.intended.Load() {
		t.Fatal("intended-restart flag not set")
	}
	// Manual mode: source change never restarts (ffmpeg scales).
	a.sessionW, a.sessionH = 1280, 720
	a.onSourceSize(1536, 864)
	select {
	case <-a.restart:
		t.Fatal("restart on source change in manual mode")
	default:
	}
	// R: 720 -> manual 1080; R: 1080 -> NATIVE (864p source).
	a.cycleResolution()
	if w, h := a.resolution(); w != 1920 || h != 1080 {
		t.Fatalf("manual 1080 = %dx%d", w, h)
	}
	<-a.restart
	a.sessionW, a.sessionH = 1920, 1080
	a.cycleResolution()
	if a.resMode != resNative {
		t.Fatalf("after RRR mode=%v want NATIVE", a.resMode)
	}
	if w, h := a.resolution(); w != 1536 || h != 864 {
		t.Fatalf("NATIVE again = %dx%d, want 1536x864", w, h)
	}
	<-a.restart
	// R before decoders start: mode flips, no restart signal.
	b := &app{resMode: resNative, alarms: newHudAlarms(),
		restart: make(chan struct{}, 1), freeCh: make(chan []byte, 4)}
	b.onSourceSize(1536, 864)
	b.cycleResolution() // -> manual 720, not decoding
	select {
	case <-b.restart:
		t.Fatal("restart on R before decoders started")
	default:
	}
	// Buffer recycling reuses an exact-size buffer only.
	buf := make([]byte, 1536*864*4)
	a.recycle(buf)
	if got := a.frameBuffer(1536 * 864 * 4); &got[0] != &buf[0] {
		t.Fatal("frame buffer not recycled")
	}
	a.recycle(buf)
	if got := a.frameBuffer(1280 * 720 * 4); len(got) != 1280*720*4 {
		t.Fatal("wrong-size buffer handed out")
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestParseHudPacketV2TrickSection(t *testing.T) {
	// r115 packet v2: trick section after the clock must not break
	// HUD parsing (trick effects are not drawn by this viewer yet).
	p := encodePacket(encodeHudCurrent())
	p[8] = 2
	p[9] |= 8 // trick present
	trick := []byte("trick-section-placeholder")
	p[34] = byte(len(trick))
	p[35] = byte(len(trick) >> 8)
	p = append(p, trick...)
	pkt, err := parseHudPacket(p, 0)
	if err != nil {
		t.Fatal(err)
	}
	if pkt.sequence != 42 || pkt.clock != "22:47" || pkt.hud == nil {
		t.Fatalf("v2 header mismatch: %+v", pkt)
	}
	// Truncated trick section is still rejected.
	if _, err := parseHudPacket(p[:len(p)-1], 0); err == nil {
		t.Fatal("truncated v2 packet accepted")
	}
}

func TestWatchdogReason(t *testing.T) {
	start := time.Unix(1000, 0)
	// Accepted but nothing sent: nodata after 4 s, not before.
	if r := watchdogReason(start.Add(3*time.Second), start,
		time.Time{}, time.Time{}, 0); r != "" {
		t.Fatalf("early nodata: %q", r)
	}
	if r := watchdogReason(start.Add(5*time.Second), start,
		time.Time{}, time.Time{}, 0); r != "nodata" {
		t.Fatalf("want nodata, got %q", r)
	}
	// Bytes flowing, no frame after 6 s: noframe.
	rx := start.Add(6500 * time.Millisecond)
	if r := watchdogReason(start.Add(7*time.Second), start, rx,
		time.Time{}, 0); r != "noframe" {
		t.Fatalf("want noframe, got %q", r)
	}
	// Frames then stall >5 s.
	frm := start.Add(2 * time.Second)
	if r := watchdogReason(start.Add(8*time.Second), start, rx, frm, 10); r != "stalled" {
		t.Fatalf("want stalled, got %q", r)
	}
	// Healthy.
	if r := watchdogReason(start.Add(3*time.Second), start,
		start.Add(3*time.Second), start.Add(3*time.Second), 100); r != "" {
		t.Fatalf("healthy flagged: %q", r)
	}
}

func TestEscalate(t *testing.T) {
	// No bytes / clean end: decoder change cannot help.
	if hw, mode, fps, act, _ := escalate(true, resNative, true, "nodata", 0, false, true, true); !hw || mode != resNative || !fps || act != "" {
		t.Fatalf("nodata escalated: %v %v %v %q", hw, mode, fps, act)
	}
	if _, _, _, act, _ := escalate(true, res1080, true, "", 1<<20, true, true, true); act != "" {
		t.Fatalf("clean end escalated: %q", act)
	}
	// Bytes, no frames: HW -> SW -> manual 720 -> 30 fps -> stop.
	hw, mode, fps, act, _ := escalate(true, resNative, true, "noframe", 1<<20, false, true, true)
	if hw || mode != resNative || !fps || act == "" {
		t.Fatalf("hw->sw: %v %v %v %q", hw, mode, fps, act)
	}
	hw, mode, fps, act, _ = escalate(hw, mode, fps, "noframe", 1<<20, false, true, true)
	if hw || mode != res720 || !fps || act == "" {
		t.Fatalf("NATIVE-heavy->manual720: %v %v %v %q", hw, mode, fps, act)
	}
	hw, mode, fps, act, _ = escalate(hw, mode, fps, "noframe", 1<<20, false, false, true)
	if hw || mode != res720 || fps || act == "" {
		t.Fatalf("60->30: %v %v %v %q", hw, mode, fps, act)
	}
	if _, _, _, act, _ = escalate(false, res720, false, "noframe", 1<<20, false, false, true); act != "" {
		t.Fatalf("escalated past 720/30/SW: %q", act)
	}
	// Stall at a heavy native size, first time (v11): resync
	// at the SAME native size, dumping the backlog -- one
	// stall must not shed the 864p the user asked for (the
	// v10 status line showed 1280x720 src1536x864).
	hw, mode, fps, act, msg := escalate(true, resNative, false, "decoder-stalled", 1<<20, true, true, true)
	if !hw || mode != resNative || fps || act == "" || msg != msgResyncNative {
		t.Fatalf("first stall must resync native: %v %v %v %q %q", hw, mode, fps, act, msg)
	}
	// Repeat stall within the resync window: degrade to
	// manual 720 (override, never let NATIVE pick the heavy
	// size again and loop), reason shown in the status line.
	hw, mode, fps, act, msg = escalate(hw, mode, fps, "decoder-stalled", 1<<20, true, true, false)
	if !hw || mode != res720 || fps || act == "" || msg != msgDegraded720 {
		t.Fatalf("repeat stall NATIVE-heavy->manual720: %v %v %v %q %q", hw, mode, fps, act, msg)
	}
	hw, mode, fps, act, _ = escalate(hw, mode, true, "stalled", 1<<20, true, false, false)
	if !hw || mode != res720 || fps || act == "" {
		t.Fatalf("stall 60->30: %v %v %v %q", hw, mode, fps, act)
	}
	hw, mode, fps, act, _ = escalate(hw, mode, fps, "decoder-stalled", 1<<20, true, false, false)
	if hw || mode != res720 || fps || act == "" {
		t.Fatalf("stall hw->sw: %v %v %v %q", hw, mode, fps, act)
	}
	if _, _, _, act, _ = escalate(false, res720, false, "stalled", 1<<20, true, false, false); act != "" {
		t.Fatalf("stall escalated past floor: %q", act)
	}
}

func TestTeeStalled(t *testing.T) {
	past := teeGrace + time.Second
	// Empty queue never stalls (single huge chunk still passes).
	if teeStalled(0, teeQueueLimit+1, past) {
		t.Fatal("empty queue stalled")
	}
	if teeStalled(teeQueueLimit-100, 100, past) {
		t.Fatal("at-limit queue stalled")
	}
	if !teeStalled(teeQueueLimit-100, 101, past) {
		t.Fatal("over-limit queue not stalled")
	}
	// v11 startup grace: the pre-roll flush + probing burst
	// may exceed the bound without tripping a stall (that
	// stall degraded native 864p to 720 on v10), but the
	// hard cap always trips.
	if teeStalled(teeQueueLimit, 65536, time.Second) {
		t.Fatal("startup grace queue stalled")
	}
	if !teeStalled(teeHardLimit, 1, time.Second) {
		t.Fatal("hard cap not stalled during grace")
	}
	// v11: 768 KiB cap (~0.25 s at 25 Mbps). The bound is
	// the steady-state delay behind a decoder running at
	// or below realtime (v7 8 MiB ~2.7 s, v10 2 MiB ~0.7 s
	// plus ffmpeg/GDI buffering measured ~1 s by the user).
	if teeQueueLimit != 768<<10 {
		t.Fatalf("teeQueueLimit = %d, want 768 KiB", teeQueueLimit)
	}
}

// v10 late-SPS loop: the source size is remembered across
// sessions, so a session starting native at the remembered
// size does not restart when the (late) SPS confirms the
// same size; only a genuinely different size restarts, and
// restartGen tells the session loop to drop the chunk that
// carried the new SPS instead of feeding the old decoder.
func TestRememberedSourceSizeNoRestartLoop(t *testing.T) {
	a := &app{resMode: resNative, alarms: newHudAlarms(),
		freeCh: make(chan []byte, 4), restart: make(chan struct{}, 1)}
	a.onSourceSize(1536, 864) // first ever SPS, pre-roll
	// Session 2 starts immediately at the remembered size
	// (decoders running) -- late SPS confirms same size.
	a.decoding = true
	a.sessionW, a.sessionH = 1536, 864
	gen := a.restartGen.Load()
	a.onSourceSize(1536, 864)
	select {
	case <-a.restart:
		t.Fatal("restart on same-size SPS confirmation (late-SPS loop)")
	default:
	}
	if a.restartGen.Load() != gen {
		t.Fatal("restartGen bumped on same-size SPS")
	}
	// Genuine mode change: restart once, gen bumps so the
	// triggering chunk is dropped, not mis-sliced.
	a.onSourceSize(1280, 720)
	select {
	case <-a.restart:
	default:
		t.Fatal("no restart on genuine source size change")
	}
	if a.restartGen.Load() != gen+1 {
		t.Fatal("restartGen not bumped on size change")
	}
}

// Session watchdog integration: a server that accepts but sends
// nothing (goggles USB Live OFF / viewer slot taken) must end the
// session with nodata instead of blocking in Body.Read forever --
// the v2 "no picture" failure. Garbage bytes with no decodable
// frame must end with noframe so the loop can escalate the decoder.
func TestSessionWatchdog(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("no host ffmpeg")
	}
	newApp := func() *app {
		return &app{
			hudOn:   true,
			resMode: res720,
			frameCh: make(chan *videoFrame, 2),
			freeCh:  make(chan []byte, 4),
			restart: make(chan struct{}, 1),
			quit:    make(chan struct{}),
		}
	}
	run := func(handler http.HandlerFunc) (error, time.Duration) {
		srv := httptest.NewServer(handler)
		defer srv.Close()
		old := *flagURL
		*flagURL = srv.URL + "/stream.ts"
		defer func() { *flagURL = old }()
		start := time.Now()
		err := newApp().session("ffmpeg", false)
		return err, time.Since(start)
	}

	err, took := run(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	})
	if err == nil || !strings.Contains(err.Error(), msgNoData) {
		t.Fatalf("nodata session err = %v", err)
	}
	if took > 8*time.Second {
		t.Fatalf("nodata took %v", took)
	}

	nullPkt := make([]byte, 188)
	for i := range nullPkt {
		nullPkt[i] = 0xff
	}
	nullPkt[0], nullPkt[1], nullPkt[2], nullPkt[3] = 0x47, 0x1f, 0xff, 0x10
	err, took = run(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		fl := w.(http.Flusher)
		for {
			select {
			case <-r.Context().Done():
				return
			default:
			}
			if _, e := w.Write(nullPkt); e != nil {
				return
			}
			fl.Flush()
			time.Sleep(10 * time.Millisecond)
		}
	})
	if err == nil || !strings.Contains(err.Error(), msgNoFrame) {
		t.Fatalf("noframe session err = %v", err)
	}
	if took > 10*time.Second {
		t.Fatalf("noframe took %v", took)
	}
}

// v5 regression: -fflags nobuffer on a pipe TS input makes
// ffmpeg produce zero video frames and zero audio at every
// resolution (864p included), while the Go HUD scanner still
// draws -- the user's "HUD but no picture". File-input tests
// do not catch it, so pin the args here.
func TestFFmpegArgsNoNobuffer(t *testing.T) {
	for _, args := range [][]string{
		videoFFmpegArgs(1536, 864, 30, true, true),
		videoFFmpegArgs(1920, 1080, 60, true, false),
		videoFFmpegArgs(1280, 720, 30, false, false),
		audioFFmpegArgs(),
	} {
		joined := strings.Join(args, " ")
		if strings.Contains(joined, "nobuffer") {
			t.Fatalf("nobuffer in ffmpeg args: %s", joined)
		}
		if !strings.Contains(joined, "-probesize 200000") ||
			!strings.Contains(joined, "pipe:0") {
			t.Fatalf("probe bound / pipe input missing: %s", joined)
		}
	}
	// Native decode: no scale filter at all (v9). HW path
	// drops frames before hwdownload (v11) so only kept
	// frames are downloaded/converted, never all 120 fps.
	if got := strings.Join(videoFFmpegArgs(1536, 864, 30, true, true), " "); strings.Contains(got, "scale=") ||
		!strings.Contains(got, "fps=30,hwdownload,format=bgra") {
		t.Fatalf("native HW args must fps-drop before hwdownload, no scale: %s", got)
	}
	if got := strings.Join(videoFFmpegArgs(1536, 864, 30, false, true), " "); strings.Contains(got, "hwdownload") ||
		!strings.Contains(got, "fps=30,format=bgra") {
		t.Fatalf("native SW args must not hwdownload: %s", got)
	}
	if got := strings.Join(videoFFmpegArgs(1920, 1080, 60, false, false), " "); !strings.Contains(got, "fps=60,scale=1920:1080") {
		t.Fatalf("1080 fps/scale missing: %s", got)
	}
	if got := strings.Join(videoFFmpegArgs(1280, 720, 30, true, false), " "); !strings.Contains(got, "-hwaccel auto") ||
		!strings.Contains(got, "fps=30,hwdownload,scale=1280:720:flags=fast_bilinear") {
		t.Fatalf("720p30 hwaccel/hwdownload/fast_bilinear missing: %s", got)
	}
	// v11 latency: bounded demuxer queue + passthrough
	// output sync on every video attempt.
	for _, args := range [][]string{
		videoFFmpegArgs(1536, 864, 30, true, true),
		videoFFmpegArgs(1280, 720, 30, false, false),
	} {
		joined := strings.Join(args, " ")
		if !strings.Contains(joined, "-thread_queue_size 4") ||
			!strings.Contains(joined, "-fps_mode passthrough") {
			t.Fatalf("latency args missing: %s", joined)
		}
	}
}

func TestLetterboxRect(t *testing.T) {
	// 1920x1080 frame in the N3450-sized window: full width,
	// centred vertically, never larger than the client area.
	dx, dy, dw, dh := letterboxRect(1100, 700, 1920, 1080)
	if dw != 1100 || dh != 618 || dx != 0 || dy != 41 {
		t.Fatalf("letterbox = %d,%d %dx%d", dx, dy, dw, dh)
	}
	// Tall client: height-bound.
	dx, dy, dw, dh = letterboxRect(800, 1000, 1280, 720)
	if dh != 450 || dw != 800 || dx != 0 || dy != 275 {
		t.Fatalf("letterbox tall = %d,%d %dx%d", dx, dy, dw, dh)
	}
	if _, _, dw, dh := letterboxRect(0, 700, 1920, 1080); dw != 0 || dh != 0 {
		t.Fatalf("letterbox zero client = %dx%d", dw, dh)
	}
}

// Native decode integration: serve a synthetic HEVC TS at a
// non-720/1080 size (640x360) and check the first decoded
// frame is exactly that size -- i.e. the pre-roll found the
// SPS and ffmpeg ran without a scale filter. Skipped when
// the host ffmpeg lacks libx265.
func TestSessionNativeDecode(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("no host ffmpeg")
	}
	dir := t.TempDir()
	tsPath := dir + "/native.ts"
	gen := exec.Command("ffmpeg", "-v", "error",
		"-f", "lavfi", "-i", "testsrc=size=640x360:rate=30:duration=2",
		"-c:v", "libx265", "-x265-params", "log-level=none",
		"-g", "30", "-f", "mpegts", tsPath)
	if out, err := gen.CombinedOutput(); err != nil {
		t.Skipf("cannot generate HEVC TS: %v %s", err, out)
	}
	data, err := os.ReadFile(tsPath)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			fl := w.(http.Flusher)
			for i := 0; i < len(data); i += 188 * 64 {
				e := i + 188*64
				if e > len(data) {
					e = len(data)
				}
				if _, err := w.Write(data[i:e]); err != nil {
					return
				}
				fl.Flush()
			}
			<-r.Context().Done()
		}))
	defer srv.Close()
	old := *flagURL
	*flagURL = srv.URL + "/stream.ts"
	defer func() { *flagURL = old }()
	a := &app{
		hudOn:   true,
		resMode: resNative,
		frameCh: make(chan *videoFrame, 2),
		freeCh:  make(chan []byte, 4),
		restart: make(chan struct{}, 1),
		quit:    make(chan struct{}),
	}
	done := make(chan error, 1)
	go func() { done <- a.session("ffmpeg", false) }()
	select {
	case f := <-a.frameCh:
		if f.w != 640 || f.h != 360 {
			t.Fatalf("native frame = %dx%d, want 640x360", f.w, f.h)
		}
	case err := <-done:
		t.Fatalf("session ended before first frame: %v", err)
	case <-time.After(15 * time.Second):
		t.Fatal("no native frame within 15 s")
	}
	a.restartSession()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("session did not end after cancel")
	}
}
