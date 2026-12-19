# Android v25 — HEVC encoder parameter fallback + full stack traces

Date: 2026-12-19

## Field evidence (v24 log, Pad 5)

- 20:37:09.192 screen link SYN, ARP replied, rx=1
- 20:37:09.193 connected to 192.168.3.1:8081, pushing
- 20:37:09.236 start failure: IllegalArgumentException (43 ms later)
- 20:37:09.277 stopped, back to viewer

The exception is synchronous inside `ScreenStreamer.start()`, before the
"螢幕串流啟動中" status: the vendor HEVC encoder rejected one of the
optional MediaFormat keys in `configure()` (KEY_LOW_LATENCY /
KEY_REPEAT_PREVIOUS_FRAME_AFTER / BITRATE_MODE_VBR are not supported by
every encoder; configure throws IllegalArgumentException for unsupported
parameters). Network, interlock and 8081 service are proven good by the
log (ARP replied, TCP connected).

## Changes

- Encoder degradation ladder: full → no-low-latency → minimal
  (no low-latency/repeat/VBR). Each rejection is logged with the full
  stack trace and the next combination is tried; the accepted
  combination is shown in the encoder status line.
- `MediaProjection.registerCallback` now gets a real Handler instead
  of null (some Android versions reject null).
- Full stack traces in diagnostics: start failure, capture init, GL
  draw, drain loop. Previously only the exception class name showed.
- Start failure no longer auto-restores the viewer over the latched
  diagnostic (`stopSilently`); v24 log showed the restore overwriting
  the failure 40 ms later.
- versionCode 25. Spectator path unchanged.

## Verify

- Host tests all pass (AnnexB, NCM/TCP, TS, LoadShedder, HUD,
  ScreenRecordClock, HevcSps, HudAlarm, ScreenSend, DiagLog).
- APK badging versionCode 25, apksigner verify passed in build script.
- Not yet hardware-confirmed. If the minimal combination is the one
  accepted, static-screen repeat is lost: a fully static screen may
  hit the goggles' 10 s idle timeout; moving content is unaffected.

APK: `cx10-usb-stream-android-v25.apk`, 324,287 bytes,
SHA-256 `6829e003a1d839a3b835e100a6d14100f00adec00a26fb85de455304d978d3fc`.
Delivered directly, not via DUMP.
