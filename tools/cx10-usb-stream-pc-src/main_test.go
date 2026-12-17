package main

import (
	"strings"
	"testing"
)

func TestStreamURLPort8080(t *testing.T) {
	if streamURL != "http://192.168.3.1:8080/stream.ts" {
		t.Fatalf("streamURL=%s", streamURL)
	}
	if strings.Contains(streamURL, ":8000/") {
		t.Fatal("wrong port 8000")
	}
}

func TestPlayerArgsContainURL(t *testing.T) {
	for _, kind := range []string{"ffplay", "mpv", "vlc"} {
		args := playerArgs(kind, "")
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

func TestPlayerArgsTSNoFpsGuess(t *testing.T) {
	// r83 TS carries PTS: no fps hints, no raw-hevc forcing, and
	// ffplay -hwaccel must carry a value (v3 bug Dot flagged).
	for _, kind := range []string{"ffplay", "mpv", "vlc"} {
		args := strings.Join(playerArgs(kind, ""), " ")
		for _, bad := range []string{"framerate", "hevc-fps", "-f hevc", "demuxer-lavf-format"} {
			if strings.Contains(args, bad) {
				t.Fatalf("%s args still guess fps: %s", kind, args)
			}
		}
	}
	ff := strings.Join(playerArgs("ffplay", ""), " ")
	if !strings.Contains(ff, "-hwaccel auto") {
		t.Fatalf("ffplay -hwaccel needs a value: %s", ff)
	}
}

func TestPlayerArgsLowLatencyV5(t *testing.T) {
	// v5: 300 ms caching so VLC does not drop the 128 ms AAC frames
	// whose PTS trails the PCR clock (r112 PC silent, Android fine).
	vlc := strings.Join(playerArgs("vlc", "C:\\tmp\\vlc.log"), " ")
	for _, want := range []string{"--network-caching=300", "--live-caching=300", "--clock-synchro=0", "--avcodec-hw=any", "--file-logging", "--logfile=C:\\tmp\\vlc.log"} {
		if !strings.Contains(vlc, want) {
			t.Fatalf("vlc args missing %s: %s", want, vlc)
		}
	}
	if strings.Contains(vlc, "caching=0") {
		t.Fatalf("vlc zero caching drops late audio: %s", vlc)
	}
	ff := strings.Join(playerArgs("ffplay", ""), " ")
	for _, want := range []string{"nobuffer", "-framedrop"} {
		if !strings.Contains(ff, want) {
			t.Fatalf("ffplay args missing %s: %s", want, ff)
		}
	}
	mpv := strings.Join(playerArgs("mpv", ""), " ")
	if !strings.Contains(mpv, "--profile=low-latency") {
		t.Fatalf("mpv args: %s", mpv)
	}
}
