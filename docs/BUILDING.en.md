# Building CX10 firmware yourself (lou-base r118)

[中文版](BUILDING.md) | English

> Bottom line: **clone this repo, supply two input files, and you can
> pack the r118 `.fwu` directly** — no private directories, no
> network. The two inputs (r117 base `.fwu`, r118 runtime squashfs)
> are not committed; why, and how to get them, is below. That is a
> deliberate boundary, not an omission. The stock first-install
> bootstrap is likewise not public (last section): public installers
> only work on goggles already running fpvOS.

## One-command pack (once inputs are ready)

```sh
python3 lou-base/build-r118.py \
  --base-fwu fpvos-cx10-lou-base-r117.fwu \
  --runtime  runtime-rebase-r118.squashfs \
  --out      fpvos-cx10-lou-base-r118.fwu
```

- Python 3 standard library only. The script verifies before
  writing: pinned base hash, `.fwu` header/CRC/per-part SHA-256,
  rootfs markers (open8030.json, USB MAC, gallery
  `CX10-GALLERY-R111`), runtime is squashfs and differs from the
  base, partition limit 21,757,952 bytes. Any failure stops it
  with no output.
- Reproducible: gzip mtime 0, uImage timestamp from
  `SOURCE_DATE_EPOCH` / `--timestamp` (default 0). Identical
  inputs give a byte-identical output. The historical r118 used
  the wall clock, so the default output hash differs from the
  historical file while the content parts are identical; pass
  `--timestamp <original>` to match it.
- Full input/pin manifest: `lou-base/BUILD-INPUTS-r118.json`.
- The historical `lou-base/make-lou-base-r118.py` stays as the work
  record; it hard-codes private paths and will not run from a
  fresh clone. Do not build with it.

## Input 1: r117 base `.fwu`

- File: `fpvos-cx10-lou-base-r117.fwu`
- SHA-256 pin: `fe0999cee109691abecc1c60e36e2f53a46b95de2de2c56da8f71a26155651df`
- Contents: lou's kernel+rootfs (carabidulebabat / lou; credit in
  FLASHING.en.md) plus this project's DTB. r118 changes the
  runtime only; kernel/DTB/radio config/gallery daemon are
  inherited from r117 unchanged.
- Why it is not in the repo: lou consented to public `.fwu`
  distribution with credit (2026-12-15) and the published releases
  are `releases/lou-base-r55/` and `r58/`; r117 is an intermediate
  build, not a release. Get it from your own build chain
  (`lou-base/make-lou-base-r*.py` per-version scripts plus upstream
  runtime) or a backup of your flashed goggles. The builder refuses
  any other base hash; `--allow-different-base` is for experiments
  and the result is then not r118.
- Note: lou's fork source is known to differ from his actual `.fwu`
  binary (weaker radio keys, missing GM8827C init); building from
  the fork does not reproduce the same kernel/rootfs. Trust the
  binary.

## Input 2: r118 runtime squashfs

- File: `runtime-rebase-r118.squashfs`
- Pin: kestrel-gnd `73a812c` rebase line (pins marker
  `73a812c-rebase-r80`).
- Rebuild (partial): clone `gehee/kestrel-gnd` at that base and apply
  the r-series patches in `patches/` in version order (23 present:
  r68c, r70-r80, r88-r91, r113 x2, r114-r118, including
  `r118-usb-session-only.patch`). Chinese strings via
  `lou-base/zh-translate.py` + `lou-base/zh_chars.txt`; check the
  glyph subset with `lou-base/verify-glyphs.py` (every new UI
  string must be in the subset; never translate control IDs or
  proper nouns).
- **Honest blind spot: r69, r81-r87 and r92-r112 have no archived
  patch**, and the font-atlas generation step is not in this repo,
  so `patches/` alone cannot replay a byte-identical r118 runtime
  from clean upstream; the missing versions are recorded in
  `docs/CX10-VERSIONS-NOTES.md` and `docs/updates/`. The packing
  step itself (`build-r118.py`) is fully reproducible; obtaining
  the runtime is the one non-self-contained link today.
- The r118 change itself is one item: USB live / PC screen / USB
  gallery all default OFF at every boot (session-only); manual
  menu enable and interlocks are unchanged.

## After packing: installer and flashing boundaries

- One-click installer source: `tools/cx10-install-lou-base-pc-src/`
  (Go; embed your built `.fwu` per its build script, zh/en).
- **The installer uses SSH (192.168.3.1) and requires the goggles
  to already run fpvOS.** Stock goggles appear as 192.168.3.102
  with no SSH; the installer cannot connect. "Each release is a
  complete firmware, no step-by-step upgrade" only holds for
  devices already on fpvOS.
- The stock-to-fpvOS first-install bootstrap is **not public**:
  upstream support (fpvOS #63, merged to `next` 2026-12-30) is
  experimental build-only, its updater refuses NAND writes, RAM
  boot only. Until it can write safely with a proven stock round
  trip, no public first-install path is published. Private
  single-tester packages must not be redistributed. Do not install
  the #63 `.fwu` through another build's updater.
- Returning to stock: `tools/cx10-restore-stock-pc-src/` source
  (writes stock kernel+dtb only, keeps userapp0); you must supply
  the stock kernel/dtb package yourself (stock firmware is not in
  this repo). There is no public restore exe.

## Upstream pins (2026-12-30)

| Item | State |
|---|---|
| fpvOS #63 CX10 board target | merged to `next`, experimental build-only, NAND writes refused, RAM boot only |
| Open8030 #1 ascent-f401.c | merged to `main`, RF-unverified; r118 still uses the inherited VRX-profile radio |
| kestrel-gnd runtime base | `73a812c` |
| kestrel-gnd #51 / kestrel-air #8 | open, unmerged (audio PRs) |
| Air-unit audio | `patches/kestrel-air-audio/`; softfp mandatory, hard-float will not connect |

## Unverified / blind spots

- This packer parameterises the historical r118 script logic with
  full input hash/marker verification, but whether your rebuilt
  runtime is byte-identical to the historical one depends on your
  kestrel-gnd build environment; this repo cannot guarantee it.
- The r120 candidate (d2bae93) is not hardware-verified and is out
  of scope here; daily build is r118, fallback r67, lock BW20,
  720p60 is smoothest.
