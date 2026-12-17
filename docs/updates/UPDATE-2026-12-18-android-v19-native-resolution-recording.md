# Android v19：錄影改原生解析度（2026-12-18）

使用者 2026-12-18 00:38–00:39 台北問安卓版目前解析度、
錄影改原生會不會增加眼鏡負荷，確認不會（負荷在平板）
後指示「做」。候選版，未實機確認。已先讀 Dot 狀態
（Dot 核對 v18，指出 PixelCopy bitmap 所有權、影音
時間零點、onDestroy 阻塞三點，本版一併處理）。

## 改了什麼、為什麼改

v18 錄影固定 1280x720@30：864p/1080p 模式下畫面先被
縮到 720p 再編碼，細節白白丟掉。v19 改原生解析度：

1. **按下錄影時快照目前串流原生尺寸。** 尺寸來源是
   SPS 解析與解碼器輸出格式（既有 videoWidth/Height）：
   864p 模式錄 1536x864、1080p 錄 1920x1080、720p 錄
   1280x720，PixelCopy 擷取、HUD 繪製、GL 上傳、H.264
   編碼全程用該尺寸，不再縮放。為什麼用快照不用即時
   跟隨：一個 MP4 不能中途換尺寸；錄影中切影像模式
   畫面縮放進檔案尺寸不分段（維持 v18 不中斷行為），
   下一段錄影自動用新原生尺寸。未連線先按錄影時尺寸
   未知（還沒收到 SPS），用 1920x1080（眼鏡面板/最高
   模式尺寸）立刻開始、不等連線；之後連上 864p 會被
   放大進 1080 檔案（無細節收益、負荷較高），要原生
   864 請連上有畫面後再按錄影。飛機未解鎖但已連線時
   尺寸已知，照樣原生錄黑畫面+HUD。
2. **幀率維持 30fps，位元率依像素縮放。** 原生的是
   解析度不是幀率：864p120 全幀率合成編碼會拖垮已近
   上限的 Pad 5 解碼。位元率由 v18 的 720p 8 Mbps 按
   像素數等比：1536x864 約 11.5 Mbps、1920x1080 約
   18 Mbps，畫質密度不變。負荷增加全在平板
   （PixelCopy 讀回、GL 上傳、編碼都變大），眼鏡端
   串流不變、零額外負荷。右上 REC 膠囊與存檔訊息
   顯示實際尺寸（如 ●REC 1:23 1536x864 12.3MB）。
3. **編碼器拒絕原生尺寸時降級 720p 並明示。** 1536x864
   這類非標準尺寸若 Pad 5 編碼器不接受，自動改
   1280x720 繼續錄，狀態列寫明「原生 WxH 編碼失敗
   降級」，不整段錄影失敗、也不假裝原生。
4. **Dot v18 三點修正。** (a) Bitmap 所有權：每個在途
   PixelCopy 用自己池中的 bitmap，逾時（150ms）標記
   abandoned，遲到的 callback 只把自己那張還回池、
   永不寫進別幀正在用的 bitmap，也不在 callback 可能
   寫入時 recycle；在途上限 4 張防卡住的 PixelCopy
   漏掉無上限原生尺寸緩衝。(b) 影音同零點：影像 PTS
   改以按下錄影的 epoch 為零（原 v18 以第一幀為零，
   編碼器建立耗時會被從影像修剪掉、聲音相對領先），
   音訊本來就以按下為零，兩軌現在同一零點。(c)
   close() 的 join 改到背景 closer 執行緒，不在
   onDestroy 的 UI 執行緒等可能等 UI 的擷取執行緒。

## 檔案與狀態

- Android v19 APK：`cx10-usb-stream-android-v19.apk`，
  307,903 bytes，versionCode 19，SHA-256
  `ba7c405902ffab2b1de8eca8584337962bda8b17700b72489f68b0dd6b09a83e`。
  Android 檔直接交付，不放 DUMP。
- 眼鏡韌體不用更新（HUD 需 r113+、技巧 r115+、
  聲音 r83+，同前版）。

## 驗證

Host 測試全過：ScreenRecordClock 擴至 30 項（原生尺寸
三模式精確、未知尺寸 fallback 1080、奇數尺寸裁偶數、
超大尺寸等比封頂 1920x1080、位元率縮放、影音同零點
首幀偏移保留/單調）＋既有 AnnexB/NCM/TS 音訊/捨層/
HUD 封包/HevcSPS/警報全部，APK 簽名與 badging
（versionCode 19）驗證。未實機確認：Pad 5 原生
1536x864/1920x1080 編碼器是否接受、原生錄影負荷對
直播的影響（佇列/session 是否退步）、相簿播放尺寸與
影音同步、未連線先按的 1080 fallback、錄影中切模式。

## 測試步驟

1. Pad 5 覆蓋安裝 v19；眼鏡 r117（或 r113+）、USB 直播
   ON、USB-C 直連，先確認影音/HUD 同 v18。
2. 天空端 864p 模式連線有畫面後按「● 錄影」：右上應
   顯示 `●REC 0:00 1536x864`；錄至少 1 分鐘（做技巧、
   說話對同步），直播不應變卡；按 ■ 停止，存檔訊息
   應含 1536x864@30。
3. 相簿 Movies/CX10 播放並看檔案資訊：尺寸應為
   1536x864、HUD/技巧在、聲音同步；複製到 PC 用 VLC
   再看一次。切 1080p 模式再錄一段應為 1920x1080，
   切 720p 應為 1280x720。
4. 錄影中切影像模式：不中斷不分段（尺寸維持起錄時
   尺寸屬預期）；停錄再錄應換新原生尺寸。未連線先按
   錄影應立刻 REC 1920x1080，連上後畫面進檔。
5. 異常退 v18，截圖右上錄影膠囊＋除錯面板錄影行
   回報（若顯示降級 720，代表編碼器拒絕原生尺寸）。

---

# Android v19: record at native resolution (2026-12-18) [English version]

User asked (2026-12-18 00:38-00:39 Taipei) what resolution
the Android app uses and whether native-resolution
recording loads the goggles; told the load is on the
tablet only, they said to do it. Candidate, not
hardware-confirmed. DOT-STATUS was read first (Dot
reviewed v18: PixelCopy bitmap ownership, A/V zero point,
onDestroy blocking -- all three addressed here).

## What changed and why

v18 recording was fixed at 1280x720@30, downscaling
864p/1080p picture before encoding. v19 records native:

1. **Snapshot the current stream size on REC press**
   (from SPS parsing / decoder output format): 1536x864
   in 864p mode, 1920x1080 in 1080p, 1280x720 in 720p;
   PixelCopy, HUD drawing, GL upload and H.264 encode all
   run at that size with no scaling. Snapshot, not live
   follow, because one MP4 cannot change dimensions
   mid-file: a mode change during recording is scaled
   into the file size without segmenting (v18 behaviour
   kept), and the next recording uses the new native
   size. REC before any link (size unknown) starts
   immediately at 1920x1080 (goggles panel/max mode);
   an 864p link arriving afterwards is upscaled into
   that file, so press REC after link-up for native 864.
   Disarmed but linked still records native black+HUD.
2. **Frame rate stays 30 fps; bit rate scales with
   pixels** (720p 8 Mbps -> 1536x864 ~11.5 Mbps,
   1920x1080 ~18 Mbps, same bits/pixel). Native
   resolution, not native frame rate: full-rate composite
   encode would drag down the Pad 5 decoder that already
   runs near its limit. All extra load is on the tablet;
   the goggles stream is unchanged. The REC pill and the
   saved message show the actual size.
3. **Encoder refusal falls back to 720p, stated.** If
   the Pad 5 encoder rejects a native size such as
   1536x864, recording continues at 1280x720 and the
   state line says the native size failed and degraded,
   instead of losing the file or pretending native.
4. **Dot v18 fixes.** (a) Bitmap ownership: each
   in-flight PixelCopy owns a pooled bitmap; a timed-out
   capture is abandoned and its late callback only
   returns its own bitmap to the pool, never writing
   into another frame's bitmap, nothing recycled while a
   callback may write; outstanding capped at 4.
   (b) Shared A/V zero: video PTS rebased by the
   button-press epoch, not the first frame, so encoder
   setup time no longer shifts sound ahead of picture.
   (c) close() joins on a background closer thread, not
   the UI thread in onDestroy.

## Files and status

- Android v19 APK: `cx10-usb-stream-android-v19.apk`,
  307,903 bytes, versionCode 19, SHA-256
  `ba7c405902ffab2b1de8eca8584337962bda8b17700b72489f68b0dd6b09a83e`.
  Delivered directly, not in DUMP.
- No goggles firmware update (HUD r113+, Trick Score
  r115+, audio r83+, as before).

## Verification

Host tests all pass: ScreenRecordClock extended to 30
checks (exact native sizes for the three modes, unknown
size fallback, odd-size even crop, oversize cap, bit-rate
scaling, shared A/V zero) plus the existing suite; APK
signature and badging (versionCode 19) verified. Not
hardware-confirmed: Pad 5 encoder acceptance of
1536x864/1920x1080, native-recording load versus live
stability, gallery size/A/V sync, pre-link 1080 fallback,
mid-recording mode change.

## Test steps

1. Install v19 over v18 on the Pad 5; goggles r117 (or
   r113+), USB live ON, USB-C direct; confirm picture/
   HUD/audio as v18.
2. With the air unit linked in 864p mode press REC: the
   pill should read `●REC 0:00 1536x864`; record at
   least 1 minute (tricks, talk for sync), live picture
   must not stutter; stop and check the saved message
   says 1536x864@30.
3. Play from Movies/CX10 and check file info: 1536x864,
   HUD/tricks present, audio in sync; copy to PC/VLC.
   Record again in 1080p (expect 1920x1080) and 720p
   (expect 1280x720).
4. Switch mode mid-recording: no interruption/segment
   (size stays at the start size, expected); stop and
   record again for the new native size. REC before
   link-up should start at 1920x1080 immediately.
5. On trouble fall back to v18 and report the REC pill
   plus debug-panel recording line (a stated 720p
   degradation means the encoder refused native size).
