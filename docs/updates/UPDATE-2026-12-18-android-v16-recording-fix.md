# Android v16 平板錄影修復（2026-12-18）

使用者回報（2026-12-18 00:08 台北）：安卓要顯示錄影狀態，
且按錄影後沒有存在平板內。v15 候選未實機確認即被回報，
本版依程式碼路徑判讀修復，仍是候選、未實機確認。

## 原因判讀

1. **錄影永遠等不到 keyframe。** v15 只從 keyframe 開始錄，
   但天空端編碼是 intra refresh，串流中途很少有 IDR/CRA，
   keyframe 主要出現在 viewer 連線或模式切換時（app 自己的
   解碼 watchdog 就是靠重連向眼鏡取新 keyframe）。直播中途
   按錄影 → 永遠「待命」→ 按停止 → 什麼都沒存。音軌等待
   又只在 keyframe 到達時才檢查並重新起算，雪上加霜。
2. **錄影狀態看不見。** 待命/失敗/已存只顯示在隱藏除錯
   面板與 6 秒自動隱藏的控制列；左上膠囊只在真的錄影中
   才顯示 REC。使用者無從知道錄影根本沒開始。
3. **存檔失敗會刪檔且訊息同樣看不見。** muxer stop 失敗
   時半成品被移除（正確，沒 moov 的 MP4 不能播），但原因
   只進隱藏面板。

## 改了什麼、為什麼改

1. **待命超過 1.2 秒自動重連取 keyframe。** 按錄影後若
   1.2 秒內沒有 keyframe 開始錄影，app 自動重連一次
   （新 viewer 讓眼鏡從新 keyframe 開始送，同 watchdog
   機制），畫面短暫停頓後錄影開始；冷卻 8 秒避免重連
   迴圈。分段續錄（斷線/模式變更）同樣適用。為什麼：
   等 keyframe 在 intra refresh 串流上等不到，必須主動取。
2. **錄影狀態常駐顯示。** 右上角紅色膠囊常駐：錄影中
   `●REC m:ss 大小MB`、待命 `●錄影待命 等keyframe Ns`、
   停止後已存檔名/失敗原因/取消原因保留顯示 15 秒；
   左上膠囊待命時也加前綴。為什麼：錄影是觀眾操作，
   狀態必須一眼可見，不能藏在除錯面板。
3. **音軌等待從按錄影起算**，不再在每個 keyframe 重新
   起算跳過 keyframe；2 秒等不到麥克風就錄無聲（同 v15）。
4. **錄影 AU 淨化（HevcAu，host 測試）。** 寫入 MP4 前
   移除 AUD NAL（部分 muxer 會把 AUD 開頭的樣本判為非
   sync，stop 失敗整檔被刪），keyframe AU 缺 VPS/SPS/PPS
   時補上已知 csd 讓樣本自包含。解碼器仍收原始 AU，
   直播不受影響。
5. **待命時按停止明示**「錄影取消（未等到 keyframe，
   未存檔）」，不再只顯示「未錄影」。

## 檔案與狀態

- Android v16 APK：`cx10-usb-stream-android-v16.apk`，
  295,615 bytes，versionCode 16，SHA-256
  `2f9fae6de00a3b99478bedd807897f36f243b6627d59eba439e96a2e833915d3`。
  Android 檔直接交付，不放 DUMP。
- 眼鏡韌體不用更新（錄影用既有 `/stream.ts`）。

## 驗證

Host 測試全過：新增 `HevcAuTest`（11 項：AUD 移除、
csd 補齊、非 keyframe 不補、3-byte start code 正規化、
重連決策寬限/冷卻）；既有 AnnexB/NCM/TS 音訊/捨層/
HUD 封包/RecordTimeline/HevcSPS 全過；APK 簽名驗證
通過，badging versionCode 16。
未實機確認：Pad 5 按錄影後重連取 keyframe 是否順利
開始、MP4 在相簿 Movies/CX10 播放與影音同步、狀態
膠囊顯示、長時間錄影直播退步。

## 測試步驟

1. Pad 5 覆蓋安裝 v16。眼鏡 USB 直播 ON、天空端連線
   有畫面，USB-C 直連，先確認影音/HUD 正常。
2. 點膠囊開控制列按「● 錄影」：右上應出現
   `●錄影待命 等keyframe`，約 1–3 秒內（可能畫面短暫
   停頓重連）變 `●REC 0:00` 計時。
3. 錄至少 1 分鐘按 ■ 停止：右上顯示
   「錄影已存 Movies/CX10/CX10_….mp4」保留 15 秒。
4. 開系統相簿 Movies/CX10 播放確認畫面/聲音；複製到
   PC 用 VLC 再看一次。
5. 異常退 v15，截圖右上錄影膠囊 + 長按膠囊開除錯
   面板截圖回報（錄影行有狀態/秒數/大小）。

---

# Android v16 tablet recording fix (2026-12-18)

User report (2026-12-18 00:08 Taipei): show the recording
state, and pressing record saved nothing on the tablet.
v15 was an unconfirmed candidate; this fix is from code-path
analysis and is still a candidate, not hardware-confirmed.

## Diagnosis

1. **Recording waited forever for a keyframe.** v15 only
   starts at a keyframe, but the air encoder uses intra
   refresh: mid-stream IDR/CRA is rare, keyframes mainly
   appear on viewer connect or mode change (the app's own
   decoder watchdog reconnects to get a fresh one). Pressing
   REC mid-stream stayed "armed" forever; stopping saved
   nothing. The audio-track wait was also only evaluated
   (and restarted) at keyframes, compounding it.
2. **Recording state was invisible.** Armed/failed/saved
   showed only in the hidden debug panel and the
   auto-hiding control bar; the pill showed REC only while
   actually recording.
3. **Save failure deleted the file silently** (correct for
   a moov-less MP4, but the reason was hidden too).

## What changed and why

1. **Auto-reconnect for a keyframe after 1.2 s armed.**
   A fresh viewer makes the goggles start on a fresh
   keyframe (same mechanism as the watchdog); 8 s cooldown
   prevents reconnect loops. Segment rollover uses the
   same path. Waiting alone cannot work on intra refresh.
2. **Always-visible recording banner** (top-right):
   `●REC m:ss sizeMB` while recording, armed-waiting with
   elapsed seconds, and saved filename / failure / cancel
   reason kept for 15 s after stopping. The left pill also
   prefixes the armed state.
3. **Audio wait measured from arming**, not restarted at
   each keyframe; video-only after 2 s without microphone.
4. **Recorded AU cleanup (HevcAu, host-tested):** strip
   AUD NALs (some muxers mark AUD-first samples non-sync,
   failing stop and deleting the file) and prepend known
   VPS/SPS/PPS to keyframe AUs that lack them. The decoder
   still gets the original AU.
5. **Stopping while armed says so:** "cancelled (no
   keyframe, nothing saved)" instead of just "not recording".

## Files and status

- Android v16 APK: `cx10-usb-stream-android-v16.apk`,
  295,615 bytes, versionCode 16, SHA-256
  `2f9fae6de00a3b99478bedd807897f36f243b6627d59eba439e96a2e833915d3`.
  Delivered directly, not via DUMP.
- No goggles firmware change.

## Verification

All host tests pass, including new `HevcAuTest` (11 checks:
AUD strip, csd prepend, non-keyframe untouched, 3-byte
start-code normalization, reconnect grace/cooldown);
existing AnnexB/NCM/TS-audio/shedding/HUD/RecordTimeline/
HevcSPS tests pass; APK signature verified, versionCode 16.
Not hardware-confirmed: Pad 5 keyframe reconnect start,
MP4 gallery playback/A-V sync, banner display, long-record
live-view regression.

## Test steps

1. Install v16 over v15 on the Pad 5; goggles USB live ON,
   air unit linked, USB-C direct; confirm video/audio/HUD.
2. Tap pill, tap record: top-right shows armed-waiting,
   within ~1-3 s (brief reconnect freeze possible) it
   becomes `●REC 0:00` counting.
3. Record at least 1 minute, tap stop: banner shows the
   saved Movies/CX10 filename for 15 s.
4. Play from gallery Movies/CX10; check in VLC on PC too.
5. On trouble fall back to v15 and screenshot the banner
   plus the debug panel recording line.
