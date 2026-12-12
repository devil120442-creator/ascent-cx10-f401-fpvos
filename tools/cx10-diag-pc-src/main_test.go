package main

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"net"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func TestCommandsReadOnly(t *testing.T) {
	if err := checkReadOnly(diagnosticCommands()); err != nil {
		t.Fatal(err)
	}
	// 檢查器本身要能抓到寫入指令。
	bad := []diagCommand{{"x", "fpvos-update-backend install /tmp/x.fwu"}}
	if err := checkReadOnly(bad); err == nil {
		t.Fatal("checkReadOnly 未抓到 install")
	}
	bad = []diagCommand{{"x", "echo 1 > /sys/class/gpio/export"}}
	if err := checkReadOnly(bad); err == nil {
		t.Fatal("checkReadOnly 未抓到轉向寫入")
	}
}

func TestGPTDumpOffsets(t *testing.T) {
	// 0x100000 = 1024 KiB、0x140000 = 1280 KiB、0x4400 = 17 KiB。
	for _, want := range []string{"1024", "1280", "count=17", "dd if="} {
		if !strings.Contains(gptDumpScript, want) {
			t.Errorf("gptDumpScript 缺 %q", want)
		}
	}
}

// mock SSH server：密碼 root，exec 回罐頭輸出。
func startMockSSH(t *testing.T) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	config := &ssh.ServerConfig{
		PasswordCallback: func(c ssh.ConnMetadata, pass []byte) (*ssh.Permissions, error) {
			if c.User() == "root" && string(pass) == "root" {
				return nil, nil
			}
			return nil, errAuth
		},
	}
	config.AddHostKey(signer)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go handleMockConn(conn, config)
		}
	}()
	return ln.Addr().String()
}

var errAuth = &authError{}

type authError struct{}

func (*authError) Error() string { return "auth failed" }

func handleMockConn(conn net.Conn, config *ssh.ServerConfig) {
	sconn, chans, reqs, err := ssh.NewServerConn(conn, config)
	if err != nil {
		return
	}
	defer sconn.Close()
	go ssh.DiscardRequests(reqs)
	for chReq := range chans {
		if chReq.ChannelType() != "session" {
			chReq.Reject(ssh.UnknownChannelType, "only session")
			continue
		}
		ch, requests, err := chReq.Accept()
		if err != nil {
			continue
		}
		go func() {
			defer ch.Close()
			for req := range requests {
				if req.Type != "exec" {
					req.Reply(false, nil)
					continue
				}
				var payload struct{ Command string }
				ssh.Unmarshal(req.Payload, &payload)
				req.Reply(true, nil)
				ch.Write([]byte("mock output for: " + payload.Command + "\n"))
				ch.SendRequest("exit-status", false, []byte{0, 0, 0, 0})
				return
			}
		}()
	}
}

func TestRunAgainstMockSSH(t *testing.T) {
	addr := startMockSSH(t)
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatal(err)
	}
	var port int
	for _, c := range portStr {
		port = port*10 + int(c-'0')
	}
	var console bytes.Buffer
	code := run(host, port, "root", "root", 5*time.Second, &console)
	if code != 0 {
		t.Fatalf("run code=%d\n%s", code, console.String())
	}
	out := console.String()
	for _, want := range []string{"SSH 已登入", "host key", "mock output for: uname -a", "診斷完成"} {
		if !strings.Contains(out, want) {
			t.Errorf("輸出缺 %q", want)
		}
	}
}

func TestRunUnreachable(t *testing.T) {
	var console bytes.Buffer
	code := run("127.0.0.1", 1, "root", "root", 1*time.Second, &console)
	if code == 0 {
		t.Fatal("連不上時應回非 0")
	}
	if !strings.Contains(console.String(), "排查提示") {
		t.Error("應印排查提示")
	}
}
