package main

import (
	"strings"
	"testing"
	"time"
)

func TestParseSample(t *testing.T) {
	s := parseSample("UPTIME=123.45 60.0\nBOOTID=abc\nPID=42\nPAIRED=6\nSETTINGS=pc_screen=1;\nLINK=SEARCHING|\n__CX10_END__\n", time.Now())
	if !s.sshOK || s.uptimeS != 123.45 || s.bootID != "abc" || s.pid != "42" || s.paired != "6" {
		t.Fatalf("bad parse: %+v", s)
	}
}

func TestClassify(t *testing.T) {
	mk := func(up float64, boot, pid string) sample {
		return sample{sshOK: true, uptimeS: up, bootID: boot, pid: pid}
	}
	cases := []struct {
		name string
		in   []sample
		want string
	}{
		{"reboot", []sample{mk(100, "a", "1"), mk(5, "b", "2")}, "1"},
		{"kestrel", []sample{mk(100, "a", "1"), mk(105, "a", "2")}, "1"},
		{"stable", []sample{mk(100, "a", "1"), mk(105, "a", "1")}, ""},
		{"nossh", []sample{{}, {}}, ""},
	}
	for _, c := range cases {
		got := classify(c.in)
		if len(got) != 1 || (c.want != "" && !strings.Contains(got[0], c.want)) {
			t.Fatalf("%s: %v", c.name, got)
		}
	}
	// Reboot and kestrel-restart verdicts must differ.
	if classify(cases[0].in)[0] == classify(cases[1].in)[0] {
		t.Fatal("reboot/kestrel verdicts identical")
	}
}
