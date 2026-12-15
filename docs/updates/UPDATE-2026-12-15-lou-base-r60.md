# lou-base r60：追上游 1 統一 peer search（候選版，未實機確認）

使用者指定先追 1、3、4、5，跳過其他。r60 先做最安全的 1。
基底 r59，只換 runtime，kernel/DTB/radio 不變；音頻/中文/時鐘/錄影保留。

## 四項評估（上游 next cfad9ce / kestrel-gnd bd1f6e4，我們基底 ac54934，差 55 commit）

| 項 | 上游 | 規模 | CX10 風險 | 排序 |
|---|---|---|---|---|
| 1 統一 peer search | kestrel `e397a5b` | 8 檔 +138/-76 | 中低：連線路徑，但可保留輪換 fallback | **r60 先做** |
| 3 gallery/Stats | kestrel `73a812c`+`bd1f6e4` | 35+28 檔，+1307/+1069 | 中：UI 大改，與中文選單/相簿 HUD 匯出/多選衝突面大，需逐段合併+字形檢查 | 第二 |
| 4 Refresh Sync LEAD | kestrel `5be3027` | 74 檔 +4822/-312 | 高：display/DRM/校準大改，CX10 BT.1120+GM8827C 面板非上游驗證對象，色偏/黑屏風險 | 第三，先 bench 評估 |
| 5 Open8030 v0.3.0 | fpvOS `07de223`（82d8018） | pin 變更，radio 韌體 blob | 高：雙端 radio 韌體，40MHz/MCS 調校需天空端同步，連線全失風險，需 bench 雙端測試 | 最後 |

## r60 做法（1 的移植）

上游做法：第一顆 named（BB_SET_AP_MAC）、全部候選（BB_SET_CANDIDATES），
radio 接受 named 或任一候選，identify_peer() 讀誰回應；只有拒絕清單的
radio 才輪換。

CX10 原狀：native 路徑不送 candidates，靠 r46 的 1 秒輪換（6 顆配對
最壞約 5 秒等待，實測連線約 10 秒）。

r60：connect 時把全部配對清單（上次連線第一）以 BB_SET_CANDIDATES 送出；
rc=0 停輪換。安全網（上游沒有，CX10 加的）：清單接受後 8 秒沒連上，
自動退回 r46 的 1 秒輪換；清單被拒（rc!=0）每輪重送。單顆配對不變。
log 新增 `BB_SET_CANDIDATES(N peers, connect) -> rc` 與 fallback 行。

## 檔案

- `cx10-install-lou-base-r60.exe`（中文，自用）SHA-256 `bb6d2cb1b8ff95044073a06c3d4a2c16d2278793d5a9fea1a936ee5efb694616`
- `cx10-install-lou-base-r60-en.exe`（English version）SHA-256 `a6e0b5b44208074aa0e936b9602a7ccb91d6d739f0f73985cca123eeba0ee9eb`
- `fpvos-cx10-lou-base-r60.fwu` 21,623,058 bytes SHA-256 `f12ccbeca51ec98826fef930ba78a2c385cb79834d41c2f464116e1d7b15f919`
- runtime SHA-256 `e18c10f4df514a0b7835fcf930b3d50d22bb583d7eedd3491940a9426d23b881`

go vet 中英 + test PASS；runtime aarch64 gcc 建置成功。

## 判讀

1. 多顆配對、只開非上次連線那顆：計時到畫面，應比 r59 快（殭屍 peer 不佔等待）。
2. 只開上次那顆：應維持約 10 秒或更快。
3. 原廠模式與 Open8030 模式各測一次（兩種 radio 都要驗 candidates 接受度）。
4. fetch log 看 `BB_SET_CANDIDATES` rc：rc=0 且無 fallback = 統一搜尋生效；
   出現 fallback 行 = radio 沒理清單，已自動退回輪換，連線應仍正常。
5. 異常退回 r59/r58/r23。
