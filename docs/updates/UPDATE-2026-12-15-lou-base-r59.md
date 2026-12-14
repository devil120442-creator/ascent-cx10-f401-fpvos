# lou-base r59：斷電誤觸錄影修復（候選版，未實機確認）

基底 r58，只換 runtime，kernel/DTB/radio 不變。

## 原因

使用者回報：飛機斷電後偶爾觸發錄影。

查 arm auto-record 邏輯（`app/ascent_main.cpp`）：

- armed 來源：MSP_STATUS BOXARM 為主，OSD timer scrape 為備援
  （timer 有變化 = armed 持續 3 秒）。
- `arm_state` 以 flight stamp 2 秒內為新鮮，逾時回未知（-1）。
- 但 `arm_seen` 只在 arm 已知時更新，未知期間邊緣一直保留。
- 無連線防啟動只有「影像新鮮（2 秒內）」，沒有 link 連上檢查，
  也沒有 armed 持續確認。

斷電瞬間 FC brownout 可能送出假 armed MSP，或 OSD timer 值變化/
歸零被 scrape 誤判 armed 3 秒；此時影像還新鮮，`arm_seen=0` 的
舊邊緣讓假訊號被當成新解鎖，觸發錄影。偶爾發生與 brownout
時序有關。

延時錄影本身無誤：上鎖確認 2 秒 + Record Delay，斷電期間
`auto_stop_at` 照常到期停止；問題在啟動端。

## 解法

- arm 未知超過 5 秒重置邊緣（`arm_seen=-1`），與開機時
  「第一個已知狀態不觸發」同一原則。
- 自動錄影啟動需 arm=1 持續 1 秒（候選窗 10 秒內），
  且 link 連上（`telemetry.connected`）+ 影像新鮮 + 儲存就緒。
- 正常解鎖約延遲 1 秒開始錄；上鎖延時、延時中再解鎖續錄、
  飛行中 link loss 續錄 60 秒邏輯不變。
- log 新增 `auto-record: arm unknown 5s, edge reset`。

## 檔案

- `cx10-install-lou-base-r59.exe`（中文，自用）SHA-256 `e4fbaed7b59dc1e47a41b0fa5ee73924270097936c7fbbdb2ca840a9eba80279`
- `cx10-install-lou-base-r59-en.exe`（English version）SHA-256 `1cc51e075cb8a988530a678b9ef0c9044b92f2dedece2db06cdedd20c2917775`
- `fpvos-cx10-lou-base-r59.fwu` 21,624,771 bytes SHA-256 `99796f757ff8b7f2ae59effe0b2c983b90dda5e8b5f3f38a707e0038bdd5a6aa`
- runtime SHA-256 `1a545ec56b2edae82f5c09bcf412d931446f896093224e9096fc5d4515c9c7dd`

## 判讀

1. 正常解鎖：約 1 秒後開始錄影；上鎖後依 Record Delay 停止。
2. 飛機斷電（上鎖狀態拔電池）：不應新觸發錄影，重複多次。
3. 飛行中 link loss：錄影繼續，60 秒無影像才停（不變）。
4. fetch log 看 `auto-record:` 行；異常退回 r58/r23。
