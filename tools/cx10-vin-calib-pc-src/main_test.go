package main

import (
	"io"
	"math"
	"strings"
	"testing"
)

func TestFindHwmon(t *testing.T) {
	list := "/sys/class/hwmon/hwmon0 ar9311_temp\n/sys/class/hwmon/hwmon1 other\n"
	if got := findHwmon(list); got != "/sys/class/hwmon/hwmon0" {
		t.Errorf("findHwmon=%q", got)
	}
	list2 := "/sys/class/hwmon/hwmon0 other\n/sys/class/hwmon/hwmon2 ar9311_temp\n"
	if got := findHwmon(list2); got != "/sys/class/hwmon/hwmon2" {
		t.Errorf("findHwmon=%q", got)
	}
	if got := findHwmon("/sys/class/hwmon/hwmon0 other\n"); got != "" {
		t.Errorf("findHwmon no match=%q", got)
	}
	if got := findHwmon(""); got != "" {
		t.Errorf("findHwmon empty=%q", got)
	}
}

func TestParseSamples(t *testing.T) {
	got := parseSamples("1850\n1852\n\ncat: error\n1848\n")
	want := []int{1850, 1852, 1848}
	if len(got) != len(want) {
		t.Fatalf("parseSamples=%v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("parseSamples=%v want %v", got, want)
		}
	}
}

func TestSampleStats(t *testing.T) {
	avg, min, max, std := sampleStats([]int{1800, 1900, 2000})
	if avg != 1900 || min != 1800 || max != 2000 {
		t.Errorf("stats avg=%v min=%d max=%d", avg, min, max)
	}
	if math.Abs(std-81.65) > 0.1 {
		t.Errorf("std=%v", std)
	}
}

func TestParseVoltageInput(t *testing.T) {
	cases := []struct {
		in         string
		wantMV     float64
		wantMVFlag bool
		wantErr    bool
	}{
		{"7.42", 7420, false, false},
		{" 12.0V ", 12000, false, false},
		{"7420", 7420, true, false},
		{"0.5", 0, false, true},
		{"abc", 0, false, true},
		{"", 0, false, true},
		{"-3", 0, false, true},
		{"99999", 0, true, true},
	}
	for _, c := range cases {
		mv, wasMV, err := parseVoltageInput(c.in)
		if c.wantErr {
			if err == nil {
				t.Errorf("parseVoltageInput(%q) err=nil mv=%v", c.in, mv)
			}
			continue
		}
		if err != nil || mv != c.wantMV || wasMV != c.wantMVFlag {
			t.Errorf("parseVoltageInput(%q)=%v,%v,%v want %v,%v",
				c.in, mv, wasMV, err, c.wantMV, c.wantMVFlag)
		}
	}
}

func TestComputeRatio(t *testing.T) {
	// 供電 7.42V、pin 1855mV -> ratio 4000
	ratio, raw := computeRatio(7420, 1855)
	if ratio != 4000 || raw != 4000 {
		t.Errorf("computeRatio=%d,%v", ratio, raw)
	}
	// 四捨五入
	ratio, _ = computeRatio(7400, 1855)
	if ratio != 3989 {
		t.Errorf("computeRatio round=%d want 3989", ratio)
	}
}

func TestParseDTPropHex(t *testing.T) {
	if v, ok := parseDTPropHex(" 00 00 03 e8\n"); !ok || v != 1000 {
		t.Errorf("parseDTPropHex 1000=%d,%v", v, ok)
	}
	if v, ok := parseDTPropHex("00 00 00 01"); !ok || v != 1 {
		t.Errorf("parseDTPropHex 1=%d,%v", v, ok)
	}
	if _, ok := parseDTPropHex("MISSING\n"); ok {
		t.Errorf("parseDTPropHex MISSING ok=true")
	}
	if _, ok := parseDTPropHex(""); ok {
		t.Errorf("parseDTPropHex empty ok=true")
	}
}

// mockRunner 模擬 SSH 截斷：前 n 次回截斷輸出，之後完整。
type mockRunner struct {
	truncate int
	calls    int
}

func (m *mockRunner) run(cmd string) (string, error) {
	m.calls++
	if m.calls <= m.truncate {
		return "1850\n185", nil // 截斷：無 sentinel
	}
	return "1850\n1852\n__CX10_END_RC=0\n", nil
}

func TestRunCheckedTruncation(t *testing.T) {
	m := &mockRunner{truncate: 2}
	out, err := runChecked(m, "cat x", io.Discard)
	if err != nil {
		t.Fatalf("runChecked err=%v", err)
	}
	if !strings.Contains(out, "1852") || strings.Contains(out, "__CX10_END_RC=") {
		t.Errorf("runChecked out=%q", out)
	}
	if m.calls != 3 {
		t.Errorf("calls=%d want 3", m.calls)
	}
}
