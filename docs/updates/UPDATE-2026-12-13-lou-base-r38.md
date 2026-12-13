# lou-base r38（2026-12-13）

基底 r37。回復保留 `cx10-install-lou-base-r23.exe`。
使用者回報：相簿字型錯誤（缺字 `?`）、按匯出後檔案去哪了、
`exports` 資料夾內無檔案（匯出未產出）；指示匯出檔案直接取代原檔
放置在原位置。

## 原因及解法

### 1. 相簿缺字 `?`

原因：CJK 字型子集 `tools/zh_chars.txt` 只掃描 4 個翻譯檔
（model/view/osd_menu_rows/hud_menu）收集字元；r37 新增的相簿字串
在 controller.cpp（勾選/佇列/尚/依序…）與 view.cpp 新字（作/此/部/
多/移/取…）不在子集內，烘焙字型缺 glyph，畫面顯示 `?`
（照片：`REC 動??匯出/?選/全選?`、`匯出含 HUD?此部?`）。

解法：子集改掃描全部原始碼（.cpp/.hpp/.h，排除 third_party）的
CJK 字元，294 → 325 字（補 31 字：作依勾多尚序排未移取敗…含全形
括號），同步 `analysis/lou-base/zh_chars.txt`。之後新增中文先重跑
收集再建置。

### 2. exports 無檔案 / 匯出檔案去哪了

原因：r37 匯出成品寫到錄影目錄下 `exports/*-hud-*.mp4`，相簿
清單不顯示該資料夾，畫面完成訊息是英文小字
（`Export saved: exports/...`，20px 灰字），失敗訊息同樣不顯眼；
使用者檢查 `exports` 無檔案，代表該次匯出未成功產出（worker
失敗/取消時 partial 檔會被清掉、不留成品），而失敗原因沒有被
清楚顯示出來，無從判讀。

解法（依使用者指示改設計）：
- 匯出完成直接取代原檔、放在原位置：partial 檔建在錄影目錄內，
  worker 成功且 fsync 後原子 rename 蓋掉原檔（同檔名、同位置），
  不再用 `exports/` 資料夾。失敗/取消不動原檔。
- 相簿動作改標「匯出含 HUD（取代原檔）」；完成訊息中文大字
  「匯出完成，已取代原檔：fpvOS_0012.mp4」，失敗「匯出失敗，
  原檔未變更：<原因>」，相簿 feedback 改 26px 強調色。
- 取代後刪除錄製 HUD sidecar（`.telemetry.jsonl`），避免同一部
  重複匯出把 HUD 燒兩次；已取代檔再匯出會明確報 HUD 資料缺失。
- log 仍印 `export: <訊息>`，失敗傳 log 可判讀 worker 原因。

注意：取代原檔後原始無 HUD 版本不再保留（使用者指示）。

### 3. SCREEN 直接從螢幕輸出端錄製可行嗎（評估）

不可行（現有硬體/驅動）：CX10 顯示是 SoC BT.1120 平行輸出 →
GM8827C 橋接 LVDS 面板，輸出端沒有擷取硬體；DRM 裡影像 plane 與
HUD overlay plane 是分開的，沒有合成後畫面的讀回路徑（無 KMS
writeback connector 證據）。要錄「螢幕看到的畫面」只能軟體合成
（r33–r36 證實卡實時）或 GE2D 合成（r21 證實產出無 HUD）。
離線相簿匯出（r37/r38）就是正確替代：錄影當下不合成，事後慢慢
合成取代原檔。

kernel/DTB/radio 不變（DTB `f27d6a60…21a`，含
`artosyn,enable-encoder`）。

## 交付

- `analysis/lou-base/fpvos-cx10-lou-base-r38.fwu` 21,532,260
  SHA-256 `87f0193a32da1bcbf82343799e9c537489fcf3afab2a2938665d9b187f73e9f1`
- `upstream-integration/cx10-install-lou-base-r38.exe`
  SHA-256 `84eec2c8c8c827e947b2d1824a6bb80edaf0a6704a3b84ce19407fc61b75acf6`
- `upstream-integration/cx10-install-lou-base-r38-en.exe`
  (English version)
  SHA-256 `9e2efd61b59b768d287950273cf2da523302d82215f4f6e21aa199ae24b96e57`
- zh runtime 8,355,840（aarch64-linux-gnu gcc 13.3 正規重編，
  KG_REV `ac54934-zh-r38`，RUNTIME_BUILD_OK，
  SHA-256 `97c226fa36df6fa98efb320bff3bb4e85cd375d6168808ab9d44bd8d5e63cfd2`）
- go vet 中/英 + go test 中/英 PASS（build-r38.sh 內含）
- 打包 `analysis/lou-base/make-lou-base-r38.py`；exe
  `upstream-integration/cx10-install-lou-base-pc-src/build-r38.sh`

## 驗證（未實機確認）

1. 刷 r38，等背光 10–20 秒判顏色；相簿 REC 動作選單應完整顯示
   「錄影動作／匯出含 HUD（取代原檔）／多選匯出含 HUD／全選匯出
   含 HUD」，底部提示無 `?`。
2. 選一部 FPV 錄影匯出：進度跑完顯示「匯出完成，已取代原檔：
   <檔名>」，相簿同一部播放含 HUD，SD 卡原位置同檔名（無
   `exports/` 新檔）。
3. 多選/全選同理依序取代。匯出失敗應顯示中文原因且原檔完好；
   傳 log 看 `export:` 行。異常刷回 r23。
