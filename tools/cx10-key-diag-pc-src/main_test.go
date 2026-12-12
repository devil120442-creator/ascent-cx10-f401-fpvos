package main

import (
	"bytes"
	"strings"
	"testing"
)

type mockRunner struct{ outs []string }

func (m *mockRunner) run(cmd string) (string, error) {
	if len(m.outs) == 0 {
		return "", nil
	}
	out := m.outs[0]
	m.outs = m.outs[1:]
	return out, nil
}

func TestRunCheckedTruncationRetry(t *testing.T) {
	m := &mockRunner{outs: []string{"partial", "full\n__CX10_END_RC=0\n"}}
	var log bytes.Buffer
	out, err := runChecked(m, "ls", &log)
	if err != nil || out != "full\n" {
		t.Fatalf("out=%q err=%v", out, err)
	}
}

func TestDecodeMV(t *testing.T) {
	// ok=1400mV: (raw>>4)&0xff = 1400/12.9 ≈ 108.5 → 109 → 1406mV
	mv, key := decodeMV(109 << 4)
	if key != "ok" || mv < 1390 || mv > 1420 {
		t.Fatalf("mv=%d key=%q", mv, key)
	}
	// 放開約 3300mV（0xff）不應命中
	if _, key := decodeMV(0xfff0); key != "" {
		t.Fatalf("放開不應命中，key=%q", key)
	}
}

func TestParseI2CTransfer(t *testing.T) {
	raw, ok := parseI2CTransfer("0x6d 0x30\n")
	if !ok || raw != 0x6d30 {
		t.Fatalf("raw=%x ok=%v", raw, ok)
	}
	if _, ok := parseI2CTransfer("Error: Could not open file"); ok {
		t.Fatal("錯誤輸出不應解析成功")
	}
	if !strings.Contains("0x54", "54") {
		t.Fatal("sanity")
	}
}

func TestVerdict(t *testing.T) {
	cases := []struct {
		runtime, log, want string
	}{
		{devRuntimeSHA, "INPUT control=x\npanel: ADC=ready LINK=n/a beeper=ready\n", "gnd401 已開啟"},
		{devRuntimeSHA, "panel: ADC=unavailable LINK=n/a beeper=unavailable\n", "open 或 flock"},
		{louRuntimeSHA, "INPUT control=x\n", "lou 原版"},
		{devRuntimeSHA, "INPUT control=x\n", "無任何 panel: 行"},
		{devRuntimeSHA, "panel: no front panel known for this board\n", "compatible 未命中"},
		{devRuntimeSHA, "panel: ADC=ready LINK=n/a beeper=ready\npanel: key=enter\n", "事件有產生"},
	}
	for _, c := range cases {
		joined := strings.Join(verdict(c.runtime, c.log), "\n")
		if !strings.Contains(joined, c.want) {
			t.Fatalf("verdict(%q,%q) 缺 %q：\n%s", c.runtime, c.log, c.want, joined)
		}
	}
}
