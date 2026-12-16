# Android 直播 app v7：修 v6 影像正常但音訊沒進來（Pad 5）

2026-12-17 00:15 使用者實機回報：Pad 5 v6「影像正常
但音訊沒進來」（未附狀態列截圖）。v3 曾實機聲音正常
（畫面卡首幀），v4–v6 音訊解碼路徑本身未改。

## 原因（研判，未實機證實）

三個候選，v6 狀態列分不出來：

1. **session 重連頻繁重啟音訊**：v4 起影像丟幀等不到
   keyframe 1.5 秒就自動重連，v6 首幀 watchdog 也會
   重連；每次 session 結束都 `releaseAudioCodec()`，
   AAC 解碼器與 AudioTrack 反覆重建，畫面靠新 keyframe
   看起來正常，聲音卻一直被重置、進不來。
2. **`/stream.ts` 404 fallback 黏住**：一旦某次連線
   吃到 404（舊韌體或暫時異常），app 就固定改連無聲
   `/stream.h265`，自動重連永遠不重試聲音路徑，只有
   手按「重新連線」才重試。
3. **眼鏡未送音訊封包**：viewer 在天空端連線前先連上
   時，cmd43 麥克風請求可能沒被觸發；或 Lite 無
   麥克風。v6 只顯示「等音訊幀」，分不出封包沒來、
   ADTS 沒解出、還是 PCM 沒輸出。

## 解法 v7（versionCode 7，覆蓋安裝 v6）

- AAC 解碼器 + AudioTrack 跨 session 保留，session
  結束只 flush 舊 PCM 重同步，不再反覆重建；只在
  app 結束或格式改變時釋放。
- 404 fallback 30 秒後自動重試 `/stream.ts`，不再
  黏在無聲路徑。
- TS session 影像已出但 8 秒零音訊封包：自動重連
  最多 2 次重觸發 cmd43；之後停在連線狀態明示，
  Lite 無麥克風不會無限重連。
- 狀態列分段判讀：眼鏡未送音訊封包／有封包無
  ADTS 幀／AAC 已餵無 PCM／PCM KB 持續增加，
  並顯示音訊封包數。
- `feedAudio` 改先 drain 輸出、短等 4ms 再丟幀
  （比照影像路徑）；AudioTrack 初始化/寫入錯誤
  明示在狀態列。

## 檔案

- `cx10-usb-stream-android-v7.apk`（37,291 bytes，
  SHA-256 `2123b4f7411210081990a8d41f30e010c93c51983fb41c4d12052e1e5e22c284`，
  debug 簽名，公開庫未附 APK，比照慣例）

## 驗證

- Host：AnnexB / NcmTcp / TsAudio 測試全 PASS
  （build 先跑測試才打包），APK 簽名驗證與
  badging（versionCode 7）通過。
- 未實機確認：Pad 5 是否恢復聲音、影音同步、
  重連/重插、長穩。若仍無聲，截圖狀態列（聲音
  判讀句、音訊封包/幀/丟棄、session）回報，即可
  分辨卡在哪一段；異常退 v2（無聲但畫面正常）。

## 測試步驟

1. APK 傳 Pad 5 覆蓋安裝 v7（不必刪 v6）。
2. 眼鏡 r85/r84/r83、天空端連線有畫面（Lite+ 有
   麥克風，Lite 沒聲正常）、SYSTEM > USB 直播 ON
   （預設 OFF）。
3. 關 PC/iPhone 播放器（單一 viewer）。
4. USB-C 資料線直連 Pad 5，開 app 允許 USB 權限，
   音量開大，對天空端說話/敲擊，看至少 1 分鐘；
   再拔線等 5 秒重插，預期自動恢復。
5. 預期「直播中」+ 聲音正常，狀態列 PCM KB 持續
   增加；仍無聲截圖狀態列回報。

---

# Android viewer v7: fix v6 picture OK but no audio (Pad 5)

User report 2026-12-17 00:15: Pad 5 on v6, "picture is
normal but audio does not come in" (no status screenshot).
v3 had working audio on hardware (picture froze on the
first frame); the audio decode path itself did not change
in v4-v6.

## Cause (assessed, not hardware-proven)

Three candidates v6 could not tell apart:

1. **Session reconnects keep restarting audio**: since v4
   a dropped AU with no keyframe for 1.5 s reconnects,
   and v6's first-frame watchdog reconnects too; every
   session end called `releaseAudioCodec()`, rebuilding
   the AAC decoder and AudioTrack, so the picture looked
   normal on fresh keyframes while audio never got going.
2. **Sticky `/stream.ts` 404 fallback**: one 404 (old
   firmware or transient) pinned the app to the silent
   `/stream.h265`; automatic reconnects never retried the
   audio path, only the manual Reconnect button did.
3. **Goggles send no audio packets**: a viewer connecting
   before the air unit links may not trigger the cmd43
   microphone request; or a Lite has no microphone. v6
   only showed "waiting for audio frames", not which
   stage stalled.

## Fix v7 (versionCode 7, installs over v6)

- AAC decoder + AudioTrack survive sessions; session end
  only flushes stale PCM. Released on app exit or format
  change only.
- The 404 fallback retries `/stream.ts` after 30 s.
- A TS session with picture but zero audio packets for
  8 s reconnects at most twice to retrigger cmd43, then
  stays connected and says so (Lite will not loop).
- Status line names the stalled audio stage: no audio
  packets / packets but no ADTS frame / AAC fed but no
  PCM / PCM KB growing, plus the audio packet count.
- `feedAudio` drains output first and waits 4 ms before
  dropping (like video); AudioTrack init/write errors
  are shown.

## Files

- `cx10-usb-stream-android-v7.apk` (37,291 bytes,
  SHA-256 `2123b4f7411210081990a8d41f30e010c93c51983fb41c4d12052e1e5e22c284`,
  debug-signed, APK not attached to the public repo)

## Verification

- Host: AnnexB / NcmTcp / TsAudio tests all PASS (build
  runs tests before packaging); APK signature and
  badging (versionCode 7) verified.
- Not hardware-confirmed: Pad 5 audio restored, A/V
  sync, reconnect/replug, long-run. If still silent,
  screenshot the status line (audio verdict, packet/
  frame/drop counts, session) to name the stalled
  stage; fall back to v2 (silent, picture OK).

## Test steps

1. Copy the APK to the Pad 5, install over v6.
2. Goggles r85/r84/r83, air unit linked with picture
   (Lite+ has the microphone; Lite silence is normal),
   SYSTEM > USB stream ON (default OFF).
3. Close PC/iPhone players (single viewer).
4. USB-C data cable to the Pad 5, open the app, allow
   USB permission, volume up, speak/tap at the air unit,
   watch at least 1 minute; unplug 5 s and replug,
   expect automatic recovery.
5. Expect "live" + sound, PCM KB growing in the status
   line; if still silent, screenshot the status line.
