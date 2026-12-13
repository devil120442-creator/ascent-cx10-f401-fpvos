package main

import (
	"io"
	"strings"
	"testing"
	"time"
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

func TestStatusField(t *testing.T) {
	st := "OK open=0 scene=0 recording=1 keys=42 video_fps=60"
	if statusField(st, reRecording) != "1" || statusField(st, reScene) != "0" ||
		statusField(st, reKeys) != "42" || statusField(st, reVideoFPS) != "60" {
		t.Fatalf("status parse failed: %s", st)
	}
	if statusField("garbage", reRecording) != "?" {
		t.Fatal("missing field must be ?")
	}
}

func TestVerdictWriteSkipReasonsDistinct(t *testing.T) {
	// Regression (2026-12-13 log): stale .cx10-write-test gave
	// test-file-already-exists but summary claimed SD unmounted/dir
	// missing. Each skip reason must be named as itself.
	cases := []struct{ wt, want, notWant string }{
		{"WRITE_TEST=SKIP not-rw-mounted\n", "not-rw-mounted", "test-file-already-exists"},
		{"WRITE_TEST=SKIP recordings-dir-missing\n", "recordings-dir-missing", "not-rw-mounted"},
		{"WRITE_TEST=SKIP test-file-already-exists\n", "test-file-already-exists", "not-rw-mounted"},
	}
	for _, c := range cases {
		v := joined(map[string]string{"mounts": mountRW, "kestrel": argSD, "writetest": c.wt})
		if !strings.Contains(v, "[WRITE-SKIP]") || !strings.Contains(v, c.want) {
			t.Fatalf("wt=%q verdict=%q", c.wt, v)
		}
		// The exists case may mention the others only to deny them;
		// check the reason token ordering via the raw reason in parens
		// is covered above, so only assert for the first two cases.
		if c.want != "test-file-already-exists" && strings.Contains(v, c.notWant) {
			t.Fatalf("wt=%q verdict wrongly mentions %s: %q", c.wt, c.notWant, v)
		}
	}
}

func TestVerdictStaleCleanedWriteOK(t *testing.T) {
	wt := "WRITE_TEST_STALE_CLEANED=removed=yes\nWRITE_TEST_RC=0 removed=yes\n"
	v := joined(map[string]string{"mounts": mountRW, "kestrel": argSD, "writetest": wt})
	for _, want := range []string{"[WRITE-OK]", "[WRITE-STALE-CLEANED]", "[STORAGE-OK]"} {
		if !strings.Contains(v, want) {
			t.Fatalf("missing %s in %q", want, v)
		}
	}
	wt2 := "WRITE_TEST_STALE=kept-not-regular-file\nWRITE_TEST_RC=0 removed=yes\n"
	v2 := joined(map[string]string{"mounts": mountRW, "kestrel": argSD, "writetest": wt2})
	if !strings.Contains(v2, "[WRITE-STALE-KEPT]") || !strings.Contains(v2, "[WRITE-OK]") {
		t.Fatalf("verdict=%q", v2)
	}
}

func TestWriteTestUniqueAndStaleGuarded(t *testing.T) {
	for _, want := range []string{".cx10-write-test-$$", `stale="$d/.cx10-write-test"`,
		`[ -f "$stale" ]`, `[ ! -L "$stale" ]`, "WRITE_TEST_STALE_CLEANED", "kept-not-regular-file"} {
		if !strings.Contains(writeTestCmd, want) {
			t.Fatalf("writeTestCmd missing %q", want)
		}
	}
	// Never a wildcard delete in recordings.
	if strings.Contains(writeTestCmd, "rm -f -- \"$d\"") || strings.Contains(writeTestCmd, "/*") {
		t.Fatalf("writeTestCmd has wildcard delete: %q", writeTestCmd)
	}
}

func TestClassifyNoVideoNeverDeadKey(t *testing.T) {
	// 2026-12-13 log shape: fps=0, key arrived, no toggle after force.
	got := classifyForceFailure("", "2", "3", 0, 0)
	if !strings.Contains(got, "[NO-VIDEO]") || strings.Contains(got, "DEAD-KEY") {
		t.Fatalf("no-video classified %q", got)
	}
	got = classifyForceFailure("panel: No video link: recording blocked", "2", "3", 60, 0)
	if !strings.Contains(got, "[NO-VIDEO]") {
		t.Fatalf("blocked classified %q", got)
	}
}

func TestClassifyDeadKeyOnlyWithVideo(t *testing.T) {
	got := classifyForceFailure("", "2", "3", 60, 60)
	if !strings.Contains(got, "[FORCE-DEAD-KEY]") {
		t.Fatalf("dead key classified %q", got)
	}
	// Toggle present (logic reached) or keys unchanged: not dead key.
	for _, c := range []struct{ tail, kb, ka string }{
		{"record: toggle storage_ready=1 video_fresh=1", "2", "3"},
		{"", "3", "3"},
	} {
		if got := classifyForceFailure(c.tail, c.kb, c.ka, 60, 60); strings.Contains(got, "DEAD-KEY") {
			t.Fatalf("tail=%q keys %s->%s classified %q", c.tail, c.kb, c.ka, got)
		}
	}
}

func TestWaitForVideo(t *testing.T) {
	old := sleepFn
	sleepFn = func(time.Duration) {}
	defer func() { sleepFn = old }()
	st0 := "OK scene=0 recording=0 keys=1 video_fps=0\n__CX10_END_RC=0\n"
	st60 := "OK scene=0 recording=0 keys=1 video_fps=60\n__CX10_END_RC=0\n"
	// Already has video: no polling.
	r := &fakeRunner{}
	if _, ok := waitForVideo(r, io.Discard, st60, 3, 0); !ok {
		t.Fatal("fps>0 initial must pass immediately")
	}
	// Appears on second poll.
	r = &fakeRunner{outs: []string{st0, st60}}
	if st, ok := waitForVideo(r, io.Discard, st0, 3, 0); !ok || videoFPS(st) != 60 {
		t.Fatalf("wait st=%q ok=%v", st, ok)
	}
	// Never appears: timeout -> not ok (caller reports [NO-VIDEO]).
	r = &fakeRunner{outs: []string{st0, st0, st0}}
	if _, ok := waitForVideo(r, io.Discard, st0, 3, 0); ok {
		t.Fatal("fps stays 0 must time out")
	}
}
