# Android v12：Pad 5 v11 佇列溢位（候選，未實機確認）

## 實機證據（使用者影片 2026-12-17 22:36，7 秒）

- 直播中 1536x864、USB NCM 直連、session=11。
- AU 89→90 fps、餵入 223→500、顯示 40→42 fps、丟棄 7→12。
- 佇列 524KB→1217KB（約 3 秒長大）、峰值 1221KB、捨層 0、
  等待峰值 20ms、本 session 溢位 0。
- 上次錯誤：接收佇列溢位，峰值 1535KB、捨層 0，自動重連。
- 聲音等音訊幀，PCM/音訊封包/音訊幀持續增加。

判讀：佇列持續長大 = 解碼執行緒消費跟不上到達；捨層全程 0
且佇列早已跨過 v11 門檻（192/512KB），證明此編碼 AU 全是
temporal id 0，v11 的 temporal 捨層永不觸發。已先讀
DOT-STATUS（Dot 2026-12-17 22:15 核對 r111；v11 段落提醒
持續吞吐不足重連仍會循環、捨層升層不安全）。

## 改了什麼、為什麼改（v12，versionCode 12）

1. 佇列 chunk 批次處理（上限 64KB）：TCP payload 約 1460B 一塊，
   v11 每塊都 drainOutput+drainAudioOutput，約 460 輪 binder
   呼叫/秒壓在解碼執行緒上。
2. 輸出 drain 節流 4ms、音訊 drain 節流 50ms（feedAudio 仍逐
   AAC 幀 drain）；餵幀等 input buffer 改 4ms 切片（v11 是
   1ms 切片＋每片 drain，等待時約 1000 輪/秒跟 codec service
   搶 CPU）。
3. Render 卸載（tid0 串流唯一能卸的載）：佇列 >256KB 時 render
   上限 18→33ms、>512KB 時 100ms；幀照樣解碼（參考鏈不動），
   只是少呈現，讓 surface 合成不再跟解碼追趕搶資源。
4. Temporal 捨層抽成 LoadShedder：門檻降到 160/384KB，ceiling
   在 GOP 內只降不升、keyframe 才重置（Dot v11 建議，避免同層
   幀參考已被捨的幀）。host 測試新增 LoadShedderTest。
5. 狀態列加「輸出 fps」與「tid峰值」；溢位訊息改報實測 AU fps
   （v11 硬寫 120fps，實測 90）。下次回報可分開判讀 tid0 與
   有層串流、餵入卡與輸出卡。

## 檔案

- `cx10-usb-stream-android-v12.apk` SHA-256
  `24ca1129c2c3c956dbaa060c1087a04dfe7ca67000f3f9fa5a12a4ee891b1e15`
  （APK 未附公開庫；zip 放 DUMP\FPVOS）
- 原始碼 `tools/cx10-usb-stream-mobile/android`（MainActivity、
  LoadShedder、LoadShedderTest、build-apk.sh、AndroidManifest、
  README 中英）

## 驗證

Host：AnnexB/NcmTcp/TsAudio/LoadShedder 全 PASS；APK 簽名驗證
與 badging versionCode 12 通過。未實機：Pad 5 長時間佇列、
顯示 fps、聲音、錄影同時直播、拔插恢復。

## 測試步驟

1. 解壓 DUMP 的 `cx10-android-v12-stream.zip`，Pad 5 覆蓋安裝
   v12 APK（versionCode 12）。
2. 眼鏡天空端連線有畫面、SYSTEM > USB 直播 ON，USB-C 直連
   Pad，權限點允許；同 v11 模式（864p90/120）看至少 2 分鐘。
3. 預期：佇列不再單調長大到溢位、session 不再爬升；佇列深時
   顯示 fps 暫降是 render 卸載，佇列回落後應恢復。
4. 再錄影同時看 2 分鐘、拔插等 5 秒恢復；狀態列截圖回報
   （佇列/峰值/捨層/tid峰值/輸出/顯示/session）。異常退 v8
   （已知可播）或 v11。

---

# Android v12: Pad 5 v11 queue overflow (candidate, not hardware-confirmed)

## Hardware evidence (user video 2026-12-17 22:36, 7 s)

1536x864, USB NCM direct, session=11; AU 89->90 fps, fed
223->500, display 40->42 fps, dropped 7->12; queue
524->1217 KB in ~3 s, peak 1221 KB, shed 0, feed-wait peak
20 ms; last error receive-queue overflow at 1535 KB peak,
shed 0. The queue grows monotonically (decoder thread behind
arrival) and shed stayed 0 far past the v11 thresholds, so
this encoder marks every AU temporal id 0 and v11 temporal
shedding never fired. DOT-STATUS read first (Dot 2026-12-17
22:15 checked r111; the v11 section warned reconnect cycles
under sustained throughput shortage and unsafe shed re-admit).

## What changed and why (v12, versionCode 12)

1. Batch queued chunks (up to 64 KB): TCP payloads arrive in
   ~1460 B pieces and v11 ran drainOutput+drainAudioOutput
   after every chunk, ~460 binder rounds/s on the decoder
   thread.
2. Throttle output drain to 4 ms and audio drain to 50 ms
   (feedAudio still drains per AAC frame); wait for input
   buffers in 4 ms slices instead of v11's 1 ms slice plus a
   drain per slice (~1000 rounds/s competing with the codec
   service threads being waited on).
3. Render shedding (the only load a tid-0 stream can shed):
   render cap 18->33 ms above 256 KB queue, 100 ms above
   512 KB; frames still decode (reference chain untouched),
   just presented less often so surface composition stops
   competing with decode catch-up.
4. Temporal shedding extracted to LoadShedder: thresholds
   160/384 KB, ceiling only lowers within a GOP and resets
   at the next keyframe (Dot v11 review). New host test
   LoadShedderTest.
5. Status adds decoder output fps and max temporal id;
   overflow message reports measured AU fps instead of a
   hardcoded 120.

## Files

- `cx10-usb-stream-android-v12.apk` SHA-256
  `24ca1129c2c3c956dbaa060c1087a04dfe7ca67000f3f9fa5a12a4ee891b1e15`
  (APK not in the public repo; zip in DUMP\FPVOS)
- Source `tools/cx10-usb-stream-mobile/android`

## Verification

Host AnnexB/NcmTcp/TsAudio/LoadShedder all PASS; APK signature
and badging versionCode 12 verified. Not on hardware: Pad 5
long-run queue, display fps, audio, recording-while-streaming,
replug recovery.

## Test steps

1. Unzip `cx10-android-v12-stream.zip` from DUMP, install v12
   over v11 on the Pad 5 (versionCode 12).
2. Air unit linked with picture, SYSTEM > USB live ON, USB-C
   direct to the Pad, allow USB permission; same video mode
   as v11 (864p90/120), watch at least 2 minutes.
3. Expect the queue to stop growing monotonically to overflow
   and session to stop climbing; a temporary display-fps dip
   while the queue is deep is render shedding and should
   recover as the queue drains.
4. Then 2 minutes while recording, replug and wait 5 s;
   report the status line (queue/peak/shed/max-tid/output/
   display/session). Fall back to v8 (known playable) or v11.
