# lou-base r80 候選：USB 網路串流原始 H.265 原型（未實機）

## 形態
- SYSTEM > USB 直播，預設 OFF；OFF 不開 socket、不 queue picture。
- ON 後眼鏡在 USB CDC-NCM 位址 `192.168.3.1:8080` 提供：
  - `GET /` 說明頁
  - `GET /stream.h265` 原始 FPV H.265 Annex-B（參數集在前、keyframe 起播）
- PC 用 ffplay/VLC 播放，或 curl 抓檔驗證。無 HUD、無聲音、單一 viewer。
- 新 `LiveStreamSink`（`dvr/live_stream.hpp/.cpp`）比照 DVR sink：radio
  thread 只 queue picture reference（pool 低/不完整 picture 直接丟棄
  resync，不 copy 拖慢 radio），server thread 送
  socket；viewer 落後丟到下一個 keyframe 並要求天空端 keyframe，絕不反壓
  radio/decoder。連線/斷線/落後與每 5 秒 pictures/MB/skipped 都有 log。

## 驗證（host）
- 交叉編譯 482 目標 PASS（r79 為 481，+live_stream）。
- Host 功能測試：假 picture 餵入，curl 抓 `/stream.h265`，NAL 順序
  VPS(32)/SPS(33)/PPS(34) → IDR(19) → trailing，說明頁正常。
- go vet/test 中英 PASS（安裝器建置內）。
- 新選單字串字形子集檢查：缺字 []。

## 未驗證
- 實機 NCM throughput、CPU、延遲、對 120fps 顯示/錄影的影響。
- STOCK 模式 keyframe/參數集行為；斷 link/重連；viewer 中途斷線。
- 瀏覽器直接播 H.265 不在原型範圍（用 ffplay/VLC）。

## 檔案
- cx10-install-lou-base-r80.exe SHA-256 6e6737ae6f29cd4f385b2d00eed16a6ec280b5d5f454e9ab4381302dc4bb21f3
- cx10-install-lou-base-r80-en.exe SHA-256 3db24e3bdce744f959c899e966b992489ab2df5dc7389f1b174c03877a9f87bb
- fpvos-cx10-lou-base-r80.fwu 21,230,708 bytes SHA-256 5d29b51ba5d31963371ff1850f07ad8205a097e9ca6549bee4a10da4919f27f5（餘裕 527,244）
- runtime 8,044,544 SHA-256 1758c941156672cd9db6348a442f29bff99c4d608741082034009857cc0ac073
- patch analysis/lou-base/r80-usb-stream.patch

## 測試步驟
1. 刷 r80，USB 線連 PC（眼鏡 192.168.3.1），天空端連線出畫面。
2. SYSTEM > USB 直播切 ON（預設 OFF，不開不會有串流）。
3. PC 開 http://192.168.3.1:8080/ 看說明，或直接：
   `ffplay -fflags nobuffer -flags low_delay http://192.168.3.1:8080/stream.h265`
   VLC：媒體 > 開啟網路串流，貼同一網址。
4. 比較：眼鏡畫面卡頓、PC 延遲、錄影同時開是否正常；關 OFF 應停止。
5. 異常退 r79/r67。r77 編號、無 beep probe 仍待測。
