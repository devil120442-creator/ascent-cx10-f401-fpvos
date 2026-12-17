package main

import "testing"

func TestParsePnP(t *testing.T) {
	out := "USB\\VID_1D6B&PID_0104\\FPVOS-AR9311\tGoggles L - fpvOS\tOK\tNet\r\n" +
		"USB\\VID_1D6B&PID_0105&MI_00\\7&123\tAscent Goggles Gallery\tOK\tWPD\r\n" +
		"\r\n"
	devs := parsePnP(out)
	if len(devs) != 2 {
		t.Fatalf("want 2 devices, got %d", len(devs))
	}
	if devs[0].PID != "0104" || devs[1].PID != "0105" {
		t.Fatalf("PIDs wrong: %+v", devs)
	}
	if !hasPID(devs, "0105") || hasPID(devs, "9999") {
		t.Fatalf("hasPID wrong")
	}
}

func TestVerdict(t *testing.T) {
	if v := verdict(nil, false); v != msgVerdictNone {
		t.Fatalf("empty: %q", v)
	}
	if v := verdict([]pnpDevice{{PID: "0104"}}, false); v != msgVerdictOnlyNet {
		t.Fatalf("net only: %q", v)
	}
	if v := verdict([]pnpDevice{{PID: "0105"}}, false); v != msgVerdictOK {
		t.Fatalf("mtp: %q", v)
	}
	if v := verdict(nil, true); v != msgVerdictOK {
		t.Fatalf("saw mtp then gone: %q", v)
	}
	if v := verdict([]pnpDevice{{PID: "1234"}}, false); v != msgVerdictUnknown {
		t.Fatalf("unknown: %q", v)
	}
}
