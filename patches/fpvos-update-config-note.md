# fpvos-update Config.in choice + flasher gaps for ascent-f401

DRAFT — host-side only, NOT verified on hardware, DO NOT APPLY DIRECTLY.
草稿、主機端、待實機 GPT 驗證、不可直接套用。
Upstream reference: fpvOS commit `61f4aaa` (`~/workspace/fpvOS-upstream`,
read-only). No U-Boot password bypass, no brute force, no USB RAM/download-mode
entry. Do not claim anything here is flashable or verified.

## 1. `br-external/package/fpvos-update/Config.in` — the choice entry to add

File: `br-external/package/fpvos-update/Config.in`, inside the
`choice` / `prompt "Updater board backend"` block (under
`if BR2_PACKAGE_FPVOS_UPDATE`). Insert immediately after the
`BR2_PACKAGE_FPVOS_UPDATE_ASCENT_VRX` entry (the first entry in the choice),
before `BR2_PACKAGE_FPVOS_UPDATE_ASCENT_LITE`. Exact text, mirroring the
ASCENT_VRX entry's shape:

```kconfig
config BR2_PACKAGE_FPVOS_UPDATE_ASCENT_F401
	bool "Caddx Ascent Goggles CX10 NAND (Gnd401, AR9311)"
	depends on BR2_FPVOS_BOARD_ASCENT_F401
	help
	  Fixed NAND layout, readback and rollback, clean-mode selection and
	  original vendor kernel/DTB restoration for Gnd401. DRAFT: layout
	  numbers match the CX10 18.21.17 image list but the live GPT has
	  not been read yet; do not install until it is verified.
```

Notes:

- The `depends on BR2_FPVOS_BOARD_ASCENT_F401` line is what ties the backend
  to the new Kconfig symbol from `kconfig-ascent-f401.patch` — the choice
  entry must not land before that symbol exists.
- The `choice` is exclusive (one backend per build), so no other change to
  `Config.in` is needed.
- `board-401/ascentf401_defconfig` already sets
  `BR2_PACKAGE_FPVOS_UPDATE_ASCENT_F401=y` (and `BR2_PACKAGE_FPVOS_UPDATE=y`).

## 2. `br-external/package/fpvos-update/fpvos-update.mk` — the two registrations

`Config.in` alone does not wire the backend in. Two `ifeq` blocks in
`fpvos-update.mk` must gain an `ASCENT_F401` case (both mirror the existing
`ASCENT_VRX` blocks exactly):

### 2a. Board selection (near the top, after the `ASCENT_VRX` block)

```make
ifeq ($(BR2_PACKAGE_FPVOS_UPDATE_ASCENT_VRX),y)
FPVOS_UPDATE_BOARD = ascent-vrx
endif
```

add directly after it:

```make
ifeq ($(BR2_PACKAGE_FPVOS_UPDATE_ASCENT_F401),y)
FPVOS_UPDATE_BOARD = ascent-f401
endif
```

This sets `FPVOS_UPDATE_PROFILE` to
`backends/ascent-f401/profile.json` and `FPVOS_UPDATE_BOARD_SRCS` to the
forked `bootstrap.c` / `images.c`, and makes `FPVOS_UPDATE_INSTALL_BOOTSTRAP_CMDS`
install `backends/ascent-f401/bootstrap.sh` as `fpvos-ascent-f401-bootstrap.sh`.

### 2b. Backend include (bottom of the file, after the `ascent-vrx` include)

```make
ifeq ($(BR2_PACKAGE_FPVOS_UPDATE_ASCENT_VRX),y)
include $(FPVOS_UPDATE_SITE)/backends/ascent-vrx/backend.mk
endif
```

add directly after it:

```make
ifeq ($(BR2_PACKAGE_FPVOS_UPDATE_ASCENT_F401),y)
include $(FPVOS_UPDATE_SITE)/backends/ascent-f401/backend.mk
endif
```

Notes:

- Unlike the P1 backends (`p1-air`, `p1-goggle`, `p1-gnd`, `p1-aio`,
  `skyzone-steadydigital`), the VRX backend adds **no** `host-dtc`
  dependency, and this fork needs none either (it generates no DTB at build
  time) — so no `FPVOS_UPDATE_DEPENDENCIES += host-dtc` line.
- Contrast with `p1-goggle`: its `backend.mk` is a one-line include of
  `../p1-air/backend.mk` plus `config.h`/`#include` sharing. The `ascent-f401`
  fork does **not** do that — it is a full standalone copy of `ascent-vrx`,
  because the VRX backend has no shared-include pattern to reuse, and the
  CX10 differences (model string, `BOARD_TYPE`, DTB name) live inside the
  files themselves.

## 3. Flasher side (`fpvOS_flasher/devices/`) — what is still missing

Nothing in the flasher repo was modified (read-only reference). To support
`ascent-f401`, the flasher would need a new fpvOS-side device entry. What is
known, what is not:

### 3a. New fpvOS-side device (mirrors `devices/fpvos-ar9311.js`)

A new file, e.g. `devices/fpvos-ascent-f401.js`, plus registration in
`devices/index.js` (`PROFILES` array, next to `FPVOS_AR9311`), mirroring
`FPVOS_AR9311` with these CX10 values (all from `board-401/profile.json`):

| field | VRX (`fpvos-ar9311.js`) | CX10 (from `board-401/profile.json`) |
|---|---|---|
| `parseFpvosBundle` board | `485` | `401` |
| `boardName` | `'fpvOS AR9311 / Gnd485'` | `'fpvOS AR9311 / Gnd401'` (proposed) |
| `maxSize` | `21757952` | `23462400` (= `bundle_limits[0]`) |
| `names` | `['kernel.img', 'ascent-gnd485.dtb', 'rootfs.cpio.uboot']` | `['kernel.img', 'ascent-f401.dtb', 'rootfs.cpio.uboot']` |
| `limits` | `[0x600000, 0x60000, 0x1000000]` | `[0x600000, 0x60000, 0x1000000]` (same numbers; `limits` in profile.json are `[6291456,393216,16777216]`) |
| `restore` | `true` | `true` (restore sources `kernel.before.bin` / `dtb.before.bin` exist in profile) |
| `matches` hardware | `'Gnd485'` | `'Gnd401'` |
| `matches` serial | `'fpvos-ar9311'` | `'fpvos-ascent-f401'` |
| `matches` name | `'fpvOS updater'` / `'fpvOS AR9311 updater'` | Same two strings — `profile.json` keeps `legacy_service` `"fpvOS AR9311 updater"`, so the name match can stay as-is; **unverified** what the live CX10 updater actually reports |
| USB | `[{1d6b:0104}, {4152:8030}, {1d6b:8030}]` | `1d6b:0104` confirmed by profile `usb_identity`; the two bridge-mode IDs (`4152:8030`, `1d6b:8030`) are shared AR9311/fpvOS_usb values, kept as a proposal — **unverified** on CX10 |
| `bundleForBoard(b, …)` board | `485` | `401` |
| device `id` / `name` | `'fpvos-ar9311'` / `'Ascent VRX · fpvOS'` | e.g. `'fpvos-ascent-f401'` / `'Ascent Goggles CX10 · fpvOS'` (proposed) |
| `.fwu` pattern | `/\.fwu$/i` | Same (shared `fpvos-bundle.js` `FPVOSUP1` envelope; `bundleForBoard` + `parseBundle` take the board policy as a parameter, so no change to `fpvos-bundle.js` itself is needed) |

The transport/stages (`ASCENT_TRANSPORT`, `FPVOS_PREPARE`, `FPVOS_TRANSFER`,
`FPVOS_INSTALL`, `FPVOS_REBOOT_VERIFY`, `SEND_LOCATION`) are shared with the
VRX fpvOS device and can be reused unchanged — they are not VRX-specific.

### 3b. Stock-side device (mirrors `devices/ascent-vrx.js`) — NOT writable yet

A stock-CX10 flasher entry (for "return to stock" from a Caddx image, and for
the unlock/clean flow) cannot be drafted from evidence available now. Missing,
do not invent:

- CX10 stock USB identity strings: stock clean mode is `1D6E:0101` (known),
  but the stock info `name` / `firmware` / `hardware` strings (VRX uses
  `Ascent_VRX`, `Ascent_G_Gnd_…`, `FPV-Ascent-Gnd-485-V…`) are **unconfirmed**
  for CX10. Do not guess `Ascent_G_Gnd_18_21_17` or a `Gnd-401` hardware
  string.
- CX10 ASW board number (VRX requires board `5`) — **unconfirmed**.
- CX10 stock RSA public key — **unconfirmed**. The VRX key in `ascent-vrx.js`
  is explicitly VRX-only ("This key belongs to standard VRX only"); it must
  not be copied to a CX10 entry.
- Whether the CX10 stock updater accepts the same unlock/clean script flow
  (`stages/vrx-unlock.js`, `stages/ascent.js`) — **unconfirmed**.
- The `stock-root` SHA-256 the flasher uses to pick the right Caddx image for
  a return to stock can only be computed from a live CX10 stock bank.

### 3c. `.fwu` packaging对照

- The `.fwu` format itself needs no CX10 change: `fpvos-bundle.js`
  (`parseFpvosBundle` / `bundleForBoard`) is board-parameterised; only the
  policy values in §3a differ.
- The restore-bundle path (`tools/fpvos-update --vendor-restore` in the
  upstream tree) produces a kind-1 bundle from live `kernel.before.bin` /
  `dtb.before.bin` backups; those backups only exist after a real install
  has run, so no CX10 restore bundle can be produced on host.
- `bundle_limits` `[23462400, 512]` caps the install bundle at 23,462,400
  bytes; the restore capacity is `512 + limits[0] + limits[1]` per
  `fpvos-bundle.js` — same formula, CX10 numbers.

## 4. Gaps this note does NOT close (see also the two patch files)

- `need_native_runtime` hash: `br-external/package/kestrel-native/runtime.hash`
  has only `ascent` and `p1goggle` lines — no `ascent-f401` entry. The
  `build.sh` patch calls `need_native_runtime ascent`; either pin an
  `ascent-f401` runtime or confirm the `ascent` runtime is valid for CX10.
- Open8030 `profiles/ascent-f401.c` does not exist (see
  `../INTEGRATION.md` §3 blocker 1); `ascentf401_defconfig` cannot configure
  without it.
- `board/ascent-f401/` (DTS, `radio.json`, overlays, `post-image.sh`) still
  lives only as `board-401/` in this repo; it has not been moved into the
  upstream tree.
- Kconfig placement is fixed by `kconfig-ascent-f401.patch` (between
  `ASCENT_VRX` and `P1_AIR`); the `Config.in` choice placement above is the
  matching position (right after the `ASCENT_VRX` choice entry).
