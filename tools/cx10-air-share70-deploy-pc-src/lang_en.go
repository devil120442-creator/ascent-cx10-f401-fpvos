//go:build en

package main

const (
	msgTitle         = " CX10 air-unit bitrate-share 70% test deploy (English version, candidate, not hardware-verified)"
	msgReadOnly      = " Connect the air unit via USB and double-click; auto network-mode switch, SSH backup of stock kestrel-air, deploy audio build and reboot. Backup kept for rollback."
	msgPressEnter    = "Press Enter to close..."
	msgTarget        = "Target"
	msgAttempt       = "Attempt"
	msgRemain        = "remaining"
	msgCheckNet      = "Checking local interfaces (looking for 192.168.2.x USB gadget NIC):"
	msgNoIface       = "(no active IPv4 interfaces)"
	msgGadgetFound   = "Found a 192.168.2.x interface: USB gadget NIC detected."
	msgGadgetMissing = "No 192.168.2.x interface yet: Lite/Lite+ boots as USB serial (flasher mode), not network mode; switch first (see hints)."
	msgDialing       = "Dialing"
	msgDialFail      = "TCP connect failed:"
	msgTCPOK         = "TCP open, SSH login..."
	msgSSHFail       = "SSH login failed:"
	msgSSHOK         = "SSH login OK."
	msgRetryWait     = "Retrying in 3s... (plug in / power on now if needed)"
	msgErrRefused    = "connection refused (device online but SSH not up: still booting, or not fpvOS mode)"
	msgErrTimeout    = "timeout, no response (device off, USB not enumerated, or wrong IP)"
	msgErrNoRoute    = "no route (PC has no 192.168.2.x NIC: USB gadget not detected)"
	msgNoConnect     = "Cannot connect to the air unit."
	msgHints         = "Check: air unit powered in fpvOS mode, flashing data cable connected, and no Flasher/serial tool holding the COM port. This tool auto-finds USB serial, verifies the air unit, and sends the network-mode command; if the log shows an identity mismatch or refusal, send it back."
	msgDone          = "Done, send this log back:"
	msgSummary       = "Summary"
)

const (
	msgAutoScan       = "Auto-detecting air-unit USB serial..."
	msgAutoNoSerial   = "No air-unit USB serial yet (VID/PID mismatch or not enumerated); waiting..."
	msgAutoFound      = "Candidate serial found: "
	msgAutoIdentity   = "Air unit identity confirmed: "
	msgAutoSend58     = "Sending live network-mode command cmd58..."
	msgAutoSend59     = "cmd58 unconfirmed; sending Flasher network-mode command cmd59 (writes flag and reboots)..."
	msgAutoSwitchOK   = "Network-mode command accepted; serial will disappear."
	msgAutoSwitchWait = "Waiting for the 192.168.2.x interface and SSH..."
	msgAutoSwitchFail = "Auto-switch not completed: "
)

const (
	msgUpload       = "Uploading audio kestrel-air to the air unit..."
	msgBackupWarn   = "WARNING: deployed binary size+md5 confirmed matching, but backup size could not be read (blank/truncated SSH output, or backup missing); treating deploy as successful and rebooting. Verify the backup exists before rollback."
	msgRecord       = "Recording %ds: speak/tap near the air unit!\n"
	msgVerdictOK    = "Verdict: clear audio signal; mic capture works. Play the wav to confirm and send log+wav back."
	msgVerdictQuiet = "Verdict: signal too weak/silent. Send the log back for ioctl/frame analysis."
)
