# lou-base r23（2026-12-13）

基底 r22（kernel/DTB 不變）。回復保留 `cx10-install-lou-base-r22.exe`。
使用者要求：HUD 右邊模式顯示現在圖傳模式（選 120 顯示 120，不要 60 面板率）；HUD 顯示圖傳即時功率，不要已選最大功率。

## 交付
- `analysis/lou-base/fpvos-cx10-lou-base-r23.fwu` 21,506,492 SHA-256 `efa25695…6fe4`
- `upstream-integration/cx10-install-lou-base-r23.exe` SHA-256 `0bf60917…8f51`
- `upstream-integration/cx10-install-lou-base-r23-en.exe` (English version) SHA-256 `88917657…7194`
- zh runtime 8,331,264 SHA-256 `465770c3…dcb9`；go vet 中/英 + go test PASS

## 根因與修復（先查原有功能）
1. **模式顯示 60**：HUD mode 用 presented fps（面板呈現率，120 模式被面板丟一半）。r23 在 `queue_frame` 計數解碼圖到達率 `source_fps`，HUD mode 改用它（snapped 表補 144）。VID/UI 計數不變。
2. **功率顯示已選最大**：原有即時功率路徑已存在（Open8030 event 14 → `air_live_dbm`，舊 OSD `air_pwr_text` 已用），但 lvgl HUD 用 `air_power_mw`（已選上限）。r23 HUD 改用 live dBm→mW（`ar_air_mw_from_dbm`），standby 13dBm，未回報時才 fallback 已選值。

## 驗證
刷後等背光 10–20 秒判顏色 → 選 864p120 HUD 右邊應顯示 864p120 → AUTO/待機時功率應隨即時值變動（非固定上限）。異常刷回 r22。
