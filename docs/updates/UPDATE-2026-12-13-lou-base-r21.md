# lou-base r21（2026-12-13）

基底 r20（kernel/DTB 不變）。回復保留 `cx10-install-lou-base-r20.exe`。

## 交付
- `analysis/lou-base/fpvos-cx10-lou-base-r21.fwu` 21,502,959 SHA-256 `ccd79e0d…3051`
- `upstream-integration/cx10-install-lou-base-r21.exe` SHA-256 `9f33774a…4114`
- `upstream-integration/cx10-install-lou-base-r21-en.exe` (English version) SHA-256 `7727a433…ad38`
- zh runtime 8,327,168 SHA-256 `34bcf794…5a39`；go vet 中/英 + go test PASS

## 修復/新增
1. **非 60fps 約 10 秒畫面消失**：CX10 是 BT.1120+GM8827C 面板、無 DSI/LT9611，screen lock 寫 `clock_trim_ppb` 會漂移 VO pixel clock（曾見 saved -2276 ppm），非 60 模式持續調整約 10 秒後橋接失鎖（連接正常、切回 60 恢復）。r21 在 CX10/Goggles L/F401 model 上 trim 固定 0、lock 停用。120fps 卡頓的 phase drift 來源一併移除；90/100/144→60 比例 judder 仍屬物理限制。
2. **SCREEN 錄影 HUD 依然沒錄進**：靜態 HUD 在 REC 後可能不重繪，全幅快照等不到 presentation change；r21 錄影需要 overlay 時強制快照。另 GE2D compose 在 CX10 產出無 HUD，SCREEN 改直接 CPU compose。
3. **選單調時間**：原軟體只有時區、無手動時間/NTP。SYSTEM 新增「時間 › 小時/分鐘」，立即 `clock_settime` 並 `hwclock -w` 寫 RTC。
4. **錄影檔名編號**：原無此選項。FPV `fpvOS_0001.mp4` 起遞增找空號；SCREEN `fpvOS_0001_screen.mp4`。

## 驗證
刷後等背光 10–20 秒判顏色 → 非 60（含 120）飛超過 30 秒畫面不消失 → SCREEN 錄 30 秒含 HUD → SYSTEM 調小時/分鐘 → 新錄影檔名編號。異常刷回 r20。
