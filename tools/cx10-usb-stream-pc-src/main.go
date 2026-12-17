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

const streamURL = "http://192.168.3.1:8080/stream.ts"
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

// r83: /stream.ts is MPEG-TS with PTS on both tracks (H.265 + AAC
// audio), so no fps guessing or measure pass is needed -- the raw
// /stream.h265 timing problem (player inventing ~25 fps, unbounded
// queue) does not exist here.
// v5 (2026-12-17): r112 hardware report -- PC latency improved but
// VLC still silent, while the Android viewer on the same TS has
// sound. The goggles stamp each 128 ms AAC frame at its start
// (arrival-128 ms), so audio PTS is always ~128 ms behind the PCR
// clock when the packet is sent. With v4's zero caching VLC treats
// every audio frame as late and drops it; 300 ms of caching covers
// one audio frame plus jitter at a small latency cost. VLC also
// gets a log file so a still-silent run shows whether the audio
// track was found and why frames were dropped.
// ffplay -hwaccel needs a value (v3 omitted it and could fail to
// start; Dot flagged this), "auto" is the portable choice.
func playerArgs(kind, vlcLogPath string) []string {
	if kind == "ffplay" {
		return []string{"-fflags", "nobuffer+discardcorrupt", "-flags", "low_delay",
			"-framedrop", "-hwaccel", "auto",
			"-probesize", "262144", "-analyzeduration", "1000000", "-max_delay", "0",
			"-window_title", "CX10 USB Live", streamURL}
	}
	if kind == "mpv" {
		return []string{"--profile=low-latency", "--no-cache",
			"--hwdec=auto-safe", "--title=CX10 USB Live", streamURL}
	}
	// VLC: 300 ms caching (v5, see above), no clock sync/jitter
	// smoothing, hardware decode, few decoder threads (frame
	// threading adds whole frames of delay).
	args := []string{"--network-caching=300", "--live-caching=300", "--file-caching=300",
		"--clock-jitter=0", "--clock-synchro=0",
		"--drop-late-frames", "--skip-frames",
		"--avcodec-hw=any", "--avcodec-threads=2",
		"--no-video-title-show"}
	if vlcLogPath != "" {
		args = append(args, "--file-logging", "--logfile="+vlcLogPath, "--verbose=2")
	}
	return append(args, streamURL)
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

	logf("MPEG-TS with PTS + AAC audio (needs r83; older firmware has no /stream.ts)")
	vlcLog := ""
	if kind == "vlc" {
		dir := "."
		if exe, err := os.Executable(); err == nil {
			dir = filepath.Dir(exe)
		}
		vlcLog = filepath.Join(dir, "cx10-vlc-"+time.Now().Format("20060102-150405")+".log")
		logf("vlc log: %s", vlcLog)
	}
	args := playerArgs(kind, vlcLog)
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
