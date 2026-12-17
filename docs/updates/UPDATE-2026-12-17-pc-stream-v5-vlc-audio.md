# PC 直播一鍵 v5：VLC 無聲修復候選（2026-12-17）

實機回報：r112 後 PC 直播延遲有改善，但依舊沒聲音；同一條
`/stream.ts` 在 Android v12 平板有聲（音頻略延遲可接受），證明
眼鏡有送 AAC、TS 音軌可解，問題在 PC/VLC 端。

原因判讀：眼鏡把每幀 128 ms AAC 的 PTS 標在幀起點
（arrival-128 ms），封包送出時音訊 PTS 永遠比 PCR 時鐘落後約
128 ms。v4 給 VLC 零快取（`--network-caching=0` 等），VLC 把
每幀音訊都當遲到丟棄，所以有畫面沒聲音。Android app 依 PTS
排程、不丟遲到幀，所以有聲。

改了什麼、為什麼改（只改 PC 工具，不動韌體，隔離變因）：

1. VLC 快取 0 → 300 ms（network/live/file）。為什麼：蓋過
   128 ms 音訊幀落後加抖動，VLC 才會播音訊；代價延遲多約
   0.3 秒，仍遠低於 r112 前的約 3 秒。
2. VLC 加 `--file-logging --verbose=2`，log 寫在工具同資料夾
   `cx10-vlc-<時間>.log`。為什麼：若仍無聲，log 能看出音軌
   有沒有被找到、幀是不是被丟，不用再猜。
3. ffplay/mpv 參數不變。

檔案：`cx10-usb-stream-v5.exe` SHA-256
`6045c47fd48e021b5f5e3b7cfe91e2a33ed9171ccc48462118821625cb749025`；
英文版 `cx10-usb-stream-v5-en.exe` SHA-256
`24302d1097f04b7e80a36988711f3bf072718c15998d8cd687c1eced5100e33b`。
zip 內含 v5 中文版 + readme，不含 Android 檔。

驗證（host）：go vet/test 中英 PASS（含 v5 快取與 VLC log
參數檢查、零快取回歸防護）。未實機確認，不宣稱已修好。

測試步驟：

1. 眼鏡 r112、天空端連線有畫面（Lite+ 有麥克風）、SYSTEM >
   USB 直播 ON、關其他播放器（單一 viewer）。
2. 解壓 DUMP 的 zip，雙擊 `cx10-usb-stream-v5.exe`：確認有聲、
   影音大致同步、延遲可接受，看至少 2 分鐘。
3. 仍無聲：把同資料夾 `cx10-vlc-*.log` 與
   `cx10-usb-stream-*.log` 傳回；異常退 v4。

後續（未做）：眼鏡端把音訊 PTS 改標幀尾或延後 PCR 可從源頭
消除 128 ms 落後，留待下一個韌體版一起驗證，避免與進行中的
r113/互鎖變因混雜。

---

# PC live one-click v5: VLC silent-audio fix candidate [English]

Hardware report: after r112 the PC live latency improved but audio
is still silent; the same `/stream.ts` has sound in the Android
v12 tablet viewer, so the goggles do send AAC and the TS audio
track decodes -- the problem is on the PC/VLC side.

Cause: each 128 ms AAC frame is stamped at its start
(arrival-128 ms), so audio PTS always trails the PCR clock by
~128 ms when sent. v4 gave VLC zero caching, so VLC dropped every
audio frame as late. The Android app schedules by PTS and keeps
late frames, hence sound there.

What changed and why (PC tool only, firmware untouched):

1. VLC caching 0 -> 300 ms (network/live/file), covering the
   128 ms audio lag plus jitter, at ~0.3 s extra latency.
2. VLC file logging (`cx10-vlc-<time>.log` beside the tool,
   verbose 2) so a still-silent run shows whether the audio track
   was found and frames dropped.
3. ffplay/mpv arguments unchanged.

Verification (host): go vet/test pass (zh/en). Not
hardware-confirmed. Test: r112, air unit linked (Lite+ mic), USB
live ON, single viewer; run v5, check sound/sync/latency for 2+
minutes; if still silent, send back the VLC and tool logs; fall
back to v4 on trouble.
