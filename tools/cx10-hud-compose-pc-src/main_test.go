package main

import (
	"encoding/hex"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// encodeHudForTest mirrors hud_ipc::encode(HudData).
func encodeHudForTest() []byte {
	var b []byte
	u := func(v uint64, n int) {
		for i := 0; i < n; i++ {
			b = append(b, byte(v>>(8*i)))
		}
	}
	flag := func(v bool) {
		if v {
			u(1, 1)
		} else {
			u(0, 1)
		}
	}
	frac := func(v float32) { u(uint64(math.Float32bits(v)), 4) }
	text := func(s string) { u(uint64(len(s)), 2); b = append(b, s...) }
	flag(true)
	flag(true)
	flag(false)
	u(0, 4)
	text("")
	panels := []struct{ primary, unit, detail1, detail2 string }{
		{"16.80", "V", "ACRO  • \ue002 120m  ALT 35m", "\ue001   VRX 52C"},
		{"87", "km/h", "VTX 5800@20MHz • 500mW • 61C   \ue000", "12.0/20.0Mbps • 28ms • 864p120   \ue001"},
	}
	for _, p := range panels {
		flag(true)
		flag(false)
		flag(true)
		flag(true)
		flag(false)
		for i := 0; i < 8; i++ {
			frac(0.5)
		}
		text(p.primary)
		text(p.unit)
		text("12.3")
		text("A")
		text("ARMED 1'23\"")
		text("CELL")
		text("SAG")
		text(p.detail1)
		text(p.detail2)
	}
	flag(false)
	u(1, 2) // one metric
	u(1, 2)
	flag(true)
	flag(true)
	frac(0.5)
	text("PACK")
	text("16.80")
	text("V")
	u(2, 1)
	text("0")
	text("30")
	u(10, 1) // text scale
	for i := 0; i < 2; i++ {
		text("")
		text("   8.10V")
		text("")
		for j := 0; j < 4; j++ {
			u(0, 1)
		}
	}
	return b
}

func TestDecodeHud(t *testing.T) {
	d, err := decodeHud(encodeHudForTest())
	if err != nil {
		t.Fatal(err)
	}
	if d.panels[0].primary != "16.80" || d.panels[1].primaryUnit != "km/h" ||
		len(d.metrics) != 1 || d.textScale != 10 || d.panels[0].detail2Tail != "   8.10V" {
		t.Fatalf("unexpected decode: %+v", d)
	}
	if _, err := decodeHud([]byte{1, 2, 3}); err == nil {
		t.Fatal("truncated HUD accepted")
	}
}

func TestTelemetryAndRender(t *testing.T) {
	dir := t.TempDir()
	video := filepath.Join(dir, "fpvOS_0001.mp4")
	os.WriteFile(video, []byte("x"), 0o644)
	grid := make([]int, 53*20)
	copy(grid, []int{'H', 'U', 'D'})
	gridJSON := "["
	for i, g := range grid {
		if i > 0 {
			gridJSON += ","
		}
		gridJSON += itoa(g)
	}
	gridJSON += "]"
	content := `{"format":"kestrel.telemetry","version":1,"timebase":"mp4_microseconds","hud_codec":1}` + "\n" +
		`{"t_us":0,"type":"snapshot","data":{"values":{"osd.fresh":1},"text":{"clock":"21:47:23"},"grid":` + gridJSON +
		`,"hud_v1":"` + hex.EncodeToString(encodeHudForTest()) + `"}}` + "\n" +
		`{"t_us":1000000,"type":"update","data":{"grid_updates":[[0,88]]}}` + "\n" +
		`{"t_us":2000000,"type":"update","data":{"values":{"osd.fresh":` // truncated tail
	if err := os.WriteFile(video+".telemetry.jsonl", []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	samples, err := loadTelemetry(video + ".telemetry.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	if len(samples) != 2 || samples[1].grid[0] != 88 || samples[0].grid[0] != 'H' {
		t.Fatalf("unexpected samples: %d", len(samples))
	}
	if sampleAt(samples, 500000) == nil || sampleAt(samples, 10000000) != nil {
		t.Fatal("sampleAt freshness wrong")
	}
	if !isRecording(video) {
		t.Fatal("recording not detected")
	}
	r, err := newRenderer()
	if err != nil {
		t.Fatal(err)
	}
	hud, err := decodeHud(samples[0].hud)
	if err != nil {
		t.Fatal(err)
	}
	px := r.render(1536, 864, &samples[0], hud, samples[0].us)
	if len(px) != 1536*864*4 {
		t.Fatalf("overlay size %d", len(px))
	}
	nonzero := 0
	for i := 3; i < len(px); i += 4 {
		if px[i] > 0 {
			nonzero++
		}
	}
	if nonzero < 10000 {
		t.Fatalf("overlay nearly empty: %d px", nonzero)
	}
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	s := ""
	for v > 0 {
		s = string(rune('0'+v%10)) + s
		v /= 10
	}
	return s
}

// v4 layout regression: Betaflight OSD off by default (as on the goggles),
// canopy panels anchored bottom-left/right, centre bottom clear.
func TestRenderLayoutBFOffByDefault(t *testing.T) {
	r, err := newRenderer()
	if err != nil {
		t.Fatal(err)
	}
	hud, err := decodeHud(encodeHudForTest())
	if err != nil {
		t.Fatal(err)
	}
	s := &sample{values: map[string]float64{"osd.fresh": 1}, text: map[string]string{}}
	for i := range s.grid {
		s.grid[i] = 'H'
	}
	count := func(px []byte, x0, y0, x1, y1 int) int {
		n := 0
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				if px[(y*1536+x)*4+3] > 0 {
					n++
				}
			}
		}
		return n
	}
	*flagBFOSD = false
	px := r.render(1536, 864, s, hud, s.us)
	if n := count(px, 0, 0, 1536, 120); n != 0 {
		t.Fatalf("BF OSD drawn while off: %d px in top band", n)
	}
	if count(px, 0, 600, 380, 864) < 5000 || count(px, 1156, 600, 1536, 864) < 5000 {
		t.Fatal("canopy panels missing at bottom corners")
	}
	if n := count(px, 560, 700, 976, 864); n > 2000 {
		t.Fatalf("panels overlap centre bottom: %d px", n)
	}
	*flagBFOSD = true
	px = r.render(1536, 864, s, hud, s.us)
	*flagBFOSD = false
	if count(px, 0, 0, 1536, 120) == 0 {
		t.Fatal("BF OSD not drawn when enabled")
	}
}

func TestTrickReplay(t *testing.T) {
	s := &sample{us: 1000000, values: map[string]float64{
		"trick.on": 1, "trick.flying": 1, "trick.score": 300, "trick.tricks": 2,
		"trick.combo_n": 2, "trick.combo_mult": 2, "trick.combo_points": 200,
		"trick.combo_ms": 2500, "trick.combo_left_ms": 1800,
		"trick.have_last": 1, "trick.last_points": 300, "trick.last_kind": 0,
		"trick.last_turns": 2, "trick.last_age_ms": 500,
		"trick.banked_age_ms": -1, "trick.summary_age_ms": -1,
	}, text: map[string]string{"trick.last_name": "DOUBLE BACKFLIP"}}
	ts, ok := trickFromSample(s)
	if !ok || ts.lastName != "DOUBLE BACKFLIP" || ts.comboMult != 2 || ts.lastAgeMs != 500 {
		t.Fatalf("trick parse wrong: %+v ok=%v", ts, ok)
	}
	if !trickAnimating(s, s.us) || trickAnimating(s, s.us+10000000) {
		t.Fatal("trickAnimating window wrong")
	}
	r, err := newRenderer()
	if err != nil {
		t.Fatal(err)
	}
	px := r.render(1536, 864, s, nil, s.us)
	lit := 0
	for i := 3; i < len(px); i += 4 {
		if px[i] > 0 {
			lit++
		}
	}
	if lit == 0 {
		t.Fatal("trick overlay drew nothing")
	}
	// Old recordings without trick.* draw nothing and do not animate.
	old := &sample{us: 0, values: map[string]float64{}, text: map[string]string{}}
	if _, ok := trickFromSample(old); ok || trickAnimating(old, 0) {
		t.Fatal("legacy sample must have no tricks")
	}
}
