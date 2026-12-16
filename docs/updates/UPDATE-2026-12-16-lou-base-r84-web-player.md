# USB 直播網頁版：lou-base r84（2026-12-16）

使用者指示製作網頁版直播（安卓維持 app，網頁版主要給 iPhone
免側載／免開發者模式；Pad 5 無網路介面，瀏覽器連不到眼鏡，
仍用 Android app 講 NCM）。

原因／背景：上游 fpvOS 已有網頁直播（web/webstream.cpp，MSE +
ManagedMediaSource + fMP4），但那是 VRX Pro 的 SCREEN 重編
H.264 路徑，CX10 的 ascent_main 從未啟動它，SCREEN 直錄也已
取消。CX10 改走 FPV 原始 H.265 直出，不解碼不重編。

解法（r84，r83 基底，kernel/DTB/MAC 不變，只換 runtime）：
- `GET http://192.168.3.1:8080/` 直接 serve 播放頁（單檔 HTML，
  來源 `upstream-integration/cx10-usb-stream-web-src/player.html`，
  嵌入 `dvr/live_stream_page.hpp`）。
- 新增 `GET /stream.mp4`：fragmented MP4，H.265（hvc1）+
  AAC-LC 8 kHz mono，眼鏡端 minimp4 mux，一張畫面一個 fragment；
  頁面用 MSE（Android/PC Chrome）或 ManagedMediaSource
  （iPhone iOS 17.1+，設 `disableRemotePlayback=true`）以
  `sequence` mode append，追 live edge（目標落後 350 ms，
  `?buffer=ms` 可調）、靜音自動播、點一下開聲音、狀態列顯示
  Mbps／落後 ms／解析度／recovered 次數，診斷列顯示
  ManagedMediaSource 與選用的 codec 型別。503（單一 viewer
  被佔）頁面每 1.5 秒自動重試並顯示次數。
- 順修 minimp4：fragment decode time 原本雙軌共用一個總和，
  影像（90 kHz）與聲音（8 kHz）duration 混加進兩軌 tfdt，
  host 測試音訊軌長度變 24.9 秒（應 2.2 秒）；改 per-track
  後影音軌長度正確。錄影 fragmented 路徑同受惠。
- `/stream.ts`、`/stream.h265` 不變；cmd43 音訊請求跟隨
  TS 或 MP4 viewer。音訊軌永遠存在（Lite 無麥克風只是沒
  sample）。

檔案：
- `cx10-install-lou-base-r84.exe` SHA-256
  `6bebe25ce1e762c8af520cc3d3066405537ad9c4f1c35f1e7cd6a4b258790469`
- `cx10-install-lou-base-r84-en.exe`（English version）SHA-256
  `fb0b2c52facaf2a4ae579ecfbbd969bb13f796854da420776ae154916fc0084c`
- `.fwu` 21,241,939 bytes SHA-256
  `b857c222fe81d44c0f2cbe9420e2d5bbab01f248c90853e40b6ee6cf87f2723a`
  （分區餘裕 516,013）；runtime 8,056,832 bytes SHA-256
  `6efa76d3f82c9625b331fd44846528dec6901dd5a9e8aa5ad98e8e45e693ab25`

驗證（host）：runtime 交叉建置成功（aarch64 gcc，squashfs 內
含 stream.mp4／播放頁字串）；同 minimp4 呼叫的 host harness
餵合成 1536x864 HEVC + AAC 8 kHz，產出 ffprobe 為 hvc1 +
mp4a 8000 Hz mono、ffmpeg 全解碼通過、影音軌長度 2.02／
2.18 秒；播放頁 JS `node --check` 通過；安裝器 go vet/test
中英 PASS。未實機確認，不宣稱 iPhone 已出畫面。風險點：
AAC 8 kHz 進 MSE 是否被 AVFoundation 接受、120 fps 解碼
丟幀、ManagedMediaSource 長時間 buffer、模式切換後 SPS
改變需頁面重連才換 init。

測試步驟：
1. 刷 r84（雙擊安裝器），先接 PC 確認 USB 網路正常。
2. 天空端連線有畫面、SYSTEM > USB 直播 ON（預設 OFF）、
   關其他播放器（單一 viewer，佔用時頁面顯示 503 次數）。
3. iPhone USB-C 資料線直連眼鏡，Safari（或 Chrome）開
   `http://192.168.3.1:8080/`，預期自動出畫面（靜音），
   點「點一下開聲音」確認聲音；揮手對照延遲，看狀態列
   落後 ms 與診斷列型別。
4. 同時錄影再測一次；拔線等 5 秒重插，頁面應自動重連。
5. PC Chrome 對照開同一網址。異常退 r83/r82/r67，回報
   頁面狀態列／診斷列截圖與有無畫面聲音。

---

# USB stream web player: lou-base r84 (2026-12-16) [English]

The user asked for a web player (Android stays on the app; the web
route mainly frees iPhone from sideloading/developer mode. The
Pad 5 has no network interface, so a browser cannot reach the
goggles there; it keeps the app-side NCM path).

Background: upstream fpvOS already has a web player
(web/webstream.cpp, MSE + ManagedMediaSource + fMP4), but it is
the VRX Pro SCREEN re-encode H.264 path; CX10's ascent_main never
starts it and SCREEN direct recording was cancelled. CX10 instead
sends the received FPV H.265 as-is, no decode or re-encode.

Fix (r84, r83 base, kernel/DTB/MAC unchanged, runtime only):
- `GET http://192.168.3.1:8080/` serves the player page (single
  HTML file, source
  `upstream-integration/cx10-usb-stream-web-src/player.html`,
  embedded in `dvr/live_stream_page.hpp`).
- New `GET /stream.mp4`: fragmented MP4, H.265 (hvc1) + AAC-LC
  8 kHz mono, muxed on the goggles with minimp4, one fragment per
  picture. The page appends in MSE (Android/PC Chrome) or
  ManagedMediaSource (iPhone iOS 17.1+,
  `disableRemotePlayback=true`) `sequence` mode, chases the live
  edge (350 ms target, `?buffer=ms`), muted autoplay, tap for
  sound, status line with Mbps / lag ms / resolution / recoveries,
  diagnostic line with the MediaSource kind and chosen codec
  type. A 503 (single viewer taken) retries every 1.5 s in-page
  with a count.
- minimp4 fix: fragment decode time was one sum shared by both
  tracks, mixing video (90 kHz) and audio (8 kHz) durations into
  both tracks' tfdt (host test: audio track 24.9 s instead of
  2.2 s); now per-track, A/V durations correct. The fragmented
  recording path benefits too.
- `/stream.ts` and `/stream.h265` unchanged; sky cmd43 audio
  follows a TS or MP4 viewer. The audio track always exists
  (Lite has no microphone and simply sends no samples).

Verification (host): runtime cross-builds (aarch64 gcc, squashfs
contains the stream.mp4/player strings); a host harness with the
same minimp4 calls fed synthetic 1536x864 HEVC + AAC 8 kHz
ffprobes as hvc1 + mp4a 8000 Hz mono, fully decodes in ffmpeg,
track durations 2.02/2.18 s; player JS passes `node --check`;
installer go vet/test pass (zh/en). Not hardware-confirmed; no
claim the iPhone shows picture yet. Risks: AAC 8 kHz into MSE
vs AVFoundation, 120 fps decoder frame dropping,
ManagedMediaSource long-run buffering, and an SPS change on mode
switch needing a page reconnect for a new init segment.

Test: flash r84, link the air unit, USB stream ON (default OFF),
single viewer; iPhone by USB-C data cable, Safari/Chrome to
`http://192.168.3.1:8080/`, expect muted picture then tap for
sound, compare latency by hand wave, read the status/diagnostic
lines; simultaneous recording; unplug 5 s and replug for
auto-reconnect; PC Chrome as control. Fall back r83/r82/r67.
