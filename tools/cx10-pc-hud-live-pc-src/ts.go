package main

// Minimal MPEG-TS scanning: the stream is teed to ffmpeg untouched;
// here we only reassemble the HUD private-data PES (PID 0x102,
// stream_id 0xBD), note video PTS, and find the HEVC SPS in
// the video PID so v9 native decode knows the source size. Partial
// HUD PES (packet loss) is discarded, never parsed.

const hudPID = 0x102

type tsScanner struct {
	pes      []byte // current HUD PES payload being reassembled
	pesPTS   int64
	pesOpen  bool
	pesWant  int   // PES payload bytes expected, 0 = unknown
	videoPTS int64 // last video PES PTS in us, -1 if none
	onHud    func(payload []byte, ptsUs int64)
	onSrc    func(w, h int) // source size from HEVC SPS (v9 native)
	vidBuf   []byte         // rolling video payload for SPS search
	srcW     int
	srcH     int
}

func newTSScanner(onHud func(payload []byte, ptsUs int64), onSrc func(w, h int)) *tsScanner {
	return &tsScanner{videoPTS: -1, pesPTS: -1, onHud: onHud, onSrc: onSrc}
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
		es := payload
		if pusi {
			if pts, ok := pesPTS(payload); ok {
				s.videoPTS = pts
			}
			if _, hdrLen, ok := pesHeader(payload); ok && hdrLen < len(payload) {
				es = payload[hdrLen:]
			}
		}
		s.scanSPS(es)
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

// scanSPS searches video ES bytes for an Annex-B SPS NAL
// (type 33, header byte 0x42/0x43 after a 3- or 4-byte start
// code) and reports its dimensions when they change.
//
// Incremental (Dot v8 review): the steady state must not
// rescan a multi-KiB tail on every TS packet. Emulation
// prevention means 00 00 01 inside the ES only occurs at NAL
// boundaries, so after a scan with no SPS candidate only the
// last 3 bytes are kept (a start code split across packets);
// a candidate SPS split across packets is kept from its start
// code (bounded: dimension fields sit early, 256 bytes is
// far more than enough) and completed by the next packet.
// The SPS repeats at every keyframe/intra-refresh cycle, so
// a missed first SPS is picked up on the next one.
func (s *tsScanner) scanSPS(es []byte) {
	if s.onSrc == nil {
		return
	}
	s.vidBuf = append(s.vidBuf, es...)
	buf := s.vidBuf
	for i := 0; i+4 <= len(buf); i++ {
		if buf[i] != 0 || buf[i+1] != 0 || buf[i+2] != 1 {
			continue
		}
		if (buf[i+3]>>1)&0x3f != 33 {
			continue // not SPS
		}
		// SPS extent: up to the next start code (dropping
		// the zero byte of a 4-byte code), or the buffer
		// end if it is split across packets.
		end := len(buf)
		for j := i + 3; j+3 <= len(buf); j++ {
			if buf[j] == 0 && buf[j+1] == 0 && buf[j+2] == 1 {
				end = j
				if end > i && buf[end-1] == 0 {
					end--
				}
				break
			}
		}
		w, h, ok := spsDimensions(buf[i:end])
		// Sanity only: no %8 requirement (Dot v8 review --
		// conformance-cropped sizes need not be multiples
		// of 8, and emulation prevention already keeps
		// false start codes out of slice data).
		if ok && (w < 64 || h < 64) {
			ok = false
		}
		if ok {
			if w != s.srcW || h != s.srcH {
				s.srcW, s.srcH = w, h
				s.onSrc(w, h)
			}
			// Consume through this SPS and keep scanning
			// the (small) remainder of this packet.
			buf = buf[end:]
			s.vidBuf = append(s.vidBuf[:0], buf...)
			buf = s.vidBuf
			i = -1
			continue
		}
		if end == len(buf) && end-i < 256 {
			// SPS may continue in the next packet; keep
			// from its start code and wait.
			s.vidBuf = append(s.vidBuf[:0], buf[i:]...)
			return
		}
		// Complete but unparseable SPS (or an over-long
		// candidate): skip past its start code.
		i += 2
	}
	// No (complete) SPS candidate: keep only a possible
	// split start code.
	if len(s.vidBuf) > 3 {
		s.vidBuf = append(s.vidBuf[:0], s.vidBuf[len(s.vidBuf)-3:]...)
	}
}
