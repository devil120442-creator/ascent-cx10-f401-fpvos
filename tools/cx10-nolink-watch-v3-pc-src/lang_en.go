//go:build en

package main

const (
	msgTitle = " CX10 no-link / repeated-reboot watch (read-only) [English version]"
	msgIntro = ` How to use:
 1. Goggles on, USB data cable to PC; air unit powered as usual (battery, antennas fitted, near the goggles), reproducing the no-link / rebooting state.
 2. Double-click this tool; it watches for 3 minutes, reading goggles uptime/boot_id/kestrel pid/paired count/settings/link log every 5 s.
 3. Do not unplug or switch modes meanwhile; note whether the goggles reboot (logo again), the picture flickers, or it just stays Ready without linking.
 4. Send the log back and note: what you saw (goggles reboot / air unit reboot / simply no link), the exact power-off time, manual REC vs auto recording, and whether you had disarmed before power-off. Only log events newly seen after the watch starts are counted; older tail lines are not.
 The tool writes nothing to the goggles.`
	msgSummary               = "Verdict"
	msgDone                  = "Done, send this log back:"
	msgPressEnter            = "Press Enter to close..."
	msgVerdictNoSSH          = "SSH never came up: goggles not reaching the system, USB network down, or rebooting early in boot. Check backlight/beep/picture; use the no-beep probe to split power vs boot stage."
	msgVerdictReboot         = "Whole goggles rebooted %d time(s) (boot_id/uptime reset): check power (battery/cable/contact), heat, and whether PC screen or USB stream is on; turn both OFF and retest, still rebooting fall back to r88 to compare."
	msgVerdictKestrelRestart = "Goggles did not reboot but kestrel restarted %d time(s) (pid changed): runtime crash/watchdog; check the log tail and settings, compare on r88."
	msgVerdictSSHLoss        = "Neither goggles nor kestrel restarted, but SSH/USB dropped %d time(s): USB gadget/cable/PC side, separate from the radio link; try another cable/port."
	msgVerdictStableNoLink   = "Goggles stable, SSH fine (verdict by exclusion; radio was not directly measured as never linked): for no link check pairing (hold REC stock/Open8030 must match the air unit), air-unit power/antenna, video mode; re-pair both ends if needed."

	msgVerdictRecGrowingNoLink = "The same recording file is still growing but no new link-up event during the watch: data is being flushed to disk (not proof of new frames at that instant; write buffering also grows the file); compare air-unit power, power-off time and which unit is paired."
	msgVerdictRecOpenNoLink    = "Recording open, same file not growing, no new link-up event during the watch: matches the design - a quiet FC (arm unknown) stops nothing, so power-off without a disarm word leaves REC showing. This alone does not prove recording blocks linking; check the dvr log for armed-triggered vs manual REC."
	msgVerdictRecOpenLinkUp    = "A new link-up event fell inside a rec-open window: recording and relinking really did overlap this time, so no-link is more likely air-unit reboot timing / peer search than recording."
	msgVerdictRecSwitched      = "The newest recording file changed name meanwhile: a file switch alone is not growth and was judged separately; see the timeline for when the new file started."
	msgVerdictNewArmed         = "A new armed recording-trigger message appeared during the watch: that only confirms recording was triggered, not that it was a brownout false trigger; compare the power-off time and whether you had disarmed."
	msgTimeline                = "Event timeline (new events after watch start only; compare your noted power-off time):"
	msgEvSSHDown               = "SSH loss started"
	msgEvSSHBack               = "SSH recovered"
	msgEvBoot                  = "whole-goggles reboot boot %s -> %s"
	msgEvPid                   = "kestrel restart pid %s -> %s"
	msgEvRecOpen               = "recording opened (fd appeared)"
	msgEvRecClose              = "recording closed (fd gone)"
	msgEvRecSwitch             = "newest recording file switched to %s"
)
