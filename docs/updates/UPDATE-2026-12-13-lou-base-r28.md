# lou-base r28（2026-12-13）

基底 r27。回復保留 `cx10-install-lou-base-r23.exe`。
使用者回報：r27 依舊不錄影，附 `cx10-record-diag-20261213-200641.log`。

## 診斷 log 判讀（已排除 / 新證據）
- 已排除儲存層：`/mnt/sd` exFAT rw 掛載（59.5G 空）、
  kestrel `--recordings /mnt/sd/fpvos/recordings` 正確、
  1MB 寫入+sync+刪除成功、recordings 目錄存在但 0 檔。
- `cx10_dvr_screen: true`：錄影走 SCREEN 路徑。
- kestrel log 無任何 `record: toggle` 行，也無 screen-record 錯誤：
  這次開機 REC 根本沒送到錄影邏輯。
- `panel: ADC=unavailable LINK=n/a beeper=ready`：前面板 ADC
  （/dev/i2c-1，0x54）開啟失敗。
- 診斷當下圖傳未連線（link state 0、no video yet）、開機僅 20 秒。

## 原因及解法
原因一（按鍵）：panel ADC 只在啟動時 open 一次；/dev/i2c-1
延遲註冊（deferred probe）時 open 失敗，整段 session 所有前面板
按鍵（含 REC）全死，按 REC 無 log、無提示，看起來像不錄影。
S62 重啟 kestrel 是繞法，競態下仍可能錯過。
解法：poll 執行緒每秒重試 open ADC，成功 log
`panel: ADC recovered`，按鍵自行恢復，不靠重啟。

原因二（SCREEN 靜默）：SCREEN session 無限等第一張 prime_fd
解碼幀；幀不到（early/無 prime_fd 被 feed 丟棄）就永遠
requested、無檔案、無錯誤，再按 REC 只是靜默停止。
解法：第一幀 5 秒逾時拋錯（含 fed/dropped 計數），畫面 notice；
SCREEN 啟動失敗時自動退 FPV 串流錄影，不整段遺失。

## 交付
- `analysis/lou-base/fpvos-cx10-lou-base-r28.fwu` 21,510,558
  SHA-256 `7c1d165e…4747`
- `upstream-integration/cx10-install-lou-base-r28.exe`
  SHA-256 `bdc0ac1a…19df`
- `upstream-integration/cx10-install-lou-base-r28-en.exe` (English version)
  SHA-256 `f90f2b7f…cc8`
- zh runtime 8,331,264（正規 aarch64 gcc）；go vet 中/英 + go test PASS

## 驗證
刷後等背光 10–20 秒 → 圖傳連線（畫面出來）後按 REC 錄 30 秒，
再按 REC 停止，相簿播放。SCREEN 失敗應跳 notice 並自動 FPV 錄影。
仍失敗：跑 `cx10-record-diag.exe`（錄影嘗試後、不要重開機）
傳回 log，看 `record: toggle` / `panel: ADC` / screen-record 行。
異常刷回 r23。
