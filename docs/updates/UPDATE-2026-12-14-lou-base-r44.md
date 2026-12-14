# lou-base r44 連線診斷版（2026-12-14）

診斷版，不宣稱修復，未實機確認。

## 實測（出畫面秒數）
- r40：14 / 24 / 41 / 40（眼鏡冷開機到按鍵有反應，飛機上電同時計時）
- r41（重送加速）：35 / 37 / 36，更差已撤
- r43（auto_band 原廠 10/3/10）：冷開機 25 / 37 / 35；眼鏡不關機只重開飛機 43 / 39 / 44
- 眼鏡開機到按鍵有反應約 26 秒

auto_band 與 re-handshake 節奏皆非瓶頸。暖重啟比冷開機更慢，指向
連線遺失後清理/舊狀態：最可能候選為 8 秒 peer 輪換 × 多個配對
peer（殭屍 peer 使正確天空端每 8×N 秒才被命名一次）、斷線 12 秒
reopen 打斷 association、AUTO 搬頻道吞掉 link 轉換使 handshake
不重送。皆為假設，需 log 證實。

## r44 內容
- 基底 r40 fwu，節拍回 r40（撤 r41），auto_band 回 3/0/0 不變，
  kernel/DTB 與 r40 逐 byte 相同。
- 只加時間戳診斷 log（monotonic ms，前綴 `ar8030: diag t=`）：
  未連線/影像過期時 1Hz heartbeat（ls、events、peer idx/n、
  peer_try/lost/data/ctrl/hs age、reopened、rehs、timeouts、
  auto/hop/fixed/freq、region retry/move age）、peer 輪換、link
  轉換、handshake start/end、silent_check 被擋原因、first video
  bytes、reopen、scan pace、paired count。
- rcS 加開機各段 uptime log（`cx10-diag boot uptime=... start/end Sxx`）。
- 已知差異：runtime 由目前樹重編，含 r42 錄音（預設關）；與 r40
  不只差診斷 log，明寫於此。

## 檔案
- `fpvos-cx10-lou-base-r44.fwu` 21,616,649 bytes
  SHA-256 `0639dfcaa560a244422542fd25652ffa5ebc0fc419996ba3fd0048db0c71139f`
- `cx10-install-lou-base-r44.exe`
  SHA-256 `942afb48929fba0fb845d5de9ceb9b9e60bdde9c86156a2e2784b6e96b5c93a7`
- `cx10-install-lou-base-r44-en.exe`（English version）
  SHA-256 `c0342013acb1d90382282887d8047f2c5f15aa28567be64daab3eeca77cb1af7`
- runtime `ac54934-zh-r44` 8,437,760 bytes
  SHA-256 `7a57c75c5e7931d609d74004f6548048cabe32dae1d843335a05fc237e921505`
- 腳本 `analysis/lou-base/make-lou-base-r44.py`、
  `upstream-integration/cx10-install-lou-base-pc-src/build-r44.sh`
- go vet/test 中英 PASS；安裝工具無 YES/y、preflight、單一 log 含 UART boot log。

## 判讀
刷後等背光 10–20 秒。同條件測：冷開機 3 次、眼鏡不關機只重開
飛機 3 次，記秒數並回傳 log（`diag` 行）。
- heartbeat peer idx 在轉、paired count >1 → peer 輪換假設成立
- 斷線 +12s 出現 reopen 後 ls 重新爬升 → reopen 打斷
- events 增加但無 link 轉換行、silent_check talking=0 → 轉換被吞
- first video bytes 早但畫面晚 → resync gate
異常退回 r40/r23。
