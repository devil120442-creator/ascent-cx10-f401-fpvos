package main

// Minimal HEVC SPS dimension parser, ported from the Android
// app's HevcSps.java (same fields, same conformance-window
// handling). v9 native decode needs the source size before
// starting ffmpeg (raw BGRA frames carry no header, so Go
// must know the frame size); the TS scanner finds the SPS in
// the video PID and this parses width/height out of it.
// Anything malformed returns ok=false and native mode falls
// back to 1280x720 after a short pre-roll wait.

type spsBits struct {
	data []byte
	pos  int // bit position
	ok   bool
}

func (b *spsBits) u(n int) int {
	v := 0
	for i := 0; i < n; i++ {
		byteIdx := b.pos >> 3
		if byteIdx >= len(b.data) {
			b.ok = false
			return 0
		}
		v = v<<1 | int(b.data[byteIdx]>>(7-(b.pos&7)))&1
		b.pos++
	}
	return v
}

func (b *spsBits) ue() int {
	zeros := 0
	for b.u(1) == 0 {
		zeros++
		if zeros > 31 || !b.ok {
			b.ok = false
			return 0
		}
	}
	v := (1 << zeros) - 1
	if zeros > 0 {
		v += b.u(zeros)
	}
	return v
}

// unescapeSPS strips emulation-prevention bytes (00 00 03 ->
// 00 00) from an RBSP.
func unescapeSPS(in []byte) []byte {
	out := make([]byte, 0, len(in))
	zeros := 0
	for _, c := range in {
		if zeros >= 2 && c == 0x03 {
			zeros = 0
			continue
		}
		out = append(out, c)
		if c == 0 {
			zeros++
		} else {
			zeros = 0
		}
	}
	return out
}

// spsDimensions parses an SPS NAL (with or without Annex-B
// start code) and returns the display width/height.
func spsDimensions(nal []byte) (int, int, bool) {
	off := 0
	if len(nal) >= 4 && nal[0] == 0 && nal[1] == 0 && nal[2] == 0 && nal[3] == 1 {
		off = 4
	} else if len(nal) >= 3 && nal[0] == 0 && nal[1] == 0 && nal[2] == 1 {
		off = 3
	}
	if len(nal)-off < 3 {
		return 0, 0, false
	}
	if nalType := (nal[off] >> 1) & 0x3f; nalType != 33 {
		return 0, 0, false // not SPS
	}
	b := &spsBits{data: unescapeSPS(nal[off+2:]), ok: true}
	b.u(4) // sps_video_parameter_set_id
	maxSubLayers := b.u(3)
	b.u(1) // sps_temporal_id_nesting_flag
	// profile_tier_level(general, maxSubLayers)
	b.u(2)
	b.u(1)
	b.u(5)  // profile_space/tier/profile_idc
	b.u(32) // profile_compatibility_flags
	b.u(1)
	b.u(1)
	b.u(1)
	b.u(1) // source/constraint flags
	b.u(32)
	b.u(12) // reserved 44 bits
	b.u(8)  // general_level_idc
	subProfile := make([]bool, maxSubLayers)
	subLevel := make([]bool, maxSubLayers)
	for i := 0; i < maxSubLayers; i++ {
		subProfile[i] = b.u(1) != 0
		subLevel[i] = b.u(1) != 0
	}
	// reserved_zero_2bits[i] exists only when
	// maxNumSubLayersMinus1 > 0 (Dot v8 review: skipping
	// 16 bits for a single-layer SPS shifted every later
	// field, and the synthetic test builder made the same
	// mistake so the test false-passed).
	if maxSubLayers > 0 && maxSubLayers < 8 {
		b.u(2 * (8 - maxSubLayers))
	}
	for i := 0; i < maxSubLayers; i++ {
		if subProfile[i] {
			b.u(2)
			b.u(1)
			b.u(5)
			b.u(32)
			b.u(1)
			b.u(1)
			b.u(1)
			b.u(1)
			b.u(32)
			b.u(12)
		}
		if subLevel[i] {
			b.u(8)
		}
	}
	b.ue() // sps_seq_parameter_set_id
	chroma := b.ue()
	if chroma == 3 {
		b.u(1) // separate_colour_plane_flag
	}
	width := b.ue()
	height := b.ue()
	if b.u(1) != 0 { // conformance_window_flag
		left := b.ue()
		right := b.ue()
		top := b.ue()
		bottom := b.ue()
		subW, subH := 1, 1
		if chroma == 1 || chroma == 2 {
			subW = 2
		}
		if chroma == 1 {
			subH = 2
		}
		width -= subW * (left + right)
		height -= subH * (top + bottom)
	}
	if !b.ok || width <= 0 || height <= 0 || width > 8192 || height > 8192 {
		return 0, 0, false
	}
	return width, height, true
}
