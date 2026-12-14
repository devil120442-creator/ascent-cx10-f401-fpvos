package main

import "testing"

func TestWavAndStats(t *testing.T) {
	pcm := make([]byte, 16000)
	for i := 0; i < len(pcm); i += 2 { pcm[i] = 0x00; pcm[i+1] = 0x10 }
	w := wavWrap(pcm)
	if string(w[:4]) != "RIFF" || len(w) != 44+len(pcm) { t.Fatal("wav wrap") }
	rms, peak, nz := pcmStats(pcm)
	if rms < 4000 || peak != 4096 || nz != 8000 { t.Fatalf("stats %v %v %v", rms, peak, nz) }
	if len(aiPcmBin) < 100000 { t.Fatal("embedded shim too small") }
}

func TestEncodeFrameMatchesKnownRndisPacket(t *testing.T) {
	want := []byte{0x4F, 0x54, 0x52, 0x41, 0xDC, 0x0C, 0x01, 0x00, 0x00, 0x00, 0xCD, 0xAB,
		0x3B, 0x00, 0x00, 0x00, 0x02, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0xA6, 0xEA, 0x7B, 0xE0}
	got := encodeFrame(cmdNetworkReboot, 0, nil)
	if string(got) != string(want) { t.Fatalf("frame mismatch") }
}
