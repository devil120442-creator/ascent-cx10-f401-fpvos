# lou-base r16b（2026-12-13）：r16 黑畫面 / r17 HUD 消失修復版

基底 r15，只重編 zh runtime（`cross-build-zh.sh` 乾淨重編）。
kernel/DTB 與 r13/r15 完全相同（見下表），rootfs 腳本不變。
保留 r16 功能：DVR 錄影延時、未連接禁錄、斷訊續錄（60 秒無影像
停止）、fMP4 斷電保護。**不含 r17 HUD 改動**（反烏龜/GPS 高度計）。

## 症狀與查證

使用者實測：r13 正常、r15 正常、r16 kestrel segfault 黑畫面、
r17 HUD 主畫面消失但錄影有。

### 1. 四版 runtime 完整性（非檔案損壞）

從各 .fwu 抽 `usr/share/kestrel/runtime.squashfs`：fwu header
digest、rootfs 內 `runtime.sha256`、unsquashfs 四版皆 rc=0 完整，
kernel/DTB 四版相同，只有 runtime 不同。

| 版 | runtime.squashfs | kestrel-gnd | font-40.kuf |
|---|---|---|---|
| r13 | 8,249,344 `4d6f950c…` | 4,859,312 `f3b02a75…` | 1,426,510（387 glyph） |
| r15 | 8,245,248 `45774e7f…` | 4,793,680 `efe0dee7…` | 1,426,510（387 glyph） |
| r16 | 8,253,440 `425a0067…` | 4,793,680 `6ac29865…` | 1,440,424（390 glyph） |
| r17 | 8,253,440 `5b647879…` | 4,859,216 `0f3a433a…` | 1,440,424（390 glyph） |
| r16b | 8,257,536 `ad31f45c…` | 4,859,216 `7da6ddbc…` | 1,459,032（394 glyph） |

r15→r16 runtime diff 只有 `kestrel-gnd`、`kestrel-export`、
`canopy-font.kuf`（1280/1920）與 `menu-fonts/font-40.kuf`。
字型檔結構驗證完整：僅新增「延遲倒」3 glyph（387→390），
既有 glyph metrics 不變、kerning 大小與檔長一致、code 嚴格遞增。

### 2. r17 HUD 消失根因（已定位）

`hud/lvgl/hud_data.hpp` 新增 `HudMetricId::Turtle = 21`，但
`hud/lvgl/hud_protocol.cpp` encode/decode 皆拒絕
`id > HudMetricId::UiCadence (20)`。r17 每幀組 HUD 資料都丟
`Invalid/duplicate HUD metric` 例外，HUD 主畫面消失；錄影在
kestrel-gnd 本體、不經此路徑，所以錄影正常。與實測完全吻合。

### 3. r16 segfault 判讀（binary 非損壞，程式碼無 crash 路徑）

- r16 binary 含 `dvr_record_delay` / `No video link` 字串，ELF
  section 正常，hash 與 fwu/runtime.sha256 一致——不是傳輸損壞。
- r16 改動逐行審查（`ascent_main.cpp` 錄影延時/禁錄/斷訊續錄、
  `model.cpp` tab 4、`dvr/settings.hpp`）：無空指標、越界或
  未初始化路徑；每幀執行的 control 發布與 auto-record 狀態機
  皆有邊界檢查。
- 關鍵判讀：r17 含**全部 r16 程式碼 + 同一字型檔 + turtle
  遙測管線**，kestrel-gnd 卻能跑（錄影有），只有 HUD 消失。
  故 r16 segfault 不是 DVR 邏輯、字型或 turtle 管線的必然結果，
  而是 r16 那顆 binary 本身（build/layout 特定）的問題。
  精確 fault 指令未取得（無 core dump），此點誠實保留。
- 另發現 turtle 遙測管線（`BfTelem`/`MspTelemState` 加欄位、
  `TURT` 模式字串、`flight.turtle` 錄影欄位）其實在 r16 build
  前就已落地，r16 已含之。使用者已取消 HUD 改動，r16b 一併
  移除，遙測 struct 回到已知正常 r15 的 layout。

## r16b 修復內容

原始碼在 `~/workspace/.fpvos-build/output/kestrel-runtime/work-zh/kestrel-gnd`
（現為 r16b 狀態；r17 原始碼備份在 `~/workspace/.tmp-r16b/backup/src-r17-backup/`）：

1. 移除 r17 HUD：`hud_data` 的 Turtle metric、左側 `ALT` detail、
   `TURTLE` state；`HudMetricId::Turtle` enum 一併移除，
   protocol 上限回到 UiCadence（host 測試 encode/decode 全
   20 個 metric roundtrip PASS）。
2. 移除 turtle 遙測管線：`system/flight_telemetry.hpp`、
   `msp/msp_telem.{hpp,cpp}`（含 `TURT` 模式）、`msp/msp_osd.cpp`
   merge、`app/recorded_hud.hpp` 的 `flight.turtle`。
3. 字型 subset 補上 r16 DVR 說明文缺的「繼續斷等」
   （原只加了「延遲倒」，缺字會顯示 `?`）；font-40 現 394 glyph，
   結構驗證通過，`model.cpp` 全部 CJK 皆在 subset 內。
4. 防禦：`dvr_record_delay` 持久值不在 {0,5,10,15,30,60} 時
   視為 0（手改設定檔/舊版殘留不致異常倒數）。
5. 乾淨重編 runtime（`cross-build-zh.sh`，`rm -rf build` 全新
   build），以 r15 為基底打包。

r16b runtime 與 r16 的檔案 diff 只有 `kestrel-gnd` 與三份
font-40/canopy 字型檔（`kestrel-export` 與 r16 相同，
`kestrel-hud` 四版皆未變）。

## 交付

- `analysis/lou-base/fpvos-cx10-lou-base-r16b.fwu` 21,432,192 bytes
  SHA-256 `0dbd7288d07886703a3fb272ed1f630c6de2a21daab1723171b98892ebf5418a`
  （kernel `769bbcd0…`、DTB `5277ef5b…` 與 r13/r15 相同；
  rootfs 15,722,555 ≤ 16MiB 上限）
- zh runtime 8,257,536 bytes
  SHA-256 `ad31f45c81bd336bbc7a9834aca0270759708bce9ba2896721afbc6ad996f94a`
  （unsquashfs rc=0；binary 字串驗證：`dvr_record_delay`、
  `No video link`、`錄影延時` 在，`TURTLE`/`flight.turtle` 不在）
- `upstream-integration/cx10-install-lou-base-r16b.exe` 27,250,688 bytes
  SHA-256 `13ee16c602bc6374e6b7bb7c0e74dacafedfbe1d33d47e12577facbe6d32b55e`
- `upstream-integration/cx10-install-lou-base-r16b-en.exe` 27,251,200 bytes
  SHA-256 `762bd570db94cad187adc5ce78fdfc7d5bc9d234ecfde0807054caa6431954e1`
  （English version；go vet 中/英、go test PASS）
- 打包腳本 `analysis/lou-base/make-lou-base-r16b.py`；
  exe 建置腳本 `cx10-install-lou-base-pc-src/build-r16b.sh`
  （暫存副本建置，獨立檔名）
- **r13 已知正常版 exe 未動**：`cx10-install-lou-base-r13.exe`
  SHA-256 `95b43f80…18fe`、英文版 `2c08829c…664`，與原交付一致。

## 驗證步驟

1. 目前 r13 正常狀態下，雙擊 `cx10-install-lou-base-r16b.exe`
   直接刷；重開機等背光亮後 **10–20 秒**再判讀。
2. 主畫面/HUD 應正常顯示（r17 的 HUD 消失不應再現），中文選單正常。
3. DVR 分頁見「錄影延時」0/5/10/15/30/60s 可選、OK 套用、
   重開機保留；說明文無 `?` 缺字。
4. 解鎖自動錄影、上鎖倒數內再解鎖不斷檔；未連天空端按 REC
   被擋（`No video link` 提示）；錄影中關天空端，檔案續錄、
   60 秒後停止且可回放。
5. 若仍黑畫面：刷 `cx10-install-lou-base-r13.exe` 回已知正常版，
   並把 r16b install log（含 boot log）傳回判讀——那將排除
   「r16 binary 特定」假設，指向 persist/SD 殘留狀態。
