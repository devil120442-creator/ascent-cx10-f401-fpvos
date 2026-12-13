# lou-base r22（2026-12-13）

基底 r21（kernel/DTB 不變）。回復保留 `cx10-install-lou-base-r20.exe`（及 r21 exe）。
使用者回報：r21 非60畫面消失已解決、卡頓依舊、錄影失效。

## 交付
- `analysis/lou-base/fpvos-cx10-lou-base-r22.fwu` 21,506,185 SHA-256 `277f2b2e…ead`
- `upstream-integration/cx10-install-lou-base-r22.exe` SHA-256 `197a011e…554`
- `upstream-integration/cx10-install-lou-base-r22-en.exe` (English version) SHA-256 `0eaf77dc…73d`
- zh runtime 8,327,168 SHA-256 `3533d47d…cfd`；go vet 中/英 + go test PASS

## 根因與修復
1. **卡頓（VID 跑不滿 60、含 120）**：r21 為防橋接失鎖停用 clock trim，連帶停用 in-order pacing；120→60 newest-first 在相機/面板時鐘漂移下週期性重複/掉幀。r22 CX10 啟用 in-order held queue pacing（120 每隔一張均勻呈現、60 近 deadline 時同理），**不寫 trim**（r21 修復保留）。90/100/144→60 比例 judder 仍屬物理限制。
2. **錄影失效（SCREEN）**：r21 CPU compose 全幅逐像素 60fps 飽和 A53 核心，encoder/decode 被餓死。r22 SCREEN 上限 30fps、透明列快速跳過、錄影 thread 降優先級（nice 10）。FPV 錄影路徑未改（編號檔名保留）。

## 驗證
刷後等背光 10–20 秒判顏色 → 120 模式 VID 應接近 60 且不卡 → SCREEN 錄 30 秒含 HUD 可播放 → FPV 錄一段確認。異常刷回 r20/r21，並回報 VID/UI 兩值與錄影錯誤訊息。
