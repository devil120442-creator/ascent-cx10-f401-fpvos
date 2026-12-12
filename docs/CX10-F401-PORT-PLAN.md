# fpvOS for CADDX Ascent Goggles CX10 / F401 V2.0 — 移植計畫

目標：CADDX Ascent Goggles CX10，F401 V2.0 主板，原廠 `Ascent_L_Gnd_18_21_17`
上游：gehee/fpvOS（`next` 分支，2026.11.beta1），上游議題 #22「Add support for Caddx Ascent HD Goggles」
使用者專案：devil120442-creator/ascent-cx10-f401-fpvos，tag `cx10-f401-preflight-2026-12-10`

## 已驗證（2026-12-11，我在這台機器上重跑過）

- 發行包 SHA-256 相符：`8543f7e71915415a661f9919ca31bed3e4a03e503d1e329c7219e4874e8c2c7f`
  `Ascent-CX10-F401-files-2026-12-10-public.zip`，80,245,796 bytes
- RAM 預檢包 host 校驗通過（`f401-install/stage_recovery.py`，不含 USB）：
  - `kernel.ar9311.img`：5,528,064 bytes，`0x24400000`
  - `ascent-f401-preflight.dtb`：2,926 bytes，`0x22080000`
  - `ascent-f401-preflight.uimg`：815,598 bytes，`0x26000000`
  - 這三個位址與原廠開機紀錄的 `Regenerate:` 行完全一致：
    `mtd read spi-nand0 0x24400000 0xb40000 0x600000; mtd read spi-nand0 0x22080000 0x1140000 0x60000; bootm 0x24400000 - 0x22080000`
- 原廠映像清單（`inspect_stock.py`）：model_id 1，版本 18.21.17，
  SHA-256 `1407d442e454d62e67d4f24fd8e43b899bd046792dd819471af181308387c582`
  - kernel `0xb40000` / 6 MiB，dtb `0x1140000` / 384 KiB
  - userapp0 `0x11a0000` / 21 MiB，userapp1 `0x26a0000` / 21 MiB（雙槽）
  - boot-protected `0`–`0xb40000`，含 vendor/factory/bl31/env/uboot
- 開機紀錄：U-Boot SPL 2020.10，Artosyn PROXIMA 9311，DRAM 512 MiB，SPINAND，
  `artosyn,proxima-9311`，`hw_ver=0x20`（32），UART 1.8 V / 1,152,000 baud 8N1
- 原廠 DTB 比對：CX10 18.21.17 與 Ascent VRX 18.21.10 的 DTB 字串幾乎完全相同，
  唯一差異是 `i2c4@01208000` 在眼鏡為 `okay`，在 VRX 為 `disabled`。
  DTB 內沒有 panel / LT9611 / HDMI bridge 節點，顯示應由 userspace 經 VO/DSI
  或 `ar_framebuffer` 驅動，尚未從原廠 `run.sh` / `gui_run.sh` 確認。
- 無線電比對（18.21.10 VRX vs 眼鏡，`radio-comparison.json`）：
  - `bb_demo_gnd_3v3.img` 不同（431,104 vs 428,544 bytes），`bb_config_gnd.json` 不同，
    `loop_boot_ar8030_sdio.sh` 不同（2,876 vs 840 bytes），`run.sh` / `gui_run.sh` 不同
  - `artosyn_sdio.ko` 相同，`boot_ar8030_sdio.sh` / `sdio_cfg.sh` 相同
  - Pin-mux 差異：A1 154→25，A2 153→26，C0 34→75，C3 37→158，C4 38→157，
    D11 51→156，D12 52→155；A0、A3、B2 在眼鏡側缺失
  - 結論：不能直接沿用 VRX 的 Open8030 `ascent-vrx.c` profile，需要眼鏡專用的
    radio profile / `radio.json`，以眼鏡的 `bb_demo` / `bb_config` 為準。

## 目前卡住的地方（按優先順序）

### 1. RAM 啟動入口 — 最大的 blocker
- U-Boot 可以中斷 autoboot 停在 `=>`，但執行 `version` 就出現
  `### Please input uboot password: ###`，命令被鎖。
- 原廠 USB `clean` 模式列舉為 `1D6E:0101`（COM24），已確認可收齊
  5,838,934 bytes / 90 chunks，`FILE_END` 回 `OK`，之後狀態停在 0%，
  代碼 `-3`（找不到更新檔）。這是原廠 ASW/OTRA 更新服務，不是 fpvOS 的
  更新服務；它在找 `.img` 候選檔，預檢 ZIP 本來就不會被它安裝。
- U-Boot 的 USB 下載介面 `1D6B:0100` 在 CX10 上從未列舉出來。
  上游 AR9311 文件的 RAM boot 流程要求先在 U-Boot 下
  `artosyn_hid_upgrade 0`，而這正是被密碼鎖住的那一步。
  上游 VRX 的筆記也寫過同一件事：因 U-Boot 拒絕開發密碼，RAM boot
  試驗無法進行，且未改 bootloader 或 persistent env。

### 2. 顯示 — 尚未對應
- F401 預檢 DTS 只有 UART0、watchdog、cpu0（刪 cpu1）、256 MiB mem、
  ATF 保留區，沒有顯示、MTD、SPI、無線電、GPIO、I2C。
- VR04 HD / HD Pro 是最接近的參考：同為 AR9311 + 內建面板眼鏡，
  但 CX10 的面板橋接方式、背光、按鍵 ADC、頭追、電池都還沒對應。

### 3. 正式安裝後端 — 尚未建置
- `pack_f401.py` 已可打包 Board 401 `.fwu`（kernel ≤6 MiB、DTB ≤384 KiB、
  rootfs ≤16 MiB），但正式核心、正式 DTS、含 `Gnd401` 更新後端的
  rootfs 都還沒建置，實機安裝、寫後讀回、冷開機、回復測試都待做。

## Board 401 骨架（2026-12-11 已建，host-only，未實機）

位置：`~/workspace/fpvOS-ascent-goggles/board-401/`，主機端檢查
`python3 tests/test_board401.py` 全數通過（59 項，2026-12-11 重跑），
`tools/derive_radio_json.py --self-test` 通過。

- `dts/ascent-f401.dts`：F401 DTS 骨架。以 VRX DTS 為底，NAND 佈局
  與原廠映像一致；LCD GPIO 17/19/105/106/107/108/109、PWM5 背光、
  VO/DSI 新 profile `ascent-f401-1080p`、mmc0 SDIO（reset GPIO3、
  3V3 GPIO12）、mmc1（GPIO14/36）、USB hogs（GPIO9/10）、
  i2c4 okay（i2c4 節點在 board DTS 自行定義，共用 `ar9311.dtsi`
  只有 i2c0/i2c1/i2c3，沿用 Skyzone 寫法）。
  DSI `port@1` 故意留空，不自創 GM8827C compatible。
  GM8827C PDWN 只 hog GPIO68，run.sh 的 GPIO20 說法列為爭議待決。
- `display.md`：顯示對應。以正常開機 `run.sh` 為準：
  VCC → VS → RST → STBYB（含真實 sleep）、i2c4 0x3e 偏壓 IC
  （VPOS 6.0 V / VNEG -6.0 V）、PWM5 20000/19000、ADV7280、
  WiFi、蜂鳴器、`board_type=401` → `CX10`。
- `radio.md` + `radio-pinmux.json` + `radio.json`：無線電對應。
  29 筆 pin-mux 全列（10 筆不同）；`radio.json` 已從 18.21.17
  `bb_config_gnd.json` 衍生（52 條差異，與比對清單一致）。
  18.21.17 的 `bb_config` 與 18.21.10 完全相同，
  `bb_demo` 換了新版（429,056 bytes，`fc8449cc…`）。
- 解碼器雜湊已驗證：CX10 18.21.17 `usr/bin/chagall.bin`
  （998,144 bytes）SHA-256 `99bc74cd…`，與 VRX blob 完全相同。
  記錄在 `rootfs-overlay/etc/default/ar9311-media`。
- `tools/derive_radio_json.py`：從原廠 `bb_config_gnd.json`
  衍生 board `radio.json`，校驗 SHA 與差異清單，不合就停。
- `profile.json`：fpvos-update Board 401（board_id 401、`Gnd401`、
  limits 與 `pack_f401.py` 一致）。
- `ascentf401_defconfig` / `linux.fragment` / `post-image.sh`：
  鏡像 VRX，已拿掉 LT9611；多個符號尚待上游新增。
- 原廠 userspace 解出工具：`analysis/extract_stock_fs.py`
  （OTRA 分割區 → UBI → SquashFS，LZ4 block 修補）與
  `analysis/reassemble_ubifs.py`（UBIFS 節點 CRC 校驗後按 inode
  重組 usr_data0，55 個檔案）。解出物在
  `analysis/stock-userapp/`（含 `chagall.bin`、499 檔清單）與
  `analysis/stock-usrdata/`（含 `run.sh`、radio 腳本、manifest）。
  原廠 DTB 已完整反編譯（`analysis/stock-cx10.dts`），與 VRX DTB
  只差 i2c4 一行。

GM8827C 初始化已解出（2026-12-11）：`mpp_service.app` 是 6 KB
launcher，顯示程式碼在 `usr/lib/libmpp_service.so`（反組譯，
`analysis/disasm_mpp.py`）。橋接器是 I2C 從設備（device 名
`cam_ser.camhw.i2c`）：偵測讀 reg `0x0000` 須回 `0x4401`；
前置 reg `0x0002` = `0x0010` 再 = `0x0000`；15 筆暫存器表
（每筆寫完讀回比對）；最後 2-byte 寫入 `00 08`。時序
1920×1080@60，標準 148.5 MHz（htot 2200、vtotal 1125、
fp 88/4、sync 44/5、bp 148/36）。面板沒有 DSI 命令序列。
完整表與時序在 `board-401/gm8827c-init.json` / `.md`，
測試會比對 .rodata 原始位元組。

按鍵已解出（2026-12-11）：`ar_ldy_gnd`（未 strip、含 DWARF）；
實際走 I2C-1 0x54 前面板 ADC（不是 VRX 的 i2c-3），
reg 0 讀 2 bytes，mV = ((raw>>4)&0xff)*12.9，
8 筆表（right 1200 / left 1000 / up 800 / down 1600 /
ok 1400 / match 1800 / rec 400 / esc 600，容差 ±89 mV），
見 `board-401/keys.json` / `.md`。SoC ADC 按鍵梯是死碼，
GPIO2 match 鍵只給 VRX。

電池／溫度／頭追已解出（2026-12-11）：電池是 SoC ADC ch 1
（mV 直讀，無擬合表）；CPU 溫度是 userspace 直讀 protemp
0xA108000，`temp_°C = raw*0.532 - 136.76`，
CX10 約 100°C 關機（VRX 約 120°C）；頭追是 MPU6509，
SPI1（reg 0x1102000），1 MHz mode 3，CS GPIO65，IRQ GPIO70，
驅動是 cx401 build，ICM40609 userspace 程式碼是死碼。
見 `board-401/power-temp.md`。

上游整合現況（2026-12-11）：Kconfig／`build.sh`／fpvos-update
Config patch／韌體包 patch／`depends on` patch 五個 fpvOS 樹 patch
已在複製品上試貼通過；`make ascentf401_defconfig` 通過（52 個符號
全數落地）；Open8030 `ascent-f401.c` 的 704 筆 defaults 已由有界模擬
還原（`validate_board` PASS）；GM8827C 驅動骨架（`gm8827c.c`）＋
display profile patch 已完成；Kestrel 按鍵 patch（`gnd401`）已完成；
Flasher JS 草稿已完成（ASW board＝1、stock RSA key 與 VRX 相同已驗證）。
清單與狀態見 `upstream-integration/patches/README.md`，
工作清單見 `upstream-integration/WRITE-PLAN.md`。

待辦：實機驗證 GM8827C I2C bus／位址（open 設定第一 word
是 1，未證實；原廠有 `bin/camera` 探測工具）與 PDWN 腳位
（GPIO20 vs GPIO68）、MPU CS GPIO65 vs ADV7280_INT、實機 GPT、
官方 Drive 檔案下載比對。骨架不是可刷版本：沒有 kernel /
DTB / rootfs，沒有 `.fwu`，沒有上實機。

## 原廠韌體下載

- Caddx 官網下載頁：https://caddxfpv.com/pages/download
  → Ascent Firmware V18.21.17 → Google Drive 檔案
  https://drive.google.com/file/d/1UDTUDsWCq43LN-h0F7S7MYFAmleHUda9/view?usp=sharing
  （瀏覽器已驗證連結目標，2026-12-11）。
- 直接用 curl 下載會被 Drive 的病毒掃描確認頁擋下，
  本機仍以使用者發行包內的映像為準（SHA-256 已驗證
  `1407d442…`）。如需重新下載，請用瀏覽器開上述連結。

## 下一步的三條路（建議先做 1a + 2）

### 1a. RAM 啟動入口 — 已停止（邊界）

U-Boot 密碼繞過／窮舉、U-Boot patch、USB RAM／download mode 入口、
stock 更新路徑的變通做法，**不在本工作範圍內，不做、不測試、
不放進交付物**（2026-12-11 已定）。RAM boot（E2）仍列為未驗證，
但不再以這條路推進；目前的工作集中在主機端上游整合（B／C）
與實機唯讀量測（D1–D8，見 `upstream-integration/hardware-verify.md`），
實機開機驗證（E1–E4）留到最後。1b 的預檢程序只在「入口已存在」
的前提下才有意義，本身不產生入口。

### 1b. 若 RAM 入口打通，立即跑預檢
```
setenv bootargs console=ttyS0,1152000 earlycon loglevel=7 mem=256M maxcpus=1 rdinit=/init
setenv fdt_high 0xffffffffffffffff
setenv initrd_high 0xffffffffffffffff
setenv kernel_comp_addr 0x24400000
setenv kernel_comp_size 0x800000
artosyn_hid_upgrade 0
# Linux host, 只接 CX10, 1D6B:0100 出現後：
python3 f401-install/stage_recovery.py f401-install/Ascent-CX10-F401-Install-Preflight.zip --stage-ram
# UART Ctrl-C 離開下載模式後：
bootm 0x24400000 0x26000000 0x22080000
# 成功標誌：F401_GPT_OK stock=userapp… inactive=userapp… / F401_PREFLIGHT_OK
```

### 2. 抽原廠 userspace，對應顯示/按鍵/無線電
- 從原廠 18.21.17 `.img` 的 userapp 分割區解出 `/run.sh`、`/fpv/gui_run.sh`、
  `/fpv/boot_ar8030/bb_config_gnd.json`、`loop_boot_ar8030_sdio.sh`，
  對照 18.21.10 眼鏡版，找出：顯示初始化、面板/背光、按鍵 ADC（I2C 位址、
  各鍵電壓）、頭追（MPU6509，SPI）、電池/DA9062、DVR 路徑。
- 以此為基礎寫眼鏡專用的 Open8030 profile 與 `radio.json`，
  不要直接複製 VRX 的。

### 3. 建 Board 401 完整版（等 1 + 2 有結果後）
- 以 `br-external/board/ascent-vrx` 為底，複製成 `ascent-f401`：
  沿用 AR9311 共用 `ar9311.dtsi`、Linux 6.18、Wave5、QSPI/NAND，
  換成 F401 DTS（i2c4 okay、面板輸出、按鍵、電源），加 `Gnd401` 更新後端，
  再用 `pack_f401.py` 產 Board 401 `.fwu`。
- 首次實測順序：RAM 啟動 → NAND/GPT 預檢 → RAM 啟動更新服務驗證 `.fwu`
  → 寫入非原廠槽位 → 寫後讀回 → 冷開機 → 回復測試。

## 安全底線
- 永遠保留原廠 `Ascent_L_Gnd_18_21_17.img`（SHA-256 見上）與原廠槽位備份。
- 預檢階段唯讀 NAND，不寫入；正式安裝只寫 GPT 判定的非原廠槽位。
- Beta 韌體跑的是飛行用的圖傳鏈路：先 bench 測，再視線內飛，直到信任為止。
- RF 合規由使用者負責，依當地 5 GHz 規定。

## 本地工作區
- 上游：`~/workspace/fpvOS-upstream`（gehee/fpvOS，`next`）
- 使用者專案：`~/workspace/ascent-cx10-f401-fpvos`（README  only，clone）
- 發行包：`~/workspace/ascent-cx10-f401-fpvos/downloads/Ascent-CX10-F401-files-2026-12-10-public.zip`
  解開的文字檔在 `downloads/extracted/`（已排除大檔 `.img` / `.fwu`）
