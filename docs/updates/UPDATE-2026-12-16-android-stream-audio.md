# Android 直播 app v3 加聲音（2026-12-16）

實機回報：Pad 5 以 Android app v2（app 自己講 NCM）直播可用、
延遲正常；iPhone 直播與同時錄影、錄影聲音正常。使用者要求
安卓版也加聲音（安卓維持 app，網頁版給 iPhone）。

原因：Android v2 連 `/stream.h265` 裸 H.265，本來就沒有音訊
軌；r83 起眼鏡已有 `/stream.ts` MPEG-TS 影音合流（H.265 +
AAC-LC 8 kHz mono），iOS app 與 PC 一鍵工具已改連 TS，
Android 是最後一個沒接的 client。

解法（Android app v3，versionCode 3 / versionName 3.0，
覆蓋安裝 v2）：
- 改連 `/stream.ts`：新增 `TSDemuxer`（video PID 0x100 /
  audio PID 0x101，PAT/PMT 略過，鏡像 iOS TSDemuxer.swift）
  與 `AdtsParser`（ADTS 去頭、csd-0 由 header 推導、CRC
  header 與跨 packet 切分處理、格式變更重啟解碼器）。
- 聲音：AAC MediaCodec 解碼 + `PERFORMANCE_MODE_LOW_LATENCY`
  AudioTrack（約 250 ms 緩衝上限）；解碼忙丟 128 ms 幀、
  AudioTrack 緩衝滿就 flush 重同步，不讓聲音延遲累積
  （環境音，低延遲優先於影音同步精度）。狀態列顯示聲音
  格式、音訊幀數與音訊丟棄數。
- 舊韌體相容：`/stream.ts` 回 HTTP 404（r82 以前）自動退回
  `/stream.h265` 無聲畫面，狀態列明示「無聲（眼鏡需
  r83+）」；按重新連線先重試聲音路徑。系統乙太網路 socket
  與 USB NCM 直連兩條路徑共用同一套解封裝/解碼。
- 影像路徑不變：Annex-B AU、丟 AU 等 keyframe、只呈現
  最新幀；無 HUD、單一 viewer。Lite+ 有麥克風才有聲音，
  Lite 無麥克風沒聲屬正常。

檔案：
- `cx10-usb-stream-android-v3.apk` 33,195 bytes SHA-256
  `4b8cad55c9c3081b2827371e416651bb9a7d113f3b4e03c8ce249594939e996c`
  （debug 簽名，覆蓋安裝；公開庫只放原始碼，APK 未附）

驗證（host）：`TsAudioTest` 全 PASS（TS 跨 chunk 重組、
adaptation stuffing、垃圾 resync、ADTS CRC header、半幀
等待、csd-0 0x1588）；ffmpeg 產生的真實 HEVC + AAC 8 kHz
mono TS（2 秒）經同一套 demux/parser 還原 60 AU（2
keyframe）與 17 音訊幀；既有 AnnexB/NcmTcp host 測試全
PASS；APK 簽名驗證與 badging（versionCode 3）通過。
未實機確認，不宣稱已有聲音。

測試步驟：
1. APK 傳到 Pad 5 覆蓋安裝 v3。
2. 眼鏡 r84/r83（聲音需 r83+）：天空端連線有畫面（Lite+
   有麥克風）、SYSTEM > USB 直播 ON（預設 OFF）。
3. 關掉 PC/iPhone 播放器（單一 viewer，佔住回 503）。
4. USB-C 資料線直連 Pad 5，開 app，USB 權限點允許，
   平板音量開大，對天空端說話/敲擊。
5. 預期狀態列「直播中」+「聲音 8000Hz 1ch」且音訊幀持續
   增加、聽得到聲音；揮手/說話對照延遲與影音同步，再測
   同時錄影與拔線重插。異常截圖狀態列回報；舊韌體應自動
   退回無聲畫面並明示需 r83+。

---

# Android stream app v3 with audio (2026-12-16) [English]

Hardware reports: Pad 5 streaming works with Android app v2
(app-side NCM), latency normal; iPhone streaming, simultaneous
recording and recording audio confirmed. The user asked for
sound on Android too (Android stays an app; the web player is
for iPhone).

Cause: Android v2 connected to `/stream.h265` bare H.265 with
no audio track. Since r83 the goggles serve `/stream.ts`
MPEG-TS (H.265 + AAC-LC 8 kHz mono); the iOS app and PC
launcher already use it, Android was the last client without.

Fix (Android app v3, versionCode 3, installs over v2):
- Connects to `/stream.ts`: new `TSDemuxer` (video PID 0x100 /
  audio PID 0x101, PAT/PMT skipped, mirroring iOS) and
  `AdtsParser` (ADTS header strip, csd-0 derived from the
  header, CRC headers and cross-packet splits handled, format
  change restarts the decoder).
- Audio: AAC MediaCodec + `PERFORMANCE_MODE_LOW_LATENCY`
  AudioTrack (~250 ms buffer ceiling); busy decoder drops the
  128 ms frame, a full AudioTrack buffer flushes and resyncs
  instead of accumulating lag (environment audio, latency over
  sync precision). Status line shows audio format, frame count
  and drops.
- Old-firmware fallback: HTTP 404 on `/stream.ts` (pre-r83)
  automatically falls back to `/stream.h265` video-only with
  the reason in the status line; reconnect retries audio first.
  Both transports (system Ethernet socket, USB NCM direct)
  share the demux/decode path.
- Video path unchanged; no HUD, single viewer. Sound needs a
  Lite+ microphone; the Lite has none.

File: `cx10-usb-stream-android-v3.apk` 33,195 bytes SHA-256
`4b8cad55c9c3081b2827371e416651bb9a7d113f3b4e03c8ce249594939e996c`
(debug-signed, installs over v2; source only in the public
repo, no APK attached).

Verification (host): `TsAudioTest` all PASS (TS reassembly
across chunks, adaptation stuffing, garbage resync, ADTS CRC
header, partial-frame hold, csd-0 0x1588); a real ffmpeg-made
HEVC + AAC 8 kHz mono TS (2 s) demuxes to 60 AUs (2 keyframes)
and 17 audio frames through the same code; existing AnnexB /
NcmTcp host tests PASS; APK signature and badging verified.
Not hardware-confirmed.

Test: install v3 over v2 on the Pad 5; goggles r84/r83, air
unit linked with picture (Lite+ microphone), USB stream ON,
other players closed (single viewer); USB-C direct, allow the
USB permission, volume up, speak/tap at the air unit. Expect
the status line to show live video plus "8000Hz 1ch" with the
audio frame count rising and audible sound; check latency/sync,
simultaneous recording and replug. On old firmware it should
fall back to silent video and say r83+ is needed.
