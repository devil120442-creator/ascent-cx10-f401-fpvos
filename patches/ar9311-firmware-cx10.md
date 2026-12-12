# ar9311-firmware CX10 韌體包草稿（B6）

寫於 2026-12-11。**草稿、主機端、未驗證**：本文件只給出要貼進上游
`br-external/package/ar9311-firmware/` 的片段與依據，不改上游樹。

## 現況

- CX10 解碼器 blob `chagall.bin` 已從原廠 18.21.17 `userapp0`
  解出：998,144 bytes，SHA-256
  `99bc74cdf1e7ded785c2b65440c983f4e128727eb2bbdf309b14ddde668fd8ac`。
- 這個雜湊**已經在上游**：`ar9311-firmware.hash` 的 VRX 17.5.15 條目
  就是同一個 `chagall.bin` 雜湊（「identical to validated Ascent 17.5.8」）。
  所以 CX10 韌體包**不需要新的 blob 雜湊**，只需要新增一個映像來源
  （image source），讓 `.mk` 能下載 18.21.17 映像並抽出同一個 blob。
- 映像來源：Caddx 官方 Google Drive 檔案
  `1UDTUDsWCq43LN-h0F7S7MYFAmleHUda9`
  （`https://drive.google.com/file/d/1UDTUDsWCq43LN-h0F7S7MYFAmleHUda9/view`）。
  本地已驗證的同名映像 SHA-256 是
  `1407d442e454d62e67d4f24fd8e43b899bd046792dd819471af181308387c582`。
  **注意**：官方 Drive 檔案本身本次未下載驗證（直接 `curl` 被病毒掃描頁
  擋下）；上述雜湊是本地映像的雜湊，假設官方檔案與本地映像相同。
  在有人以可通過掃描頁的方式下載官方檔案並比對雜湊之前，
  這個來源只能標「本地驗證、官方檔案待比對」。

## Config.in（加進 choice，仿 P1_GOGGLE 條目）

```kconfig
config BR2_PACKAGE_AR9311_FIRMWARE_ASCENT_CX10_18_21_17
	bool "Caddx Ascent Goggles CX10 18.21.17"
	help
	  Extract the decoder from Caddx's official Ascent HD Goggles
	  18.21.17 update image. Its codec binary matches the validated
	  Ascent 17.5.8 / VRX 17.5.15 binary (same SHA-256).
```

## ar9311-firmware.mk（新增一個 ifeq，仿 P1_GOGGLE 的 Drive 寫法）

```make
ifeq ($(BR2_PACKAGE_AR9311_FIRMWARE_ASCENT_CX10_18_21_17),y)
AR9311_FIRMWARE_VERSION = ascent-cx10-18.21.17
AR9311_FIRMWARE_SITE = https://drive.usercontent.google.com
AR9311_FIRMWARE_SOURCE = Ascent_L_Gnd_18_21_17.img
AR9311_FIRMWARE_MEMBER = usr/bin/chagall.bin
AR9311_FIRMWARE_DOWNLOAD_DEPENDENCIES = host-python3

# Drive's query cannot be expressed as SITE/SOURCE. Cache atomically, then
# retain Buildroot's normal hash check (also applied to local cache overrides).
define AR9311_FIRMWARE_FETCH
	mkdir -p $(AR9311_FIRMWARE_DL_DIR)
	flock $(AR9311_FIRMWARE_DL_DIR)/.cx10-fetch.lock \
		$(HOST_DIR)/bin/python3 $(AR9311_FIRMWARE_PKGDIR)/fetch.py \
		$(AR9311_FIRMWARE_DL_DIR)/$(AR9311_FIRMWARE_SOURCE) \
		--url 'https://drive.usercontent.google.com/download?id=1UDTUDsWCq43LN-h0F7S7MYFAmleHUda9&export=download&confirm=t' \
		--sha256 1407d442e454d62e67d4f24fd8e43b899bd046792dd819471af181308387c582 \
		--max-bytes 67108864 --wget '$(call qstrip,$(BR2_WGET))'
endef
AR9311_FIRMWARE_PRE_DOWNLOAD_HOOKS += AR9311_FIRMWARE_FETCH
endif
```

注意：

- `AR9311_FIRMWARE_MEMBER = usr/bin/chagall.bin`（CX10 `userapp0` 內有
  此檔，**沒有** `.gz`，所以不用 `--gzip-member`；P1 才需要）。
- `AR9311_FIRMWARE_BLOB` 保持預設 `chagall.bin`，與 VRX 條目相同。
- `--max-bytes 67108864` 仿 P1 條目；本地映像是 50,075,446 bytes，
  在上限內。官方檔案大小待下載後確認。
- 抽取路徑用現成的 `extract-ascent-vrx-firmware.py`
 （`--partition userapp0 --peb-size 131072 --volume-id 0`），
  CX10 的 `userapp0` 也是 UBI 內的 SquashFS，與 VRX 相同機制；
  但要先確認該 extractor 能處理 18.21.17 的 volume（主機端可測，
  用本地映像跑一次）。

## ar9311-firmware.hash（新增一行）

```
# Caddx Ascent HD Goggles 18.21.17; locally verified image hash.
# Official Drive file 1UDTUDsWCq43LN-h0F7S7MYFAmleHUda9 not yet
# downloaded in-session; compare before trusting this as the official hash.
sha256  1407d442e454d62e67d4f24fd8e43b899bd046792dd819471af181308387c582  Ascent_L_Gnd_18_21_17.img
```

`chagall.bin` 的雜湊行已存在（VRX 條目），不用重複加。

## 驗證結果（2026-12-11，主機端）

### Extractor 驗證：通過

用本地 18.21.17 映像跑上游 `extract-ascent-vrx-firmware.py`
（`--partition userapp0 --peb-size 131072 --volume-id 0`，
`--member usr/bin/chagall.bin`，liblzo `/lib/x86_64-linux-gnu/liblzo2.so.2`，
unsquashfs `/usr/bin/unsquashfs`，輸出到 `/tmp/cx10-extractor-test/chagall.bin`）：

- 結束碼 0，抽出 998,144 bytes。
- SHA-256 `99bc74cdf1e7ded785c2b65440c983f4e128727eb2bbdf309b14ddde668fd8ac`，
  與先前解出的 CX10 `chagall.bin` 完全相符。
- `cmp` 比對：與 `analysis/stock-userapp/chagall.bin` byte-identical。
- 只讀本地映像，未下載任何東西。註：主機原本沒有 `unsquashfs`，
  以 `apt-get install squashfs-tools`（1:4.6.1-1build1）補上；
  `apt-get update` 因鏡站緩慢花了約 14 分鐘。

### Patch：已完成

- 檔案：`upstream-integration/patches/ar9311-firmware-cx10.patch`
  （unified diff，對上游 commit `61f4aaa`，3 檔、38 行新增、0 行刪除）。
- 內容：`Config.in` 新增 `BR2_PACKAGE_AR9311_FIRMWARE_ASCENT_CX10_18_21_17`
  （P1 條目之後）；`ar9311-firmware.mk` 新增一個 `ifeq`
  （Drive 來源、fetch hook、`--sha256` 用本地映像雜湊
  `1407d442…`，並在註解標明「本地驗證、官方檔案待比對」）；
  `ar9311-firmware.hash` 新增映像雜湊行（同樣註明本地驗證）。
  `chagall.bin` 雜湊行未重複加（VRX 條目已是同一雜湊）。
- `patch --dry-run -p1` 在上游樹複製品（`/tmp`）上通過，無衝突；
  實際套用後 `git diff --stat` 與預期一致，套用後檔案與 patch 來源一致。
  （`/tmp` 複製品其後被系統清理，dry-run 已重做一次，同樣通過。）
- 上游套件既有測試：`python3 -m unittest discover` 18 項全過。
- 上游樹 `git status` 保持乾淨（未修改 `~/workspace/fpvOS-upstream/`）。

## 待辦（這個草稿完成不了的事）

1. 以可通過 Drive 掃描頁的方式下載官方檔案，比對 SHA-256 是否為
   `1407d442…`；比對通過前，`.mk` 的 `--sha256` 只能算本地假設。
2. ~~主機端用本地映像跑一次 `extract-ascent-vrx-firmware.py`，
   確認 18.21.17 的 `userapp0` 抽得出 `chagall.bin` 且雜湊相符。~~
   **已完成 2026-12-11：通過，見上。**
3. ~~defconfig 選 `BR2_PACKAGE_AR9311_FIRMWARE_ASCENT_CX10_18_21_17`
  （`board-401/ascentf401_defconfig` 目前的韌體包 TODO 要同步更新）。~~
   **已完成 2026-12-11：`ascentf401_defconfig` 已選新 symbol。**

仍未完成：待辦 1（官方 Drive 檔案下載比對）、實機驗證（不上機、
不寫 NAND，本 patch 不可宣稱為可刷機或已驗證上機）。
