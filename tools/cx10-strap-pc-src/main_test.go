package main

import (
	"fmt"
	"io"
	"strings"
	"testing"
)

// mockRunner 模擬裝置旗標檔案與 SSH 輸出截斷。
type mockRunner struct {
	flags     map[int]int // gpio -> value；不存在 = 無旗標
	truncateN int         // 前 N 次回傳截斷（無 sentinel）
	calls     int
}

func (m *mockRunner) run(cmd string) (string, error) {
	m.calls++
	// 寫入/移除先套用（截斷只影響輸出，不影響裝置狀態）。
	for _, gpio := range []int{105, 106, 108} {
		path := fmt.Sprintf("/persist/fpvos/strap%d", gpio)
		if strings.Contains(cmd, "rm -f "+path) {
			delete(m.flags, gpio)
		}
		for _, v := range []int{0, 1} {
			if strings.Contains(cmd, fmt.Sprintf("printf %%s %d > %s", v, path)) {
				m.flags[gpio] = v
			}
		}
	}
	if m.truncateN > 0 {
		m.truncateN--
		return "", nil // 截斷：無 sentinel
	}
	out := ""
	if strings.Contains(cmd, "cat /persist/fpvos/strap") {
		for _, gpio := range []int{105, 106, 108} {
			if strings.Contains(cmd, fmt.Sprintf("strap%d ", gpio)) ||
				strings.Contains(cmd, fmt.Sprintf("strap%d 2>", gpio)) {
				if v, ok := m.flags[gpio]; ok {
					out = fmt.Sprint(v)
				} else {
					out = "NONE"
				}
			}
		}
	}
	if strings.Contains(cmd, "__CX10_END_RC=") {
		out += "\n__CX10_END_RC=0\n"
	}
	return out, nil
}

func TestReadStrapsDefaults(t *testing.T) {
	m := &mockRunner{flags: map[int]int{}}
	ss, err := readStraps(m, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	want := []int{0, 0, 1}
	for i, s := range ss {
		if s.effective() != want[i] || s.current != -1 {
			t.Fatalf("strap %d: effective=%d current=%d, want %d/-1", s.gpio, s.effective(), s.current, want[i])
		}
	}
}

func TestFlipAndRestoreWithTruncation(t *testing.T) {
	m := &mockRunner{flags: map[int]int{}, truncateN: 3}
	ss, err := readStraps(m, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	// 翻轉 105：0 -> 1
	if err := writeStrap(m, ss[0], 1, io.Discard); err != nil {
		t.Fatal(err)
	}
	if m.flags[105] != 1 {
		t.Fatalf("flag105=%d want 1", m.flags[105])
	}
	// 還原：移除旗標
	if err := writeStrap(m, ss[0], -1, io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, ok := m.flags[105]; ok {
		t.Fatal("flag105 should be removed")
	}
}

func TestInvalidFlagRejected(t *testing.T) {
	m := &mockRunner{flags: map[int]int{106: 7}}
	if _, err := readStraps(m, io.Discard); err == nil {
		t.Fatal("invalid flag value should be rejected")
	}
}
