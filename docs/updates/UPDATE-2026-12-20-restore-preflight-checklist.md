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

## 2026-12-20 quiesce 修復候選版
- 實機 r118：S46 stop exit 0 但 /persist 仍掛載，工具安全停止未寫入。
- 修法：sync 後迴圈卸載 /persist 至消失（最多 5 次），每次印佔用者診斷（fd/cwd/exe）進 log，以掛載消失為準不信任 exit code。
- 候選版未實機驗證；若仍失敗，log 會列出佔用者，保留 log 回報，勿反覆刷。

## 2026-12-20 verify 空白修復候選版
- 實機：quiesce 已通（/persist retry 1 後卸載、UBI 分離、backend
  preflight stock=userapp0、.fwu hash 通過），verify 前景執行連續
  5 次 SSH 輸出全空白（含 sentinel，err=nil）安全停止、未寫入。
- 判讀：backend verify 成功印 integrity、失敗印 stderr，都不該
  空白；連 sentinel 消失＝長指令輸出整段遺失（已知 SSH 截斷極端型），
  不是封包 hash 錯，也無證據是 UBI 環境造成（preflight 同環境已通）。
- 修法：verify 改背景執行（nohup），stdout/stderr/rc/解包清單寫
  裝置端 /tmp/cx10-verify.out/.rc，小查詢輪詢讀回（60 次×2 秒）；
  先小查詢清舊結果防 stale 誤判；verify 前印 df/ls/meminfo 診斷，
  失敗/逾時印 df/dmesg/ps 診斷。不跳 verify：rc!=0、缺 integrity
  字串或逾時都停止、不寫入。中英版同步，preflight hash 已更新。
- host 驗證：go vet（中英）、go test 全通過（含 verify 啟動輸出
  遺失仍以結果檔判定、verify rc=1 停止不 install）；本機 shell
  實跑背景指令形狀，結果檔 rc=0 與輸出正確。
- 候選版未實機驗證；重跑前眼鏡重開確認 r118 正常，解壓新 zip
  覆蓋舊檔、preflight 全 OK 再跑 restore。失敗保留 log，勿反覆刷。
