package main

import "testing"

func TestEmbeddedBinary(t *testing.T) {
	if len(kestrelAirBin) < 50000 {
		t.Fatalf("embedded kestrel-air too small: %d", len(kestrelAirBin))
	}
	if kestrelAirBin[0] != 0x7f || string(kestrelAirBin[1:4]) != "ELF" {
		t.Fatal("embedded binary is not ELF")
	}
	if len(sha256hex(kestrelAirBin)) != 64 {
		t.Fatal("sha256 hex length")
	}
}

func TestBoardFromHardware(t *testing.T) {
	if got := boardFromHardware("FPV-Ascent-Sky-472-V1.3-1.1"); got != "472" {
		t.Fatalf("got %q want 472", got)
	}
	if got := boardFromHardware("FPV-Ascent-Gnd-401-V1.1"); got != "" {
		t.Fatalf("goggles hardware must not parse, got %q", got)
	}
}

// v6 false-fail regression: deployed size+md5 matched exactly but the
// backup-size SSH read returned blank 10/10, and the tool reported
// "deploy not confirmed" for a binary that had landed.
func TestVerifyDeploy(t *testing.T) {
	const size = "124972"
	const md5 = "c9bceb8f19f6c6bd04f0293afe2f1293"
	cases := []struct {
		name                     string
		curSize, curMD5, bakSize string
		wantOK, wantWarn         bool
	}{
		{"match, backup present", size, md5, "116600", true, false},
		{"match, backup empty (v6 log)", size, md5, "", true, true},
		{"match, backup zero", size, md5, "0", true, true},
		{"size mismatch", "116600", md5, "116600", false, false},
		{"md5 mismatch", size, "00000000000000000000000000000000", "116600", false, false},
		{"size unreadable", "", md5, "116600", false, false},
		{"md5 unreadable", size, "", "116600", false, false},
		{"both unreadable, backup empty", "", "", "", false, false},
	}
	for _, c := range cases {
		ok, warn := verifyDeploy(c.curSize, size, c.curMD5, md5, c.bakSize)
		if ok != c.wantOK || (warn != "") != c.wantWarn {
			t.Errorf("%s: got ok=%v warn=%q, want ok=%v warn=%v", c.name, ok, warn, c.wantOK, c.wantWarn)
		}
	}
}

func TestParseLsSize(t *testing.T) {
	ls := "-rwxr-xr-x    1 root     root        116600 Nov 29  2026 /usrdata/fpv/air/kestrel-air.orig-phase2\nENDLSB\n"
	if got := parseLsSize(ls); got != "116600" {
		t.Fatalf("got %q want 116600", got)
	}
	missing := "ls: /usrdata/fpv/air/kestrel-air.orig-phase2: No such file or directory\nENDLSB\n"
	if got := parseLsSize(missing); got != "" {
		t.Fatalf("missing file: got %q want empty", got)
	}
	if got := parseLsSize(""); got != "" {
		t.Fatalf("blank: got %q want empty", got)
	}
	// A line for the deployed binary must not be mistaken for backup.
	other := "-rwxr-xr-x    1 root     root        124972 Nov 29  2026 /usrdata/fpv/air/kestrel-air\nENDLSB\n"
	if got := parseLsSize(other); got != "" {
		t.Fatalf("non-backup line: got %q want empty", got)
	}
}
