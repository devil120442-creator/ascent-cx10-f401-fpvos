# lou-base r29（2026-12-13）

基底 r28。回復保留 `cx10-install-lou-base-r23.exe`。
使用者回報：r28 還是不能錄。

## 原因及解法
原因一（SSH/控制鍵死鍵，程式碼證實）：control socket
`--send-key record` 與 evdev KEY_RECORD 進 `Controller::key` 後，
在 Live/Menu 場景每個分支都落空、靜默無作用；只有前面板 REC
（ascent_main 直接呼叫 apply_receiver("record")）和相簿內的
Record 有作用。也就是說前面板一死，就沒有任何其他路徑能錄影，
SSH 也無法強制觸發來判讀錄影路徑本身好壞。
解法：Controller 在相簿外收到 Record 直接
apply_receiver("record")，與實體 REC 完全同一路徑（含
storage/video/arm 阻擋訊息）；host test 新增 Live/Menu/repeat 三例。

原因二（前面板可能被 S62 重啟害死）：S62 在 ADC unavailable 時
重啟 kestrel；r28 起 panel 已自行重試 open，重啟不但多餘，
若舊 kestrel 沒死乾淨（S60 stop incomplete），新實例永遠
flock 不到 /dev/i2c-1，整段 session 按鍵（含 REC）全死且無 log
說明。r28 的重試也分不出 open 失敗（節點未出現）與 flock 被占。
解法：S62 保留 LCD bias 修正、拿掉 kestrel 重啟；panel 重試每
約 10 秒 log 原因 `panel: ADC still unavailable (/dev/i2c-1:
open: … / flock held by another instance: …)`。

## 一鍵診斷＋強制觸發工具
`cx10-record-force.exe`（中）/ `cx10-record-force-en.exe`
(English version)：先收集 SD/panel/i2c/log 證據，再 SSH 用
control socket 強制觸發錄影約 10 秒並停止（繞過前面板）；
觸發失敗時等 20 秒請使用者按實體 REC，判讀分開：
FORCE-OK（錄影路徑正常、壞在前面板）、FORCE-DEAD-KEY
（r28 以前死鍵）、FORCE-NO-VIDEO/NO-STORAGE/PLAYBACK（被擋原因）、
PANEL-SEEN（按鍵有到、邏輯擋下）、PANEL-NOT-SEEN（前面板全死）。
已在錄影時不觸發，避免誤停。log 自動存
`cx10-record-force-*.log`，傳回判讀。
使用前先開天空端連上圖傳（有畫面），眼鏡停在即時畫面。

## 交付
- `analysis/lou-base/fpvos-cx10-lou-base-r29.fwu` 21,511,727
  SHA-256 `2eea70c2…9dc5e`
- `upstream-integration/cx10-install-lou-base-r29.exe`
  SHA-256 `7e7d5032…8a14`
- `upstream-integration/cx10-install-lou-base-r29-en.exe`
  (English version) SHA-256 `858da309…5309`
- `upstream-integration/cx10-record-force.exe`
  SHA-256 `883584df…f48c`
- `upstream-integration/cx10-record-force-en.exe`
  (English version) SHA-256 `b7c25fb7…be15`
- zh runtime 8,335,360（正規 aarch64 gcc）；go vet 中/英 +
  go test 中/英 PASS（install 與 record-force 皆然）

## 驗證
1. 先在 r28 跑 `cx10-record-force.exe`（天空端有畫面）：預期
   FORCE-DEAD-KEY，證明死鍵；接著按實體 REC 看 PANEL 判讀。
2. 刷 r29，等背光 10–20 秒，圖傳畫面出來後再跑一次
   record-force：預期 FORCE-OK + FORCE-STOP-OK，SD 有新檔。
3. 實體 REC 錄 30 秒再停，相簿播放。
仍失敗：傳回 `cx10-record-force-*.log`（不要重開機先跑）。
異常刷回 r23。
