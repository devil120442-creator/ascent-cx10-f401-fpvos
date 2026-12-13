package main

import (
	"os/exec"
	"strings"
	"testing"
)

func TestScriptsShellSyntax(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh on this host")
	}
	for name, script := range map[string]string{
		"diag": diagScript, "mount": mountScript, "stop": stopScript,
		"restore": restoreScript(), "start": startScript, "post-reboot": postRebootScript,
	} {
		cmd := exec.Command("sh", "-n")
		cmd.Stdin = strings.NewReader(script)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s script syntax: %v\n%s", name, err, out)
		}
	}
}

func TestVerdictStable(t *testing.T) {
	ok := "SIG11=0\nHUD_PROCESS pid=525 executable=/opt/kestrel/bin/kestrel-hud restarts=0\n" +
		"  492 root /usr/sbin/kestrel-gnd-supervise /run/kestrel-gnd /usr/bin/kestrel-gnd-run\n" +
		"  493 root /opt/kestrel/bin/kestrel-gnd --settings /var/lib/kestrel/receiver.conf\n" +
		"  525 root /opt/kestrel/bin/kestrel-hud\n"
	samples := []sample{parseSample(ok), parseSample(ok), parseSample(ok)}
	if !verdict(samples) {
		t.Fatalf("stable samples should pass: %+v", samples)
	}
}

func TestVerdictCrash(t *testing.T) {
	crash := "SIG11=2\nHUD_PROCESS pid=525 executable=/opt/kestrel/bin/kestrel-hud restarts=0\n" +
		"  600 root /opt/kestrel/bin/kestrel-gnd\nsignal=11\n"
	ok := "SIG11=0\nHUD_PROCESS pid=700 x\n  699 root /opt/kestrel/bin/kestrel-gnd\n"
	if verdict([]sample{parseSample(crash), parseSample(ok), parseSample(ok)}) {
		t.Fatal("any signal=11 must fail")
	}
}

func TestVerdictPidChurn(t *testing.T) {
	a := "SIG11=0\nHUD_PROCESS pid=1 x\n  100 root /opt/kestrel/bin/kestrel-gnd\n"
	b := "SIG11=0\nHUD_PROCESS pid=2 x\n  200 root /opt/kestrel/bin/kestrel-gnd\n"
	if verdict([]sample{parseSample(a), parseSample(b)}) {
		t.Fatal("changing pid must fail")
	}
	if verdict([]sample{parseSample(a)}) {
		t.Fatal("single sample must fail")
	}
}

func TestSeedDefaults(t *testing.T) {
	if !strings.HasPrefix(seedUI, "KESTREL_UI_SETTINGS=1\n") {
		t.Fatal("ui.conf seed must start with KESTREL_UI_SETTINGS=1")
	}
	for _, kv := range []string{"theme=0", "fps=60", "hud=1", "ui_scale=10", "battery_cells=0"} {
		if !strings.Contains(seedUI, kv+"\n") {
			t.Fatalf("ui seed missing %s", kv)
		}
	}
	if n := strings.Count(strings.TrimSpace(seedUI), "\n"); n > 16 {
		t.Fatalf("ui seed exceeds loader line limit: %d", n)
	}
	for _, kv := range []string{"ascent_screen_height: 1080", "ascent_screen_hz: 60"} {
		if !strings.Contains(seedReceiver, kv) {
			t.Fatalf("receiver seed missing %s", kv)
		}
	}
}

func TestScriptsNeverFormatOrDelete(t *testing.T) {
	all := diagScript + mountScript + stopScript + restoreScript() + startScript + postRebootScript
	for _, bad := range []string{"mkfs", "fsck", "rm -rf", "rm -f", "dd if="} {
		if strings.Contains(all, bad) {
			t.Fatalf("script must not contain %q", bad)
		}
	}
	for _, want := range []string{"S45ar9311-sd", "exfat", "kestrel.bak-", "backup-*/sd-kestrel", "RESTORE_DONE ok=yes", "SD_MOUNTED=", "ar8030_firmware: 0", "/persist/fpvos/radio-fw", "ORIGINAL_USED=", "pre-fix3"} {
		if !strings.Contains(all, want) {
			t.Fatalf("script missing %q", want)
		}
	}
}

func TestMarker(t *testing.T) {
	out := "MODEL=Caddx Goggles L (AR9311)\nSD_MOUNTED=manual /dev/mmcblk0p1 exfat\n"
	if marker(out, "MODEL") != "Caddx Goggles L (AR9311)" {
		t.Fatal("model marker")
	}
	if marker(out, "SD_MOUNTED") != "manual /dev/mmcblk0p1 exfat" {
		t.Fatal("sd marker")
	}
	if marker(out, "BACKUP_USED") != "" {
		t.Fatal("absent marker must be empty")
	}
}
