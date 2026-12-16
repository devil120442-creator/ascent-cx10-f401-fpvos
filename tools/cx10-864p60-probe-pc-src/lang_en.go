//go:build en

package main

const (
	msgTitle             = " CX10 864p60 probe v2 one-click tool (English version) (candidate, not hardware-confirmed)"
	msgIntro             = " Prerequisites: goggles on USB to PC, Open8030 both ends, linked at 864p120 with picture, bench only do not fly. Backs up receiver.conf, sets only the linked unit's ch0_fps 120->60, restarts the goggles runtime (~45s monitor), judges ack / air-reported mode / decoded frame rate"
	msgRestore           = " Auto-restore: whatever happens it restores the backup, restarts and verifies 864p120 is back; if restore is unverified, pick 864p120 in the menu or reboot the goggles, do not fly"
	msgPressEnter        = "Press Enter to close..."
	msgNoConnect         = "Cannot connect: check USB cable/power, Windows USB network driver, goggles powered on. Nothing was written."
	msgNotCX10           = "Refused: device model is not CX10/F401/Goggles L. Nothing was written."
	msgNot864p120        = "Refused: log does not show the linked unit at 1536x864@120; select 864p120 and link with picture first. Nothing was written."
	msgNotLinked         = "Refused: no recent link stats in log; link with picture first. Nothing was written."
	msgConfMismatch      = "Refused: receiver.conf ch0 for the linked unit is not 1536x864@120, disagreeing with the log; not guessing. Nothing was written."
	msgDryRunDone        = "dry-run done: preflight passed, nothing was written."
	msgEditFailed        = "Edited config did not verify as 1536x864@60; restore flow ran (see restore checks below). Send the log back, do not rerun repeatedly."
	msgRestoreUnverified = "Restore unverified (failed= above names the check: md5 / conf readback / fresh post-restart 864p120 report). Pick 864p120 in the menu or reboot the goggles and confirm picture, do not fly, send the log back."
	msgBackupFailed      = "Aborted: backup verification failed (cp failed, md5 mismatch, or truncated reply). receiver.conf was NOT changed and kestrel was not stopped; send the log back, do not rerun repeatedly."
	msgStopFailed        = "Probe aborted: kestrel would not stop (process still running); config not edited, restore flow ran. Send the log back and confirm 864p120 picture before flying."
	msgStartFailed       = "Kestrel process did not appear after start; the checks below decide whether restore is verified. Pick 864p120 in the menu or reboot the goggles and confirm picture, do not fly, send the log back."
	msgSummary           = "Verdict"
	msgDone              = "Done, send this log back:"
	msgAccepted60        = "Success: air unit directly accepts 864p60 (reports 1536x864@60 and decodes ~60fps). Next step is goggles mode table + capability gate; this tool now restores 864p120 and verifies it (see restore checks below)"
	msgAckOnly           = "Ack/report 60 only, decoded rate not proven ~60: not direct acceptance yet, send log back"
	msgRejected          = "Rejected: SET_CHN_RES not acknowledged. Current air unit does not directly accept 864p60; kestrel-air change needed (frame drop or true 60)"
	msgStay120           = "Still at 864p120: command sent but air unit stayed at 120; kestrel-air change needed"
	msgOtherMode         = "Air unit switched to another mode: "
	msgInconclusive      = "Inconclusive: not enough evidence (ack/report/rate); send log back, do not rerun repeatedly"
	msgNoSetChn          = "No SET_CHN_RES 1536x864@60 seen: runtime did not send it or log truncated; send log back, do not rerun repeatedly"
)
