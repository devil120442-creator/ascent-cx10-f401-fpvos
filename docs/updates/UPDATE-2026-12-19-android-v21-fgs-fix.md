# Android v21 — MediaProjection foreground-service crash fix / 前台服務崩潰修復

## 中文
- 原因：v20 在 Pad 5 實機崩潰 `SecurityException: Media projections require a foreground service of type FOREGROUND_SERVICE_TYPE_MEDIA_PROJECTION`。manifest 權限與 `foregroundServiceType="mediaProjection"`、`startForeground(..., TYPE_MEDIA_PROJECTION)` 其實都有；錯在順序——v20 先呼叫 `getMediaProjection()` 才啟動前台服務，Android 要求 mediaProjection 前台服務必須已在運行（startForeground 完成）才能取得 projection。
- 解法：v21 先啟動 `ScreenStreamService`，等 `startForeground` 完成回呼後才 `getMediaProjection()`；失敗以狀態訊息呈現並停服務，不再崩潰。versionCode 21。
- 驗證：host 測試全過（AnnexB/NCM/TS/LoadShedder/HUD/RecordClock/HevcSps/HudAlarm/ScreenSend）；APK badging versionCode 21、權限含 FOREGROUND_SERVICE_MEDIA_PROJECTION、service foregroundServiceType=0x20 (mediaProjection)、apksigner verify 通過。APK 320,191 bytes，SHA-256 `6b270fd1ba7e9a78e68192597255849d612871a21f4023e49c3ceb916b57084a`，直接交付不進 DUMP、不進公開 repo。
- 步驟：裝 v21 → 觀戰正常 → 眼鏡 SYSTEM > PC 螢幕 ON（最後開）→ Pad「螢幕→眼鏡」允許擷取 → 測切換/旋轉/延遲/靜止30秒/停止回觀戰。
- 盲點：未實機確認；通知權限未授權時前台服務仍可運行但通知可能不顯示；若再崩潰截圖完整狀態傳回，fallback v19 觀戰。

## English
- Cause: v20 crashed on Pad 5 with `SecurityException: Media projections require a foreground service of type FOREGROUND_SERVICE_TYPE_MEDIA_PROJECTION`. The manifest permission, `foregroundServiceType="mediaProjection"`, and typed `startForeground` were present; the order was wrong — v20 called `getMediaProjection()` before starting the FGS. Android requires the mediaProjection FGS to already be running.
- Fix: v21 starts `ScreenStreamService` first and calls `getMediaProjection()` only after the `startForeground` completion callback; failures show a status message and stop the service instead of crashing. versionCode 21.
- Verified: host tests pass; APK badging versionCode 21, FOREGROUND_SERVICE_MEDIA_PROJECTION permission, service type 0x20, apksigner verify OK. 320,191 bytes, SHA-256 `6b270fd1ba7e9a78e68192597255849d612871a21f4023e49c3ceb916b57084a`. APK delivered directly, not in DUMP or the public repo.
- Steps: install v21, confirm spectator mode, enable goggles SYSTEM > PC Screen last, tap screen-to-goggles and allow capture, test switching/rotation/latency/static 30s/stop.
- Caveat: not yet hardware-confirmed; fallback is v19 spectator.
