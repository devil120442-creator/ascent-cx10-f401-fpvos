# Android v11：v10 順約 2 秒後越來越卡、斷線重連重複（候選，未實機確認）

實機回報：Pad 5 v10 剛進入時順暢約 2 秒，然後越來越卡，
再來就斷線重連、重複循環。

## 原因研判（未證實）

v10 的 120 ms 餵幀等待把「丟幀」換成了「佇列累積」：
解碼/渲染回收跟不上完整 120 fps AU 速率時，接收佇列
（1.5 MB ≈ 2 秒串流）逐漸填滿——畫面延遲越來越大——
溢位後等 keyframe（GOP 長）再重連，循環重演。回收慢的
具體嫌疑：render 上限 16 ms = 62.5 fps 餵進 60 Hz 面板，
SurfaceView buffer queue 緩慢填滿後堵住 codec 輸出；
餵幀等待以 10 ms 切片 drain 輸出，輸出 buffer 回收被
延遲超過一個 120 fps 幀週期；音訊餵幀在同一解碼執行緒
最多阻塞 4 ms。

## 解法 v11（versionCode 11，覆蓋安裝 v10）

- Render 上限 16 ms → 18 ms，低於面板 60 Hz，buffer
  queue 不再緩慢填滿；中間幀照舊 release 不 render。
- 餵幀等待切片 10 ms → 1 ms，等待期間即時回收輸出
  buffer；音訊 dequeue 等待 4 ms → 1 ms（丟幀不阻塞
  影像餵入）。
- Temporal layer 卸載：佇列積壓 >192 KB 時捨棄
  temporal_id>=2 的 AU，>512 KB 時捨棄 tid>=1；base
  layer 參考鏈不受影響（picture 只能參考 tid<=自己）。
  若天空端編碼全部標 tid 0，此路徑不觸發，狀態列
  「捨層」計數會顯示 0，可判讀。
- 佇列溢位改立即重連取新 keyframe，不再凍結等長 GOP。
- 狀態列新增佇列峰值、捨層計數、餵入等待峰值，
  下次回報可分辨解碼吞吐與 surface 堵住。

## 檔案

- `cx10-usb-stream-android-v11.apk` 37,291 bytes，SHA-256
  `1f631b1f41792e0724dec2cd83707ea7dab56005983095bb08f60cfd5e86b667`
  （debug 簽名）

## 測試步驟（單一 viewer）

1. APK 傳 Pad 5 覆蓋安裝 v11（不必刪 v10）。
2. 眼鏡維持目前版本（聲音需 r83+）、天空端連線有畫面
   （Lite+ 有麥克風）、SYSTEM > USB 直播 ON（預設 OFF）。
3. 關 PC/iPhone 播放器，USB-C 直連 Pad 5，開 app 允許
   USB 權限，看至少 2 分鐘，再開錄影看 2 分鐘；拔線
   等 5 秒重插看自動恢復。
4. 預期「直播中」持續、session 不爬升、佇列低 KB、
   溢位 0；截圖狀態列（佇列/峰值/捨層/等待峰值/
   溢位/session）回報。仍循環重連時，再切 864p60
   （r88 選單）對照：60 fps 若穩定，問題在 120 fps
   解碼/回收速率；異常退 v8（偶爾卡但可播）。

驗證（host）：AnnexB（含新增 temporal id 0,2,1,0）/
NcmTcp/TsAudio 全 PASS，APK 簽名+badging v11 通過。
未實機：Pad 5 連續出畫、錄影同時直播、重插、長穩。

---

# Android v11: v10 smooth ~2 s, then laggier, disconnect/reconnect loop (candidate, not hardware-confirmed)

Hardware report: Pad 5 v10 is smooth for about 2 s after
entering, then progressively laggier, then disconnects and
reconnects, repeating.

## Cause assessment (unproven)

v10's 120 ms feed wait turned drops into queue growth: when
decode/render recycling cannot sustain the full 120 fps AU
rate, the receive queue (1.5 MB, about 2 s of stream) fills
-- latency grows -- then overflow waits out a long GOP and
reconnects, repeating. Suspects for slow recycling: the
16 ms render cap is 62.5 fps into a 60 Hz panel, so the
SurfaceView buffer queue slowly fills and stalls codec
output; feed waiting drained output in 10 ms slices,
delaying output-buffer recycling past a frame period; audio
feeding blocked the shared decoder thread up to 4 ms.

## Fix v11 (versionCode 11, installs over v10)

- Render cap 16 ms to 18 ms, under the 60 Hz panel rate;
  intermediate frames still released unrendered.
- Feed-wait slices 10 ms to 1 ms so output buffers recycle
  promptly while waiting; audio dequeue wait 4 ms to 1 ms
  (drop the AAC frame instead of blocking video feeding).
- Temporal-layer shedding: drop tid>=2 AUs when the queue
  exceeds 192 KB, tid>=1 above 512 KB; the base-layer
  reference chain is unaffected. If the encoder marks
  everything tid 0 this never fires and the shed counter
  in the status line shows 0.
- Queue overflow reconnects immediately for a fresh
  keyframe instead of freezing through a long GOP.
- Status line adds queue peak, shed count and max feed
  wait to separate decoder throughput from surface stall.

## File

- `cx10-usb-stream-android-v11.apk`, SHA-256
  `1f631b1f41792e0724dec2cd83707ea7dab56005983095bb08f60cfd5e86b667`

## Test steps (single viewer)

1. Install v11 over v10 on the Pad 5.
2. Goggles as-is (sound needs r83+), air unit linked
   (Lite+ microphone), SYSTEM > USB stream ON (default OFF).
3. Close PC/iPhone players, USB-C direct to Pad 5, allow
   USB permission, watch 2 min, then record and watch
   2 min; unplug 5 s and replug for auto-recovery.
4. Expect continuous streaming, session not climbing,
   queue low KB, overflow 0; screenshot the status line
   (queue/peak/shed/wait-peak/overflow/session). If it
   still loops, compare 864p60 (r88 menu): stable at
   60 fps points at the 120 fps decode/recycle rate.
   Fall back v8 on any issue.

Verification (host): AnnexB (incl. new temporal-id
0,2,1,0), NcmTcp and TsAudio all pass; APK signature +
badging v11 pass. Not hardware-verified: continuous
picture, simultaneous recording, replug, long-run.
