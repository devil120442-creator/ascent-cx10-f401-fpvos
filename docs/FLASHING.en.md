# Flashing fpvOS on the CX10

[中文版](FLASHING.md) | English

> ⚠️ Unofficial port. Flashing risks bricking the goggles and voiding the
> warranty. Read this whole page first.
> The `.fwu` and one-click installers are published (see "Getting the
> firmware and tools") with lou's permission. Stock firmware is not
> included in this repo.

## Supported device

- CADDX Ascent HD Goggles CX10, F401 V2.0 mainboard (board_id 401, AR9311)
- Not the Ascent VRX Pro, not the Walksnail Avatar Goggles L
- Stock firmware baseline: `Ascent_L_Gnd_18_21_17`
- Current build: lou-base **r55** (PCF8563 clock candidate, not yet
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

lou-base = lou's kernel+rootfs + this repo's DTB and packing scripts
(`lou-base/make-lou-base-rXX.py`).

**Credit: the kernel/rootfs are by carabidulebabat (lou / egrlfpv) — his
CX10 Goggles L target made this port possible. Published with lou's
permission (Discord, 2026-12-15: "Yes no issue feel free to use the fw").
Thank you, lou!**

Lou's project links:

- Lou on GitHub: [carabidulebabat](https://github.com/carabidulebabat) (lou / egrlfpv)
- Lou's fpvOS fork: [carabidulebabat/fpvOS](https://github.com/carabidulebabat/fpvOS)
- CX10 Goggles L target branch: [carabidulebabat-goggle-L-target](https://github.com/carabidulebabat/fpvOS/tree/carabidulebabat-goggle-L-target)
- Lou's upstream PR: [gehee/fpvOS#55 "goggles L defconfig"](https://github.com/gehee/fpvOS/pull/55) (awaiting gee_h's merge)
- fpvOS upstream: [gehee/fpvOS](https://github.com/gehee/fpvOS) (gee_h)

Downloads (r55, candidate, not yet hardware-confirmed; release page:
https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/releases/tag/lou-base-r55):

- [`cx10-install-lou-base-r55-en.exe`](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/lou-base-r55/cx10-install-lou-base-r55-en.exe)
  Windows one-click installer (English version, firmware embedded),
  SHA-256 `3c1cf4903a1c6c09b57e69a309e79ca487cbf92090e84bbc41599a9f7cf913ae`
- [`cx10-install-lou-base-r55.exe`](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/lou-base-r55/cx10-install-lou-base-r55.exe)
  Windows one-click installer (Chinese version, firmware embedded),
  SHA-256 `68d798a6962a013af19d6cefe7a8b052061c04e5414d11b0005e0d5bfb158f65`
- [`fpvos-cx10-lou-base-r55.fwu`](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/lou-base-r55/fpvos-cx10-lou-base-r55.fwu)
  firmware image (21,618,825 bytes), SHA-256
  `43271667bc8ade092ca5e0ce0e6a95282471f59dc6fe5add89304f0f41c420bb`

You can also build it yourself: pack with `lou-base/make-lou-base-r55.py`,
then build the one-click installer from
`tools/cx10-install-lou-base-pc-src/` (needs Go; Chinese and English
builds, English marked `-en`). The official fpvOS CX10 target (lou's PR)
is still awaiting gee_h's merge.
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

## Current state (r55)

Chinese menu, DVR auto-record/delay, HUD (GPS speed/altitude, ARMED,
goggles voltage, link mode + live power), fixed FPV full-resolution
recording, gallery HUD export (multi-select/select-all, replaces original),
numbered filenames, in-menu clock, goggles-global air-unit settings,
1 s peer rotation (~10 s link), ~18 s boot (r51), audio-recording candidate
(r42, stock air unit + STOCK, default off), PCF8563 clock candidate
(r55, not yet hardware-confirmed).
Per-version notes in `docs/updates/`.
