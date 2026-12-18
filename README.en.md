# fpvOS for CADDX Ascent Goggles CX10 (F401)

[中文版](README.md) | English

📒 [CX10 detailed version notes (Traditional Chinese)](docs/CX10-VERSIONS-NOTES.md) — per-version record of own-build r13–r31 and lou-base r1–r89: purpose, cause, hardware results, status and fallback paths.

Porting history and tools for running fpvOS on the CADDX Ascent HD Goggles
CX10 (F401 V2.0 mainboard, AR9311 platform). Hardware-confirmed build: **lou-base r64**; latest candidate: **r80** (upstream single-copy pairing store, hardware-confirmed 2026-12-15: link issue resolved, PERSIST OK, paired count=6; r58 audio/clock also confirmed). Same-day 40MHz bench succeeded: both ends Open8030, one-click tool wrote gear 5, bw=40 MHz, link 34.51 Mbps, MCS10, picture kept (bench only, not stable-40Mbps or field validation; use legal channels for flight). r65 enables `bw_auto.enable=true` exactly as upstream VRX Pro for automatic widening (menu Max Bandwidth=40 is only a cap); r65b fixed the installer quiesce step (direct /persist unmount) and installed successfully; r66 is a subset backport of the HUD Stats screen (latency p50/p99, bitrate history, MCS/bandwidth/channel/power; UI differs from upstream's new menu, rebase pending); r67 swaps in the Open8030 v0.3.0 radio image (spectator has no UI, PA/bw_auto config preserved) and is hardware-confirmed normal. r68 rebased the runtime onto upstream 73a812c (new menu/full Stats) but its .fwu exceeded the partition limit and was never written; slimmed r68b flashed but all keys were dead (missing gnd401 panel definition); r68c restored the CX10 ADC key path and is user-confirmed normal (English only); r69 candidate reconnects the Chinese menu and gallery playback HUD (incl. legacy recording fallback); r70 candidate restores HUD goggles voltage (SAR ADC fallback) and SYSTEM time setting; r71 candidate localizes option values and help text into Chinese (glyph subset grown to 558), user-tested with stutter outside 720p60/1080p60 and Refresh Sync OFF reverting to AUTO; r72 fixes Refresh Sync OFF persistence (fixed settings key without EDID, CX10 defaults OFF) and ports the pre-rebase cx10 pacing (even 2:1 frame pacing for 120→60); field test showed slight stutter improvement, feeling similar to LEAD. The 120fps diagnostic tool v2 (fixes a hang recursively scanning SD recordings, 12 s timeout per SSH command; tools/cx10-120fps-diag-pc-src zh/en source, no exe attached) produced hardware logs proving a clean link/decode path with high late samples — a camera/panel phase issue; LEAD cut late samples by about a third without curing it (docs/updates/UPDATE-2026-12-15-120fps-diag-calibration.md). r73 candidate unlocks a fixed `cx10-f401` screen-calibration profile (never sets kFollowOk, skips FOLLOW) and adds a pacing newest-first A/B switch; r74 translates 196 more help/description strings and grows the glyph subset 558→587; r75 fixes fullwidth punctuation being misclassified as icons and rendering as ○○ (exact U+E000–E002 icon range, full-glyph scan BAD []), user-confirmed characters OK; r76 reconnects dual-mode recording audio (DVR > Record Audio default OFF, stock fmt3 G.726LE + Open8030, gallery export keeps the audio track), user-confirmed sound present; r77 candidate reconnects numbered recording filenames `fpvOS_NNNN.mp4` (highest+1, deleted numbers not reused, legacy timestamp files not misread), not yet hardware-confirmed; r78 fixes the Refresh Sync LEAD option (the CX10 60 Hz panel with an 864p120 camera is the inverse integer ratio upstream did not offer/hold LEAD for — camera-integer-multiple now counts as synced and LEAD always stays in the menu on the fixed panel), and the user reported LEAD somewhat better with stutter almost gone when the HUD is off; r79 candidate throttles in-flight HUD + Betaflight OSD refresh to 10 Hz (menu/gallery playback stay immediate), not yet hardware-confirmed; r80 candidate is a USB live-stream prototype (SYSTEM > USB stream, default OFF; raw FPV H.265 over the USB CDC-NCM network at http://192.168.3.1:8080/stream.h265 for ffplay/VLC, no HUD/audio, single viewer, bounded queue dropping to the next keyframe), not yet hardware-confirmed — fall back to r79/r67 on any issue; feasibility analysis in docs/usb-video-output-feasibility.md. Resolution modes are defined by the air unit (720p60/100, 864p120/144, 1080p60/100); there is no 864p60 or true 720p120/1080p120, and no fake options are added. An occasional no-beep/no-boot on power-on is under investigation; the read-only one-click probe source is in tools/cx10-nobeep-probe-pc-src (zh/en, no exe attached, docs/updates/UPDATE-2026-12-16-nobeep-probe.md). An upstream PR package was also prepared on 2026-12-16 (docs/pr-package, not submitted): inventories for the fpvOS board target, kestrel-gnd runtime and kestrel-air audio, plus two ready-to-send patches (gnd401 panel keys, font-bake icon codes) with PR texts; rebase/re-verify and user confirmation are required before submitting. Skipping r63 field test for the upstream model: /var/lib/kestrel -> /persist/fpvos/kestrel, S42 strict MTD name+size 23068672, EC header, volume fpv_data, ro_mode checks, never format; mirror merge removed, SD recordings only. A one-click 864p60 probe tool source is also included (tools/cx10-864p60-probe-pc-src zh/en, no exe attached; docs/updates/UPDATE-2026-12-16-864p60-probe.md): it checks with zero firmware changes whether the air unit directly accepts 1536x864@60, v3 (v2 safety gating: settings touched only after a three-way backup md5 match, restore counts only when all three checks pass; v3 fixes a hardware-log-proven preflight false refusal where the restored-cfg line stays at the old 720p60 after an in-menu switch to 864p120, so the current mode is now judged from the air-unit report; nothing was written and the probe never ran); do not run v1/v2 for real, -dry-run only; not yet hardware-confirmed; the r80 update doc is docs/updates/UPDATE-2026-12-16-lou-base-r80.md. Analysis of the four fpvOS #63 blockers plus a minimal backend DTB/restore patch are in docs/pr-package/04-fpvos-63-blockers.md and docs/pr-package/patches/0003-f401-backend-dtb-restore.patch (not pushed directly to the #63 branch). A read-only r80 USB-stream diagnostic tool source is also included (tools/cx10-usb-stream-diag-pc-src zh/en, no exe attached; docs/updates/UPDATE-2026-12-16-usb-stream-diag.md): browsers cannot play raw Annex-B H.265 (expected — use ffplay/VLC), and the tool read-only checks the PC interface/TCP/stream NALs plus goggles netstat/settings/log, not yet hardware-confirmed. A one-click r80 USB-stream launcher source is also included (tools/cx10-usb-stream-pc-src zh/en, no exe attached; docs/updates/UPDATE-2026-12-16-usb-stream-one-click.md): it checks 192.168.3.1:8080 and opens the correct stream URL in ffplay/VLC, no manual typing, not yet hardware-confirmed. Pad 5 v8 plays on hardware but stutters occasionally, worse while recording: Android v9 receive/decode split queue + r87 goggles copy-out on a low picture pool, candidate not hardware-confirmed, see docs/updates/UPDATE-2026-12-17-android-v9-r87-recording-stutter.md. Pad 5 v9 hardware: sound normal but picture dropped after the first frame; Android v10 feed wait 8 ms to 120 ms, stale queue bound 1.5 MB, overflow clears TS/ADTS partials, frozen-picture watchdog, candidate not hardware-confirmed, see docs/updates/UPDATE-2026-12-17-android-v10-first-frame-drop.md. Pad 5 v10 hardware: smooth ~2 s, then progressively laggier, disconnect/reconnect loop; Android v11 render cap 18 ms, 1 ms feed-wait slices recycling output, temporal-layer shedding, immediate reconnect on overflow, candidate not hardware-confirmed, see docs/updates/UPDATE-2026-12-17-android-v11-progressive-lag.md. r89 candidate adds PC screen streaming to the goggles (SYSTEM > PC screen, default OFF; the goggles receive H.265 on the USB network at 192.168.3.1:8081 through the gallery decoder path, replacing FPV, restoring on disconnect; PC one-click tool source in tools/cx10-pc-screen-pc-src zh/en, no exe attached, embedded ffmpeg captures the desktop and encodes hevc_qsv/libx265), candidate not hardware-confirmed, see docs/updates/UPDATE-2026-12-17-lou-base-r89-pc-screen.md.

A repair tool for a 864p60 probe interrupted by power loss is also included (tools/cx10-864p60-repair-pc-src zh/en, no exe attached; docs/updates/UPDATE-2026-12-17-864p60-repair.md): power loss before the probe's restore leaves 1536x864@60 in receiver.conf (its /tmp backup is wiped by reboot), and that mode is not in the menu mode table so Video Mode shows blank; the repair tool turns only that exact residue back to 864p120, with the backup beside the conf on /persist behind an md5 gate and no overwrite unless kestrel is confirmed stopped; not yet hardware-confirmed.
with audio and clock hardware-confirmed.

> [!WARNING]
> Unofficial port. r88 candidate adds the 864p60 menu mode (1536x864@60, same feature bit as 864p120, not offered to stock air units; probe measured 59.2 fps on hardware), see docs/updates/UPDATE-2026-12-17-lou-base-r88-864p60.md. Flashing risks bricking the goggles and voiding the
> warranty. Read the [flashing guide](docs/FLASHING.en.md) first.

## Quick start

1. Confirm the device is a CX10 (F401 V2.0, board_id 401) — not a VRX Pro
   or Goggles L.
2. Download the r58 [English installer](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/lou-base-r58/cx10-install-lou-base-r58-en.exe) (English version; Chinese version in the flashing guide).
3. Follow the [flashing guide](docs/FLASHING.en.md): open the goggles,
   connect the internal USB, use stable power, double-click the installer.
4. After the backlight comes on, wait 10–20 s, then verify menu, keys
   and video.
5. Long-press REC for 3 s to toggle STOCK (stock air unit) / Open8030
   (fpvOS air unit).
6. Bench-test first, then fly close and low before trusting it.

## Current features (r67 candidate)

| Item | State |
|---|---|
| Chinese menu | ✅ |
| DVR arm auto-record / stop on disarm / record delay | ✅ |
| DVR audio (stock air unit STOCK, fpvOS air unit Open8030) | ✅ hardware-confirmed correct |
| HUD: GPS speed/altitude, ARMED, goggles voltage, link mode + live power | ✅ |
| Fixed FPV full-resolution recording, gallery HUD export (multi-select/select-all, replaces original) | ✅ |
| Link time | ~10 s (r46, 1 s peer rotation) |
| 40MHz auto width | r65 bw_auto as upstream VRX Pro; r65b installer quiesce fix installed successfully |
| HUD Stats | r66 subset backport (latency/bitrate history/MCS/bandwidth), not upstream's full UI |
| Open8030 v0.3.0 | r67 candidate: radio image only, spectator has no UI, not hardware-confirmed |
| Boot to keys responsive | ~18 s (r51) |
| Clock | PCF8563 RTC, keeps time while powered off (r56 confirmed) |
| Air-unit settings | Goggles-global, auto-applied on link |
| Fallback build | r23 |

## Contents

- [Quick start](#quick-start)
- [Current features (r67 candidate)](#current-features-r67-candidate)
- [History](#history-2026-12-11-to-12-13)
- [Open8030 air-unit audio](#open8030-air-unit-audio-hardware-confirmed-correct-2026-12-15)
- [Layout](#layout)
- [License and provenance](#license-and-provenance)
- [Flashing guide](#flashing-guide)
- [FAQ](#faq)

<details>
<summary>📜 Detailed per-build history up to r58 (click to expand)</summary>

Porting history and tools for running fpvOS on the CADDX Ascent HD Goggles
CX10 (F401 V2.0 mainboard, AR9311 platform). Latest build is **lou-base r58** (DVR audio fmt3 G.726LE unpacking fix, hardware-confirmed correct; r57 hardware test with stock air unit + STOCK mode gave port2 1090 packets fmt3=1090 aac_frames=516 offset 47ms with sound present but all noise, and the stock ground program proves fmt3 is G.726 24 kbit/s 8 kHz mono packed LSB-first (AV_CODEC_ID_ADPCM_G726LE 0x11023, bit_rate 24000) while we unpacked MSB-first, so r58 changes only the unpacking order, fmt2 passthrough unchanged; r57 was the DVR audio fmt2 AAC passthrough candidate; stock air units send AAC-LC 8 kHz mono fmt2 which r42 only counted and dropped, r57 passes raw/ADTS frames through into an 8 kHz track with pts alignment, silent-frame gap padding and first-packet hex log, fmt3 G.726 now encodes at 8 kHz into the same track, Audio Record switch default off; r56 clock is hardware-confirmed, restored src=pcf8563, vl=0, time advances while powered off; r55 field log shows the chip present ack=yes but vl=1 and every sync pcf=busy-or-fail because flock -n /dev/i2c-1 is held long term by kestrel panel so the write never happened, r56 drops flock for direct i2ctransfer with readback verification of VL cleared and log distinguishing ok-skip/ok-write/fail-write/fail-verify; r55 was the PCF8563 clock candidate, not yet hardware-confirmed; all five SoC RTC write variants failed on r54 with COUNT stuck at 0, and stock main program analysis proves the vendor uses an external PCF8563 RTC (i2c-1 address 0x51, backup battery on board), so r55 makes S47 probe/restore/write the PCF8563 (non-blocking flock, clears STOP) with the time-of-day fallback unchanged; r54 was the RTC write probe/fix candidate, not yet hardware-confirmed; r53 kept the time but it did not advance while powered off, log rtc_now=0 always, LOAD writes never reach COUNT; devmem/printf conversion and register map ruled out against vendor driver patch 0046; r54 logs raw registers and probes five write variants in background (LOAD, INIT+LOAD, COUNT direct, CTRL=0+LOAD, MASK+LOAD), sync uses the working method, time-of-day fallback unchanged; r53 was the clock fix candidate, not yet hardware-confirmed; r52 still reset with log rtc=0 saved=none because the system date boots at 1970 and the menu sets hour/minute only, so epoch stayed tiny and r52 validity gate rejected every save and RTC write, r53 saves local time-of-day, syncs every 5 s with menu-set jump detection, and writes RTC CTRL INIT at boot; r52 was the clock reset on boot fix candidate, lou kernel has no RTC_CLASS so /dev/rtc0 does not exist, menu hwclock -w fails silently and nothing reads the RTC at boot, so r52 adds S47cx10-clock reading RTC COUNT via devmem with an SD saved-epoch fallback and 60 s sync back; r51 is hardware-confirmed at about 18 s boot with i2c appearing at uptime 13.31 s, resets removal proven; r50 triggered drivers_probe 23 times with no effect and i2c still appeared at 23.4 s, DTB check found lou i2c carries a resets dependency stock does not have, so r51 removes resets from i2c@1202000/1208000 to match stock, panel bias/colors and keys to verify; r50 was the boot i2c-probe trigger test build, r49 measured i2c still appearing at 23.64 s and fetch proved U-Boot overwrites bootargs so the DTB param never reached the kernel, r50 instead triggers the deferred probe from userspace S44 without writing U-Boot env; r49 was the boot deferred-probe test build, the r48 watcher log located /dev/i2c-1 and /dev/i2c-4 both appearing only at uptime 23.66 s, about 10.1 s after rcS ends, with panel ADC unavailable so keys cannot respond; module-late-load is excluded and the timing matches a deferred probe timeout, so r49 adds deferred_probe_timeout=1 to the DTB bootargs as a single-variable test, timestamps sysfs adapters and /dev nodes separately in the watcher, and retries the panel ADC open every 200 ms; r48 was the boot diagnostic build, r47 measured about 27 s boot, its rcS log shows init ends at 13.26 s and kestrel starts at 13.16 s, so about 14 s sits in kestrel startup before keys respond; r48 adds an S66 watcher timestamping i2c/panel readiness and moves network/crond/dropbear after kestrel; r46 peer rotation 1 s was confirmed much faster and the link problem is solved, so r47 tackles the 26 s boot to keys responsive: S44 radio poll 1 s to 0.1 s and rcS segment log written to /run/cx10-boot.log for the fetch tool, since r44 rcS lines only echoed to console with a mangled cut and were never captured; r45 at 3 s measured mostly within 20 s, r46 uses 1 s, worst rotation wait 15 to 5 s; the r44 diag log proved the slow link was 5 zombie peers of 6 paired units rotating every 8 s, worst wait 40 s, so r45 rotates every 3 s and puts the last linked peer first, persisted; r44 is the link diagnostic build, no fix claimed, not yet hardware-confirmed; r43 measured cold 25/37/35 s and aircraft-only restart 43/39/44 s, so auto_band and re-handshake cadence are not the bottleneck; r44 returns to r40 cadence/auto_band 3/0/0 and adds timestamped diagnostic log only; r40 measured 14/24/41/40 s and r41 faster re-handshake measured 35/37/36 s, worse, and was dropped; r42 is the audio-recording candidate, route A: stock air unit + STOCK radio mode, DVR Audio Record switch default off, when on recording sends sky cmd 43 to enable the air unit microphone and records G.726 decoded, upsampled and encoded as AAC-LC 16 kHz mono; r41 shortened the pre-first-video re-handshake cooldown 6s→3s): Chinese menu, DVR
auto-record/delay, HUD (GPS speed/altitude, ARMED, goggles voltage, link
mode + live power), fixed FPV full-resolution recording, gallery HUD export
(multi-select/select-all, replaces the original file), numbered filenames,
in-menu clock setting, goggles-global air-unit settings. r25 is hardware-confirmed to link again (r24 link failure cause:
runtime rebuilt with zig/clang; fix: proper aarch64-gcc rebuild), but
recording was still unusable; r26, r27 and r28 still did not record
on hardware, so r29 fixes the dead Record key and the S62 restart
breaking the front panel, r30 enables the SCREEN HEVC encoder
(DTB `artosyn,enable-encoder`, plus an FPV-recording fallback when no
encoder is found), r31 addresses arm-instant short clips and the missing VRX temperature, r32 fixes the SCREEN time base, r33–r35 cut compose load but still lag on hardware, r36 switches SCREEN recording to half resolution at 15 fps and unpins the decoder buffers, r37 drops SCREEN direct recording for fixed FPV full-resolution recording and completes gallery HUD export (multi-select/select-all), r38 makes export replace the original file and fixes the CJK font subset, r39 fixes the 864p glyph atlas and missing full-width punctuation, and r40 adds aggressive pre-link scanning (see below). Fallback: r23.

</details>

![CX10 F401 V2.0 mainboard and USB daughterboard](docs/images/cx10-f401-mainboard-usb.jpg)

*CX10 opened up: F401 V2.0 mainboard and the USB daughterboard (USB-C)*

## History (2026-12-11 to 12-13)

### Stock firmware analysis (Dec 11)
- Full extraction of stock `Ascent_L_Gnd_18_21_17`: UBI/SquashFS, NAND layout
  (stock = userapp0, fpvOS = userapp1), 512 MiB DRAM
- Display chain: 16-bit BT.1120 parallel video output (not MIPI-DSI) →
  GM8827C TTL-to-LVDS bridge → 1920×1080 panel; i2c4 0x3e LCD bias ±6 V;
  LCD GPIO sequence VCC→VS→RST→STBYB
- Keys: front-panel ADC on I2C-1 slave 0x54, 8-key voltage table (the SoC ADC
  key path is dead code)
- Radio: reset GPIO3, 3V3 GPIO12, vqmmc GPIO35; all 704 bb_demo register
  defaults recovered with a RISC-V simulator
- Stock updates are RSA-2048 signed; fpvOS cannot be installed through the
  stock update mechanism

### Own build r13–r31 (Dec 12)
- r13: first successful install (MTD partition parser fix, backend GPT/bank
  detection)
- r14: display lit but yellow/purple posterized colors; radio fixed in r19
  (GPIO35 vqmmc)
- Excluded one by one: PDWN pin, GM8827C init / 0x39, S45 shape, GPIO41,
  runtime, straps (105 = UPDN), VO register values (r25), GE2D (r26),
  modeset timing (r27), persist settings, ADC/MMC builtin (r29/r30),
  wave5 timing (r31)
- Own-build color root cause still unknown; kept as background research

### lou A/B and component bisect (Dec 12)
- carabidulebabat (lou)'s .fwu runs perfectly on this unit. Component
  bisect: our DTB is innocent (bisect4 normal colors, upside down only
  because the strap was undriven); the difference is in kernel/rootfs

### lou-base r1–r9 (daily build)
Base = lou kernel + lou rootfs (binary, unmodified) + our DTB.
- r1: strap hog (orientation), adc-keys node, radio vqmmc — normal colors,
  dead keys
- r2: dev runtime with front-panel i2c key path (adc-keys is a dead path)
- r3: DTB i2c aliases (adapter numbering)
- r4: boot timing fix (i2c device nodes register late; S62 waits and restarts
  kestrel) — keys working
- r5: radio firmware forced to Open8030 (rootfs hardcoded stock bb_demo in
  `/etc/default/ar9311-radio`, menu setting never applied) + stored settings
  migration (864p120, 150 mW)
- r6: switchable STOCK/Open8030 applied at boot (S43 reads receiver.conf);
  the menu item itself does not respond, PC tool cx10-radio-switch is the
  working switch
- r7: bidirectional stored-settings sync (stock 1080p60/25 mW, open8030
  864p120/150 mW); both air units verified after re-pairing the stock one
- r8: menu-change watcher with auto-reboot (S63) — but the menu item turns
  out to be disabled on native SDIO boards (no option list on OK)
- r9: **long-press REC for 3 seconds** toggles stock/Open8030 and reboots
  (S64 polls the front-panel ADC); no PC needed. Side effect: also toggles
  recording

### lou-base r10–r62 (Dec 13–15)
- r10–r15: arm auto-record, Chinese menu, all-format playback, 864p fix
- r16b: record delay, no-link record block, link-loss continue (r16 black
  screen fixed; r17 HUD metric-ID overflow reverted)
- r18d: HUD GPS/ARMED/goggles-voltage calibration
- r19–r20: GE2D, all-resolution HUD export, DVR SCREEN, 5 s seek steps,
  auto-standby persistence
- r21–r22: non-60 fps picture loss (screen-lock trim), 120 pacing, SCREEN
  30 fps load cap, in-menu clock, numbered filenames
- r23: HUD link mode + live TX power
- r24: recording fix (numbered max+1, separated storage errors, no-SD
  guard), but the video link failed on hardware — rolled back to r23;
  link-delay/signal evaluation in docs/updates
- r25: cause — r24's runtime was rebuilt with zig/clang, breaking the
  video link; fix — proper aarch64-gcc rebuild keeping the recording
  fixes. Hardware-confirmed linking again with varying power (25 mW
  standby, 500 mW armed), but recording still unusable
- r26: cause — the numbering scan read old
  timestamp filenames as a huge number so no file could ever open, and
  SCREEN recording did not pre-create its file; fix — numbering only
  recognizes the four-digit format, SCREEN pre-creates the file.
  Air-unit settings (power/resolution/refresh/channel) are now
  goggles-global and auto-applied on link, no per-air-unit setup;
  still did not record on hardware
- r27: cause — the recordings directory is
  fixed at boot; S45 rejected multi-partition SD cards and a mount race
  pinned recordings to no-sd, so REC was always blocked; fix — S45
  mounts the largest partition, startup retries the mount, errors show
  on-screen notices, plus the cx10-record-diag one-click diagnostic
  tool (Chinese/English versions); the on-device diagnostic showed
  storage healthy but REC never reaching the recording logic
- r28: cause — the front-panel ADC was opened only once at startup, so
  late /dev/i2c-1 registration killed all keys (including REC) for the
  session, and SCREEN waited for its first frame with no timeout,
  failing silently; fix — the ADC retries opening every second and
  recovers by itself, SCREEN times out after 5 s with an on-screen
  error and falls back to FPV recording. Still could not record on
  hardware
- r29 (not yet hardware-confirmed): cause — the SSH/evdev Record key
  was a dead key that silently did nothing, and S62 restarting kestrel
  left the front-panel flock held so all keys died; fix — Record takes
  the same path as the physical REC key, S62 no longer restarts
  kestrel, plus the cx10-record-force forced-trigger diagnostic
  (Chinese/English versions)
- r30: cause — SCREEN recording needs the Wave5 HEVC encoder, but the
  CX10 DTB lacked `artosyn,enable-encoder`, so the encoder device was
  never registered and recording was refused; fix — add that DTB
  property, and fall back to FPV recording with a notice when no
  encoder is found. See
  docs/updates/UPDATE-2026-12-13-record-force-log.md for the
  forced-trigger log analysis
- r31: arm-instant short clips (disarm debounce, SCREEN waits for a
  stable decoded size) and VRX temperature (cause: ar9311_temp module
  was never loaded; fix: modprobe it); on hardware the recording was
  still a 0 MiB instant clip
- r32: cause — SCREEN treated the live frame pts (air-unit frame
  counter) as microseconds, so the 30 fps throttle waited 33333
  frames before encoding a second frame; fix — use dec_end_ts
  (monotonic microseconds) as the time base. On hardware it became
  one frame every 1-2 seconds
- r33: cause — each frame copied the HUD overlay into an uncached DRM
  dumb buffer and scanned the whole surface back pixel by pixel;
  fix — sparse blending from cached RAM. Audio: neither FPV nor
  SCREEN records an audio track (no such native feature). On
  hardware SCREEN recording and the live view both lagged; FPV was
  completely fine
- r34: cause — each encoded frame copied the 8.3 MB overlay inside a
  shared mutex (priority inversion); fix — throttle HUD rebuilds to
  250 ms and cache the decoder mapping. Still lags on hardware
  (recording and live view)
- r35: log analysis showed encoded=2 fps, compose ~400 ms CPU per
  frame, encoder healthy; causes — 449k HUD pixels blended point by
  point in an uncached buffer, recording holding decoder buffers,
  and nice 10 stretching every frame; fixes — cached-RAM staging
  blend, drop frames while busy instead of pinning, nice back to 0.
  Still lags on hardware (~10 fps, live view too)
- r36 (not yet hardware-confirmed): cause — wait_frame returned a
  copy, so the decoder buffer stayed pinned until encode finished
  (only 1 of 3 buffers left rotating), and full-resolution compose
  used over half of the dual-core A53; fixes — move the frame out,
  release the decoder buffer right after copy-in, pace feed() at
  15 fps without pinning, record large sources at half resolution
  (1536x864 → 768x432@15 fps; FPV stays full quality), a 55 ms
  duty cycle to keep the live view first, and per-stage timing logs
- r37: per user direction, SCREEN direct recording is dropped; recording
  is fixed to FPV full resolution (SCREEN live compose pins decoder
  buffers and uses over half of the dual-core A53, proven r33–r36).
  Gallery HUD export already existed; r37 completes it: encoder node
  re-checked live, CPU compose instead of GE2D, 60 fps export cap, plus
  new multi-select/select-all export queue
- r38: gallery showed `?` for missing glyphs (CJK subset only scanned 4
  translation files, missing r37 strings; fix: scan all sources,
  294 → 325 chars); export now replaces the original file in place
  (no more `exports/` folder) with large Chinese done/failed messages,
  and deletes the telemetry sidecar so HUD cannot be burned twice
- r39 (not yet hardware-confirmed): hardware export failed with
  `Invalid Betaflight glyph atlas` (864p atlas 28x43 not in the loader
  whitelist; fix: accept all baked sizes) and full-width punctuation
  showed as OO (font bake only kept ord>=0x2E80; fix: also keep
  U+FF00–FFEF)
- r40 (measured ~20 s to picture, still slow): aggressive scanning before linking,
  original pace once linked; all other fpvOS ground devices use
  auto_band 3/0/0 (stock: 10/3/10), so CX10 is no less aggressive.
  Cause: auto_band is a load-time parameter and changing it after
  linking would require reloading the radio and dropping the link;
  fix: while unlinked, scan channels every 200 ms and poll link state
  every 400 ms, restoring the original pace once linked so flight
  behavior is unchanged

- r41 (measured 35/37/36 s, worse than r40, dropped): the handshake itself
  is 10 frames at 250 ms PA spacing (~2.5 s, kept); if lost, the old
  cadence waited 5 s to call video gone plus 6 s cooldown before
  re-sending. Fix, pre-first-video only: gone 2.5 s, cooldown 3 s;
  original pace once video flows; auto_band unchanged; first-video
  timing log added
- r42 (audio recording candidate, not yet hardware-confirmed): stock
  recordings carry an audio track but fpvOS never connected the audio
  chain. Fix: a DVR Audio Record switch (default off; off keeps the
  single-track file unchanged); when on, recording start/stop sends
  sky cmd 43 (decimal) to enable/disable the air unit microphone,
  packets are taken from both entrances (port 2 com-msg type 6 and
  port 3 PS frame type 2) with per-port log counts to tell which a
  unit uses, G.726 8 kHz mono is decoded, upsampled x2 and encoded
  AAC-LC 16 kHz mono 32 kbit/s (vo-aacenc) as a second track, synced
  by packet pts_ms against the picture capture stamp; minimp4
  fragment state is per track, power-cut recovery finalizes both
  tracks, gallery export passes audio through. fmt 2 (AAC 8 kHz)
  packets are counted and dropped pending hardware log evidence
- r43 (link-time test candidate, not yet hardware-confirmed): based
  on the r40 fwu with r40 cadence restored (r41 re-handshake speedup
  dropped), single variable: Open8030 auto_band
  scan_count/scan_inr/round_inr 3/0/0 -> stock 10/3/10 (the stock
  config already carries these values and is untouched);
  kernel/DTB/runtime identical to r40, JSON semantic diff proves
  only the three values changed. Time 3 cold starts the same way;
  fall back to r40/r23 if abnormal
- r44 (link diagnostic build, no fix claimed, not yet
  hardware-confirmed): r43 measured cold 25/37/35 s and
  aircraft-only restart 43/39/44 s, so auto_band is not the
  bottleneck; based on the r40 fwu with r40 cadence and auto_band
  3/0/0, kernel/DTB unchanged, timestamped diagnostic log only
  (1 Hz heartbeat, peer rotation, link transitions, handshake,
  silent-check blocked reason, first video, reopen, rcS boot
  segments); runtime also carries r42 audio recording (default
  off) as a known difference. Test cold and aircraft-only restart
  3 times each and return the log; fall back to r40/r23 if abnormal
- r45 (faster peer rotation candidate, not yet
  hardware-confirmed): the r44 diag log proved paired count 6 with
  the live unit at peer 0 and 5 zombie peers rotating every 8 s
  (worst wait 40 s); back at peer 0 it linked in 0.42 s. Fix:
  rotation 8 s -> 3 s (worst wait 40 -> 15 s) and the last linked
  peer (ar8030_last_peer) is moved to the front of the pairing
  list at startup and persisted; otherwise the r44 base is
  unchanged (r40 cadence, auto_band 3/0/0, diag log kept, r42
  audio default off). Test cold and aircraft-only restart 3 times
  each; fall back to r44/r40/r23 if abnormal

### Switching radio firmware
- r46 (peer rotation 1 s candidate, not yet hardware-confirmed): r45 measured mostly within 20 s; stock app-layer dwell was 0.5 s (dead code; stock hands the list to bb firmware), 0.5 s is marginal so 1 s was chosen, kTryMs 3000 to 1000, worst rotation wait 15 to 5 s; otherwise r45 base unchanged. Test cold boot and aircraft-only restart 3 times each; if slower, fall back to r45
- r47 (boot-time candidate, not yet hardware-confirmed): link solved in r46; boot to keys responsive is 26 s. S44 wait_ready poll 1 s to 0.1 s (loop 20 to 200, same timeout, saves about 0.45 s on average), rcS segment uptime log now written to /run/cx10-boot.log with cut fixed, fetch tool updated to capture it; otherwise r46 base unchanged. Time 3 cold boots against 26 s, then run the fetch tool without powering off and return the log; fall back to r46 if abnormal
- r48 (boot diagnostic candidate, not yet hardware-confirmed): r47 measured about 27 s; rcS starts at 9.46 s, init ends at 13.26 s, S40/S50 total about 0.1 s, so about 14 s is in kestrel startup. The S66 watcher polls every 0.2 s and logs i2c-1/i2c-4, kestrel log, panel ADC and first diag timestamps to /run/cx10-boot.log; network/crond/dropbear move to S70-S72 (USB gadget stays, S61/fetch depend on it); otherwise r47 base unchanged. Time 3 cold boots, then run fetch without powering off; fall back to r47 if abnormal
- r50 (boot i2c-probe trigger test candidate, not yet hardware-confirmed): r49 had no effect; cmdline proved U-Boot overwrites DTB bootargs and deferred_probe_timeout=1 never reached the kernel. Hand-writing U-Boot env was rejected (no fw_printenv, brick risk) as was kernel built-in cmdline (lou binary, no source); S44cx10-i2c-probe instead triggers drivers_probe in the background and tries the sysfs parameter, safe and reversible. Time 3 cold boots against 27 s, then run fetch; fall back to r49 if abnormal
- r54 (RTC write probe/fix candidate, not yet hardware-confirmed): r53 kept time but did not advance powered off, log rtc_now=0 always, LOAD never reaches COUNT; devmem/printf conversion and register map ruled out. Fix logs raw registers, probes five write variants in background and uses the working one, time-of-day fallback unchanged. Wait 15 s after boot, power off 1 minute, check time advanced, fetch for clock probe result; fall back to r53
- r55 (PCF8563 clock candidate, not yet hardware-confirmed): all five SoC RTC write variants failed on r54, COUNT stuck at 0; stock main program proves the vendor uses an external PCF8563 (i2c-1 0x51, backup battery). Fix: S47 probes registers with raw log, restores full date/time on ACK with VL=0, sync loop writes the chip under non-blocking flock clearing STOP, tod fallback unchanged. Set time, wait 10 s, power off 1 minute, check time advanced, fetch for clock pcf probe and restored src=pcf8563; fall back to r54
- r56 (PCF8563 clock write fix candidate, not yet hardware-confirmed): r55 field log probe ack=yes chip present, vl=1, raw=0x08 0xc0 0xc9 0xd2 0xd5 0xe8 0xcb 0x50 0x00, every sync pcf=busy-or-fail. Cause: flock -n /dev/i2c-1 held long term by kestrel panel, write never happened, VL never cleared. Fix: drop flock, direct i2ctransfer (kernel i2c transactions serialized; 0x51 vs keys 0x54 different slaves), readback-verify VL=0 and time in sync, log ok-skip/ok-write/fail-write/fail-verify distinctly, early write at boot when VL=1. Set time, wait 10 s, power off 1 minute, check time advanced, fetch for clock pcf early-write and restored src=pcf8563; fall back to r55
- r57 (DVR audio fmt2 AAC passthrough candidate, not yet hardware-confirmed): based on r56 (clock hardware-confirmed). Stock air units send AAC-LC 8 kHz mono fmt2, which r42 only counted and dropped; r57 passes raw/ADTS frames through into an 8 kHz track (DSI 0x15 0x88) with pts alignment, silent-frame gap padding and first-packet hex log, fmt3 now encodes at 8 kHz into the same track, Audio Record switch default off. Stock air unit + STOCK mode, Audio Record ON, record 30 s, fetch for fmt2 counts and head; SD file should carry an AAC 8 kHz mono track; fall back to r56
- r62 (paired-list internal persist, candidate not hardware-confirmed): on hardware, bind links and aircraft power-cycle reconnects in ~10 s (both units), but a goggles reboot needs bind again. Cause: SD unmounted at boot (SD: no card), pairing written to tmp /run and lost; r61 reload cannot recover a list never written to SD. Fix: mirror the paired list to internal /persist/fpvos/peer and merge it on load/reload, surviving reboot without SD; r61 SD watcher and unified search kept. Test: bind once, reboot goggles, should auto-link ~10 s without bind. Fall back to r61/r59/r58/r23
- r61 (paired-list reload, candidate not hardware-confirmed): r60 would not link on hardware; the log showed the SD card unmounted at boot with the paired list on SD unreadable, so peers_ started empty (BB_SET_CANDIDATES did not clear the list; unified search was never exercised). Fix: while peers_ is empty, re-read the peer file and settings every 5 s and adopt the list when it appears, sending candidates; an S46 late-mount watcher retries mounting the SD every 5 s for 2 minutes and relinks state; r60 unified search and the 8 s fallback are kept. With SD seated, r61 should link (count>=1); late-insert within 2 minutes should log paired list reloaded. Fall back to r59/r58/r23 (do not judge linking on r60)
- r60 (unified peer search, candidate not hardware-confirmed): based on r59, runtime only. On connect the full paired list (last-connected first) is sent via BB_SET_CANDIDATES and rotation stops if accepted; if not linked within 8 s it falls back automatically to the r46 1 s rotation, and a rejected list is resent each round. Test in both STOCK and Open8030 modes; fetch log for the BB_SET_CANDIDATES rc and any fallback line. Fall back to r59/r58/r23
- r59 (power-off false-record guard, candidate not hardware-confirmed): based on r58. Aircraft power-off occasionally started recording because the arm edge survived the unknown gap and a spurious armed word counted as a fresh arming; fix resets the edge after 5 s unknown and requires arm=1 held 1 s with link up. Fall back to r58
- r58 (DVR audio fmt3 G.726LE unpacking fix, hardware-confirmed correct): based on r57. r57 measured fmt3=1090 aac_frames=516 offset 47ms, sound present but all noise; the stock ground program proves fmt3 is G.726 24 kbit/s 8 kHz mono LSB-first (AV_CODEC_ID_ADPCM_G726LE) and we unpacked MSB-first, so r58 changes only the unpacking order (ffmpeg g726le vector LSB SNR +7.7 dB vs MSB -20.1 dB), fmt2 passthrough unchanged. Stock air unit + STOCK mode, Audio Record ON, record 30 s; SD file should sound normal; fall back to r57
- r53 (clock fix candidate, not yet hardware-confirmed): r52 still reset to 00:00, log rtc=0 saved=none; system date boots at 1970 and menu sets hour/minute only, so epoch was too small and r52 valid(>2020) gate blocked all saves and RTC writes, 60 s sync too slow, RTC CTRL INIT never written. Fix saves local time-of-day clock-tod, 5 s sync with set-time jump detection, CTRL INIT at boot, base-date epoch to RTC. Set time, wait 10 s, power cycle, run fetch to see clock saved/restored; fall back to r52
- r52 (clock reset on boot fix candidate, still reset in testing): lou kernel has no RTC_CLASS, /dev/rtc0 does not exist, menu hwclock -w fails silently and nothing reads the RTC at boot; S47cx10-clock reads RTC COUNT (0xa10c000) via devmem to restore system time, SD saved-epoch fallback, syncs back every 60 s. Set time in menu, wait 1 minute, power cycle to verify, run fetch to see src=rtc/saved; fall back to r51 if abnormal
- r51 (boot i2c resets removal, hardware-confirmed about 18 s): r50 triggering had no effect, the dependency is really not ready; lou DTB i2c@1202000/1208000 carry resets=<reset-controller 0x11/0x14> while stock has no resets, so r51 removes both resets props to match stock, rest of r50 base unchanged. Time 3 cold boots against 27 s, verify panel bias/colors and keys, then run fetch; fall back to r50 if abnormal
- r49 (boot deferred-probe test candidate, not yet hardware-confirmed): the r48 watcher proved /dev/i2c-1 and /dev/i2c-4 both appear at uptime 23.66 s (rcS ends 13.56 s, about 10.1 s late) with panel ADC unavailable from 14.51 s; lsmod has no i2c module, excluding late module load, and the timing matches a deferred probe timeout. DTB bootargs adds deferred_probe_timeout=1, the watcher timestamps sysfs adapters and /dev nodes separately to split probe-late from node-late, and the rebuilt runtime retries the panel ADC open every 200 ms instead of 1 s; otherwise r48 base unchanged. Time 3 cold boots against 27 s (expect about 17 s), then run fetch without powering off; fall back to r48 if abnormal
- STOCK (bb_demo) pairs with a stock air unit; OPEN8030 pairs with an fpvOS
  air unit. Mixing them links but shows no video.
- On the goggles (r9): long-press REC 3 s → automatic reboot into the other
  mode; stored video/power settings follow automatically.
- From a PC: `cx10-radio-switch.exe` (source in `tools/`).

### Air unit
- Ascent Lite+ on stock 18.21.17 rejects the fpvOS image (based on 18.21.10)
  as a downgrade (status -6, gehee/fpvOS#32). Workaround: change the ASW
  header version byte at offset 0x10 (0x0a → 0x11) and rename the file to
  `Ascent_H_Sky_18_21_17.img`; payload and signature untouched. Same trick
  verified for a unit shipping with 18.21.18 (byte 0x12,
  `Ascent_H_Sky_18_21_18.img`).
- The image content remains fpvOS built on 18.21.10 stock components; only
  the version label changes.

### Analog receiver feasibility
AnalogAscention (software analog 5.8 GHz reception) was evaluated for the
CX10: unlikely feasible — demodulation needs roughly 3.4 Cortex-A55 cores
at 2 GHz (CX10 is Cortex-A53) and a 17–33 MB/s sample stream (CX10 radio is
SDIO, ~25 MB/s theoretical). See `docs/analog-ascention-cx10-feasibility.md`.

## Layout
- `docs/`: history documents (display-bringup, flash-package, port plan,
  `updates/` per-build notes; English summaries in `docs/README.en.md`)
- `board-401/`: own-build board files (DTS, S45 panel script, keys/radio
  JSON, tests)
- `tools/`: PC one-click tool sources (Go; install/diag/key/link/radio
  switch; flashing auto-records the UART boot log into a single log file,
  no confirmation prompts)
- `lou-base/`, `bisect/`: reproducible packaging scripts
- `patches/`, `lou-ab-backend/`: upstream integration patches and the
  compatible install backend


## Open8030 air-unit audio (hardware-confirmed correct, 2026-12-15)

The fpvOS air unit (Lite+) originally sent no audio; it is now integrated: microphone PCM capture -> software G.726LE 24 kbit/s encode -> stock fmt3 packets (port2 type 6, 512 samples/192 bytes/64 ms) -> goggles r58 in Open8030 mode decode into the DVR recording. Hardware-confirmed: recordings carry correct sound.

- **Support**: Lite+ has a microphone and supports audio; Lite has no microphone and does not. Audio is independent of resolution — FPV recordings at every resolution/frame rate carry an audio track, in both STOCK and Open8030 modes.
- Phase 0 probe: the air unit boots in USB serial flashing mode; the tool auto-switches to network mode (cmd58) and SSH-checks audio modules read-only.
- Phase 1 capture: AI ioctl shim records 10 s PCM/WAV to verify the microphone (RMS 242, peak 7758).
- Phase 2 send: patched kestrel-air, capture only when cmd43 enables it, default off; the deploy tool auto-switches network mode, checks board 472, backs up the original as `kestrel-air.orig-phase2`, trial-runs before atomic replace, and verifies after reboot.
- **softfp warning**: the air-unit binary must be softfp (`/lib/ld-musl-arm.so.1`, `-mfloat-abi=softfp`); a hard-float build has no loader on device and cannot exec, breaking the link (seen on v1/v2). v3 is softfp and trial-runs from `/tmp` before installing.
- Rollback: rollback v2 restores the original kestrel-air in one click (judged by on-device size/md5, immune to SSH truncation); worst case reflash the fpvOS image over USB serial.

Downloads (SHA-256 in the flashing guide):
[Deploy v3 English](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/air-audio/cx10-air-audio-deploy-v3-en.exe) (English version), [deploy v3 Chinese](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/air-audio/cx10-air-audio-deploy-v3.exe), [rollback v2 English](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/air-audio/cx10-air-audio-rollback-v2-en.exe) (English version), [rollback v2 Chinese](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/air-audio/cx10-air-audio-rollback-v2.exe), [probe v4 English](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/air-audio/cx10-air-audio-probe-v4-en.exe), [capture English](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/air-audio/cx10-air-audio-capture-en.exe).
Flow: Lite+ powered in fpvOS mode, flashing cable to PC, close the Flasher, double-click deploy v3 -> goggles r58 Open8030 confirm picture -> DVR Audio Record ON, record 30 s speaking, confirm sound. Bench-test first, do not fly it untested. Per-phase notes in `docs/updates/UPDATE-2026-12-15-air-audio-phase*.md`.

## FAQ

**Q: Can I flash straight from stock to r58? Do I need to upgrade step by step?**
A: Yes, each build is complete firmware; flash r58 directly from stock.
You must open the goggles and use the installer over internal USB — the
stock SD update cannot install it (RSA signature).

**Q: The goggles will not link to the air unit?**
A: Check the mode first: STOCK for a stock air unit, Open8030 for an
fpvOS air unit; long-press REC for 3 s to toggle. If the mode is right
and it still will not link, re-bind per the flashing guide.

**Q: Which air units support audio?**
A: Lite+ has a microphone and supports audio; Lite has none and does
not. Audio is independent of resolution — every FPV resolution/frame
rate carries an audio track.

**Q: Is an SD card required?**
A: Recording needs an SD card, so keep one inserted. r64 stores pairing/settings on internal NAND (`/persist/fpvos/kestrel`, single copy); hardware-confirmed 2026-12-15 (PERSIST OK, paired count=6, link issue resolved), so it links and survives reboots without SD. Without SD there is no recording.

**Q: What happens when I swap the memory card?**
A: On r64 card swaps do not affect pairing or settings (internal NAND single copy, link fix hardware-confirmed). Recordings stay on the old card; format the new card as exFAT.

**Q: Something went wrong while flashing?**
A: Keep the install log and do not flash repeatedly. Return-to-stock
paths for goggles and air unit are in the [flashing guide](docs/FLASHING.en.md).

## License and provenance
fpvOS and lou's fork are GPLv3. The lou-base kernel/rootfs are by
carabidulebabat (lou / egrlfpv) — his CX10 Goggles L target made this port
possible. Thank you, lou! With lou's permission (Discord, 2026-12-15), the
r55 `.fwu` and one-click installers (Chinese / English version) are
published in `releases/lou-base-r58/` and on the
[release page](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/releases/tag/lou-base-r58). Stock firmware is not included.

Lou's project links:

- Lou on GitHub: [carabidulebabat](https://github.com/carabidulebabat) (lou / egrlfpv)
- Lou's fpvOS fork: [carabidulebabat/fpvOS](https://github.com/carabidulebabat/fpvOS)
- CX10 Goggles L target branch: [carabidulebabat-goggle-L-target](https://github.com/carabidulebabat/fpvOS/tree/carabidulebabat-goggle-L-target)
- Lou's upstream PR: [gehee/fpvOS#55 "goggles L defconfig"](https://github.com/gehee/fpvOS/pull/55) (awaiting gee_h's merge)
- fpvOS upstream: [gehee/fpvOS](https://github.com/gehee/fpvOS) (gee_h)

PC tools are bilingual: main tools (install-lou-base, radio-switch) split zh/en sources by build tag (`main_zh.go` / `main_en.go`); `build.sh` builds both the Chinese exe and the English `-en.exe` (English version).

## Flashing guide

To flash a CX10 yourself, see [docs/FLASHING.en.md](docs/FLASHING.en.md) (prerequisites, USB wiring, downloads, steps, verification, return to stock, risks). r58 downloads: [English installer `cx10-install-lou-base-r58-en.exe`](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/lou-base-r58/cx10-install-lou-base-r58-en.exe) (English version, firmware embedded), [Chinese installer](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/lou-base-r58/cx10-install-lou-base-r58.exe), [firmware `fpvos-cx10-lou-base-r58.fwu`](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/lou-base-r58/fpvos-cx10-lou-base-r58.fwu), or the [release page](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/releases/tag/lou-base-r58) (SHA-256 in the flashing guide).

Flashing the air unit from stock to fpvOS (downgrade-image making, official Flasher steps, binding, order/checkpoints, back to stock) is in the "Air unit" section of [docs/FLASHING.en.md](docs/FLASHING.en.md). The user hardware-reported the r80 USB stream works but lags ~20 s: raw H.265 has no timestamps and players schedule it at a default ~25 fps, so the queue grows unbounded; launcher v2 passes an explicit frame rate (default 144, `-fps` to set, must be >= actual) plus low-latency flags, no goggles reflash needed, candidate not yet hardware-confirmed, see docs/updates/UPDATE-2026-12-16-usb-stream-low-latency.md. Android/iPhone USB-stream feasibility is assessed in docs/updates/UPDATE-2026-12-16-usb-stream-mobile-feasibility.md: the bottleneck is whether the phone as USB host accepts the CDC-NCM gadget (Android varies by vendor, the locally-administered host MAC bit is a known risk; iOS has a native CDC-NCM driver but the composite gadget is unverified) — test Ethernet + VLC mobile first before writing a native app; not yet hardware-confirmed. Per user direction the mobile apps were built first anyway: an Android APK candidate (pure Java, MediaCodec low-latency, Ethernet-bound socket, parser host tests pass, APK signature verified) and iOS Swift source (NWConnection forced to wired Ethernet, AVSampleBufferDisplayLayer) live in tools/cx10-usb-stream-mobile with bilingual notes and on-screen diagnostics in docs/updates/UPDATE-2026-12-16-usb-stream-mobile.md; the iOS workflow now lives in .github/workflows (manual dispatch, macos-15; the macos-14 runner was retired 2026-11-02, which cancelled the first run), and the 2026-12-16 CI build succeeded, producing an unsigned IPA artifact (87,036 bytes, SHA-256 b818fc21…b472) to re-sign and sideload with AltStore/Sideloadly using the user's Apple ID (free signing ~7 days); neither side is hardware-confirmed — phone CDC-NCM acceptance is still the open question. Pad 5 hardware test detected no Ethernet: r81 candidate changes exactly one byte of r80, USB host MAC `02:93:11:00:00:02` to `00:93:11:00:00:02` (clears the locally-administered bit so Android names the interface ethX instead of the usbX that EthernetTracker ignores); everything else unchanged, not hardware-confirmed, fall back r80/r67, see docs/updates/UPDATE-2026-12-16-lou-base-r81.md. r81 was flashed and the Pad 5 still sees no Ethernet: cdc_ncm only gained FLAG_ETHER in 2021-06 (kernel 5.14 era), so on the Pad 5's 4.14-generation kernel NCM is always named usbX regardless of MAC and ignored by EthernetTracker; the lou kernel IKCFG confirms no ECM/RNDIS gadget function, so fixes are a kernel rebuild adding ECM as dual NCM+ECM+ACM (never ECM-only, that would break the Windows USB rescue path) or an Android USB-host-API app speaking NCM itself, see docs/updates/UPDATE-2026-12-16-pad5-rndis-ecm.md. A read-only USB enumeration diagnostic APK candidate now lives in tools/cx10-usb-stream-mobile/android-diag (lists enumeration/interfaces/usbX-ethX/IP with a verdict, no permission request or data transfer, host tests and signature verified, not hardware-confirmed) to separate enumeration, kernel interface, and DHCP layers before choosing ECM kernel vs app-side NCM, see docs/updates/UPDATE-2026-12-16-pad5-usb-diag.md. On iPhone, Settings does show "Ethernet" (iOS accepts the CDC-NCM gadget) but CX10Stream v1.0 falsely reported none: its NWPath-satisfied check needs a gateway, while the goggles DHCP hands out only 192.168.3.x with no gateway; v1.0.1 detects via the interface list plus the local 192.168.3.x address and rotates connection strategies, not yet hardware-confirmed, see docs/updates/UPDATE-2026-12-16-ios-ethernet-fix.md. iPhone streaming with simultaneous recording is now hardware-confirmed normal (recording audio untested), but replugging USB would not reconnect: app v1.0.2 reconnects on interface-signature change, treats waiting-after-ready as a disconnect, drops the unrestricted strategy, and counts/retries 503s; lou-base r82 candidate fixes goggles-side dead-viewer release (usb0 carrier check, client poll, stale viewer preempted after 3 s without a successful send, keepalive), not yet hardware-confirmed, fall back r81/r80/r67, see docs/updates/UPDATE-2026-12-16-ios-replug-r82.md. Live-stream audio requested: lou-base r83 candidate adds `/stream.ts` MPEG-TS (H.265 + AAC-LC 8 kHz mono, fmt3 decode/encode, fmt2 passthrough, cmd43 follows TS viewer or recording); `/stream.h265` unchanged. iOS app v1.0.3 demuxes TS and plays AAC; PC one-click v4 opens stream.ts and fixes the valueless ffplay `-hwaccel`. Host mux/demux + ffprobe verified, not hardware-confirmed; fall back r82/r81/r67. See docs/updates/UPDATE-2026-12-16-lou-base-r83-stream-audio.md. The Pad 5 diagnostic hardware report proved enumeration is fine (1d6b:0104, NCM interfaces present) but the kernel creates no network interface (ENUM_OK_NCM_NO_NET_IFACE); the user chose app-side NCM, and Android viewer v2 candidate now lives in tools/cx10-usb-stream-mobile/android (USB host API NCM claim, NTB16 + minimal ARP/IPv4/TCP, static 192.168.3.210, wait-for-keyframe after drops, host tests pass, APK signature verified, no apk attached, not hardware-confirmed), see docs/updates/UPDATE-2026-12-16-pad5-app-ncm.md. Web-player route researched (not implemented): goggles serve a player page + fMP4 + MSE, iPhone via iOS 17.1+ ManagedMediaSource + hvc1 with no install or developer mode; WebCodecs/WebRTC are secure-context blocked, HLS at 2-5 s is the fallback, and the Pad 5 still needs app-side NCM since it has no network interface, see docs/updates/UPDATE-2026-12-16-usb-stream-web.md. Web player built: lou-base r84 candidate serves the player page at the goggles root and adds /stream.mp4 fMP4 (H.265 hvc1 + AAC 8 kHz, minimp4 mux on the goggles, per-track fragment decode time fixing mixed-timescale tfdt), iPhone Safari ManagedMediaSource with no app or developer mode, in-page 503 retry; host harness ffprobes hvc1+mp4a and fully decodes, JS syntax checked, not hardware-confirmed, fall back r83/r82/r67, see docs/updates/UPDATE-2026-12-16-lou-base-r84-web-player.md. Android viewer v3 with audio candidate now lives in tools/cx10-usb-stream-mobile/android (connects to the r83+ `/stream.ts` MPEG-TS, TS demux + ADTS AAC decode to a low-latency AudioTrack, HTTP 404 on old firmware falls back to silent stream.h265 and says so; host tests and real-TS demux verified, APK signature verified, no apk attached, not hardware-confirmed), see docs/updates/UPDATE-2026-12-16-android-stream-audio.md. lou-base r85 candidate fixes USB Ethernet not returning after replug (S41 watchdog soft-rebinds the gadget to force re-enumeration) and the web player freezing ~10 s in (seek to live edge at lag >1.5 s, stall watchdog, 100 ms fMP4 fragment batching); host build/syntax/packaging verified, not hardware-confirmed, fall back r84/r83/r67, see docs/updates/UPDATE-2026-12-16-lou-base-r85-replug-web-stall.md. User hardware-reported huge muted delay and freeze-on-unmute in the iPhone web player: lou-base r86 candidate anchors video sample durations to real elapsed time (burst arrivals no longer inflate the timeline; simulation showed the old math +29% fast), silence-pads the audio track into A/V sync, and the page unmutes at the live edge and reconnects on sustained lag instead of seeking into a GOP; host build/simulation/packaging verified, not hardware-confirmed, fall back r85/r84/r67, see docs/updates/UPDATE-2026-12-17-lou-base-r86-web-delay-unmute.md. Android viewer v3 was hardware-reported with normal audio but video frozen on the first frame; v4 candidate fixes video feeding (coalesced TS payload delivery, drain + brief wait before feeding, bounded 1.5 s keyframe wait with auto-reconnect for a fresh keyframe, status-line diagnosis), host tests pass, APK not attached, not hardware-confirmed, see docs/updates/UPDATE-2026-12-16-android-v4-first-frame-freeze.md. The user hardware-screenshotted v4 stuck in SYN (ARP answered) over a mosaic stale frame; the v5 candidate fixes reconnects reusing fixed port 40000 / the same 4-tuple, whose SYNs the goggles' old socket drops with a challenge ACK (rotating ephemeral port, RST + fresh ISN on challenge ACK, surface cleared per session, NTB parameter offset fixed), host tests pass, APK not attached, not hardware-confirmed, see docs/updates/UPDATE-2026-12-17-android-v5-syn-stuck.md. The user hardware-reported v5 lost the picture; the v6 candidate assesses v5's lockCanvas() clear of the MediaCodec producer surface as breaking codec output, masks stale frames with a black overlay instead, and adds a first-frame watchdog naming no-data / no-AU / decoder-no-output, host tests pass, APK not attached, not hardware-confirmed, see docs/updates/UPDATE-2026-12-17-android-v6-picture-gone.md. The user hardware-reported v6 picture normal but no audio; the v7 candidate keeps the audio decoder across sessions, retries /stream.ts 30 s after a 404 fallback, reconnects at most twice on zero audio packets to retrigger cmd43, and names the stalled audio stage in the status line, host tests pass, APK not attached, not hardware-confirmed, see docs/updates/UPDATE-2026-12-17-android-v7-audio-missing.md. Android v8 candidate fixes the r85 Pad reconnect black-flash loop (~60 fps render cap, 4 s keyframe wait, last frame kept across reconnects), not hardware-confirmed, see docs/updates/UPDATE-2026-12-17-android-v8-reconnect-loop.md. Frame Mode port feasibility: upstream Frame Mode is Split / Whole / Whole Decode, with no frame skipping; the CX10's greyed-out Whole Decode is accurate (Wave5 V4L2 has no streamed decode, UI row hardcoded read-only). Whole needs kernel partial-AU support (20-35%, ~1-3 ms unmeasured benefit, conflicts with lou-base); Split is expected slower on the 60 Hz panel (upstream notes +8 to +16 ms for 100 fps on 60 Hz). Neither recommended, see docs/updates/UPDATE-2026-12-17-frame-mode-port-feasibility.md.
 r90 candidate makes the HUD refresh rate an option (DISPLAY > HUD refresh 2/5/10/20/60 Hz, default 10 as the r79 throttle; HUD+OSD update at that rate while flying, menu/gallery immediate, persisted); r89 outdoor test: HUD on 120 still stutters slightly more than 60, HUD off 120+LEAD smoothest. Also a read-only no-link/repeated-reboot watch tool source (tools/cx10-nolink-watch-pc-src zh/en, exe not attached: polls uptime/boot_id/kestrel pid/pairing/settings/link log every 5 s for 3 minutes, classifying whole reboot/kestrel restart/USB loss/stable no-link), candidate not hardware-confirmed, see docs/updates/UPDATE-2026-12-17-lou-base-r90-hud-refresh.md.
- 2026-12-17 Still recording after power-off vs no-link: [code check + watch v2](docs/updates/UPDATE-2026-12-17-recording-after-poweroff-nolink.md) (recording staying on is by design and does not gate linking in code; awaiting hardware log)
- 2026-12-17 Watch v3 verdict fixes per Dot: [v3](docs/updates/UPDATE-2026-12-17-nolink-watch-v3.md) (reboot across an SSH gap still verdicts with boot ID printed, growth only within the same file, only log events new after watch start count, event timeline vs noted power-off time; do not use v2, not hardware-confirmed)
- 2026-12-17 lou-base r91 candidate USB gallery: [r91](docs/updates/UPDATE-2026-12-17-lou-base-r91-usb-gallery.md) (SYSTEM > USB gallery, default OFF; ON switches the gadget to MTP-only so Explorer reads only the recordings folder, no write or delete, no other SD content visible, USB network pauses, OFF/reboot restores it; daemon source in tools/cx10-usb-gallery-mtp, host protocol test passing, not hardware-confirmed, fall back r90/r89/r67)
- 2026-12-17 lou-base r93 candidate USB gallery auto-OFF fix: [r93](docs/updates/UPDATE-2026-12-17-lou-base-r93-usb-gallery-autoff.md) (r92 ON fell back to OFF = start failed and rolled back; daemon survives host loss, GetObjectInfo layout fixed, stale cleanup, failing-step record, auto-test v2 captures FAIL_STEP, not hardware-confirmed, fall back r92/r90/r67)
- 2026-12-17 lou-base r94 candidate USB gallery Explorer/OFF-return fix: [r94](docs/updates/UPDATE-2026-12-17-lou-base-r94-usb-gallery-explorer-off.md) (r93 enumerated as WPD but Explorer showed no device and OFF was trapped by verify-once + marker; OFF never fails, single-write containers, FriendlyName, persistent /persist op log, auto-test v3 watches OFF return, not hardware-confirmed, fall back r93/r90/r67)
- 2026-12-17 lou-base r95 candidate USB gallery Explorer fix: [r95](docs/updates/UPDATE-2026-12-17-lou-base-r95-usb-gallery-explorer.md) (r94 test-v3 log proved OFF return + WPD enumeration but zero MTP ops reached the daemon; adds DeviceInterfaceGUID extended properties, fresh PID 0x0106/serial, D401/SetDevicePropValue, auto-test v4 PnP detail, not hardware-confirmed, fall back r94/r90/r67) [English version]
- 2026-12-17 lou-base r96 candidate USB gallery GetDeviceStatus fix: [r96](docs/updates/UPDATE-2026-12-17-lou-base-r96-usb-gallery-devicestatus.md) (r95 test-v4 log: PID_0106/WPD enumerated and OFF restored the network, but Explorer empty and zero MTP ops; correct GetDeviceStatus reply 04 00 01 20, MS OS DeviceInterfaceGUID ASCII encoding, auto-test v5 PresentOnly PnP while ON, not hardware-confirmed, fall back r95/r94/r90/r67) [English version]
- 2026-12-17 lou-base r97 candidate USB gallery fresh identity: [r97](docs/updates/UPDATE-2026-12-17-lou-base-r97-usb-gallery-identity.md) (r96 test-v5 log: PID_0106/WPD enumerated, GetDeviceStatus reply wrote OK, OFF restored the network, but Explorer empty and zero MTP ops; PID 0106 first enumerated with a garbled GUID that Windows may have cached, so switch to PID 0x0107 + new serial + bcdDevice to force an MS OS descriptor re-query, originals restored on OFF, auto-test v6 dumps registry DeviceInterfaceGUIDs, not hardware-confirmed, fall back r96/r95/r94/r90/r67) [English version]
- 2026-12-17 lou-base r99 candidate USB gallery copy fix: [r99](docs/updates/UPDATE-2026-12-17-lou-base-r99-usb-gallery-copy.md) (r98 test-v7 log: PID_0108/WPD, Explorer listed files, OFF restored network, but copy failed and the log tail was flooded by enumeration logging; bulk writes 64 KiB to 8 KiB, header with first chunk, advertise GetPartialObject/64, copy logging kept, fresh identity PID 0109, backup never overwritten, auto-test v8, not hardware-confirmed, fall back r98/r97/r96/r95/r94/r90/r67) [English version]
- 2026-12-17 lou-base r100 candidate USB gallery copy Dot fixes: [r100](docs/updates/UPDATE-2026-12-17-lou-base-r100-usb-gallery-copy-dot.md) (Dot 19:47: r99 first write 8192+12 was not an 8 KiB cap, small files also stuck at 0%, early EOF could answer OK short; first write incl. header <=8192, clamp to enumerated size, short send never OK, per-transaction expected/sent logging, fresh identity PID 010A, auto-test v9, not hardware-confirmed, fall back r99/r98/r97/r96/r95/r94/r90/r67) [English version]
- 2026-12-17 lou-base r101 candidate USB gallery auto-OFF fix: [r101](docs/updates/UPDATE-2026-12-17-lou-base-r101-usb-gallery-autoff.md) (r100 fell back OFF: PID 0x010A has a hex letter, configfs readback is lowercase 0x010a, case-sensitive verify always failed and rolled back; lowercase-normalised exact compare, fresh PID 010B, auto test v10, not hardware-confirmed, fall back r100/r99/r98/r97/r96/r95/r94/r90/r67)
- 2026-12-17 lou-base r102 candidate USB gallery auto-OFF root fix: [r102](docs/updates/UPDATE-2026-12-17-lou-base-r102-usb-gallery-bcd.md) (r101 still fell back OFF: bcdDevice 0x010B is not valid BCD, kernel refused the write, verify readback stayed 0x0618 and rolled back; bcdDevice now 0x0102, fresh PID 010C, auto test v11, not hardware-confirmed, fall back r101/r100/r99/r98/r97/r96/r95/r94/r90/r67)
- 2026-12-17 lou-base r103 candidate iPhone USB gallery: [r103](docs/updates/UPDATE-2026-12-17-lou-base-r103-usb-gallery-iphone.md) (r102 hardware-confirmed; iOS has no MTP host, adds an MSC virtual read-only FAT32 disk with only Gallery for the Files app, MTP+MSC composite, PID 010D, auto test v12, not hardware-confirmed, fall back r102/r90/r67)
- 2026-12-17 lou-base r105 candidate USB gallery Explorer-no-device fix: [r105](docs/updates/UPDATE-2026-12-17-lou-base-r105-usb-gallery-explorer.md) (r104 enumerated WPD+USBSTOR OK but Explorer showed no device; MSC daemon blocked in bulk read, GetMaxLUN unanswered; non-blocking CBW assembly + ep0 first + per-CBW log, PID 010F, auto test v14, not hardware-confirmed, fall back r104/r102/r90/r67)
- 2026-12-17 lou-base r107 candidate USB gallery Explorer-no-device fix: [r107](docs/updates/UPDATE-2026-12-17-lou-base-r107-usb-gallery-format-capacities.md) (r106 ep0 thread worked: GetMaxLUN write=1, INQUIRY OK, but Windows MSC READ FORMAT CAPACITIES 0x23 was refused, disk probe stopped, no disk/Explorer device, MTP only 4 probe ops; implements 0x23 in Linux f_mass_storage format + Dot 20:52 ready/sync fixes, PID 0111, auto test v16, not hardware-confirmed, fall back r106/r102/r90/r67)
- 2026-12-17 lou-base r108 candidate USB gallery Android-no-disk + replug fix: [r108](docs/updates/UPDATE-2026-12-17-lou-base-r108-usb-gallery-android-mbr.md) (r107 user-confirmed on iPhone/Windows, Xiaomi Pad 5 showed no disk; virtual disk was a superfloppy with no partition table, Android vold needs one to create a volume, now MBR partition 1 type 0x0C at sector 2048 + READ log LBA; replug needed OFF->ON, now ON watcher soft-reconnect/rebind + daemon session reset/UNIT ATTENTION, PID 0112, auto test v17, not hardware-confirmed, fall back r107/r102/r90/r67)
- 2026-12-17 lou-base r109 candidate USB gallery Pad 5 still-no-disk fix: [r109](docs/updates/UPDATE-2026-12-17-lou-base-r109-usb-gallery-pad5-cluster.md) (r108 user-confirmed replug fixed, Xiaomi Pad 5 still no disk, MBR was not the only cause; FAT32 cluster 64 KiB -> 8 KiB conventional geometry for Android vold/fsck_msdos, watcher no longer resets suspended + UDC state log, first-200-CBW log, PID 0113, auto test v18, not hardware-confirmed, fall back r108/r107/r102/r90/r67)
- 2026-12-17 lou-base r110 candidate USB gallery Pad 5 still-no-disk fix: [r110](docs/updates/UPDATE-2026-12-17-lou-base-r110-usb-gallery-pad5-alias.md) (FAT 8.3 aliases collapsing 223 files to 9 names is a confirmed defect now fixed, Pad causality unproven; Dot 21:53 corrected the trace host attribution, CBWs #1144-2140 are iPhone not Pad; unique aliases + reserved signature sectors + 1024 free clusters + per-session logging, PID 0114, auto test v19, not hardware-confirmed, fall back r109/r108/r107/r102/r90/r67)
- 2026-12-17 lou-base r111 candidate USB gallery Pad 5 still-no-disk fix: [r111](docs/updates/UPDATE-2026-12-17-lou-base-r111-usb-gallery-dotdot.md) (Dot 22:02 offline FAT contrast: same 223 files, r110 original failed only Gallery/.. cluster=2, r111 stores 0 and passes, one-byte image diff; Pad causality unproven; PID 0115, auto test v20, not hardware-confirmed, fall back r110/r109/r108/r107/r102/r90/r67)
- 2026-12-17 lou-base r112 candidate USB live PC latency/audio fix: [r112](docs/updates/UPDATE-2026-12-17-lou-base-r112-usb-live-pcr.md) (TS PCR on every picture, was keyframe-only starving VLC clock recovery; drop audio frames while audio PTS runs >256 ms ahead of wall clock; gallery same as r111 PID 0115, not hardware-confirmed, fall back r111/r110/r102/r90/r67)
- 2026-12-17 Android v14 goggles-matched HUD + Trick Score + hidden debug candidate: [v14](docs/updates/UPDATE-2026-12-17-android-v14-hud-match-tricks.md) (v13 worked on hardware but size/font/shading differed and Trick Score was missing; v14 uses the goggles canopy font atlas + canopy projection with no halo, draws tricks like view_tricks, needs goggles r115 packet v2, v1 firmware draws HUD only; UI is a status pill with tap-for-controls and long-press debug, not hardware-confirmed, fall back v13+r114/r113)
- 2026-12-17 Android v13 tablet-drawn HUD candidate + lou-base r113 source candidate: [v13/r113](docs/updates/UPDATE-2026-12-17-android-v13-tablet-hud.md) (v12 hardware-confirmed OK, audio slightly delayed but acceptable; HUD sent as TS private PID 0x102 with hud_v1 + BF grid + clock, tablet Canvas draws at ~10 Hz scheduled against rendered frame PTS, BF follows the goggles by default; old firmware keeps video/audio with HUD waiting. r113 firmware built (with trick recording), not hardware-confirmed, fall back Android v12 / r112)
- 2026-12-17 lou-base r113 candidate, trick score recording/replay: [r113](docs/updates/UPDATE-2026-12-17-lou-base-r113-trick-recording.md) (trick state + event ages in the telemetry sidecar; gallery playback, Export with HUD and PC HUD compose v5 replay popup/combo/flight card; Android v13 tablet-HUD TS PID 0x102 built into the same runtime, gallery same as r111 PID 0115, not hardware-confirmed, fall back r112/r111/r110/r102/r90/r67) [English version]
- 2026-12-17 lou-base r114 candidate, USB live / PC screen / USB gallery interlock: [r114](docs/updates/UPDATE-2026-12-17-lou-base-r114-usb-interlock.md) (turning one ON turns the others OFF, boot live+PC keeps live only, OFF restore audited per feature; runtime hash identical to r113, gallery same as r111 PID 0115, not hardware-confirmed, fall back r113/r112/r111/r102/r90/r67) [English version]
- 2026-12-17 lou-base r115 candidate, tablet HUD trick score: [r115](docs/updates/UPDATE-2026-12-17-lou-base-r115-live-hud-trick.md) (live HUD packet CX10HUD1 v2: 36-byte header unchanged, bytes 34-35 trick length, flags bit3, section after the clock, ages capped 15 s like the sidecar; Android v14+ draws popup/combo/flight card, v13 rejects v2 packets so its HUD does not draw, stay on r114- for v13; gallery same as r111 PID 0115, not hardware-confirmed, fall back r114/r113/r112/r111/r102/r90/r67) [English version]
- 2026-12-17 lou-base r116 candidate, USB network readiness gate: [r116](docs/updates/UPDATE-2026-12-17-lou-base-r116-usb-net-ready.md) (Dot 23:08 gap: gallery OFF is not network readiness; stop still returns 0 anti-trap but netstate separates restoring/ready/failed, and USB live / PC screen require net-ensure verifying links/UDC/identity/usb0/DHCP, refusing while not ready with gallery left OFF; gallery same as r111 PID 0115, not hardware-confirmed, fall back r115/r114/r113/r111) [English version]
- 2026-12-17 lou-base r117 candidate, USB live option rollback fix: [r117](docs/updates/UPDATE-2026-12-17-lou-base-r117-usb-live-rollback.md) (user 23:40; r116 gated every live turn-ON and any failed check rolled the option back, r117 gates only when gallery was on or its restore is pending, light address/DHCP repair without gadget teardown, identity must read back 0x0104, DHCP must be a live udhcpd, refusal toast names the reason; gallery same as r111 PID 0115, not hardware-confirmed, fall back r116/r115/r114/r113/r111) [English version]
- 2026-12-17 PC live one-click v5 VLC silent-audio fix candidate: [v5](docs/updates/UPDATE-2026-12-17-pc-stream-v5-vlc-audio.md) (r112 latency improved but PC still silent while Android v12 has sound on the same TS; audio PTS trails PCR by 128 ms and v4 zero caching made VLC drop it as late, v5 uses 300 ms caching plus a VLC log; PC tool only, firmware untouched, not hardware-confirmed, fall back v4)
- 2026-12-17 PC HUD live viewer candidate: [PC HUD](docs/updates/UPDATE-2026-12-17-pc-hud-live.md) (standalone player, no VLC: demuxes /stream.ts itself, embedded ffmpeg for video/audio, parses HUD PID 0x102 and draws canopy/ARENA/BF OSD with PC resources in the goggles layout, 1280x720@60, H/B/M/F keys, older firmware waits for HUD; trick score is not in the live packet and is not drawn, not hardware-confirmed, fall back PC stream v5)
- 2026-12-17 PC HUD live viewer v2 1080p candidate: [v2](docs/updates/UPDATE-2026-12-17-pc-hud-live-v2-1080.md) (defaults 1920x1080@60, R toggles 720; on the N3450 1366x768 panel 1080 is only downscaled with no quality gain at ~498 MB/s BGRA pipe, press R back to 720 if it stutters; HUD drawn 1:1 at the 1080 design size matching the goggles, frame buffer recycling, window fits the screen, parser accepts the r115 v2 packet so the HUD keeps drawing; 864p is upscaled with no extra detail, real 1080 needs air-unit 1080p60/100, not hardware-confirmed, fall back v1/PC stream v5) [English version]
- 2026-12-17 PC HUD live viewer v3 no-picture fix candidate: [v3](docs/updates/UPDATE-2026-12-17-pc-hud-live-v3-nopicture.md) (user reported no picture 23:52; v2's timeout-less HTTP + blocking Read hung on a static grey window when the goggles sent nothing or hardware decode produced no frames, v3 adds dial/header timeouts + cancel, first-frame/idle watchdog split nodata/noframe/stalled, automatic HW->SW->720 escalation when bytes flow with zero frames, status line shows RX/HW-SW/error and repaints without frames, ffmpeg stderr to log; no firmware change, not hardware-confirmed, fall back v2/PC stream v5) [English version]
- 2026-12-17 PC HUD live viewer v4 white-window fix candidate: [v4](docs/updates/UPDATE-2026-12-17-pc-hud-live-v4-white-window.md) (user screenshot 23:59: v3 window all white, not even placeholder/status; NULL background brush + unchecked StretchDIBits-only paint left a silent white client area when the blit drew nothing, v4 uses a black brush/WM_ERASEBKGND/FillRect black, DIB section + StretchBlt as the main path with StretchDIBits as a logged fallback, GDI text status while frameless, paint/blit results logged; no firmware change, not hardware-confirmed, fall back PC stream v5) [English version]
- 2026-12-18 PC HUD live viewer v5 "HUD but no picture" fix candidate: [v5](docs/updates/UPDATE-2026-12-18-pc-hud-live-v5-nobuffer.md) (user report 00:10, guessed 864p unsupported; actually -fflags nobuffer on the ffmpeg pipe TS input never finishes probing, zero frames/audio at 720/864/1080 alike while the Go HUD scanner still draws, and file-input tests miss it; v5 drops nobuffer, bounds probing with probesize/analyzeduration 1M, args as pure builders with a regression test, synthetic 1536x864@120 pipe verified 180 frames + audio; no firmware change, not hardware-confirmed, fall back PC stream v5 VLC) [English version]
- 2026-12-17 lou-base r106 candidate USB gallery Explorer-no-device fix: [r106](docs/updates/UPDATE-2026-12-17-lou-base-r106-usb-gallery-ep0-thread.md) (r105 enumerated WPD+USBSTOR OK with GUID registered but Explorer showed no device/disk; MTP zero ops with ep0 undrained all ON, MSC no GetMaxLUN/CBW; independent ep0 threads in both daemons + MTP bulk non-blocking per Dot 20:45, PID 0110, auto test v15, not hardware-confirmed, fall back r105/r102/r90/r67)
- 2026-12-17 lou-base r104 candidate USB gallery auto-OFF fix: [r104](docs/updates/UPDATE-2026-12-17-lou-base-r104-usb-gallery-msc-ready.md) (r103 fell back OFF, msc-daemon-ready fail: MSC descriptors split writes refused by FunctionFS; single write + short-read SCSI error, PID 010E, auto test v13, not hardware-confirmed, fall back r102/r90/r67)
- 2026-12-17 lou-base r98 candidate USB gallery endpoint fix: [r98](docs/updates/UPDATE-2026-12-17-lou-base-r98-usb-gallery-endpoints.md) (r97 test-v6 log: PID_0107/WPD, DeviceInterfaceGUIDs in registry, Explorer node appeared but opened empty, daemon still zero bulk ops; endpoints back to Android/uMTP 81/02/83, one-read containers, implicit session, idempotent OpenSession, 0x65 reply, fresh identity PID 0108 to avoid the cached empty instance, ON/OFF identity readback verify, auto-test v7, not hardware-confirmed, fall back r97/r96/r95/r94/r90/r67) [English version]
- 2026-12-17 lou-base r92 candidate USB gallery enumeration fix: [r92](docs/updates/UPDATE-2026-12-17-lou-base-r92-usb-gallery-fix.md) (r91 flashed and switched ON but no gallery device in Windows; step checks + state readback verification + soft_connect forced re-enumeration, daemon endpoints aligned with Android MTP, PC auto-test tool for PnP/SSH log/90 s enumeration watch, not hardware-confirmed, fall back r91/r90/r67)
- 2026-12-17 Android v12 candidate Pad 5 v11 queue-overflow fix: [v12](docs/updates/UPDATE-2026-12-17-android-v12-queue-overflow.md) (video 1536x864 AU 90 fps display 40-42 fps queue 524->1217 KB shed 0 overflow at 1535 KB peak session=11; all-tid0 stream so temporal shedding never fired; chunk batching, drain throttling, render shedding while queue deep, shed ceiling latched to keyframe, output fps / max-tid in status, not hardware-confirmed, fall back v8/v11)
- 2026-12-17 Android v15 candidate tablet recording: [v15](docs/updates/UPDATE-2026-12-17-android-v15-recording.md) (control-bar REC button, H.265+AAC muxed to MP4 under Movies/CX10 without re-encoding, no HUD burned in, full frame rate, keyframe start, SPS-parsed dimensions, audio PTS from TS, audio-track wait capped at 2 s, reconnect/mode change rolls segments, full writer queue stops recording instead of stalling live view; new RecordTimeline/HevcSps host tests pass, not hardware-confirmed, fall back v14) [English version]
- 2026-12-18 Android v16 candidate tablet recording fix: [v16](docs/updates/UPDATE-2026-12-18-android-v16-recording-fix.md) (user reported REC saved nothing and state was invisible; intra-refresh stream rarely emits mid-stream keyframes so v15 stayed armed forever with state only in the hidden debug panel; v16 auto-reconnects after 1.2 s armed to get a fresh keyframe, always-visible top-right recording banner (armed/REC time+size/saved name/failure), audio wait from arming, recorded AU AUD-strip + parameter-set prepend; new HevcAu host tests pass, not hardware-confirmed, fall back v15) [English version]
- 2026-12-18 Android v17 + PC HUD v6 selectable low-value HUD alarms candidate: [alarms](docs/updates/UPDATE-2026-12-18-hud-low-alarms-android-v17-pc-v6.md) (shared items/thresholds/hysteresis both ends; battery 3.50V and RC 30% on by default, MCS/goggles voltage/altitude selectable, PACK scaled by learned cells, valid metrics only so no false alarms, flashing red banner + 2s beep toggleable; Android control-bar dialog, PC A-key panel with arrows/space/S, settings persisted; no firmware change, needs r113+, not hardware-confirmed, fall back Android v16/PC v5) [English version]
- 2026-12-18 Android v18 record picture+HUD directly candidate: [v18](docs/updates/UPDATE-2026-12-18-android-v18-screen-hud-recording.md) (user asked to record the received picture plus the drawn HUD without waiting for the aircraft to arm; v18 starts on the button press with no arm/keyframe/reconnect wait, records black+HUD before link-up or while disarmed, and keeps recording across link-up/arming/replug/mode change without segmenting; PixelCopy picture plus the same HUD overlay/alarm banner composited via GL into an H.264 720p30+AAC MP4 under Movies/CX10, UI not recorded; audio never blocks the start, track layout waits at most 0.7 s, failures visible and live view wins; replaces the v15-v17 raw H.265 mux, new ScreenRecordClock host tests pass, not hardware-confirmed, fall back v17) [English version]
- 2026-12-18 PC HUD live viewer v7 stutter/reconnect-loop fix candidate: [v7](docs/updates/UPDATE-2026-12-18-pc-hud-live-v7-stutter.md) (user report 00:30: v6 has picture but very stuttery, feels like disconnect/reconnect; v6 defaulted 1080p60 at ~498 MB/s BGRA with no quality gain on the N3450 1366x768 panel, the tee queue filled and tore the session down, and escalation only ran with zero frames so it reconnected identically; v7 defaults 720p30 ~110 MB/s, R toggles resolution, T toggles 30/60 fps, tee queue bounded by 8 MiB bytes to absorb bursts, stall auto-degrades 1080->720->30fps->software decode with fast reconnect, overlay buffers reused to cut GC, fast_bilinear; no firmware change, not hardware-confirmed, fall back PC HUD v6/PC stream v5) [English version]
- 2026-12-18 PC HUD live viewer v8 AUTO resolution detection candidate: [v8](docs/updates/UPDATE-2026-12-18-pc-hud-live-v8-auto-resolution.md) (user asked whether the PC can detect the resolution itself; v8 defaults to AUTO, detecting the primary screen via GetSystemMetrics and the source size from the HEVC SPS in the TS, picking 1920x1080 only when the screen is at least 1920x1080 and the source is above 720p, otherwise 1280x720 -- the N3450 1366x768 panel stays 720p30, a 1080p monitor with 864p/1080p source gets 1080p HUD 1:1, a 720p source is never upscaled; air-unit mode changes re-evaluate and reconnect once only on a size flip, R cycles AUTO->720->1080->AUTO manual override, stall degrade sets manual 720 so AUTO cannot loop back, status line shows AUTO size and src source; no firmware change, host tests for the AUTO table/SPS parsing/split-SPS scan pass, not hardware-confirmed, fall back PC HUD v7) [English version]
- 2026-12-18 PC HUD live viewer v9 native decode candidate: [v9](docs/updates/UPDATE-2026-12-18-pc-hud-live-v9-native-decode.md) (user asked for native decode on PC; v8 AUTO scaled 864p to 720p or 1080p, v9 decodes at the native source size 1536x864/1920x1080/1280x720 with no ffmpeg scale filter, window letterboxes for display only, HUD drawn at native size; session pre-rolls buffering TS until the SPS is found, then starts decoders at native size and flushes the buffer -- no reconnect, no lost keyframe; no SPS (air unit not linked) starts scaled 720p and restarts once at native when it arrives, mode changes follow, source size is per-session; R cycles NATIVE->720->1080->NATIVE, status NATIVE size should equal src; native 864p30 ~159 MB/s is heavier than v8 720p so stall degrade drops to manual 720 instead of looping; also fixes Dot v8 SPS single-layer reserved_zero_2bits bit error, cross-checked with real libx265 SPS, and the per-packet 4 KiB scanner rescan, now incremental with 3-byte start codes; host tests incl. synthetic 640x360 native-decode integration pass, no firmware change, not hardware-confirmed, fall back PC HUD v8) [English version]
- 2026-12-18 PC HUD live viewer v10 flicker/huge-delay/no-sound fix candidate: [v10](docs/updates/UPDATE-2026-12-18-pc-hud-live-v10-flicker-delay-audio.md) (user reported v9 flickering, huge delay, no sound; one loop: v9 cleared the source size every session, a late SPS started scaled 720p then restarted at native and cleared again, as Dot's v9 review flagged; v10 remembers the source size and starts native immediately, same-size SPS never restarts, a genuine change restarts once without feeding the old decoder; paint fills only letterbox bars instead of blacking the whole client; tee queue 8 MiB -> 2 MiB, probing halved with -max_delay 0 / -flush_packets 1, buffered delay capped ~0.7 s; deeper audio queue, AUD counter and first-PCM log; overlay compositing under lock; host tests and synthetic 864p120 pipe drip test pass, no firmware change, not hardware-confirmed, fall back PC HUD v9) [English version]
- 2026-12-18 PC HUD live viewer v11 864p-showing-720 / ~1 s delay fix candidate: [v11](docs/updates/UPDATE-2026-12-18-pc-hud-live-v11-native-delay.md) (user reported v10 no longer flickers but delays ~1 s and shows 720 at 864p120; a video frame proves src1536x864 was detected and one stall had auto-degraded native to manual 720 permanently with the backlog never draining; v11 resyncs at the same native size on a first stall and only degrades on a repeat within 20 s with the reason in the status line, tee bound 2 MiB -> 768 KiB with 3 s startup grace, paint StretchDIBits directly with no full-frame DIB copy and GDI_ERROR checked, HW decode drops frames before hwdownload so only kept 30 fps are converted, probing 200k/100k with -thread_queue_size 4 and -fps_mode passthrough, 20 ms audio chunks; host tests and synthetic 864p120 pipe/drip tests pass, HW path not hardware-confirmed, no firmware change, fall back PC HUD v10) [English version]
- 2026-12-18 PC HUD live viewer v12 HUD-only no picture/no sound fix, native resolution + native frame rate, alarms default off candidate: [v12](docs/updates/UPDATE-2026-12-18-pc-hud-live-v12-native-fps.md) (user reported v11 HUD but no picture/sound and directed never drop resolution, use whatever resolution/frame rate comes in, alarms default off; cause: v11 probing 200k/100k can end before the first 128 ms audio PES and before a mid-GOP SPS so neither decoder identifies its stream, and explicit hwdownload after -hwaccel auto is not guaranteed a hardware frame/compatible format on the N3450 -- both flagged in Dot's v11 review; v12 restores 1M/1M probing, removes hwdownload back to the v10 graph, removes the fps drop filter and 30/60 cap so the source rate passes through, stalls resync at the same native size/rate and repeat stalls only switch HW->SW, never auto-dropping resolution or fps, all five alarms default OFF; host tests and synthetic 864p120 pipe test 240 native frames + audio PCM pass, native 120 fps BGRA ~635 MB/s load noted, not hardware-confirmed, fall back PC HUD v10) [English version]
- 2026-12-18 PC HUD live viewer v13 native 864p 41 fps software-decode stutter fix / GPU HW-decode auto-detect / crisp status line candidate: [v13](docs/updates/UPDATE-2026-12-18-pc-hud-live-v13-hw-decode.md) (user video status SW 41 fps not smooth at all, blurry status text, asked for GPU HW-decode auto-detection; cause: v12 converted every frame to BGRA ~637 MB/s and composited HUD per frame while the 60 Hz panel discarded half unseen, saturating the N3450 until the session stalled and HW decode dropped straight to software, ~41 fps HEVC 864p on that CPU; status text baked into the native overlay was nearest-neighbour downscaled blurry; v13 keeps native decode resolution and rate, auto-detects offered paths via ffmpeg -hwaccels and walks QSV->D3D11VA->DXVA2->software one stall at a time, caps only conversion at the detected panel refresh with the fps filter before format=bgra, composites HUD only on the shown frame, draws the status line with GDI ClearType at window resolution, shows decoder/present fps and actual path; host tests pass, not hardware-confirmed, fall back PC HUD v12) [English version]
- 2026-12-18 PC HUD live viewer v15 own-program HW decode candidate: [v15](docs/updates/UPDATE-2026-12-18-pc-hud-live-v15-hw-decode.md) (v14 external-VLC relay reported completely unusable, VLC no picture; user directed a program using hardware decode; v15 drops VLC, embedded ffmpeg HW-decodes in-process with own window + HUD compositing; fixes v13 QSV graph by pinning hwaccel_output_format per path and explicit hwdownload,format=nv12 before fps/format=bgra, auto-detect QSV->D3D11VA->DXVA2->SW; lag drops oldest TS to live edge, never reconnects, native resolution, alarms default off; host tests pass, not hardware-confirmed, fall back PC stream v5) [English version]
- 2026-12-18 PC HUD live viewer v16 fix v15 unusable lag candidate: [v16](docs/updates/UPDATE-2026-12-18-pc-hud-live-v16-display-pipeline.md) (user reported v15 so laggy it was unusable; the v15 log proves QSV decode produced frames but all 120 fps were downloaded as NV12 then converted to 864p60 BGRA plus GDI downscale, the N3450 fell behind and the queue dropped ~1.1 MiB every ~5.5 s; v16 keeps native decode resolution/rate and moves frame dropping/scaling before download, QSV via vpp_qsv GPU framerate+scale to screen size, D3D11VA/DXVA2/software fps-drop first, download/pipe/HUD/paint at display size shown as disp in the status line, not a decode downgrade; host tests pass, not hardware-confirmed, fall back v15) [English version]
- 2026-12-18 PC HUD live viewer v14 VLC streaming + HUD overlay candidate: [v14](docs/updates/UPDATE-2026-12-18-pc-hud-live-v14-vlc-hud.md) (user reported v13 still very stuttery with disconnect/reconnect and directed VLC-like streaming plus HUD drawing; v13 log proves the QSV filter graph was broken, fps before hwdownload made qsv frames unconvertible, zero frames, then D3D11VA/DXVA2/software produced only 47-64 frames per ~3 s session before stall-reconnect, over a dozen times until goggles nodata; root cause BGRA pipe + GDI software scaling saturated the N3450 and lag triggered reconnects; v14 hands picture+audio to installed VLC HW decode + GPU render + audio sync with the confirmed PC-stream-v5 flags, 300 ms cache, drop-late-frames, mpv/ffplay fallback auto-detected, embedded ffmpeg has no SDL2 output device, verified; this program connects once, relays TS over local HTTP, parses HUD PID 0x102 into a transparent click-through layered window tracked over the player video rect, crisp window-size status text; lag drops oldest TS to the live edge, never reconnects, native resolution/rate unchanged, alarms default off, embedded ffmpeg removed exe ~43 MB -> ~6 MB, requires VLC installed; host tests pass incl. relay integration, not hardware-confirmed, fall back PC HUD v13 or PC stream v5) [English version]
- 2026-12-18 lou-base r118 candidate, USB live / PC screen / USB gallery default OFF at boot: [r118](docs/updates/UPDATE-2026-12-18-lou-base-r118-usb-session-only.md) (user asked for all three to default OFF at every boot; verified r117 gallery already reset at app start but USB live and PC screen persisted ON across reboot, r118 forces all three OFF and flushes at app start before services read the settings, clearing any persisted ON, menu shows OFF, no listener starts, panel stays FPV, gadget stays NCM+ACM, manual turn-ON / interlock / r117 rollback fix kept, kernel/DTB/gallery daemon/PID 0115 unchanged; runtime cross-build, packaging assertions and installer go vet/test zh+en PASS, not hardware-confirmed, fall back r117) [English version]
- 2026-12-18 Android v20 Pad 5 screen streaming to the goggles candidate: [v20](docs/updates/UPDATE-2026-12-18-android-v20-screen-to-goggles.md) (approved by the user 19:48; new control-bar screen-to-goggles button, MediaProjection capture with GL letterbox preserving aspect, MediaCodec hardware H.265 1280x720@30 8 Mbps 1 s GOP, Annex-B pushed over TCP 192.168.3.1:8081 in the same shape as the PC screen tool, no goggles firmware change on r117; keyframes made self-contained with unified csd parameter sets, send queue drops unsent P-frames under backlog with peer-window/RTO retransmit, screen mode uses its own NCM link without touching the confirmed viewer session, starting it stops viewer and recording, static screen repeats a frame every 500 ms so the goggles 10 s idle timeout does not drop back to FPV; no audio, DRM content captures black as an Android limit; host tests pass incl. new ScreenSendTest, not hardware-confirmed, fall back v19) [English version]
- 2026-12-18 Air-unit bitrate-share 70% test candidate: [share70](docs/UPDATE-2026-12-18-air-share70-test.md) (user measured actual bitrate maxing at ~60% of the displayed cap at Max Bitrate 40 / Max Bandwidth 40, all modes, close range; source evidence kestrel-air target = throughput x 70% x 82% ~= 57.4%, this build changes only `KA_VIDEO_SHARE=70` to reach 70%, but at every MCS including negative MCS, was 35%/50%, so weak-signal falloff/blocks/latency jitter are the key risk; one-click deploy source tools/cx10-air-share70-deploy-pc-src zh+en, exe not included, Lite+ identity gate, pre-share70 backup never overwritten, trial run before replace, device-side size+md5 verification, `-rollback` to restore; A/B same scene 720p60/864p120 x Max BW 40/20 MHz measuring bitrate/MCS/latency/blocks/weak-signal, Max BW 20 MHz first per gee_h block-artifact suggestion; host tests 556 checks pass, not deployed/flown on hardware, roll back immediately if worse) [English version]
- 2026-12-18 fpvOS #63 rebased to next c3348ee: [pr63](docs/updates/UPDATE-2026-12-18-fpvos-pr63-rebase.md) (CX10 experimental board target rebased with zero conflicts, new head `9a54b5f2`, 5 commits, 0 behind, picking up kestrel-gnd pin `016c0eb1` with gnd401 keys #43 + unified MP4 #52; config succeeds, all 58 defconfig symbols land, 59 board host checks pass, backend C syntax-only and shell `bash -n` pass; exact head not on hardware, colour garble unresolved, full build/.fwu not done, Open8030 ascent-f401 profile still missing, still experimental, not claimed usable) [English version]
- 2026-12-19 120->60 pacing baseline bench + one-click capture tool candidate: [pacing](docs/updates/UPDATE-2026-12-19-pacing-capture-tool.md) (Dot option 3: measure arrival/decode/present timing for the 864p120 live stutter before any pacing change, no firmware/bitrate/DVR/radio change, independent from #50 and share70; bench sheet fixes Max BW 20 MHz, HUD redraw 10 Hz, USB features OFF, same pan scene, 20 s segments 720p60/864p60/864p120/864p120 repeat, reading guide in [baseline](docs/updates/UPDATE-2026-12-19-pacing-baseline.md); one-click tool source tools/cx10-pacing-capture-pc-src zh+en plus the Python analyzer, exe/zip not included, preflight SSH evidence log of model/uptime/ps/cmdline, first-class stop when the running r117-class build was not started with `--trace-dir` (no req written, nothing restarted or flashed), /tmp req probe only on an inconclusive scan with stale-file guard, downloads validated against remote stat + 56-byte record alignment, embedded analyzer byte-identical to the Python one; host vet/test both tags pass, candidate not hardware-confirmed, first run will most likely produce only the evidence log, a trace-enabled candidate build is a pending user decision) [English version]
