package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
)

// mockRemote 記錄指令順序，依規則回應；failOn 含關鍵字時該指令失敗。
type mockRemote struct {
	cmds   []string
	failOn string
	model  string
	mounts string
	// mountsAfterQuiesce 非空時，quiesce 指令後 /proc/mounts 回傳此內容。
	mountsAfterQuiesce string
	quiesced           bool
	// mountsTruncatedFirst >0 時，前 N 次 /proc/mounts 回截斷內容（無 root 行）。
	mountsTruncatedFirst int
	mountsReads          int
	pre                  string
	// truncateFirst：關鍵字 → 前 N 次回截斷輸出（無 sentinel）。
	truncateFirst map[string]int
	truncateSeen  map[string]int
	unmounted     map[string]bool
	installRC     string
	installCmds   int
}

func newMock() *mockRemote {
	return &mockRemote{
		model:         expectModel + "\x00",
		mounts:        "rootfs / rootfs rw 0 0\ntmpfs /tmp tmpfs rw,relatime 0 0\nproc /proc proc rw 0 0\n",
		pre:           "Gnd401 fpvOS NAND layout verified; stock=userapp0 fpvOS=userapp1; no writes\n",
		truncateFirst: map[string]int{},
		truncateSeen:  map[string]int{},
		unmounted:     map[string]bool{},
		installRC:     "0",
	}
}

func (m *mockRemote) exec(cmd string, stdin []byte) (string, error) {
	m.cmds = append(m.cmds, cmd)
	// 截斷模擬：前 N 次只回片段、無 sentinel。
	for kw, n := range m.truncateFirst {
		if strings.Contains(cmd, kw) && m.truncateSeen[kw] < n {
			m.truncateSeen[kw]++
			// 指令實際有執行（副作用照發生），只是輸出被截斷。
			if strings.Contains(cmd, "umount /persist") {
				m.quiesced = true
				m.unmounted["/persist"] = true
			}
			return "partial", nil
		}
	}
	sent := func(body string, rc int) (string, error) {
		if strings.Contains(cmd, sentinel) {
			body += fmt.Sprintf("%s%d\n", sentinel, rc)
		}
		if rc != 0 {
			return body, errors.New("exit status 1")
		}
		return body, nil
	}
	if m.failOn != "" && strings.Contains(cmd, m.failOn) {
		return sent("mock failure\n", 1)
	}
	switch {
	case strings.Contains(cmd, "/proc/device-tree/model"):
		return sent(m.model, 0)
	case strings.Contains(cmd, "/proc/mtd"):
		return sent("mtd0: 08000000 00020000 \"spi0.0\"\n", 0)
	case strings.Contains(cmd, "umount /persist"):
		m.quiesced = true
		m.unmounted["/persist"] = true
		return sent("", 0)
	case strings.Contains(cmd, "umount /opt/kestrel"):
		m.unmounted["/opt/kestrel"] = true
		return sent("", 0)
	case strings.Contains(cmd, "S45ar9311-sd"):
		m.unmounted["/mnt/sd"] = true
		return sent("", 0)
	case strings.Contains(cmd, "S60kestrel-gnd"), strings.Contains(cmd, "ubidetach"),
		cmd == wrapSentinel("sync"):
		return sent("", 0)
	case strings.Contains(cmd, "ps"):
		return sent("  PID USER COMMAND\n    1 root init\n", 0)
	case strings.Contains(cmd, "/sys/class/ubi"):
		if m.quiesced {
			return sent("", 0)
		}
		return sent("ubi0 fpv_data\n", 0)
	case strings.Contains(cmd, "/proc/mounts"):
		m.mountsReads++
		if m.mountsReads <= m.mountsTruncatedFirst {
			return sent("proc /proc proc rw 0 0\n", 0)
		}
		if m.quiesced && m.mountsAfterQuiesce != "" {
			return sent(m.mountsAfterQuiesce, 0)
		}
		var keep []string
		for _, line := range strings.Split(strings.TrimRight(m.mounts, "\n"), "\n") {
			if f := strings.Fields(line); len(f) >= 3 && m.unmounted[f[1]] {
				continue
			}
			keep = append(keep, line)
		}
		return sent(strings.Join(keep, "\n")+"\n", 0)
	case strings.HasPrefix(cmd, "cat > "):
		if len(stdin) == 0 {
			return "", errors.New("empty upload")
		}
		return "", nil
	case strings.Contains(cmd, "sha256sum "+remoteBackend):
		return sent(sha256Hex(embeddedBackend)+"  "+remoteBackend+"\n", 0)
	case strings.Contains(cmd, "sha256sum "+remoteFirmware):
		return sent(sha256Hex(embeddedFirmware)+"  "+remoteFirmware+"\n", 0)
	case strings.Contains(cmd, "nand preflight"):
		return sent(m.pre, 0)
	case strings.Contains(cmd, " verify "):
		return sent("", 0)
	case strings.Contains(cmd, "RUNNING_OK"):
		return sent("RUNNING_OK\n", 0)
	case strings.Contains(cmd, "fpvos-update-backend clean"):
		return sent("", 0)
	case strings.Contains(cmd, "cat /tmp/cx10-clean.rc"):
		return sent("10\n", 0)
	case strings.Contains(cmd, "cat /tmp/cx10-install.rc"):
		return sent(m.installRC+"\n", 0)
	case strings.Contains(cmd, "reboot"):
		return "", errors.New("connection lost")
	}
	return "", fmt.Errorf("unexpected cmd: %s", cmd)
}

func (m *mockRemote) execStream(cmd string, w io.Writer) error {
	m.cmds = append(m.cmds, cmd)
	m.installCmds++
	if m.failOn != "" && strings.Contains(cmd, m.failOn) {
		m.installRC = "1"
		fmt.Fprintln(w, "mock install failure")
		return errors.New("exit status 1")
	}
	fmt.Fprintln(w, "fpvOS installed; reboot required")
	return nil
}

func (m *mockRemote) index(substr string) int {
	for i, c := range m.cmds {
		if strings.Contains(c, substr) {
			return i
		}
	}
	return -1
}

// containsAny: zh/en builds print different UI strings; tests accept either.
func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func runFlow(t *testing.T, m *mockRemote, preflightOnly bool) (string, error) {
	t.Helper()
	var out bytes.Buffer
	_, err := installFlow(m, &out, preflightOnly)
	return out.String(), err
}

func TestEmbeddedPin(t *testing.T) {
	if err := checkEmbedded(); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(embeddedBackend, []byte("spi0.0")) {
		t.Error("backend 缺 whole-flash fallback 特徵字串 spi0.0（可能是舊版）")
	}
}


func TestFirmwareSizeLimit(t *testing.T) {
	if err := checkFirmwareSize(firmwarePartitionUsable); err != nil {
		t.Errorf("at limit: %v", err)
	}
	if err := checkFirmwareSize(22265591); err == nil {
		t.Error("r68 oversize 22265591 must be rejected")
	}
	if err := checkFirmwareSize(len(embeddedFirmware)); err != nil {
		t.Errorf("embedded firmware oversize: %v", err)
	}
}

func TestOrderAndInstall(t *testing.T) {
	m := newMock()
	out, err := runFlow(t, m, false)
	if err != nil {
		t.Fatalf("flow: %v\n%s", err, out)
	}
	order := []string{"device-tree/model", "cat > " + remoteBackend, "nand preflight",
		"cat > " + remoteFirmware, " verify ", "nand install", "reboot"}
	prev := -1
	for _, s := range order {
		i := m.index(s)
		if i < 0 {
			t.Fatalf("missing cmd %q in %v", s, m.cmds)
		}
		if i <= prev {
			t.Fatalf("cmd order wrong at %q: %v", s, m.cmds)
		}
		prev = i
	}
	if !strings.Contains(out, "userapp1 @0x26a0000") {
		t.Errorf("output 缺寫入 bank/offset:\n%s", out)
	}
}

// 不再要求 YES/y 確認：檢查全通過即直接 install 並自動 reboot。
func TestNoConfirmGateDirectInstall(t *testing.T) {
	m := newMock()
	out, err := runFlow(t, m, false)
	if err != nil {
		t.Fatalf("flow: %v\n%s", err, out)
	}
	if m.installCmds != 1 || m.index("nand install") < 0 {
		t.Errorf("應直接 install 一次: %v", m.cmds)
	}
	if m.index("reboot") < 0 {
		t.Errorf("寫完應自動 reboot: %v", m.cmds)
	}
	if strings.Contains(out, "輸入 YES") || strings.Contains(out, "輸入 y") {
		t.Errorf("不應再出現確認提示:\n%s", out)
	}
}

func TestPreflightOnlyStopsBeforeWrite(t *testing.T) {
	m := newMock()
	if _, err := runFlow(t, m, true); err != nil {
		t.Fatal(err)
	}
	if m.index("nand install") >= 0 || m.index("reboot") >= 0 {
		t.Errorf("preflight-only 不應 install/reboot: %v", m.cmds)
	}
	if m.index(" verify ") < 0 {
		t.Error("preflight-only 應跑 verify")
	}
}

func TestFailuresStop(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*mockRemote)
		absent string
	}{
		{"model mismatch", func(m *mockRemote) { m.model = "Other Board\x00" }, "cat >"},
		{"unknown persistent mount", func(m *mockRemote) {
			m.mounts += "/dev/ubiblock0_0 /mnt squashfs ro 0 0\n"
		}, "cat >"},
		{"quiesce fail", func(m *mockRemote) {
			m.mounts += "/dev/ubi0_0 /persist ubifs rw 0 0\n"
			m.failOn = "umount /persist"
		}, "cat >"},
		{"persist still mounted after quiesce", func(m *mockRemote) {
			m.mounts += "/dev/ubi0_0 /persist ubifs rw 0 0\n"
			m.mountsAfterQuiesce = m.mounts
		}, "cat >"},
		{"preflight fail", func(m *mockRemote) { m.failOn = "nand preflight" }, "cat > " + remoteFirmware},
		{"preflight unparsable", func(m *mockRemote) { m.pre = "ok\n" }, "cat > " + remoteFirmware},
		{"verify fail", func(m *mockRemote) { m.failOn = " verify " }, "nand install"},
		{"install fail no reboot", func(m *mockRemote) { m.failOn = "nand install" }, "reboot"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := newMock()
			tc.mutate(m)
			_, err := runFlow(t, m, false)
			if err == nil {
				t.Fatal("應失敗卻成功")
			}
			if m.index(tc.absent) >= 0 {
				t.Errorf("失敗後不應執行 %q: %v", tc.absent, m.cmds)
			}
		})
	}
}

func TestParsePreflightBank1(t *testing.T) {
	stock, fpvos, err := parsePreflight("stock=userapp1 fpvOS=userapp0")
	if err != nil || stock != 1 || fpvos != 0 {
		t.Fatalf("got %d %d %v", stock, fpvos, err)
	}
	if _, _, err := parsePreflight("stock=userapp0 fpvOS=userapp0"); err == nil {
		t.Fatal("同 bank 應拒絕")
	}
}

// r13 正常運行（/persist UBIFS 掛載）應 quiesce 後繼續安裝，而非誤擋。
func TestPersistMountQuiescedThenInstall(t *testing.T) {
	m := newMock()
	clean := m.mounts
	m.mounts += "/dev/ubi0_0 /persist ubifs rw,relatime 0 0\n" +
		"/dev/ubiblock0_1 /opt/kestrel squashfs ro 0 0\n" +
		"/dev/mmcblk2p1 /mnt/sd vfat rw 0 0\n"
	m.mountsAfterQuiesce = clean
	out, err := runFlow(t, m, false)
	if err != nil {
		t.Fatalf("flow: %v\n%s", err, out)
	}
	qi, pi := m.index("umount /persist"), m.index("nand preflight")
	if qi < 0 || pi < 0 || qi > pi {
		t.Errorf("quiesce 應在 preflight 前: %v", m.cmds)
	}
	if m.index("nand install") < 0 {
		t.Errorf("應完成 install: %v", m.cmds)
	}
}

func TestClassifyMounts(t *testing.T) {
	base := "rootfs / rootfs rw 0 0\n"
	if st, q, err := classifyMounts(base); st != envRAM || q || err != nil {
		t.Errorf("clean: st=%v q=%v err=%v", st, q, err)
	}
	if st, q, err := classifyMounts(base + "/dev/ubi0_0 /persist ubifs rw 0 0\n"); st != envRAM || !q || err != nil {
		t.Errorf("persist: st=%v q=%v err=%v", st, q, err)
	}
	running := "overlay / overlay rw 0 0\n/dev/ubiblock0_0 /rom squashfs ro 0 0\n" +
		"tmpfs /overlay tmpfs rw 0 0\n/dev/ubi0_0 /persist ubifs rw 0 0\n"
	if st, _, err := classifyMounts(running); st != envRunning || err != nil {
		t.Errorf("running overlay: st=%v err=%v", st, err)
	}
	if _, _, err := classifyMounts(base + "/dev/ubi0_0 /data ubifs rw 0 0\n"); err == nil {
		t.Error("未知 ubifs 掛載應拒絕")
	}
	if _, _, err := classifyMounts("tmpfs /tmp tmpfs rw 0 0\n"); err == nil {
		t.Error("無 RAM root 應拒絕")
	}
}

// 已安裝 fpvOS 正常運行：應 clean+reboot 進 recovery，不原地 install。
func TestRunningTriggersRecovery(t *testing.T) {
	m := newMock()
	m.mounts = "overlay / overlay rw 0 0\n/dev/ubiblock0_0 /rom squashfs ro 0 0\n" +
		"tmpfs /overlay tmpfs rw 0 0\n/dev/ubi0_0 /persist ubifs rw 0 0\n"
	var out bytes.Buffer
	need, err := installFlow(m, &out, false)
	if err != nil || !need {
		t.Fatalf("need=%v err=%v\n%s", need, err, out.String())
	}
	if m.index("fpvos-update-backend clean") < 0 || m.index("reboot") < 0 {
		t.Errorf("應 clean 後 reboot: %v", m.cmds)
	}
	if m.index("nand install") >= 0 || m.index("cat >") >= 0 {
		t.Errorf("running 模式不應上傳/install: %v", m.cmds)
	}
	// preflight-only：不變更裝置。
	m3 := newMock()
	m3.mounts = m.mounts
	need, err = installFlow(m3, &bytes.Buffer{}, true)
	if err == nil || need || m3.index("fpvos-update-backend clean") >= 0 {
		t.Errorf("preflight-only 不應 clean: need=%v err=%v", need, err)
	}
}

// 實機樣本：r13 rootfs 為 cpio 解包 tmpfs root + /persist + /opt/kestrel，
// 且 /proc/mounts 前兩次輸出截斷（無 root 行）——應重讀後正確分類並 quiesce。
func TestTruncatedMountsRetryRealSample(t *testing.T) {
	m := newMock()
	m.mountsTruncatedFirst = 2
	m.mounts = "tmpfs / tmpfs rw,relatime,mode=755 0 0\n" +
		"devtmpfs /dev devtmpfs rw 0 0\nproc /proc proc rw 0 0\n" +
		"/dev/ubi0_0 /persist ubifs rw,relatime 0 0\n" +
		"/dev/loop0 /opt/kestrel squashfs ro 0 0\n"
	m.mountsAfterQuiesce = "tmpfs / tmpfs rw,relatime,mode=755 0 0\nproc /proc proc rw 0 0\n"
	out, err := runFlow(t, m, false)
	if err != nil {
		t.Fatalf("flow: %v\n%s", err, out)
	}
	if !containsAny(out, "root 掛載行：tmpfs / tmpfs", "root mount line: tmpfs / tmpfs") {
		t.Errorf("log 應含 root 掛載行:\n%s", out)
	}
	if m.index("nand install") < 0 {
		t.Errorf("應完成 install: %v", m.cmds)
	}
}

func init() { queryInterval = 0 }

// SSH 截斷常態：model/mtd/hash/preflight/verify 前幾次截斷應重讀成功。
func TestTruncatedQueriesRetry(t *testing.T) {
	m := newMock()
	m.truncateFirst["/proc/device-tree/model"] = 2
	m.truncateFirst["/proc/mtd"] = 1
	m.truncateFirst["sha256sum"] = 2
	m.truncateFirst["nand preflight"] = 2
	m.truncateFirst[" verify "] = 1
	out, err := runFlow(t, m, false)
	if err != nil {
		t.Fatalf("flow: %v\n%s", err, out)
	}
	if m.installCmds != 1 {
		t.Errorf("install 應只跑一次，got %d", m.installCmds)
	}
}

// quiesce 步驟輸出截斷但狀態正確（掛載消失）應通過，不誤判失敗。
func TestQuiesceTruncatedOutputStateOK(t *testing.T) {
	m := newMock()
	clean := m.mounts
	m.mounts += "/dev/ubi0_0 /persist ubifs rw,relatime 0 0\n" +
		"/dev/loop0 /opt/kestrel squashfs ro 0 0\n"
	m.mountsAfterQuiesce = clean
	m.truncateFirst["umount /persist"] = 1
	m.truncateFirst["S60kestrel-gnd"] = 1
	out, err := runFlow(t, m, false)
	if err != nil {
		t.Fatalf("flow: %v\n%s", err, out)
	}
	if !containsAny(out, "狀態確認", "status check") {
		t.Errorf("log 應含狀態確認:\n%s", out)
	}
}

// sync 輸出全截斷（無 sentinel）但 SSH session 正常結束（err=nil，
// 遠端 exit 0）：sync 無輸出，應視為完成不誤擋（r13 實機四次誤擋）。
func TestQuiesceSyncTruncatedSessionOK(t *testing.T) {
	m := newMock()
	clean := m.mounts
	m.mounts += "/dev/ubi0_0 /persist ubifs rw,relatime 0 0\n" +
		"/dev/loop0 /opt/kestrel squashfs ro 0 0\n"
	m.mountsAfterQuiesce = clean
	m.truncateFirst["sync"] = 99
	out, err := runFlow(t, m, false)
	if err != nil {
		t.Fatalf("flow: %v\n%s", err, out)
	}
	if m.installCmds != 1 {
		t.Errorf("install 應只跑一次，got %d", m.installCmds)
	}
}

// install 串流異常但結果檔 rc=0：確認成功、不重跑寫入。
func TestInstallStreamErrorResultFileOK(t *testing.T) {
	m := newMock()
	// failOn 只影響 execStream 時 installRC 會被設 1；改用截斷結果檔讀取。
	m.truncateFirst["cat /tmp/cx10-install.rc"] = 2
	out, err := runFlow(t, m, false)
	if err != nil {
		t.Fatalf("flow: %v\n%s", err, out)
	}
	if m.installCmds != 1 {
		t.Errorf("install 應只跑一次，got %d", m.installCmds)
	}
}

// model 真不符（完整輸出）仍拒絕，不被重讀掩蓋。
func TestModelMismatchStillRejected(t *testing.T) {
	m := newMock()
	m.model = "Other Board\x00"
	m.truncateFirst["/proc/device-tree/model"] = 1
	if _, err := runFlow(t, m, false); err == nil {
		t.Fatal("model 不符應拒絕")
	}
}
