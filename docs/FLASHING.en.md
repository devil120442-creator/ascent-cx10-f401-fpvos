# Flashing fpvOS on the CX10

[中文版](FLASHING.md) | English

> ⚠️ Unofficial port. Flashing risks bricking the goggles and voiding the
> warranty. Read this whole page first.
> The `.fwu` and one-click installers are published (see "Getting the
> firmware and tools") with lou's permission. Stock firmware is not
> included in this repo.
> **Prerequisite: the goggles installer uses SSH (192.168.3.1) and
> only works on goggles already running fpvOS. Stock goggles
> (USB 192.168.3.102, no SSH) cannot connect, and the stock
> first-install bootstrap is not public** (upstream #63 is
> build-only with NAND writes refused; see
> [BUILDING.en.md](BUILDING.en.md)). To build r118 yourself see
> [BUILDING.en.md](BUILDING.en.md).

## Contents

- [Quick start](#quick-start)
- [Supported device](#supported-device)
- [Prerequisites](#prerequisites)
- [Getting the firmware and tools](#getting-the-firmware-and-tools)
- [Flashing steps](#flashing-steps)
- [Returning to stock](#returning-to-stock)
- [Risks and notes](#risks-and-notes)
- [Current state (r58)](#current-state-r58)
- [Open8030 air-unit audio](#open8030-air-unit-audio-hardware-confirmed-correct-2026-12-15)
- [Air unit: stock to fpvOS](#air-unit-ascent-lite--lite-stock-to-fpvos)
- [FAQ](#faq)

## Quick start

> [!IMPORTANT]
> Order: **goggles r58 first → air unit fpvOS second → audio deploy
> last**, bench-verifying each step. Do not do all three then test.

1. Confirm the goggles are a CX10 (F401 V2.0, board_id 401); prepare a
   Windows PC, stable power and a microSD card.
2. Download the r58 English installer below, open the goggles, connect
   the internal USB, and double-click (no prompt; it starts at once).
3. Wait 10–20 s after the backlight, verify menu/keys/picture;
   long-press REC for 3 s to toggle STOCK / Open8030.
4. For Open8030 on the air unit, make the downgrade image in the
   "Air unit" section and flash it with the official Flasher.
5. Audio: double-click audio deploy v3, then DVR Audio Record ON and
   record 30 s to confirm sound.
6. Bench-test first, then fly close and low.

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

Downloads (r58, audio and clock hardware-confirmed;
[release page](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/releases/tag/lou-base-r58)):

| File | Description | SHA-256 |
|---|---|---|
| [`cx10-install-lou-base-r58-en.exe`](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/lou-base-r58/cx10-install-lou-base-r58-en.exe) | Windows one-click installer (English version, firmware embedded) | `abe32b568896f917f1b9d6521f6fbe241df3cd5ab89759221658f98491f4dec1` |
| [`cx10-install-lou-base-r58.exe`](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/lou-base-r58/cx10-install-lou-base-r58.exe) | Windows one-click installer (Chinese version, firmware embedded) | `7817894cd26e98271205d3813db17e03b79eb9a13cdd1344746b4cd108ad3364` |
| [`fpvos-cx10-lou-base-r58.fwu`](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/lou-base-r58/fpvos-cx10-lou-base-r58.fwu) | Firmware image (21,621,894 bytes) | `75769b58b970d9c65edc3d5ff7346edaf316b7e5b0b01fc435ca889e99f99b47` |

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

| Item | State |
|---|---|
| Chinese menu | ✅ |
| DVR | Arm auto-record/delay, fixed FPV full-resolution recording, numbered filenames |
| HUD | GPS speed/altitude, ARMED, goggles voltage, link mode + live power |
| Gallery | HUD export (multi-select/select-all, replaces original) |
| Link / boot | ~10 s / ~18 s (r46 / r51) |
| DVR audio | Stock air unit + STOCK, default off, r58 hardware-confirmed correct |
| Clock | PCF8563, r56 confirmed keeps time powered off; in-menu setting |
| Air-unit settings | Goggles-global, auto-applied on link |

Per-version notes in `docs/updates/`.

## Open8030 air-unit audio (hardware-confirmed correct, 2026-12-15)

The fpvOS air unit (Lite+) originally sent no audio; it is now integrated: microphone PCM capture -> software G.726LE 24 kbit/s encode -> stock fmt3 packets (port2 type 6, 512 samples/192 bytes/64 ms) -> goggles r58 in Open8030 mode decode into the DVR recording. Hardware-confirmed: recordings carry correct sound.

- **Support**: Lite+ has a microphone and supports audio; Lite has no microphone and does not. Audio is independent of resolution — FPV recordings at every resolution/frame rate carry an audio track, in both STOCK and Open8030 modes.
- Phase 0 probe: the air unit boots in USB serial flashing mode; the tool auto-switches to network mode (cmd58) and SSH-checks audio modules read-only.
- Phase 1 capture: AI ioctl shim records 10 s PCM/WAV to verify the microphone (RMS 242, peak 7758).
- Phase 2 send: patched kestrel-air, capture only when cmd43 enables it, default off; the deploy tool auto-switches network mode, checks board 472, backs up the original as `kestrel-air.orig-phase2`, trial-runs before atomic replace, and verifies after reboot.
- **softfp warning**: the air-unit binary must be softfp (`/lib/ld-musl-arm.so.1`, `-mfloat-abi=softfp`); a hard-float build has no loader on device and cannot exec, breaking the link (seen on v1/v2). v3 is softfp and trial-runs from `/tmp` before installing.
- Rollback: rollback v2 restores the original kestrel-air in one click (judged by on-device size/md5, immune to SSH truncation); worst case reflash the fpvOS image over USB serial.

Downloads:

| Tool | English version | Chinese version | SHA-256 (English / Chinese) |
|---|---|---|---|
| Audio deploy v3 | [Download](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/air-audio/cx10-air-audio-deploy-v3-en.exe) | [下載](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/air-audio/cx10-air-audio-deploy-v3.exe) | `88a530d8110fc5bab6d50955d03c00f996f7e0fe7005dbe5a60d95363ea467f3` / `87feb44eb19215006458c1aee4034cfbd57f4e6685bae5f7092c94ad611bf4b2` |
| Rollback v2 | [Download](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/air-audio/cx10-air-audio-rollback-v2-en.exe) | [下載](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/air-audio/cx10-air-audio-rollback-v2.exe) | `5bcf873941d8af70dd758360b0cf87c842210fc39bd65cc111da9699c09269e6` / `2faf479b02ed58e8f850559180aae3ace89d67cc791d05a983d1c3a1771c1a6e` |
| Probe v4 | [Download](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/air-audio/cx10-air-audio-probe-v4-en.exe) | — | `8f5e633d8f6756e3bd90915fc371008a4e4f620814b8d8081503cabae388783e` |
| Capture | [Download](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/air-audio/cx10-air-audio-capture-en.exe) | — | `7ab2f8aab76921550356dfac33a2b6e05a000c9b2efa5b1c01b95852669d187a` |

Flow: Lite+ powered in fpvOS mode, flashing cable to PC, close the Flasher, double-click deploy v3 -> goggles r58 Open8030 confirm picture -> DVR Audio Record ON, record 30 s speaking, confirm sound. Bench-test first, do not fly it untested. Per-phase notes in `docs/updates/UPDATE-2026-12-15-air-audio-phase*.md`.

## Air unit (Ascent Lite / Lite+): stock to fpvOS

Goggles r58 works with a stock air unit (STOCK mode, with audio
recording) or an fpvOS air unit (Open8030 mode, with the audio
deploy). For the full Open8030 feature set, flash the air unit too.

### Order and checkpoints (recommended)

1. **Goggles r58 first** (steps above). Verify: menu/keys work, stock
   air unit gives picture in STOCK mode. The system is usable at this
   point, so every later step has a fallback.
2. **Air unit fpvOS second** (below). Verify: switch the goggles to
   Open8030 (hold REC 3 s), picture links in ~10 s.
3. **Air-unit audio deploy last** (deploy v3, audio section above).
   Verify: DVR Audio Record ON, record 30 s speaking, SD file sound
   is correct.
Bench-verify each step before the next; do not do all three then test.

### Making the downgrade image (stock 18.21.17 / 18.21.18)

The fpvOS air image is based on version 18.21.10
(`Ascent_H_Sky_18_21_10.img`, from
[gehee/fpvOS releases](https://github.com/gehee/fpvOS/releases/latest);
the file name may carry a `fpvOS-<version>-` prefix). If the stock
air unit runs 18.21.17 or shipped with 18.21.18, the stock updater
rejects it as a downgrade (status -6,
[gehee/fpvOS#32](https://github.com/gehee/fpvOS/issues/32)).
Hardware-verified workaround: change only the ASW header version
byte; payload/CRC/signature untouched; rename the file to match the
unit's current stock version.

| Unit's current stock version | Byte at offset 0x10 | Change to | Flash file name (do not rename) |
|---|---|---|---|
| 18.21.17 | `0x0a` | `0x11` | `Ascent_H_Sky_18_21_17.img` |
| 18.21.18 | `0x0a` | `0x12` | `Ascent_H_Sky_18_21_18.img` |

How to make it (either way):

- **Python** (recommended, self-verifying):

  ```python
  import hashlib, sys
  src, ver = sys.argv[1], int(sys.argv[2])   # ver = 17 or 18
  data = bytearray(open(src, 'rb').read())
  assert data[0x10] == 0x0a, hex(data[0x10])  # stop if not 0x0a; do not force it
  data[0x10] = ver
  out = f'Ascent_H_Sky_18_21_{ver}.img'
  open(out, 'wb').write(data)
  print(out, len(data), hashlib.sha256(data).hexdigest())
  ```

  Usage: `python make.py Ascent_H_Sky_18_21_10.img 17` (or `18`).
- **Hex editor**: open the image, go to offset `0x10`, change `0A`
  to `11` (for 17) or `12` (for 18), save as the file name above.
  Change that one byte only.

Verification (beta1-based image, 16,954,273 bytes): patched 17
SHA-256
`63548ca86f1f94d29fee482a5e193756d4c8f9c3db45fbf52e74773ad5e27d3a`;
patched 18 SHA-256
`e6b1e975730f11e203d7d802a50d6d725581c58b39996d8af930f333f191c8b9`.
Newer upstream images will hash differently; the rule is "differs
from the original in the single byte at offset 0x10". This repo does
not ship the patched image; make it yourself.

### Flashing steps (official tool)

Hardware-verified path (Caddx official PC tool):

1. Antennas fitted, battery power on the air unit (never cut power
   while flashing), USB data cable to the PC.
2. Open the Caddx PC tool (official Flasher), pick the **Ascent
   Lite+** profile (Lite for a Lite; same image, the unit tells them
   apart itself).
3. Click **CHOOSE A LOCAL FILE** and pick the
   `Ascent_H_Sky_18_21_17.img` (or `_18`) you made above. **Do not
   rename the file**; the tool checks name and version.
4. Start flashing and wait for the done message; the unit restarts
   during the process. Do not unplug or cut power.
5. After reboot the air unit runs fpvOS. Switch the goggles to
   Open8030 mode and verify picture.

Alternative: the [fpvOS Flasher](https://gehee.github.io/fpvOS_flasher/)
(open in Chrome/Edge, Connect and pick the device port, drop the
`.img`, press Flash; close the Caddx PC tool and any serial terminal
so the port is free). Units on stock 18.21.10 or older can flash the
original file name directly, no downgrade patch needed.

### Binding (if it does not link after flashing)

An air unit bound to these goggles under stock firmware is read from
the goggles' existing pairing list and usually links directly. For a
never-bound unit, or one that will not link after flashing, re-bind:

1. Goggles: **AIR UNIT › RADIO › Bind**, press OK, or press the
   goggles BIND/match button (works with the menu closed).
2. Air unit: hold its bind button until the LED turns red.
3. The goggles count down (`BINDING 120s`); success shows `BOUND`
   and picture. Press BIND again to cancel.
4. Make sure the goggles are in Open8030 mode (fpvOS air unit) or
   STOCK mode (stock air unit); the wrong mode will not link.

### Air unit back to stock

- **Switch to the stock bank** (fpvOS installs on the bank stock is
  not running from, so stock is still there): connect to the
  [fpvOS Flasher](https://gehee.github.io/fpvOS_flasher/), open
  Advanced/Tools and press **Switch to stock firmware**; it restarts
  into stock, and flashing the fpvOS image brings fpvOS back. Note:
  an fpvOS update flash may overwrite the stock bank, in which case
  this option reports no stock firmware.
- **Reflash the stock image**: download the matching Caddx air-unit
  stock update (`.img`/`.zip`) from Caddx and flash it the same way
  with the official PC tool or the fpvOS Flasher (the Flasher takes
  Caddx's `.zip` as it is). Keep the file name unchanged.
- **Undo only the audio deploy**: run rollback v2 to restore the
  original kestrel-air (audio section above); the unit stays on
  fpvOS.
- After returning to stock, switch the goggles to STOCK mode and
  re-bind if needed (above).

## FAQ

**Q: Can I flash straight from stock to r58?**
A: No. The public installer uses SSH (192.168.3.1) and requires the
goggles to already run fpvOS; stock goggles (192.168.3.102, no SSH)
cannot connect and the stock first-install bootstrap is not public.
For devices already on fpvOS each build is complete firmware with
no step-by-step upgrades, but you must open the goggles for internal
USB — the stock SD update cannot install it. See
[BUILDING.en.md](BUILDING.en.md).

**Q: No picture after flashing?**
A: Wait 10–20 s after the backlight, then check the mode: STOCK for a
stock air unit, Open8030 for an fpvOS air unit; long-press REC 3 s.

**Q: Air unit flash rejected (status -6)?**
A: Stock 18.21.17/18.21.18 needs the downgrade image first (version
byte at offset 0x10, file name matching the version); see "Making the
downgrade image".

**Q: Which air units support audio? Every resolution?**
A: Lite+ yes, Lite has no microphone; audio is independent of
resolution, every resolution/frame rate carries a track, in both
STOCK and Open8030 modes.

**Q: Is an SD card required?**
A: Recording needs an SD card, so keep one inserted. From r64 pairing/settings live on internal NAND as a single copy (`/persist/fpvos/kestrel`); hardware-confirmed 2026-12-15 (PERSIST OK, paired count=6, link issue resolved), so linking survives reboots without SD. Without SD there is no recording. Same-day 40MHz bench succeeded (bw=40 MHz, link 34.51 Mbps, MCS10); bench only, not stable-40Mbps/field validation, use legal channels for flight.

**Q: What happens when I swap the memory card?**
A: From r62, swapping cards does not affect pairing (stored on internal NAND). Recordings stay on the old card; format the new card as exFAT. Settings come from the new card and may revert to defaults, so re-check the video-link settings (power/resolution/channel) after a swap.

**Q: How do I return to stock?**
A: Goggles: "Returning to stock"; air unit: "Air unit back to stock";
undo only audio with rollback v2.
