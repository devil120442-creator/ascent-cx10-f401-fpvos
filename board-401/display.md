# CX10 / F401 顯示對應

來源：原廠 18.21.17 `usr_data` 內 `/run.sh`（正常開機，8926 bytes，
`../analysis/stock-usrdata/run.sh`）、`userapp0` 內
`/etc/init.d/start_clean_system_fpv_upgrade.sh`（clean 模式），
以及原廠 DTB 完整反編譯（`../analysis/stock-cx10.dts`，與 VRX DTB
逐行比對，只差 i2c4 一行）。
狀態（2026-12-12 BT.1120 修正）：顯示路徑更正為 **16-bit BT.1120
平行 VO → GM8827C（TTL-to-LVDS）→ LCD**，DSI 不啟用（證據：
實機 boot log `vo_init_bt1120`、`ar_ldy_gnd` prj_type==1 分支、
SetPubAttr Hpw280/Vpw45；見
`../upstream-integration/goggles-l-fork-comparison.md`）。
profile 改名 `ascent-f401-bt1120`（kernel patch 0049）、DTS
`&vo` 直掛 panel、`&dsi` disabled、PDWN GPIO20 為主（GPIO68
衝突記錄）、GM8827C driver 改獨立 I2C client（D1 候選
i2c4/0x39、ID 0x4401 驗證才送表、失敗不擋開機）。host 編譯
驗證見 WRITE-PLAN；實機點亮未驗證。

## 面板

- 4.5 吋 LCD，1920×1080，60 Hz，58° FOV（產品規格）。
- 原廠 framebuffer：`ar_framebuffer.ko width=1920 height=1080 format=0`，
  format 0 = ARGB32。GUI（GlassesUI）跑在 linuxfb 1920×1080。
- 原廠 DTB 裡沒有 panel / LT9611 / HDMI bridge 節點。顯示不是由 DTB
  裡的 panel 節點驅動，而是 userspace 經 VO（BT.1120）或 `ar_framebuffer` 驅動。

## LCD 電源時序（以正常開機的 run.sh 為準）

先全部 export 為 output、設 0（ROM 設 1，之後 sleep 0.2 s），
再依序拉高（run.sh 有真實 sleep，clean 腳本的 sleep 是註解掉的，
順序也不同，以 run.sh 為準）：

| 步驟 | GPIO | 名稱 | sleep |
|------|------|--------|-------|
| 0 | — | i2c4 PMIC 0x3e，regs 0x00/0x01 = 0x14（VPOS 6.0 V、VNEG -6.0 V） | — |
| 1 | 19 | LCD_VCC_EN（GPIOA_19，enable VGL/VGH） | 0.1 s |
| 2 | 17 | LCD_VS_EN（GPIOA_17，enable VSP/VSN） | 0.1 s |
| 3 | 109 | LCD_RST_3V3（GPIOG_15） | 0.1 s |
| 4 | 107 | LCD_STBYB_3V3（GPIOG_13） | 0.3 s |
| 5 | — | PWM5 背光（見下） | — |
| 6 | 20（主）/ 68（衝突記錄） | GM8827C_PDWN（見下） | — |

維持 0：105 LCD_UPDN_3V3（GPIOG_11，UD）、106 LCD_SHLR_3V3
（GPIOG_12，RL）。維持 1：108 LCD_ROM_3V3（GPIOG_14）。

## LCD 偏壓 IC：i2c4 位址 0x3e

- run.sh 開機先 `i2cdetect -y -r 4`，讀 0x3e 的 regs 0x00/0x01，
  不是 0x14 就 `i2cset -f 4 0x3e 0x00 0x14` / `0x01 0x14`，
  註解寫 VPOS=6.0V、VNEG=-6.0V。
- 這解釋了為什麼 i2c4 在眼鏡是 `okay`、在 VRX 是 `disabled`：
  它是給 LCD 偏壓 IC 用的 userspace I2C，不是 kernel 驅動節點
  （原廠 DTB 的 i2c4 底下沒有任何 child node）。
- DTS 不需要為它加 child node；fpvOS 由
  `rootfs-overlay/etc/init.d/S45ascent-f401-panel` 重現此步 +
  完整電源時序 + 背光 + PDWN（stock run.sh 順序，best-effort，
  失敗不擋開機）。

## 背光

- PWM5，`/sys/class/pwm/pwmchip0/pwm5`，period 20000 ns，duty 19000 ns，
  enable 1，註解「50KHz default（2K~60K），LCD_A / LCD_K，max bright」。
- `pwmchip0` 就是 `pwm0` 控制器：run.sh 同一個 pwmchip0 的
  channel 0 被當成 1 kHz 蜂鳴器（period 1000000、duty 100000、
  enable 5 ms），與 VRX 的 pwm0 beeper 一致。
  因此 DTS 的 `pwms = <&pwm0 5 20000>` 對應正確。
- DTS 的 `pwm-backlight`：brightness-levels 0–19000 共 11 級，
  預設 0（關）。

## 橋接器：GM8827C（TTL/BT.1120 → LVDS，初始化已解出）

- GM8827C 吃 **TTL/BT.1120 平行輸入**轉 LVDS（不是 DSI→LVDS；
  2026-12-11 更正）。初始化是 **I2C 暫存器寫入**，完整序列見
  `gm8827c-init.md` / `gm8827c-init.json`（`libmpp_service.so`
  反組譯，測試比對 .rodata 原始位元組）：
  - 偵測：讀暫存器 `0x0000` 必須回 `0x4401`（晶片 ID）。
  - 前置：reg `0x0002` = `0x0010`，再 = `0x0000`。
  - 15 筆暫存器表（每筆寫完讀回比對），見 `gm8827c-init.json`。
  - 最後 2-byte 寫入 `00 08`。
  - BT.1120 raster：1920×1080 active、Hpw=280、Vpw=45、fp/bp=0、
    total **2200×1125**、148.5 MHz（SetPubAttr 欄位；不是 CEA
    porches 88/44/148、4/5/36，panel 只廣告 CEA-16 nominal）。
    VO 時序暫存器由既有 driver 公式推得 H_ACT_FP=0x08980780、
    H_SA_BP=0x444c0780、V_ACT_FP=0x04650438、V_SA_BP=0x42328438。
  - 輸出 CSC（已驗證）：`dc_set_output_csc`（0x26b7d8）把
    .rodata 0x3189c0 的 13 筆 BT.709 limited 表寫到
    0x1ec0+i*8，clamp 0x1f28/30/38 = (old&0xff00ff00)|min|max<<16，
    (16,234)/(16,240)/(16,240)。csc index 在 CX10 路徑的選擇
    未端到端追完，entry 0 是 BT.1120 需要的 limited 表。
  - Dither（已驗證）：ar_ldy_gnd bt1120 分支 devmem
    0x08811410=0x80000000、0x08811420=0x6e4ca280、
    0x08811428=0x5d7f91b3。
  - 時脈（目標頻率已驗證）：`dc_power_on`（0x26bf98）
    `ar_clk_src_claim(0x26, 594 MHz)`、bind
    CGU_DVP_SUB_1_2X_PIX_CLK←MIPI_TX_PLL_DIV2、set 297 MHz
    （2×148.5）。**未證實**：PLL 暫存器編碼
    （0x2c4=0x0410b016、0x38c=0x00011400、0x2c0=0x06bbe7dd、
    pixreg 0x701）與 VO_DPI_CTRL=0x00110211 /
    VO_DVP_OUT_CTRL=0x002c0181——在 libmpp/ar_ldy 都不是字面值，
    原廠是欄位組裝（reg_dpi_set 0x2781b0、DVP 組裝 0x2863a0）；
    現值取自平行 fork（作者回報同型號可刷、未獨立驗證），
    code 內已標 UNVERIFIED，待暫存器 dump／邏輯分析儀確認。
- **D1 I2C bus/位址未證實，策略已定**：boot log i2cdetect 顯示
  i2c4 有 0x3e（偏壓，已知）+ **0x39（未知，GM8827C 首要候選）**。
  DTS 在 &i2c4 放 `bridge@39`（compatible `corpro,gm8827c`
  暫定）；driver 先讀 detect reg 0x0000，**只有回 0x4401 才送
  15 筆表**，任何錯誤/不符只 log、probe 仍成功、不擋開機。
  殘餘風險：detect 讀取仍會送到 0x39 的應答者；若真橋接器在
  別處則維持未設定（strap 預設是否足夠未知）。邏輯分析儀抓
  i2c4 可同時確認有無 15 筆表 + 目標位址。
- **D2 PDWN**：run.sh（正常開機）GPIO20、clean 腳本 GPIO68。
  決議（2026-12-12）：**GPIO20 為主**（正常開機腳本 + fork
  獨立同選），GPIO68 記錄衝突、不驅動。DTS hog GPIO20、
  S45 腳本重演 low→high；量測翻案時兩處一起換。
- ADV7280/MPU6509 GPIO65 衝突見 `power-temp.md`（頭追已捨棄，
  不再是 blocker）。

## 和上游兩塊參考板的差異

| | Ascent VRX（Gnd485） | BETAFPV VR04 / P1 goggles | CX10 / F401 |
|---|---|---|---|
| 輸出 | HDMI，LT9611 bridge，`ascent-hdmi` | DSI 直連 QY45043A0 面板，`p1-goggle-1080p` | BT.1120 平行 → GM8827C → 內建 LCD，`ascent-f401-bt1120` |
| 背光 | 無（外接螢幕） | pwm0 channel 1 | pwmchip0 channel 5，19000/20000 |
| LCD 電源 GPIO | 無 | GPIO100 共用 SD/面板電源 | 17 / 19 / 105 / 106 / 107 / 108 / 109 |
| 橋接 power-down | LT9611 reset GPIO107 | panel reset GPIO43、enable GPIO95 | GM8827C PDWN GPIO20（主）/ GPIO68（衝突） |

VRX 的 `CONFIG_DRM_LONTIUM_LT9611` 在 F401 上不要開。
P1 的 `qiyang,qy45043a0` panel 節點不要抄。

## 其他已確認的接線（run.sh）

- USB：GPIO9 = 1 選 device mode，GPIO10 = 0 選 debug（與 VRX 的
  hog 相同，DTS 已加入）。
- HW ID：GPIOA_4/5/6 為輸入。
- WiFi：GPIO35 WL_REG_ON、GPIO104 3V3_WIFI_ENABLE（fpvOS 目前不用）。
- AV 輸入晶片 ADV7280：GPIO65 INT（輸入）、GPIO66 RST = 1、
  GPIO67 PWRDWN = 1。fpvOS 的圖傳路徑用不到，但這些腳位不要挪作他用。
- 蜂鳴器：pwmchip0 channel 0，1 kHz、5 ms（與 VRX 相同）。
- `board_type=401`、`board_ver=16`、`RF_BOARD=16` 寫死在 run.sh；
  `map_board_type`：401 → `CX10`（其餘：485 → CX11、482 → CX20…）。
  `fpv_map_board_type` 檔案內容就是 `CX10`。

## 尚未對應（不要猜）

- 按鍵：已解（`keys.md`）：I2C-1 0x54 前面板 ADC 8 鍵，
  kestrel `gnd401` patch；SoC ADC 路徑是 dead code，勿用。
- 電池／供電：輸入 2–6S / 6–25.2 V。VRX 的 `soc_temp` vin-channel 1
  三段擬合係數是 board 485 專用的，CX10 要重新量測
  （`ar_ldy_gnd` 內的 board 401 擬合表待解）。
- 頭追：原廠 DTB（已反編譯）有 mpu6509 節點，在 `spi@08140000`，
  CS 在 bank C pin 20、IRQ 在 bank C pin 25、1 MHz、CPOL/CPHA；
  run.sh 載入 `inv-mpu6509.ko` + `inv-mpu6509-spi.ko`。
  但原廠 DTB 是 VRX／眼鏡共用的（只差 i2c4 一行），且 CS 腳位
  與 run.sh 的 ADV7280_INT（GPIO65）說法衝突，所以 DTS 先不加
  MPU 節點，等確認上游 dtsi 對應的 SPI 節點與實機驗證。
- RTC：原廠 DTB 有 `artosyn,ar9301-rtc`（0a10c000），DTS 已開 `&rtc`。
  另有一個 `dlg,da9062` PMIC 節點，但在原廠 DTB 是 `status = "disable"`，
  不要加。
- 解碼器韌體：**已解決**。CX10 18.21.17 userapp0 的 `usr/bin/chagall.bin`
  （998,144 bytes）SHA-256 是
  `99bc74cdf1e7ded785c2b65440c983f4e128727eb2bbdf309b14ddde668fd8ac`，
  經抽出比對，與 VRX 的 blob 完全相同。雜湊已記錄在
  `rootfs-overlay/etc/default/ar9311-media`。P1 的 `308b9635…` 不適用。

## 驗證清單（實機）

1. `modetest -M artosyn-vo -c` 找到 DPI connector，
   `modetest -M artosyn-vo -s <id>:1920x1080 -F smpte`；
   dmesg 查 gm8827c detect（0x39 是否回 0x4401）、S45 log。
2. 量測 60.00 Hz 是否穩定、方向是否正確、背光冷啟動是否需要
   先 unblank（P1 有這個問題，CX10 要實測）。
3. 確認 GM8827C 初始化是否必要（0x39 ID、15 筆表有無送達），
   還是 strap 預設 + GPIO 時序就夠；量 PDWN GPIO20/68 哪條動；
   dump VO_DPI_CTRL/DVP_OUT_CTRL/PLL 與 fork 值比對。
