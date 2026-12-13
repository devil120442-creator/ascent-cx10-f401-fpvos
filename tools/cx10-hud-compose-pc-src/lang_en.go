//go:build en

package main

const (
	msgTitle             = "CX10 PC HUD Compose (FPV recording + telemetry -> video with HUD) [English version]"
	msgUsage             = "Usage: put the exe in the recordings folder and double-click (batch-processes the whole folder), or drag recording files/folders onto the exe.\nEach recording needs its .telemetry.jsonl sidecar next to it (created by the goggles; copy it along)."
	msgPressEnter        = "Press Enter to close..."
	msgScanning          = "Scanning for recordings..."
	msgFound             = "Found %d recording(s) with telemetry"
	msgNone              = "No composable recordings found: check that .mp4.telemetry.jsonl sits next to each .mp4 and it is not a _screen/_hud file."
	msgFFmpegDL          = "ffmpeg not found; downloading the Windows build (gyan.dev, ~119MB, one time only; progress every 2s, Cancel works)..."
	msgFFmpegProg        = "Downloading ffmpeg: %.1f / %.1f MB (%d%%, %.1f MB/s)"
	msgFFmpegProgUnknown = "Downloading ffmpeg: %.1f MB so far (%.1f MB/s)"
	msgFFmpegExtract     = "Extracting embedded ffmpeg (one time only)..."
	msgFFmpegEmbedFail   = "Embedded ffmpeg extraction failed (%v); trying download instead."
	msgFFmpegReady       = "ffmpeg ready; starting composition."
	msgFFmpegTimeout     = "download timed out or cancelled (aborts after 30s with no data)"
	msgFFmpegFail        = "ffmpeg download failed: install ffmpeg manually and add it to PATH, or put ffmpeg.exe next to this tool and run again. Download error: %v"
	msgComposing         = "[%d/%d] Composing %s (%dx%d %.3g fps, every frame) -> %s"
	msgSkipExists        = "[%d/%d] Skip %s: output exists (use -overwrite to redo)"
	msgDoneOne           = "  Done: %s"
	msgFailOne           = "  Failed: %v"
	msgSummary           = "Finished: %d done, %d skipped, %d failed. Originals untouched; outputs are *_hud.mp4."
	msgNoHUD             = "no usable HUD snapshots in telemetry"
)

const (
	uiHint       = "Drag recording files or folders into this window, or use the buttons below. Each recording needs its .telemetry.jsonl sidecar. Output is *_hud.mp4; originals are untouched."
	uiAddFiles   = "Add files..."
	uiAddFolder  = "Add folder..."
	uiRemove     = "Remove selected"
	uiClear      = "Clear"
	uiStart      = "Start"
	uiCancel     = "Cancel"
	uiBFOSD      = "Include Betaflight OSD (off on the goggles by default)"
	uiOverwrite  = "Overwrite existing *_hud.mp4"
	uiCodec      = "Encoder"
	uiReady      = "Ready"
	uiNoFiles    = "The list is empty: add recording files or a folder first."
	uiAdded      = "Added %d (list total %d)"
	uiNoneAdded  = "Nothing added: no recordings with .telemetry.jsonl found (_screen/_hud files are skipped)."
	uiWorking    = "Composing... %d/%d  %d%%"
	uiCancelled  = "Cancelled."
	uiOpenFilter = "Recordings (*.mp4)"
	uiScanning   = "Scanning for recordings..."
	uiWaitScan   = "Still scanning for recordings; wait for the scan to finish, then press Start."
	uiPickFolder = "Choose recordings folder"
)
