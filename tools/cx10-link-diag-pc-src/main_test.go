package main

import (
	"io"
	"strings"
	"testing"
)

type fakeRunner struct{ outs []string }

func (f *fakeRunner) run(cmd string) (string, error) {
	if len(f.outs) == 0 {
		return "", io.EOF
	}
	out := f.outs[0]
	f.outs = f.outs[1:]
	return out, nil
}

func TestRunCheckedTruncation(t *testing.T) {
	r := &fakeRunner{outs: []string{"partial", "full\n__CX10_END_RC=0\n"}}
	out, err := runChecked(r, "true", io.Discard)
	if err != nil || out != "full\n" {
		t.Fatalf("out=%q err=%v", out, err)
	}
}

func TestVerdictBBDemoOnly(t *testing.T) {
	v := verdict("", "bb_demo chagall.bin", "LINK UP HANDSHAKE", "")
	joined := strings.Join(v, "\n")
	if !strings.Contains(joined, "未生效") || !strings.Contains(joined, "HANDSHAKE") {
		t.Fatalf("verdict=%q", joined)
	}
}

func TestVerdictOpen8030(t *testing.T) {
	v := verdict("radio: open8030", "open8030.img", "WAITING FOR KEYFRAME", "")
	joined := strings.Join(v, "\n")
	if !strings.Contains(joined, "open8030 痕跡") || !strings.Contains(joined, "KEYFRAME") {
		t.Fatalf("verdict=%q", joined)
	}
}
