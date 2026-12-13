# lou-base r40（2026-12-14）

基底 r39。回復保留 `cx10-install-lou-base-r23.exe`。
使用者要求：連線前積極掃、連線後照原本；順便檢查 fpvOS 其他裝置掃描參數。

## 其他裝置掃描參數（查證）

fpvOS 上游地面端裝置 `auto_band` 全部相同（Open8030 設定）：
ascent-vrx、p1-goggle、p1-nano-vrx 的 `radio.json` 均為
`scan_count=3, scan_inr=0, round_inr=0`（含 gain_thred/down/up），
與 CX10 的 `open8030.json` 一致。原廠 stock `bb_config_gnd.json`
為 `10/3/10`。即 CX10 沒有比其他 fpvOS 裝置更消極，連線慢
不是 CX10 獨有參數問題。

## 原因及解法

原因：`bb_config` 的 `auto_band` 是載入時參數——arlink 以
`cfg_name` 載入設定，`bb_client.h`/`bb_ioctl_v2.h` 無 runtime
設定 auto_band 的 API。連上後改晶片內參數必須重載 radio，
會把剛連上的鏈路斷掉，所以不能字面切換晶片掃描參數。
連線慢的可改節拍在 kestrel 層：頻道掃描（BB_GET_CHAN_INFO）
未開掃描畫面時 2 秒一次；ar_libre 連線狀態輪詢是 5 秒安全網，
事件延遲/遺失時最多多等數秒才送 handshake。

解法（r40，kestrel runtime）：
- 未連線（link_state != 2）：頻道掃描 200 ms 一次（原 2 s）、
  連線狀態輪詢 400 ms（原 ar_libre 5 s）。
- 連上後：恢復原節拍（掃描 2 s、狀態輪詢原值），飛行行為不變。
- log 印 `ar8030: scan pace aggressive/normal` 標示切換。
- kernel/DTB/radio 設定不變；handshake 250 ms 間隔保留
  （PA brownout 防護，不縮）。

未證實：積極輪詢能省多少秒需實機 A/B（同位置計時天空端開機
到畫面出現，r39 vs r40 各三次）。若無改善，瓶頸在晶片
auto_band/handshake 本身，下一步才是單變數改 open8030.json
auto_band 回原廠 10/3/10 實測。

## 交付

- `analysis/lou-base/fpvos-cx10-lou-base-r40.fwu` 21,535,983
  SHA-256 `e954e68625f67b9a00b6c9cb5af98ac12b8138c4fcf2dc9421ec6ded08bd15a3`
- `upstream-integration/cx10-install-lou-base-r40.exe`
  SHA-256 `33468fd6dcb487b352ad3735fcda5d24d8273ccf1f6c99c2f79a4d8155c04a52`
- `upstream-integration/cx10-install-lou-base-r40-en.exe`
  (English version)
  SHA-256 `5f1186dcafd17fd5567a37ddb957f504cbbe6835aa961310c1f055c5f36a9065`
- zh runtime 8,359,936（aarch64 gcc 13.3，KG_REV `ac54934-zh-r40`，
  SHA-256 `a1e98e0fd01bf6e235093c115db296ded12464beb21d42de8a9af18e3431f288`）
- go vet/test 中英 PASS（build-r40.sh）

## 驗證（未實機確認）

刷 r40 等背光 10–20 秒；天空端開機計時到畫面出現，與 r39
同位置各三次比較；log 應有 scan pace aggressive→normal。
異常刷回 r23。
