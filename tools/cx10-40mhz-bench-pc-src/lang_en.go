//go:build en

package main

const (
	msgTitle       = " CX10 40MHz bench one-click tool (candidate, not hardware-confirmed)"
	msgIntro       = " Prerequisites: r64 pairing confirmed first; Open8030 both ends; Max Bandwidth=40 (not AUTO); Max Bitrate manual 25-40; FIXED legal channel, low power, close-range bench, do not fly"
	msgRevert      = " Auto-revert: ~0.7s blank during switch is normal; no new picture in 3s and runtime reverts to the old gear (initial record gear 2=5MHz, not necessarily 20MHz); wait for it to climb back to 20 before judging, reboot goggles if needed; not saved across reboot"
	msgPressEnter  = "Press Enter to close..."
	msgNoConnect   = "Cannot connect: check USB cable/power, Windows USB network driver, goggles powered on. Nothing was written."
	msgNotCX10     = "Refused: device model is not CX10/F401/Goggles L. Nothing was written."
	msgNotLinked   = "Refused: no recent link stats (bw/link/video) in log; link both ends in Open8030 with picture first. Nothing was written."
	msgSummary     = "Verdict"
	msgDone        = "Done, send this log back:"
	msgSuccess     = "Success: 40MHz kept and link/video above 26Mbps (record 60s without drop before calling it stable; full 40Mbps may not be reachable)"
	msgKeptLow     = "Widening kept but bitrate not above 26Mbps: check Max Bitrate manual 25-40, MCS/SNR, scene bitrate demand"
	msgReverted    = "Auto-reverted: no new picture in 3s. Air unit may not follow (stock air has no 40 path), or PA/channel issue; wait for climb back to 20MHz, do not flight-test"
	msgNoGearLine  = "No bandwidth gear line seen: bw.req may not have been handled or log truncated; send log back, do not rerun repeatedly"
	msgStay20      = "Still at 20MHz: blocked by air unit/config, or Max Bandwidth set to AUTO"
)
