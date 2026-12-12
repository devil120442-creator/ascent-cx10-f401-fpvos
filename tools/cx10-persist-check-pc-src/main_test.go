package main

import (
	"fmt"
	"io"
	"strings"
	"testing"
)

// mockRunner 模擬裝置檔案系統與 SSH 截斷。
type mockRunner struct {
	files     map[string]string
	truncateN int // 前 N 次輸出截斷（無 sentinel）
	calls     int
}

func (m *mockRunner) run(cmd string) (string, error) {
	m.calls++
	out := m.exec(cmd)
	if m.truncateN > 0 {
		m.truncateN--
		return out[:len(out)/2], nil // 截斷：sentinel 消失
	}
	return out, nil
}

func (m *mockRunner) exec(cmd string) string {
	inner := strings.TrimSuffix(strings.TrimPrefix(cmd, "{ "), "; }; echo __CX10_END_RC=$?")
	sentinel := ""
	if inner != cmd {
		sentinel = "__CX10_END_RC=0\n"
	}
	switch {
	case strings.HasPrefix(inner, "if [ -f "):
		path := strings.Fields(inner)[3]
		if body, ok := m.files[path]; ok {
			return fmt.Sprintf("%d\n%s%s", len(body), body, sentinel)
		}
		return "__MISSING__\n" + sentinel
	case strings.HasPrefix(inner, "ls ") && strings.Contains(inner, ".bak-*"):
		path := strings.TrimSuffix(strings.Fields(inner)[1], ".bak-*")
		var names []string
		for name := range m.files {
			if strings.HasPrefix(name, path+".bak-") {
				names = append(names, name)
			}
		}
		return strings.Join(names, "\n") + "\n" + sentinel
	case strings.HasPrefix(inner, "ls "):
		var lines []string
		for _, f := range strings.Fields(inner)[1:] {
			if _, ok := m.files[f]; ok {
				lines = append(lines, f)
			} else {
				lines = append(lines, "ls: "+f+": No such file or directory")
			}
		}
		return strings.Join(lines, "\n") + "\n" + sentinel
	case strings.HasPrefix(cmd, "mv "):
		f := strings.Fields(cmd)
		m.files[f[2]] = m.files[f[1]]
		delete(m.files, f[1])
		return ""
	case cmd == "sync":
		return ""
	}
	return sentinel
}

func TestDisplayLines(t *testing.T) {
	conf := "# comment\nvideo_mode=720p60\ncolor_format=rgb\nvolume=5\n  brightness = 80\n; note\n"
	hits := displayLines(conf)
	if len(hits) != 3 {
		t.Fatalf("hits=%v", hits)
	}
}

func TestReadConfTruncationRetry(t *testing.T) {
	m := &mockRunner{files: map[string]string{confPaths[0]: "a=1\n"}, truncateN: 2}
	body, exists, err := readConf(m, confPaths[0], io.Discard)
	if err != nil || !exists || body != "a=1\n" {
		t.Fatalf("body=%q exists=%v err=%v", body, exists, err)
	}
}

func TestReadConfMissing(t *testing.T) {
	m := &mockRunner{files: map[string]string{}}
	_, exists, err := readConf(m, confPaths[0], io.Discard)
	if err != nil || exists {
		t.Fatalf("exists=%v err=%v", exists, err)
	}
}

func TestBackupAndRestore(t *testing.T) {
	m := &mockRunner{files: map[string]string{
		confPaths[0]: "ui=1\n",
		confPaths[1]: "rx=2\n",
	}}
	moved, err := backupConfs(m, "20261212-210000", io.Discard)
	if err != nil || len(moved) != 2 {
		t.Fatalf("moved=%v err=%v", moved, err)
	}
	if _, ok := m.files[confPaths[0]]; ok {
		t.Fatal("ui.conf 應已改名")
	}
	if err := restoreConfs(m, io.Discard); err != nil {
		t.Fatal(err)
	}
	if m.files[confPaths[0]] != "ui=1\n" || m.files[confPaths[1]] != "rx=2\n" {
		t.Fatalf("還原內容不符：%v", m.files)
	}
}
