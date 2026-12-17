//go:build en

package main

const (
	msgTitle       = " CX10 PC Screen Stream v1 (r89) [English version]"
	msgIntro       = " Needs: goggles r89, USB data cable to PC, SYSTEM > PC screen ON (default OFF). Captures the PC desktop, encodes H.265 and pushes it to the goggles, replacing the FPV picture; press Enter to stop and the goggles return to FPV."
	msgExtract     = "Extracting embedded ffmpeg (one time only)..."
	msgWaiting     = "Waiting for goggles 192.168.3.1:8081 (check USB cable, PC screen ON)..."
	msgConnected   = "Connected, streaming. The PC picture should appear in the goggles within about a second."
	msgNoGoggles   = "Cannot reach the goggles: check r89, USB data cable, SYSTEM > PC screen ON, PC got 192.168.3.x, then rerun and send the log back"
	msgEncoderQSV  = "Encoder: hevc_qsv (hardware)"
	msgEncoderX265 = "Encoder: libx265 ultrafast (software, hevc_qsv unavailable)"
	msgStopped     = "Stopped; the goggles should be back on the FPV picture."
	msgFFmpegDied  = "ffmpeg exited, stream stopped. Send the log back."
	msgDryRun      = "dry-run: print parameters only, no connection"
	msgPressEnter  = "Streaming. Press Enter to stop..."
	msgLogSaved    = "log: "
)
