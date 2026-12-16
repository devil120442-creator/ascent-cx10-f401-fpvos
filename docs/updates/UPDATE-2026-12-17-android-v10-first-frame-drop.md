# Android v10：v9 聲音正常、影像第一幀後丟幀（候選，未實機確認）

實機回報：Pad 5 v9 聲音正常，影像進第一幀後就丟幀。

## 原因研判

v9 把接收/解碼分離到佇列，但 `feedCodec` 仍只等 8 ms
input buffer。v8 在接收執行緒解碼，AU 由 USB 到達節奏
自然間隔；v9 佇列改成成串交付，解碼器一忙就丟掉一個
AU，後續相依幀全部等 keyframe（GOP 長），畫面停在
第一幀、聲音照常（AAC 幀小、丟幀/flush 即可恢復）。
分離執行緒的用意正是讓解碼執行緒可以等、接收佇列
吸收成串資料，8 ms 等待把這個好處抵銷了。

## 解法 v10（versionCode 10，覆蓋安裝 v9）

- 餵幀等待 8 ms → 120 ms（keyframe 200 ms），分段
  drain 輸出；解碼執行緒阻塞 pacing，接收佇列吸收。
- 佇列過期上限 3 MB → 1.5 MB，超過視為過期畫面，
  清佇列 resync 等 keyframe，不播舊畫面。
- 溢位時一併清 TS demuxer / ADTS parser 半包（Dot
  提醒），計數保留不誤觸麥克風 watchdog。
- 畫面停滯 watchdog：出過畫面後 4 秒無解碼幀輸出、
  但資料仍在流，自動重連取新 keyframe，不再凍結
  只剩聲音。狀態列新增「餵入」計數分辨卡段。

## 檔案

- `cx10-usb-stream-android-v10.apk` 37,291 bytes，SHA-256
  `3891a9a24f28a1ddfc7658f00b070f0281a6aea747ec1ea2683f4ab1a12add6f`
  （debug 簽名）

## 測試步驟（單一 viewer）

1. APK 傳 Pad 5 覆蓋安裝 v10（不必刪 v9）。
2. 眼鏡維持目前版本（聲音需 r83+）、天空端連線有畫面
   （Lite+ 有麥克風）、SYSTEM > USB 直播 ON（預設 OFF）。
3. 關 PC/iPhone 播放器，USB-C 直連 Pad 5，開 app 允許
   USB 權限，看至少 2 分鐘，再開錄影看 2 分鐘；拔線
   等 5 秒重插看自動恢復。
4. 預期「直播中」+ 餵入/顯示 fps 持續 + 聲音正常、
   session 不爬升、佇列低 KB、溢位 0。仍丟幀截圖
   狀態列（AU/餵入/顯示/丟棄/佇列/溢位/session）回報；
   異常退 v8（偶爾卡但可播）。

驗證（host）：AnnexB/NcmTcp/TsAudio 全 PASS（含新增
resetBuffers 計數保留測試），APK 簽名+badging v10 通過。
未實機：Pad 5 連續出畫、錄影同時直播、重插、長穩。

---

# Android v10: v9 sound normal, picture dropped after first frame (candidate, not hardware-confirmed)

Hardware report: Pad 5 v9 sound normal, picture drops
after the first frame.

## Cause assessment

v9 split receive/decode into a queue but `feedCodec` still
waited only 8 ms for an input buffer. v8 decoded on the
receive thread, paced by USB arrival; the v9 queue delivers
AUs in bursts, so a busy decoder dropped one AU and every
dependent frame after it waited for a keyframe (long GOP):
picture frozen on frame one, sound unaffected (small AAC
frames recover by drop/flush). Blocking on the decoder
thread while the receive queue absorbs bursts is exactly
what the split was for; the 8 ms wait cancelled it.

## Fix v10 (versionCode 10, installs over v9)

- Feed wait 8 ms to 120 ms (keyframe 200 ms), draining
  output between slices; decoder thread paces, queue absorbs.
- Stale-queue bound 3 MB to 1.5 MB; beyond it the queued
  picture is stale, clear and resync to a keyframe.
- Overflow also clears TS demuxer / ADTS parser partials
  (Dot note), counters kept so the microphone watchdog
  does not false-trigger.
- Frozen-picture watchdog: after picture is up, 4 s with
  no decoded frame out while data still flows reconnects
  for a fresh keyframe. Status line adds a fed counter.

## File

- `cx10-usb-stream-android-v10.apk`, SHA-256
  `3891a9a24f28a1ddfc7658f00b070f0281a6aea747ec1ea2683f4ab1a12add6f`

## Test steps (single viewer)

1. Install v10 over v9 on the Pad 5.
2. Goggles as-is (sound needs r83+), air unit linked
   (Lite+ microphone), SYSTEM > USB stream ON (default OFF).
3. Close PC/iPhone players, USB-C direct to Pad 5, allow
   USB permission, watch 2 min, then record and watch
   2 min; unplug 5 s and replug for auto-recovery.
4. Expect streaming + fed/rendered fps continuing + sound,
   session not climbing, queue low KB, overflow 0. Still
   dropping: screenshot the status line (AU/fed/rendered/
   dropped/queue/overflow/session); fall back v8.

Verification (host): AnnexB/NcmTcp/TsAudio all pass
(incl. new resetBuffers counter tests), APK signature +
badging v10 pass. Not hardware-verified: continuous
picture, simultaneous recording, replug, long-run.
