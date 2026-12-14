//go:build en

package main

const (
	msgTitle       = " CX10 air unit one-click fpvOS flash (candidate, not hardware-verified) (English version)"
	msgIntro       = " Power the Lite+, fit antennas, connect the flashing cable, close Flasher, then double-click. Auto-detects stock 18.21.17/18.21.18 and flashes the matching image; do not unplug or cut power while flashing."
	msgPressEnter  = "Press Enter to close..."
	msgScan        = "Scanning for the air unit USB serial..."
	msgNoSerial    = "Air unit USB serial not found yet, still waiting... (check power, data cable, close Flasher)"
	msgFound       = "Candidate serial: "
	msgIdentity    = "Air unit identity: "
	msgAlready     = "This air unit already runs fpvOS; nothing written. For audio run cx10-air-audio-deploy-v3."
	msgVersion     = "Stock version detected: "
	msgImage       = "Using image: "
	msgEnterUpdate = "Rebooting into update mode..."
	msgWaitUpdate  = "Waiting for the update-mode serial to return..."
	msgUpdateOK    = "Update-mode identity verified."
	msgUpload      = "Uploading firmware"
	msgInstall     = "Air unit writing flash"
	msgWaitReboot  = "Waiting for the air unit to reboot and verify..."
	msgSuccess     = "Flash complete: the air unit reports fpvOS. Next: goggles Open8030 mode, pair/connect, then deploy audio v3."
	msgFail        = "Failed (flash not completed): "
	msgDone        = "Log file: "
	msgDryRun      = "dry-run: detect and version check only, nothing written."
)
