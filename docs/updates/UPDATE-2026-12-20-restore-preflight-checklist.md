# CX10 r118 回原廠再刷回 — Preflight 檢查表（2026-12-20）

唯讀準備，不執行刷機。刷機時機由使用者決定。

## 路徑與證據
- 既有 `cx10-restore-stock.exe`（2026-12-13）：內嵌原廠 18.21.17 kernel+dtb，
  只寫 dtb+kernel，stock rootfs(userapp0) 與 fpvOS bank 不寫；
  身份/掛載檢查、backend GPT/bank preflight、寫後比對、UART log；
  host mock 測試通過，**未實機驗證**。
- stock rootfs 從未被寫、完整保留；kernel/dtb 單槽已被覆寫，無 bank 切換。
- 原廠 updater：RSA-2048 簽章、刪除/重建全部 NAND 分區、無 rollback；
  不可用它刷非原廠映像。lou 原始 modified flasher 回原廠路徑已壞，禁用。

## 工具
`cx10-restore-preflight.exe`（一鍵版，取代先前 .py 版）：雙擊即跑，
驗 restore/r118/r117/r67 exe SHA-256（散裝或 zip 內都認，不用解壓；
搜尋同資料夾與 Desktop\DUMP\FPVOS）、眼鏡 SSH port 連通（僅連通不登入），
產出時間戳 log，結束按 Enter。host 實測四檔 hash 全符合（含 zip 內 r118/r117）。
`cx10-restore-roundtrip.zip`：preflight exe + restore exe + r67 fallback + 本檢查表；
r118/r117 zip 已在 DUMP，preflight 會自動找到，不重複打包。

## 刷機前檢查表
- [ ] preflight 檔案全 OK，log 保存
- [ ] 電量充足 + 穩定外接供電，寫入中不拔電/線
- [ ] r118 現況記錄：FPV/HUD/選單/錄影/版本
- [ ] 配對與設定記錄（回原廠可能重新配對）
- [ ] 天空端版本記錄（原廠眼鏡配原廠天空端；fpvOS 天空端連不上是預期）
- [ ] SD 錄影備份；fallback r117/r67 在手邊

## 步驟（核准後）
1. 跑 preflight，人工清單全勾。
2. `cx10-restore-stock.exe`，全程保存 log 與 UART boot log。
3. 原廠開機確認：畫面/選單/配對/連線，碼率對照（原廠跑滿約 25）。
4. 刷回 r118 installer，確認 FPV/HUD/USB 三項開機 OFF/平板串流。
5. 每步計時，失敗停在當步保留 log，不反覆刷。

## 失敗分支
- preflight FAIL：補齊正確檔案，不刷。
- restore 中斷/黑畫面：不拔電先等、保存 log、勿用 lou flasher 強刷；
  依 log 判讀 RAM updater / recovery 狀態再決定。
- 原廠連不上天空端：先分清天空端版本，不誤判刷壞。
- 刷回失敗：fallback r117，再不行 r67，保留全部 log。

## 盲點
- round trip 從未實機驗證，這是首次；成功補 #63 最強證據，失敗可能需 recovery。
- 設定/配對可能重置；原廠 SD 更新可確認完整性但會重建分區，慎用。
