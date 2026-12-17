package main

import (
	"strings"
	"testing"
)

func TestArgsQSV(t *testing.T) {
	args := ffmpegArgs(options{fps: 30, bitrate: "8M", size: "1280:720"}, "qsv")
	joined := strings.Join(args, " ")
	for _, want := range []string{"gdigrab", "hevc_qsv", "-bf 0", "-g 30",
		"scale=1280:720", "-f hevc pipe:1"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in %s", want, joined)
		}
	}
}

func TestArgsX265NativeSize(t *testing.T) {
	args := ffmpegArgs(options{fps: 60, bitrate: "12M"}, "x265")
	joined := strings.Join(args, " ")
	for _, want := range []string{"libx265", "zerolatency", "aud=1", "-g 60"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in %s", want, joined)
		}
	}
	if strings.Contains(joined, "scale=") {
		t.Errorf("native size must not scale: %s", joined)
	}
}
