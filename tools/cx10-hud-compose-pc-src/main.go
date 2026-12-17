// cx10-hud-compose: PC-side HUD composition for CX10 fpvOS recordings.
//
// Reads each FPV recording's telemetry sidecar (<name>.mp4.telemetry.jsonl,
// kestrel.telemetry v1), renders the recorded HUD (left/right canopy
// panels from hud_v1 in the goggles layout; Betaflight OSD grid only
// with -bf, off by default as on the goggles) and
// composites it over every video frame with ffmpeg. 864p120 stays 120 fps;
// the overlay stream itself is sent at up to 60 Hz (HUD data changes far
// slower than that) and ffmpeg holds each overlay until the next.
//
// One-click: double-click in the recordings folder to batch the whole
// folder (recursive), or drag files/folders onto the exe. Originals are
// never modified; outputs are <name>_hud.mp4 next to each recording.
// ffmpeg is taken from beside the exe or PATH; if missing, the Windows
// essentials build is downloaded once from gyan.dev (linked by ffmpeg.org).
package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var (
	flagOverwrite = flag.Bool("overwrite", false, "redo outputs that already exist")
	flagCodec     = flag.String("codec", "libx265", "ffmpeg video encoder (libx265, libx264, hevc_nvenc, ...)")
	flagCRF       = flag.Int("crf", 18, "encoder CRF/CQ quality (lower = better)")
	flagPreset    = flag.String("preset", "veryfast", "encoder preset")
	flagCLI       = flag.Bool("cli", false, "console mode instead of the GUI window")
	flagBFOSD     = flag.Bool("bf", false, "also burn in the Betaflight OSD grid (off by default, as on the goggles)")
)

// Embedded Windows ffmpeg (gyan.dev essentials 9.1, GPLv3; see
// assets/NOTICE.txt). ffprobe is not embedded: probe() falls back to
// parsing `ffmpeg -i`, so ffmpeg alone is everything required.
//
//go:embed assets/ffmpeg.exe.zip
var embeddedFFmpegZip []byte

// GUI hooks (set by the Windows UI; nil in console mode).
var (
	uiLog      func(string)
	uiProgress func(int)
	cancelMu   sync.Mutex
	cancelFn   func()
)

func logLine(s string) {
	if uiLog != nil {
		uiLog(s)
	} else {
		fmt.Println(s)
	}
}

func cancelCurrent() {
	cancelMu.Lock()
	fn := cancelFn
	cancelMu.Unlock()
	if fn != nil {
		fn()
	}
}

func main() {
	flag.Parse()
	if !*flagCLI && runtime.GOOS == "windows" {
		os.Exit(runUI(flag.Args()))
	}
	fmt.Println(msgTitle)
	fmt.Println(msgUsage)
	fmt.Println()
	code := run(flag.Args())
	if len(flag.Args()) == 0 {
		fmt.Print(msgPressEnter)
		bufio.NewReader(os.Stdin).ReadString('\n')
	}
	os.Exit(code)
}

func run(args []string) int {
	fmt.Println(msgScanning)
	files := collect(args)
	if len(files) == 0 {
		fmt.Println(msgNone)
		return 1
	}
	fmt.Printf(msgFound+"\n", len(files))
	ffmpeg, ffprobe, err := findFFmpeg()
	if err != nil {
		fmt.Printf(msgFFmpegFail+"\n", err)
		return 1
	}
	r, err := newRenderer()
	if err != nil {
		fmt.Println(err)
		return 1
	}
	done, skipped, failed := 0, 0, 0
	for i, file := range files {
		out := strings.TrimSuffix(file, filepath.Ext(file)) + "_hud.mp4"
		if _, err := os.Stat(out); err == nil && !*flagOverwrite {
			fmt.Printf(msgSkipExists+"\n", i+1, len(files), filepath.Base(file))
			skipped++
			continue
		}
		err := compose(ffmpeg, ffprobe, r, file, out, i+1, len(files))
		if err != nil {
			fmt.Printf(msgFailOne+"\n", err)
			failed++
			continue
		}
		fmt.Printf(msgDoneOne+"\n", out)
		done++
	}
	fmt.Printf(msgSummary+"\n", done, skipped, failed)
	if failed > 0 {
		return 1
	}
	return 0
}

// collect expands args (files/dirs) or, with no args, the current folder
// and the exe's folder, into recordings that have a telemetry sidecar.
func collect(args []string) []string {
	var roots []string
	if len(args) > 0 {
		roots = args
	} else {
		if cwd, err := os.Getwd(); err == nil {
			roots = append(roots, cwd)
		}
		if exe, err := os.Executable(); err == nil {
			roots = append(roots, filepath.Dir(exe))
		}
	}
	// Dedupe roots: on double-click cwd == exe folder, which used to
	// walk the whole tree twice.
	{
		uniq := map[string]bool{}
		var deduped []string
		for _, root := range roots {
			abs, err := filepath.Abs(root)
			if err != nil {
				abs = root
			}
			key := abs
			if runtime.GOOS == "windows" {
				key = strings.ToLower(abs)
			}
			if !uniq[key] {
				uniq[key] = true
				deduped = append(deduped, root)
			}
		}
		roots = deduped
	}
	seen := map[string]bool{}
	var out []string
	add := func(path string) {
		abs, err := filepath.Abs(path)
		if err != nil || seen[abs] {
			return
		}
		seen[abs] = true
		if isRecording(abs) {
			out = append(out, abs)
		}
	}
	for _, root := range roots {
		info, err := os.Stat(root)
		if err != nil {
			continue
		}
		if !info.IsDir() {
			add(root)
			continue
		}
		filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				switch d.Name() {
				case "exports", ".git", "node_modules", "$RECYCLE.BIN", "System Volume Information":
					return filepath.SkipDir
				}
			}
			if !d.IsDir() {
				add(path)
			}
			return nil
		})
	}
	sort.Strings(out)
	return out
}

func isRecording(path string) bool {
	name := strings.ToLower(filepath.Base(path))
	if !strings.HasSuffix(name, ".mp4") ||
		strings.HasSuffix(name, "_screen.mp4") ||
		strings.HasSuffix(name, "_hud.mp4") ||
		strings.Contains(name, "-hud-") {
		return false
	}
	_, err := os.Stat(path + ".telemetry.jsonl")
	return err == nil
}

func exeName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

// findFFmpeg locates ffmpeg/ffprobe beside the exe, in cwd, on PATH, or in
// common install dirs; on Windows it downloads the essentials build once.
func findFFmpeg() (string, string, error) {
	var dirs []string
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Dir(exe))
	}
	if cwd, err := os.Getwd(); err == nil {
		dirs = append(dirs, cwd)
	}
	dirs = append(dirs, filepath.Join(os.TempDir(), "cx10-hud-compose"))
	if runtime.GOOS == "windows" {
		dirs = append(dirs, `C:\ffmpeg\bin`, `C:\Program Files\ffmpeg\bin`)
	}
	for _, dir := range dirs {
		ff := filepath.Join(dir, exeName("ffmpeg"))
		if _, err := os.Stat(ff); err == nil {
			fp := filepath.Join(dir, exeName("ffprobe"))
			if _, err := os.Stat(fp); err != nil {
				fp = ""
			}
			return ff, fp, nil
		}
	}
	if ff, err := exec.LookPath("ffmpeg"); err == nil {
		fp, _ := exec.LookPath("ffprobe")
		return ff, fp, nil
	}
	if runtime.GOOS != "windows" {
		return "", "", fmt.Errorf("ffmpeg not found in PATH")
	}
	// Embedded ffmpeg first: extract once to temp cache, no download.
	if ff, err := extractEmbeddedFFmpeg(); err == nil {
		logLine(msgFFmpegReady)
		return ff, "", nil
	} else {
		logLine(fmt.Sprintf(msgFFmpegEmbedFail, err))
	}
	logLine(msgFFmpegDL)
	// Download once (~119MB), then extract; the old code silently
	// re-downloaded the whole zip to temp if extracting beside the exe
	// failed, doubling the wait with no progress shown.
	zipPath, err := downloadFFmpegZip()
	if err != nil {
		return "", "", err
	}
	defer os.Remove(zipPath)
	logLine(msgFFmpegExtract)
	dir := dirs[0]
	if err := extractFFmpeg(zipPath, dir); err != nil {
		dir = filepath.Join(os.TempDir(), "cx10-hud-compose")
		if err2 := extractFFmpeg(zipPath, dir); err2 != nil {
			return "", "", err
		}
	}
	logLine(msgFFmpegReady)
	return filepath.Join(dir, "ffmpeg.exe"), filepath.Join(dir, "ffprobe.exe"), nil
}

func extractEmbeddedFFmpeg() (string, error) {
	zr, err := zip.NewReader(bytes.NewReader(embeddedFFmpegZip), int64(len(embeddedFFmpegZip)))
	if err != nil {
		return "", err
	}
	for _, f := range zr.File {
		if filepath.Base(f.Name) != "ffmpeg.exe" {
			continue
		}
		dir := filepath.Join(os.TempDir(), "cx10-hud-compose")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
		dst := filepath.Join(dir, "ffmpeg.exe")
		if st, err := os.Stat(dst); err == nil && uint64(st.Size()) == f.UncompressedSize64 {
			return dst, nil // already extracted by a previous run
		}
		logLine(msgFFmpegExtract)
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
			// Another instance may have extracted it meanwhile.
			if st, serr := os.Stat(dst); serr == nil && uint64(st.Size()) == f.UncompressedSize64 {
				return dst, nil
			}
			return "", err
		}
		return dst, nil
	}
	return "", fmt.Errorf("embedded ffmpeg.exe missing")
}

// progressReader reports download progress (log line + UI progress bar)
// at most every 2 seconds.
type progressReader struct {
	r     io.Reader
	total int64
	read  atomic.Int64
	start time.Time
	last  time.Time
}

func (pr *progressReader) Read(b []byte) (int, error) {
	n, err := pr.r.Read(b)
	if n > 0 {
		got := pr.read.Add(int64(n))
		if time.Since(pr.last) >= 2*time.Second {
			pr.last = time.Now()
			mb := float64(got) / 1e6
			speed := mb / time.Since(pr.start).Seconds()
			if pr.total > 0 {
				pct := int(got * 100 / pr.total)
				logLine(fmt.Sprintf(msgFFmpegProg, mb, float64(pr.total)/1e6, pct, speed))
				if uiProgress != nil {
					uiProgress(pct)
				}
			} else {
				logLine(fmt.Sprintf(msgFFmpegProgUnknown, mb, speed))
			}
		}
	}
	return n, err
}

func downloadFFmpegZip() (string, error) {
	const url = "https://www.gyan.dev/ffmpeg/builds/ffmpeg-release-essentials.zip"
	// Overall cap 10 min, but abort much sooner if the connection stalls
	// (no bytes for 30s) instead of looking frozen; UI Cancel also aborts.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	cancelMu.Lock()
	cancelFn = cancel
	cancelMu.Unlock()
	defer func() {
		cancelMu.Lock()
		cancelFn = nil
		cancelMu.Unlock()
	}()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	transport := &http.Transport{ResponseHeaderTimeout: 30 * time.Second}
	client := &http.Client{Transport: transport}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %s", resp.Status)
	}
	tmp, err := os.CreateTemp("", "ffmpeg-*.zip")
	if err != nil {
		return "", err
	}
	pr := &progressReader{r: resp.Body, total: resp.ContentLength, start: time.Now(), last: time.Now()}
	stall := make(chan struct{})
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		var prev int64
		lastChange := time.Now()
		for {
			select {
			case <-stall:
				return
			case <-ticker.C:
				cur := pr.read.Load()
				if cur != prev {
					prev = cur
					lastChange = time.Now()
				} else if time.Since(lastChange) > 30*time.Second {
					cancel()
					return
				}
			}
		}
	}()
	_, copyErr := io.Copy(tmp, pr)
	close(stall)
	if err := tmp.Close(); copyErr == nil {
		copyErr = err
	}
	if copyErr != nil {
		os.Remove(tmp.Name())
		if ctx.Err() != nil {
			return "", fmt.Errorf("%s: %w", msgFFmpegTimeout, ctx.Err())
		}
		return "", copyErr
	}
	if pr.total > 0 && pr.read.Load() != pr.total {
		os.Remove(tmp.Name())
		return "", fmt.Errorf("incomplete download: %d of %d bytes", pr.read.Load(), pr.total)
	}
	return tmp.Name(), nil
}

func extractFFmpeg(zipPath, dir string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer zr.Close()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	found := 0
	for _, f := range zr.File {
		base := filepath.Base(f.Name)
		if base != "ffmpeg.exe" && base != "ffprobe.exe" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(filepath.Join(dir, base), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
		if err != nil {
			rc.Close()
			return err
		}
		_, err = io.Copy(out, rc)
		rc.Close()
		out.Close()
		if err != nil {
			return err
		}
		found++
	}
	if found == 0 {
		return fmt.Errorf("ffmpeg.exe not in downloaded zip")
	}
	return nil
}

type mediaInfo struct {
	width, height int
	fps           float64
	duration      float64
}

func probe(ffmpeg, ffprobe, file string) (mediaInfo, error) {
	if ffprobe != "" {
		cmd := exec.Command(ffprobe, "-v", "error", "-select_streams", "v:0",
			"-show_entries", "stream=width,height,r_frame_rate,avg_frame_rate",
			"-show_entries", "format=duration", "-of", "json", file)
		out, err := cmd.Output()
		if err == nil {
			var j struct {
				Streams []struct {
					Width        int    `json:"width"`
					Height       int    `json:"height"`
					RFrameRate   string `json:"r_frame_rate"`
					AvgFrameRate string `json:"avg_frame_rate"`
				} `json:"streams"`
				Format struct {
					Duration string `json:"duration"`
				} `json:"format"`
			}
			if json.Unmarshal(out, &j) == nil && len(j.Streams) > 0 {
				s := j.Streams[0]
				fps := parseRate(s.AvgFrameRate)
				if fps <= 0 {
					fps = parseRate(s.RFrameRate)
				}
				dur, _ := strconv.ParseFloat(j.Format.Duration, 64)
				if s.Width > 0 && s.Height > 0 && fps > 0 && dur > 0 {
					return mediaInfo{s.Width, s.Height, fps, dur}, nil
				}
			}
		}
	}
	// Fallback: parse `ffmpeg -i` stderr.
	cmd := exec.Command(ffmpeg, "-i", file)
	var buf bytes.Buffer
	cmd.Stderr = &buf
	cmd.Run()
	text := buf.String()
	dim := regexp.MustCompile(`Video:.*?(\d{3,5})x(\d{3,5})`).FindStringSubmatch(text)
	fpsM := regexp.MustCompile(`([\d.]+) fps`).FindStringSubmatch(text)
	durM := regexp.MustCompile(`Duration: (\d+):(\d+):([\d.]+)`).FindStringSubmatch(text)
	if dim == nil || fpsM == nil || durM == nil {
		return mediaInfo{}, fmt.Errorf("cannot probe %s", filepath.Base(file))
	}
	w, _ := strconv.Atoi(dim[1])
	h, _ := strconv.Atoi(dim[2])
	fps, _ := strconv.ParseFloat(fpsM[1], 64)
	hh, _ := strconv.ParseFloat(durM[1], 64)
	mm, _ := strconv.ParseFloat(durM[2], 64)
	ss, _ := strconv.ParseFloat(durM[3], 64)
	return mediaInfo{w, h, fps, hh*3600 + mm*60 + ss}, nil
}

func parseRate(s string) float64 {
	parts := strings.Split(s, "/")
	if len(parts) != 2 {
		v, _ := strconv.ParseFloat(s, 64)
		return v
	}
	n, _ := strconv.ParseFloat(parts[0], 64)
	d, _ := strconv.ParseFloat(parts[1], 64)
	if d == 0 {
		return 0
	}
	return n / d
}

func compose(ffmpeg, ffprobe string, r *renderer, file, out string, index, total int) error {
	samples, err := loadTelemetry(file + ".telemetry.jsonl")
	if err != nil {
		return err
	}
	info, err := probe(ffmpeg, ffprobe, file)
	if err != nil {
		return err
	}
	logLine(fmt.Sprintf(msgComposing, index, total, filepath.Base(file), info.width, info.height, info.fps, filepath.Base(out)))

	overlayFPS := info.fps
	for overlayFPS > 60 {
		overlayFPS /= 2
	}
	frames := int(info.duration * overlayFPS)
	if frames < 1 {
		frames = 1
	}

	part := out + ".part.mp4"
	os.Remove(part)
	args := []string{"-y", "-v", "error", "-progress", "pipe:2",
		"-i", file,
		"-f", "rawvideo", "-pix_fmt", "rgba",
		"-s", fmt.Sprintf("%dx%d", info.width, info.height),
		"-r", strconv.FormatFloat(overlayFPS, 'f', 6, 64),
		"-i", "pipe:0",
		"-filter_complex", "[0:v][1:v]overlay=0:0:eof_action=repeat,format=yuv420p[v]",
		"-map", "[v]", "-map", "0:a?",
		"-c:v", *flagCodec, "-preset", *flagPreset,
	}
	if strings.Contains(*flagCodec, "nvenc") || strings.Contains(*flagCodec, "qsv") || strings.Contains(*flagCodec, "amf") {
		args = append(args, "-cq", strconv.Itoa(*flagCRF))
	} else {
		args = append(args, "-crf", strconv.Itoa(*flagCRF))
	}
	if strings.Contains(*flagCodec, "265") || strings.Contains(*flagCodec, "hevc") {
		args = append(args, "-tag:v", "hvc1")
	}
	args = append(args, "-c:a", "copy", "-movflags", "+faststart", part)

	cmd := exec.Command(ffmpeg, args...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	cancelMu.Lock()
	cancelFn = func() { cmd.Process.Kill() }
	cancelMu.Unlock()
	defer func() {
		cancelMu.Lock()
		cancelFn = nil
		cancelMu.Unlock()
	}()
	var tail bytes.Buffer
	progressDone := make(chan struct{})
	go func() {
		defer close(progressDone)
		sc := bufio.NewScanner(stderr)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		last := -1
		for sc.Scan() {
			line := sc.Text()
			if strings.HasPrefix(line, "out_time_us=") {
				us, _ := strconv.ParseFloat(strings.TrimPrefix(line, "out_time_us="), 64)
				pct := int(us / 1e6 / info.duration * 100)
				if pct > 100 {
					pct = 100
				}
				if pct != last {
					last = pct
					if uiProgress != nil {
						uiProgress(pct)
					} else {
						fmt.Printf("\r  %d%%", pct)
					}
				}
			} else if line != "" && !strings.Contains(line, "=") {
				tail.WriteString(line + "\n")
				if tail.Len() > 4096 {
					b := tail.Bytes()
					tail.Reset()
					tail.Write(b[len(b)-2048:])
				}
			}
		}
	}()

	hadHUD := false
	var lastSample *sample
	var lastOverlay []byte
	var hudCacheKey string
	var hudCache *hudData
	writeErr := error(nil)
	for i := 0; i < frames; i++ {
		us := uint64(float64(i) / overlayFPS * 1e6)
		s := sampleAt(samples, us)
		if s != lastSample || lastOverlay == nil || trickAnimating(s, us) {
			var hud *hudData
			if s != nil && len(s.hud) > 0 {
				key := string(s.hud)
				if key == hudCacheKey {
					hud = hudCache
				} else if decoded, err := decodeHud(s.hud); err == nil {
					hud, hudCache, hudCacheKey = decoded, decoded, key
					hadHUD = true
				}
			} else if hudCache != nil && s != nil {
				hud = hudCache // empty snapshot: keep last good HUD
			}
			lastOverlay = r.render(info.width, info.height, s, hud, us)
			lastSample = s
		}
		if _, err := stdin.Write(lastOverlay); err != nil {
			writeErr = err
			break
		}
	}
	stdin.Close()
	<-progressDone
	if uiProgress == nil {
		fmt.Print("\r      \r")
	}
	if err := cmd.Wait(); err != nil {
		os.Remove(part)
		msg := strings.TrimSpace(tail.String())
		if msg == "" && writeErr != nil {
			msg = writeErr.Error()
		}
		return fmt.Errorf("ffmpeg: %v %s", err, msg)
	}
	if !hadHUD {
		os.Remove(part)
		return fmt.Errorf("%s", msgNoHUD)
	}
	os.Remove(out)
	if err := os.Rename(part, out); err != nil {
		return err
	}
	return nil
}
