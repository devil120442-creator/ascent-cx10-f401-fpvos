package main

import (
	"bytes"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
	"time"
)

// fakePort 模擬眼鏡 shell：回應 prompt、echo 傳輸、base64 解碼、探測執行。
type fakePort struct {
	out     []byte
	inbuf   []byte
	b64     string
	decoded []byte
	prompt  string
	closed  bool
}

func newFakePort() *fakePort { return &fakePort{prompt: "# "} }

func (f *fakePort) Read(p []byte) (int, error) {
	if len(f.out) == 0 {
		time.Sleep(10 * time.Millisecond)
		return 0, nil
	}
	n := copy(p, f.out)
	f.out = f.out[n:]
	return n, nil
}

func (f *fakePort) Write(p []byte) (int, error) {
	f.inbuf = append(f.inbuf, p...)
	for {
		i := bytes.IndexByte(f.inbuf, '\n')
		if i < 0 {
			break
		}
		line := strings.TrimSpace(string(f.inbuf[:i]))
		f.inbuf = f.inbuf[i+1:]
		f.handle(line)
	}
	return len(p), nil
}

func (f *fakePort) SetReadTimeout(time.Duration) error { return nil }
func (f *fakePort) Close() error                       { f.closed = true; return nil }

func (f *fakePort) respond(text string) {
	f.out = append(f.out, []byte(text+f.prompt)...)
}

const probeOut = "CX10 實機唯讀探測\n" +
	">>> 找到：bus 1，位址 0x3c，reg 0x0000 回 0x4401\n" +
	"摘要（貼回這段＋上面完整輸出）\n" +
	"GM8827C I2C：bus = 1 ，位址 = 0x3c （讀 reg 0x0000 = 0x4401）\n" +
	"PDWN：顯示亮時 gpio20 = 1 ，gpio68 = 0\n" +
	"PROBE_EXIT=0\n"

func (f *fakePort) handle(line string) {
	switch {
	case line == "":
		f.respond("")
	case strings.HasPrefix(line, "export PS1="):
		f.prompt = promptMarker
		f.respond("")
	case strings.HasPrefix(line, "stty"):
		f.respond("")
	case strings.HasPrefix(line, "command -v base64"):
		f.respond("/usr/bin/base64\n")
	case strings.HasPrefix(line, "echo '"):
		chunk := strings.Split(line, "'")[1]
		if strings.Contains(line, " > ") {
			f.b64 = chunk
		} else {
			f.b64 += chunk
		}
		f.respond("")
	case strings.HasPrefix(line, "base64 -d"):
		f.decoded, _ = base64.StdEncoding.DecodeString(f.b64)
		f.respond("")
	case strings.HasPrefix(line, "wc -c"):
		f.respond(fmt.Sprintf("%d\n", len(f.decoded)))
	case strings.HasPrefix(line, "md5sum"):
		sum := md5.Sum(f.decoded)
		f.respond(hex.EncodeToString(sum[:]) + "  /tmp/cx10-probe.sh\n")
	case strings.HasPrefix(line, "sh /tmp/cx10-probe.sh"):
		f.respond(probeOut)
	default:
		f.respond("")
	}
}

func TestFullFlow(t *testing.T) {
	fake := newFakePort()
	dev := &device{port: fake}

	if !waitForShell(dev, 30*time.Second) {
		t.Fatal("waitForShell failed")
	}
	if _, err := dev.cmd("stty -echo", 15*time.Second); err != nil {
		t.Fatal(err)
	}
	if !transferScript(dev, embeddedScript) {
		t.Fatal("transferScript failed")
	}
	if !bytes.Equal(fake.decoded, embeddedScript) {
		t.Fatalf("transferred script differs: got %d bytes, want %d",
			len(fake.decoded), len(embeddedScript))
	}
	dev.buf = nil
	dev.sendLine("sh " + remoteSh + " " + remoteLog + "; echo PROBE_EXIT=$?")
	ok, output := dev.readUntil(promptMarker, 30*time.Second, false)
	if !ok {
		t.Fatal("probe run timed out")
	}
	if !strings.Contains(output, "GM8827C I2C：bus = 1") {
		t.Fatalf("summary missing from output:\n%s", output)
	}
	if !strings.Contains(dev.session.String(), "PROBE_EXIT=0") {
		t.Fatal("session log missing probe output")
	}
}

// bootFakePort 只吐開機 log，不回應任何命令；記錄是否被寫入。
type bootFakePort struct {
	out     []byte
	written int
}

func (f *bootFakePort) Read(p []byte) (int, error) {
	if len(f.out) == 0 {
		time.Sleep(10 * time.Millisecond)
		return 0, nil
	}
	n := copy(p, f.out)
	f.out = f.out[n:]
	return n, nil
}
func (f *bootFakePort) Write(p []byte) (int, error) {
	f.written += len(p)
	return len(p), nil
}
func (f *bootFakePort) SetReadTimeout(time.Duration) error { return nil }
func (f *bootFakePort) Close() error                       { return nil }

func TestCaptureBootLog(t *testing.T) {
	oldQuiet, oldTimeout := bootLogQuiet, bootLogTimeout
	bootLogQuiet = 300 * time.Millisecond
	bootLogTimeout = 30 * time.Second
	defer func() { bootLogQuiet, bootLogTimeout = oldQuiet, oldTimeout }()

	boot := "U-Boot 2024.01\nDRAM: 512 MiB\n" +
		"Linux version 6.18.36\nMemory: 500000K/524288K available\n" +
		"spi-nand spi0.0: Winbond SPI NAND was found.\n" +
		"Creating 8 MTD partitions\n" +
		"inv-mpu6509 spi1.0: probe failed\n" +
		"art_sirius login: "
	fake := &bootFakePort{out: []byte(boot)}
	dev := &device{port: fake}
	stop := make(chan struct{})
	log := captureBootLog(dev, stop)
	if log != boot {
		t.Fatalf("captured log mismatch:\n%q\nwant:\n%q", log, boot)
	}
	if fake.written != 0 {
		t.Fatalf("capture must not send anything, wrote %d bytes", fake.written)
	}
	keys := keyLines(log)
	joined := strings.Join(keys, "\n")
	for _, want := range []string{"DRAM: 512 MiB", "MTD partitions", "mpu6509"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("key lines missing %q:\n%s", want, joined)
		}
	}
}

func TestEmbeddedScriptPresent(t *testing.T) {
	if len(embeddedScript) < 1000 {
		t.Fatalf("embedded script too small: %d bytes", len(embeddedScript))
	}
	if !bytes.Contains(embeddedScript, []byte("cx10-probe")) {
		t.Fatal("embedded script does not look like cx10-probe.sh")
	}
}
