# Ascent Lite+ full image with audio (Web / official Flasher)

Candidate build, not yet hardware-confirmed. fpvOS beta1 image with the
audio kestrel-air integrated (cmd43 enable, G.726LE 24 kbps, fmt3; goggles
r58 decode into recordings). Audio works on Lite+ only (board 472, has a
microphone); Lite has no microphone.

## Which file
- Stock 18.21.17 -> Ascent_H_Sky_18_21_17.img
- Stock 18.21.18 -> Ascent_H_Sky_18_21_18.img
Do not rename the file.

## Flashing
1. Antennas fitted, battery power, upgrade cable to PC, close anything holding the COM port.
2. Official Caddx Flasher: Ascent Lite+ profile -> CHOOSE A LOCAL FILE -> pick the .img.
   Or fpvOS WebFlasher (https://gehee.github.io/fpvOS_flasher/): Connect -> drop the .img -> Flash.
3. Do not cut power or unplug while flashing; wait for reboot.
4. Goggles in Open8030 mode, confirm picture; DVR audio ON, record 30 s speaking, confirm sound.

## Host verification
- ASW header board 3, version 18.21.17/18, payload CRC32 recomputed, size 16,954,273 bytes (same as base).
- boot/env/kernel/rootfs sections byte-identical to the fpvOS beta1 base; only the fpv (usrdata) section rebuilt, containing kestrel-air 124,972 bytes, mode 755, SHA-256 6f3eb89d...a630 (the hardware-confirmed audio binary), round-trip extraction identical.
- No RSA signature field exists in ASW (CRC32 only, recomputed); same structure as the previously hardware-flashed version-byte images.
- 17 SHA-256 647636de10d8dc0afe3fa0a31c5f505f9df65a224b5b59404d251f7a9d6994a1
- 18 SHA-256 569e4070ce256f8930ffb24bac59b84c03477dede5ddea9ecda1f075c723bee5

## Risk / rollback
- Not hardware-confirmed: bench-test first, do not fly it. Wrong-version file is rejected (status -6) without writing.
- Rollback: fpvOS Flasher "Switch to stock firmware", or reflash the stock image; to disable audio only, deploy the original kestrel-air with the rollback tool.
