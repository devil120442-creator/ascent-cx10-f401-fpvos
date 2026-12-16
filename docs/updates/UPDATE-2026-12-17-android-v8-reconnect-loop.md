# Android v8：r85 Pad 重連迴圈（候選，未實機確認）

## 影片判讀（r85，77 秒）

不是實體拔插不回來：Pad 畫面一直在，只是每隔幾秒黑一下。
狀態列證據：9 秒 session=18、12 秒 session=19、35 秒
session=25、58 秒 session=31，約 50 秒重連 13 次；狀態
「等 keyframe（已丟棄 50–116 幀）」、AU 約 75–115 fps、
顯示 1–2 fps、上次錯誤「影像丟幀後等不到 keyframe，自動
重連取新 keyframe」。黑畫面出現在約 11/15/34/38/57 秒，
每次約 1 秒後畫面回來。

## 原因研判

解碼器偶爾忙碌丟一幀後，app 等 keyframe；GOP 長，1.5 秒
上限一到就重連，每個 session 又蓋黑遮罩，變成黑閃迴圈。
120 fps 幀全 render 進 60 Hz SurfaceView 也會讓輸出佇列
背壓、解碼器停滯，丟幀更容易發生。r85 USB watchdog 與
此無關（裝置全程在線、串流持續進來）。

## 解法 v8（versionCode 8，覆蓋安裝 v7）

- Render 上限約 60 fps：中間解碼幀 release 不 render，
  參考鏈照常解碼，Surface 佇列不再背壓解碼器。
- 等自然 keyframe 上限 1.5 秒放寬到 4 秒才重連。
- 輸入 buffer 等待 4 ms 加到 8 ms，burst 到達少丟幀。
- 重連保留上一幀，不再每 session 蓋黑遮罩（首幀前才蓋）。

## 檔案

- `cx10-usb-stream-android-v8.apk` 37,291 bytes，SHA-256
  `18ddac6c72a574725c09a04d169e6fbb6beeba50124c8654c558fab8c76a3fa3`
  （debug 簽名）

## 測試步驟

1. APK 傳 Pad 5 覆蓋安裝 v8（不必刪 v7）。
2. 眼鏡 r86/r85、天空端連線有畫面（Lite+ 有麥克風）、
   SYSTEM > USB 直播 ON（預設 OFF）。
3. 關 PC/iPhone 播放器（單一 viewer）。
4. USB-C 資料線直連 Pad 5，開 app 允許 USB 權限，看至少
   2 分鐘；再拔線等 5 秒重插，預期自動恢復。
5. 預期 session 不再每幾秒增加、無黑閃、顯示約 60 fps、
   聲音正常；仍重連截圖狀態列（session、丟棄、顯示 fps）
   回報，異常退 v2（無聲但畫面正常）。

驗證：host AnnexB/NcmTcp/TsAudio 全 PASS，APK 簽名與
badging v8 通過。未實機：Pad 5 長穩、重插、影音同步。

---

# Android v8: r85 Pad reconnect loop (candidate, not hardware-confirmed)

## Video analysis (r85, 77 s)

Not a physical replug failure: the Pad picture stays up but
blacks out every few seconds. Status evidence: session=18 at
9 s, 19 at 12 s, 25 at 35 s, 31 at 58 s (~13 reconnects in
50 s), waiting-for-keyframe with 50-116 dropped AUs, AU
75-115 fps, rendered 1-2 fps, last error "dropped AU, no
keyframe, auto-reconnect". Black frames at ~11/15/34/38/57 s,
picture back ~1 s later each time.

## Cause assessment

One busy-decoder drop waits for a keyframe; the long GOP hits
the 1.5 s bound and reconnects, and each session re-blacks
the screen, making a black-flash loop. Rendering every
120 fps frame into a 60 Hz SurfaceView also backpressures the
output queue and stalls the decoder, causing more drops. The
r85 USB watchdog is unrelated (device stayed enumerated,
stream kept flowing).

## Fix v8 (versionCode 8, installs over v7)

- Render cap ~60 fps: intermediate decoded frames released
  unrendered; reference chain still decodes, surface queue
  no longer stalls the decoder.
- Natural-keyframe wait widened 1.5 s to 4 s before reconnect.
- Input-buffer wait 4 ms to 8 ms for burst arrivals.
- Last frame kept across reconnects; black overlay only
  before the first frame ever.

## Files

- `cx10-usb-stream-android-v8.apk` 37,291 bytes, SHA-256
  `18ddac6c72a574725c09a04d169e6fbb6beeba50124c8654c558fab8c76a3fa3`
  (debug-signed)

## Test steps

1. Copy the APK to the Pad 5, install over v7.
2. Goggles r86/r85, air unit linked with picture (Lite+ has
   the microphone), SYSTEM > USB stream ON (default OFF).
3. Close PC/iPhone players (single viewer).
4. USB-C data cable direct to the Pad 5, open the app, allow
   USB permission, watch at least 2 minutes; then unplug,
   wait 5 s, replug, expect auto-recovery.
5. Expect session to stop climbing, no black flashes,
   ~60 fps rendered, sound normal; screenshot the status line
   (session, dropped, rendered fps) if it still reconnects;
   fall back to v2 (silent but stable picture) on trouble.

Verification: host AnnexB/NcmTcp/TsAudio all pass, APK
signature and badging v8 pass. Not hardware-verified: Pad 5
long-run, replug, AV sync.
