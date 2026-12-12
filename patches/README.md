# patches/ — 上游整合草稿清單

寫於 2026-12-11，2026-12-11 更新。全部是**主機端草稿、未驗證上機**：
沒有任何東西可刷機。2026-12-11 晚間完整 Buildroot 編譯已跑完
（複製品 `~/workspace/.fpvos-build/`）：toolchain、kernel、DTB、全部
套件、rootfs 與 `.fwu` 都已產出並驗證大小／雜湊（見下「驗證」
第 9、10 項）。`.fwu` 是主機端產物，未上機、不可刷；顯示不會亮
（D1/D2 未解、GM8827C 未 bind）、按鍵不會動（runtime 無 gnd401）。
上游樹 `~/workspace/fpvOS-upstream/`（commit `61f4aaa`）未被修改；
所有試貼、驗證與編譯都在複製品上做。

狀態：**ready**＝已在複製品上試貼＋驗證通過，只等上游審核；
**gated**＝草稿完整，但被註明的實機驗證擋住，不可先用；
**draft**＝草稿／提案，尚待補件或上游合併。

## A. 貼進 gehee/fpvOS（commit 61f4aaa）的 patch — 按此順序貼

| # | 檔案 | 狀態 | 內容與驗證 |
|---|---|---|---|
| A1 | `kconfig-ascent-f401.patch` | **ready** | 新增 `BR2_FPVOS_BOARD_ASCENT_F401`（`br-external/board/Config.in`）。`git apply --check` 通過；複製品上實際套用通過；`make ascentf401_defconfig` 後 `BR2_FPVOS_BOARD_ASCENT_F401=y` 落地。 |
| A2 | `build-sh-ascent-f401.patch` | **ready** | `build.sh` 加 `ascent-f401 [config\|kernel\|all]` case（`need_native_runtime ascent`）。dry-run＋實際套用通過。runtime 缺口已決議，見 `kestrel-runtime-f401.md`：CX10 用共用的 `ascent` runtime，不需新 `runtime.hash` 行；但 runtime 內嵌的 kestrel-gnd pin 尚無 `gnd401` 區段，合併後需重建並 re-pin（見 B8 備註）。 |
| A3 | `fpvos-update-config.patch` | **ready** | `fpvos-update` 的 `Config.in` choice＋`.mk` 兩處註冊 `BR2_PACKAGE_FPVOS_UPDATE_ASCENT_F401`。由複製品的編輯直接 diff 產生；dry-run＋實際套用通過；defconfig 後 `BR2_PACKAGE_FPVOS_UPDATE_ASCENT_F401=y` 落地。設計說明見 `fpvos-update-config-note.md`。 |
| A4 | `board-depends-f401.patch` | **ready** | 三個套件的 `depends on` 加 F401：`kestrel-native`、`ar9311-ge2d`、`fpvos-recovery`。由 `make ascentf401_defconfig` 的結果發現（見下「驗證」）：未貼前三個符號被 Kconfig 靜默丟棄，貼後全部落地。GE2D 的依據：F401 DTS 有與 VRX 相同的 codec-memory／`&ge2d` 資源切分。 |
| A5 | `ar9311-firmware-cx10.patch` | **ready**（附一項待辦） | 新增 `BR2_PACKAGE_AR9311_FIRMWARE_ASCENT_CX10_18_21_17`：`Config.in` 條目、`.mk` 的 Drive 來源＋fetch hook、`.hash` 的映像雜湊行。dry-run＋實際套用通過；上游 extractor 在本地 18.21.17 映像上實測通過（exit 0，`chagall.bin` 998,144 bytes，SHA-256 `99bc74cd…`，與 `analysis/stock-userapp/chagall.bin` byte-identical）；上游套件測試 `python3 -m unittest discover -s tests` 18 項全過。**待辦**：`.mk` 的 `--sha256 1407d442…` 是本地映像雜湊，官方 Drive 檔案（`1UDTUDsWCq43LN-h0F7S7MYFAmleHUda9`）尚未下載比對；比對前只能算本地假設。設計說明見 `ar9311-firmware-cx10.md`。 |
| A6 | `backends/ascent-f401/`（11 檔＋README） | **gated（E1）** | fpvos-update 後端 fork（board_id 401、`Gnd401`、`profile.json` 與 `board-401/profile.json` 逐 byte 相同）。佈局數值與 VRX 相同，但 `layout.h` 的 `ar9311_stock_bank()` 讀實機 NAND 的 GPT 判定槽位，映像清單偏移 ≠ GPT 證明；實機 GPT 讀數（E1）前不可宣稱可安裝。另有兩項實證修正：`BOARD_TYPE` 閘門改 `Gnd`（原廠 `app.version`）、`stock_mtd_prefix` 未證實。 |
| A7 | `kernel-partitions-f401.patch` | **ready**（2026-12-12 r13） | external.mk 加 F401 layout header hook；defconfig 的 `BR2_LINUX_KERNEL_PATCH` 加 `board/ascent-vrx/linux-patches`（僅 0009 bank-aware partition parser，引用而非複製避免分叉）。根因：recovery kernel 無分割裝置（僅 mtd0 `spi0.0`），backend 開不到 `boot-protected` 而誤報 GPT 拒絕；實機 GPT 有效（GPT0 gen 1、active userapp0、GPT1 erased）。`git apply --check` 對上游通過；r13 重編驗證見下第 12 項。backend 另加 whole-flash fallback（唯一 MTD、幾何嚴檢、base 定址、stock 路徑不走 fallback）作舊 recovery 相容，GPT/bank 檢查不放寬。 |

## B. 其他上游倉庫的草稿（不在 fpvOS 樹內）

| 檔案 | 目標倉庫 | 狀態 | 內容與驗證 |
|---|---|---|---|
| `ascent-f401.c` | gehee/Open8030 `profiles/` | **gated（實機 RF）** | Open8030 profile：704 筆 register defaults 由有界 RISC-V＋T-Head 模擬器從 CX10 18.21.17 `bb_demo` 還原（`analysis/bb-demo/defaults.json`），pins 26／26、FCH 25／25、flash 19／19；`gcc -fsyntax-only` 通過，`validate_board` PASS。主機端草稿，RF 效能待實機驗證。完整記錄見 `../bb-demo-derivation.md` §13。 |
| `kestrel-gnd401-panel.patch` | gehee/kestrel-gnd（pin `ac54934b`） | **draft** | 前面板按鍵：新增 `gnd401` 命名空間（`/dev/i2c-1`、0x54、8 筆電壓表、1800 mV→Link），`git apply --check`＋實際套用通過，兩檔 `g++ -fsyntax-only` 通過。**待**：上游 kestrel-gnd 合併；合併後 `ascent` runtime 需重建（`scripts/native-runtime.sh ascent`，需 Docker）並 re-pin `runtime.hash` 的 `ascent` 行；開發期可用 `KESTREL_NATIVE_IMAGE` 覆寫。設計說明見 `keys-input-f401.md`。 |
| `fpvos-ascent-f401.js` | gehee/fpvOS_flasher `devices/` | **draft** | Flasher 的 fpvOS-side device 檔（board 401、`.fwu` 限制與 `profile.json` 一致）。live 身份字串與 bridge-mode USB ID 未證實；stock-side entry 未起草（ASW board＝1 與 stock RSA key 已驗證與 VRX 相同，見 `flasher-ascent-f401-note.md`；USB 身份字串與 unlock 流程仍待實機）。 |
| `fpvos-usb-ascent-f401/boards/ascent-f401/` | gehee/fpvOS_usb `boards/` | **draft** | `fpvos-usb.conf`（`BOARD=ascent-f401`，`UDC=8000000.usb` 有原廠 DTB 證據）＋三個 hook（與 `ascent-vrx` 逐 byte 相同，通用 AR9311 流程）。**待**：實機 bridge mode 進出驗證。說明見 `fpvos-usb-ascent-f401/README.md`。 |
| `ar-display-f401.patch` | Linux kernel（fpvOS 的 `linux-patches/`） | **gated（實機）** | 2026-12-12 BT.1120 重產（0049）：profile `ascent-f401-bt1120`、2200×1125 raster、panel driver、CSC/dither 已驗證、DPI/DVP/PLL 編碼 UNVERIFIED（見 patch header）。舊述：`ar_display_profile()` 加 `"ascent-f401-1080p"` → `AR_DISPLAY_F401`（共用 VIC 16 項目，未搬原廠 userspace VO 暫存器值進 kernel）；vo／dsi 兩份 DT bindings enum 加 `ascent-f401-1080p`。**不是 fpvOS 樹的 patch**：在 fpvOS 複製品上 `git apply` 會找不到目標檔，是預期的。驗證：linux-6.18.36 原始碼＋49 個既有 `linux-patches` 全數套用後，本 patch `patch -p1` 通過（hunk 有 fuzz／offset，已逐行核對）。2026-12-11 完整編譯時編號 0049 放進 `linux-patches/`：第一版空白 context 行是空行，Buildroot 的 `patch -F0` 拒絕（手動試貼有 fuzz 才過），已對 0048 後的樹狀態重新產生並套用成功。 |
| `gm8827c.c`、`gen-gm8827c-table.py` | Linux kernel `drivers/gpu/drm/bridge/` | **gated（D1／D2）** | GM8827C bridge 驅動骨架：I2C＋regmap（16-bit reg／val、無 cache，逐筆寫完讀回比對）＋drm_bridge，仿 LT9611。probe 讀 0x0000 須回 0x4401；15 筆表由 `gen-gm8827c-table.py` 從 `board-401/gm8827c-init.json` 產生（重跑結果與檔案逐 byte 相同，已驗證）。PDWN 用 `GPIOD_ASIS` 只取不驅動；compatible 是刻意無效的佔位 `"TODO,gm8827c"`。**待**：D1（bus／位址）定 compatible 與 DT bindings；D2（PDWN）定 GPIO 處理。`CONFIG_DRM_GM8827C` 的 Kconfig／Makefile patch 已於 2026-12-11 完整編譯時產生（`gm8827c-bridge-f401.patch`，編號 0050），`linux.fragment` 已加 `=y`；驅動編進 kernel 但不 bind。編譯檢查（2026-12-11）：vanilla linux-6.18.36（驅動只用 upstream API，不需 49 個 linux-patches）＋臨時 Kconfig／Makefile 條目（只在本地複製品 `~/workspace/.kernel-check/`），`make ARCH=arm64 CROSS_COMPILE=aarch64-linux-gnu- W=1`，`=m` 與 `=y` 皆編譯通過、零警告、零錯誤，驅動本體未改，見下「驗證」第 8 項。 |
| `dts-bridge-f401.dtsi.txt` | （文字草稿，非 .dts） | **gated（D1／D2）** | Bridge 節點接線草稿：bus／位址／compatible 全留 TODO(D1) 佔位；`&dsi port@1` 接 bridge 輸入的寫法；下游 panel vs display-connector 未定；LCD 電源時序歸屬建議（首選驅動內、備選 userspace）。D1／D2 解決前不可併入 DTS。 |
| `gm8827c-bridge-f401.patch` | Linux kernel（fpvOS 的 `linux-patches/`，編號 0050） | **gated（D1／D2）** | Build 整合草稿（2026-12-11 完整 Buildroot 編譯時產生）：新增 `drivers/gpu/drm/bridge/gm8827c.c`（與 `gm8827c.c` 逐 byte 相同）＋`CONFIG_DRM_GM8827C` Kconfig（depends OF、select KMS_HELPER／MIPI_DSI／REGMAP_I2C，仿 LT9611UXC）＋Makefile 條目，錨點在 LT9611UXC 之後（0043 不擾動）。`board-401/linux.fragment` 已加 `CONFIG_DRM_GM8827C=y`。compatible 仍是 TODO 佔位、PDWN 仍 `GPIOD_ASIS`，驅動編得進 kernel 但不 bind 任何裝置；D1／D2 仍擋 DT 綁定。`ar-display-f401.patch` 同批編號 0049。 |
| `fpvos-usb-board-f401.patch` | gehee/fpvOS_usb（經 fpvOS 樹 `package/fpvos-usb/0002-*.patch` 套用） | **draft** | B11 的 patch 形式（2026-12-11 完整編譯時產生）：新增 `boards/ascent-f401/` 四檔（內容即 `fpvos-usb-ascent-f401/boards/ascent-f401/`，hook 模式 100755）。上游 fpvOS_usb 合併 board 目錄後即可移除此 patch。bridge mode 仍待實機驗證。 |

## C. 設計說明文件（不是 patch，是決策紀錄）

- `display-profile-f401.md` — B7 設計稿＋實作狀態（2026-12-11 更新）。
- `keys-input-f401.md` — B8 設計稿＋Kestrel 調查結果。
- `kestrel-runtime-f401.md` — B2 決議：CX10 用共用 `ascent` runtime。
- `flasher-ascent-f401-note.md` — B5：ASW board＝1、stock RSA key 與 VRX 相同（已驗證）、USB／unlock 待實機。
- `fpvos-update-config-note.md` — B4 的 choice 位置與註冊點（patch 已由它產生）。
- `ar9311-firmware-cx10.md` — B6 的片段來源＋驗證結果＋待辦。
- `../open8030-flags-f401.md` — C2 決議：`PINS_BEFORE_FACTORY` 開、`EXPLICIT_IO_DOMAINS` 不開、`FACTORY_OPTIONAL` 暫不開（含翻案條件）。
- `../bb-demo-derivation.md` — C1 完整推導紀錄（§13 是模擬器結果）。

## 驗證（2026-12-11，主機端）

1. **五個 fpvOS 樹 patch 試貼**：在 `~/workspace/fpvOS-upstream/` 的乾淨複製品（`/tmp/fpvos-verify`）上，`git apply --check`＋實際套用全部通過：`kconfig-ascent-f401.patch`、`build-sh-ascent-f401.patch`、`fpvos-update-config.patch`、`board-depends-f401.patch`、`ar9311-firmware-cx10.patch`（10 個檔案被改動）。`ar-display-f401.patch` 是 kernel patch，不適用此樹（見 B 表）。
2. **defconfig 檢查**：複製品上 `make -C buildroot BR2_EXTERNAL=... O=/tmp/f401-final2 ascentf401_defconfig`，exit 0、無 Kconfig 警告；52 個符號全數落地，0 丟棄、0 變更；`BR2_PACKAGE_AR9311_FIRMWARE_ASCENT_CX10_18_21_17=y` 已選（取代預設的 VRX 17.5.15）。檢查中發現 `board-depends-f401.patch` 的三個符號（`KESTREL_NATIVE`、`AR9311_GE2D`、`FPVOS_RECOVERY`）在未貼前被 Kconfig 靜默丟棄——原因是各套件的 `depends on` 只列舊板子；貼後全部落地。對照組 `ascentvrx_defconfig` 三者皆落地，確認是 F401 缺口而非 defconfig 寫錯。
3. **kernel patch 試貼**：linux-6.18.36 原始碼（`cdn.kernel.org`，154,504,436 bytes）＋49 個既有 `linux-patches` 全數套用後，`ar-display-f401.patch` 以 `patch -p1` 通過；`ascent-f401-1080p` 已在 `artosyn_display.h` 與兩份 bindings enum 內。`/tmp` 是 512M tmpfs，kernel 樹塞不下，已改用 `~/workspace/.kernel-check/`，事後已清理。
4. **GM8827C 表一致性**：`gen-gm8827c-table.py` 重跑產生的表與 `gm8827c.c` 內的表逐 byte 相同（15 筆、detect 0x4401、前置 2 筆、post `00 08`）。
5. **Board 401 測試**：`python3 board-401/tests/test_board401.py`，59 項全通過。
6. **上游樹未動**：`~/workspace/fpvOS-upstream/` 的 `git status` 乾淨（commit `61f4aaa`）。
7. **DTS `dtc` 檢查（2026-12-11 新增）**：`ascent-f401.dts` 以 kernel 式
   `cpp` 預處理（含上游 `ar9311.dtsi`；dt-bindings 標頭取自 kernel
   v6.18.36，`artosyn,ar9311-mmc.h` 取自上游 patch 0006）後，`dtc
   -I dts -O dtb` 通過、無警告，產出 12 KB DTB，反編譯確認
   `radio-power`／`radio-pwrseq`／`sd-vmmc`／`sd-vqmmc` 四個節點皆在根
   節點內。檢查中抓到一個真錯誤並已修：這四個節點原本寫在根節點外，
   `dtc` 報 `syntax error`，已包進 `/ { ... };` 修正。
8. **GM8827C 驅動真實 kernel 樹編譯檢查（2026-12-11 新增）**：
   linux-6.18.36 tarball（`cdn.kernel.org`，154,504,436 bytes）解到
   `~/workspace/.kernel-check/`（vanilla 樹；`gm8827c.c` 只 include
   upstream `linux/*`／`drm/*` 標頭，`AR_DISPLAY_F401` 只出現在註解，
   不需套 49 個 linux-patches）。`gm8827c.c` 放進複製品的
   `drivers/gpu/drm/bridge/`，加臨時 Kconfig（`CONFIG_DRM_GM8827C`
   tristate、`depends on OF`、select `DRM_KMS_HELPER`／`DRM_MIPI_DSI`／
   `REGMAP_I2C`，仿 LT9611UXC）與 Makefile 條目——臨時條目只存在於
   複製品，不回寫專案。arm64 defconfig 後開 `CONFIG_DRM_GM8827C`，
   `make ARCH=arm64 CROSS_COMPILE=aarch64-linux-gnu- W=1
   drivers/gpu/drm/bridge/gm8827c.o`：`=m` 與 `=y`（需 `CONFIG_DRM=y`，
   否則 Kconfig 把它壓在 `=m`）皆 exit 0、零警告、零錯誤，產出
   aarch64 relocatable ELF。`gm8827c.c` 本體未改（15 筆表、`GPIOD_ASIS`、
   `"TODO,gm8827c"` 佔位、probe 0x4401 邏輯皆未動）。這是完整 kernel
   build system 的編譯，不是 stub 檢查；仍是主機端草稿，未上機驗證。

9. **第一次完整 Buildroot 編譯（2026-12-11 新增）**：複製品
   `~/workspace/.fpvos-build/`（上游 61f4aaa＋五份 A 表 patch＋組裝的
   `board/ascent-f401/`＋backend＋0049/0050 kernel patch＋fpvos-usb
   0002 patch；Open8030 profile 用絕對路徑指向 `patches/ascent-f401.c`，
   複製品專屬；CX10 映像與 kernel tarball 預塞 `buildroot/dl/`）。
   defconfig 53 符號全落地（新增 `OPEN8030_PINS_BEFORE_FACTORY`，C2
   決議）。已編出：musl toolchain、linux-6.18.36 Image（9,885,704
   bytes；post-image 式打包的 kernel.img 5,543,936 bytes ≤ 6 MiB 上限）、
   `ascent-f401.dtb`（11,819 bytes ≤ 384 KiB；反編譯確認 model、
   `ascent-f401-1080p` profile、radio pwrseq、mmc 節點）、
   `CONFIG_DRM_GM8827C=y` 且 gm8827c 符號在 System.map、busybox、
   dropbear、dosfstools/exfatprogs/e2fsprogs、memtester、
   ar9311-firmware（chagall.bin 998,144 bytes，SHA-256 `99bc74cd…`
   與原廠抽出一致）、ar9311-temp/ge2d/mmc/media-test 模組、
   fpvos-update（ascent-f401 backend 編譯＋安裝）、fpvos-recovery、
   fpvos-usb（board hooks 已安裝）、open8030（`open8030.img` 145,408
   bytes，profile 即 `ascent-f401.c` 704 defaults）。
   抓到並修掉兩個整合錯誤：(a) `ar-display-f401.patch` 空白 context
   行為空行，Buildroot `patch -F0` 拒絕——已重新產生（0049），
   `gm8827c-bridge-f401.patch`（0050）同批對正確樹狀態產生；
   (b) `profile.json` 的 `restore_sources` 與 `counts[1]=0` 不一致，
   `board_profile.py` 拒絕——改為 `[]`（無 vendor-restore bundle，
   同 SteadyDigital；GPT 驗證 E1 後再議），`board-401/profile.json`
   與 backend 副本同步。
   **未完成**：`ar9311-radio`（依賴 ar_libre）與 kestrel-native
   runtime 未編，rootfs cpio/squashfs 與 `.fwu` 未產出。產物副本在
   `build-output/`。仍是主機端產物，未上機、不可刷；顯示不會亮
   （D1/D2 未解、驅動未 bind）、按鍵不會動（runtime 無 gnd401）。
   （此未完成項已於同日晚間續跑解決，見第 10 項。）

10. **完整 Buildroot 編譯續跑完成（2026-12-11 新增）**：使用者同意
    編譯 pin 原始碼後續跑。kestrel-native runtime 無 Docker
    cross-build：kestrel-gnd `ac54934b`＋ar_libre `aa94f453`（fpvOS
    樹 pin），複寫 `scripts/native-runtime.sh` 的 Docker 步驟改用
    `aarch64-linux-gnu-gcc/g++` 13.3（新裝 `g++-aarch64-linux-gnu`；
    ascent 本體只連結 pthread/m/dl＋ar_libre，cairo/fontconfig 僅
    host 端 UI 資產產生），產出開發 runtime
    `runtime-ascent.squashfs` 8,146,944 bytes，SHA-256
    `2ad7c1b2…`（非 `runtime.hash` 的 pinned 檔；內容 ascent 板、
    無 gnd401 按鍵，屬預期），以 `KESTREL_NATIVE_IMAGE`＋
    `KESTREL_NATIVE_SHA256=` 開發覆寫餵給 build。Buildroot 自行
    抓 ar_libre 同一 pin 編 `ar-libre`＋`ar9311-radio`（arlink.ko
    在 rootfs `lib/modules/6.18.36-fpvos-ar9311/updates/`）。
    完整 `make` exit 0，產出 rootfs.cpio.uboot 14,288,616 bytes
    （≤16 MiB）、rootfs.squashfs 14,315,520 bytes 與
    `fpvos-ascent-f401-2026.11.beta1+g61f4aaa9-dirty.fwu`
    19,844,883 bytes，SHA-256 `da1dcc70…`。`.fwu` 驗證：
    `FPVOSUP1`、board_id 401、3 個 payload（kernel.img 5,543,936
    ≤6 MiB、ascent-f401.dtb 11,819 ≤384 KiB、rootfs.cpio.uboot
    14,288,616 ≤16 MiB），header CRC 與各 payload SHA-256 皆
    相符且與 images/ 產物逐 byte 相同。rootfs 抽查：
    `usr/share/kestrel/runtime.squashfs`（雜湊與開發 runtime
    一致）、`usr/bin/ar9311-radio`（靜態 aarch64）、
    `usr/libexec/fpvos-update-backend`、
    `lib/firmware/artosyn/chagall.bin`（SHA-256 `99bc74cd…`）、
    open8030.img/json、inittab 服務序列（S40 usb、S44 radio、
    S45 sd、S46 kestrel-state、S50 dropbear、media-start、
    S60 kestrel-gnd、ttyS0 askfirst）。產物副本在 `build-output/`
    （.fwu、rootfs.cpio.uboot、rootfs.squashfs）。仍是主機端產物，
    未上機、不可刷；顯示不會亮、按鍵不會動（同第 9 項）。

## 本機工具缺口（驗證做不到的部分）

- **~~無 `dtc`~~ `dtc` 已補裝（2026-12-11 更新）**：`device-tree-compiler`
  1.7.0 已裝，`ascent-f401.dts` 已用 `dtc` 實測通過（見下「驗證」第 7
  項）。B9 關閉。
- **~~無 `flex`／`bison`（也無 `bc`、`cpio`）~~已補裝（2026-12-11 更新）**：
  `flex` 2.6.4、`bison` 3.8.2、`bc`、`cpio` 皆已裝，另補裝
  `gcc-aarch64-linux-gnu` 13.3.0（cross-compiler）。
  Linux kernel 的 Kconfig 現在本機可跑；`gm8827c.c` 用真實 kernel 樹
  的編譯檢查已完成（見上「驗證」第 8 項）。Buildroot 自身的
  Kconfig 不受影響（它用預產生的 `zconf.tab.c`），所以 defconfig 檢查可以跑。
- **完整 Buildroot 編譯已跑完（2026-12-11）**：見上「驗證」第 9、10 項。rootfs／`.fwu` 已產出；kestrel-native runtime 以無 Docker cross-build 開發 runtime 替代 pinned 檔（正式 pinned runtime 仍需 Docker 主機跑 `scripts/native-runtime.sh ascent` 產出並核對 `runtime.hash`）。

## 不在這裡的東西

- `cx10-clean-probe.sh`、`stage_clean_probe.py`、`patch_uboot_digest.py`：
  已拒絕的範圍，不繼續、不測試、不放進交付物。
- 官方 Drive 檔案下載比對（B6 待辦 1）、實機 GPT／RAM boot／顯示點亮：
  見 `../WRITE-PLAN.md` D／E 節，實機驗證留到最後。

11. **BT.1120 完整編譯（2026-12-12，任務 A）**：0049/0050 重產
    （BT.1120 profile + panel driver + GM8827C 獨立 I2C client）、
    DTS BT.1120/PDWN GPIO20/i2c4-0x39 候選、S45 面板腳本、
    kestrel `gnd401` patch 套入開發 runtime 重建
    （runtime-ascent.squashfs 8,146,944 bytes，SHA-256
    `1dcac6e8…`，binary 含 `caddx,ascent-f401` + `/dev/i2c-1` +
    gnd401 decode 符號；lvgl 以指定 commit tarball 供應，
    FetchContent 全 clone 過慢）。`linux-dirclean` 後
    `./build.sh ascent-f401 all` exit 0（KESTREL_NATIVE_IMAGE
    開發覆寫）。產物（`build-output/*bt1120*`，舊 .fwu 未覆蓋）：
    `fpvos-ascent-f401-bt1120-2026.11.beta1+g61f4aaa9-dirty.fwu`
    19,847,379 bytes，SHA-256 `ff474c6a…`；header FPVOSUP1、
    board_id 401（0x191）、3 payload 與 images/ 逐 byte 相同
    （kernel.img 5,544,192 ≤6 MiB、dtb 11,966 ≤384 KiB、
    rootfs.cpio.uboot 14,290,709 ≤16 MiB）。DTB 反編譯確認
    `ascent-f401-bt1120` profile、bridge@39、panel、PDWN hog
    GPIO20；kernel .config 含 CONFIG_DRM_GM8827C=y +
    CONFIG_DRM_PANEL_ASCENT_F401_BT1120=y，System.map 有
    gm8827c/f401_panel 符號；rootfs 含 S45ascent-f401-panel、
    新 runtime、chagall `99bc74cd…`、open8030.img/json。
    dtc 通過（僅 syscon@8850000 與 disabled dsi 同址的
    unique_unit_address 警告，預期內）。host tests 65 項全過。
    **仍是 host 產物、未上機、不可宣稱可刷**：D1 0x39 身份、
    D2 PDWN、DPI/DVP/PLL 編碼、點亮/按鍵/radio 皆未驗證。

12. **r13 partition parser 修正重編（2026-12-12）**：實機 diag 證實
    GPT 有效（active userapp0）、拒絕原因是 recovery kernel 無分割
    裝置（defconfig 漏 0009、external.mk hook 只對 VRX）。修正見
    A7。完整重編（linux-dirclean + fpvos-update/recovery rebuild +
    全量 make，dev runtime override）exit 0：.fwu 19,657,861 bytes
    SHA-256 `5fb37d28…`（board_id 401、payload/header CRC 相符）；
    kernel Image strings 含 `preserving stock userapp` 與
    `fpvos,ar9311-partitions`，System.map 有 `ar9311_gpt_valid`；
    backend `a8b20520…` 含 `spi0.0` fallback，rootfs 與 recovery
    root 內同一 hash。SSH 安裝工具 `cx10-install.exe` 同批交付。
    仍未實機安裝驗證。
