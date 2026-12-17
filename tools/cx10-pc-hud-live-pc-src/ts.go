package main

// Minimal MPEG-TS scanning: the stream is teed to ffmpeg untouched;
// here we only reassemble the HUD private-data PES (PID 0x102,
// stream_id 0xBD) and note video PTS. Partial HUD PES (packet loss)
// is discarded, never parsed.

const hudPID = 0x102

type tsScanner struct {
	pes      []byte // current HUD PES payload being reassembled
	pesPTS   int64
	pesOpen  bool
	pesWant  int   // PES payload bytes expected, 0 = unknown
	videoPTS int64 // last video PES PTS in us, -1 if none
	onHud    func(payload []byte, ptsUs int64)
}

func newTSScanner(onHud func(payload []byte, ptsUs int64)) *tsScanner {
	return &tsScanner{videoPTS: -1, pesPTS: -1, onHud: onHud}
}

// feed consumes whole 188-byte TS packets.
func (s *tsScanner) feed(buf []byte) {
	for len(buf) >= 188 {
		s.packet(buf[:188])
		buf = buf[188:]
	}
}

func (s *tsScanner) packet(p []byte) {
	if p[0] != 0x47 {
		return
	}
	pusi := p[1]&0x40 != 0
	pid := int(p[1]&0x1f)<<8 | int(p[2])
	afc := (p[3] >> 4) & 3
	off := 4
	if afc == 0 || afc == 2 {
		return // reserved / adaptation only, no payload
	}
	if afc == 3 {
		off += 1 + int(p[4])
		if off >= 188 {
			return
		}
	}
	payload := p[off:]
	if pid == 0x100 { // video
		if pusi {
			if pts, ok := pesPTS(payload); ok {
				s.videoPTS = pts
			}
		}
		return
	}
	if pid != hudPID {
		return
	}
	if pusi {
		// Previous PES ends here; deliver it if complete-looking.
		s.flush()
		pts, hdrLen, ok := pesHeader(payload)
		if !ok {
			return
		}
		s.pesOpen = true
		s.pesPTS = pts
		s.pesWant = 0
		if pesLen := int(payload[4])<<8 | int(payload[5]); pesLen > 0 {
			// PES total = 6 + pesLen; payload excludes the header.
			s.pesWant = 6 + pesLen - hdrLen
		}
		s.pes = append(s.pes[:0], payload[hdrLen:]...)
		s.maybeFlush()
		return
	}
	if s.pesOpen {
		s.pes = append(s.pes, payload...)
		if len(s.pes) > 65536 {
			s.pesOpen = false
			s.pes = s.pes[:0]
			return
		}
		s.maybeFlush()
	}
}

// maybeFlush delivers the PES as soon as its declared length is
// reached instead of waiting for the next packet (100 ms later).
func (s *tsScanner) maybeFlush() {
	if s.pesOpen && s.pesWant > 0 && len(s.pes) >= s.pesWant {
		s.pes = s.pes[:s.pesWant]
		s.flush()
	}
}

func (s *tsScanner) flush() {
	if s.pesOpen && len(s.pes) > 0 && s.onHud != nil {
		cp := make([]byte, len(s.pes))
		copy(cp, s.pes)
		s.onHud(cp, s.pesPTS)
	}
	s.pesOpen = false
	s.pes = s.pes[:0]
	s.pesPTS = -1
	s.pesWant = 0
}

// pesHeader parses a PES header, returning PTS in us (-1 if none)
// and the header length in bytes.
func pesHeader(p []byte) (int64, int, bool) {
	if len(p) < 9 || p[0] != 0 || p[1] != 0 || p[2] != 1 {
		return -1, 0, false
	}
	hdrLen := 9 + int(p[8])
	if hdrLen > len(p) {
		return -1, 0, false
	}
	pts := int64(-1)
	if p[7]&0x80 != 0 && len(p) >= 14 {
		pts = decodePTS(p[9:14])
	}
	return pts, hdrLen, true
}

func pesPTS(p []byte) (int64, bool) {
	pts, _, ok := pesHeader(p)
	return pts, ok && pts >= 0
}

// decodePTS converts a 33-bit 90 kHz PTS to microseconds.
func decodePTS(b []byte) int64 {
	v := int64(b[0]>>1&7)<<30 | int64(b[1])<<22 |
		int64(b[2]>>1&0x7f)<<15 | int64(b[3])<<7 |
		int64(b[4]>>1&0x7f)
	return v * 100 / 9
}
