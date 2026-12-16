package main

import (
	"strings"
	"testing"
	"time"
)

func TestParseAndVerdict(t *testing.T) {
	conf := "sky_ABCD1234_ch0_w: 1536\nsky_ABCD1234_ch0_h: 864\nsky_ABCD1234_ch0_fps: 120\nother: 1\n"
	w, h, fps, ok := confMode(conf, "sky_ABCD1234")
	if !ok || w != 1536 || h != 864 || fps != 120 {
		t.Fatalf("confMode %d %d %d %v", w, h, fps, ok)
	}
	key, w, h, fps, ok := lastRestored("ar8030: [sky_ABCD1234] restored camera cfg: ch0=1536x864@120 ev=0\n")
	if !ok || key != "sky_ABCD1234" || w != 1536 || h != 864 || fps != 120 {
		t.Fatalf("lastRestored %s %d %d %d %v", key, w, h, fps, ok)
	}
	if strings.Contains(redact("sky_ABCD1234_ch0_fps: 60"), "ABCD1234") {
		t.Fatal("redact leaked key")
	}
	var o observation
	t0 := time.Unix(0, 0)
	observe("ar8030: SET_CHN_RES ch0 1536x864@60 seq=0x01 -> 6\n"+
		"ar8030: air unit reports ch0=1536x864@60 ev=0\n"+
		"ar8030: rx=1 nals=1 frames=1000 lost=0 msp=0 mcs=6 bw=20 MHz link=12.00 Mbps video=7.00 Mbps dist=0\n", t0, &o)
	observe("ar8030: rx=1 nals=1 frames=1600 lost=0 msp=0 mcs=6 bw=20 MHz link=12.00 Mbps video=7.00 Mbps dist=0\n",
		t0.Add(10*time.Second), &o)
	rate, rateOK := fpsRate(o.samples, 9*time.Second)
	if !rateOK || rate != 60 {
		t.Fatalf("rate %v %v", rate, rateOK)
	}
	if verdict(o, rate, rateOK) != msgAccepted60 {
		t.Fatalf("verdict %q", verdict(o, rate, rateOK))
	}
	var r observation
	observe("ar8030: SET_CHN_RES ch0 1536x864@60 seq=0x01 -> 6\n"+
		"ar8030: SET_CHN_RES not acknowledged after 3 sends - given up\n", t0, &r)
	if verdict(r, 0, false) != msgRejected {
		t.Fatalf("reject verdict %q", verdict(r, 0, false))
	}
	var n observation
	if verdict(n, 0, false) != msgNoSetChn {
		t.Fatalf("no-setchn verdict %q", verdict(n, 0, false))
	}
}
