//go:build en

package main

const (
	msgTitle = " CX10 no-link / repeated-reboot watch (read-only) [English version]"
	msgIntro = ` How to use:
 1. Goggles on, USB data cable to PC; air unit powered as usual (battery, antennas fitted, near the goggles), reproducing the no-link / rebooting state.
 2. Double-click this tool; it watches for 3 minutes, reading goggles uptime/boot_id/kestrel pid/paired count/settings/link log every 5 s.
 3. Do not unplug or switch modes meanwhile; note whether the goggles reboot (logo again), the picture flickers, or it just stays Ready without linking.
 4. Send the log back and say what you saw (goggles reboot / air unit reboot / simply no link).
 The tool writes nothing to the goggles.`
	msgSummary              = "Verdict"
	msgDone                 = "Done, send this log back:"
	msgPressEnter           = "Press Enter to close..."
	msgVerdictNoSSH         = "SSH never came up: goggles not reaching the system, USB network down, or rebooting early in boot. Check backlight/beep/picture; use the no-beep probe to split power vs boot stage."
	msgVerdictReboot        = "Whole goggles rebooted %d time(s) (boot_id/uptime reset): check power (battery/cable/contact), heat, and whether PC screen or USB stream is on; turn both OFF and retest, still rebooting fall back to r88 to compare."
	msgVerdictKestrelRestart = "Goggles did not reboot but kestrel restarted %d time(s) (pid changed): runtime crash/watchdog; check the log tail and settings, compare on r88."
	msgVerdictSSHLoss       = "Neither goggles nor kestrel restarted, but SSH/USB dropped %d time(s): USB gadget/cable/PC side, separate from the radio link; try another cable/port."
	msgVerdictStableNoLink  = "Goggles stable, SSH fine, simply no link to the air unit: check pairing (hold REC stock/Open8030 must match the air unit), air-unit power/antenna, video mode; re-pair both ends if needed."

	msgVerdictRecGrowingNoLink = "Recording file still growing but no link-up in the log: frames are still arriving (the air unit is still sending, or another unit is linked), not empty recording after power-off; check air-unit power and which unit is paired."
	msgVerdictRecOpenNoLink    = "Recording open, file not growing, no link-up: matches the design - a quiet FC (arm unknown) stops nothing, so power-off without a disarm word leaves REC showing. This alone does not prove recording blocks linking; check the dvr log for armed-triggered vs manual REC."
	msgVerdictRecOpenLinkUp    = "Recording open and a link-up happened meanwhile: recording and relinking coexist, so no-link is more likely air-unit reboot timing / peer search than recording."
)
