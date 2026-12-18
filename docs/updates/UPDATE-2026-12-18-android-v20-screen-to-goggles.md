# Android v20：Pad 5 螢幕串流到眼鏡（2026-12-18）

使用者 2026-12-18 19:48 台北核准製作。候選版，未實機
確認。已先讀 Dot 狀態（Dot 核對 #49/#50，無螢幕串流
指引）。眼鏡韌體不用更新（r117 即可）。

## 改了什麼、為什麼改

控制列新增「螢幕→眼鏡」：MediaProjection 授權擷取
Pad 5 螢幕，GL letterbox 保持比例（16:10 薄黑邊、直式
側黑邊、不拉伸，旋轉自動 resize 虛擬顯示），MediaCodec
硬編 H.265 1280x720@30、8 Mbps、1 秒 GOP、低延遲模式
——與 PC 工具（cx10-pc-screen）同形狀，PC 工具是格式
依據：Annex-B 直推 TCP 192.168.3.1:8081、無聲音。眼鏡
接收器不挑來源，所以韌體零改動。

1. **HevcSendPrep**：Android 編碼器不保證每個 keyframe
   in-band 帶 VPS/SPS/PPS；本版移除 keyframe 內既有
   VPS/SPS/PPS/AUD 並統一前置 csd-0 參數集，每個
   keyframe 自包含，眼鏡中途切入也能解。
2. **TcpClient 送出路徑**：原本只有接收（HTTP request）。
   新增送出佇列（seq 在送出時才分配，積壓時丟棄未送
   P 幀不斷流）、peer window 與 wscale 解析、unacked
   保留與 500ms RTO 重傳。USB 迴圈 5ms tick 推佇列，
   界定新增延遲。積壓 >1.2MB 丟非 keyframe 並在排空後
   請求新 keyframe，不累積秒級延遲。
3. **UsbNcmLink**：螢幕模式自己的 NCM 連線（8081），
   不動已確認的觀眾 session 程式碼。系統乙太網路存在時
   改走 socket 同 port。
4. **互斥與狀態**：螢幕模式啟動先停觀眾 worker 與錄影
   （一條 USB 一個方向）；停止/拔線/授權撤銷自動回觀眾
   模式。前景服務（mediaProjection 型）+ 通知常駐，
   狀態列顯示連線/編碼器/幀數/已送/積壓/丟棄/錯誤
   原因，不無聲失敗。靜態畫面每 500ms 重複幀，避免
   眼鏡 10 秒閒置逾時跳回 FPV。

## 限制

無聲音（眼鏡接收器只收影像，聲音留平板喇叭）；DRM
內容（Netflix 等）擷取為黑畫面是 Android 系統限制；
直式 App 側黑邊；串流取代 FPV 畫面，飛行中勿切換；
平板同時擷取+編碼+USB 耗電發熱增加，眼鏡負荷不變。

## 檔案與驗證

- APK `cx10-usb-stream-android-v20.apk`，320,191 bytes，
  versionCode 20，SHA-256
  `fbd6ef2b4199567f4b6893c4f4af3c5dfb67c55cddd6f67a69e8c8a67c7a4eef`。
  Android 檔直接交付，不放 DUMP、不進公開 repo。
- Host 測試全過：既有全套（AnnexB/NCM/TS/HUD/警報/
  ScreenRecordClock 30 項等）+ 新增 ScreenSendTest
  （csd 前置去重、非 keyframe 不動、window 節流、ACK
  修剪積壓、dropQueued、RTO 重傳）。APK 簽名與
  badging versionCode 20 驗證。建置基底是公開 repo 的
  v19 原始碼（含警報/原生錄影），非舊 mobile 副本。
- 未實機：Pad 5 HEVC 編碼器實際輸出格式、GL letterbox
  方向/旋轉、延遲、長時間穩定、授權流程、停止回觀眾。

## 測試步驟

1. Pad 5 覆蓋安裝 v20；眼鏡 r117、USB-C 直連，先確認
   觀眾模式同 v19（影音/HUD/錄影/警報）。
2. 眼鏡 SYSTEM > PC 螢幕 ON（注意互鎖：USB 直播/相簿
   開著會把它關掉，順序是最後開 PC 螢幕）。
3. Pad 點膠囊開控制列 →「螢幕→眼鏡」→ 允許擷取授權。
   狀態應依序顯示連線、編碼格式就緒、推流中幀數；
   眼鏡應出現平板畫面（薄黑邊）。切到其他 App/影片
   確認跟隨；旋轉平板確認直式側黑邊不拉伸。
4. 量延遲：平板開碼錶，眼鏡與平板同框拍照比對。
   靜置 30 秒畫面不應跳回 FPV。
5. 按「■ 停止串流」應回觀眾模式；眼鏡改開 USB 直播
   應恢復 FPV 觀眾畫面。拔線測試應顯示原因並回觀眾。
6. 異常退 v19，截圖狀態列全文回報（連線階段、編碼器
   名稱、積壓/丟棄數字），並說明眼鏡畫面是黑屏/花屏/
   停在 FPV 哪一種。

---

# Android v20: Pad 5 screen streaming to the goggles (2026-12-18) [English]

Approved by the user 2026-12-18 19:48 Taipei. Candidate,
not hardware-confirmed. DOT-STATUS read first (Dot reviewed
#49/#50, no screen-stream guidance). No goggles firmware
change (r117 as-is).

## What changed and why

New control-bar button "螢幕→眼鏡" (screen to goggles):
MediaProjection capture, GL letterbox preserving aspect
(thin bars for 16:10, side bars for portrait, no stretch,
virtual display resizes on rotation), MediaCodec HEVC
1280x720@30, 8 Mbps, 1 s GOP, low-latency -- the same shape
the PC tool sends (Annex-B over TCP to 192.168.3.1:8081, no
audio), which is the format reference. The goggles receiver
does not care whether a PC or a tablet produced the stream,
so firmware is untouched.

1. **HevcSendPrep**: Android encoders do not guarantee
   in-band VPS/SPS/PPS on every keyframe; keyframes have
   existing VPS/SPS/PPS/AUD stripped and csd-0 prepended
   exactly once, so every keyframe is self-contained.
2. **TcpClient send path**: previously receive-only. Adds a
   send queue (sequence numbers assigned at send time, so
   dropping queued P-frames under backpressure never breaks
   the byte stream), peer-window and wscale parsing, unacked
   retention with 500 ms RTO retransmit. The USB loop ticks
   every 5 ms to pump the queue, bounding added latency.
   Backlog over ~1.2 MB drops non-keyframes and requests a
   fresh keyframe after draining instead of accumulating
   seconds of delay.
3. **UsbNcmLink**: screen mode's own NCM connection to
   port 8081, leaving the user-confirmed viewer session
   code untouched. A system Ethernet network, when present,
   is used via a plain socket to the same port.
4. **Exclusion and status**: starting screen mode stops the
   viewer worker and recording (one USB link, one
   direction); stop/unplug/consent-revoke returns to viewer
   mode. A mediaProjection foreground service with a
   persistent notification runs while capturing; the status
   line shows connection, encoder, frames, bytes, backlog,
   drops and error reasons -- no silent failure. Static
   screens repeat a frame every 500 ms so the goggles' 10 s
   idle timeout never bounces back to FPV.

## Limits

No audio (the receiver takes video only; sound stays on the
tablet speaker); DRM content captures black by Android
design; portrait apps get side bars; the stream replaces
the FPV picture, do not switch mid-flight; tablet power/
heat rises, goggles load unchanged.

## Files and verification

- APK `cx10-usb-stream-android-v20.apk`, 320,191 bytes,
  versionCode 20, SHA-256
  `fbd6ef2b4199567f4b6893c4f4af3c5dfb67c55cddd6f67a69e8c8a67c7a4eef`.
  Delivered directly, not in DUMP, not in the public repo.
- Host tests all pass: the existing suite plus new
  ScreenSendTest (csd prepend/dedup, non-keyframe
  passthrough, window throttling, ACK backlog trim,
  dropQueued, RTO retransmit). APK signature and badging
  (versionCode 20) verified. Built on the public repo's v19
  source (alarms/native recording included), not the stale
  mobile copy.
- Not hardware-confirmed: Pad 5 HEVC encoder output shape,
  GL letterbox orientation/rotation, latency, long-run
  stability, consent flow, return to viewer.

## Test steps

1. Install v20 over v19; goggles r117, USB-C direct;
   confirm viewer mode matches v19 first.
2. Goggles SYSTEM > PC screen ON last (the interlock turns
   it off if USB live/gallery opens after it).
3. Tap the pill, tap screen-to-goggles, allow capture
   consent. Status should show connecting, encoder format
   ready, then streaming frames; the goggles should show
   the tablet screen with thin bars. Switch apps/video;
   rotate for portrait side bars without stretch.
4. Measure latency with a stopwatch photographed in both
   screens. Idle 30 s must not bounce back to FPV.
5. Stop returns to viewer mode; turn USB live back on for
   the FPV picture. Unplug should state the reason and
   return to viewer mode.
6. On trouble fall back to v19 and report the full status
   line plus whether the goggles showed black, garbled, or
   stayed on FPV.
