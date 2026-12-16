# r80 USB 直播「網頁無反應」診斷工具（候選，未實機）

## 先講最可能原因
- 瀏覽器播不了原始 Annex-B H.265：開 `http://192.168.3.1:8080/stream.h265`
  在瀏覽器裡空白/下載/一直轉圈是預期行為，要用 ffplay 或 VLC 開同一網址。
  說明頁是 `http://192.168.3.1:8080/`（根目錄）。
- 天空端未連線/眼鏡無畫面時，串流只有 header、等 keyframe，播放器也無反應。
- 單一 viewer：先前開著的 ffplay/VLC/瀏覽器分頁佔住名額，新的連不上/503。
- PC 不在 USB 網路上（沒拿到 192.168.3.x）：線材、Windows USB 網路驅動、VPN。
- 程式碼面已查：選單開關接線與錄音開關同型（已實證可用）；server 綁
  `192.168.3.1:8080`，bind 失敗時 r80 靜默每 2 秒重試、不 log，這是診斷盲點，
  下一版應 log bind errno 並考慮綁 INADDR_ANY（上游 webstream 即綁 ANY）。

## 工具
- `cx10-usb-stream-diag.exe` SHA-256 a03b1636a266d204db769a40ae015c637a7733b3bad06e67ab41f4fecca84f95
- `cx10-usb-stream-diag-en.exe`（English version）SHA-256 f59090d4e3ef6da57baa927fee93a974c35be58910324e0891164c1b7046ad97
- 原始碼 `upstream-integration/cx10-usb-stream-diag-pc-src/`，go vet/test 中英 PASS，
  本機假 server 實測判讀正確（NAL 32/33/34/19）。
- 唯讀：PC 端測介面位址、TCP :22/:8080、GET / 與 /stream.h265 位元組/NAL；
  SSH 查眼鏡介面、netstat :8080、usb_stream 設定、kestrel log usb-stream 行。
  抓串流短暫佔用單一 viewer 名額後斷開。不寫入眼鏡。

## 使用步驟（同訊息給使用者）
1. r80 眼鏡 USB 線連 PC，天空端連線、眼鏡有畫面，SYSTEM > USB 直播 ON。
2. 關掉先前開著的 ffplay/VLC/瀏覽器串流分頁。
3. 雙擊 `cx10-usb-stream-diag.exe`，等約 15 秒，看判讀，把 log 傳回。
4. 若判讀「串流正常」：VLC 媒體 > 開啟網路串流，貼
   `http://192.168.3.1:8080/stream.h265`；或 ffplay 同網址。不要用瀏覽器播。
