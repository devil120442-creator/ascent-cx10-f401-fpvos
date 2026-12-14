package main

import (
	"strings"
	"testing"
)

func TestSummarizeNoSymbols(t *testing.T) {
	s := strings.Join(summarize("ls: cannot access '/dev/ai': No such file"), "\n")
	if !strings.Contains(s, "NOT found") {
		t.Fatal(s)
	}
}

func TestSummarizeSymbols(t *testing.T) {
	s := strings.Join(summarize("ss_mpi_ai_enable"), "\n")
	if !strings.Contains(s, "FOUND") {
		t.Fatal(s)
	}
}

func TestEncodeFrameMatchesKnownRndisPacket(t *testing.T) {
	want := []byte{0x4F, 0x54, 0x52, 0x41, 0xDC, 0x0C, 0x01, 0x00, 0x00, 0x00, 0xCD, 0xAB,
		0x3B, 0x00, 0x00, 0x00, 0x02, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0xA6, 0xEA, 0x7B, 0xE0}
	got := encodeFrame(cmdNetworkReboot, 0, nil)
	if string(got) != string(want) {
		t.Fatalf("frame mismatch\n got % x\nwant % x", got, want)
	}
}

func TestFrameParserAndIdentity(t *testing.T) {
	p := &frameParser{}
	raw := append([]byte("junk"), encodeFrame(cmdFindDevice, 7, make([]byte, 300))...)
	var frames []frame
	for _, b := range raw {
		frames = append(frames, p.push([]byte{b})...)
	}
	if len(frames) != 1 || frames[0].cmd != cmdFindDevice || frames[0].seq != 7 || !frames[0].crcOK {
		t.Fatalf("frames=%+v", frames)
	}
	if !isFpvosAir(deviceInfo{name: "Ascent_Lite+", detail: "normal mode"}) {
		t.Fatal("Lite+ normal mode should match")
	}
	if isFpvosAir(deviceInfo{name: "Ascent_Lite+", detail: "OK"}) {
		t.Fatal("stock detail must not match")
	}
	if !isCandidate("1d76", "0101") || isCandidate("0403", "6001") {
		t.Fatal("candidate VID/PID filter wrong")
	}
}
