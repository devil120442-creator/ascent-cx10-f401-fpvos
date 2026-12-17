//go:build windows

package main

// waveOut PCM playback (48 kHz stereo s16le from ffmpeg). Buffers
// are queued as they arrive; if the queue grows past ~0.3 s the
// oldest unplayed audio is dropped by resetting, so latency cannot
// accumulate. Mute drops samples instead of queueing silence.

import (
	"sync"
	"syscall"
	"unsafe"
)

var (
	winmm             = syscall.NewLazyDLL("winmm.dll")
	pWaveOutOpen      = winmm.NewProc("waveOutOpen")
	pWaveOutPrepare   = winmm.NewProc("waveOutPrepareHeader")
	pWaveOutWrite     = winmm.NewProc("waveOutWrite")
	pWaveOutUnprepare = winmm.NewProc("waveOutUnprepareHeader")
	pWaveOutReset     = winmm.NewProc("waveOutReset")
	pWaveOutClose     = winmm.NewProc("waveOutClose")
)

type waveFormatEx struct {
	formatTag      uint16
	channels       uint16
	samplesPerSec  uint32
	avgBytesPerSec uint32
	blockAlign     uint16
	bitsPerSample  uint16
	cbSize         uint16
}

type waveHdr struct {
	data          *byte
	bufferLength  uint32
	bytesRecorded uint32
	user          uintptr
	flags         uint32
	loops         uint32
	next          uintptr
	reserved      uintptr
}

const whdrDone = 0x00000001

type audioSink interface {
	Write([]byte)
	Close()
}

type waveSink struct {
	app    *app
	mu     sync.Mutex
	handle uintptr
	hdrs   []*waveHdr
	bufs   [][]byte
	closed bool
}

func startAudio(a *app) audioSink {
	s := &waveSink{app: a}
	fmtEx := waveFormatEx{
		formatTag:      1, // WAVE_FORMAT_PCM
		channels:       2,
		samplesPerSec:  48000,
		avgBytesPerSec: 48000 * 4,
		blockAlign:     4,
		bitsPerSample:  16,
	}
	var handle uintptr
	r, _, _ := pWaveOutOpen.Call(uintptr(unsafe.Pointer(&handle)),
		0xFFFFFFFF, // WAVE_MAPPER
		uintptr(unsafe.Pointer(&fmtEx)), 0, 0, 0)
	if r != 0 {
		logf("waveOutOpen failed (%d); continuing muted", r)
		return s
	}
	s.handle = handle
	return s
}

func (s *waveSink) Write(pcm []byte) {
	s.app.mu.Lock()
	muted := s.app.muted
	s.app.mu.Unlock()
	if muted {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.handle == 0 || s.closed {
		return
	}
	// Reap finished headers; cap queued audio at ~0.3 s (v11).
	queued := 0
	keepH := s.hdrs[:0]
	keepB := s.bufs[:0]
	for i, h := range s.hdrs {
		if h.flags&whdrDone != 0 {
			pWaveOutUnprepare.Call(s.handle, uintptr(unsafe.Pointer(h)),
				uintptr(unsafe.Sizeof(waveHdr{})))
			continue
		}
		queued += len(s.bufs[i])
		keepH = append(keepH, h)
		keepB = append(keepB, s.bufs[i])
	}
	s.hdrs, s.bufs = keepH, keepB
	if queued > 48000*4*3/10 {
		pWaveOutReset.Call(s.handle)
		for _, h := range s.hdrs {
			pWaveOutUnprepare.Call(s.handle, uintptr(unsafe.Pointer(h)),
				uintptr(unsafe.Sizeof(waveHdr{})))
		}
		s.hdrs, s.bufs = nil, nil
	}
	buf := make([]byte, len(pcm))
	copy(buf, pcm)
	h := &waveHdr{data: &buf[0], bufferLength: uint32(len(buf))}
	if r, _, _ := pWaveOutPrepare.Call(s.handle, uintptr(unsafe.Pointer(h)),
		uintptr(unsafe.Sizeof(waveHdr{}))); r != 0 {
		return
	}
	if r, _, _ := pWaveOutWrite.Call(s.handle, uintptr(unsafe.Pointer(h)),
		uintptr(unsafe.Sizeof(waveHdr{}))); r != 0 {
		pWaveOutUnprepare.Call(s.handle, uintptr(unsafe.Pointer(h)),
			uintptr(unsafe.Sizeof(waveHdr{})))
		return
	}
	s.hdrs = append(s.hdrs, h)
	s.bufs = append(s.bufs, buf)
}

func (s *waveSink) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.handle == 0 || s.closed {
		return
	}
	s.closed = true
	pWaveOutReset.Call(s.handle)
	for _, h := range s.hdrs {
		pWaveOutUnprepare.Call(s.handle, uintptr(unsafe.Pointer(h)),
			uintptr(unsafe.Sizeof(waveHdr{})))
	}
	s.hdrs, s.bufs = nil, nil
	pWaveOutClose.Call(s.handle)
	s.handle = 0
}
