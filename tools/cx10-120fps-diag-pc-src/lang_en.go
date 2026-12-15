//go:build en

package main

const (
	msgTitle    = " CX10 120fps stutter one-click diagnostic v2 (candidate, not hardware-confirmed, read-only)"
	msgIntro    = " Prerequisites: goggles on USB, r72+, linked at 120fps (864p120 or 1080p120); tool monitors 30s, watch the picture, do not switch resolution"
	msgWatchNow = "Monitoring: watch the 120fps picture for 30s (move the camera slowly so the scene moves)..."
	msgPressEnter = "Press Enter to close..."
	msgNoConnect  = "Cannot connect: check USB cable/power, Windows USB network driver, goggles powered on. Nothing was written."
	msgNotCX10    = "Refused: device model is not CX10/F401/Goggles L. Nothing was written."
	msgSummary    = "Verdict"
	msgDone       = "Done, send this log back:"
	msgNoPacing   = "Verdict: no cx10 pacing line in window. Maybe not r72, Refresh Sync not OFF (pacing stands down under LEAD/AUTO), or not 120fps 2:1. Set DISPLAY > Refresh Sync=OFF at 120fps and rerun."
	msgRFOrDecode = "Verdict: lost/stalled/damaged increasing; stutter leans link/decode frame loss, not pacing. Check SNR/MCS/channel, retest close-range strong signal."
	msgLateFlip   = "Verdict: pacing late high; frames flip too late. Leans camera/panel phase; next try Refresh Sync LEAD A/B (same conditions, sync only)."
	msgReplaced   = "Verdict: pacing replaced high; held frames replaced by newer ones. Leans decode/present falling behind or clock drift; next LEAD A/B plus 60fps baseline."
	msgPacingNotInOrder = "Verdict: held dropped but in-order seconds 0; in-order presentation not actually active. Send log back to check ratio/sync state."
	msgPacingOKSpacing  = "Verdict: pacing counters clean, no link loss; stutter leans frame spacing/phase (120->60 sampling rhythm). Next Refresh Sync LEAD A/B, then compare 60fps baseline."
)
