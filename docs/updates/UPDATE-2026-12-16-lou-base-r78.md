# lou-base r78 候選：Refresh Sync LEAD 選項修復（未實機）

## 原因
上游只在「刷新是相機幀率整數倍」時提供/保持 LEAD（120Hz 螢幕+60fps 相機）。
CX10 固定 60Hz 面板 + 864p120 相機是反過來（相機 2 倍刷新），LEAD 從選單消失，
且 AUTO→LEAD 實際也沒保持（lead_ok=false）。未連線/原廠天空端時 lead_capable=false 也會消失。

## 解法
- 相機是刷新整數倍也算同步：選單提供 LEAD，LeadRunner 以半刷新（60Hz→30Hz 網格的半格，
  即 120fps 相機幀格）跑鎖定，每第二個邊界即 vblank。
- CX10 固定面板 LEAD 永遠留在選單列（未連線/原廠時說明文字提示天空端不保持）。
- 100/144fps 仍不同步，LEAD 可選但不會保持，說明會提示。

## 驗證（host）
- 交叉編譯 481 目標 PASS；主機測試：120/60 usable、100/60 不可用、60/60、60/120、
  選單 120/60 與未連線皆提供 LEAD，ALL OK。
- go vet/test 中英 PASS（安裝器建置內）。

## 檔案
- cx10-install-lou-base-r78.exe SHA-256 9e5b4fe12faf369e01f3ad9d305191854c371aac18651167119079c94d673d3e
- cx10-install-lou-base-r78-en.exe SHA-256 69b902e771c45c149ac4e09fa1408302371e476dd4b7e8ac53bbfdfa0347deac
- fpvos-cx10-lou-base-r78.fwu 21,227,121 bytes SHA-256 4043f05e8a2bffd6e4709cc319a74cfdccf2905c3e90b1923ea2e6f07f22d6bc（餘裕 530,831）
- runtime 8,040,448 SHA-256 3d20a1d2fcb5fa895df4dc9beb00a68e275b62808ac07b48ec6732f06746e4b4
- patch analysis/lou-base/r78-lead-option.patch

## 測試步驟
1. 刷 r78，DISPLAY > 刷新同步應見 OFF/AUTO/LEAD（未連線也在）。
2. Open8030 Lite+ 864p120 連線選 LEAD，看卡頓/邊緣抖動 vs OFF；Stats 刷新同步應顯示 LEAD。
3. 異常退 r77/r67。r77 編號、無 beep probe 仍待測。
