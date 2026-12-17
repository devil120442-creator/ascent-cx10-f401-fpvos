package main

import "testing"

// Synthetic SPS builder mirroring the Android HevcSpsTest
// bit writer, so the Go port is checked against the same
// shapes (chroma, sub-layers, conformance crop).
type spsBitWriter struct {
	out  []byte
	cur  int
	bits int
}

func (b *spsBitWriter) u(value, n int) {
	for i := n - 1; i >= 0; i-- {
		b.cur = b.cur<<1 | (value>>i)&1
		b.bits++
		if b.bits == 8 {
			b.out = append(b.out, byte(b.cur))
			b.cur, b.bits = 0, 0
		}
	}
}

func (b *spsBitWriter) ue(value int) {
	code := value + 1
	zeros := 0
	for (1 << (zeros + 1)) <= code {
		zeros++
	}
	b.u(0, zeros)
	b.u(code, zeros+1)
}

func (b *spsBitWriter) finish() []byte {
	b.u(1, 1) // rbsp stop bit
	for b.bits != 0 {
		b.u(0, 1)
	}
	return b.out
}

func makeSPS(width, height, chroma, maxSubLayers, cropRight, cropBottom int) []byte {
	b := &spsBitWriter{}
	b.u(0, 4) // vps id
	b.u(maxSubLayers, 3)
	b.u(1, 1) // temporal nesting
	b.u(0, 2)
	b.u(0, 1)
	b.u(1, 5) // profile Main
	b.u(0x60000000, 32)
	b.u(1, 1)
	b.u(0, 1)
	b.u(0, 1)
	b.u(0, 1)
	b.u(0, 32)
	b.u(0, 12)
	b.u(120, 8) // level 4.0
	for i := 0; i < maxSubLayers; i++ {
		b.u(0, 1)
		b.u(0, 1)
	}
	if maxSubLayers > 0 && maxSubLayers < 8 {
		b.u(0, 2*(8-maxSubLayers))
	}
	b.ue(0) // sps id
	b.ue(chroma)
	if chroma == 3 {
		b.u(0, 1)
	}
	b.ue(width)
	b.ue(height)
	if cropRight > 0 || cropBottom > 0 {
		b.u(1, 1)
		b.ue(0)
		b.ue(cropRight)
		b.ue(0)
		b.ue(cropBottom)
	} else {
		b.u(0, 1)
	}
	rbsp := b.finish()
	nal := []byte{0, 0, 0, 1, 33 << 1, 1}
	return append(nal, rbsp...)
}

func TestSPSDimensions(t *testing.T) {
	for _, c := range []struct {
		w, h, chroma, sub, cropR, cropB int
		wantW, wantH                    int
	}{
		{1536, 864, 1, 1, 0, 0, 1536, 864},
		{1920, 1080, 1, 1, 0, 0, 1920, 1080},
		{1280, 720, 1, 0, 0, 0, 1280, 720},
		{1920, 1088, 1, 1, 0, 4, 1920, 1080}, // crop bottom 4*2
		{640, 480, 0, 1, 0, 0, 640, 480},
	} {
		nal := makeSPS(c.w, c.h, c.chroma, c.sub, c.cropR, c.cropB)
		w, h, ok := spsDimensions(nal)
		if !ok || w != c.wantW || h != c.wantH {
			t.Fatalf("sps %dx%d chroma%d: got %dx%d ok=%v want %dx%d",
				c.w, c.h, c.chroma, w, h, ok, c.wantW, c.wantH)
		}
		// Without start code too.
		if w, h, ok := spsDimensions(nal[4:]); !ok || w != c.wantW || h != c.wantH {
			t.Fatalf("sps no-start-code: %dx%d ok=%v", w, h, ok)
		}
	}
	if _, _, ok := spsDimensions([]byte{0, 0, 0, 1, 32 << 1, 1, 0}); ok {
		t.Fatal("VPS accepted as SPS")
	}
	if _, _, ok := spsDimensions([]byte{0, 0, 0, 1, 33 << 1}); ok {
		t.Fatal("truncated SPS accepted")
	}
}

// The TS scanner must find the SPS inside video PES payloads,
// including split across TS packets, and report only changes.
func TestScannerSourceSize(t *testing.T) {
	var got [][2]int
	s := newTSScanner(nil, func(w, h int) { got = append(got, [2]int{w, h}) })
	mkPacket := func(pid int, pusi bool, payload []byte) []byte {
		// Adaptation-field stuffing so the payload is exact,
		// as on the wire (no 0xff padding inside the ES).
		p := make([]byte, 188)
		p[0] = 0x47
		p[1] = byte(pid >> 8)
		if pusi {
			p[1] |= 0x40
		}
		p[2] = byte(pid)
		p[3] = 0x30 // adaptation + payload
		p[4] = byte(183 - len(payload))
		copy(p[5+int(p[4]):], payload)
		return p
	}
	pesHdr := []byte{0, 0, 1, 0xe0, 0, 0, 0x80, 0x80, 5, 0x21, 0, 1, 0, 1}
	sps := makeSPS(1536, 864, 1, 1, 0, 0)
	// Split the SPS across two packets.
	half := len(sps) / 2
	s.feed(mkPacket(0x100, true, append(append([]byte{}, pesHdr...), sps[:half]...)))
	if len(got) != 0 {
		t.Fatalf("reported before SPS complete: %v", got)
	}
	s.feed(mkPacket(0x100, false, sps[half:]))
	if len(got) != 1 || got[0] != [2]int{1536, 864} {
		t.Fatalf("split SPS: got %v", got)
	}
	// Same SPS again: no re-report.
	s.feed(mkPacket(0x100, true, append(append([]byte{}, pesHdr...), sps...)))
	if len(got) != 1 {
		t.Fatalf("same SPS re-reported: %v", got)
	}
	// Mode change to 1080p: reported.
	sps2 := makeSPS(1920, 1080, 1, 1, 0, 0)
	s.feed(mkPacket(0x100, true, append(append([]byte{}, pesHdr...), sps2...)))
	if len(got) != 2 || got[1] != [2]int{1920, 1080} {
		t.Fatalf("changed SPS: got %v", got)
	}
}

// 3-byte start codes must be found too, and the steady-state
// scanner buffer must stay tiny (Dot v8: no 4 KiB tail rescan
// on every packet).
func TestScannerThreeByteAndBufferBound(t *testing.T) {
	var got [][2]int
	s := newTSScanner(nil, func(w, h int) { got = append(got, [2]int{w, h}) })
	sps := makeSPS(1536, 864, 1, 0, 0, 0) // single-layer
	s.scanSPS(sps[1:])                    // strip one zero: 00 00 01
	if len(got) != 1 || got[0] != [2]int{1536, 864} {
		t.Fatalf("3-byte start code SPS: got %v", got)
	}
	// Slice-like filler with no start codes: buffer stays <=3.
	filler := make([]byte, 184)
	for i := range filler {
		filler[i] = 0x55
	}
	for i := 0; i < 200; i++ {
		s.scanSPS(filler)
	}
	if len(s.vidBuf) > 3 {
		t.Fatalf("scanner buffer grew to %d bytes in steady state", len(s.vidBuf))
	}
}
