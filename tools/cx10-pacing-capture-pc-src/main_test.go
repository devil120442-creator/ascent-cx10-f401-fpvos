package main

import (
	"encoding/binary"
	"math"
	"testing"
)

// rec builds one 56-byte ltrace record (t, ev, a, b).
func rec(t uint64, ev uint8, a uint32, b uint64) []byte {
	buf := make([]byte, recSize)
	binary.LittleEndian.PutUint64(buf[0:], t)
	buf[8] = ev
	binary.LittleEndian.PutUint32(buf[12:], a)
	binary.LittleEndian.PutUint64(buf[16:], b)
	return buf
}

// synthetic120: 240 pictures at 120 fps, every second one presented
// on a perfect 16.667 ms vblank grid. Expect repeats 0, presented
// ~50%, present interval med ~16.67 ms.
func synthetic120() []byte {
	var data []byte
	for i := 0; i < 240; i++ {
		pts := uint32(1000 + i)
		t := uint64(i) * 8333 // first slice arrival, us
		data = append(data, rec(t, evCap, pts, t-1000)...)
		data = append(data, rec(t+100, evAu, pts, 0)...)
		data = append(data, rec(t+200, evDecPut, pts, t+500)...)
		data = append(data, rec(t+2000, evDecOut, pts, 0)...)
		data = append(data, rec(t+3000, evRender, pts, uint64(i))...) // fb id = i
		if i%2 == 0 {
			vblank := uint64(i/2+1) * 16667
			data = append(data, rec(vblank, evFlip, uint32(i), vblank)...)
		}
	}
	return data
}

func TestAnalyzeSynthetic120(t *testing.T) {
	res := analyzeTrace(synthetic120(), 60)
	if res.Pictures != 240 {
		t.Errorf("pictures=%d want 240", res.Pictures)
	}
	if res.Flips != 120 {
		t.Errorf("flips=%d want 120", res.Flips)
	}
	if res.Repeats != 0 {
		t.Errorf("repeats=%d want 0", res.Repeats)
	}
	if res.Late != 0 {
		t.Errorf("late=%d want 0", res.Late)
	}
	if math.Abs(res.PresentedRatio-0.5) > 0.01 {
		t.Errorf("presented ratio=%.3f want ~0.50", res.PresentedRatio)
	}
	t.Log("\n" + res.Text)
}

// A 33.3 ms present gap (missed vblank) must infer repeats > 0 and
// count as a late interval.
func TestAnalyzeGapRepeats(t *testing.T) {
	var data []byte
	flips := []uint64{16667, 33334, 66668, 83335} // one 33.3ms gap
	for i, v := range flips {
		pts := uint32(2000 + i)
		t := v - 10000
		data = append(data, rec(t, evCap, pts, t-1000)...)
		data = append(data, rec(t+200, evDecPut, pts, t+500)...)
		data = append(data, rec(t+2000, evDecOut, pts, 0)...)
		data = append(data, rec(t+3000, evRender, pts, uint64(i))...)
		data = append(data, rec(v, evFlip, uint32(i), v)...)
	}
	res := analyzeTrace(data, 60)
	if res.Repeats < 1 {
		t.Errorf("repeats=%d want >=1", res.Repeats)
	}
	if res.Late != 1 {
		t.Errorf("late=%d want 1", res.Late)
	}
	t.Log("\n" + res.Text)
}

func TestAnalyzeEmpty(t *testing.T) {
	res := analyzeTrace(nil, 60)
	if res.Events != 0 || res.Pictures != 0 || res.Flips != 0 {
		t.Errorf("empty trace: %+v", res)
	}
}

func TestParseCmdlineScan(t *testing.T) {
	scan := "PID 123 /usr/bin/kestrel-gnd --assets /usr/share/kestrel/ui --trace-dir /tmp --settings /persist/s\n" +
		"PID 124 sh -c for d in /proc/[0-9]*; do kestrel trace-dir; done\n" +
		scanSentinel + "\n"
	kestrel, dir, complete, lines := parseCmdlineScan(scan)
	if !kestrel || !complete || dir != "/tmp" {
		t.Errorf("kestrel=%v dir=%q complete=%v", kestrel, dir, complete)
	}
	if len(lines) != 1 {
		t.Errorf("kept lines=%d want 1 (scan shell dropped): %v", len(lines), lines)
	}

	// kestrel without --trace-dir: the first-class stop case.
	kestrel, dir, complete, _ = parseCmdlineScan(
		"PID 123 /usr/bin/kestrel-gnd --assets /usr/share/kestrel/ui\n" + scanSentinel + "\n")
	if !kestrel || !complete || dir != "" {
		t.Errorf("no-trace case: kestrel=%v dir=%q complete=%v", kestrel, dir, complete)
	}

	// --trace-dir=DIR form, non-kestrel name.
	_, dir, _, _ = parseCmdlineScan("PID 9 /opt/receiver --trace-dir=/run/trace\n" + scanSentinel)
	if dir != "/run/trace" {
		t.Errorf("equals form dir=%q", dir)
	}

	// Truncated scan (no sentinel): inconclusive.
	_, _, complete, _ = parseCmdlineScan("PID 123 /usr/bin/kestrel-gnd\n")
	if complete {
		t.Error("missing sentinel must be incomplete")
	}
}

func TestValidTraceDir(t *testing.T) {
	for _, ok := range []string{"/tmp", "/run/kestrel-trace", "/mnt/sd/.trace_1"} {
		if !validTraceDir(ok) {
			t.Errorf("%q should be valid", ok)
		}
	}
	for _, bad := range []string{"", "tmp", "/tmp;rm -rf /", "/tmp/$(id)", "/a/../b", "/tmp x", "/tmp'"} {
		if validTraceDir(bad) {
			t.Errorf("%q should be rejected", bad)
		}
	}
}

func TestValidateDownload(t *testing.T) {
	if err := validateDownload(56*100, 56*100); err != nil {
		t.Errorf("complete: %v", err)
	}
	if err := validateDownload(56*99, 56*100); err == nil {
		t.Error("truncated must fail")
	}
	if err := validateDownload(100, 100); err == nil {
		t.Error("non-multiple of 56 must fail")
	}
	if err := validateDownload(0, 0); err == nil {
		t.Error("empty must fail")
	}
	if err := validateDownload(56, -1); err == nil {
		t.Error("absent remote must fail")
	}
}

func TestParseBinState(t *testing.T) {
	st, ok := parseBinState("123456\n1734500000\nreq=0\n")
	if !ok || st.size != 123456 || st.mtime != 1734500000 || st.req {
		t.Errorf("state=%+v ok=%v", st, ok)
	}
	st, ok = parseBinState("-1\n0\nreq=1\n")
	if !ok || st.size != -1 || !st.req {
		t.Errorf("absent state=%+v ok=%v", st, ok)
	}
	if _, ok := parseBinState("garbage\n"); ok {
		t.Error("garbage must not parse")
	}
	// Stale-file guard: same size+mtime is not a fresh capture.
	pre := binState{size: 5600, mtime: 100}
	if (binState{size: 5600, mtime: 100}).changedFrom(pre) {
		t.Error("identical state must not count as changed")
	}
	if !(binState{size: 5600, mtime: 130}).changedFrom(pre) {
		t.Error("new mtime must count as changed")
	}
	if (binState{size: -1}).changedFrom(pre) {
		t.Error("absent bin must not count as changed")
	}
}
