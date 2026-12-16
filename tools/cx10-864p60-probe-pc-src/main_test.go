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

// v2 safety gating (Dot critique): backup md5 gate, restore all-three
// verdict, RC surfacing, fresh-log offset, edit scope.

type fakeRunner struct {
	outs  []string
	calls int
}

func (f *fakeRunner) run(cmd string) (string, error) {
	out := f.outs[f.calls]
	if f.calls < len(f.outs)-1 {
		f.calls++
	}
	return out, nil
}

func TestRunCheckedSurfacesRC(t *testing.T) {
	var log strings.Builder
	// Nonzero RC must be an error (v1 ignored it), body still returned.
	out, err := runChecked(&fakeRunner{outs: []string{"boom\n__CX10_END_RC=1\n"}}, "false", &log)
	if err == nil || !strings.Contains(err.Error(), "rc=1") || out != "boom\n" {
		t.Fatalf("rc surfacing: out=%q err=%v", out, err)
	}
	out, err = runChecked(&fakeRunner{outs: []string{"ok\n__CX10_END_RC=0\n"}}, "true", &log)
	if err != nil || out != "ok\n" {
		t.Fatalf("rc=0: out=%q err=%v", out, err)
	}
	// Truncated (no sentinel) then complete: re-read, do not judge.
	fr := &fakeRunner{outs: []string{"partial", "full\n__CX10_END_RC=0\n"}}
	out, err = runChecked(fr, "cat x", &log)
	if err != nil || out != "full\n" {
		t.Fatalf("truncation retry: out=%q err=%v", out, err)
	}
	if _, _, ok := parseRC("no sentinel"); ok {
		t.Fatal("parseRC accepted missing sentinel")
	}
	if _, _, ok := parseRC("__CX10_END_RC=abc"); ok {
		t.Fatal("parseRC accepted unparsable RC")
	}
}

func TestBackupGate(t *testing.T) {
	h := "0123456789abcdef0123456789abcdef"
	good := parseMD5s(h + "  " + confPath + "\n" + h + "  " + backupPath + "\n")
	if !backupOK(good, h) {
		t.Fatal("matching backup rejected")
	}
	// Mismatched pair: v1 proceeded anyway.
	bad := parseMD5s(h + "  " + confPath + "\n" +
		"ffffffffffffffffffffffffffffffff  " + backupPath + "\n")
	if backupOK(bad, h) {
		t.Fatal("mismatched backup accepted")
	}
	// Truncated reply: backup line missing.
	trunc := parseMD5s(h + "  " + confPath + "\n")
	if backupOK(trunc, h) {
		t.Fatal("truncated backup accepted")
	}
	// Pair matches each other but not preflight (conf changed under us).
	if backupOK(good, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa") {
		t.Fatal("preflight md5 mismatch accepted")
	}
	if backupOK(map[string]string{}, h) {
		t.Fatal("empty md5s accepted")
	}
}

func TestRestoreVerdictRequiresAllThree(t *testing.T) {
	if !(restoreChecks{true, true, true}).ok() {
		t.Fatal("all-true restore not ok")
	}
	// v1 returned airRep120 alone; each single failure must fail now.
	for _, c := range []restoreChecks{
		{false, true, true},  // md5 mismatch, air says 120
		{true, false, true},  // conf readback wrong
		{true, true, false},  // no fresh report (stale tail does not count)
		{false, false, true}, // v1 success case
		{},
	} {
		if c.ok() {
			t.Fatalf("restore %+v wrongly ok", c)
		}
		if len(c.failed()) == 0 {
			t.Fatalf("restore %+v names no failed check", c)
		}
	}
	if got := (restoreChecks{false, true, true}).failed(); len(got) != 1 ||
		!strings.Contains(got[0], "md5") {
		t.Fatalf("failed naming %v", got)
	}
}

func TestFreshOffset(t *testing.T) {
	cases := []struct {
		recInode string
		recSize  int64
		curInode string
		curSize  int64
		want     int64
	}{
		{"10", 1000, "10", 1500, 1000}, // append-only: skip pre-start bytes
		{"10", 1000, "10", 1000, 1000}, // nothing new yet
		{"10", 1000, "10", 200, 0},     // truncated on restart: all fresh
		{"10", 1000, "11", 5000, 0},    // rotated: new file all fresh
		{"", -1, "10", 5000, 0},        // unknown record: all fresh
		{"10", 1000, "", 1500, 1000},   // inode unreadable, size grew
	}
	for _, c := range cases {
		if got := freshOffset(c.recInode, c.recSize, c.curInode, c.curSize); got != c.want {
			t.Fatalf("freshOffset(%q,%d,%q,%d)=%d want %d",
				c.recInode, c.recSize, c.curInode, c.curSize, got, c.want)
		}
	}
	rc, size, inode := parseLogMeta("MARKER_RC=0\n12345\n678 /run/kestrel-gnd/current.log\nMETA_END\n")
	if rc != 0 || size != 12345 || inode != "678" {
		t.Fatalf("parseLogMeta %d %d %q", rc, size, inode)
	}
	rc, size, inode = parseLogMeta("MARKER_RC=1\nMETA_END\n")
	if rc != 1 || size != -1 || inode != "" {
		t.Fatalf("parseLogMeta missing %d %d %q", rc, size, inode)
	}
}

func TestEditScopeAndProcCount(t *testing.T) {
	before := confModes("sky_AAAA_ch0_w: 1536\nsky_AAAA_ch0_h: 864\nsky_AAAA_ch0_fps: 120\n" +
		"sky_BBBB_ch0_w: 1920\nsky_BBBB_ch0_h: 1080\nsky_BBBB_ch0_fps: 60\n")
	good := confModes("sky_AAAA_ch0_w: 1536\nsky_AAAA_ch0_h: 864\nsky_AAAA_ch0_fps: 60\n" +
		"sky_BBBB_ch0_w: 1920\nsky_BBBB_ch0_h: 1080\nsky_BBBB_ch0_fps: 60\n")
	if !editScopeOK(before, good, "sky_AAAA") {
		t.Fatal("clean edit rejected")
	}
	otherTouched := confModes("sky_AAAA_ch0_w: 1536\nsky_AAAA_ch0_h: 864\nsky_AAAA_ch0_fps: 60\n" +
		"sky_BBBB_ch0_w: 1920\nsky_BBBB_ch0_h: 1080\nsky_BBBB_ch0_fps: 120\n")
	if editScopeOK(before, otherTouched, "sky_AAAA") {
		t.Fatal("edit touching other unit accepted")
	}
	still120 := confModes("sky_AAAA_ch0_w: 1536\nsky_AAAA_ch0_h: 864\nsky_AAAA_ch0_fps: 120\n" +
		"sky_BBBB_ch0_w: 1920\nsky_BBBB_ch0_h: 1080\nsky_BBBB_ch0_fps: 60\n")
	if editScopeOK(before, still120, "sky_AAAA") {
		t.Fatal("no-op edit accepted")
	}
	if n, ok := parseProcCount("0\n"); !ok || n != 0 {
		t.Fatalf("proc count 0: %d %v", n, ok)
	}
	if n, ok := parseProcCount("2\n"); !ok || n != 2 {
		t.Fatalf("proc count 2: %d %v", n, ok)
	}
	if _, ok := parseProcCount("garbage"); ok {
		t.Fatal("garbage proc count accepted")
	}
}

func TestCurrentModeAfterMenuSwitch(t *testing.T) {
	// Hardware log 2026-12-16: linked at 720p60 (restored cfg), then
	// menu switched to 864p120; air report shows current mode.
	logText := "ar8030: [sky_ABCD1234] restored camera cfg: ch0=1280x720@60 ev=0\n" +
		"ar8030: air unit reports ch0=1280x720@60 ev=0\n" +
		"ar8030: SET_CHN_RES ch0 1536x864@120 seq=0x21 -> 18\n" +
		"ar8030: air unit reports ch0=1536x864@120 ev=0\n"
	key, w, h, fps, ok := currentMode(logText)
	if !ok || key != "sky_ABCD1234" || w != 1536 || h != 864 || fps != 120 {
		t.Fatalf("currentMode %s %d %d %d %v", key, w, h, fps, ok)
	}
	// Stale air report from a previous link must not override a newer
	// restored line.
	stale := "ar8030: air unit reports ch0=1536x864@120 ev=0\n" +
		"ar8030: [sky_ABCD1234] restored camera cfg: ch0=1280x720@60 ev=0\n"
	_, w, h, fps, ok = currentMode(stale)
	if !ok || w != 1280 || h != 720 || fps != 60 {
		t.Fatalf("stale currentMode %d %d %d %v", w, h, fps, ok)
	}
	// Later switch away from 864p120 must be seen too.
	away := logText + "ar8030: air unit reports ch0=1920x1080@60 ev=0\n"
	_, w, h, fps, _ = currentMode(away)
	if w != 1920 || h != 1080 || fps != 60 {
		t.Fatalf("away currentMode %d %d %d", w, h, fps)
	}
	if _, _, _, _, ok := currentMode("ar8030: air unit reports ch0=1536x864@120 ev=0\n"); ok {
		t.Fatal("no restored key accepted")
	}
}
