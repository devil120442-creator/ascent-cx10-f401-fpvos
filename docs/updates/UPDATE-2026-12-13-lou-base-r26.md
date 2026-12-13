# lou-base r26（2026-12-13）

基底 r25。回復保留 `cx10-install-lou-base-r23.exe`。
使用者回報：r25 已可連線、功率有變動（待機 25、解鎖 500）、錄影依然無法用；
要求設定以眼鏡為主。

## 錄影失效：原因及解法
原因（r21 編號檔名引入，兩個確定性 bug）：
- FPV：編號掃描 `sscanf("fpvOS_%d")` 把舊時間戳檔名
  `fpvOS_20261213_120000.mp4` 讀成編號 20261213，超過迴圈 100000 上限，
  永遠開不了檔。SD 上只要有一支舊錄影就中。
- SCREEN：AscentExportWriter 開檔不帶 O_CREAT（原設計由 export job 預建），
  SCREEN 路徑沒預建檔案，開檔失敗。
解法：編號只認 `fpvOS_NNNN[_screen].mp4` 與 telemetry sidecar（4–5 位數）；
SCREEN 錄影前以 O_CREAT|O_EXCL 預建輸出檔。

## 設定以眼鏡為主：原因及解法
原因：頻道/碼率/MCS 等本來就是眼鏡全域，但功率與相機設定
（解析度/刷新率、EV、場景等）以天空端 MAC 為 key 存 per-peer，
每台天空端都要各設一次。
解法：新增眼鏡全域 `airunit_*` 設定，handshake 沿用原推送路徑改讀眼鏡這一份，
連上自動套用。首次連線若眼鏡尚無選擇，採用該天空端舊設定一次（不洗掉現有
500AUTO/864p120）；機型能力差異只夾限本次連線、不改眼鏡選擇；仍鏡像寫回
per-peer 供降版相容。

## 動態功率依據（待機 25、解鎖 500）
待機 25mW 是天空端韌體自己 park 的（13 dBm），眼鏡只推 Auto Standby 開關。
解鎖後回到命令值：500 FIXED 直接 500；500 AUTO 時眼鏡只給 radio 韌體
13–26 dBm 窗口，調適在 radio 韌體（目標 SNR 22 dB）。待機期間 peer 功率
視為未知、25mW 下 SNR 低於目標，第一個 request 就往上限走——AUTO 是
「先頂、再慢慢降」，不是從低往上爬。

## 交付
- `analysis/lou-base/fpvos-cx10-lou-base-r26.fwu` 21,510,273 SHA-256 `91707a45…c74`
- `upstream-integration/cx10-install-lou-base-r26.exe` SHA-256 `11d0ffe5…a0b`
- `upstream-integration/cx10-install-lou-base-r26-en.exe` (English version) SHA-256 `4fa896b8…44d`
- zh runtime 8,331,264（正規 aarch64 gcc）；go vet 中/英 + go test PASS

## 驗證
刷後等背光 10–20 秒 → FPV 錄 30 秒、SCREEN 錄 30 秒含 HUD、相簿播放；
換另一台天空端連線，功率/解析度應自動套用眼鏡設定。異常刷回 r23。
