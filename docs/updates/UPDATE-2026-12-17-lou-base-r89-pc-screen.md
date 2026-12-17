# lou-base r89：PC 螢幕串流到眼鏡（候選，未實機確認）

## 做法

反向 USB 直播：PC 桌面畫面串到 CX10 眼鏡顯示，取代 FPV 畫面。

- 眼鏡 r89（r88 基底，只換 runtime，kernel/DTB/MAC/watchdog 不變）：
  SYSTEM > PC 螢幕，預設 OFF。ON 時在 USB 網路 `192.168.3.1:8081`
  聽 TCP，收 H.265 Annex-B，AU 切分後走相簿播放的解碼路徑
  （SourceDecoder playback + hold_video），PC 畫面取代 FPV 畫面；
  無線電照常接收/錄影。斷線、拔線、閒置 10 秒或切 OFF 自動回到
  FPV 畫面。相簿播放中拒絕 PC 螢幕，PC 螢幕中拒絕相簿播放。
  解碼跟不上時丟至下一 keyframe（1 秒 GOP），不累積延遲；
  outstanding 上限 6 張，同相簿播放。
- PC 一鍵工具 `cx10-pc-screen.exe`（中文）/ `cx10-pc-screen-en.exe`
  （English version）：內嵌 ffmpeg（同 HUD 合成工具那顆，單檔免安裝），
  gdigrab 擷取桌面（含滑鼠），縮放 1280x720@30，H.265 編碼
  （先探測 hevc_qsv 硬體編碼，不可用退 libx265 ultrafast），
  無 B 幀、1 秒 GOP、8 Mbps，推送到眼鏡。按 Enter 停止。
  參數：`-fps`、`-bitrate`、`-size`（空字串=桌面原始尺寸）、
  `-encoder auto|qsv|x265`、`-addr`、`-dry-run`。

延遲預期：擷取+編碼+USB+解碼+AU 切分（等下一 AU 開頭才送出，
約 1 幀）合計約 0.15–0.4 秒級，未實機量測。無聲音、HUD 仍疊在
畫面上（數值為 FPV 遙測）。

## 檔案

- `cx10-install-lou-base-r89.exe` SHA-256 `a78f6ab0311899a93c13cf1a0752b293dcd65ff4b05578c18338f53441e90b15`
- `cx10-install-lou-base-r89-en.exe`（English version）SHA-256 `73940ff94978673e8335a2d91888317e5653d6a9cc0d9ce0463a63a7b9d30879`
- `cx10-pc-screen.exe` SHA-256 `f7b576663776cb30577ad0ffc02a7d5514f6a693060928844248817a7c2f5951`
- `cx10-pc-screen-en.exe`（English version）SHA-256 `33747461565f7a2e86cf08c744513002e241d00c53415bdcd1b5bb3a8c2ab5e6`
- `.fwu` 21,248,003 bytes，SHA-256 `3af662d5ce5e1d31f587e01bae6e26feaded05bc0316091563e4babc0b977781`（分區餘裕 509,949）
- runtime SHA-256 `c562451c37a08face2accd027580bdbd0ea60c530c24180d2779f55b28846f3b`

## 驗證（host）

- AU 切分器單元測試 PASS（無 AUD / 有 AUD+SEI / 逐 byte 餵入 /
  前置垃圾）；真實 libx265 串流（1280x720@30、90 幀）AUD 與否
  皆切出 90 AU / 3 keyframe。
- 接收器 loopback 測試 PASS：TCP 推送真實 H.265，select 上屏、
  3 keyframe 餵入、斷線 select 還原。
- runtime aarch64 交叉建置成功，squashfs 含 pc-screen 字串；
  打包斷言 r88 基底雜湊/watchdog/CRC/分區上限通過；
  安裝器與 PC 工具 go vet/test 中英 PASS。
- 內嵌 ffmpeg 確認含 gdigrab / hevc_qsv / libx265。
- 未實機：眼鏡出 PC 畫面、延遲、文字可讀性、hevc_qsv 在
  Celeron N3450 是否可用、同時錄影、拔線還原、長穩。

## 使用步驟

1. 雙擊 r89 安裝器刷機，先接 PC 確認 USB 網路正常。
2. 眼鏡 SYSTEM > PC 螢幕切 ON（預設 OFF），USB 資料線接 PC。
3. PC 雙擊 `cx10-pc-screen.exe`，預期約 1 秒內眼鏡出現 PC 桌面；
   移動滑鼠/開視窗對照延遲與文字可讀性。
4. 按 Enter 停止，預期眼鏡回到 FPV 畫面；再測拔線直接還原。
5. 異常退 r88/r87/r67，回報工具 log 與眼鏡畫面截圖/照片；
   若卡住不還原，SYSTEM > PC 螢幕切 OFF 或重開眼鏡。

---

# lou-base r89: PC screen streamed to the goggles (candidate, not hardware-confirmed)

## How it works

Reverse USB streaming: the PC desktop is shown in the CX10 goggles,
replacing the FPV picture.

- Goggles r89 (r88 base, runtime only; kernel/DTB/MAC/watchdog
  unchanged): SYSTEM > PC screen, default OFF. When ON it listens
  on the USB network at `192.168.3.1:8081` for H.265 Annex-B over
  TCP, splits access units and feeds them through the gallery
  playback decoder path (SourceDecoder playback + hold_video), so
  the PC picture replaces FPV; the radio keeps receiving/recording.
  Disconnect, cable pull, 10 s idle or switching OFF returns to
  FPV. Gallery playback and PC screen refuse each other. A decoder
  that cannot keep up drops to the next keyframe (1 s GOP) instead
  of accumulating latency; outstanding bound 6, as gallery playback.
- PC one-click tool `cx10-pc-screen.exe` (Chinese) /
  `cx10-pc-screen-en.exe` (English version): embedded ffmpeg (the
  same one as the HUD compose tool, single file), gdigrab desktop
  capture with mouse, scaled to 1280x720@30, H.265 encode
  (hevc_qsv probed first, libx265 ultrafast fallback), no B-frames,
  1 s GOP, 8 Mbps, pushed to the goggles. Press Enter to stop.
  Flags: `-fps`, `-bitrate`, `-size` (empty = native desktop size),
  `-encoder auto|qsv|x265`, `-addr`, `-dry-run`.

Expected latency: capture + encode + USB + decode + AU splitting
(an AU is emitted when the next begins, about one frame) roughly
0.15-0.4 s class, not yet measured on hardware. No audio; the HUD
still overlays (values are FPV telemetry).

## Files

- `cx10-install-lou-base-r89.exe` SHA-256 `a78f6ab0311899a93c13cf1a0752b293dcd65ff4b05578c18338f53441e90b15`
- `cx10-install-lou-base-r89-en.exe` (English version) SHA-256 `73940ff94978673e8335a2d91888317e5653d6a9cc0d9ce0463a63a7b9d30879`
- `cx10-pc-screen.exe` SHA-256 `f7b576663776cb30577ad0ffc02a7d5514f6a693060928844248817a7c2f5951`
- `cx10-pc-screen-en.exe` (English version) SHA-256 `33747461565f7a2e86cf08c744513002e241d00c53415bdcd1b5bb3a8c2ab5e6`
- `.fwu` 21,248,003 bytes, SHA-256 `3af662d5ce5e1d31f587e01bae6e26feaded05bc0316091563e4babc0b977781` (partition headroom 509,949)
- runtime SHA-256 `c562451c37a08face2accd027580bdbd0ea60c530c24180d2779f55b28846f3b`

## Verification (host)

- AU splitter unit tests pass (no AUD / AUD+SEI / byte-at-a-time /
  leading garbage); a real libx265 stream (1280x720@30, 90 frames)
  splits into 90 AUs / 3 keyframes with and without AUD.
- Receiver loopback test passes: real H.265 over TCP, select to
  panel, 3 keyframes fed, disconnect restores.
- aarch64 runtime cross-build succeeds, squashfs contains the
  pc-screen strings; packaging assertions (r88 base hash, watchdog,
  CRC, partition limit) pass; installer and PC tool go vet/test
  pass in Chinese and English.
- Embedded ffmpeg confirmed to contain gdigrab / hevc_qsv / libx265.
- Not on hardware yet: PC picture in the goggles, latency, text
  readability, hevc_qsv on the Celeron N3450, simultaneous
  recording, cable-pull restore, long-run stability.

## Steps

1. Flash with the r89 installer; check the USB network on PC first.
2. Goggles SYSTEM > PC screen ON (default OFF), USB data cable to PC.
3. Double-click `cx10-pc-screen.exe`; the desktop should appear in
   the goggles within about a second. Move the mouse / open windows
   to judge latency and text readability.
4. Press Enter to stop; the goggles should return to FPV. Also test
   pulling the cable for direct restore.
5. On any issue fall back to r88/r87/r67 and send the tool log plus
   a photo of the goggles picture; if it ever sticks, switch
   SYSTEM > PC screen OFF or reboot the goggles.
