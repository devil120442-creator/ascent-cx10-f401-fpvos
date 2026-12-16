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
		args := playerArgs(kind)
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
		args := strings.Join(playerArgs(kind), " ")
		for _, bad := range []string{"framerate", "hevc-fps", "-f hevc", "demuxer-lavf-format"} {
			if strings.Contains(args, bad) {
				t.Fatalf("%s args still guess fps: %s", kind, args)
			}
		}
	}
	ff := strings.Join(playerArgs("ffplay"), " ")
	if !strings.Contains(ff, "-hwaccel auto") {
		t.Fatalf("ffplay -hwaccel needs a value: %s", ff)
	}
}

func TestPlayerArgsLowLatencyV4(t *testing.T) {
	vlc := strings.Join(playerArgs("vlc"), " ")
	for _, want := range []string{"--network-caching=0", "--clock-synchro=0", "--avcodec-hw=any"} {
		if !strings.Contains(vlc, want) {
			t.Fatalf("vlc args missing %s: %s", want, vlc)
		}
	}
	ff := strings.Join(playerArgs("ffplay"), " ")
	for _, want := range []string{"nobuffer", "-framedrop"} {
		if !strings.Contains(ff, want) {
			t.Fatalf("ffplay args missing %s: %s", want, ff)
		}
	}
	mpv := strings.Join(playerArgs("mpv"), " ")
	if !strings.Contains(mpv, "--profile=low-latency") {
		t.Fatalf("mpv args: %s", mpv)
	}
}
