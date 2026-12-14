# Flashing fpvOS on the CX10

[中文版](FLASHING.md) | English

> ⚠️ Unofficial port. Flashing risks bricking the goggles and voiding the
> warranty. Read this whole page first.
> This repo does not contain lou's binary `.fwu`, executables, or stock
> firmware (GPL/licensing). Without lou's .fwu you cannot complete a
> lou-base install; see "Getting the firmware".

## Supported device

- CADDX Ascent HD Goggles CX10, F401 V2.0 mainboard (board_id 401, AR9311)
- Not the Ascent VRX Pro, not the Walksnail Avatar Goggles L
- Stock firmware baseline: `Ascent_L_Gnd_18_21_17`
- Current build: lou-base **r53** (clock-fix candidate, not yet
  hardware-confirmed); r51 is confirmed at ~18 s boot, r46 links in ~10 s.
  Fallback: r23.

![CX10 F401 V2.0 mainboard and USB daughterboard](images/cx10-f401-mainboard-usb.jpg)

## Prerequisites

1. Windows PC (installers are Windows x64 executables; source in `tools/`)
2. Stable external power for the goggles; never cut power or unplug mid-flash
3. microSD card (recording and settings)
4. Tools to open the goggles: the USB port sits on an internal USB
   daughterboard (USB-C); you must open the goggles to reach it. A modified
   Lite+ upgrade cable (one pin removed) can bring USB out. Opening and
   soldering are at your own risk; a short can kill the board.
5. Disconnect other Ascent devices so you cannot flash the wrong target

## Getting the firmware and tools

lou-base = lou's kernel+rootfs (binary, not in this repo) + this repo's DTB
and packing scripts (`lou-base/make-lou-base-rXX.py`).

- Get lou's (carabidulebabat) CX10 `.fwu` from him, or wait for an official
  fpvOS CX10 target (lou's PR is submitted, awaiting gee_h's merge).
- With the .fwu, pack it with `lou-base/make-lou-base-r53.py`, then build
  the one-click installer from `tools/cx10-install-lou-base-pc-src/`
  (needs Go; Chinese and English builds, English marked `-en`).
- The installer embeds firmware and backend and runs preflight checks
  before writing: board_id 401, header CRC, payload SHA-256, GPT/bank,
  bad blocks, plus post-write compare. Any failed check aborts the write.

## Flashing steps

1. Power the goggles from a stable supply; connect USB to the PC.
2. Double-click the installer (no YES/y prompt; it starts immediately, so
   confirm the target first).
3. Wait for the write and automatic reboot; the tool records the UART boot
   log into a single log file.
4. After the backlight comes on, wait 10–20 s before judging the picture.
5. Verify: menu works, keys respond, video links with the air unit.
   - fpvOS air unit needs Open8030 mode; stock air unit needs STOCK mode.
   - Long-press REC for 3 s to toggle STOCK/Open8030 (auto-reboots).
   - ~10 s link time and ~18 s boot-to-keys are normal.
6. Bench-test first, then fly close and low before trusting it.

## Returning to stock

- Source: `tools/cx10-restore-stock-pc-src/`; writes back only the stock
  kernel+dtb (18.21.17), leaving the stock rootfs (userapp0) untouched.
- Not yet hardware-verified; use stable power, do not interrupt.
  Re-pairing may be needed; confirm integrity with an official SD update.
  If anything looks wrong, keep the log and do not flash repeatedly.

## Risks and notes

- Kernel/dtb are single-slot; there is no "switch bank back to stock".
- Stock updates are RSA-2048 signed; fpvOS cannot go through the stock
  updater. Do not feed non-stock images to it.
- Do not force-flash lou's original modified flasher (return-to-stock is
  broken there).
- SSH truncation over USB is a known quirk; the tools validate completeness
  and re-read.
- Flight safety: bench-test beta firmware and fly line-of-sight until you
  trust it.

## Current state (r53)

Chinese menu, DVR auto-record/delay, HUD (GPS speed/altitude, ARMED,
goggles voltage, link mode + live power), fixed FPV full-resolution
recording, gallery HUD export (multi-select/select-all, replaces original),
numbered filenames, in-menu clock, goggles-global air-unit settings,
1 s peer rotation (~10 s link), ~18 s boot (r51), audio-recording candidate
(r42, stock air unit + STOCK, default off), clock-fix candidate (r53).
Per-version notes in `docs/updates/`.
