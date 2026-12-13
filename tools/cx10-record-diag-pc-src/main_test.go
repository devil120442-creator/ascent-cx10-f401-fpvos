package main

import (
	"io"
	"strings"
	"testing"
)

type fakeRunner struct{ outs []string }

func (f *fakeRunner) run(cmd string) (string, error) {
	if len(f.outs) == 0 {
		return "", io.EOF
	}
	out := f.outs[0]
	f.outs = f.outs[1:]
	return out, nil
}

func TestRunCheckedTruncation(t *testing.T) {
	r := &fakeRunner{outs: []string{"partial", "full\n__CX10_END_RC=0\n"}}
	out, err := runChecked(r, "true", io.Discard)
	if err != nil || out != "full\n" {
		t.Fatalf("out=%q err=%v", out, err)
	}
}

func joined(out map[string]string) string {
	return strings.Join(verdict(out), "\n")
}

const (
	mountRW   = "/dev/mmcblk0p1 /mnt/sd exfat rw,noatime,nodev,nosuid 0 0\n/dev/mmcblk0p1  59G  1G  58G   2% /mnt/sd\n"
	argSD     = "/proc/123/cmdline: /opt/kestrel/bin/kestrel-gnd --recordings /mnt/sd/fpvos/recordings \n"
	argNoSD   = "/proc/123/cmdline: /opt/kestrel/bin/kestrel-gnd --recordings /run/kestrel-gnd/no-sd/recordings \n"
	writeOK   = "WRITE_TEST_RC=0 removed=yes\n"
	writeSkip = "WRITE_TEST=SKIP not-rw-mounted\n"
)

func TestVerdictAllStorageOK(t *testing.T) {
	v := joined(map[string]string{"mounts": mountRW, "kestrel": argSD, "writetest": writeOK})
	for _, want := range []string{"[SD-OK]", "[REC-DIR-OK]", "[WRITE-OK]", "[STORAGE-OK]"} {
		if !strings.Contains(v, want) {
			t.Fatalf("missing %s in %q", want, v)
		}
	}
}

func TestVerdictMultiPartition(t *testing.T) {
	blk := "/dev/mmcblk0p1: TYPE=\"vfat\"\n/dev/mmcblk0p2: TYPE=\"exfat\"\n"
	v := joined(map[string]string{"mounts": "NO /mnt/sd MOUNT\n", "blk": blk, "kestrel": argNoSD, "writetest": writeSkip})
	for _, want := range []string{"[SD-NOT-MOUNTED]", "[SD-MULTI-FS]", "[REC-DIR-NOSD]", "[WRITE-SKIP]"} {
		if !strings.Contains(v, want) {
			t.Fatalf("missing %s in %q", want, v)
		}
	}
}

func TestVerdictNoCard(t *testing.T) {
	blk := "ls: /dev/mmcblk*: No such file or directory\n"
	v := joined(map[string]string{"mounts": "NO /mnt/sd MOUNT\n", "blk": blk, "kestrel": argNoSD, "writetest": writeSkip})
	if !strings.Contains(v, "[SD-NO-CARD]") {
		t.Fatalf("verdict=%q", v)
	}
}

func TestVerdictUnsupportedFS(t *testing.T) {
	blk := "brw------- 1 root root 179, 0 /dev/mmcblk0\n/dev/mmcblk0p1: TYPE=\"ntfs\"\n"
	v := joined(map[string]string{"mounts": "NO /mnt/sd MOUNT\n", "blk": blk, "kestrel": argNoSD, "writetest": writeSkip})
	if !strings.Contains(v, "[SD-NO-FS]") {
		t.Fatalf("verdict=%q", v)
	}
}

func TestVerdictReadOnlyAndWriteFail(t *testing.T) {
	ro := "/dev/mmcblk0p1 /mnt/sd exfat ro,noatime 0 0\n"
	v := joined(map[string]string{"mounts": ro, "kestrel": argNoSD, "writetest": "dd: writing: Read-only file system\nWRITE_TEST_RC=1 removed=yes\n"})
	for _, want := range []string{"[SD-READONLY]", "[WRITE-FAIL]"} {
		if !strings.Contains(v, want) {
			t.Fatalf("missing %s in %q", want, v)
		}
	}
	if strings.Contains(v, "[STORAGE-OK]") {
		t.Fatalf("unexpected STORAGE-OK in %q", v)
	}
}

func TestVerdictKestrelMissingFull(t *testing.T) {
	full := "/dev/mmcblk0p1 /mnt/sd exfat rw,noatime 0 0\n/dev/mmcblk0p1  59G  59G  0  100% /mnt/sd\n"
	v := joined(map[string]string{"mounts": full, "kestrel": "", "writetest": writeOK})
	for _, want := range []string{"[KESTREL-NOT-RUNNING]", "[SD-FULL?]"} {
		if !strings.Contains(v, want) {
			t.Fatalf("missing %s in %q", want, v)
		}
	}
}

func TestWriteTestGuarded(t *testing.T) {
	// The only write must stay guarded by the rw-mount check and
	// must remove the test file.
	for _, want := range []string{"/proc/mounts", ".cx10-write-test", "rm -f", "count=1024"} {
		if !strings.Contains(writeTestCmd, want) {
			t.Fatalf("writeTestCmd missing %q", want)
		}
	}
	if strings.Contains(writeTestCmd, "mkdir") {
		t.Fatalf("writeTestCmd must not mkdir: %q", writeTestCmd)
	}
}
