# lou-base r45 peer 輪換加速版（2026-12-14）

候選版，未實機確認。

## 原因（r44 diag log 證實）
配對 peer 共 6 個，正確天空端是 peer 0，其餘 5 個是殭屍 peer。
未連線時每個 peer 固定試 8 秒才輪換（`try_next_peer` kTryMs=8000），
最壞等 5×8=40 秒才輪回正確天空端；log 中輪回 peer 0 後 0.42 秒
即 linked、handshake 2.52 秒，飛機早已就緒，純等輪換。解釋
r40 14/24/41/40、r43 冷開機 25/37/35、只重開飛機 43/39/44 的
波動與穩定慢。auto_band 與 re-handshake 節奏已排除。

## 解法
- peer 輪換間隔 8s → 3s（kTryMs 8000 → 3000）：最壞等待
  40 → 15 秒；linked 偵測只需約 0.42 秒，3 秒窗口足夠。
- 上次連上的 peer 優先：`identify_peer()` 連上時已把該 peer
  存入 `ar8030_last_peer` 並移到配對清單最前持久化；r45 再於
  開機建構時把 `ar8030_last_peer` 重新移到清單最前並持久化
  順序（避免由 settings 還原的 peer 排在前面）。
- 其餘 r44 基底不變：r40 節拍、auto_band 3/0/0、diag log 保留、
  r42 錄音預設關、kernel/DTB 與 r44 相同。

## 檔案
- `fpvos-cx10-lou-base-r45.fwu` 21,615,882 bytes
  SHA-256 `91da4d01c7f6d54547f1a41dcb3bcacbe86fe14dd831a14b9115df9f43ebe980`
- `cx10-install-lou-base-r45.exe`
  SHA-256 `c6cb8a6f37216490cc9ffcd3c7c3d3b97c74751760613482934ad2c9c75bc1d1`
- `cx10-install-lou-base-r45-en.exe`（English version）
  SHA-256 `443e43e5b9c8ea798c11bf80e45e2c31ca6c797af1419510f71426ab4aa1de6b`
- runtime `ac54934-zh-r45` 8,437,760 bytes
  SHA-256 `25c51a9e4541d1689eea4807712b4c356eae5c6403ad2472f0e140f58130574b`
- 腳本 `analysis/lou-base/make-lou-base-r45.py`、
  `upstream-integration/cx10-install-lou-base-pc-src/build-r45.sh`
- go vet/test 中英 PASS；安裝工具無 YES/y、preflight、單一 log 含 UART boot log。

## 判讀
刷後等背光 10–20 秒。同條件測：冷開機 3 次、眼鏡不關機只重開
飛機 3 次，記秒數對比 r43/r44。
- 40 秒級消失、最壞約 15 秒級 = 輪換修法成立，保留
- 仍有 30 秒級 = 回傳 diag log（`cx10-link-diag-fetch.exe`）再判
- 飛行中異常重連/搬頻道變頻繁 = 退回 r44
異常退回 r44/r40/r23。另可刪不用天空端的配對立即緩解。
