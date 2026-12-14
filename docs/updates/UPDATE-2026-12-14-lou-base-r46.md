# lou-base r46 peer 輪換 1 秒版（2026-12-14）

候選版，未實機確認。

## 原因
r44 diag log 證實慢連線主因是 peer 輪換：6 個配對 peer、5 個殭屍
peer 每個試 8 秒，最壞等 40 秒；linked 偵測只需約 0.42 秒。
r45 改 3 秒 + 上次連上 peer 優先後，實測大多落在 20 秒內。
原廠 app 層（死碼）每候選停留 0.5 秒；原廠實際是把候選清單交
bb 韌體同時匹配。0.5 秒貼邊（可能未掃到頻道就跳過正確 peer），
使用者決定改 1 秒。

## 解法
- peer 輪換間隔 3s → 1s（`try_next_peer` kTryMs 3000 → 1000）：
  6 個 peer 最壞輪換等待 15 → 5 秒。
- 其餘 r45 基底不變：上次連上 peer 優先、r40 節拍、auto_band
  3/0/0、diag log 保留、r42 錄音預設關、kernel/DTB 相同。

## 檔案
- `fpvos-cx10-lou-base-r46.fwu` 21,615,929 bytes
  SHA-256 `67aa925825470c9e6adea8d5ff89da5dcb6f3a07ba24b5a2ce9bda07e412ad74`
- `cx10-install-lou-base-r46.exe`
  SHA-256 `93837d48f6c6299a53f89868b98331757f5a2c4ca2bb928adea893977a45eee3`
- `cx10-install-lou-base-r46-en.exe`（English version）
  SHA-256 `35d520624e185ea112339e29b7e06d4139d98f4d7e097bc076374dc7e9b36adc`
- runtime `ac54934-zh-r46` 8,437,760 bytes
  SHA-256 `5158f13397bbefb9c87f913de311f22d5177980ba0233dc72b039b341d107603`
- 腳本 `analysis/lou-base/make-lou-base-r46.py`、
  `upstream-integration/cx10-install-lou-base-pc-src/build-r46.sh`
- go vet/test 中英 PASS；安裝工具無 YES/y、preflight、單一 log 含 UART boot log。

## 判讀
刷後等背光 10–20 秒。同條件測：冷開機 3 次、眼鏡不關機只重開
飛機 3 次，記秒數對比 r45（大多 20 秒內）。
- 更快且穩定 = 保留
- 反而變慢/多繞圈（1 秒窗口掃不到）= 退回 r45，回傳 diag log
- 飛行中異常重連/搬頻道變頻繁 = 退回 r45
異常退回 r45/r40/r23。
