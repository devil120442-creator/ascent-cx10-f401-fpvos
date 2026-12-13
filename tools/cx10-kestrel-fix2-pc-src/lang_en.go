//go:build en

package main

const (
	msgTitle       = " CX10 kestrel segfault fix v2 (mount SD + restore settings) [English version]"
	msgReadOnly    = " Mount SD, restore backup settings (seed defaults if none), restart kestrel; never formats or deletes"
	msgPressEnter  = "Press Enter to close..."
	msgNoConnect   = "Cannot connect: check USB cable/power and USB network driver"
	msgDone        = "Done, send back the log:"
	msgStepFail    = "Step failed, aborting:"
	msgWrongDevice = "Unexpected device model, aborting (nothing written):"
	msgSD          = "SD mount result:"
	msgRestored    = "Backup settings restored from:"
	msgNoBackup    = "No backup settings found (peer pairing must be redone)"
	msgSeeded      = "Seeded default settings:"
	msgOK          = "OK: kestrel stable (no signal 11, HUD alive)"
	msgStillCrash  = "FAIL: kestrel still crashing, send back the log"
)
