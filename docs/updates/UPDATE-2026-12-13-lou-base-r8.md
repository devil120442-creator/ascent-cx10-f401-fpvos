# lou-base r8：選單切換 radio 自動生效（2026-12-13）

## 問題
r7 選單 RADIO › VRX Radio Firmware 按了沒反應，只能靠 PC 工具切換。

## 根因
- 選單操作方式：OK 開始改值、**上下鍵**改值、OK 套用（左右鍵是切 blade/tab，不是改值）。
- native SDIO 板 kestrel `restart_with()` 是空路徑：選單值存進 receiver.conf `ar8030_firmware`，但即時套用不做事，看起來像沒反應；S43 只在開機讀取。
- PC 切換 log 證實選單先前未寫入該鍵（key absent）。

## 修法（rootfs 層，不重編 runtime）
新增 `S63cx10-radio-watch` 背景監看：每 2 秒讀 receiver.conf，值與本次開機實載（/etc/default/ar9311-radio）不同且穩定 3 秒 → 寫 persist 旗標、sync、自動 reboot，S43+S59 開機套用（radio + stored 設定組同步）。kernel/DTB 與 r7 相同。

## 驗證
- S63 sh 語法 OK；mock 測試：loaded=open8030、conf 改 0 → 偵測切換、寫旗標 stock、觸發 reboot。
- fwu 21,319,410 bytes SHA-256 `27926b77…a426`；install exe SHA-256 `e73c904e…e38`，go vet/test PASS。

## 使用者步驟
1. 雙擊 cx10-install-lou-base.exe 刷 r8（直接進行，無確認）。
2. 選單 RADIO › VRX Radio Firmware：OK → 上下鍵選 STOCK/OPEN8030 → OK。
3. 約 5 秒自動重開機，boot log 應見 `cx10-radio-watch: menu switched …` 與 `cx10-radio-fw:` 對應模式；等背光亮 10–20 秒再判斷圖傳。
4. STOCK 配原廠天空端、OPEN8030 配 fpvOS 天空端各確認影像。
5. 若選單仍不寫入（無自動重開機），回報，我改走 runtime 重編或按鍵組合方案；PC 工具仍可備用切換。
