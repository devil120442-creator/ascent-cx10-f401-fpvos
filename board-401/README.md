# ascent-f401 — Caddx Ascent Goggles CX10 / F401 V2.0 board skeleton

上游 fpvOS（`gehee/fpvOS`，issue #22）還沒有 Ascent HD Goggles。
這個目錄是 Board 401 的正式版骨架：以
`br-external/board/ascent-vrx`（Gnd485）與 `p1-goggle`（VR04 HD）
為底，按 CX10 原廠證據改寫的接線與設定。
目標位置是上游 `br-external/board/ascent-f401/`。

## 狀態：骨架，不是可刷的版本

- 已完成：DTS 接線骨架、顯示對應、無線電 pin-mux 與差異清單、
  正式 `radio.json`（從 18.21.17 `bb_config` 衍生）、
  解碼器雜湊（已驗證與 VRX 相同）、radio reset／電源／SD／USB
  腳位、fpvos-update `profile.json`（Board 401）、defconfig、
  linux.fragment、post-image.sh、decoder 啟動腳本、主機端檢查測試。
- 未完成：沒有編譯出的 kernel / DTB / rootfs，沒有 `.fwu`，
  沒有實機測試。以下 TODO 全部解決前，不要拿去編正式版。

## 檔案

| 檔案 | 內容 |
|---|---|
| `dts/ascent-f401.dts` | F401 DTS：NAND 佈局、LCD GPIO、PWM5 背光、VO/DSI（新 profile `ascent-f401-1080p`）、mmc0 SDIO（reset GPIO3）、i2c4 okay、USB hogs、SD／radio regulator |
| `display.md` | 顯示對應：LCD 時序（run.sh 為準）、i2c4 0x3e 偏壓 IC、GM8827C 腳位爭議、與 VRX/P1 的差異 |
| `radio.md` | 無線電對應：pin-mux、18.21.17／18.21.10 檔案比對、reset／電源腳位 |
| `gm8827c-init.json` / `gm8827c-init.md` | GM8827C 橋接器 I2C 初始化表（15 筆，含偵測 0x4401）與 1080p60 時序，從 `libmpp_service.so` 反組譯解出，測試比對 .rodata 原始位元組 |
| `keys.json` / `keys.md` | 按鍵：I2C-1 0x54 前面板 ADC，8 筆電壓表（容差 ±89 mV），SoC ADC 路徑是死碼，GPIO2 match 鍵只給 VRX；測試比對 `ar_ldy_gnd` .rodata |
| `power-temp.md` | 電池（ADC ch 1）、CPU 溫度（protemp 0xA108000 直讀 + 擬合，CX10 約 100°C 關機）、頭追 MPU6509（SPI1，CS GPIO65，IRQ GPIO70；ICM40609 是死碼） |
| `radio-pinmux.json` | 29 筆 pin-mux 機器可讀版（VRX vs 眼鏡） |
| `tools/derive_radio_json.py` | 從原廠 `bb_config_gnd.json` 衍生 board `radio.json`，含 SHA 與差異清單校驗 |
| `profile.json` | fpvos-update backend profile：board_id 401、`Gnd401`、limits（與 `pack_f401.py` 一致） |
| `ascentf401_defconfig` | Buildroot defconfig（多個符號尚待上游新增，見 TODO） |
| `linux.fragment` | kernel fragment（已拿掉 VRX 的 LT9611） |
| `post-image.sh` | 鏡像 VRX 的 post-image，改指 ascent-f401 |
| `rootfs-overlay/usr/sbin/ar9311-media-start` | 解碼器啟動：雜湊不符直接拒絕載入 |
| `rootfs-overlay/etc/default/ar9311-media` | 解碼器雜湊（已驗證：`99bc74cd…`，與 VRX 相同） |
| `tests/test_board401.py` | 主機端檢查：`python3 tests/test_board401.py` |

## 驗證過的依據

- NAND 佈局：原廠 18.21.17 映像清單，kernel `0xb40000`/6 MiB、
  dtb `0x1140000`/384 KiB、userapp0 `0x11a0000`/21 MiB、
  userapp1 `0x26a0000`/21 MiB。
- 顯示：原廠 18.21.17 `run.sh` 的 LCD GPIO、上電順序
  （VCC → VS → RST → STBYB，含真實 sleep）、i2c4 0x3e 偏壓 IC、
  PWM5（20000/19000）、1920×1080 framebuffer。
- 原廠 DTB 完整反編譯：與 VRX DTB 只差 i2c4 一行（907 行）。
- 無線電：`radio-comparison.json` 的 29 筆 pin-mux；
  18.21.17 `bb_config_gnd.json` 與 18.21.10 完全相同，
  `bb_demo` 換了新版（429,056 bytes）；reset GPIO3、3V3 GPIO12、
  SD GPIO14/36、USB GPIO9/10 都由原廠腳本確認。
- 解碼器：CX10 18.21.17 `usr/bin/chagall.bin`（998,144 bytes）
  SHA-256 `99bc74cd…`，與 VRX blob 完全相同。
- 打包限制：使用者專案 `pack_f401.py` 的 Board 401
 （kernel ≤6 MiB、DTB ≤384 KiB、rootfs ≤16 MiB）。

## 待辦（按順序）

1. **實機驗證（靜態分析已到極限）**：
   - GM8827C I2C bus／位址：open 設定第一 word 是 1（像 i2c-1，
     未證實），位址不在任何檔案裡。原廠有內建探測工具
     `usr_data0/bin/camera`，可在原廠系統上掃 bus、讀
     暫存器 0x0000 比對 0x4401。
   - GM8827C PDWN：GPIO20（run.sh）vs GPIO68（clean 腳本）。
   - MPU CS：GPIO65（DTB + 驅動）vs ADV7280_INT（run.sh）。
   驗證完才能寫 kernel 的 GM8827C bridge 驅動（I2C client +
   初始化表）與 `ascent-f401-1080p` display profile（1080p60 時序）。
2. **按鍵**：按鍵處理在 `ar_ldy_gnd` binary 裡，不在腳本裡。
   不要抄 VRX 的 i2c3 0x54，也不要抄 P1 的按鍵梯。
3. **電池擬合**：量測 CX10 的 vin 擬合係數，不要抄 VRX board 485 的。
4. **頭追 MPU6509**：原廠 DTB 有節點（spi@08140000、CS bank C pin 20、
   IRQ bank C pin 25），但 DTB 是共用樹且與 ADV7280_INT 說法衝突，
   先不加節點，等確認。
5. **上游新增**：Kconfig `BR2_FPVOS_BOARD_ASCENT_F401`、
   Open8030 `profiles/ascent-f401.c`（配 18.21.17 的 `bb_demo`）、
   fpvos-update `ascent-f401` backend、decoder 韌體包。
6. **編譯**：在上游樹裡放進 `board/ascent-f401/` 後跑
   `./build.sh ascent-f401 all`，先檢查產物大小符合 `profile.json`
   的 limits，再談實機。

## 刻意沒抄的東西

- VRX 的 LT9611 HDMI bridge、`ascent-hdmi` profile、GPIO3 radio reset、
  GPIO41/12/35 電源、board 485 供電擬合、chagall.bin 雜湊。
- P1 的 QY45043A0 panel、GPIO23 radio reset、GPIO100 共用電源、
  按鍵梯電壓、chagall.bin 雜湊。
- 任何一個被抄過來的值，在測試裡都有對應的否定檢查
  （見 `tests/test_board401.py`）。

## 檢查

```sh
cd board-401
python3 tests/test_board401.py
python3 tools/derive_radio_json.py --self-test
```
