//go:build en

package main

const (
	msgTitle = " CX10 no-beep no-boot one-click probe (candidate, not hardware-confirmed, read-only)"
	msgIntro = ` How to use:
 1. Goggles powered off. USB cable to PC (power/network); if you have an FT232RL, connect UART too (1152000, COM auto-detected, COM23 preferred) - it also runs without UART, just coarser triage.
 2. Press Enter to start watching, then power the goggles on immediately.
 3. The tool watches 45 s: when UART output and USB-network SSH (192.168.3.1:22) appear.
 4. After each cycle, power off and press Enter for the next; repeat until a no-boot is caught. Type q + Enter to finish.
 5. On a no-boot cycle the tool asks about beep/LED/backlight - type one honest line.
 Everything goes into a single log; send it back for triage. Nothing is written to the goggles.`
	msgCycleStart  = "Cycle %d: press Enter to start watching, then power on immediately (q to finish)..."
	msgWatching    = "Watching (45 s)... power on now"
	msgUARTOn      = "UART: %s (1152000)"
	msgUARTOff     = "UART: no COM port available (%v), this cycle watches SSH only"
	msgFirstUART   = "  [%.1fs] first UART output"
	msgFirstTCP    = "  [%.1fs] SSH port reachable"
	msgBootOK      = "Cycle %d result: booted (SSH at %.1fs)"
	msgBootFail    = "Cycle %d result: NO BOOT (SSH not up within 45 s)"
	msgAskSymptoms = "This cycle: beep / LED / backlight / picture? Type one line + Enter (or just Enter):"
	msgSummary     = "Summary"
	msgDone        = "Done - send this log back for triage:"
	msgPressEnter  = "Press Enter to close..."
	msgVerdictNone = "Verdict: no UART output at all and no SSH - power never reached the SoC/U-Boot (supply, battery contact, power switch, PMIC), or the UART wiring is wrong. Confirm UART outputs on a good cycle before blaming power."
	msgVerdictUBoot = "Verdict: UART stops in U-Boot - it never loaded/jumped to the kernel (NAND read, environment, supply droop during load). See where the last lines stop."
	msgVerdictKernel = "Verdict: kernel started but never reached init/SSH - stuck in kernel or init (driver probe, rootfs, persist mount). See last lines and any panic/error."
	msgVerdictInit  = "Verdict: reached init/login but SSH never came up - the system booted, stuck at network/USB gadget/services. It may actually be on, just no picture and no beep."
	msgVerdictOK    = "Verdict: normal boot this cycle."
	msgVerdictOKNoUART = "Verdict: normal boot (no UART output - check UART wiring/baud; if good cycles have no UART, a no-boot cycle's silence proves nothing about power)."
)
