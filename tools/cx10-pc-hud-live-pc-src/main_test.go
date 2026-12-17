package main

import (
	"encoding/binary"
	"io"
	"math"
	"net"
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
	rgba := r.renderLive(1920, 1080, pkt, true, "status")
	sparse := sparsePixels(rgba)
	if len(sparse) < 1000 {
		t.Fatalf("overlay too empty: %d px", len(sparse))
	}
	frame := make([]byte, 1920*1080*4)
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
	rgba = r.renderLive(1920, 1080, nil, false, "waiting")
	if len(sparsePixels(rgba)) == 0 {
		t.Fatal("waiting overlay empty")
	}
}

func TestResolutionNativeAndCycle(t *testing.T) {
	// Before any SPS: 720 fallback for status/aspect only.
	a := &app{status: "live", alarms: newHudAlarms(),
		quit: make(chan struct{})}
	if w, h := a.resolution(); w != 1280 || h != 720 {
		t.Fatalf("unknown source = %dx%d, want 1280x720 fallback", w, h)
	}
	// SPS sets native size; v14 never restarts for size
	// (SDL letterboxes, overlay re-aspects).
	a.onSourceSize(1536, 864)
	if w, h := a.resolution(); w != 1536 || h != 864 {
		t.Fatalf("864p = %dx%d, want 1536x864", w, h)
	}
	if line := a.statusLine(); !contains(line, "NATIVE") ||
		!contains(line, "src1536x864") {
		t.Fatalf("status line missing NATIVE/source: %s", line)
	}
	a.onSourceSize(1920, 1080)
	if w, h := a.resolution(); w != 1920 || h != 1080 {
		t.Fatalf("1080p = %dx%d", w, h)
	}
	// Overlay render size follows the window rect.
	a.setOverlaySize(1100, 618)
	if a.overlayW != 1100 || a.overlayH != 618 {
		t.Fatalf("overlay size = %dx%d", a.overlayW, a.overlayH)
	}
	a.setOverlaySize(10, 10) // implausible: ignored
	if a.overlayW != 1100 {
		t.Fatal("tiny overlay size accepted")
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
		time.Time{}, 0, false, false); r != "" {
		t.Fatalf("early nodata: %q", r)
	}
	if r := watchdogReason(start.Add(5*time.Second), start,
		time.Time{}, 0, false, false); r != "nodata" {
		t.Fatalf("want nodata, got %q", r)
	}
	// Bytes flowing, SDL window never appeared: noframe
	// only after 10 s and >1 MiB (decoder/graph failure).
	rx := start.Add(11 * time.Second)
	if r := watchdogReason(start.Add(11*time.Second), start, rx,
		2<<20, false, false); r != "noframe" {
		t.Fatalf("want noframe, got %q", r)
	}
	if r := watchdogReason(start.Add(11*time.Second), start, rx,
		2<<20, true, false); r != "" {
		t.Fatalf("window up flagged: %q", r)
	}
	// Lag is NEVER a watchdog reason in v14 (queue drops to
	// live edge instead of reconnecting): bytes + window =
	// healthy however far behind the decoder is.
	if r := watchdogReason(start.Add(60*time.Second), start,
		start.Add(60*time.Second), 100<<20, true, false); r != "" {
		t.Fatalf("healthy flagged: %q", r)
	}
	// Player exit always ends the session.
	if r := watchdogReason(start.Add(time.Second), start, rx,
		2<<20, true, true); r != "player-exit" {
		t.Fatalf("want player-exit, got %q", r)
	}
}

// v14 queue: over the byte bound, enqueue drops the OLDEST
// chunks to the low-water mark and never blocks/fails -- the
// VLC late-drop that replaces stall->reconnect.
func TestPlayerQueueDropsToLiveEdge(t *testing.T) {
	a := &app{alarms: newHudAlarms(), quit: make(chan struct{})}
	p := &playerSet{q: make(chan []byte, 1024), app: a}
	chunk := make([]byte, 188*512) // ~96 KiB
	for i := 0; i < 64; i++ {      // ~6 MiB offered, no reader
		p.enqueue(chunk)
	}
	if p.queued.Load() > playerQueueLimit {
		t.Fatalf("queued %d over limit %d", p.queued.Load(), playerQueueLimit)
	}
	if p.dropped.Load() == 0 || a.dropBytes.Load() != p.dropped.Load() {
		t.Fatalf("drops not counted: player=%d app=%d",
			p.dropped.Load(), a.dropBytes.Load())
	}
	// Newest chunk is retained (live edge), queue non-empty.
	if len(p.q) == 0 {
		t.Fatal("queue empty after drops")
	}
}

// v14: source size changes never restart the session (player
// letterboxes any size; the old native-restart loop is gone).
func TestSourceSizeNeverRestarts(t *testing.T) {
	a := &app{alarms: newHudAlarms(), quit: make(chan struct{})}
	a.onSourceSize(1536, 864)
	a.onSourceSize(1536, 864)
	a.onSourceSize(1280, 720)
	if w, h := a.resolution(); w != 1280 || h != 720 {
		t.Fatalf("resolution = %dx%d", w, h)
	}
}

// Session watchdog integration: a server that accepts but sends
// nothing (goggles USB Live OFF / viewer slot taken) must end the
// session with nodata instead of blocking in Body.Read forever --
// the v2 "no picture" failure. Garbage bytes with no decodable
// frame must end with noframe (player window never up).
// fakePlayer is a playerSet with queue only (no process, no
// window): watchdog paths decide session endings in tests.
func fakePlayer(a *app) func() (*playerSet, error) {
	return func() (*playerSet, error) {
		p := &playerSet{done: make(chan struct{}),
			q: make(chan []byte, 1024), app: a, kind: "vlc"}
		go func() {
			for {
				select {
				case <-p.done:
					return
				case c := <-p.q:
					p.queued.Add(-int64(len(c)))
				}
			}
		}()
		return p, nil
	}
}

func TestSessionWatchdog(t *testing.T) {
	newApp := func() *app {
		a := &app{hudOn: true, alarms: newHudAlarms(),
			quit: make(chan struct{})}
		a.startPlayerFunc = fakePlayer(a)
		return a
	}
	run := func(handler http.HandlerFunc) (error, time.Duration) {
		srv := httptest.NewServer(handler)
		defer srv.Close()
		old := *flagURL
		*flagURL = srv.URL + "/stream.ts"
		defer func() { *flagURL = old }()
		start := time.Now()
		err := newApp().session()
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

	nullPkt := make([]byte, 188*64)
	for i := range nullPkt {
		nullPkt[i] = 0xff
	}
	for i := 0; i < len(nullPkt); i += 188 {
		nullPkt[i], nullPkt[i+1], nullPkt[i+2], nullPkt[i+3] = 0x47, 0x1f, 0xff, 0x10
	}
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
	// Garbage TS, fake player window never appears: the
	// no-window watchdog must end the session (noframe).
	if err == nil || !strings.Contains(err.Error(), msgNoFrame) {
		t.Fatalf("garbage session err = %v", err)
	}
	if took > 20*time.Second {
		t.Fatalf("garbage took %v", took)
	}
}

// v14 player args pin the proven PC-stream-v5 VLC set (300 ms
// cache, HW decode any, drop late frames, no one-instance so
// our child pid owns the window) and the relay URL.
func TestPlayerArgs(t *testing.T) {
	vlc := strings.Join(playerArgs("vlc", "http://127.0.0.1:9/stream.ts", 1280, 720), " ")
	for _, want := range []string{"--network-caching=300", "--avcodec-hw=any",
		"--drop-late-frames", "--no-one-instance",
		"--width=1280", "http://127.0.0.1:9/stream.ts"} {
		if !strings.Contains(vlc, want) {
			t.Fatalf("vlc args missing %s: %s", want, vlc)
		}
	}
	mpv := strings.Join(playerArgs("mpv", "http://x/stream.ts", 1280, 720), " ")
	if !strings.Contains(mpv, "--hwdec=auto-safe") {
		t.Fatalf("mpv args: %s", mpv)
	}
	ff := strings.Join(playerArgs("ffplay", "http://x/stream.ts", 1280, 720), " ")
	if !strings.Contains(ff, "-hwaccel auto") || !strings.Contains(ff, "-framedrop") {
		t.Fatalf("ffplay args: %s", ff)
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

// Native source integration: serve a synthetic HEVC TS at a
// non-720/1080 size (640x360) and check SPS detection reports
// exactly that size (player renders native; no scale in Go).
// Skipped when the host ffmpeg lacks libx265.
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
	a := &app{hudOn: true, alarms: newHudAlarms(),
		quit: make(chan struct{})}
	a.startPlayerFunc = fakePlayer(a)
	done := make(chan error, 1)
	go func() { done <- a.session() }()
	// v14: no video pixels come back to Go; the session must
	// detect the native source size from SPS and relay to the
	// player without ending on lag.
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if w, h := a.resolution(); w == 640 && h == 360 {
			break
		}
		select {
		case <-done:
			if w, h := a.resolution(); w != 640 || h != 360 {
				t.Fatalf("session ended, source = %dx%d", w, h)
			}
			return
		case <-time.After(100 * time.Millisecond):
		}
	}
	if w, h := a.resolution(); w != 640 || h != 360 {
		t.Fatalf("source = %dx%d, want 640x360", w, h)
	}
	a.close()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("session did not end after quit")
	}
}

// Relay integration: the player's HTTP GET gets TS bytes fed
// through enqueue (the VLC input path), headers first.
func TestRelayServesTS(t *testing.T) {
	a := &app{alarms: newHudAlarms(), quit: make(chan struct{})}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &playerSet{done: make(chan struct{}),
		q: make(chan []byte, 1024), listener: ln, app: a, kind: "vlc"}
	p.relay = newRelayWriter(p.done)
	go p.serveRelay()
	go pipeWriter(p.relay, p.q, p.done, func(n int) { p.queued.Add(-int64(n)) })
	defer p.stop()
	chunk := make([]byte, 188*10)
	chunk[0] = 0x47
	p.enqueue(chunk)
	resp, err := http.Get("http://" + ln.Addr().String() + "/stream.ts")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.Header.Get("Content-Type") != "video/MP2T" {
		t.Fatalf("content-type %q", resp.Header.Get("Content-Type"))
	}
	buf := make([]byte, len(chunk))
	if _, err := io.ReadFull(resp.Body, buf); err != nil {
		t.Fatal(err)
	}
	if buf[0] != 0x47 {
		t.Fatalf("relay byte0 %#x", buf[0])
	}
}
