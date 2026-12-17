// cx10-pc-screen: one-click PC desktop -> CX10 goggles (r89).
//
// Captures the desktop with the embedded ffmpeg (gdigrab), encodes
// H.265 (hevc_qsv when the GPU takes it, else libx265 ultrafast;
// no B-frames, 1 s GOP) and pushes Annex-B over the USB network to
// the goggles' PC screen receiver (192.168.3.1:8081), which feeds
// it through the gallery playback decoder path. Press Enter to
// stop; disconnecting hands the panel back to FPV.
package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	_ "embed"
)

//go:embed assets/ffmpeg.exe.zip
var embeddedFFmpegZip []byte

var logFile *os.File

func logLine(s string) {
	fmt.Println(s)
	if logFile != nil {
		fmt.Fprintln(logFile, s)
	}
}

func extractFFmpeg() (string, error) {
	zr, err := zip.NewReader(bytes.NewReader(embeddedFFmpegZip), int64(len(embeddedFFmpegZip)))
	if err != nil {
		return "", err
	}
	for _, f := range zr.File {
		if filepath.Base(f.Name) != "ffmpeg.exe" {
			continue
		}
		dir := filepath.Join(os.TempDir(), "cx10-pc-screen")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
		dst := filepath.Join(dir, "ffmpeg.exe")
		if st, err := os.Stat(dst); err == nil && uint64(st.Size()) == f.UncompressedSize64 {
			return dst, nil
		}
		logLine(msgExtract)
		rc, err := f.Open()
		if err != nil {
			return "", err
		}
		defer rc.Close()
		tmp := dst + ".tmp"
		out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
		if err != nil {
			return "", err
		}
		_, err = io.Copy(out, rc)
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			os.Remove(tmp)
			return "", err
		}
		if err := os.Rename(tmp, dst); err != nil {
			os.Remove(tmp)
			if st, serr := os.Stat(dst); serr == nil && uint64(st.Size()) == f.UncompressedSize64 {
				return dst, nil
			}
			return "", err
		}
		return dst, nil
	}
	return "", fmt.Errorf("embedded ffmpeg.exe missing")
}

// qsvWorks probes hevc_qsv with a tiny synthetic encode; the stdin
// is /dev/null, never inherited (an inherited pipe can hang encoder
// probing on this machine class).
func qsvWorks(ffmpeg string) bool {
	cmd := exec.Command(ffmpeg, "-v", "error", "-f", "lavfi",
		"-i", "testsrc2=size=640x360:rate=30", "-frames:v", "10",
		"-vf", "format=nv12", "-c:v", "hevc_qsv", "-f", "null", "-")
	cmd.Stdin = nil
	done := make(chan error, 1)
	go func() { done <- cmd.Run() }()
	select {
	case err := <-done:
		return err == nil
	case <-time.After(15 * time.Second):
		cmd.Process.Kill()
		<-done
		return false
	}
}

type options struct {
	addr    string
	fps     int
	bitrate string
	size    string // scale target, "" keeps capture size
	encoder string // auto | qsv | x265
}

func ffmpegArgs(o options, encoder string) []string {
	args := []string{"-v", "error", "-f", "gdigrab",
		"-framerate", fmt.Sprint(o.fps), "-draw_mouse", "1", "-i", "desktop"}
	vf := "format=nv12"
	if o.size != "" {
		vf = "scale=" + o.size + ":flags=bilinear,format=nv12"
	}
	args = append(args, "-vf", vf, "-r", fmt.Sprint(o.fps))
	if encoder == "qsv" {
		args = append(args, "-c:v", "hevc_qsv", "-preset", "veryfast",
			"-bf", "0", "-g", fmt.Sprint(o.fps), "-b:v", o.bitrate,
			"-maxrate", o.bitrate, "-bufsize", "2M")
	} else {
		args = append(args, "-c:v", "libx265", "-preset", "ultrafast",
			"-tune", "zerolatency", "-bf", "0", "-g", fmt.Sprint(o.fps),
			"-b:v", o.bitrate, "-maxrate", o.bitrate, "-bufsize", "2M",
			"-x265-params", "aud=1")
	}
	return append(args, "-f", "hevc", "pipe:1")
}

func run(o options, dryRun bool) int {
	fmt.Println(msgTitle)
	fmt.Println(msgIntro)
	ffmpeg, err := extractFFmpeg()
	if err != nil {
		logLine(err.Error())
		return 1
	}
	encoder := o.encoder
	if encoder == "auto" {
		if qsvWorks(ffmpeg) {
			encoder = "qsv"
		} else {
			encoder = "x265"
		}
	}
	if encoder == "qsv" {
		logLine(msgEncoderQSV)
	} else {
		logLine(msgEncoderX265)
	}
	args := ffmpegArgs(o, encoder)
	logLine("ffmpeg " + strings.Join(args, " "))
	if dryRun {
		logLine(msgDryRun)
		return 0
	}
	// Wait for the goggles receiver (PC screen ON) up to 30 s.
	var conn net.Conn
	deadline := time.Now().Add(30 * time.Second)
	for {
		conn, err = net.DialTimeout("tcp", o.addr, 2*time.Second)
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			logLine(msgNoGoggles)
			return 1
		}
		logLine(msgWaiting)
		time.Sleep(2 * time.Second)
	}
	defer conn.Close()
	if tc, ok := conn.(*net.TCPConn); ok {
		tc.SetNoDelay(true)
	}
	cmd := exec.Command(ffmpeg, args...)
	cmd.Stdin = nil // never inherit: probing can hang on a pipe
	cmd.Stdout = conn
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		logLine(err.Error())
		return 1
	}
	logLine(msgConnected)
	fmt.Println(msgPressEnter)
	stopped := make(chan struct{})
	go func() {
		bufio.NewReader(os.Stdin).ReadString('\n')
		close(stopped)
	}()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-stopped:
		cmd.Process.Kill()
		<-done
		logLine(msgStopped)
	case err := <-done:
		logLine(msgFFmpegDied)
		if err != nil {
			logLine(err.Error())
		}
	}
	if s := strings.TrimSpace(stderr.String()); s != "" {
		logLine(s)
	}
	return 0
}

func main() {
	var o options
	var dryRun bool
	flag.StringVar(&o.addr, "addr", "192.168.3.1:8081", "goggles PC screen receiver")
	flag.IntVar(&o.fps, "fps", 30, "capture/encode frame rate")
	flag.StringVar(&o.bitrate, "bitrate", "8M", "video bitrate")
	flag.StringVar(&o.size, "size", "1280:720", "scale target W:H, empty keeps desktop size")
	flag.StringVar(&o.encoder, "encoder", "auto", "auto|qsv|x265")
	flag.BoolVar(&dryRun, "dry-run", false, "print parameters only")
	flag.Parse()

	exe, _ := os.Executable()
	logPath := filepath.Join(filepath.Dir(exe),
		"cx10-pc-screen-"+time.Now().Format("20060102-150405")+".log")
	if f, err := os.Create(logPath); err == nil {
		logFile = f
		defer f.Close()
	}
	code := run(o, dryRun)
	if logFile != nil {
		fmt.Println(msgLogSaved + logPath)
	}
	if !dryRun {
		fmt.Print("Enter...")
		bufio.NewReader(os.Stdin).ReadString('\n')
	}
	os.Exit(code)
}
