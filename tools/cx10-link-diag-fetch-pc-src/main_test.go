package main

import (
	"io"
	"strings"
	"testing"
)

type fakeRunner struct {
	outs []string
	i    int
}

func (f *fakeRunner) run(cmd string) (string, error) {
	out := f.outs[f.i]
	if f.i < len(f.outs)-1 {
		f.i++
	}
	return out, nil
}

func TestRunCheckedRetriesTruncated(t *testing.T) {
	r := &fakeRunner{outs: []string{"partial", "full\n__CX10_END_RC=0\n"}}
	out, err := runChecked(r, "true", io.Discard)
	if err != nil || out != "full\n" {
		t.Fatalf("out=%q err=%v", out, err)
	}
}

func TestSummarize(t *testing.T) {
	diag := "ar8030: diag t=1 peer=0/2\nar8030: diag t=2 peer=1/2 reopen\nar8030: diag t=3 first video bytes\n"
	s := summarize(diag, "ar8030: diag t=0 paired air units count=2: a,b\n", "cx10-diag boot uptime=1 start S40\n", "[ 23.6] i2c i2c-1: deferred\n")
	for _, want := range []string{"diag lines: 3", "peer idx seen: 0,1", "first video: 1", "paired count (last): 2", "boot segment lines: 1"} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q in:\n%s", want, s)
		}
	}
	if !strings.Contains(summarize("", "", "", ""), "diag lines: 0") {
		t.Fatal("empty diag not flagged")
	}
}
