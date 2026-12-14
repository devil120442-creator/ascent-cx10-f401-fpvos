// cx10-air-flash: one-click stock Lite/Lite+ -> fpvOS.
// Auto-detects the USB serial updater, reads the stock firmware
// version (18.21.10/17/18), patches the embedded fpvOS beta1 image's
// ASW version byte to match (the stock updater rejects downgrades,
// status -6), then flashes via the Ascent updater protocol
// (cmd60 identity, cmd3 clean reboot, cmd114/115/116/117 file
// transfer with MD5, cmd118 install status) as in fpvOS_flasher
// transports/ascent.js + stages/ascent.js + devices/ascent-air.js.
// Strict preflight: identity + version + image hash/header/CRC are
// verified before any write; an fpvOS unit is refused untouched.
// Candidate build, not hardware-verified.
package main

import (
	"bufio"
	"crypto/md5"
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"encoding/hex"
	"flag"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"go.bug.st/serial"
	"go.bug.st/serial/enumerator"
)

//go:embed assets/base.img
var baseImage []byte

const (
	version     = "v1"
	baseSHA256  = "b5ebaabb4a90f254779b573727a45cbb31b9ce8b8e8c007b887dcd30f6f2bdbc"
	headerLen   = 36
	cmdReboot   = 3
	cmdFind     = 60
	cmdRemote   = 114
	cmdFileBeg  = 115
	cmdFileData = 116
	cmdFileEnd  = 117
	cmdStatus   = 118
)

var candidateIDs = map[string]bool{
	"1D76:0101": true, "1D6B:0104": true,
	"4152:8030": true, "1D6B:8030": true,
}

var (
	airNameRe = regexp.MustCompile(`(?i)^(Ascent_H_Sky|Ascent_Lite(?:_?\+|_plus)?|Ascent_Lite_Plus)$`)
	fwRe      = regexp.MustCompile(`^Ascent_H_Sky_18_21_(10|17|18)$`)
)

// ---------- image ----------

// prepareImage verifies the embedded base image and returns a copy
// with the ASW version byte (offset 0x10) set to patch (10/17/18).
// Only that byte differs between the known-good downgrade images;
// the payload CRC at 0x70 covers bytes from 0x80 and is unchanged.
func prepareImage(patch int) ([]byte, string, error) {
	if patch != 10 && patch != 17 && patch != 18 {
		return nil, "", fmt.Errorf("unsupported patch version %d", patch)
	}
	sum := sha256.Sum256(baseImage)
	if hex.EncodeToString(sum[:]) != baseSHA256 {
		return nil, "", fmt.Errorf("embedded image SHA-256 mismatch")
	}
	if len(baseImage) < 0x80 || string(baseImage[:3]) != "ASW" {
		return nil, "", fmt.Errorf("embedded image has no ASW header")
	}
	board := binary.LittleEndian.Uint32(baseImage[4:])
	maj := binary.LittleEndian.Uint32(baseImage[8:])
	min := binary.LittleEndian.Uint32(baseImage[12:])
	if board != 3 || maj != 18 || min != 21 || baseImage[16] != 10 {
		return nil, "", fmt.Errorf("embedded image header board=%d version=%d.%d.%d, want H_Sky 18.21.10", board, maj, min, baseImage[16])
	}
	if int(binary.LittleEndian.Uint32(baseImage[0x74:])) != len(baseImage) {
		return nil, "", fmt.Errorf("embedded image size field mismatch")
	}
	if binary.LittleEndian.Uint32(baseImage[0x70:]) != crc32.ChecksumIEEE(baseImage[0x80:]) {
		return nil, "", fmt.Errorf("embedded image payload CRC mismatch")
	}
	img := append([]byte(nil), baseImage...)
	img[16] = byte(patch)
	return img, fmt.Sprintf("Ascent_H_Sky_18_21_%d.img", patch), nil
}

// ---------- protocol ----------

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
	cmd, seq uint32
	payload  []byte
	crcOK    bool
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

func i32(p []byte, off int) int32 {
	if len(p) < off+4 {
		return 0
	}
	return int32(binary.LittleEndian.Uint32(p[off:]))
}

type deviceInfo struct {
	maxChunk                       int32
	sdk, name, firmware, hardware  string
	status                         int32
	detail                         string
}

func parseDeviceInfo(p []byte) deviceInfo {
	return deviceInfo{
		maxChunk: i32(p, 0), sdk: cstr(p, 4, 32), name: cstr(p, 36, 64),
		firmware: cstr(p, 104, 64), hardware: cstr(p, 200, 32),
		status: i32(p, 232), detail: cstr(p, 236, 64),
	}
}

func (d deviceInfo) String() string {
	return fmt.Sprintf("name=%q firmware=%q hardware=%q detail=%q sdk=%q", d.name, d.firmware, d.hardware, d.detail, d.sdk)
}

// stockPatch returns the image patch version for a stock unit, or an
// error explaining why this unit must not be written.
func stockPatch(d deviceInfo) (int, error) {
	if d.detail == "normal mode" || d.detail == "bridge mode" || d.detail == "clean RAM mode" {
		return 0, errAlreadyFpvos
	}
	if !airNameRe.MatchString(d.name) && !(d.name == "Ascent" && d.hardware == "FPV-Edu-Sky-V0.0-0.0") {
		return 0, fmt.Errorf("identity mismatch: %s", d)
	}
	if d.hardware != "FPV-Edu-Sky-V0.0-0.0" && !strings.Contains(d.hardware, "Ascent-Sky") {
		return 0, fmt.Errorf("hardware mismatch: %s", d)
	}
	m := fwRe.FindStringSubmatch(d.firmware)
	if m == nil {
		return 0, fmt.Errorf("unsupported stock firmware %q (only 18.21.10/17/18 known); refusing to write", d.firmware)
	}
	switch m[1] {
	case "10":
		return 10, nil
	case "17":
		return 17, nil
	default:
		return 18, nil
	}
}

var errAlreadyFpvos = fmt.Errorf("already fpvOS")

func isUpdatePlaceholder(d deviceInfo) bool {
	return d.name == "Ascent" && d.hardware == "FPV-Edu-Sky-V0.0-0.0"
}

type session struct {
	port   serial.Port
	seq    uint32
	parser frameParser
}

func (s *session) request(cmd uint32, payload []byte, timeout time.Duration, retries int) (frame, error) {
	var lastErr error
	for attempt := 0; attempt <= retries; attempt++ {
		s.seq++
		seq := s.seq
		if _, err := s.port.Write(encodeFrame(cmd, seq, payload)); err != nil {
			return frame{}, err
		}
		deadline := time.Now().Add(timeout)
		buf := make([]byte, 8192)
		for time.Now().Before(deadline) {
			_ = s.port.SetReadTimeout(300 * time.Millisecond)
			n, err := s.port.Read(buf)
			if n > 0 {
				for _, f := range s.parser.push(buf[:n]) {
					if f.seq == seq && (f.cmd == cmd || f.cmd == 0) {
						if f.cmd == 0 {
							return f, fmt.Errorf("unit does not know cmd%d", cmd)
						}
						return f, nil
					}
				}
			}
			if err != nil && n == 0 {
				lastErr = err
				break
			}
		}
		if lastErr == nil {
			lastErr = fmt.Errorf("timeout waiting cmd%d reply", cmd)
		}
	}
	return frame{}, lastErr
}

func (s *session) deviceInfo() (deviceInfo, error) {
	f, err := s.request(cmdFind, nil, 3*time.Second, 2)
	if err != nil {
		return deviceInfo{}, err
	}
	return parseDeviceInfo(f.payload), nil
}

func ackOK(f frame) (int32, string) {
	return i32(f.payload, 0), cstr(f.payload, 4, 64)
}

// ---------- port discovery ----------

func candidatePorts(override string) []string {
	if override != "" {
		return []string{override}
	}
	ports, err := enumerator.GetDetailedPortsList()
	if err != nil {
		return nil
	}
	var out []string
	for _, p := range ports {
		if p.IsUSB && candidateIDs[strings.ToUpper(p.VID)+":"+strings.ToUpper(p.PID)] {
			out = append(out, p.Name)
		}
	}
	return out
}

// findUnit polls for a candidate serial that answers cmd60 as an air
// unit (stock, fpvOS, or update placeholder). Returns open session.
func findUnit(log io.Writer, override string, wait time.Duration) (*session, deviceInfo, string, error) {
	deadline := time.Now().Add(wait)
	announced := map[string]bool{}
	for {
		for _, name := range candidatePorts(override) {
			port, err := serial.Open(name, &serial.Mode{BaudRate: 115200})
			if err != nil {
				continue
			}
			s := &session{port: port, seq: 1}
			info, err := s.deviceInfo()
			if err == nil && (airNameRe.MatchString(info.name) || isUpdatePlaceholder(info)) {
				if !announced[name] {
					fmt.Fprintf(log, "%s%s\n", msgFound, name)
				}
				return s, info, name, nil
			}
			port.Close()
		}
		if time.Now().After(deadline) {
			return nil, deviceInfo{}, "", fmt.Errorf("air unit serial not found")
		}
		fmt.Fprintln(log, msgNoSerial)
		time.Sleep(3 * time.Second)
	}
}

// ---------- flash ----------

func encodeFileStart(md5hex string, length int, remotePath string) []byte {
	p := make([]byte, 64+4+4+128+128)
	copy(p[0:], md5hex)
	binary.LittleEndian.PutUint32(p[64:], uint32(length))
	binary.LittleEndian.PutUint32(p[68:], 1)
	copy(p[72:], remotePath)
	copy(p[200:], "/cx10-air-flash/"+filepath.Base(remotePath))
	return p
}

func flash(log io.Writer, s *session, img []byte, remoteName string, maxChunk int32) error {
	chunk := 256 * 1024
	if maxChunk > 0 && int(maxChunk) < chunk {
		chunk = int(maxChunk)
	}
	if maxChunk > 1024*1024 {
		chunk = 1024 * 1024
	} else if maxChunk >= 256*1024 {
		chunk = int(maxChunk)
	}
	sum := md5.Sum(img)
	md5hex := hex.EncodeToString(sum[:])
	remotePath := "/tmp/pc/" + remoteName
	fmt.Fprintf(log, "file %s %d bytes md5 %s chunk %d\n", remotePath, len(img), md5hex, chunk)

	f, err := s.request(cmdRemote, nil, 30*time.Second, 1)
	if err != nil {
		return fmt.Errorf("remote upgrade: %w", err)
	}
	if st, detail := ackOK(f); st != 0 {
		return fmt.Errorf("remote upgrade refused status=%d %q", st, detail)
	}
	f, err = s.request(cmdFileBeg, encodeFileStart(md5hex, len(img), remotePath), 10*time.Second, 1)
	if err != nil {
		return fmt.Errorf("file start: %w", err)
	}
	if st, detail := ackOK(f); st != 0 {
		return fmt.Errorf("file start refused status=%d %q", st, detail)
	}
	time.Sleep(100 * time.Millisecond)

	lastPct := -1
	for off := 0; off < len(img); off += chunk {
		end := off + chunk
		if end > len(img) {
			end = len(img)
		}
		part := img[off:end]
		// Never resent: the updater appends each data chunk.
		f, err := s.request(cmdFileData, part, 30*time.Second, 0)
		if err != nil {
			return fmt.Errorf("file data at %d: %w", off, err)
		}
		length, cur, total, status := i32(f.payload, 0), i32(f.payload, 4), i32(f.payload, 8), i32(f.payload, 12)
		detail := cstr(f.payload, 16, 64)
		if status != 0 || detail != "OK" || (length != int32(len(part)) && length != 0) ||
			cur != int32(end) || total != int32(len(img)) {
			return fmt.Errorf("chunk rejected at %d: status=%d %q length=%d received=%d/%d want %d/%d",
				off, status, detail, length, cur, total, end, len(img))
		}
		if pct := end * 100 / len(img); pct != lastPct {
			lastPct = pct
			fmt.Fprintf(log, "\r%s %d%%", msgUpload, pct)
		}
	}
	fmt.Fprintln(log)

	f, err = s.request(cmdFileEnd, nil, 30*time.Second, 2)
	if err != nil {
		return fmt.Errorf("file end: %w", err)
	}
	if st, detail := ackOK(f); st != 0 || detail != "OK" {
		return fmt.Errorf("unit rejected file status=%d %q", st, detail)
	}

	started := time.Now()
	last := ""
	for {
		time.Sleep(500 * time.Millisecond)
		f, err := s.request(cmdStatus, nil, 8*time.Second, 1)
		if err != nil {
			return fmt.Errorf("upgrade status: %w (do not unplug; check unit LED and retry only after it settles)", err)
		}
		percent, status, detail := i32(f.payload, 0), i32(f.payload, 4), cstr(f.payload, 8, 64)
		now := fmt.Sprintf("%d%% status=%d %s", percent, status, detail)
		if now != last {
			fmt.Fprintf(log, "%s %s\n", msgInstall, now)
			last = now
		}
		if status < 0 {
			return fmt.Errorf("unit reports update failure status=%d %s", status, detail)
		}
		if percent > 99 {
			return nil
		}
		if time.Since(started) > 10*time.Minute {
			return fmt.Errorf("install did not finish within 10 minutes")
		}
	}
}

func run(log io.Writer, override string, wait time.Duration, dryRun bool) error {
	fmt.Fprintln(log, msgScan)
	s, info, _, err := findUnit(log, override, wait)
	if err != nil {
		return err
	}
	fmt.Fprintf(log, "%s%s\n", msgIdentity, info)
	patch, err := stockPatch(info)
	if err == errAlreadyFpvos {
		s.port.Close()
		fmt.Fprintln(log, msgAlready)
		return nil
	}
	if err != nil {
		s.port.Close()
		return err
	}
	fmt.Fprintf(log, "%s18.21.%d\n", msgVersion, patch)
	img, remoteName, err := prepareImage(patch)
	if err != nil {
		s.port.Close()
		return err
	}
	isum := sha256.Sum256(img)
	fmt.Fprintf(log, "%s%s sha256=%s\n", msgImage, remoteName, hex.EncodeToString(isum[:]))
	if dryRun {
		s.port.Close()
		fmt.Fprintln(log, msgDryRun)
		return nil
	}

	// Enter update mode unless already there (placeholder identity).
	if !isUpdatePlaceholder(info) {
		fmt.Fprintln(log, msgEnterUpdate)
		payload := make([]byte, 32)
		copy(payload, "clean")
		_, _ = s.request(cmdReboot, payload, 8*time.Second, 1)
		s.port.Close()
		fmt.Fprintln(log, msgWaitUpdate)
		time.Sleep(3 * time.Second)
		s2, info2, _, err := findUnit(log, override, 90*time.Second)
		if err != nil {
			return fmt.Errorf("update mode reconnect: %w (power-cycle the unit and retry)", err)
		}
		s = s2
		fmt.Fprintf(log, "%s%s\n", msgIdentity, info2)
		if p2, err := stockPatch(info2); err != nil || p2 != patch {
			s.port.Close()
			return fmt.Errorf("update-mode identity/version mismatch (patch=%d err=%v); refusing to write", p2, err)
		}
		info = info2
	}
	fmt.Fprintln(log, msgUpdateOK)

	if err := flash(log, s, img, remoteName, info.maxChunk); err != nil {
		s.port.Close()
		return err
	}
	s.port.Close()

	fmt.Fprintln(log, msgWaitReboot)
	time.Sleep(5 * time.Second)
	s3, info3, _, err := findUnit(log, override, 120*time.Second)
	if err != nil {
		return fmt.Errorf("post-flash reconnect: %w (install reported complete; power-cycle and check with goggles)", err)
	}
	defer s3.port.Close()
	fmt.Fprintf(log, "%s%s\n", msgIdentity, info3)
	wantFw := strings.TrimSuffix(remoteName, ".img")
	if info3.firmware != wantFw {
		return fmt.Errorf("post-flash firmware %q, want %q", info3.firmware, wantFw)
	}
	if info3.detail != "normal mode" && info3.detail != "OK" && info3.detail != "" {
		fmt.Fprintf(log, "note: detail=%q\n", info3.detail)
	}
	fmt.Fprintln(log, msgSuccess)
	return nil
}

func main() {
	portFlag := flag.String("port", "", "serial port override (e.g. COM14)")
	waitFlag := flag.Int("wait", 120, "seconds to wait for the air unit")
	dryFlag := flag.Bool("dry-run", false, "detect only, do not write")
	flag.Parse()

	logName := "cx10-air-flash-" + time.Now().Format("20060102-150405") + ".log"
	lf, _ := os.Create(logName)
	var log io.Writer = os.Stdout
	if lf != nil {
		defer lf.Close()
		log = io.MultiWriter(os.Stdout, lf)
	}
	fmt.Fprintln(log, msgTitle, version)
	fmt.Fprintln(log, msgIntro)
	fmt.Fprintln(log)

	err := run(log, *portFlag, time.Duration(*waitFlag)*time.Second, *dryFlag)
	if err != nil {
		fmt.Fprintf(log, "%s%v\n", msgFail, err)
	}
	// Ensure log has no serial numbers: identity lines omit them by design.
	fmt.Fprintf(log, "%s%s\n", msgDone, logName)
	fmt.Fprint(os.Stdout, msgPressEnter)
	bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil {
		os.Exit(1)
	}
}
