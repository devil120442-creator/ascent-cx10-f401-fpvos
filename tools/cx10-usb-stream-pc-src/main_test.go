package main

import (
	"strings"
	"testing"
)

func TestStreamURLPort8080(t *testing.T) {
	if streamURL != "http://192.168.3.1:8080/stream.h265" {
		t.Fatalf("streamURL=%s", streamURL)
	}
	if strings.Contains(streamURL, ":8000/") {
		t.Fatal("wrong port 8000")
	}
}

func TestPlayerArgsContainURL(t *testing.T) {
	for _, kind := range []string{"ffplay", "vlc"} {
		args := playerArgs(kind, 144)
		if args[len(args)-1] != streamURL {
			t.Fatalf("%s args=%v", kind, args)
		}
	}
}

func TestFindPlayerUnknown(t *testing.T) {
	if _, p := findPlayer("nope"); p != "" {
		t.Fatalf("unexpected %s", p)
	}
}

func TestPlayerArgsCarryFps(t *testing.T) {
	// Regression: no fps hint -> player assumes ~25 fps -> unbounded
	// queue -> ~20 s latency at 864p120.
	ff := strings.Join(playerArgs("ffplay", 144), " ")
	if !strings.Contains(ff, "-framerate 144") {
		t.Fatalf("ffplay args missing framerate: %s", ff)
	}
	vlc := strings.Join(playerArgs("vlc", 120), " ")
	if !strings.Contains(vlc, "--hevc-fps=120") {
		t.Fatalf("vlc args missing hevc-fps: %s", vlc)
	}
	if strings.Contains(vlc, "--network-caching=1000") {
		t.Fatalf("vlc caching too high: %s", vlc)
	}
}
