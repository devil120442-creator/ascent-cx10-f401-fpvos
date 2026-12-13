package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"
)

// fakeUART 依序吐出 chunks，吐完後模擬 read timeout（n=0, err=nil）。
// 介面無 Write，被動錄製不送字元由型別保證。
type fakeUART struct {
	chunks     [][]byte
	delay      time.Duration
	closed     bool
	emptyFirst int // 前幾次 Read 回空（模擬 reboot 前無殘留輸出）
}

func (f *fakeUART) Read(p []byte) (int, error) {
	if f.emptyFirst > 0 {
		f.emptyFirst--
		return 0, nil
	}
	if len(f.chunks) == 0 {
		time.Sleep(10 * time.Millisecond)
		return 0, nil
	}
	if f.delay > 0 {
		time.Sleep(f.delay)
	}
	chunk := f.chunks[0]
	f.chunks = f.chunks[1:]
	return copy(p, chunk), nil
}

func (f *fakeUART) SetReadTimeout(t time.Duration) error { return nil }
func (f *fakeUART) Close() error                         { f.closed = true; return nil }

func TestPickUARTPort(t *testing.T) {
	cases := []struct {
		flag  string
		ports []string
		want  string
	}{
		{"COM5", []string{"COM23"}, "COM5"},
		{"", []string{"COM3", "COM23", "COM7"}, "COM23"},
		{"", []string{"COM3", "COM7"}, "COM3"},
		{"", nil, "COM23"},
	}
	for _, c := range cases {
		if got := pickUARTPort(c.flag, c.ports); got != c.want {
			t.Errorf("pickUARTPort(%q,%v)=%q want %q", c.flag, c.ports, got, c.want)
		}
	}
}

func TestCaptureStopsAtPrompt(t *testing.T) {
	oldQuiet := bootlogQuiet
	bootlogQuiet = 100 * time.Millisecond
	defer func() { bootlogQuiet = oldQuiet }()

	fake := &fakeUART{chunks: [][]byte{
		[]byte("Starting kernel ...\r\n"),
		[]byte("ascent-f401-panel: done\r\n"),
		[]byte("Please press Enter to activate this console. "),
	}}
	var out bytes.Buffer
	start := time.Now()
	data := captureUARTBootLog(fake, &out, 10*time.Second)
	if time.Since(start) > 5*time.Second {
		t.Fatalf("prompt 後應提早結束，實際跑了 %v", time.Since(start))
	}
	if !strings.Contains(string(data), "ascent-f401-panel") {
		t.Fatalf("錄製內容缺 panel 行：%q", data)
	}
	if out.String() != string(data) {
		t.Fatal("即時 echo 應與錄製內容一致")
	}
}

func TestCaptureTimeout(t *testing.T) {
	fake := &fakeUART{chunks: [][]byte{[]byte("U-Boot ...\r\n")}}
	var out bytes.Buffer
	start := time.Now()
	data := captureUARTBootLog(fake, &out, 400*time.Millisecond)
	if time.Since(start) > 3*time.Second {
		t.Fatalf("逾時未結束：%v", time.Since(start))
	}
	if !strings.Contains(string(data), "U-Boot") {
		t.Fatalf("應保留逾時前錄到的內容：%q", data)
	}
}

func TestBootlogKeyLines(t *testing.T) {
	log := []byte("random line\r\n" +
		"ascent-f401-panel: bias ok\r\n" +
		"Media: CX10 decoder ready at /dev/video0\r\n" +
		"arlink0 ready\r\n" +
		"some error happened\r\n")
	keys := bootlogKeyLines(log)
	if len(keys) != 4 {
		t.Fatalf("關鍵行應 4 行，實際 %d：%v", len(keys), keys)
	}
}

func TestRebootWithBootLogMergedIntoInstallLog(t *testing.T) {
	oldQuiet := bootlogQuiet
	oldList, oldOpen := listSerialPorts, openSerialPort
	bootlogQuiet = 100 * time.Millisecond
	listSerialPorts = func() ([]string, error) { return []string{"COM3", "COM23"}, nil }
	var openedName string
	fake := &fakeUART{emptyFirst: 1, chunks: [][]byte{
		[]byte("Starting kernel ...\r\nlogin: "),
	}}
	openSerialPort = func(name string, baud int) (uartPort, error) {
		openedName = name
		if baud != 1152000 {
			t.Errorf("baud=%d want 1152000", baud)
		}
		return fake, nil
	}
	defer func() {
		bootlogQuiet = oldQuiet
		listSerialPorts, openSerialPort = oldList, oldOpen
	}()

	rebooted := false
	var out bytes.Buffer
	rebootWithBootLog(&out, func() { rebooted = true }, false)
	if !rebooted {
		t.Fatal("rebootFn 未執行")
	}
	if openedName != "COM23" {
		t.Fatalf("應優先 COM23，實際 %s", openedName)
	}
	if !fake.closed {
		t.Fatal("UART 未關閉")
	}
	if !strings.Contains(out.String(), "login:") || !containsAny(out.String(), "已併入本 install log", "merged into this install log") {
		t.Fatalf("boot log 應併入 install log 輸出：%s", out.String())
	}
	if !containsAny(out.String(), "關鍵行摘要", "key-line summary") {
		t.Fatalf("應印關鍵行摘要：%s", out.String())
	}
}

func TestRebootWithBootLogUARTFailureDoesNotBlock(t *testing.T) {
	oldList, oldOpen := listSerialPorts, openSerialPort
	listSerialPorts = func() ([]string, error) { return nil, nil }
	openSerialPort = func(name string, baud int) (uartPort, error) {
		return nil, errors.New("port busy")
	}
	defer func() { listSerialPorts, openSerialPort = oldList, oldOpen }()

	rebooted := false
	var out bytes.Buffer
	rebootWithBootLog(&out, func() { rebooted = true }, false)
	if !rebooted {
		t.Fatal("UART 開不了時 reboot 仍應執行")
	}
	if !containsAny(out.String(), "警告", "Warning") {
		t.Fatalf("應印警告：%s", out.String())
	}
}

func TestRebootWithBootLogOff(t *testing.T) {
	old := bootlogOffFlag
	bootlogOffFlag = true
	defer func() { bootlogOffFlag = old }()
	rebooted := false
	var out bytes.Buffer
	rebootWithBootLog(&out, func() { rebooted = true }, false)
	if !rebooted || out.Len() != 0 {
		t.Fatalf("-no-bootlog 應直接 reboot 且無輸出，rebooted=%v out=%q",
			rebooted, out.String())
	}
}
