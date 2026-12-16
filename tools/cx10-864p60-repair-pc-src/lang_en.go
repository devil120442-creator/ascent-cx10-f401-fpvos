//go:build en

package main

const (
	msgTitle         = " CX10 864p60 probe power-loss repair one-click tool (English version) (candidate, not hardware-confirmed)"
	msgIntro         = " Prerequisites: goggles powered on, USB to PC (air unit optional; on gives one extra verification). A probe interrupted by power loss leaves 1536x864@60 in receiver.conf; that mode is not in the menu mode table, so Video Mode shows blank. This tool only turns that residue back to 864p120 and touches nothing else"
	msgPressEnter    = "Press Enter to close..."
	msgNoConnect     = "Cannot connect: check USB cable/power, Windows USB network driver, goggles powered on. Nothing was written."
	msgNotCX10       = "Refused: device model is not CX10/F401/Goggles L. Nothing was written."
	msgConfEmpty     = "Refused: receiver.conf is missing, empty, or has no ch0 settings (possible power-loss corruption); not guessing a rebuild. Nothing was written, send the log back."
	msgUnknownMode   = "No probe residue (1536x864@60), but other stored modes outside the mode table exist (unknown above); this tool does not guess. Nothing was written, send the log back."
	msgAlreadyOK     = "Settings already fine: no 1536x864@60 residue in receiver.conf and every stored mode is in the mode table. Nothing was written; if Video Mode is still blank, send the log back (cause is not probe residue)."
	msgDryRunDone    = "dry-run done: probe residue found, nothing was written. A real run repairs it to 864p120."
	msgBackupFailed  = "Aborted: backup verification failed (cp failed, md5 mismatch, or truncated reply). receiver.conf was NOT changed and kestrel was not stopped; send the log back, do not rerun repeatedly."
	msgStopFailed    = "Aborted: kestrel would not stop (process still running); config not overwritten. receiver.conf was NOT changed (only the backup copy was written); send the log back."
	msgEditFailed    = "Edited config did not verify (residue not 120, or another unit changed); rolled back from backup and restarted kestrel. Send the log back, do not rerun repeatedly."
	msgStartFailed   = "Config repaired to 864p120 but kestrel did not appear after start; reboot the goggles and check the menu, do not fly, send the log back."
	msgFixedVerified = "Repair complete and verified: config back to 1536x864@120 and the post-restart log shows 864p120. Confirm the menu shows 864p120 with normal picture."
	msgFixedNoAir    = "Repair complete: config back to 1536x864@120 and kestrel running, but no air-unit 864p120 report during monitoring (normal if the air unit is off/unlinked). Power the air unit, link, and confirm the menu shows 864p120; if still blank, send the log back."
	msgFixUnverified = "Repair unverified (repair checks above name what failed). Do not fly, send the log back; backup is receiver.conf.pre-864repair on the goggles."
	msgDone          = "Done, send this log back:"
)
