// cx10-air-audio-capture phase1: mic capture verification candidate.
// Auto-switches Lite+ to USB network mode (as probe v4), SSH uploads
// the embedded ARM32 AI shim, records 10s PCM, downloads it, wraps
// WAV and reports RMS/peak. Candidate, not hardware-verified.
package main

import (
	"bufio"
	"bytes"
	_ "embed"
	"encoding/base64"
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"math"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

const version = "phase1-v1"

//go:embed ai_pcm.bin
var aiPcmBin []byte

func runCmd(client *ssh.Client, cmd string, stdin io.Reader, timeout time.Duration) (string, error) {
	sess, err := client.NewSession()
	if err != nil { return "", err }
	defer sess.Close()
	var buf bytes.Buffer
	sess.Stdout = &buf
	sess.Stderr = &buf
	if stdin != nil { sess.Stdin = stdin }
	done := make(chan error, 1)
	go func() { done <- sess.Run(cmd) }()
	select {
	case err := <-done:
		return buf.String(), err
	case <-time.After(timeout):
		sess.Close()
		return buf.String(), fmt.Errorf("timeout %s", timeout)
	}
}

func localIPv4s() []string {
	var out []string
	ifaces, err := net.Interfaces()
	if err != nil { return []string{"(interface list failed: " + err.Error() + ")"} }
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 { continue }
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			if ipnet, ok := a.(*net.IPNet); ok && ipnet.IP.To4() != nil {
				out = append(out, fmt.Sprintf("%s %s", ifc.Name, ipnet.IP.String()))
			}
		}
	}
	return out
}

func hasGadgetNet(host string) (bool, []string) {
	ips := localIPv4s()
	prefix := host
	if i := strings.LastIndex(host, "."); i > 0 { prefix = host[:i+1] }
	for _, s := range ips {
		if strings.Contains(s, " "+prefix) { return true, ips }
	}
	return false, ips
}

func classifyDialErr(err error) string {
	s := err.Error()
	switch {
	case strings.Contains(s, "refused"): return msgErrRefused
	case strings.Contains(s, "timeout") || strings.Contains(s, "deadline"): return msgErrTimeout
	case strings.Contains(s, "no route") || strings.Contains(s, "unreachable"): return msgErrNoRoute
	default: return s
	}
}

func connect(host string, waitSec int, portFlag string, log io.Writer) *ssh.Client {
	deadline := time.Now().Add(time.Duration(waitSec) * time.Second)
	attempt := 0
	switchSent := false
	for {
		attempt++
		remain := int(time.Until(deadline).Seconds())
		if remain < 0 { remain = 0 }
		ok, ips := hasGadgetNet(host)
		fmt.Fprintf(log, "\n[%s %d, %s %ds] %s\n", msgAttempt, attempt, msgRemain, remain, msgCheckNet)
		for _, s := range ips { fmt.Fprintln(log, "  ", s) }
		if ok {
			fmt.Fprintln(log, msgGadgetFound)
		} else {
			fmt.Fprintln(log, msgGadgetMissing)
			if !switchSent {
				sent, serr := tryAutoNetworkSwitch(log, portFlag)
				if serr != nil { fmt.Fprintf(log, "%s %v\n", msgAutoSwitchFail, serr) }
				if sent { switchSent = true; fmt.Fprintln(log, msgAutoSwitchWait) }
			}
		}
		fmt.Fprintf(log, "%s %s:22 ...\n", msgDialing, host)
		conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, "22"), 2*time.Second)
		if err != nil {
			fmt.Fprintf(log, "%s %s\n", msgDialFail, classifyDialErr(err))
		} else {
			fmt.Fprintln(log, msgTCPOK)
			cfg := &ssh.ClientConfig{User: "root", Auth: []ssh.AuthMethod{ssh.Password("root")}, HostKeyCallback: ssh.InsecureIgnoreHostKey(), Timeout: 5 * time.Second}
			conn.SetDeadline(time.Now().Add(8 * time.Second))
			sc, chans, reqs, herr := ssh.NewClientConn(conn, net.JoinHostPort(host, "22"), cfg)
			if herr != nil {
				fmt.Fprintf(log, "%s %v\n", msgSSHFail, herr)
				conn.Close()
			} else {
				conn.SetDeadline(time.Time{})
				fmt.Fprintln(log, msgSSHOK)
				return ssh.NewClient(sc, chans, reqs)
			}
		}
		if time.Now().After(deadline) { return nil }
		fmt.Fprintf(log, "%s\n", msgRetryWait)
		time.Sleep(3 * time.Second)
	}
}

func wavWrap(pcm []byte) []byte {
	var b bytes.Buffer
	dataLen := uint32(len(pcm))
	b.WriteString("RIFF"); binary.Write(&b, binary.LittleEndian, 36+dataLen)
	b.WriteString("WAVEfmt "); binary.Write(&b, binary.LittleEndian, uint32(16))
	binary.Write(&b, binary.LittleEndian, uint16(1)); binary.Write(&b, binary.LittleEndian, uint16(1))
	binary.Write(&b, binary.LittleEndian, uint32(8000)); binary.Write(&b, binary.LittleEndian, uint32(16000))
	binary.Write(&b, binary.LittleEndian, uint16(2)); binary.Write(&b, binary.LittleEndian, uint16(16))
	b.WriteString("data"); binary.Write(&b, binary.LittleEndian, dataLen)
	b.Write(pcm)
	return b.Bytes()
}

func pcmStats(pcm []byte) (rms, peak float64, nonzero int) {
	n := len(pcm) / 2
	var sum float64
	for i := 0; i < n; i++ {
		v := float64(int16(binary.LittleEndian.Uint16(pcm[i*2:])))
		sum += v * v
		if math.Abs(v) > peak { peak = math.Abs(v) }
		if v != 0 { nonzero++ }
	}
	if n > 0 { rms = math.Sqrt(sum / float64(n)) }
	return
}

func main() {
	host := flag.String("host", "192.168.2.1", "air unit address")
	waitSec := flag.Int("wait", 120, "seconds to wait for the device")
	portFlag := flag.String("port", "", "serial port override")
	secs := flag.Int("seconds", 10, "capture seconds")
	flag.Parse()

	exe, _ := os.Executable()
	dir := filepath.Dir(exe)
	stamp := time.Now().Format("20060102-150405")
	logPath := filepath.Join(dir, fmt.Sprintf("cx10-air-audio-capture-%s.log", stamp))
	f, ferr := os.Create(logPath)
	var log io.Writer = os.Stdout
	if ferr == nil { defer f.Close(); log = io.MultiWriter(os.Stdout, f) }
	defer func() { fmt.Print(msgPressEnter); bufio.NewReader(os.Stdin).ReadString('\n') }()

	fmt.Fprintf(log, "%s %s\n%s\n", msgTitle, version, msgReadOnly)
	client := connect(*host, *waitSec, *portFlag, log)
	if client == nil {
		fmt.Fprintf(log, "\n%s\n%s\n%s %s\n", msgNoConnect, msgHints, msgDone, logPath)
		return
	}
	defer client.Close()

	fmt.Fprintln(log, msgUpload)
	out, err := runCmd(client, "cat > /tmp/ai_pcm && chmod +x /tmp/ai_pcm && ls -l /tmp/ai_pcm", bytes.NewReader(aiPcmBin), 30*time.Second)
	fmt.Fprint(log, out)
	if err != nil { fmt.Fprintf(log, "upload failed: %v\n%s %s\n", err, msgDone, logPath); return }

	fmt.Fprintf(log, msgRecord, *secs)
	out, err = runCmd(client, fmt.Sprintf("/tmp/ai_pcm %d /tmp/ai.pcm; echo RC=$?; ls -l /tmp/ai.pcm", *secs), nil, time.Duration(*secs+30)*time.Second)
	fmt.Fprint(log, out)
	if err != nil { fmt.Fprintf(log, "capture failed: %v\n", err) }

	// download PCM in base64 chunks (SSH truncation guard)
	sizeOut, _ := runCmd(client, "wc -c < /tmp/ai.pcm", nil, 15*time.Second)
	size, _ := strconv.Atoi(strings.TrimSpace(sizeOut))
	fmt.Fprintf(log, "pcm size on unit: %d (raw %q)\n", size, strings.TrimSpace(sizeOut))
	var pcm []byte
	const chunk = 32768
	for off := 0; off < size; off += chunk {
		cmd := fmt.Sprintf("dd if=/tmp/ai.pcm bs=1 skip=%d count=%d 2>/dev/null | base64", off, chunk)
		var part []byte
		for try := 0; try < 5; try++ {
			o, e := runCmd(client, cmd, nil, 20*time.Second)
			if e != nil { continue }
			dec, de := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(o), ""))
			if de == nil && len(dec) > 0 { part = dec; break }
		}
		if len(part) == 0 { fmt.Fprintf(log, "download chunk at %d failed\n", off); break }
		pcm = append(pcm, part...)
	}
	fmt.Fprintf(log, "downloaded pcm bytes: %d\n", len(pcm))
	if len(pcm) > 0 {
		wavPath := filepath.Join(dir, fmt.Sprintf("cx10-air-audio-capture-%s.wav", stamp))
		os.WriteFile(wavPath, wavWrap(pcm), 0644)
		rms, peak, nz := pcmStats(pcm)
		fmt.Fprintf(log, "wav: %s\nsamples=%d rms=%.1f peak=%.0f nonzero=%d\n", wavPath, len(pcm)/2, rms, peak, nz)
		if rms > 50 && peak > 500 {
			fmt.Fprintln(log, msgVerdictOK)
		} else {
			fmt.Fprintln(log, msgVerdictQuiet)
		}
	}
	fmt.Fprintln(log, msgDone, logPath)
}
