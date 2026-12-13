# lou-base r37（2026-12-13）

基底 r36。回復保留 `cx10-install-lou-base-r23.exe`。
使用者指示：不要 SCREEN 直錄，固定 FPV 模式錄全解析度，相簿匯出含
HUD 影片；相簿可多選多部一起匯出，且要有全選。

## 先查原有功能

相簿匯出含 HUD 本來就存在（原有功能）：FPV 錄影帶錄製 HUD telemetry
軌，相簿 REC 動作選單「匯出含 HUD」→ 離線 worker 解碼＋合成 HUD＋
Wave5 編碼，成品在錄影目錄 `exports/*-hud-*.mp4`，進度條＋BACK 取消，
解鎖自動取消。r37 是完善它，不是重造。

## 原因及解法

### 1. SCREEN 直錄取消，固定 FPV 全解析度

原因：r33–r36 實機 log 證實 SCREEN 即時合成在雙核 A53 上 pin 解碼
buffer、吃半核以上 CPU，錄影與實時畫面一起卡，降半解析度/15fps
仍卡。FPV 串流錄影完全正常且全解析度、原生 fps。

解法：DVR 來源固定 FPV（選單只剩 FPV，選 SCREEN 回明確訊息）；
已存的 SCREEN 設定開機自動遷移回 FPV 並 log；解碼幀不再 tap/pin
給錄影。解鎖自動錄影、錄影延時、防誤按、斷訊續錄、編號檔名不變，
全走 FPV 路徑。

### 2. 相簿匯出含 HUD 完善

原因（匯出先前不可用）：可用性在啟動時抓一次 HEVC encoder 節點，
r30 前 DTB 未啟用 encoder、節點不存在，匯出整場被閘門擋住；
worker 又先試 GE2D 合成，而 GE2D 在 CX10 靜默產出無 HUD 畫面
（r21 證實），可能匯出「成功但沒 HUD」。

解法：
- encoder 節點即時重查（啟動後才註冊也可用），匯出開始 log 印
  `export: started <檔> encoder=<節點> queue=<n>`。
- worker 改 CPU 合成（已驗證路徑），不試 GE2D。
- 匯出上限 60fps：120fps 錄影每包仍解碼（參考幀需要），只 stride
  合成/編碼，工作量減半；解析度維持錄影全解析度（864p/1080p）。
- SCREEN 檔、已匯出檔無 telemetry 軌，選到直接回明確訊息，
  不再進 worker 才失敗。

### 3. 多選＋全選匯出（新增）

相簿 REC 動作選單四項：匯出含 HUD（此部）／刪除／多選匯出含 HUD／
全選匯出含 HUD。

- 多選：進入時目前影片已勾選；方向鍵移動、OK 勾選/取消（畫面
  `[已選]` 標示）、MENU 全選/取消全選、REC 開始匯出、BACK 取消。
- 全選：直接把所有可匯出錄影排入佇列（自動跳過 SCREEN/已匯出檔）。
- 後端匯出佇列依序一部一部匯出，進度畫面顯示佇列待匯出數；
  BACK 取消目前＋清空佇列；解鎖取消全部。重複排入同一部會擋下。

kernel/DTB/radio 不變（DTB 與 r30–r36 相同 `f27d6a60…21a`，
含 `artosyn,enable-encoder`，匯出編碼靠它）。

## 交付

- `analysis/lou-base/fpvos-cx10-lou-base-r37.fwu` 21,527,853
  SHA-256 `a5f757701c7f9487d2d97b70c7f46766f70380f78a6be647a1de5b2115cfa89d`
- `upstream-integration/cx10-install-lou-base-r37.exe`
  SHA-256 `77d9fc97e8e3657c8e736fd0d11a2bcf84327e7fc466a1b39b41c5a0e45df428`
- `upstream-integration/cx10-install-lou-base-r37-en.exe`
  (English version)
  SHA-256 `a3524313e9c099bc15f3167516cbc7ad87fe93739c897cd420474809cbe02164`
- zh runtime 8,351,744（aarch64-linux-gnu gcc 13.3 正規重編，
  KG_REV `ac54934-zh-r37`，RUNTIME_BUILD_OK，
  SHA-256 `5278e7a42d489d1be0f5b591dfebfb3df56c48225ca5cec145bc2834e5beb2c8`）
- go vet 中/英 + go test 中/英 PASS（build-r37.sh 內含）
- 打包 `analysis/lou-base/make-lou-base-r37.py`；exe
  `upstream-integration/cx10-install-lou-base-pc-src/build-r37.sh`

## 驗證（未實機確認）

1. 刷 r37，等背光 10–20 秒判顏色，圖傳連線；DVR 來源應顯示 FPV。
2. 解鎖錄 30 秒：實時畫面不卡，相簿檔案全解析度、播放正常。
3. 相簿選該檔 REC → 匯出含 HUD：進度跑完，SD 卡
   `fpvos/recordings/exports/` 出現 `*-hud-*.mp4`，播放含 HUD。
4. 多選：REC → 多選匯出，勾 2–3 部（MENU 全選也可），REC 開始，
   依序匯出、進度顯示佇列數；全選動作同理。
5. 匯出期間實時畫面由進度畫面取代屬預期（離線匯出佔解碼器）；
   BACK 可取消。異常刷回 r23，仍失敗傳 log 看 `export:` 行。
