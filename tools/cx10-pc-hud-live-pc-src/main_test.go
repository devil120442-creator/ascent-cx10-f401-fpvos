package main

import (
	"encoding/binary"
	"math"
	"testing"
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
	})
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
