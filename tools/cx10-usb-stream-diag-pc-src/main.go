// cx10-usb-stream-diag: one-click read-only diagnosis for "r80 USB
// stream ON but the web page does nothing".
//
// What it separates, in order:
//  1. PC not on the USB network at all (no 192.168.3.x address, TCP to
//     192.168.3.1:22/:8080 unreachable): cable, Windows USB-network
//     driver, DHCP, or another network owning 192.168.3.0/24.
//  2. Goggles reachable but nothing listening on :8080 (SSH works,
//     :8080 refused, no listen socket in netstat, no "usb-stream:
//     listening" in the kestrel log): toggle not actually ON, or the
//     server thread is silently retrying bind() on 192.168.3.1 (r80
//     logs nothing on bind failure).
//  3. Root page answers but /stream.h265 sends headers and no bytes:
//     no keyframe, i.e. air unit not linked / no picture, or the
//     single viewer slot is held by an earlier ffplay/VLC/browser tab.
//  4. Bytes flow with VPS/SPS/PPS/IDR: the stream works; a browser
//     still shows nothing because raw Annex-B H.265 is not playable
//     in a browser -- use ffplay/VLC. This is expected, not a fault.
//
// Read-only: it never writes to the goggles. The /stream.h265 fetch
// briefly occupies the single viewer slot, then disconnects.
package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

// ---- PC-side probes ---------------------------------------------------------

type pcProbe struct {
	localAddrs  []string
	hasUSBNet   bool // a local IPv4 in 192.168.3.0/24
	sshTCP      bool
	httpTCP     bool
	rootOK      bool
	rootSnippet string
	streamHdr   bool
	streamBytes int
	nalTypes    []int
}

func localIPv4s() []string {
	var out []string
	ifaces, err := net.Interfaces()
	if err != nil {
		return out
	}
	for _, ifc := range ifaces {
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok || ipnet.IP.To4() == nil {
				continue
			}
			out = append(out, ifc.Name+" "+ipnet.String())
		}
	}
	return out
}

func tcpReachable(addr string, timeout time.Duration) bool {
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

// httpGet does one raw HTTP/1.1 GET and reads at most maxBody bytes of
// body (after the header block) within the deadline.
func httpGet(host, path string, maxBody int, deadline time.Duration) (hdr string, body []byte, err error) {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, "8080"), 3*time.Second)
	if err != nil {
		return "", nil, err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(deadline))
	fmt.Fprintf(conn, "GET %s HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", path, host)
	var raw bytes.Buffer
	buf := make([]byte, 32768)
	for raw.Len() < maxBody+8192 {
		n, rerr := conn.Read(buf)
		if n > 0 {
			raw.Write(buf[:n])
		}
		if rerr != nil {
			break
		}
		// Stop early once we clearly have stream data.
		if idx := bytes.Index(raw.Bytes(), []byte("\r\n\r\n")); idx >= 0 &&
			raw.Len()-(idx+4) >= maxBody {
			break
		}
	}
	data := raw.Bytes()
	idx := bytes.Index(data, []byte("\r\n\r\n"))
	if idx < 0 {
		return string(data), nil, fmt.Errorf("no complete HTTP header (%d bytes)", len(data))
	}
	hdr = string(data[:idx])
	body = data[idx+4:]
	if len(body) > maxBody {
		body = body[:maxBody]
	}
	return hdr, body, nil
}

// nalTypesOf lists H.265 NAL unit types in Annex-B data (start code
// 00 00 01 or 00 00 00 01, type = (byte0 >> 1) & 0x3f), first 16.
func nalTypesOf(data []byte) []int {
	var types []int
	for i := 0; i+4 < len(data) && len(types) < 16; i++ {
		if data[i] == 0 && data[i+1] == 0 && data[i+2] == 1 {
			types = append(types, int(data[i+3]>>1)&0x3f)
			i += 3
		} else if data[i] == 0 && data[i+1] == 0 && data[i+2] == 0 && data[i+3] == 1 && i+4 < len(data) {
			types = append(types, int(data[i+4]>>1)&0x3f)
			i += 4
		}
	}
	return types
}

func hasNAL(types []int, want int) bool {
	for _, t := range types {
		if t == want {
			return true
		}
	}
	return false
}

// ---- SSH side (same sentinel pattern as the other CX10 tools) ---------------

type runner interface {
	run(cmd string) (string, error)
}

func runChecked(r runner, cmd string, log io.Writer) (string, error) {
	wrapped := "{ " + cmd + "; }; echo __CX10_END_RC=$?"
	for attempt := 1; attempt <= 5; attempt++ {
		out, err := r.run(wrapped)
		if idx := strings.LastIndex(out, "__CX10_END_RC="); idx >= 0 {
			return out[:idx], nil
		}
		fmt.Fprintf(log, "retry %d (err=%v)\n", attempt, err)
		time.Sleep(600 * time.Millisecond)
	}
	return "", fmt.Errorf("output incomplete x5: %s", cmd)
}

type sshRunner struct{ client *ssh.Client }

func (s sshRunner) run(cmd string) (string, error) {
	sess, err := s.client.NewSession()
	if err != nil {
		return "", err
	}
	defer sess.Close()
	var buf bytes.Buffer
	sess.Stdout = &buf
	sess.Stderr = &buf
	done := make(chan error, 1)
	go func() { done <- sess.Run(cmd) }()
	select {
	case err := <-done:
		return buf.String(), err
	case <-time.After(20 * time.Second):
		sess.Close()
		return buf.String(), fmt.Errorf("ssh command timeout 20s")
	}
}

var reSkyKey = regexp.MustCompile(`sky_[0-9A-Fa-f]+`)

func redact(s string) string { return reSkyKey.ReplaceAllString(s, "sky_XXXX") }

func section(r runner, log io.Writer, title, cmd string) string {
	fmt.Fprintf(log, "\n== %s\n$ %s\n", title, redact(cmd))
	out, err := runChecked(r, cmd, log)
	if err != nil {
		fmt.Fprintf(log, "(failed: %v)\n", err)
		return ""
	}
	fmt.Fprint(log, redact(out))
	if out != "" && !strings.HasSuffix(out, "\n") {
		fmt.Fprintln(log)
	}
	return out
}

const kestrelLog = "/run/kestrel-gnd/current.log"

// ---- verdict ----------------------------------------------------------------

type deviceState struct {
	sshOK       bool
	listening   bool // netstat shows :8080 LISTEN
	logListen   bool // "usb-stream: listening" in kestrel log
	logViewer   bool
	settingOn   bool
	settingSeen bool
	linked      bool // recent link stats with video
}

func verdict(pc pcProbe, dev deviceState) string {
	switch {
	case pc.streamBytes > 0 && hasNAL(pc.nalTypes, 19):
		return msgWorksUsePlayer
	case pc.rootOK && pc.streamHdr && pc.streamBytes == 0:
		return msgNoKeyframe
	case pc.rootOK && !pc.streamHdr:
		return msgStreamNoHeader
	case dev.sshOK && !pc.httpTCP:
		return msgNotListening
	case !pc.sshTCP && !pc.httpTCP && !pc.hasUSBNet:
		return msgPCNotOnUSBNet
	case !pc.sshTCP && !pc.httpTCP:
		return msgGogglesUnreachable
	default:
		return msgInconclusive
	}
}

func main() {
	host := flag.String("host", "192.168.3.1", "device address")
	flag.Parse()
	code := run(*host, os.Stdout)
	fmt.Println(msgPressEnter)
	bufio.NewReader(os.Stdin).ReadString('\n')
	os.Exit(code)
}

func run(host string, console io.Writer) int {
	fmt.Fprintln(console, "========================================")
	fmt.Fprintln(console, msgTitle)
	fmt.Fprintln(console, msgIntro)
	fmt.Fprintln(console, "========================================")
	exe, _ := os.Executable()
	logName := filepath.Join(filepath.Dir(exe),
		"cx10-usb-stream-diag-"+time.Now().Format("20060102-150405")+".log")
	logFile, err := os.Create(logName)
	if err != nil {
		fmt.Fprintf(console, "log create failed: %v\n", err)
		return 1
	}
	defer logFile.Close()
	log := io.MultiWriter(console, logFile)
	fmt.Fprintf(log, "log: %s\nhost: %s\n", logName, host)

	var pc pcProbe
	pc.localAddrs = localIPv4s()
	fmt.Fprintf(log, "\n== PC network interfaces (IPv4)\n")
	for _, a := range pc.localAddrs {
		fmt.Fprintln(log, " ", a)
		if strings.Contains(a, " 192.168.3.") {
			pc.hasUSBNet = true
		}
	}
	fmt.Fprintf(log, "PC has a 192.168.3.x address: %v\n", pc.hasUSBNet)

	pc.sshTCP = tcpReachable(net.JoinHostPort(host, "22"), 3*time.Second)
	pc.httpTCP = tcpReachable(net.JoinHostPort(host, "8080"), 3*time.Second)
	fmt.Fprintf(log, "TCP %s:22 reachable: %v\nTCP %s:8080 reachable: %v\n",
		host, pc.sshTCP, host, pc.httpTCP)

	if pc.httpTCP {
		hdr, body, err := httpGet(host, "/", 4096, 5*time.Second)
		fmt.Fprintf(log, "\n== GET http://%s:8080/\nheader: %q err=%v\nbody: %s\n",
			host, firstLine(hdr), err, snippet(body, 300))
		pc.rootOK = err == nil && strings.Contains(hdr, "200") && len(body) > 0
		pc.rootSnippet = snippet(body, 120)

		hdr, body, err = httpGet(host, "/stream.h265", 262144, 10*time.Second)
		pc.streamHdr = strings.Contains(hdr, "200")
		pc.streamBytes = len(body)
		pc.nalTypes = nalTypesOf(body)
		fmt.Fprintf(log, "\n== GET http://%s:8080/stream.h265 (up to 10 s)\nheader: %q err=%v\nbody bytes: %d, first NAL types: %v (32=VPS 33=SPS 34=PPS 19=IDR)\n",
			host, firstLine(hdr), err, pc.streamBytes, pc.nalTypes)
	}

	var dev deviceState
	if pc.sshTCP {
		cfg := &ssh.ClientConfig{
			User:            "root",
			Auth:            []ssh.AuthMethod{ssh.Password("root")},
			HostKeyCallback: ssh.InsecureIgnoreHostKey(),
			Timeout:         10 * time.Second,
		}
		client, err := ssh.Dial("tcp", net.JoinHostPort(host, "22"), cfg)
		if err != nil {
			fmt.Fprintf(log, "\nSSH dial failed: %v\n", err)
		} else {
			defer client.Close()
			dev.sshOK = true
			r := sshRunner{client}
			section(r, log, "model/uptime",
				"cat /proc/device-tree/model 2>/dev/null; echo; uptime")
			section(r, log, "interfaces",
				"ip addr 2>/dev/null | grep -E '^[0-9]+:|inet ' ; echo ---; ip route 2>/dev/null")
			sockets := section(r, log, "listening sockets",
				"netstat -lnt 2>/dev/null || ss -lnt 2>/dev/null; echo ---; netstat -lntp 2>/dev/null | head -20")
			dev.listening = strings.Contains(sockets, ":8080")
			settings := section(r, log, "usb_stream setting",
				"ls -l /var/lib/kestrel/ 2>/dev/null; grep -a 'usb_stream' /var/lib/kestrel/receiver.conf 2>/dev/null; ps | grep '[k]estrel' | head -3")
			dev.settingSeen = strings.Contains(settings, "usb_stream")
			dev.settingOn = regexp.MustCompile(`usb_stream[^0-9a-zA-Z]{0,4}(1|true|on)`).
				MatchString(strings.ToLower(settings))
			klog := section(r, log, "kestrel log: usb-stream / menu / link",
				"grep -aE 'usb-stream|menu: usb|Mbps video=' "+kestrelLog+" 2>/dev/null | tail -30")
			dev.logListen = strings.Contains(klog, "usb-stream: listening")
			dev.logViewer = strings.Contains(klog, "usb-stream: viewer")
			dev.linked = strings.Contains(klog, "Mbps video=")
			section(r, log, "device-side HTTP root page",
				"wget -q -T 3 -O - http://"+host+":8080/ 2>&1 | head -c 300; echo")
		}
	}

	fmt.Fprintf(log, "\n== %s\n", msgSummary)
	fmt.Fprintf(log, "PC on USB net: %v, SSH tcp: %v, :8080 tcp: %v, root page: %v, stream header: %v, stream bytes: %d, NALs: %v\n",
		pc.hasUSBNet, pc.sshTCP, pc.httpTCP, pc.rootOK, pc.streamHdr, pc.streamBytes, pc.nalTypes)
	fmt.Fprintf(log, "device: ssh %v, :8080 listening %v, log listening %v, log viewer %v, setting seen %v on %v, link stats %v\n",
		dev.sshOK, dev.listening, dev.logListen, dev.logViewer, dev.settingSeen, dev.settingOn, dev.linked)
	fmt.Fprintln(log, verdict(pc, dev))
	fmt.Fprintf(log, "\n%s %s\n", msgDone, logName)
	return 0
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimRight(s[:i], "\r")
	}
	return s
}

func snippet(b []byte, n int) string {
	s := strings.TrimSpace(string(b))
	if len(s) > n {
		s = s[:n] + "..."
	}
	return s
}
