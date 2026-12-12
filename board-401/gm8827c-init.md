# GM8827C 橋接器初始化（已解出）

來源：原廠 18.21.17 `userapp0` 內 `usr/lib/libmpp_service.so`
（4.4 MB）。`mpp_service.app` 本身只有 6 KB，是 launcher，
顯示程式碼都在這個 library 裡。分析方法：AArch64 反組譯
（capstone，`../analysis/disasm_mpp.py`），不是猜的。
機器可讀版：`gm8827c-init.json`（測試會自動比對 .rodata 原始位元組）。

## 架構

- SoC 的 **BT.1120 平行 VO** → GM8827C 橋接器（TTL-to-LVDS）→ LVDS 面板，DSI 不啟用（2026-12-11 更正，見 display.md）。原廠程式碼裡叫它
  `mipi_brige`（原文拼字就是 brige），device 名稱
  `cam_ser.camhw.i2c`。
- 橋接器是 I2C 從設備：初始化是 I2C 暫存器寫入，不是 DSI 命令。
  面板本身沒有 DSI 初始化序列——LCD 是靠 GPIO 上電（run.sh）、
  i2c4 0x3e 偏壓 IC、這份橋接器 I2C 表、以及 BT.1120 VO 時序驅動的。

## 偵測

- 讀暫存器 `0x0000`（2 bytes，大端），必須回傳 `0x4401`，
  否則印 `[mipi bridge] detect error` 並中止。
- 這是 GM8827C 的晶片 ID 檢查。

## 初始化順序

先寫兩個前置寫入（4 bytes，大端 `[reg_hi, reg_lo, val_hi, val_lo]`）：

| 寫入 | 內容 |
|------|------|
| 1 | reg `0x0002` = `0x0010` |
| 2 | reg `0x0002` = `0x0000` |

再跑 15 筆暫存器表（每筆寫完都會讀回同一暫存器比對，值不符就中止）：

| # | reg | val | # | reg | val |
|---|-----|-----|---|-----|-----|
| 0 | 0x0002 | 0x0001 | 8 | 0x0008 | 0x0000 |
| 1 | 0x0002 | 0x0000 | 9 | 0x0006 | 0x0062 |
| 2 | 0x0016 | 0x50af | 10 | 0x0060 | 0x8009 |
| 3 | 0x0018 | 0x0a13 | 11 | 0x000e | 0xfff0 |
| 4 | 0x0020 | 0x002a | 12 | 0x0010 | 0x0000 |
| 5 | 0x000c | 0x0101 | 13 | 0x0014 | 0x0006 |
| 6 | 0x0022 | 0x0840 | 14 | 0x0066 | 0x00ff |
| 7 | 0x0004 | 0x0047 | | | |

最後一個 2-byte I2C 寫入：`00 08`（暫存器指標設到 `0x0800`，
或是橋接器 latch/trigger，意義未完全解出）。

## VO 時序（1080p60，BT.1120 raster）

面板時序表在 `.rodata` 0x3166c4（每筆 36 bytes），
`dc_set_panel` 找不到精確匹配時預設就是 1920×1080@60：

- hactive 1920、htotal 2200（front porch 88、sync 44、back porch 148）
- vactive 1080、vtotal 1125（front porch 4、sync 5、back porch 36）
- pixel clock 148.5 MHz，60 fps
- 這是 libmpp 面板表的 CTA-861 nominal 時序；CX10 實際
  BT.1120 raster 是 Hpw280/Vpw45、fp/bp=0、total 2200×1125
  （ar_ldy_gnd SetPubAttr），profile `ascent-f401-bt1120`
  帶實際 raster、panel 廣告 CEA-16 nominal。
- `reg_panel_set` 會把時序寫進 VO 暫存器
  0x1418 / 0x1430 / 0x1440 / 0x1438 / 0x1448。

## 還沒解出的

- **I2C bus 與從設備位址（D1 未證實，策略已定）**：boot log
  i2cdetect 顯示 i2c4 有 0x3e + 0x39（未知，首要候選）。
  DTS 放 i2c4/0x39 節點，driver 先讀 reg 0x0000、只有回
  0x4401 才送表、失敗不擋開機。確認方法：邏輯分析儀抓 i2c4
  看 15 筆表寫入的目標位址。
- **PDWN 腳位**：run.sh（正常開機）說 GPIO20，
  clean 模式腳本說 GPIO68，原廠 DTB 沒有 GM8827C 節點，
  無法裁決。決議：GPIO20 為主（DTS hog + S45），GPIO68 記錄
  衝突不驅動。實機驗證：量開機時哪條線上拉，或量通到 PDWN pin。
- 暫存器表的每一筆代表什麼意思（GM8827C datasheet 對照），
  以及最後 `00 08` 寫入的確切作用。
