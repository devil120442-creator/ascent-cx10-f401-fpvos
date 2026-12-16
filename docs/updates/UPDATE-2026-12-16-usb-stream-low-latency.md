# r80 USB 直播延遲約 20 秒：原因與 v2 低延遲一鍵工具（候選，未實機確認）

## 實機回報
- 2026-12-16 21:43 使用者：可以直播，但延遲大約 20 秒。

## 原因
- 眼鏡端不是瓶頸：`LiveStreamSink` ring 只有 64 張（864p120 約 0.5 秒），
  viewer 落後就丟到下一個 keyframe，socket 有 `TCP_NODELAY`，不反壓 radio。
- 串流是原始 Annex-B H.265，**沒有時間戳**。ffplay/VLC 對裸流會自己假設
  幀率（預設約 25 fps）來排程。864p120 進來時每張幀都被當成「太早到」，
  永遠不會被判 late、永遠不丟幀，播放器佇列無上限累積——看越久延遲越大，
  約 20 秒與此吻合。v1 工具只設了 `--network-caching=150`，沒給幀率，
  所以擋不住這種累積。
- 關鍵方向：假設幀率**高估**只會丟幀（延遲有界），**低估**才會積延遲。

## 解法（v2，不用重刷眼鏡）
- 一鍵工具 v2 開播放器時明給幀率，預設 144（CX10 最高模式）：
  - ffplay：`-f hevc -framerate 144 -fflags nobuffer -flags low_delay
    -framedrop -probesize 32768 -analyzeduration 0 -max_delay 0`
  - VLC：`--hevc-fps=144 --network-caching=100 --live-caching=100
    --clock-jitter=0 --drop-late-frames --skip-frames`
- `-fps N` 可指定實際模式（60/100/120/144），必須 >= 實際幀率；
  不確定就用預設 144。
- 其餘行為同 v1：先查說明頁（不佔單一 viewer）、正確網址
  `http://192.168.3.1:8080/stream.h265`、單一 log、不寫入眼鏡。

## 檔案
- `cx10-usb-stream-v2.exe` SHA-256 471f60b4e07548dfbde07e8a11a3f0878447bb7ad1fe9c20fc0e91971bad05e2
- `cx10-usb-stream-v2-en.exe`（English version）SHA-256 7d7c9fb2172b89220fe58f596cc14dcba26328022e609d4a72032409577e30aa
- 原始碼 `upstream-integration/cx10-usb-stream-pc-src/`（公開庫
  `tools/cx10-usb-stream-pc-src/`），go vet/test 中英 PASS，
  新增回歸測試確認 ffplay/VLC 參數都帶幀率。

## 使用步驟（同訊息給使用者）
1. r80 眼鏡 USB 資料線接 PC，天空端連線、眼鏡有畫面（864p120 即可）。
2. SYSTEM > USB 直播切 ON（預設 OFF）。
3. 關掉先前開著的 VLC/ffplay/瀏覽器串流分頁（單一 viewer），
   舊 v1 工具不要再用。
4. 雙擊 `cx10-usb-stream-v2.exe`，等自動開播放器。
5. 量延遲：眼鏡前揮手/遮鏡頭，PC 畫面應在約 1 秒內跟上，
   且看 1 分鐘後延遲不應變大。若仍大：記下用哪個播放器
   （log 有寫）、延遲是否隨時間變大，把 log 傳回——那就指向
   PC 解碼跟不上 120fps，下一步改 60fps 模式或硬體解碼確認。

## 未驗證
- v2 實機延遲（等使用者回報）；PC 軟體解碼 864p120 能力未量。
- 長期解法仍是眼鏡端送帶時間戳的封裝（MPEG-TS/fMP4），列 r81 評估，
  本次先用 PC 端幀率提示止血，不重刷。
