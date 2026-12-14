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
- Current build: lou-base **r58** (audio hardware-confirmed correct,
  clock confirmed in r56); r51 is confirmed at ~18 s boot, r46 links in ~10 s.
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

Downloads (r58, audio and clock hardware-confirmed; release page:
https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/releases/tag/lou-base-r58):

- [`cx10-install-lou-base-r58-en.exe`](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/lou-base-r58/cx10-install-lou-base-r58-en.exe)
  Windows one-click installer (English version, firmware embedded),
  SHA-256 `abe32b568896f917f1b9d6521f6fbe241df3cd5ab89759221658f98491f4dec1`
- [`cx10-install-lou-base-r58.exe`](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/lou-base-r58/cx10-install-lou-base-r58.exe)
  Windows one-click installer (Chinese version, firmware embedded),
  SHA-256 `7817894cd26e98271205d3813db17e03b79eb9a13cdd1344746b4cd108ad3364`
- [`fpvos-cx10-lou-base-r58.fwu`](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/lou-base-r58/fpvos-cx10-lou-base-r58.fwu)
  firmware image (21,621,894 bytes), SHA-256
  `75769b58b970d9c65edc3d5ff7346edaf316b7e5b0b01fc435ca889e99f99b47`

You can also build it yourself: pack with `lou-base/make-lou-base-r58.py`,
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

## Current state (r58)

Chinese menu, DVR auto-record/delay, HUD (GPS speed/altitude, ARMED,
goggles voltage, link mode + live power), fixed FPV full-resolution
recording, gallery HUD export (multi-select/select-all, replaces original),
numbered filenames, in-menu clock, goggles-global air-unit settings,
1 s peer rotation (~10 s link), ~18 s boot (r51), DVR audio recording
(stock air unit + STOCK, default off, r58 hardware-confirmed correct),
PCF8563 clock (r56 hardware-confirmed, keeps time while powered off).
Per-version notes in `docs/updates/`.

## Open8030 air-unit audio (hardware-confirmed correct, 2026-12-15)

The fpvOS air unit (Lite+) originally sent no audio; it is now integrated: microphone PCM capture -> software G.726LE 24 kbit/s encode -> stock fmt3 packets (port2 type 6, 512 samples/192 bytes/64 ms) -> goggles r58 in Open8030 mode decode into the DVR recording. Hardware-confirmed: recordings carry correct sound.

- Phase 0 probe: the air unit boots in USB serial flashing mode; the tool auto-switches to network mode (cmd58) and SSH-checks audio modules read-only.
- Phase 1 capture: AI ioctl shim records 10 s PCM/WAV to verify the microphone (RMS 242, peak 7758).
- Phase 2 send: patched kestrel-air, capture only when cmd43 enables it, default off; the deploy tool auto-switches network mode, checks board 472, backs up the original as `kestrel-air.orig-phase2`, trial-runs before atomic replace, and verifies after reboot.
- **softfp warning**: the air-unit binary must be softfp (`/lib/ld-musl-arm.so.1`, `-mfloat-abi=softfp`); a hard-float build has no loader on device and cannot exec, breaking the link (seen on v1/v2). v3 is softfp and trial-runs from `/tmp` before installing.
- Rollback: rollback v2 restores the original kestrel-air in one click (judged by on-device size/md5, immune to SSH truncation); worst case reflash the fpvOS image over USB serial.

Downloads (SHA-256 in the flashing guide):
[Deploy v3 English](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/air-audio/cx10-air-audio-deploy-v3-en.exe) (English version), [deploy v3 Chinese](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/air-audio/cx10-air-audio-deploy-v3.exe), [rollback v2 English](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/air-audio/cx10-air-audio-rollback-v2-en.exe) (English version), [rollback v2 Chinese](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/air-audio/cx10-air-audio-rollback-v2.exe), [probe v4 English](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/air-audio/cx10-air-audio-probe-v4-en.exe), [capture English](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/air-audio/cx10-air-audio-capture-en.exe).
Flow: Lite+ powered in fpvOS mode, flashing cable to PC, close the Flasher, double-click deploy v3 -> goggles r58 Open8030 confirm picture -> DVR Audio Record ON, record 30 s speaking, confirm sound. Bench-test first, do not fly it untested. Per-phase notes in `docs/updates/UPDATE-2026-12-15-air-audio-phase*.md`.

SHA-256: deploy-v3 `87feb44eb19215006458c1aee4034cfbd57f4e6685bae5f7092c94ad611bf4b2`、deploy-v3-en `88a530d8110fc5bab6d50955d03c00f996f7e0fe7005dbe5a60d95363ea467f3`、rollback-v2 `2faf479b02ed58e8f850559180aae3ace89d67cc791d05a983d1c3a1771c1a6e`、rollback-v2-en `5bcf873941d8af70dd758360b0cf87c842210fc39bd65cc111da9699c09269e6`、probe-v4 `8f5e633d8f6756e3bd90915fc371008a4e4f620814b8d8081503cabae388783e`、capture `7ab2f8aab76921550356dfac33a2b6e05a000c9b2efa5b1c01b95852669d187a`。
