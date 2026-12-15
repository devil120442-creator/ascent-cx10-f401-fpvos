package main

import "testing"

func TestClassifyUART(t *testing.T) {
	cases := []struct {
		name string
		data string
		want bootStage
	}{
		{"empty", "", stageNone},
		{"whitespace", " \r\n", stageNone},
		{"uboot only", "U-Boot 2019.07\nHit any key to stop autoboot\n", stageUBoot},
		{"kernel", "U-Boot\nStarting kernel ...\n[0.0] Linux version 5.10\n", stageKernel},
		{"init", "Linux version 5.10\nFreeing unused kernel image\nlogin: ", stageInit},
		{"console", "Please press Enter to activate this console", stageInit},
	}
	for _, c := range cases {
		if got := classifyUART([]byte(c.data)); got != c.want {
			t.Errorf("%s: got %s want %s", c.name, got, c.want)
		}
	}
}

func TestPickUARTPort(t *testing.T) {
	if got := pickUARTPort("COM9", []string{"COM23"}); got != "COM9" {
		t.Errorf("flag: %s", got)
	}
	if got := pickUARTPort("", []string{"COM3", "COM23"}); got != "COM23" {
		t.Errorf("prefer COM23: %s", got)
	}
	if got := pickUARTPort("", []string{"COM3"}); got != "COM3" {
		t.Errorf("first: %s", got)
	}
	if got := pickUARTPort("", nil); got != "" {
		t.Errorf("none: %q", got)
	}
}

func TestVerdict(t *testing.T) {
	if verdict(stageNone, false, 0) != msgVerdictNone {
		t.Error("none verdict")
	}
	if verdict(stageUBoot, false, 10) != msgVerdictUBoot {
		t.Error("uboot verdict")
	}
	if verdict(stageBooted, true, 0) != msgVerdictOKNoUART {
		t.Error("ok no uart verdict")
	}
	if verdict(stageBooted, true, 100) != msgVerdictOK {
		t.Error("ok verdict")
	}
}
