# Android v9 + lou-base r87：偶爾卡、錄影更嚴重（候選，未實機確認）

實機回報：Pad 5 v8 已可播，但偶爾卡一下，開啟錄影更嚴重。

## 原因研判（兩邊）

1. 眼鏡端：live sink 在 radio picture pool 剩餘 <8 時直接丟幀
   並 resync 等下一個 keyframe。錄影 DVR 會持有 pool buffer，
   一開錄影 pool 壓力上升，直播被丟幀等 keyframe（GOP 長），
   Pad 畫面凍結/卡頓。DVR sink 本來就是 pool 低時把畫面
   複製出來，live sink 沒做。
2. App 端：v8 在接收執行緒上解封裝+餵解碼器，feedCodec
   每幀最多等 8 ms（120 fps），解碼器一忙就卡住 USB 讀取與
   TCP ACK（ACK 在 onPayload 之後才送），眼鏡端送出變成
   burst、ring 滿再丟幀等 keyframe。錄影時眼鏡負載高、
   burst 更大，卡頓更明顯。

## 解法

- r87（r86 基底，kernel/DTB/MAC/watchdog 不變，只換
  runtime）：pool 低時 live sink 複製畫面出來（在途上限
  2 MB，超過才丟幀 resync），與 DVR sink 同做法；log
  `usb-stream: pool low - picture copied out`。每圈音訊
  drain 由兩次改一次。
- Android v9（versionCode 9，覆蓋安裝 v8）：接收/解碼
  分離——接收執行緒只把 chunk 放進 3 MB 佇列，解碼執行緒
  做 demux/餵幀/drain；佇列溢位丟 chunk 並 resync 等
  keyframe（不重連），狀態列新增「佇列 KB / 溢位」判讀。
  TCP ACK 改每 MSS 即送、延遲 ACK 40→10 ms。接收與解碼
  執行緒提高優先級。

## 檔案

- `cx10-usb-stream-android-v9.apk` 37,291 bytes，SHA-256
  `d90e7d5c651dd8fd755c61e5dd014e3f3f665cae64eebaa72861687632a6c51d`
  （debug 簽名）
- `cx10-install-lou-base-r87.exe` SHA-256
  `3c8e65002ffee9473f3d88c3ef552302c0d83e09174a891aecd36bdbfc285e65`
- `cx10-install-lou-base-r87-en.exe`（English version）SHA-256
  `43449bdfe92f827239d4c942e0048f37dab2073306be0f0239b9ad91f88b88ab`
- `.fwu` 21,246,056 bytes，SHA-256
  `8679a6c7cf22ba38cabd4ea45ffd379c16b893b15c1d90827b304cdd2965188d`
  （分區餘裕 511,896）；runtime SHA-256
  `09ab8b2e96d333553a4f0b044006c39f27f6d1a8e3a87dae76d040ee39172f22`

## 測試步驟（依序分開測，單一 viewer）

1. 先只換 app：Pad 5 覆蓋安裝 v9，眼鏡維持 r86/r85，
   天空端連線有畫面、SYSTEM > USB 直播 ON（預設 OFF）、
   關其他播放器，USB-C 直連看 2 分鐘，再開錄影看 2 分鐘。
   預期卡頓減少；狀態列佇列應維持低 KB、溢位 0。
2. 再刷 r87（雙擊安裝器，先接 PC 確認 USB 網路正常），
   重複 Pad 5 不錄影/錄影各 2 分鐘，預期錄影不再加重
   卡頓、聲音正常、session 不爬升。
3. 仍卡：截圖狀態列（佇列/溢位/丟棄/session）回報；
   異常退 v8 / r86 / r67。

驗證（host）：AnnexB/NcmTcp/TsAudio 全 PASS，APK 簽名+
badging v9 通過；runtime aarch64 建置成功且含新 log 字串，
打包斷言 r86 基底雜湊/watchdog/CRC/分區上限通過，安裝器
go vet/test 中英 PASS。未實機：Pad 5 卡頓改善、錄影同時
直播、長穩、影音同步。

---

# Android v9 + lou-base r87: occasional stutter, worse while recording (candidate, not hardware-confirmed)

Hardware report: Pad 5 v8 plays, but stutters occasionally and
more while recording.

## Cause assessment (both sides)

1. Goggles: the live sink dropped pictures and resynced to the
   next keyframe whenever the radio picture pool had <8 free.
   DVR recording holds pool buffers, so starting recording
   raised pool pressure and the live viewer froze until a
   keyframe (long GOP). The DVR sink already copies pictures
   out on a low pool; the live sink did not.
2. App: v8 demuxed and fed the decoder on the receive thread;
   feedCodec waits up to 8 ms per AU at 120 fps, so a busy
   decoder stalled USB reads and TCP ACKs (sent after
   onPayload), making the goggles send in bursts and drop to a
   keyframe. Recording raises goggles load and burst size.

## Fix

- r87 (r86 base, kernel/DTB/MAC/watchdog unchanged, runtime
  only): copy the picture out on a low pool (2 MB in-flight
  budget, drop/resync only beyond it), as the DVR sink does;
  log `usb-stream: pool low - picture copied out`. Audio drain
  once per loop instead of twice.
- Android v9 (versionCode 9, installs over v8): receive/decode
  split — the receive thread only enqueues chunks (3 MB), a
  decoder thread demuxes/feeds/drains; overflow drops a chunk
  and resyncs to a keyframe without reconnecting, with queue
  KB / overflow counts in the status line. TCP ACK per MSS,
  delayed ACK 40→10 ms; receive/decoder thread priority raised.

## Files

- `cx10-usb-stream-android-v9.apk`, SHA-256
  `d90e7d5c651dd8fd755c61e5dd014e3f3f665cae64eebaa72861687632a6c51d`
- `cx10-install-lou-base-r87.exe`, SHA-256
  `3c8e65002ffee9473f3d88c3ef552302c0d83e09174a891aecd36bdbfc285e65`
- `cx10-install-lou-base-r87-en.exe` (English version), SHA-256
  `43449bdfe92f827239d4c942e0048f37dab2073306be0f0239b9ad91f88b88ab`
- `.fwu` 21,246,056 bytes, SHA-256
  `8679a6c7cf22ba38cabd4ea45ffd379c16b893b15c1d90827b304cdd2965188d`

## Test steps (in order, single viewer)

1. App first: install v9 over v8 on the Pad 5, goggles stay
   r86/r85, air unit linked, SYSTEM > USB stream ON (default
   OFF), close other players, watch 2 min, then record and
   watch 2 min. Expect less stutter; queue stays low KB,
   overflow 0.
2. Then flash r87 (double-click installer, check USB network
   on PC first) and repeat Pad 5 without/with recording,
   2 min each. Expect recording to stop worsening stutter,
   sound normal, session not climbing.
3. Still stuttering: screenshot the status line (queue /
   overflow / dropped / session); fall back v8 / r86 / r67.

Verification (host): AnnexB/NcmTcp/TsAudio all pass, APK
signature + badging v9 pass; runtime aarch64 build contains the
new log string, packaging asserts (r86 base hash, watchdog, CRC,
partition limit) pass, installer go vet/test zh/en pass. Not
hardware-verified: Pad 5 stutter improvement, simultaneous
recording, long-run, AV sync.
