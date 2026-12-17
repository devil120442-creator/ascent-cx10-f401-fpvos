# Android v18：直接錄接收畫面＋HUD，不用等飛機解鎖（2026-12-18）

使用者要求（2026-12-18 00:29 台北）：「錄影直接錄製接收到的
畫面以及繪製上去的hud 不用等飛機解鎖」。候選版，未實機確認。

## 改了什麼、為什麼改

v15–v17 的錄影是把收到的 H.265+AAC 原樣封裝成 MP4：不燒
HUD，而且要等串流 keyframe 才能開始（intra refresh 串流中途
幾乎沒有 keyframe，v16 還要自動重連去取）。使用者要的是
「平板上看到什麼就錄什麼」，所以 v18 整條錄影路徑換掉：

1. **按下錄影立刻開始，不等解鎖/keyframe/重連。**
   檔案時鐘從按鈕按下起算；天空端還沒連線、飛機未解鎖
   （DISARMED）或沒畫面時，錄到的是黑畫面＋當下 HUD，
   跟觀眾在平板上看到的一致。錄影中天空端連上、解鎖、
   斷線重連、切換影像模式都不分段、不中斷，整段就是
   觀眾看到的連續畫面。為什麼：錄影不再依賴串流的
   keyframe/arm 狀態，v16 的「待命等 keyframe＋強制
   重連」路徑整段移除，按錄影永遠不會打擾直播連線。

2. **畫面＋HUD 合成後編碼。** 每個輸出幀以 PixelCopy 把
   SurfaceView 接收畫面縮放擷取到 1280x720，再把同一個
   HudOverlayView（canopy/arena、BF OSD、技巧分數）與
   警報橫幅畫上去，經 OpenGL 渲染進 MediaCodec 編碼器
   input surface（H.264 720p30、8 Mbps），AAC 麥克風
   聲音原樣併入同一 MP4，存 Movies/CX10。膠囊/控制列/
   錄影狀態等 UI 不入鏡。為什麼用 GL 不用 Canvas 畫
   編碼器 surface：Android 文件明說 lockCanvas 在編碼器
   surface 上可能失敗或結果異常，Xiaomi 機型另有
   hardware canvas 問題回報，GL 是支援路徑。
   為什麼 720p30 不是原解析度全幀率：Pad 5 解碼已近
   上限（v11/v12 佇列溢位），PixelCopy 讀回＋GL 上傳＋
   編碼再疊上去必須封頂，否則錄影會拖垮直播；全品質
   原始檔仍是眼鏡端錄影，平板這份是含 HUD 的觀眾版。

3. **聲音不擋錄影開始。** 按下時已知麥克風格式就直接
   帶音軌；還不知道時 MP4 軌道佈局最多等 0.7 秒
   （期間編碼樣本先緩衝，不遺失），等不到就錄無聲並
   在狀態明示，之後才出現的聲音不進這支檔案（Lite 無
   麥克風屬正常無聲）。聲音以到達時間對齊錄影時鐘，
   跟顯示畫面同一時鐘，不依賴串流 PTS epoch。

4. **失敗可見、不拖直播。** 擷取逾時跳幀（時間戳保持
   時長正確）、狀態列顯示錄影幀數與擷取失敗數；編碼/
   儲存失敗停止錄影並顯示原因，已編碼部分盡量存檔；
   writer 佇列上限 16MB，儲存跟不上停錄影不卡解碼；
   相簿發布（IS_PENDING 清除）有驗證結果，發布失敗
   刪檔並明示，不再回報使用者找不到的「已存」。
   順帶修 Dot v17 指出的兩點：警報評估改回 UI 執行緒、
   onDestroy 移除 UI tick。

移除：`RecordTimeline`/`HevcAu`（原始封裝時間軸與 AU
淨化）隨舊路徑刪除，host 測試改 `ScreenRecordClockTest`
釘住「frame 0 立刻到期、慢擷取跳幀不拉長時長、聲音
單調、muxer 不等 arm/keyframe」。

## 檔案與狀態

- Android v18 APK：`cx10-usb-stream-android-v18.apk`，
  303,807 bytes，versionCode 18，SHA-256
  `30579e56055a1e978976cf8ff07933174d9226a68fe3b9d6d8cb8fcddf9593e0`。
  Android 檔直接交付，不放 DUMP。
- 眼鏡韌體不用更新（HUD 需 r113+、技巧分數 r115+、
  聲音 r83+，同前版；舊韌體錄到無 HUD/無聲畫面）。

## 驗證

Host 測試全過：新增 `ScreenRecordClockTest`（18 項）＋
既有 AnnexB/NCM/TS 音訊/捨層/HUD 封包/HevcSPS/警報
全部，APK 簽名與 badging（versionCode 18）驗證。
未實機確認：Pad 5 PixelCopy 擷取、GL 編碼器 surface、
720p30 合成負載對直播的影響、相簿播放影音同步、
未解鎖/未連線起錄、錄影中拔插與模式切換、長時間錄影。

## 測試步驟

1. Pad 5 覆蓋安裝 v18；眼鏡 r117（或 r113+）、USB 直播
   ON，USB-C 直連，先確認影音/HUD 同 v17。
2. **飛機不要解鎖**（甚至天空端先不開）：點膠囊開控制列
   按「● 錄影」，右上應立刻 `●REC` 計時（無待命）；
   再開天空端連線、解鎖做技巧，錄至少 1 分鐘按 ■ 停止，
   應顯示「錄影已存 Movies/CX10/…（畫面+HUD，含聲音）」。
3. 相簿 Movies/CX10 播放：開頭是黑畫面+HUD、連線後畫面
   與 HUD/技巧/警報橫幅都在、聲音同步、無膠囊/控制列
   UI；複製到 PC 用 VLC 再看一次。
4. 錄影中拔插 USB、切影像模式：錄影不應中斷或分段，
   直播不應變卡；除錯面板看錄影幀數/擷取失敗數。
5. 異常退 v17，截圖右上錄影膠囊＋除錯面板錄影行回報。

---

# Android v18: record the received picture + HUD directly, no arm wait (2026-12-18) [English version]

User request (2026-12-18 00:29 Taipei): record the
received picture plus the drawn HUD directly, without
waiting for the aircraft to arm/unlock. Candidate, not
hardware-confirmed.

v15-v17 muxed the raw received H.265+AAC: no HUD burned
in, and recording could only start at a stream keyframe
(the intra-refresh stream rarely emits one mid-stream, so
v16 force-reconnected to get one). v18 replaces that path
with what the spectator actually sees:

1. **Recording starts on the button press.** No arm state,
   no keyframe, no reconnect (the v16 armed/force-reconnect
   path is removed, so REC never disturbs the live link).
   Before link-up or while disarmed the file holds the
   black/no-signal picture with whatever HUD is on screen;
   link-up, arming, replug and mode changes mid-recording
   do not segment or interrupt the file.
2. **Picture + HUD composited, then encoded.** Each output
   frame PixelCopy-scales the SurfaceView picture into
   1280x720, draws the same HudOverlayView (canopy/arena,
   Betaflight OSD, Trick Score) plus the alarm banner over
   it, and renders via OpenGL into a MediaCodec encoder
   input surface (H.264 720p30, 8 Mbps) with the received
   AAC microphone audio muxed into the same MP4 under
   Movies/CX10. Pill/control-bar/REC UI is not recorded.
   GL instead of Canvas because Android documents
   lockCanvas on an encoder surface as possibly failing,
   with Xiaomi hardware-canvas problems reported. 720p30
   caps PixelCopy readback + GL upload + encode load so
   recording cannot starve the near-limit Pad 5 decoder
   (v11/v12 queue-overflow history); the goggles recording
   remains the full-quality original.
3. **Audio never blocks the start.** A known microphone
   format joins from frame 0; an unknown one gets at most
   0.7 s for the MP4 track layout decision (encoded
   samples buffer meanwhile, nothing lost), then the file
   is video-only and says so. Audio is stamped on the
   recording clock by arrival, matching the displayed
   picture across reconnects.
4. **Failures are visible and live view wins.** Capture
   timeouts skip frames (timestamps keep duration honest),
   status shows recorded frames and capture failures,
   encode/storage failure stops recording with a reason
   and saves the partial file when possible, the writer
   queue is bounded at 16 MB, and MediaStore publish
   (IS_PENDING clear) is verified instead of reporting a
   save the user cannot find. Also fixes two Dot v17
   notes: alarm evaluation back on the UI thread, UI tick
   removed in onDestroy.

Removed with the old path: `RecordTimeline`/`HevcAu`;
host coverage is now `ScreenRecordClockTest` (frame 0 due
immediately, slow capture skips without stretching
duration, monotonic audio, muxer never waits for
arm/keyframe).

Files: Android v18 APK 303,807 bytes, versionCode 18,
SHA-256 `30579e56…93e0` (delivered directly, not in
DUMP). No firmware change (HUD r113+, tricks r115+,
audio r83+, as before). Host tests all pass (new
ScreenRecordClockTest 18 checks plus all existing, APK
signature/badging). Not hardware-confirmed: Pad 5
PixelCopy capture, GL encoder surface, 720p30 composite
load vs live view, gallery playback sync, recording
before arm/link, replug/mode change mid-recording, long
recordings. Fall back v17.
