# r80 USB 直播一鍵開啟工具（候選，未實機確認）

## 原因與解法
- 原因：串流是原始 Annex-B H.265，瀏覽器播不了；手打 VLC 網址易打錯埠
  （實例 8000 誤打，正確 8080）。
- 解法：一鍵工具自動檢查 `192.168.3.1:8080` 說明頁（不抓串流、不佔
  單一 viewer 名額），找到 ffplay/VLC 後用正確網址
  `http://192.168.3.1:8080/stream.h265` 低延遲參數開啟；播放器 4 秒內
  結束會判讀無 keyframe/viewer 被佔。等待眼鏡最多 30 秒，單一 log，
  不寫入眼鏡。`-dry-run` 只檢查不開播放器，`-player vlc|ffplay` 可指定。

## 檔案
- `cx10-usb-stream.exe` SHA-256 fb10576fb6c2ba3b9be7f1d834788e0c8732a17e9fd9ac138804b2e436c95fc4
- `cx10-usb-stream-en.exe`（English version）SHA-256 809ea18841b6800eabe20ec21b52a229fbeb905aca074ebce8f4473c11d6c2b7
- 原始碼 `upstream-integration/cx10-usb-stream-pc-src/`（公開庫
  `tools/cx10-usb-stream-pc-src/`），go vet/test 中英 PASS，-h 無副作用。

## 使用步驟（同訊息給使用者）
1. r80 眼鏡 USB 資料線接 PC，天空端連線、眼鏡有畫面。
2. SYSTEM > USB 直播切 ON（預設 OFF，不開沒有串流）。
3. 關掉先前開著的 VLC/ffplay/瀏覽器串流分頁（單一 viewer）。
4. 雙擊 `cx10-usb-stream.exe`，等它自動開播放器，不要手打網址。
5. 黑畫面/失敗看判讀，把同目錄 `cx10-usb-stream-<時間>.log` 傳回；
   連不上先跑 `cx10-usb-stream-diag.exe`。
