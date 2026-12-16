package main

import "testing"

func TestNALTypes(t *testing.T) {
	// VPS(32) SPS(33) PPS(34) IDR(19) trailing(1), Annex-B 4-byte codes.
	mk := func(typ int) []byte { return []byte{0, 0, 0, 1, byte(typ << 1), 1, 0xaa} }
	var data []byte
	for _, typ := range []int{32, 33, 34, 19, 1} {
		data = append(data, mk(typ)...)
	}
	got := nalTypesOf(data)
	want := []int{32, 33, 34, 19, 1}
	if len(got) != len(want) {
		t.Fatalf("nalTypesOf = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("nalTypesOf = %v, want %v", got, want)
		}
	}
	// 3-byte start code.
	got = nalTypesOf([]byte{0, 0, 1, byte(19 << 1), 1})
	if len(got) != 1 || got[0] != 19 {
		t.Fatalf("3-byte start code: %v", got)
	}
}

func TestVerdict(t *testing.T) {
	cases := []struct {
		name string
		pc   pcProbe
		dev  deviceState
		want string
	}{
		{"works", pcProbe{rootOK: true, streamHdr: true, streamBytes: 1000, nalTypes: []int{32, 33, 34, 19}}, deviceState{}, msgWorksUsePlayer},
		{"no keyframe", pcProbe{rootOK: true, streamHdr: true}, deviceState{}, msgNoKeyframe},
		{"not listening", pcProbe{sshTCP: true}, deviceState{sshOK: true}, msgNotListening},
		{"pc not on usb net", pcProbe{}, deviceState{}, msgPCNotOnUSBNet},
		{"unreachable", pcProbe{hasUSBNet: true}, deviceState{}, msgGogglesUnreachable},
	}
	for _, c := range cases {
		if got := verdict(c.pc, c.dev); got != c.want {
			t.Errorf("%s: verdict = %q, want %q", c.name, got, c.want)
		}
	}
}
