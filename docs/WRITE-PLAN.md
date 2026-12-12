# 把 fpvOS 寫入 Ascent HD Goggles CX10 — 推進計畫

寫於 2026-12-11。狀態：靜態分析完成、主機端檢查 65 項全通過（2026-12-12 BT.1120 修正後）；
本文件是**主機端草稿**，不是可刷版本，沒有編出的 kernel／DTB／`.fwu`，
沒有上實機。RAM 啟動、NAND 辨識、正式安裝仍未驗證。

目標：CADDX Ascent HD Goggles CX10，F401 V2.0 主機板，
原廠韌體 `Ascent_L_Gnd_18_21_17`，Artosyn Proxima AR9311。
上游：gehee/fpvOS（commit `61f4aaa`，唯讀參考，未修改）；
Open8030 方法論見 `~/workspace/Open8030-ref/profiles/README.md`。

狀態標記：✅ 已完成（有證據）／🟡 可立即做（主機端，不需新證據）／
🔴 被擋住（註明擋住的原因）。

---

## 1. 完整工作清單

### A. 靜態分析 — ✅ 全部完成

| # | 項目 | 證據／檔案 |
|---|---|---|
| A1 | 原廠 18.21.17 完整解包（userapp0 SquashFS 499 檔、usr_data0 UBIFS 55 檔） | `analysis/extract_stock_fs.py`、`reassemble_ubifs.py`；映像 SHA-256 `1407d442…` |
| A2 | 解碼器 blob `chagall.bin` 驗證（998,144 bytes，SHA-256 `99bc74cd…`，與 VRX 相同） | `board-401/rootfs-overlay/etc/default/ar9311-media` |
| A3 | Radio 設定 `radio.json` 衍生（52 條差異）+ 29 筆 pin-mux | `board-401/radio.json`、`radio-pinmux.json`、`tools/derive_radio_json.py` |
| A4 | Radio GPIO 證實：reset GPIO3、3V3 GPIO12、SD GPIO14/36、USB GPIO9/10 | `board-401/radio.md`（原廠 `run.sh` 等三份腳本） |
| A5 | GM8827C 初始化表（15 筆）+ 1080p60 時序（148.5 MHz）+ 偵測 0x4401 | `board-401/gm8827c-init.json` / `.md`（`libmpp_service.so` 反組譯） |
| A6 | LCD 上電順序（VCC→VS→RST→STBYB）+ i2c4 0x3e 偏壓 IC + PWM ch5 背光 | `board-401/display.md`（原廠 `run.sh`） |
| A7 | 按鍵：I2C-1 0x54 前面板 ADC，8 筆電壓表，±89 mV | `board-401/keys.json` / `.md`（`ar_ldy_gnd` + DWARF，測試比對 `.rodata`） |
| A8 | 電池 SoC ADC ch 1（mV 直讀，無擬合表） | `board-401/power-temp.md` |
| A9 | CPU 溫度 protemp 直讀擬合 `temp = raw×0.532 − 136.76`，CX10 約 100°C 關機 | `board-401/power-temp.md` |
| A10 | 頭追 MPU6509：SPI1、1 MHz、mode 3、CS GPIO65、IRQ GPIO70；ICM40609 是死碼 | `board-401/power-temp.md`（DTB + cx401 驅動） |
| A11 | 原廠 DTB 與 VRX DTB 全文比對（907 行，只差 i2c4 status） | `analysis/stock-cx10.dts`、`stock-vrx.dts` |
| A12 | Board 401 骨架（DTS、defconfig、profile.json、post-image、rootfs-overlay）+ 主機測試 59 項全通過 | `board-401/`、`tests/test_board401.py` |
| A13 | DTS 最終檢查（2026-12-11）：修正 3 處過時註解，見 §2 | `board-401/dts/ascent-f401.dts` |

### B. 上游整合 — 🟡 可立即做（主機端草稿）

| # | 項目 | 狀態／下一步 |
|---|---|---|
| B1 | Kconfig 條目 `BR2_FPVOS_BOARD_ASCENT_F401` | ✅ 草稿完成：`patches/kconfig-ascent-f401.patch`，對上游 commit `61f4aaa` dry-run 通過 |
| B2 | `build.sh` 的 `ascent-f401` case | ✅ 已決議（2026-12-11）：`patches/build-sh-ascent-f401.patch`（dry-run＋試貼通過）；`patches/kestrel-runtime-f401.md` 確認 CX10 用共用 `ascent` runtime，不需新 `runtime.hash` 行；但 runtime 內嵌的 kestrel-gnd pin 尚無 `gnd401` 區段，合併後需重建並 re-pin |
| B3 | fpvos-update `ascent-f401` backend fork | ✅ 草稿完成：`patches/backends/ascent-f401/`（11 檔 + README），`profile.json` 與 board-401 逐 byte 相同；佈局數值與 VRX 相同，但標「待實機 GPT 驗證」，驗證前不可宣稱可安裝；另挖出 `BOARD_TYPE=Gnd` 與 `stock_mtd_prefix` 未證實兩項實證修正 |
| B4 | fpvos-update `Config.in` choice | ✅ 已完成（2026-12-11）：`patches/fpvos-update-config.patch`（choice＋`.mk` 兩處註冊），dry-run＋試貼＋defconfig 驗證通過；說明見 `patches/fpvos-update-config-note.md` |
| B5 | fpvOS Flasher 支援（`devices/ascent-f401.js`） | ✅ 草稿完成（2026-12-11）：`patches/fpvos-ascent-f401.js`（fpvOS-side device 檔，參數與 `profile.json` 一致）＋`patches/flasher-ascent-f401-note.md`。**新驗證**：ASW board＝1、stock RSA 公鑰與 VRX 逐 byte 相同（DER SHA-256 `8a655791…`），簽章驗證可共用；仍待實機：USB 身份字串、unlock 流程（stock-side entry 未起草） |
| B6 | ar9311-firmware CX10 韌體包（chagall） | ✅ 已完成（2026-12-11）：`patches/ar9311-firmware-cx10.patch`（Config.in＋`.mk`＋hash，3 檔 38 行新增），dry-run＋試貼通過；上游 extractor 在本地 18.21.17 映像上實測通過（`chagall.bin` 998,144 bytes，SHA-256 `99bc74cd…`，byte-identical）；上游套件測試 18 項全過；defconfig 已選 `BR2_PACKAGE_AR9311_FIRMWARE_ASCENT_CX10_18_21_17`。**待辦**：官方 Drive 檔案（`1UDTUDsWCq43LN-h0F7S7MYFAmleHUda9`）尚未下載比對 SHA-256 `1407d442…`，`.mk` 的雜湊目前只能算本地假設 |
| B7 | Display profile `ascent-f401-1080p`＋GM8827C 驅動 | ✅ 已完成（2026-12-11）：`patches/ar-display-f401.patch`（kernel patch，`AR_DISPLAY_F401`＋兩份 bindings enum；linux-6.18.36＋49 個既有 `linux-patches` 後試貼通過）、`patches/gm8827c.c`（415 行 bridge 驅動骨架，15 筆表由 `gen-gm8827c-table.py` 從 `gm8827c-init.json` 產生，重跑逐 byte 相同）、`patches/dts-bridge-f401.dtsi.txt`（節點草稿，bus／位址／compatible 全留 TODO）。I2C bus／位址（D1）與 PDWN（D2）仍未解決，驅動不寫死；`CONFIG_DRM_GM8827C` 的 Kconfig／Makefile patch 已產生（`patches/gm8827c-bridge-f401.patch`，linux-patches 0050；`ar-display-f401.patch` 編號 0049），`linux.fragment` 已加 `CONFIG_DRM_GM8827C=y`，驅動已編進 kernel 但不 bind（D1／D2 仍擋 DT 綁定）。編譯檢查已完成（2026-12-11）：vanilla linux-6.18.36＋臨時 Kconfig／Makefile 條目（本地複製品 `~/workspace/.kernel-check/`），`make ARCH=arm64 CROSS_COMPILE=aarch64-linux-gnu- W=1`，`=m`／`=y` 皆零警告零錯誤，驅動未改；細節見 `patches/README.md`「驗證」第 8 項 |
| B8 | 按鍵輸入路徑 | ✅ 已完成（2026-12-11）：Kestrel VRX reader **不可參數化**（`gnd485` 命名空間是編譯期常數），改寫 `patches/kestrel-gnd401-panel.patch`（新增 `gnd401` 命名空間：`/dev/i2c-1`、0x54、8 筆表、1800 mV→Link），`git apply --check`＋實際套用＋`g++ -fsyntax-only` 通過。**待**：上游 kestrel-gnd 合併＋`ascent` runtime 重建／re-pin。說明見 `patches/keys-input-f401.md` |
| B9 | DTS 用 `dtc` 編譯檢查 | ✅ 已完成（2026-12-11）：`dtc` 1.7.0 已補裝，`ascent-f401.dts` 經 `cpp` 預處理＋`dtc -I dts -O dtb` 通過、無警告；檢查中抓到並修掉一個真錯誤：`radio-power`／`radio-pwrseq`／`sd-vmmc`／`sd-vqmmc` 原寫在根節點外，現已包進 `/ { ... };`，反編譯確認四節點皆在根節點內 |
| B10 | 上游 PR 準備（board 目錄移入、文件、測試） | 🟡 可打包：B1–B8＋C1 草稿皆完成；清單見 `patches/README.md`（狀態＋貼上順序）。2026-12-11 已在複製品 `~/workspace/.fpvos-build/` 組裝 `board/ascent-f401/` 並跑完整 Buildroot 編譯到 rootfs／`.fwu`（kestrel runtime 無 Docker cross-build 開發版，見 `patches/README.md`「驗證」第 9、10 項）。PR 本身需上游維護者審核，不在本工作範圍內 |
| B11 | fpvOS_usb board 目錄 `boards/ascent-f401/` | ✅ 草稿完成（2026-12-11）：`patches/fpvos-usb-ascent-f401/boards/ascent-f401/`（`fpvos-usb.conf`，`UDC=8000000.usb` 有原廠 DTB 證據；三個 hook 與 `ascent-vrx` 逐 byte 相同）。defconfig 的 `BR2_PACKAGE_FPVOS_USB_BOARD="ascent-f401"` 沒有它會在 build 時失敗。2026-12-11 已做成 `patches/fpvos-usb-board-f401.patch`（fpvOS 樹 `package/fpvos-usb/0002-*.patch` 形式）並在完整編譯中驗證安裝。**待**：實機 bridge mode 進出驗證 |
| B12 | 三個套件的 `depends on` 加 F401 | ✅ 已完成（2026-12-11）：`patches/board-depends-f401.patch`（`kestrel-native`、`ar9311-ge2d`、`fpvos-recovery`）。由 defconfig 檢查發現：未貼前三個符號被 Kconfig 靜默丟棄；貼後全部落地 |

### C. 被 bb_demo 推導擋住 — 🔴 進行中

| # | 項目 | 狀態／擋住點 |
|---|---|---|
| C1 | Open8030 `profiles/ascent-f401.c` | ✅ **Blocker 1 已解決（2026-12-11 下午）**。Early initializer 已定位 `0x20529a`（容器 magic `0x41528030`，runtime offset `0x4600`、長 410,688、load `0x204000`，映像 SHA `fc8449cc…`）；pins 26／26、FCH keys 25／25、flash table 19／19 已驗證取出；io_domains 部分（bit 2 SET 已證，bit 1 未證實，草稿用 0）；**defaults 704 筆 704／704 已還原**——以有界 RISC-V + T-Head 模擬器（`analysis/bb-demo/rv32emu.py`）執行 init 函數 `0x223abc`（794 次 BB 寫入，302 nonzero，deterministic），輸出 `defaults.json`，已寫入 `patches/ascent-f401.c` 並移除 `#error` 防護；`gcc -fsyntax-only` 通過，`validate_board` 條件 PASS。仍是主機端草稿，待實機驗證。完整記錄見 `bb-demo-derivation.md` §13，工具在 `analysis/bb-demo/` |
| C2 | `AR_PINS_BEFORE_FACTORY`／`AR_EXPLICIT_IO_DOMAINS`／`AR_FACTORY_OPTIONAL` 是否需要 | ✅ **已決議（2026-12-11 下午）**，見 `open8030-flags-f401.md`：PINS_BEFORE_FACTORY **開**（原廠先 pin-mux 後 factory，同 P1 眼鏡）；EXPLICIT_IO_DOMAINS **不開**（CX10 `io_domains=0` 時開與不開行為相同；P1 的 2 會清掉原廠設起的 bit 2，不可抄；翻案條件：實機讀 GPIO+0 若 bit 1=0，則改 `io_domains=4`＋開旗標）；FACTORY_OPTIONAL **暫不開**（CX10 有 JEDEC factory 表如 VRX，P1 開是因 `flash_parts=NULL`；翻案條件：首次 RAM-boot factory 讀取失敗或 host calibration 已確認）。三項皆未寫入 defconfig 草稿，寫入時以決議文件為準 |

### D. 被實機量測擋住 — 🔴 需原廠系統 + 量測

| # | 項目 | 擋住點／量測方法 |
|---|---|---|
| D1 | GM8827C I2C bus／位址 | 不在任何檔案裡。**新線索（2026-12-11 開機 log）**：`run.sh` 的 `i2cdetect -y -r 4` 輸出顯示 i2c4 上有兩個裝置：`0x3e`（LCD bias，已知）與 **`0x39`（未知，GM8827C 候選）**。驗證：邏輯分析儀掛 i2c4 SDA/SCL 抓開機初始化，看 15 筆暫存器表寫入是否送往 0x39；或登入後 `camera -r 4 0x39 0x0000 2 2` 讀 0x4401（見 `hardware-verify.md`） |
| D2 | GM8827C PDWN：GPIO20 vs GPIO68 | 兩份原廠腳本說法衝突。量測：顯示亮著時唯讀讀兩腳的值（見 `hardware-verify.md`） |
| D3 | GPIO65：MPU CS vs ADV7280_INT | **已擱置（2026-12-11 使用者決定：頭追不重要、可捨棄）**。DTB + 驅動說 MPU CS，`run.sh` 說 ADV7280 INT；fpvOS 移植不做頭追，GPIO65 不再是 blocker。僅當日後要 AV-in 時才需回頭確認。旁證（2026-12-11 開機 log）：`run.sh` line 152 寫 gpio65/direction 失敗（nonexistent directory＋Device or resource busy），表示 GPIO65 已被 kernel 驅動占用，與 DTB 的 MPU6509 CS 一致 |
| D4 | 電池 divider／fit | 原廠無擬合表，HAL 內部換算。量測：量 ADC ch 1 pin 電壓對 code，或找 HAL／驅動的換算；否則 kernel 的 `vin-divider`／`vin-fit` 填不出來 |
| D5 | DRAM 實際大小 | **已確認（2026-12-11 開機 log）**：U-Boot `DRAM: 512 MiB`、DDR 3200；userspace sysinfo total 240,287,744 bytes（≈229 MiB），與 256 MiB Linux 視窗＋保留區一致，現行 DTS 切分可維持。原廠 DTB 的 1 GiB 是模板值 |
| D6 | QSPI flash 位置 | 原廠 DTB 列 4 個 qspi 子裝置（2× spi-nor + 2× spi-nand，VRX 原廠 DTB 也一樣，是共用模板）。量測：確認 NAND 在哪個 CS 上；影響 DTS `flash@0` 是否正確 |
| D7 | CPU1 帶起 | 原廠 cpu0 是 `ar-spin-table`、cpu1 是 `psci`；DTS 照上游 VRX 用雙 psci。量測：正式 kernel 開機看 CPU1 能否上線，否則退回 preflight 形狀（刪 cpu1、`maxcpus=1`） |
| D8 | 溫度驅動 offset | 上游 `ar9311_temp` 驅動的線性換算 offset 是 1373400，原廠 CX10 擬合是 1367648，差約 0.58°C。量測／決定：接受約 0.6°C 誤差，或給驅動加 per-board offset（驅動層改動，不在 DTS） |

### E. 被實機 GPT／開機驗證擋住 — 🔴 需實機，順序在最後

| # | 項目 | 擋住點 |
|---|---|---|
| E1 | Backend 佈局 GPT 驗證 | `layout.h` 的 `ar9311_stock_bank()` 讀實機 NAND 上兩份 GPT 紀錄判定原廠槽位；映像清單偏移 ≠ GPT 證明。需 CX10 實機 GPT 讀數（或 `F401_GPT_OK` 預檢結果） |
| E2 | RAM boot（kernel／DTB／initramfs 上機） | 需實機開機測試；preflight 映像是主機驗證，未上機 |
| E3 | NAND 辨識與安裝（`.fwu` 寫入閒置槽位） | 需 E1 + E2 + 備份／回復計畫；正式安裝只寫 GPT 決定的非原廠閒置槽位 |
| E4 | 顯示點亮（色條／翻頁）、解碼測試、無線電連線／影像 | 需 E2 + D1–D3 解決；再做實機飛行動態測試 |

### F. 上游缺件總覽（B + C 的集合，給上游 PR 用）

- `BR2_FPVOS_BOARD_ASCENT_F401`（B1 patch，ready）
- `profiles/ascent-f401.c`（C1，Blocker 1 已解決，待實機 RF 驗證）
- `BR2_PACKAGE_FPVOS_UPDATE_ASCENT_F401` backend（B3 fork，GPT-gated）
- ar9311-firmware CX10 韌體包（B6 patch，ready；官方檔案比對待辦）
- `ascent-f401-bt1120` display profile + GM8827C I2C config 驅動（B7，2026-12-12 BT.1120 修正，見 §6）
- 前面板按鍵 ADC 輸入路徑（B8 Kestrel patch，待上游合併＋runtime 重建）
- MPU6509 board support（D3-gated）
- kestrel-native runtime：不需新條目（B2 已決議，用共用 `ascent`；合併後重建＋re-pin）
- Flasher `ascent-f401` 裝置支援（B5 JS 草稿；ASW board＝1 與 RSA key 已驗證）
- fpvOS_usb `boards/ascent-f401/`（B11 草稿）
- 三個套件的 `depends on`（B12 patch，ready）

---

## 2. DTS 最終檢查結果（2026-12-11，對照原廠 DTB + 上游）

對照 `analysis/stock-cx10.dts`、`stock-vrx.dts` 與上游
`ar9311.dtsi`、`ascent-gnd485.dts`、`betafpv-p1-goggle.dts` 後，
修正 3 處，測試從 56 項增至 59 項，全通過：

1. **過時註解修正**：檔頭曾寫「CX10 的 radio reset GPIO 不在證據裡」——
   錯誤。GPIO3 已由原廠 `run.sh`／`sdio_cfg.sh`／`loop_boot_ar8030_sdio.sh`
   證實（與 VRX 數字相同，但取自 CX10 腳本，不是抄來的）。
   註解已更正。
2. **`&soc_temp` 供電通道移除（重要）**：原先給了 `vin-channel = <1>`。
   查上游 `ar9311_temp` 驅動（`br-external/package/ar9311-temp/src/ar9311_temp.c`）
   後確認：(a) `vin-fit` 是**電源（in0）**的換算，不是溫度的；
   VRX 的三段 fit 是 board-485 專用，CX10 原廠沒有電池擬合表，
   填不出來；(b) P1 眼鏡的做法是 `&soc_temp` **不帶** supply channel、
   同時開 `&adc`，並註明「兩邊暫存器視窗在 0xa108000 重疊，有 supply
   channel 的話 temp 驅動會在 ADC 驅動背後取樣」；(c) `vin-channel`
   單獨存在時（無 fit、無 ratio）驅動根本不會開 in0，本來就無效。
   改為 P1 做法：`&soc_temp` 不帶 supply channel，`&adc` 照開，
   電池（ADC ch 1）等 divider／fit 量出來再接。
3. **PWM 映射確認**：上游 `ar9311.dtsi` 的 `pwm0` 是 `pwm@1000000`
  （reg 0x01000000），原廠 DTB 的 `pwm@08000000` 也是 reg 0x1000000，
   所以上游 pwm0 **就是**原廠 pwmchip0，`pwms = <&pwm0 5 20000>`
   有證據了。註解從「待確認」改為「已確認」。
4. **其餘對照無出入**（已註記，不改值）：
   - 記憶體 256 MiB Linux 視窗：跟上游 VRX／preflight 一致；
     原廠 DTB 寫 1 GiB（VRX 原廠 DTB 也一樣，是共用模板值），
     UART log 說 512 MiB——真實 DRAM 大小列為 D5 待驗證。
   - CPU0／CPU1 雙 psci：跟上游 VRX 一致；原廠 cpu0 是
     `ar-spin-table`、cpu1 是 psci，已註記。
   - USB `dr_mode = "peripheral"`：跟上游 VRX 一致（原廠寫 otg）。
   - QSPI 單一 `flash@0` spi-nand：跟上游 VRX 一致；原廠 DTB
     列 4 個子裝置是共用模板，已註記（D6）。
   - `&adc` 有開但目前沒有 kernel 消費者：按鍵走 I2C 不是 ADC，
     電池 divider 未知——保留開啟，供未來電池 IIO 消費者接上。

---

## 3. 建議順序（2026-12-11 更新）

1. **Patch 草稿已完成**（B1–B8、B11、B12）：Kconfig、`build.sh` case、
   backend fork、`Config.in` patch、韌體包 patch、display profile patch＋
   GM8827C 驅動骨架、Kestrel 按鍵 patch、Flasher JS 草稿、fpvOS_usb
   board 目錄、`depends on` patch 都在 `patches/`，清單與狀態見
   `patches/README.md`。五個 fpvOS 樹 patch 已在複製品上試貼通過。
2. **bb_demo 推導已完成**（C1）：early initializer 已定位，pins／FCH／flash
   已取出，704 筆 defaults 已由有界模擬還原並寫入 `ascent-f401.c`
   （`#error` 已移除，`validate_board` PASS；見 `bb-demo-derivation.md` §13）。
3. **主機端驗證已做**（2026-12-11）：`make ascentf401_defconfig`
   在複製品上通過（52 個符號全數落地，0 丟棄）；kernel patch 在
   linux-6.18.36＋49 個既有 `linux-patches` 後試貼通過；extractor
   實測通過；Board 401 測試 59 項全通過；`dtc` 檢查通過（B9）；
   `gm8827c.c` 對 vanilla linux-6.18.36 真實編譯通過（`W=1`，`=m`／
   `=y` 皆零警告零錯誤，驅動未改）。完整 Buildroot 編譯已於
   2026-12-11 在複製品跑（toolchain＋kernel＋多數套件完成，抓到並
   修掉 ar-display patch 的 -F0 context 問題與 profile.json 的
   restore_sources 不一致；續跑後 rootfs／`.fwu` 已產出並驗證
   （kestrel runtime 無 Docker cross-build 開發版、ar_libre 同 pin
   編譯，見 `patches/README.md`「驗證」第 9、10 項）。`.fwu` 是
   主機端產物，未上機、不可刷，顯示／按鍵仍待 D1/D2 與 gnd401。
4. **實機量測**（D1–D8，`hardware-verify.md`，唯讀）：GM8827C bus／位址、
   PDWN、GPIO65、電池 divider、DRAM、QSPI CS。量完回填，解開 DTS／
   bridge 驅動／updater 的最後未知數。
5. **上游整合打包**：把 `board-401/` 移入上游 `board/ascent-f401/`，
   按 `patches/README.md` 的順序貼上 patch，跑 `./build.sh ascent-f401 all`
   （主機端編譯，先對 `profile.json` 的 limits 檢查產物大小）。
   Kestrel `gnd401` 合併後，`ascent` runtime 需重建並 re-pin。
6. **實機開機驗證**（E1–E4）：GPT 讀數 → RAM boot → 顯示／解碼／
   無線電 → 備份／回復計畫 → 寫入閒置槽位 → 飛行動態測試。
   每一步都要有回復手段才往下一步走。

## 4. 資料盤點（本計畫的證據來源）

| 來源 | 位置 | 用途 |
|---|---|---|
| 移植計畫 | `~/workspace/fpvOS-ascent-goggles/CX10-F401-PORT-PLAN.md` | 全貌與決策紀錄 |
| 成果報告 + 壓縮檔 | `CX10-F401-REPORT-2026-12-11.md`、`dist/CX10-F401-fpvos-port-2026-12-11.zip`（46 檔） | 已交付的彙整 |
| Board 401 骨架 | `board-401/`（DTS、radio.json、keys.json、power-temp.md、gm8827c-init.json、profile.json、defconfig、測試 59 項） | 移植本體 |
| 分析腳本 + 解包 | `analysis/`（`extract_stock_fs.py`、`reassemble_ubifs.py`、`disasm_elf.py`、`disasm_mpp.py`、原廠 DTB 反組譯、原廠腳本、bb_demo、bb_config） | 證據來源 |
| 上游整合草稿 | `upstream-integration/INTEGRATION.md`、`hardware-verify.md`、`patches/`（本次新增）、`bb-demo-derivation.md`（本次新增） | 上游對照與待辦 |
| 上游 fpvOS（唯讀） | `~/workspace/fpvOS-upstream/`（commit `61f4aaa`） | Kconfig、build.sh、VRX／P1 board、fpvos-update、ar9311-temp 驅動 |
| Open8030 方法論（唯讀） | `~/workspace/Open8030-ref/`（2026-12-11 clone，`profiles/README.md`） | bb_demo 推導方法 |
| 使用者自有專案 | `~/workspace/ascent-cx10-f401-fpvos/`（RAM preflight 已主機驗證） | 參考與 preflight 映像 |
| Artosyn 逆向工程庫 | `~/workspace/Artosyn-Reverse-Engineering/`（Gnd485 裝置研究、AR8030 暫存器表、`gnd485-nand-and-gpt.md`、`gnd485-ram-boot.md`、SDR 解調） | 交叉對照：AR8030 方法學、Gnd485 GPT／RAM-boot 經驗 |
| fpvOS Flasher | `~/workspace/fpvOS_flasher/`（`devices/ascent-vrx.js`、`fpvos-ar9311.js`） | Flasher 端對照 |

## 5. 限制（重申）

- 主機端草稿／待實機驗證；不寫 NAND、不宣稱可刷機或已驗證上機。
- 不做 U-Boot 密碼繞過、窮舉、patch、USB RAM／download mode 入口。
  `cx10-clean-probe.sh`、`stage_clean_probe.py`、`patch_uboot_digest.py`
  不在交付物內，不繼續、不測試。
- 不抄 VRX／P1 的硬體值；凡事以原廠 18.21.17 解包證據為準，
  證據不足寫「未證實」。

---

## 6. BT.1120 修正（2026-12-12，任務 A）

顯示架構更正（證據見 `goggles-l-fork-comparison.md` + 本次回溯）：
CX10 是 **16-bit BT.1120 平行 VO → GM8827C（TTL-to-LVDS）→ LCD**，
DSI 不啟用。已落地：

- **ar-display profile** `ascent-f401-bt1120`（kernel 0049，
  `patches/ar-display-f401.patch` 重產）：raster 2200×1125
  （Hpw280/Vpw45、fp/bp=0、148.5 MHz）、fixed-mode panel driver
  `panel-ascent-f401-bt1120.c`、vo binding enum +
  `artosyn,pll-syscon`。CSC 表/clamp 與 dither **已回原廠驗證**
  （dc_set_output_csc .rodata 0x3189c0、ar_ldy devmem）；
  PLL 目標頻率 594/297 MHz 已驗證（dc_power_on claim/bind/set）。
  **未證實（code 標 UNVERIFIED）**：VO_DPI_CTRL=0x00110211、
  VO_DVP_OUT_CTRL=0x002c0181、PLL 暫存器編碼——非原廠字面值，
  原廠為欄位組裝，現值取自平行 fork（作者回報同型號可刷）。
- **DTS**：`&vo` 直掛 panel、`&dsi` disabled、無 vo→dsi endpoint、
  PDWN **GPIO20 為主**（GPIO68 衝突記錄不驅動）、i2c4/0x39
  GM8827C 候選節點、mipi_tx_pll syscon。dtc 檢查通過（見 §6 驗證）。
- **GM8827C driver**（0050，`patches/gm8827c.c` 重寫 236 行）：
  獨立 I2C client（非 DRM bridge、無 DSI attach）；先讀 detect
  reg 0x0000，**只有 0x4401 才送 15 筆表**，失敗只 log 不擋開機。
- **面板時序**：`S45ascent-f401-panel` 重演 stock run.sh
  （偏壓 0x3e、VCC→VS→RST→STBYB、背光、PDWN GPIO20）。
- **按鍵**：kestrel `gnd401` patch（i2c-1 0x54）套入開發
  runtime 重建；radio 維持 ascent-f401.c Open8030 profile +
  board radio.json（未抄 fork ADC/radio）。
- Host tests 更新顯示項後 **65 項全過**。編譯產物與驗證見
  `patches/README.md`「驗證」第 11 項。實機未驗證清單不變：
  D1（0x39 身份）、D2（PDWN）、DPI/DVP/PLL 編碼、點亮、按鍵、
  radio link、GPT/RAM boot/安裝。

## 7. 刷入套件（2026-12-12）

BT.1120 .fwu + 本地 flasher-cx10（自寫 CX10 profile、吸收作者 gl2
bootstrap 通道、updater 換自編 backend、實驗性閘門）已完成 host 驗證；
詳見 `flash-package.md`。實機辨識/刷入/回原廠均未驗證，先辨識測試。
