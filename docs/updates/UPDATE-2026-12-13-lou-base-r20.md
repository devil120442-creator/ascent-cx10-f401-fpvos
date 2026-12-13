# lou-base r20（2026-12-13）

基底 r19（kernel/DTB 不變，GE2D ko 保留；顏色 r19 實機正常）。
回復保留：`cx10-install-lou-base-r19.exe`（hash 未動）。

r19 實機結果：1 顏色正常；2 HUD 匯出仍不能用；3 DVR SCREEN 可切換但錄影無 HUD；4 快進有反應但不會快進。

## 交付檔案與 SHA-256

| 檔案 | 大小 | SHA-256 |
|---|---|---|
| `analysis/lou-base/fpvos-cx10-lou-base-r20.fwu` | 21,505,554 | `25d536e80a33236e64825b5e9b3f49aa8b6abfd3b9984460ee0f00de4b78c8fb` |
| `upstream-integration/cx10-install-lou-base-r20.exe` | 27,324,416 | `628092b2a41d7cbf73b19fca2fccf0802dd59e72b9167ca9c6b722da40878e19` |
| `upstream-integration/cx10-install-lou-base-r20-en.exe` (English version) | 27,324,928 | `d7712ff68b749878578758ef52848618e14557b66617f091375150b7f168b926` |
| zh runtime.squashfs | 8,327,168 | `f068e504609cf4becc7504511649b2110eb0e16fbdc0934bf7a2db4cc8e4c511` |
| rootfs.cpio.uboot | 15,795,917（上限 16,777,216） | `259f07625b200c0106523699e7e2101751f990e457616f3873b58df47dca77e0` |

打包：`analysis/lou-base/make-lou-base-r20.py`；exe：`upstream-integration/cx10-install-lou-base-pc-src/build-r20.sh`（go vet 中/英 + go test PASS）。
runtime 乾淨重編 `cross-build-zh.sh`（435/435 link OK）。

## 1. HUD 匯出仍不能用 → 不再被 GE2D 閘門擋住

- r19 匯出可用性在 kestrel 啟動時算一次且要求 `/dev/ar9311-ge2d` 已存在；GE2D 載入時序/失敗即整場「HUD export unavailable」，且無診斷訊息。
- r20：可用性即時重查、只要求 export worker + HEVC encoder；啟動 log 印 `export: worker= ge2d= encoder=`。
- export worker（`ascent_export.cpp`）GE2D 開啟/compose 失敗時改 CPU compose（新 `hal/artosyn/cpu_compose.hpp`：YUV420 複製 + ARGB HUD alpha blend，BT.709 limited），匯出不再依賴 GE2D 成敗。
- `ar9311-media-start` 明確 log GE2D 載入結果與 `/dev/ar9311-ge2d` 節點，方便判讀 GE2D 是否實際載入。

## 2. DVR SCREEN 錄影無 HUD → 全幅 overlay 快照

- 根因：ScreenRecorder 只累積「開始錄影後」的 LVGL damage；靜態 HUD 在錄影前已畫好、之後無 damage，overlay 幾乎全透明。
- r20：開始錄影後第一個 UI frame 取全幅 overlay 快照，之後跟 damage。
- SCREEN 亦加 CPU compose fallback：GE2D 不可用/compose 失敗自動切 CPU（log `screen-record: GE2D unavailable/failed, CPU compose`），toggle 不再因缺 GE2D 拒絕。CPU 路徑 60fps 上限不變，864p120 下是否掉幀請實測回報。

## 3. 快進：每撥一次 ±5 秒（使用者指定）

- 移除長按 5→15→30 加速；左右鍵單按各 ±5s，key repeat 忽略（長按不連跳）。
- 根因修復：舊 seek 只跳 keyframe，天空端錄影 keyframe 稀疏時有反應但不前進。r20 落在精確目標時間：由前一個 random-access frame pre-roll 解碼（不呈現）到目標，playback floor = 目標時間。

## 實機驗證清單

1. 刷 r20，等背光 10–20 秒顏色正常。
2. 相簿 864p 錄影匯出含 HUD（REC 鍵→Export）；若失敗回報畫面訊息與 log `export:` 行。
3. DVR 來源 SCREEN 錄 30 秒→播放應含 HUD；切回 FPV 正常。
4. 播放每撥右鍵前進 5 秒、左鍵後退 5 秒。
