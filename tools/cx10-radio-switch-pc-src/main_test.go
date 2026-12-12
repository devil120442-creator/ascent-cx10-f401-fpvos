package main

import (
	"io"
	"strings"
	"testing"
)

func TestParseConfValue(t *testing.T) {
	cases := []struct{ conf, want string }{
		{"", ""},
		{"ar8030_firmware: 0\n", "0"},
		{"ar8030_firmware: 1\n", "1"},
		{"other: 3\nar8030_firmware: 0\ntx_power_mw: 150\n", "0"},
		{"ar8030_firmware: 0\nar8030_firmware: 1\n", "1"}, // 最後一筆
		{"ar8030_firmware:2\n", ""},
		{"ar8030_firmware: stock\n", ""},
		{"sky_A6D1D58C_ar8030_firmware: 0\n", ""}, // per-air 鍵不算
	}
	for _, c := range cases {
		if got := parseConfValue(c.conf); got != c.want {
			t.Errorf("parseConfValue(%q)=%q want %q", c.conf, got, c.want)
		}
	}
}

func TestEffectiveSel(t *testing.T) {
	cases := []struct{ conf, flag, want string }{
		{"0", "open8030", "stock"},
		{"1", "stock", "open8030"},
		{"", "stock", "stock"},
		{"", "open8030", "open8030"},
		{"", "", "open8030"},
		{"", "bogus", "open8030"},
	}
	for _, c := range cases {
		if got := effectiveSel(c.conf, c.flag); got != c.want {
			t.Errorf("effectiveSel(%q,%q)=%q want %q", c.conf, c.flag, got, c.want)
		}
	}
}

type mockRunner struct {
	conf string
	flag string
	cmds []string
}

func (m *mockRunner) run(cmd string) (string, error) {
	m.cmds = append(m.cmds, cmd)
	switch {
	case strings.Contains(cmd, "cat "+confPath):
		if m.conf == "" {
			return "__NOCONF__\n__CX10_END_RC=0\n", nil
		}
		return m.conf + "__CX10_END_RC=0\n", nil
	case strings.Contains(cmd, "cat "+flagPath):
		if m.flag == "" {
			return "NONE\n__CX10_END_RC=0\n", nil
		}
		return m.flag + "\n__CX10_END_RC=0\n", nil
	case strings.Contains(cmd, "dmesg"):
		return "arlink mmc1:0001:1: uploaded open8030.img\n__CX10_END_RC=0\n", nil
	case strings.Contains(cmd, "sed -i"):
		// 模擬寫入成功：依指令內容更新狀態
		if strings.Contains(cmd, "ar8030_firmware: 0") {
			m.conf = "ar8030_firmware: 0\n"
			m.flag = "stock"
		} else {
			m.conf = "ar8030_firmware: 1\n"
			m.flag = "open8030"
		}
		return "", nil
	}
	return "", nil
}

func TestWriteSelStock(t *testing.T) {
	m := &mockRunner{conf: "ar8030_firmware: 1\n", flag: "open8030"}
	if err := writeSel(m, "stock", io.Discard); err != nil {
		t.Fatal(err)
	}
	if m.conf != "ar8030_firmware: 0\n" || m.flag != "stock" {
		t.Fatalf("state conf=%q flag=%q", m.conf, m.flag)
	}
	joined := strings.Join(m.cmds, "\n")
	if !strings.Contains(joined, "S60kestrel-gnd stop") {
		t.Error("writeSel should stop kestrel first")
	}
}

func TestWriteSelVerifyFail(t *testing.T) {
	m := &mockRunner{conf: "ar8030_firmware: 1\n", flag: "open8030"}
	// 讓寫入不生效：攔截 sed 指令不更新狀態
	broken := &brokenRunner{m}
	if err := writeSel(broken, "stock", io.Discard); err == nil {
		t.Fatal("expected verify failure")
	}
}

type brokenRunner struct{ m *mockRunner }

func (b *brokenRunner) run(cmd string) (string, error) {
	if strings.Contains(cmd, "sed -i") {
		return "", nil // 假裝成功但不改狀態
	}
	return b.m.run(cmd)
}
