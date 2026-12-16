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
