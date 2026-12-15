package main

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

type timeoutRunner struct{ calls int }

func (r *timeoutRunner) run(cmd string) (string, error) {
	r.calls++
	return "", fmt.Errorf("command timeout after 12s (session closed, remote command killed)")
}

func TestRunCheckedTimeoutStopsEarly(t *testing.T) {
	r := &timeoutRunner{}
	var log bytes.Buffer
	if _, err := runChecked(r, "true", &log); err == nil {
		t.Fatal("expected error")
	}
	if r.calls > 2 {
		t.Fatalf("timeout retried %d times, want <=2", r.calls)
	}
	if !strings.Contains(log.String(), "command timeout") {
		t.Fatalf("log %q", log.String())
	}
}

const sample = `screen lock: CX10 BT.1120 panel, pixel clock trim held at 0, pacing on
cx10 pacing [2:1]: in order 5s (held dropped 300, replaced 2, late 1)
ar8030: rx=1 bytes nals=2 frames=6051 lost=0 telemetry_drained=3 msp=4 mcs=10 bw=40 MHz link=34.51 Mbps video=20.00 Mbps dist=0 air=22.9ms stale=0 foreign=0 snr=25.1dB freq=5839 gains=48/53 damaged=0/16093 resent=0/619 stalled=0
ar8030: rx=2 bytes nals=3 frames=6651 lost=0 telemetry_drained=3 msp=4 mcs=10 bw=40 MHz link=34.51 Mbps video=21.00 Mbps dist=0 air=22.9ms stale=0 foreign=0 snr=24.0dB freq=5839 gains=48/53 damaged=1/16100 resent=2/620 stalled=0`

func TestObserve(t *testing.T) {
	var o observation
	o.observe(sample)
	o.observe(sample) // dedupe
	if len(o.pacing) != 1 || o.pacing[0].ratio != 2 || o.pacing[0].heldDropped != 300 {
		t.Fatalf("pacing %+v", o.pacing)
	}
	if len(o.stats) != 2 || o.stats[1].frames-o.stats[0].frames != 600 {
		t.Fatalf("stats %+v", o.stats)
	}
	if !o.trimHeld {
		t.Fatal("trimHeld")
	}
	if verdict(o) != msgPacingOKSpacing {
		t.Fatalf("verdict %s", verdict(o))
	}
}

func TestVerdicts(t *testing.T) {
	var empty observation
	if verdict(empty) != msgNoPacing {
		t.Fatal("no pacing")
	}
	late := observation{pacing: []pacingSample{{ratio: 2, inOrder: 5, late: 99}}}
	if verdict(late) != msgLateFlip {
		t.Fatal("late")
	}
	rf := observation{
		pacing: []pacingSample{{ratio: 2, inOrder: 5}},
		stats:  []statSample{{lost: 0}, {lost: 3}},
	}
	if verdict(rf) != msgRFOrDecode {
		t.Fatal("rf")
	}
}
