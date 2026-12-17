//go:build en

package main

const (
	msgTitle      = " CX10 USB Live Stream One-Click v5 with audio (r83, VLC 300 ms cache audio fix)"
	msgIntro      = " Requires r83 for audio, goggles on USB data cable, SYSTEM > USB Live ON (default OFF), air unit linked with picture. Checks 192.168.3.1:8080 and opens the correct URL in ffplay/VLC. Writes nothing to the goggles"
	msgChecking   = "Checking goggles stream server"
	msgWaiting    = "Not reachable yet, waiting (check USB cable, USB Live ON)"
	msgServerOK   = "Stream server OK"
	msgNoServer   = "Cannot reach 192.168.3.1:8080: check goggles powered, USB data cable, SYSTEM > USB Live ON, PC has 192.168.3.x; otherwise run cx10-usb-stream-diag-en.exe and send the log"
	msgNoPlayer   = "ffplay/VLC not found: install VLC (videolan.org) first"
	msgLaunching  = "Launching player"
	msgLaunched   = "Player launched, picture should appear. If black: confirm air unit linked with picture, close other players/tabs (single viewer), retry"
	msgPlayerDied = "Player exited quickly: likely no keyframe (air unit not linked) or viewer slot taken. Close other players, confirm picture in goggles, retry; otherwise run the diag tool"
	msgDryRun     = "dry-run: check only, not launching player"
	msgPressEnter = "Press Enter to close..."
	msgLogSaved   = "log: "
)
