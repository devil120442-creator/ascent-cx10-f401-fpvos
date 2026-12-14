# Air-unit audio firmware (Ascent Lite+ / fpvOS)

This is **audio firmware deployed onto an air unit already running fpvOS**,
not a full flash image (.img). Flash fpvOS first (one-click air flash tool
or the official Flasher), then deploy this package to get recording audio.
Lite+ only (board 472, has the microphone); Lite has no microphone.

## Contents

- `kestrel-air-audio.bin` — audio-enabled kestrel-air (ARM softfp, 124,972 bytes,
  SHA-256 `6f3eb89d12c3eae9d538302a32d3126bbc3c33830ea53a6412ddc4ae4929a630`).
  On cmd43 it captures the mic, encodes G.726LE 24 kbps, sends fmt3 packets;
  goggles r58 decodes into the recording, both STOCK/Open8030, all resolutions.
- `cx10-air-audio-deploy-v4-en.exe` — English one-click deploy tool,
  SHA-256 `35b36f801e6d933627805fa80641473a11e2a867db5be1b384b14f0909279646`.
  The binary above is embedded; no need to handle the .bin separately.
- `cx10-air-audio-deploy-v4.exe` — Chinese version,
  SHA-256 `42af8319556bc8b8b4951feb2c9202a17f4aa5c2cb1e52ac7bdce70fa9fb11b2`.

v4 fix: board check now trusts the serial identity (cmd60, FPV-Ascent-Sky-472);
an empty truncated SSH board read no longer blocks deployment, while a
conflicting SSH board still aborts without writing. The tool trial-runs the
binary from /tmp (--help) before replacing, and backs up the original as
`kestrel-air.orig-phase2`.

## Usage

1. Power the Lite+, antennas fitted, flashing cable to PC, close the Flasher.
2. Double-click the English exe (Chinese users: the non-en exe).
3. The tool auto-switches to network mode, SSHes in, uploads, trial-runs,
   backs up, replaces, reboots and verifies.
4. Confirm video in Open8030, DVR audio ON, record 30 s speaking, check the SD file.

Rollback: `cx10-air-audio-rollback-v2.exe` restores the original kestrel-air.
Audio was hardware-confirmed correct on 2026-12-15; the v4 tool itself is not yet hardware-verified.
