package main

import "testing"

func TestObserveAndVerdict(t *testing.T) {
	var o observation
	observe("ar8030: bandwidth gear 2 -> 5: air <- 12, ours -> 0\n"+
		"ar8030: bandwidth gear 5 kept: 180 pictures in 3 s\n"+
		"ar8030: rx=1 nals=1 frames=1 lost=0 msp=0 mcs=10 bw=40 MHz link=34.50 Mbps video=30.10 Mbps dist=0\n", &o)
	if !o.gearSeen || !o.kept || o.maxBW != 40 || o.maxLink != 34.50 {
		t.Fatalf("bad observation %+v", o)
	}
	if verdict(o) != msgSuccess {
		t.Fatalf("verdict %q", verdict(o))
	}
	var r observation
	observe("ar8030: bandwidth gear 5: no picture in 3 s - back to gear 2\n", &r)
	if verdict(r) != msgReverted {
		t.Fatalf("revert verdict %q", verdict(r))
	}
	var n observation
	if verdict(n) != msgNoGearLine {
		t.Fatalf("no-gear verdict %q", verdict(n))
	}
}
