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
	for _, kind := range []string{"ffplay", "mpv", "vlc"} {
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

func TestPlayerArgsLowLatencyV3(t *testing.T) {
	vlc := strings.Join(playerArgs("vlc", 120), " ")
	for _, want := range []string{"--network-caching=0", "--clock-synchro=0", "--avcodec-hw=any"} {
		if !strings.Contains(vlc, want) {
			t.Fatalf("vlc args missing %s: %s", want, vlc)
		}
	}
	ff := strings.Join(playerArgs("ffplay", 120), " ")
	for _, want := range []string{"-sync ext", "-hwaccel", "-framedrop"} {
		if !strings.Contains(ff, want) {
			t.Fatalf("ffplay args missing %s: %s", want, ff)
		}
	}
	mpv := strings.Join(playerArgs("mpv", 120), " ")
	if !strings.Contains(mpv, "--profile=low-latency") || !strings.Contains(mpv, "framerate=120") {
		t.Fatalf("mpv args: %s", mpv)
	}
}

func TestCountPictures(t *testing.T) {
	// IDR (type 19 -> 0x26 0x01) first slice, trailing (type 1 -> 0x02
	// 0x01) first slice, trailing non-first slice, SPS (type 33).
	data := []byte{
		0, 0, 1, 0x42, 0x01, 0x80,
		0, 0, 1, 0x26, 0x01, 0x80, 0x11, 0x22,
		0, 0, 1, 0x02, 0x01, 0x80, 0x33,
		0, 0, 1, 0x02, 0x01, 0x00, 0x44,
	}
	if got := countPictures(data); got != 2 {
		t.Fatalf("countPictures=%d want 2", got)
	}
}
