package main

import (
	"strings"
	"testing"
)

func alarmPacket(metrics ...metric) *hudPacket {
	return &hudPacket{hud: &hudData{metrics: metrics}}
}

func TestHudAlarms(t *testing.T) {
	a := newHudAlarms()
	// v12: all alarms default OFF (user request).
	for _, it := range a.items {
		if it.enabled {
			t.Fatalf("alarm %s defaults on, want all off", it.key)
		}
	}
	// Enable battery+rc for the trigger tests below.
	a.byKey("battery").enabled = true
	a.byKey("rc").enabled = true
	healthy := alarmPacket(
		metric{id: 1, valid: true, label: "CELL", value: "4.10"},
		metric{id: 3, valid: true, label: "LQ", value: "95"})
	if b := a.evaluate(healthy); b != "" {
		t.Fatalf("healthy banner %q", b)
	}
	low := alarmPacket(
		metric{id: 1, valid: true, label: "CELL", value: "3.42"},
		metric{id: 3, valid: true, label: "LQ", value: "22"})
	b := a.evaluate(low)
	if !strings.Contains(b, "BATTERY 3.42V < 3.50V") ||
		!strings.Contains(b, "RC 22% < 30%") {
		t.Fatalf("low banner %q", b)
	}
	// Hysteresis holds inside the band, clears above it.
	hold := alarmPacket(metric{id: 1, valid: true, label: "CELL", value: "3.52"})
	if !strings.Contains(a.evaluate(hold), "BATTERY") {
		t.Fatal("hysteresis should hold at 3.52")
	}
	clear := alarmPacket(metric{id: 1, valid: true, label: "CELL", value: "3.56"})
	if b := a.evaluate(clear); b != "" {
		t.Fatalf("hysteresis should clear at 3.56, got %q", b)
	}
	// Invalid/missing/nil never alarm.
	invalid := alarmPacket(metric{id: 1, valid: false, label: "CELL", value: "--"})
	if b := a.evaluate(invalid); b != "" {
		t.Fatalf("invalid banner %q", b)
	}
	if b := a.evaluate(nil); b != "" {
		t.Fatalf("nil banner %q", b)
	}
}

func TestHudAlarmPackScaling(t *testing.T) {
	a := newHudAlarms()
	a.byKey("battery").enabled = true // defaults all OFF (v12)
	full := alarmPacket(metric{id: 1, valid: true, label: "PACK", value: "16.40"})
	if b := a.evaluate(full); b != "" {
		t.Fatalf("4S full banner %q", b)
	}
	low := alarmPacket(metric{id: 1, valid: true, label: "PACK", value: "13.80"})
	if b := a.evaluate(low); !strings.Contains(b, "BATTERY 13.80V < 14.00V") {
		t.Fatalf("4S low banner %q", b)
	}
	a.byKey("battery").threshold = 14.40
	direct := alarmPacket(metric{id: 1, valid: true, label: "PACK", value: "14.20"})
	if b := a.evaluate(direct); !strings.Contains(b, "< 14.40V") {
		t.Fatalf("pack threshold direct %q", b)
	}
}

func TestHudAlarmAdjustAndSettings(t *testing.T) {
	a := newHudAlarms()
	rc := a.byKey("rc")
	rc.adjust(1)
	if rc.threshold != 35 {
		t.Fatalf("rc step %v", rc.threshold)
	}
	for i := 0; i < 30; i++ {
		rc.adjust(-1)
	}
	if rc.threshold != 0 {
		t.Fatalf("rc clamp %v", rc.threshold)
	}
	mcs := a.byKey("mcs")
	for i := 0; i < 10; i++ {
		mcs.adjust(-1)
	}
	if mcs.threshold != -2 {
		t.Fatalf("mcs clamp %v", mcs.threshold)
	}
	lines := a.settingsLines(0)
	if len(lines) != len(a.items)+2 ||
		!strings.HasPrefix(lines[1], "> [ ] BATTERY") {
		t.Fatalf("settings lines %q", lines)
	}
}
