package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const streamURL = "http://192.168.3.1:8080/stream.h265"
const rootURL = "http://192.168.3.1:8080/"

var logLines []string

func logf(format string, a ...any) {
	s := fmt.Sprintf(format, a...)
	fmt.Println(s)
	logLines = append(logLines, time.Now().Format("15:04:05 ")+s)
}

func playerCandidates() [][2]string {
	var out [][2]string
	if p, err := exec.LookPath("ffplay"); err == nil {
		out = append(out, [2]string{"ffplay", p})
	}
	if p, err := exec.LookPath("mpv"); err == nil {
		out = append(out, [2]string{"mpv", p})
	}
	if p, err := exec.LookPath("vlc"); err == nil {
		out = append(out, [2]string{"vlc", p})
	}
	for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)", "ProgramW6432"} {
		if base := os.Getenv(env); base != "" {
			out = append(out, [2]string{"vlc", filepath.Join(base, "VideoLAN", "VLC", "vlc.exe")})
		}
	}
	out = append(out,
		[2]string{"vlc", `C:\Program Files\VideoLAN\VLC\vlc.exe`},
		[2]string{"vlc", `C:\Program Files (x86)\VideoLAN\VLC\vlc.exe`})
	return out
}

func findPlayer(want string) (string, string) {
	seen := map[string]bool{}
	for _, c := range playerCandidates() {
		if want != "auto" && c[0] != want {
			continue
		}
		if seen[c[1]] {
			continue
		}
		seen[c[1]] = true
		if st, err := os.Stat(c[1]); err == nil && !st.IsDir() {
			return c[0], c[1]
		}
	}
	return "", ""
}

// Raw Annex-B H.265 carries no timestamps, so the player invents a frame
// rate (ffplay/VLC default ~25 fps). At 864p120 that makes every frame
// "early": nothing is ever dropped as late and the queue grows without
// bound -- the ~20 s latency seen on hardware. Telling the player a rate
// at or above the real one flips that: frames arrive late, framedrop /
// drop-late-frames discards them, and latency stays bounded. Overstating
// fps is safe (some drops); understating it is what accumulates delay,
// so the default is the fastest CX10 mode, 144.
func playerArgs(kind string, fps int) []string {
	if kind == "ffplay" {
		// -sync ext: present on arrival, no invented clock to chase.
		// -hwaccel: 120 fps software decode is itself a latency source.
		return []string{"-f", "hevc", "-framerate", fmt.Sprint(fps),
			"-fflags", "nobuffer+discardcorrupt", "-flags", "low_delay",
			"-framedrop", "-sync", "ext", "-hwaccel",
			"-probesize", "32768", "-analyzeduration", "0", "-max_delay", "0",
			"-window_title", "CX10 USB Live", streamURL}
	}
	if kind == "mpv" {
		return []string{"--profile=low-latency", "--untimed", "--no-cache",
			"--demuxer-lavf-format=hevc",
			fmt.Sprintf("--demuxer-lavf-o=framerate=%d", fps),
			"--hwdec=auto-safe", "--title=CX10 USB Live", streamURL}
	}
	// VLC: zero caching, no clock sync/jitter smoothing, hardware decode,
	// few decoder threads (frame threading adds whole frames of delay).
	return []string{fmt.Sprintf("--hevc-fps=%d", fps),
		"--network-caching=0", "--live-caching=0", "--file-caching=0",
		"--clock-jitter=0", "--clock-synchro=0",
		"--drop-late-frames", "--skip-frames",
		"--avcodec-hw=any", "--avcodec-threads=2",
		"--no-video-title-show", streamURL}
}

// measureFPS briefly opens the stream and counts pictures (HEVC slice
// NALs with first_slice_segment_in_pic_flag) over ~1.5 s, so the player
// gets the real mode rate instead of an overstated guess. Overstating
// (144 for a 120 stream) bounds latency but makes the player clock run
// fast and drop frames in bursts; the exact rate + zero caching is
// smoother and no later. Returns 0 if it cannot measure (viewer busy,
// no keyframe yet); caller falls back to 144.
// countPictures counts HEVC pictures in an Annex-B chunk: slice NALs
// (types 0-9, 16-21) whose first_slice_segment_in_pic_flag is set.
func countPictures(data []byte) int {
	pics := 0
	for i := 0; i+4 < len(data); i++ {
		if data[i] != 0 || data[i+1] != 0 || data[i+2] != 1 {
			continue
		}
		nal := data[i+3:]
		if len(nal) < 3 {
			break
		}
		typ := (nal[0] >> 1) & 0x3f
		if (typ <= 9 || (typ >= 16 && typ <= 21)) && nal[2]&0x80 != 0 {
			pics++
		}
		i += 2
	}
	return pics
}

func measureFPS() int {
	client := &http.Client{Timeout: 4 * time.Second}
	resp, err := client.Get(streamURL)
	if err != nil || resp.StatusCode != http.StatusOK {
		if resp != nil {
			resp.Body.Close()
			logf("fps measure: HTTP %d, falling back", resp.StatusCode)
		} else {
			logf("fps measure: %v, falling back", err)
		}
		return 0
	}
	defer resp.Body.Close()
	buf := make([]byte, 65536)
	var tail []byte
	pics := 0
	var start time.Time
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			data := append(tail, buf[:n]...)
			found := countPictures(data)
			if found > 0 && start.IsZero() {
				start = time.Now()
			}
			pics += found
			if len(data) > 4 {
				tail = append([]byte{}, data[len(data)-4:]...)
			} else {
				tail = data
			}
			if !start.IsZero() && time.Since(start) >= 1500*time.Millisecond {
				break
			}
		}
		if rerr != nil {
			break
		}
	}
	if pics < 10 || start.IsZero() {
		logf("fps measure: only %d pictures, falling back", pics)
		return 0
	}
	elapsed := time.Since(start).Seconds()
	measured := float64(pics-1) / elapsed
	logf("fps measure: %d pictures in %.2f s = %.1f fps", pics, elapsed, measured)
	for _, mode := range []int{60, 100, 120, 144} {
		if measured > float64(mode)*0.88 && measured < float64(mode)*1.12 {
			return mode
		}
	}
	return int(measured + 0.5)
}

func checkServer() bool {
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(rootURL)
	if err != nil {
		logf("  GET / : %v", err)
		return false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 65536))
	logf("  GET / : HTTP %d", resp.StatusCode)
	return resp.StatusCode == http.StatusOK
}

func localUSBAddr() string {
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if strings.HasPrefix(a.String(), "192.168.3.") {
			return a.String()
		}
	}
	return ""
}

func saveLog() {
	name := "cx10-usb-stream-" + time.Now().Format("20060102-150405") + ".log"
	dir := "."
	if exe, err := os.Executable(); err == nil {
		dir = filepath.Dir(exe)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(strings.Join(logLines, "\n")+"\n"), 0644); err != nil {
		path = name
		_ = os.WriteFile(path, []byte(strings.Join(logLines, "\n")+"\n"), 0644)
	}
	fmt.Println(msgLogSaved + path)
}

func main() {
	dry := flag.Bool("dry-run", false, "check only, do not launch player")
	player := flag.String("player", "auto", "auto|ffplay|vlc")
	wait := flag.Int("wait", 30, "seconds to wait for goggles")
	fps := flag.Int("fps", 0, "0=auto-measure actual fps; or force fps (60/100/120/144)")
	flag.Parse()

	logf("==================================================")
	logf("%s", msgTitle)
	logf("%s", msgIntro)
	logf(" stream: %s", streamURL)
	logf("==================================================")
	if a := localUSBAddr(); a != "" {
		logf("PC USB addr: %s", a)
	} else {
		logf("PC USB addr: none in 192.168.3.0/24 (may still work, continuing)")
	}

	logf("%s...", msgChecking)
	ok := false
	deadline := time.Now().Add(time.Duration(*wait) * time.Second)
	for {
		if checkServer() {
			ok = true
			break
		}
		if time.Now().After(deadline) {
			break
		}
		logf("%s...", msgWaiting)
		time.Sleep(3 * time.Second)
	}
	if !ok {
		logf("%s", msgNoServer)
		saveLog()
		pause()
		os.Exit(1)
	}
	logf("%s", msgServerOK)

	kind, path := findPlayer(*player)
	if path == "" {
		logf("%s", msgNoPlayer)
		saveLog()
		pause()
		os.Exit(1)
	}
	logf("player: %s (%s)", kind, path)
	if *dry {
		logf("%s", msgDryRun)
		saveLog()
		return
	}

	if *fps == 0 {
		*fps = measureFPS()
		// Let the goggles see the measure viewer leave before the
		// player connects (single viewer).
		time.Sleep(400 * time.Millisecond)
	}
	if *fps < 1 || *fps > 240 {
		logf("fps %d out of range, using 144", *fps)
		*fps = 144
	}
	logf("player fps: %d (raw H.265 has no timestamps)", *fps)
	args := playerArgs(kind, *fps)
	logf("%s: %s %s", msgLaunching, path, strings.Join(args, " "))
	cmd := exec.Command(path, args...)
	if err := cmd.Start(); err != nil {
		logf("launch failed: %v", err)
		saveLog()
		pause()
		os.Exit(1)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		logf("%s (exit: %v)", msgPlayerDied, err)
		saveLog()
		pause()
		os.Exit(1)
	case <-time.After(4 * time.Second):
		logf("%s", msgLaunched)
	}
	saveLog()
	pause()
	_ = runtime.GOOS
}

func pause() {
	fmt.Print(msgPressEnter)
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
}
