# lou-base r27（2026-12-13）

基底 r26。回復保留 `cx10-install-lou-base-r23.exe`。
使用者回報：r26 依舊不錄影。

## 錄影失效：原因及解法
r26 的編號/SCREEN 預建修復在檔案層，但錄影目錄在開機時就決定：
`kestrel-gnd-run` 只在 SD 以 rw 掛在 `/mnt/sd` 且
`/mnt/sd/fpvos/recordings` 可建時才用該目錄，否則用
`/run/kestrel-gnd/no-sd/recordings`，`storage_ready=false`，REC 永遠被擋。
兩個確定性的掛載弱點：
- S45ar9311-sd：卡上有超過 1 個支援檔案系統（vfat/exfat/ext4）就拒絕
  掛載（`count != 1` 直接 return）。多分割卡永遠掛不上。
- kestrel 啟動時 SD 若尚未掛上（卡偵測競態），recordings 固定 no-sd
  到下次重開機，事後插卡/掛上也不生效。
另外非同步錄影錯誤只藏在選單 reason，畫面看不到原因；錄到 0 幀的
檔案被靜默刪除，看起來像「沒錄」。

解法：
- S45：多個支援檔案系統時選最大的分割掛載，不再拒絕。
- kestrel-gnd-run：SD 未掛時重跑一次 S45；recordings 目錄建不了時
  退到 `/mnt/sd/recordings`；log 印出實際 recordings 目錄。
- runtime：每次 REC 嘗試 log（dir/screen/storage_ready/free/
  video_fresh/arm）；非同步錄影錯誤跳畫面 notice；0 幀錄影顯示
  「no video frames received」；storage_ready 加目錄可寫檢查。

## 一鍵診斷工具
`cx10-record-diag.exe` / `cx10-record-diag-en.exe`（English version）：
SSH 收集 /proc/mounts、blkid、kestrel 實際 --recordings、dvr 設定、
1MB 寫入測試（寫完即刪）、錄影 log，結尾自動判讀
（SD-NOT-MOUNTED / SD-MULTI-FS / SD-READONLY / REC-DIR-NOSD /
WRITE-FAIL / STORAGE-OK 等）。r27 仍不錄影時跑它並傳回 log。

## 交付
- `analysis/lou-base/fpvos-cx10-lou-base-r27.fwu` 21,513,308
  SHA-256 `3ece6aca…0af`
- `upstream-integration/cx10-install-lou-base-r27.exe`
  SHA-256 `232858fb…be4`
- `upstream-integration/cx10-install-lou-base-r27-en.exe` (English version)
  SHA-256 `97851a12…374`
- `upstream-integration/cx10-record-diag.exe` SHA-256 `60d7b91f…d72`
- `upstream-integration/cx10-record-diag-en.exe` (English version)
  SHA-256 `209f38c0…115`
- zh runtime 8,335,360（正規 aarch64 gcc）；go vet 中/英 + go test PASS；
  S45/kestrel-gnd-run `sh -n` PASS

## 驗證
刷後等背光 10–20 秒 → 圖傳連線後 FPV 錄 30 秒、SCREEN 錄 30 秒含
HUD、相簿播放。仍失敗：看畫面 notice 訊息，並跑
`cx10-record-diag.exe` 傳回 log。異常刷回 r23。
