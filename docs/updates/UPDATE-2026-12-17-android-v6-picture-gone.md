# Android 直播 app v6：修 v5 畫面不見（Pad 5）

2026-12-17 00:10 使用者實機回報：Pad 5 覆蓋安裝 v5 後
「畫面不見了」（未附狀態列截圖，聲音/狀態未知）。

## 原因（研判，未實機證實）

v5 相對 v4 的畫面相關變更只有一項：每個 session 開始用
`SurfaceHolder.lockCanvas()` 把 SurfaceView 清成黑色，遮掉
上一 session 的破圖殘幀。但該 SurfaceView 是 MediaCodec 的
producer surface，用軟體 canvas 鎖定繪圖在部分裝置上會
干擾/斷開解碼器輸出，結果就是黑畫面。v4 至少還顯示
解碼器殘幀，證明 surface 本身能出圖；v5 清完後新幀
出不來，與現象吻合。Dot 交接亦提醒清畫面例外被忽略、
不保證每台成功。TCP port 輪替/challenge ACK 修正與畫面
路徑無關，保留。

另外 v5 黑畫面時狀態列沒有首幀判讀，無法分辨卡在
無資料、無 AU 還是解碼器無輸出，違反「失敗要明示」
原則，一併補上。

## 解法 v6（versionCode 6，覆蓋安裝 v5）

- 完全不碰 producer surface：改用 SurfaceView 上方的
  黑色 overlay View 遮殘幀，session 首個顯示幀到達即
  隱藏。
- 首幀 watchdog：HTTP 連上後 5 秒仍無顯示幀，依
  「無串流資料／有資料無 AU／有 AU 解碼器無輸出」
  三種判讀明示並自動重連（重建解碼器），不再無聲
  黑畫面。
- 狀態列加 session 次數與上次錯誤，截圖即可分辨。
- v5 的 port 輪替、challenge ACK RST、NTB offset
  修正保留不變。

## 檔案

- `cx10-usb-stream-android-v6.apk`（37,291 bytes，SHA-256
  `6eb79c1419d227f8b9b98b859503ee545a1c1650e9640dad4788501679ac9350`，
  debug 簽名，公開庫未附 APK，比照慣例）

## 驗證

- Host：AnnexB / NcmTcp / TsAudio 測試全 PASS，APK
  簽名驗證與 badging（versionCode 6）通過。
- 未實機確認：Pad 5 是否恢復出畫有聲、watchdog 判讀、
  重連/重插、長穩。若仍黑畫面，截圖狀態列（含
  session、AU/顯示 fps、丟棄、上次錯誤）回報，即可
  分辨卡在哪一段；異常退 v2（無聲但畫面正常）。

## 測試步驟

1. APK 傳 Pad 5 覆蓋安裝 v6（不必刪 v5）。
2. 眼鏡 r85/r84/r83、天空端連線有畫面（Lite+ 有麥克風）、
   SYSTEM > USB 直播 ON（預設 OFF）。
3. 關 PC/iPhone 播放器（單一 viewer）。
4. USB-C 資料線直連 Pad 5，開 app 允許 USB 權限，
   看至少 1 分鐘；再拔線等 5 秒重插，預期自動恢復。
5. 預期「直播中」+ 顯示 fps 持續 + 聲音正常；仍黑
   截圖狀態列回報。

---

# Android viewer v6: fix v5 lost picture (Pad 5)

User report 2026-12-17 00:10: after installing v5 over v4
on the Pad 5, "the picture is gone" (no status screenshot).

## Cause (assessed, not hardware-proven)

The only picture-path change in v5 was clearing the
SurfaceView to black with `SurfaceHolder.lockCanvas()` at
each session start, to mask the previous session's mosaic
frame. That SurfaceView is the MediaCodec producer surface;
locking it for software-canvas drawing can disturb or
disconnect codec output on some devices, yielding a black
screen. v4 at least showed the decoder's stale frame,
proving the surface could display; v5 clearing it and then
no new frame appearing fits. The TCP port rotation /
challenge-ACK fixes are unrelated to the picture path and
are kept. v5 also gave no first-frame diagnosis on a black
screen, so the stalled stage was invisible.

## Fix v6 (versionCode 6, installs over v5)

- Never touch the producer surface: mask stale frames with
  a black overlay View above the SurfaceView, hidden when
  the session's first rendered frame arrives.
- First-frame watchdog: 5 s after HTTP connect with no
  rendered frame, name the blocker (no stream data / data
  but no AU / AU fed but decoder produced nothing) and
  reconnect, instead of a silent black screen.
- Status line adds session count and last error.
- v5 port rotation, challenge-ACK RST and NTB offset fix
  unchanged.

## Verification

Host AnnexB / NcmTcp / TsAudio tests pass, APK signature
and badging (versionCode 6) verified. Not yet
hardware-confirmed. Test: install v6 over v5, goggles
r85/r84/r83 with USB live ON, single viewer, USB-C direct
to the Pad 5, allow USB permission, watch at least a
minute, then unplug/replug; screenshot the status line
(session, AU/rendered fps, dropped, last error) if still
black. Fallback is v2 (video, no audio).
