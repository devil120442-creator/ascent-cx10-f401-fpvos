# 2026-12-15 一鍵 40MHz bench 工具（候選，未實機確認）

## 原因
碼率最高約 26Mbps 是 20MHz 上限；眼鏡 SET 22 與天空端 CAM_MAX_BW 都只是上限，兩端主動升寬預設關。runtime 有實驗介面 `/tmp/bw.req` 可免重刷切 gear。

## 解法
`cx10-40mhz-bench.exe`（中文）/ `cx10-40mhz-bench-en.exe`（English）：SSH 眼鏡 preflight（型號 CX10/F401/Goggles L、近期 link stats、caps 行，缺一拒絕且不寫入）→ 寫 `echo 5 > /tmp/bw.req`（gear 5=40MHz）→ 監控 log `bandwidth gear`/`bw=`/`link=`/`video=` 約 20 秒 → 判讀並存單一 log。

- SHA-256 中文 `5b14923e044bfca255006693c3d38478d065af1a789649eafca4e79f7af44d0e`
- SHA-256 English `8413a76cab391bedb913d8f1182779113fc55bb34344e553e7e7f5d9cb58458d`
- 源碼 `upstream-integration/cx10-40mhz-bench-pc-src/`，`go vet` 中英 + `go test` 中英 PASS，`-h` 無副作用。

## 使用（r64 配對確認後再跑）
1. 雙端 Open8030 連上畫面；Max Bandwidth=40（不能 AUTO）；Max Bitrate 手動 25–40；FIXED 合法頻道、低功率、近距離 bench 不飛行。
2. 眼鏡 USB 連 PC，雙擊中文 exe。
3. 看判讀與 log；成功標準 40MHz 保持且 link/video >26Mbps，錄 60 秒不掉鏈再算穩定（40Mbps 可能到不了滿，上游註解 MCS10 約 34.5Mbps）。

## 自動退回
切換約 0.7 秒無畫面正常；3 秒沒新畫面 runtime 自動退回舊 gear（程式初始記錄 gear 2=5MHz，不一定 20MHz），等升回 20 再判讀，必要時重開眼鏡。重開機即失效、不保存。原廠天空端忽略升寬、無 40 路徑。

## 實機結果（2026-12-15 同日，bench）
雙端 Open8030 經一鍵工具寫入 gear 5，實測 bw=40 MHz、link 34.51 Mbps、MCS10、畫面保留。僅 bench 實測，非穩定 40Mbps 或外場驗證；飛行請用合法頻道。r64 配對同日實機確認：PERSIST OK、配對 count=6，連線問題解決。
