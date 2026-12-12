# fpvos-update backend draft: `ascent-f401` (Caddx Ascent Goggles CX10, Gnd401)

DRAFT — host-side only, NOT verified on hardware, DO NOT APPLY DIRECTLY.
草稿、主機端、待實機 GPT 驗證、不可直接套用。
Upstream reference: fpvOS commit `61f4aaa`, forked from
`br-external/package/fpvos-update/backends/ascent-vrx/` (read-only reference;
`~/workspace/fpvOS-upstream` was not modified).
No U-Boot password bypass, no brute force, no USB RAM/download-mode entry.
Do not claim this backend can install anything until a live CX10 GPT read
confirms the layout (see "Layout" below).

## What this is

A complete fork of the `ascent-vrx` updater backend, re-targeted at Board 401
(CX10 / F401 V2.0, AR9311). It is the backend that
`BR2_PACKAGE_FPVOS_UPDATE_ASCENT_F401` (see `../fpvos-update-config-note.md`)
would select. It only becomes usable once the Kconfig symbol, the
`ascentf401_defconfig`, the Open8030 `profiles/ascent-f401.c`, and the
`fpvos-update.mk` registration (also in the config note) all land.

## Layout — numbers match, proof does not exist yet

`layout.h` and `nand.c` keep the VRX offsets/sizes **unchanged**:

| region | offset | size |
|---|---|---|
| kernel | `0xb40000` | `0x600000` (6 MiB) |
| dtb | `0x1140000` | `0x60000` (384 KiB) |
| userapp0 | `0x11a0000` | `0x1500000` (21 MiB) |
| userapp1 | `0x26a0000` | `0x1500000` (21 MiB) |

These are numerically identical to the CX10 18.21.17 image list — but an
image-list offset is **not** proof of the live GPT. `ar9311_stock_bank()` in
`layout.h` decides the stock bank by reading the two GPT records from live
NAND; until a live CX10 GPT read confirms those entries, **do not claim this
backend can install**. The GPT check, the generation/conflict rules, and the
`found != 15 || active not in {1,2}` rejection are all unchanged shared logic.

## Per-file: changed / unchanged

| file | changed | unchanged / notes |
|---|---|---|
| `backend.mk` | comment `Gnd485` → `Gnd401`; paths `backends/ascent-vrx/` → `backends/ascent-f401/` (2×) | Build/install commands identical. No `host-dtc` dep added (the VRX backend has none; this fork generates no DTB at build time). |
| `bootstrap-ram.sh` | USB product `'Ascent VRX - fpvOS [bootstrap]'` → `'Ascent Goggles CX10 - fpvOS [bootstrap]'`; serial `fpvos-ar9311` → `fpvos-ascent-f401` (set + verify, 2×) | VID:PID `0x1d6b:0x0104` kept — matches `profile.json` `usb_identity` `["1d6b","0104","fpvos-ascent-f401"]`. GPIO 9/10 kept — CX10 stock `run.sh` confirms USB GPIO9/10. Process-kill list kept verbatim but flagged: `ar_fpv_upgrade` confirmed in CX10 stock `run.sh`, `ar_ldy_gnd` is present in CX10 stock userapp (keys binary); `GlassesUI` / `daemon_sdio` are **not confirmed** on CX10 — verify with a live `ps` before trusting the list. |
| `bootstrap.c` | Error string `supported stock Gnd485 runtime` → `Gnd401` | All entry-gate logic unchanged (stock-clean hook, tmpfs `/tmp`, `/usrdata/fpvos-update` path). |
| `bootstrap.sh` | Nothing (only the draft header added) | Stock-clean-hook logic is shared. CX10 stock DTB `bootargs` confirms `flagfile=/usrdata/sirius-clean-system-flag`, which this script relies on. |
| `images.c` | Comment `Gnd485` → `Gnd401`; DTB compatible `"caddx,ascent-gnd485"` → `"caddx,ascent-f401"` (matches `board-401/dts/ascent-f401.dts`) | OTRA/uImage load addresses (`0x20200000` / `0x200a0000`) are shared AR9311 logic, kept — no CX10 evidence either way; **unverified for CX10**. |
| `layout.h` | Nothing except the draft header + layout warning comment | `offsets[]`/`sizes[]` and the whole GPT-decoding logic are byte-identical to VRX. See "Layout" above. |
| `nand.c` | Header comment `Gnd485` → `Gnd401`; fpvOS model `"Caddx Ascent Gnd485 (AR9311)"` → `"Caddx Ascent Goggles F401 V2.0 (CX10)"` (from `board-401/dts/ascent-f401.dts`); `BOARD_TYPE=Gnd485` → `BOARD_TYPE=Gnd`; `ascent-gnd485.dtb` → `ascent-f401.dtb` (3×); stderr strings `Gnd485 …` → `Gnd401 …` (2×) | `parts[]` offsets/sizes, `stock_mtd_prefix`, GPT layout logic, `stock_root()` vendor offsets, OTRA/UBI handling, and the `fpvos,ar9311-partitions` DTB-marker check are all unchanged. Open questions (also in the file header): (1) the fpvOS model string must match the DTS actually built; (2) `BOARD_TYPE=Gnd` is what CX10 18.21.17 `app.version` literally says — but it is a **weaker discriminator** than `Gnd485`, so verify on live hardware that no other Gnd board shares it before trusting the gate; (3) `stock_mtd_prefix` is kept verbatim, yet CX10 stock DTB `bootargs` carries **no** `mtdparts` string, so whether live `/proc/cmdline` contains this exact map is **unverified** — needs a live read; (4) the `fpvos,ar9311-partitions` marker check is kept because `board-401` DTS declares that compatible. |
| `profile.json` | **Byte-identical to `board-401/profile.json`** — `board_id` 401, `hardware` `Gnd401`, `names` `["kernel.img","ascent-f401.dtb","rootfs.cpio.uboot"]`, `limits` `[6291456,393216,16777216]`, `counts` `[3,0]`, `bundle_limits` `[23462400,512]`, `restore_sources` `[]`, `usb_identity` `["1d6b","0104","fpvos-ascent-f401"]` | JSON cannot carry a header comment, so the draft notice for this file lives here. Note the two legacy fields are **shared AR9311 strings kept deliberately**: `legacy_service` `"fpvOS AR9311 updater"` and `legacy_destination` `"/tmp/pc/fpvos-ar9311"` — they come from `board-401/profile.json` unchanged and are not VRX-specific. Differences vs VRX profile: `counts` `[3,0]` (VRX `[3,2]`), `bundle_limits` `[23462400,512]` (VRX `[21757952,6685184]`), `restore_sources` `[]` — no vendor-restore bundle until the real GPT is verified (E1), as on SteadyDigital. (First draft listed the VRX restore sources with `counts[1]=0`; `board_profile.py` rejects that combination, caught by the first full Buildroot compile 2026-12-11.) |
| `stock-root.h` | Header comment `Gnd485` → `Gnd401`; `Caddx VRX image` → `Caddx CX10 image` | UBI/SquashFS extraction logic is shared and unchanged. |
| `update-helper` | fpvOS model `'Caddx Ascent Gnd485 (AR9311)'` → `'Caddx Ascent Goggles F401 V2.0 (CX10)'` | All mount/quiesce/clean/verify/install/reboot logic is shared and unchanged. |

## String sweep

Every occurrence of `VRX`, `Gnd485`, `485`, `ascent-vrx` in the forked files was
checked. Product-related ones were changed (listed above); shared-logic ones
were kept and are noted per file. Verified by script after generation: no
`VRX` / `Gnd485` / `ascent-vrx` / `fpvos-ar9311` remains in the code of any
forked file (provenance mentions in draft headers and this README excepted).
`profile.json` is excluded from that sweep because it is byte-identical to
`board-401/profile.json` by design (see its row above).

## Do NOT do before verification

- Do not apply these files to the upstream tree, build from them, or flash
  anything with them.
- Do not claim the CX10 layout is verified, installable, or restorable.
- Do not "fix" the open questions by copying VRX or P1 values: the three
  hardware conflicts (GM8827C I2C bus/address, PDWN GPIO20 vs GPIO68, GPIO65
  MPU CS vs ADV7280_INT) are still unresolved, and `stock_mtd_prefix` /
  `BOARD_TYPE=Gnd` / the bootstrap process list still need live reads.
- Do not touch U-Boot password, brute-force, or USB RAM/download-mode entry
  work to unblock this — none of that is in this draft, by design.

## Verification checklist (live hardware, read-only first)

1. Read live GPT records from NAND (the two records `layout.h` reads) and
   compare offsets/sizes/bank selection with the table above.
2. Read live `/proc/cmdline` on stock 18.21.17 and compare with
   `stock_mtd_prefix` in `nand.c`.
3. Confirm `BOARD_TYPE=Gnd` is a sufficient gate (live `/etc/app.version`).
4. Confirm the bootstrap process list with a live `ps` (esp. `GlassesUI`,
   `daemon_sdio`).
5. Confirm the fpvOS DTB `model` string matches what `update-helper` and
   `nand.c` check once the real DTS is built.
