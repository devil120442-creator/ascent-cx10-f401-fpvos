package main

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"io"
	"regexp"
	"strings"
	"time"

	"go.bug.st/serial"
	"go.bug.st/serial/enumerator"
)

// Ascent updater wire protocol (flasher transports/ascent.js):
// 36-byte LE header, magic "OTRA", version 3292, type 1=request/2=ack,
// cmd at +12, format 2 at +16, length +20, seq +24, retry +28,
// CRC32 at +32 over header (CRC zeroed) then payload.
// cmd60 FIND_DEVICE, cmd58 live network switch, cmd59 network flag+reboot
// (the Flasher's Switch to network mode; known packet in flasher tests).
const (
	cmdNetworkLive   = 58
	cmdNetworkReboot = 59
	cmdFindDevice    = 60
	headerLen        = 36
)

func encodeFrame(cmd, seq uint32, payload []byte) []byte {
	f := make([]byte, headerLen+len(payload))
	binary.LittleEndian.PutUint32(f[0:], 0x4152544f) // OTRA
	binary.LittleEndian.PutUint16(f[4:], 3292)
	binary.LittleEndian.PutUint16(f[6:], 1)
	binary.LittleEndian.PutUint16(f[10:], 0xabcd)
	binary.LittleEndian.PutUint32(f[12:], cmd)
	binary.LittleEndian.PutUint16(f[16:], 2)
	binary.LittleEndian.PutUint32(f[20:], uint32(len(payload)))
	binary.LittleEndian.PutUint32(f[24:], seq)
	copy(f[headerLen:], payload)
	binary.LittleEndian.PutUint32(f[32:], crc32.ChecksumIEEE(f))
	return f
}

type frame struct {
	typ, cmd, seq uint32
	payload       []byte
	crcOK         bool
}

type frameParser struct{ buf []byte }

func (p *frameParser) push(b []byte) []frame {
	p.buf = append(p.buf, b...)
	var out []frame
	for {
		i := strings.Index(string(p.buf), "OTRA")
		if i < 0 {
			if len(p.buf) > 3 {
				p.buf = p.buf[len(p.buf)-3:]
			}
			return out
		}
		p.buf = p.buf[i:]
		if len(p.buf) < headerLen {
			return out
		}
		n := binary.LittleEndian.Uint32(p.buf[20:])
		if n > 64*1024 {
			p.buf = p.buf[1:]
			continue
		}
		if len(p.buf) < headerLen+int(n) {
			return out
		}
		raw := append([]byte(nil), p.buf[:headerLen+int(n)]...)
		p.buf = p.buf[headerLen+int(n):]
		crc := binary.LittleEndian.Uint32(raw[32:])
		binary.LittleEndian.PutUint32(raw[32:], 0)
		out = append(out, frame{
			typ:     uint32(binary.LittleEndian.Uint16(raw[6:])),
			cmd:     binary.LittleEndian.Uint32(raw[12:]),
			seq:     binary.LittleEndian.Uint32(raw[24:]),
			payload: raw[headerLen:],
			crcOK:   crc32.ChecksumIEEE(raw) == crc,
		})
	}
}

func cstr(p []byte, off, n int) string {
	if off >= len(p) {
		return ""
	}
	end := off + n
	if end > len(p) {
		end = len(p)
	}
	s := string(p[off:end])
	if i := strings.IndexByte(s, 0); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

type deviceInfo struct{ name, firmware, hardware, detail string }

// serialBoard is the board number from the cmd60 serial identity
// (hardware "FPV-Ascent-Sky-472-V1.3-1.1" -> "472"), captured during
// the auto network switch. It is the authoritative identity: SSH
// board-type reads over the USB gadget truncate recurrently and can
// return empty on a genuine Lite+ (observed 2026-12-15).
var serialBoard string

var hardwareBoard = regexp.MustCompile(`-Sky-(\d+)-`)

func boardFromHardware(hardware string) string {
	m := hardwareBoard.FindStringSubmatch(hardware)
	if m == nil {
		return ""
	}
	return m[1]
}

func parseDeviceInfo(p []byte) deviceInfo {
	return deviceInfo{cstr(p, 36, 64), cstr(p, 104, 64), cstr(p, 200, 32), cstr(p, 236, 64)}
}

var airName = regexp.MustCompile(`(?i)^(Ascent_H_Sky|Ascent_Lite(?:_?\+|_plus)?|Ascent_Lite_Plus)$`)

func isFpvosAir(d deviceInfo) bool {
	return airName.MatchString(d.name) && d.detail == "normal mode"
}

// Candidate USB IDs: stock air serial, fpvOS generic updater serial,
// bridge-mode AR8030 IDs. Identity is always verified with cmd60
// before any switch command is sent.
var candidateIDs = map[string]bool{
	"1D76:0101": true, "1D6B:0104": true,
	"4152:8030": true, "1D6B:8030": true,
}

func isCandidate(vid, pid string) bool {
	return candidateIDs[strings.ToUpper(vid)+":"+strings.ToUpper(pid)]
}

type serialPort interface {
	io.ReadWriteCloser
	SetReadTimeout(time.Duration) error
}

func request(port serialPort, cmd, seq uint32, timeout time.Duration) (frame, error) {
	if _, err := port.Write(encodeFrame(cmd, seq, nil)); err != nil {
		return frame{}, err
	}
	parser := &frameParser{}
	deadline := time.Now().Add(timeout)
	buf := make([]byte, 4096)
	for time.Now().Before(deadline) {
		_ = port.SetReadTimeout(300 * time.Millisecond)
		n, err := port.Read(buf)
		if n > 0 {
			for _, f := range parser.push(buf[:n]) {
				if f.seq == seq && (f.cmd == cmd || f.cmd == 0) {
					return f, nil
				}
			}
		}
		if err != nil && n == 0 {
			// Serial disappearing during a switch is expected; caller decides.
			return frame{}, err
		}
	}
	return frame{}, fmt.Errorf("timeout waiting cmd%d reply", cmd)
}

func ackStatus(f frame) (int32, string) {
	if len(f.payload) < 4 {
		return -1, ""
	}
	return int32(binary.LittleEndian.Uint32(f.payload)), cstr(f.payload, 4, 64)
}

// tryAutoNetworkSwitch scans once. sent=true means a switch command was
// accepted (or the port vanished right after sending, as expected).
func tryAutoNetworkSwitch(log io.Writer, override string) (bool, error) {
	fmt.Fprintln(log, msgAutoScan)
	type cand struct{ name, id string }
	var cands []cand
	if override != "" {
		cands = append(cands, cand{override, "override"})
	} else {
		ports, err := enumerator.GetDetailedPortsList()
		if err != nil {
			return false, fmt.Errorf("serial enumerate: %w", err)
		}
		for _, p := range ports {
			fmt.Fprintf(log, "  serial %s VID:PID=%s:%s usb=%v\n", p.Name, p.VID, p.PID, p.IsUSB)
			if p.IsUSB && isCandidate(p.VID, p.PID) {
				cands = append(cands, cand{p.Name, strings.ToUpper(p.VID) + ":" + strings.ToUpper(p.PID)})
			}
		}
	}
	if len(cands) == 0 {
		fmt.Fprintln(log, msgAutoNoSerial)
		return false, nil
	}
	var lastErr error
	for _, c := range cands {
		fmt.Fprintf(log, "%s%s (%s)\n", msgAutoFound, c.name, c.id)
		port, err := serial.Open(c.name, &serial.Mode{BaudRate: 115200})
		if err != nil {
			lastErr = fmt.Errorf("%s open: %w", c.name, err)
			fmt.Fprintln(log, " ", lastErr)
			continue
		}
		sent, err := switchOnPort(log, port)
		port.Close()
		if sent {
			return true, nil
		}
		lastErr = err
		fmt.Fprintln(log, " ", err)
	}
	return false, lastErr
}

func switchOnPort(log io.Writer, port serialPort) (bool, error) {
	seq := uint32(1)
	var info deviceInfo
	ok := false
	for attempt := 0; attempt < 3; attempt++ {
		f, err := request(port, cmdFindDevice, seq, 2*time.Second)
		seq++
		if err == nil && f.cmd == cmdFindDevice {
			info = parseDeviceInfo(f.payload)
			ok = true
			break
		}
		if err != nil {
			last := err
			_ = last
		}
		time.Sleep(500 * time.Millisecond)
	}
	if !ok {
		return false, fmt.Errorf("no FIND_DEVICE reply (not an Ascent updater serial, or still booting)")
	}
	serialBoard = boardFromHardware(info.hardware)
	fmt.Fprintf(log, "%sname=%q firmware=%q hardware=%q detail=%q board=%q\n",
		msgAutoIdentity, info.name, info.firmware, info.hardware, info.detail, serialBoard)
	if !isFpvosAir(info) {
		return false, fmt.Errorf("identity mismatch: not a Lite/Lite+ in fpvOS normal mode; refusing to send switch")
	}
	// Live switch first: no reboot, no persistent flag.
	fmt.Fprintln(log, msgAutoSend58)
	f, err := request(port, cmdNetworkLive, seq, 3*time.Second)
	seq++
	if err == nil && f.cmd == cmdNetworkLive {
		if st, detail := ackStatus(f); st == 0 {
			fmt.Fprintf(log, "%s (cmd58 ack %q)\n", msgAutoSwitchOK, detail)
			return true, nil
		} else {
			fmt.Fprintf(log, "cmd58 refused status=%d detail=%q\n", st, detail)
		}
	} else if err != nil {
		fmt.Fprintf(log, "cmd58 reply: %v\n", err)
		if !strings.Contains(err.Error(), "timeout") {
			// Port vanished after cmd58: the live switch took effect.
			fmt.Fprintln(log, msgAutoSwitchOK)
			return true, nil
		}
	}
	// Fallback: the Flasher's cmd59 (flag + reboot into network mode).
	fmt.Fprintln(log, msgAutoSend59)
	f, err = request(port, cmdNetworkReboot, seq, 3*time.Second)
	if err != nil {
		// Port vanishing after the write is the expected switch/reboot.
		fmt.Fprintf(log, "%s (cmd59 sent, port gone: %v)\n", msgAutoSwitchOK, err)
		return true, nil
	}
	if f.cmd == 0 {
		return false, fmt.Errorf("unit does not know network-mode command")
	}
	if st, detail := ackStatus(f); st != 0 {
		return false, fmt.Errorf("cmd59 refused status=%d detail=%q", st, detail)
	} else {
		fmt.Fprintf(log, "%s (cmd59 ack %q)\n", msgAutoSwitchOK, detail)
	}
	return true, nil
}
