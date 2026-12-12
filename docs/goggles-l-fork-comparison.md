# CX10 顯示路徑驗證：BT.1120（非 MIPI-DSI）與 goggles-l fork 對照

日期：2026-12-11。對象：第三方 fork `carabidulebabat/fpvOS`
branch `carabidulebabat-goggle-L-target`（commit `4c20899`，2026-12-03，
1 commit / 18 files；bb_demo 二進位未下載，其餘 17 檔存於
`../analysis/goggles-l-fork/`）。該作者裝置據使用者資訊為另一系統的
Goggles L，其分析材料是 Ascent_L_Gnd_18_21_17 韌體，未實機驗證。
本報告不修改 board-401 / DTS，先給結論與修正建議。

## 結論

**CX10（board 401）顯示路徑是 16-bit BT.1120 平行（DVP）VO 輸出，
不是 MIPI-DSI。** fork 的核心主張正確；我們先前
「VO→DSI→GM8827C（DSI-to-LVDS）」假設錯誤。GM8827C 仍在路徑上
（板照絲印、run.sh/clean 腳本 PDWN），但吃的是 TTL/BT.1120 平行
輸入轉 LVDS。DSI 在 CX10 路徑不被啟用。

## 已證實證據（原廠 binary + 實機 boot log）

1. **實機 boot log 直接命中**（`analysis/cx10-bootlog-20261211-212719.log`）：
   `uav_ar_vo_set_res, here-1, res=[1280, 720, 60]...` 之後是
   `test point-2, vo_init_bt1120, 1280,720,60`。CX10 正常開機走
   bt1120 初始化，不是 mipi。
2. **分支條件**：`ar_ldy_gnd` 的 `uav_ar_vo_set_res`（0x43ff18）
   讀 `get_uav_ctx()` 結構首欄，==1 走 `vo_init_bt1120`（0x43d934），
   否則走 `vo_init_mipi`（0x43e058）；同一條件也強制輸出
   1920×1080（0x440064 起）與 bt1120 分支專屬的 dither devmem
   （`devmem 0x08811410/1420/1428`，值 0x80000000/0x6E4CA280/
   0x5D7F91B3，與 fork patch 的 dither 值一致）。
   prj_type 對應先前已證：board 401→1、485（VRX）→2。
3. **DSI 只在 mipi 路徑**：`vo_init_mipi` 呼叫
   `AR_MPI_VO_Dsi_SetAttr` + `AR_MPI_VO_Dsi_Enable`；
   `vo_init_bt1120` 完全不呼叫 DSI API，只做
   SetPubAttr/SetLowdelayAttr/VO_Enable/SetVideoLayerCSC 等。
4. **BT.1120 時序欄位**：`vo_init_bt1120` 的 SetPubAttr 結構含
   h16 欄位 1920（0x780）、280（0x118）、1080（0x438）、45（0x2d），
   即 Htotal 2200（Hpw=280）、Vtotal 1125（Vpw=45），與 fork 的
   raster（fp/bp=0）一致，**不是**我們先前用的 CEA-861 porches
   （88/44/148、4/5/36）。148.5 MHz / 2200×1125@60 本身不變。
5. **HAL enum**：`libmpp_service.so` 的 `HAL_VO_DEV_INTF_STR`：
   1=`VO_DEV_INTF_DVP`、4=`VO_DEV_INTF_MIPI`；
   `HAL_VO_DEV_SUB_INTF_STR`：8=`VO_DEV_SUB_INTF_BT1120`。
   `ar_cfg_start_display` 對 interface 欄位分流 1（DVP）/4（MIPI）。
   `reg_dpi_set`（0x2781b0）寫 VO 暫存器 0x1f40（DPI_CTRL），
   值由 config 結構欄位組裝，非寫死常數。
6. GM8827C 支援 TTL 平行輸入（公開產品頁標題即
   「27 bit CMOS/TTL signal converted into LVDS」），與板上
   位置（AR8030 下方、顯示 FFC 附近）不矛盾。

## fork 對照

### 一致（互相驗證）

- LCD GPIO 電源序列與 straps 105/106/108、PWM5 背光
  （pwm0 ch5、20000 ns）、i2c4 0x3e ±6V bias、256 MiB 記憶體、
  ATF/ramoops/codec 保留區、QSPI 分割偏移（kernel 0xb40000、
  dtb 0x1140000、userapp 0x11a0000/0x26a0000）、USB hog 9/10、
  SD regulator GPIO14/36、radio reset GPIO3、radio 3V3 GPIO12。
- PDWN 選 GPIO20（run.sh 說法；他們未提 GPIO68 衝突，
  S45 script 驅動 GPIO20。屬旁證，非裁決）。
- 按鍵兩張表與位址完全相同（ADC 表 @0x5d4fd8、I2C 表 @0x5d5088，
  電壓值、±79/±89 mV 容差一致）；I2C 解碼公式
  ((raw>>4)&0xff)*3300/256 ≈ 我們的 12.9 mV/LSB。
- `bb_config_gnd.json` 與原廠抽出檔 SHA-256 相同
  （c3c9ebf7…）。dither 三值相同（見上）。

### 差異與證據強弱

| 項目 | fork | 我們 | 判定 |
|---|---|---|---|
| 顯示介面 | BT.1120 DVP，&dsi disabled，panel 直掛 &vo | VO→DSI→GM8827C | **fork 對**（證據如上） |
| raster porches | Hpw280/Vpw45、fp/bp=0 | CEA 88/44/148、4/5/36 | **fork 對**（SetPubAttr 欄位） |
| GM8827C I2C 初始化 | 完全省略（panel driver 空殼、script 只做 PDWN+bias） | 15 筆表+ID 0x4401 已解，driver 草稿 | **未定**（見下） |
| VO 暫存器值 | DPI_CTRL=0x00110211、DVP_OUT_CTRL=0x002c0181（@0x1f70）、PLL 0x0410b016/0x06bbe7dd、CSC 表 | 未做 | **未證實**：這些常數在 libmpp/ar_ldy 中都不是字面值（逐一搜尋無命中）；reg_dpi_set 是欄位組裝。fork 可能由結構欄位推導或推測，需逐值回溯才能採用 |
| 按鍵活路徑 | SoC ADC ch0 為主 + i2c-1 0x54 備援（Dual Auto），DTS 加 adc-keys | i2c-1 0x54 為活路徑，ADC 為 dead code | **我們對**：DWARF 證明 Fxn_key_detect 無呼叫者、fpv_key_input_init 只啟 I2C thread。fork 的 adc-keys 在 CX10 上讀不到鍵 |
| radio.json | 與我們差 349 行 diff（tx_mode 2TX、power 25 等） | 由 CX10 bb_config 衍生、52 處差異逐項驗證 | **我們較強**；fork 來源不明（疑 VRX 版改） |
| radio 電源 | GPIO41 radio-power（抄 VRX）、GPIO35 當 radio vqmmc | GPIO41 未確認不加；GPIO35 原判 WL_REG_ON（WiFi）**已更正（2026-12-12，r19）**：原廠 DTB `regulator-vqmmc-sdmmc0` 即 GPIO35、mmc0 `vqmmc-supply` 指向它，VRX/fork 一致；run.sh WL_REG_ON 標籤並存但 boot log 證 gpio35 kernel-claimed、run.sh 寫入未生效，最終值 1 對應 3.3V state 1（見 `radio-sdio-vqmmc.md`） | **GPIO35 fork 正確、我們漏了**（r13 mmc0 -84/-110、無 /dev/arlink0 即此因，r19 已補）；GPIO41 仍無 CX10 證據，維持不加、我們較強 |
| 射頻韌體 | stock bb_demo+bb_config 直接入 rootfs | Open8030 profile（704 defaults 模擬復原） | 路線不同；fork 法簡單但綁原廠 blob |
| 分割標籤 | vendor-rootfs/fpvos/vendor-data | userapp0/1 等原廠名 | 偏移一致，標籤屬各自慣例 |
| 安裝路徑 | S47 SD update 草稿、script 註解 UART RAM-boot | 無（簽章/密碼卡住） | 雙方皆無 |

## 未證實／推論

- **GM8827C I2C 初始化是否仍必要**：libmpp 內 mipi_bridge init
  （ID 0x4401、15 筆表）存在，但無直接呼叫者（vtable/註冊表
  觸發），boot log 無 bridge 字樣（loglevel 低，不能反證）。
  BT.1120 模式下 bridge 可能仍需 I2C 設定輸入格式/LVDS 參數，
  也可能 strap 預設即可。fork 省略初始化是未驗證賭注；
  我們保留 driver 草稿是正確的。
- fork 的 VO/PLL/CSC 暫存器值來源未交代，採用前需逐值回溯
  config 結構欄位或實機量測。
- PDWN GPIO20 vs 68 仍未裁決（fork 選 20 只是跟 run.sh）。

## 對 D1 與顯示架構的影響

1. **D1 不消失，但性質改變**：若 bridge 在 TTL 模式仍需 I2C
   初始化，bus/address（候選 i2c4/0x39）仍要量；若 strap 預設
   足夠，D1 降為非必要。邏輯分析儀抓 i2c4 同時能回答兩件事：
   有無 15 筆表寫入（必要性）+ 目標位址（D1 本體）。量測計畫
   不變，判讀多一個分支。
2. **ar-display profile 要重做**：`ascent-f401-1080p` 現為
   DSI profile（raster 2293、DSI lane 設定）。應改為 BT.1120
   VO profile：&vo 直掛 panel、&dsi disabled、raster
   2200×1125（Hpw280/Vpw45）、DPI_CTRL/DVP 輸出設定、
   BT.709 limited CSC、dither。fork 的 bt1120 patch 可作骨架
   參考，但暫存器值需先驗證（見上）。
3. **DTS 修正方向**（待使用者核准後動）：&dsi 改 disabled、
   移除 vo→dsi endpoint、panel 節點掛 &vo port、profile 名
   建議改 `ascent-f401-bt1120` 以免誤導；GM8827C 節點仍待 D1。
4. **gm8827c driver**：定位由「DSI bridge」改「TTL-to-LVDS
   bridge 的 I2C 設定」；初始化表本身不變，綁定方式改為
   panel/bridge 複合或獨立 i2c client，待 D1 結果。
5. display.md / gm8827c-init.json 的「DSI-to-LVDS」敘述與
   CEA porches 需更正；keys/radio 部分不受影響。
