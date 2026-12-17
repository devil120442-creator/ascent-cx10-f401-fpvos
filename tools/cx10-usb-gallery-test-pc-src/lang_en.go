//go:build en

package main

const (
	msgTitle = " CX10 USB gallery auto test (read-only) [English version]"
	msgIntro = ` How to use:
 1. Goggles on, USB data cable to PC; first switch SYSTEM > USB gallery OFF (USB network back).
 2. Double-click this tool: it lists Windows 1d6b USB devices, then reads the goggles gallery log and gadget state over SSH.
 3. It then watches for 90 s: switch SYSTEM > USB gallery ON during that time (if already ON, OFF then ON; if nothing appears, replug the cable once).
 4. It judges automatically and saves one log beside this program; send that log back. The tool writes nothing to the goggles.`
	msgPhasePnP    = "== Windows USB devices (VID_1D6B)"
	msgPhaseSSH    = "== Goggles SSH state (reachable only with USB gallery OFF)"
	msgSSHFail     = "SSH unreachable (USB network is down while gallery is ON, or goggles off/cable out): %v"
	msgPhaseSSH2   = "== Goggles SSH state after watch (FAIL_STEP names the failing step if ON fell back to OFF) [English version]"
	msgWatch       = "== Watching 90 s: switch SYSTEM > USB gallery ON now (OFF then ON if already ON; replug once if nothing appears)"
	msgWatchFound  = "MTP device appeared (PID_0105) after %s"
	msgWatchNone   = "No PID_0105 device within 90 s"
	msgVerdict     = "Verdict"
	msgDone        = "Done, send this log back:"
	msgPressEnter  = "Press Enter to close..."
	msgVerdictOK   = "MTP device enumerated (1d6b:0105): check Explorer > This PC for Ascent Goggles Gallery, copy an MP4 and play it, delete must be refused; then switch OFF and confirm the USB network returns."
	msgVerdictOnlyNet = "Only the USB network device (1d6b:0104), no MTP (0105): the switch failed and rolled back (menu falls back to OFF); see FAIL_STEP and FAIL lines above; retest on r93. [English version]"
	msgVerdictNone = "Windows sees no 1d6b device at all: the gadget is not bound or did not re-enumerate. Switch OFF and check the network returns; retest on r93 with this log. [English version]"
	msgVerdictUnknown = "A 1d6b device with an unexpected PID/state: send this log plus a Device Manager screenshot."
)
