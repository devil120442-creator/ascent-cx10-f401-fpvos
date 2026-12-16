package main

import "testing"

const confResidue = `sky_AABBCCDD_ch0_w: 1536
sky_AABBCCDD_ch0_h: 864
sky_AABBCCDD_ch0_fps: 60
sky_11223344_ch0_w: 1920
sky_11223344_ch0_h: 1080
sky_11223344_ch0_fps: 60
`

func TestDiagnoseResidueOnly(t *testing.T) {
	targets, unknown := diagnose(confModes(confResidue))
	if len(targets) != 1 || targets[0] != "sky_AABBCCDD" {
		t.Fatalf("targets=%v", targets)
	}
	if len(unknown) != 0 {
		t.Fatalf("unknown=%v (1080p60 is a known mode)", unknown)
	}
}

func TestDiagnoseUnknownNotTarget(t *testing.T) {
	conf := "sky_AABBCCDD_ch0_w: 1536\nsky_AABBCCDD_ch0_h: 864\nsky_AABBCCDD_ch0_fps: 90\n"
	targets, unknown := diagnose(confModes(conf))
	if len(targets) != 0 || len(unknown) != 1 {
		t.Fatalf("targets=%v unknown=%v", targets, unknown)
	}
}

func TestDiagnoseAllKnown(t *testing.T) {
	conf := "sky_AABBCCDD_ch0_w: 1536\nsky_AABBCCDD_ch0_h: 864\nsky_AABBCCDD_ch0_fps: 120\n" +
		"sky_11223344_ch0_w: 1280\nsky_11223344_ch0_h: 720\nsky_11223344_ch0_fps: 120\n"
	targets, unknown := diagnose(confModes(conf))
	if len(targets) != 0 || len(unknown) != 0 {
		t.Fatalf("targets=%v unknown=%v", targets, unknown)
	}
}

func TestRepairScopeOK(t *testing.T) {
	before := confModes(confResidue)
	after := confModes(`sky_AABBCCDD_ch0_w: 1536
sky_AABBCCDD_ch0_h: 864
sky_AABBCCDD_ch0_fps: 120
sky_11223344_ch0_w: 1920
sky_11223344_ch0_h: 1080
sky_11223344_ch0_fps: 60
`)
	if !repairScopeOK(before, after, []string{"sky_AABBCCDD"}) {
		t.Fatal("clean repair rejected")
	}
	after["sky_11223344"] = [3]int{1920, 1080, 120}
	if repairScopeOK(before, after, []string{"sky_AABBCCDD"}) {
		t.Fatal("other unit changed but accepted")
	}
}

func TestBackupOK(t *testing.T) {
	md5 := "0123456789abcdef0123456789abcdef"
	if !backupOK(map[string]string{confPath: md5, backupPath: md5}, md5) {
		t.Fatal("matching md5 rejected")
	}
	if backupOK(map[string]string{confPath: md5, backupPath: "ffffffffffffffffffffffffffffffff"}, md5) {
		t.Fatal("mismatched backup accepted")
	}
	if backupOK(map[string]string{confPath: md5}, md5) {
		t.Fatal("missing backup accepted")
	}
}

func TestFreshSeen(t *testing.T) {
	a, b := freshSeen("[sky_AABBCCDD] restored camera cfg: ch0=1536x864@120 ev=0\n")
	if !a || b {
		t.Fatalf("120: seen120=%v seen60=%v", a, b)
	}
	a, b = freshSeen("air unit reports ch0=1536x864@60\n")
	if a || !b {
		t.Fatalf("60: seen120=%v seen60=%v", a, b)
	}
}

func TestParseRC(t *testing.T) {
	body, rc, ok := parseRC("hello\n__CX10_END_RC=0\n")
	if !ok || rc != 0 || body != "hello\n" {
		t.Fatalf("body=%q rc=%d ok=%v", body, rc, ok)
	}
	if _, _, ok := parseRC("truncated, no sentinel"); ok {
		t.Fatal("markerless output accepted")
	}
}
