# lou-base r24（2026-12-13）

基底 r23（kernel/DTB 不變）。回復保留 `cx10-install-lou-base-r20.exe`。
使用者回報：r23 錄影依然不可用（FPV/SCREEN）；圖傳連線有時很久；訊號品質能否改善。

## 交付
- `analysis/lou-base/fpvos-cx10-lou-base-r24.fwu` 19,735,083 SHA-256 `71ea0190…0a2`
- `upstream-integration/cx10-install-lou-base-r24.exe` SHA-256 `c695c4c5…193`
- `upstream-integration/cx10-install-lou-base-r24-en.exe` (English version) SHA-256 `51132595…672`
- zh runtime 6,557,696 SHA-256 `f10a3f22…1b7`（zig/clang musl 靜態重編，交叉編譯器遺失時替代）；go vet 中/英 + go test PASS

## 錄影修復
- FPV 路徑與上游差異只有 r21 編號檔名；共同阻擋點是 storage_ready 與誤導的「No video link」訊息。r24：阻擋原因分開顯示（playback busy / storage unavailable / no video link），不再誤判。
- 編號改 max+1 掃描（含 _screen/telemetry 伴隨檔），刪除舊檔後不重用編號撞 telemetry sidecar 的 O_EXCL。
- no-sd RAM 目錄永遠 storage_ready=false，避免錄進 RAM。
- SCREEN 同步 max+1 編號。

## 連線慢評估（未改 radio 行為，避免賭）
- handshake 固定 10 幀 × 250ms = 2.5 秒，且 connect 與 link-up 各送一次；AUTO/FIXED 搬頻道再觸發一次。bind poll 被 500ms 主迴圈量化，11 次穩定確認約 5.5 秒。
- 建議後續 A/B：handshake 去重/縮節拍、bind poll 20–50ms、搬頻道豁免重送、上次頻道優先。

## 訊號品質（原有選項）
- 功率 AUTO 封頂（Lite+ 100/200/500 AUTO）、最大頻寬 40→20（SNR 較好、上限約 26 Mbps）、最大 MCS 封頂 8/6、鏈路模式 LOW LATENCY/BALANCED、設時區後 FIXED 挑安靜頻道。一次一變數，用 log SNR/MCS/resent 比較。

## 驗證
刷後等背光 10–20 秒判顏色 → FPV 錄 30 秒 → SCREEN 錄 30 秒含 HUD → 相簿播放。錄影若仍失敗，回報畫面錯誤訊息（r24 已分開原因）。異常刷回 r20。
