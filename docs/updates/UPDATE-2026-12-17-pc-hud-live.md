# PC HUD 直播程式（2026-12-17）

使用者問 PC 能否像 Android v13 一樣繪製 HUD、是否還用 VLC；
答案是不用 VLC，另外寫程式。本版即該程式，候選版，未實機確認。

## 改了什麼、為什麼改

1. **獨立播放器，不靠 VLC。** 為什麼：VLC 會忽略 TS 私有 HUD
   PID（0x102），也無法把 HUD 疊到畫面；要像平板一樣繪製，
   程式必須自己 demux。新程式 `cx10-pc-hud-live.exe` 自己連
   `http://192.168.3.1:8080/stream.ts`（單一 viewer，開它之前
   先關 VLC/其他播放器），TS 原封 tee 給兩個內嵌 ffmpeg：
   影像解成 1280x720 BGRA、音訊解成 48kHz PCM 由 waveOut 播放。
   ffmpeg 內嵌單檔（同 PC HUD 合成工具的 gyan.dev essentials，
   首次執行解壓到暫存快取，不下載）。
2. **HUD 以 PC 資源繪製，版面同眼鏡。** 解析 r113 的
   `CX10HUD1` 封包（hud_v1 + Betaflight grid + 時鐘），canopy
   面板重用 PC HUD 合成工具的 goggles 版面程式（大小/字體/
   陰影同眼鏡），ARENA 畫 bars/rows，BF OSD 用同一 glyph atlas。
   HUD 延遲約 250ms 顯示，避免領先解碼後畫面；2.5 秒沒新包
   自動清除並在狀態列明示。舊韌體（r112 以前）影音照常，
   狀態列顯示「等待 HUD（眼鏡需 r113+）」。
3. **低延遲取向。** 影像 fps 上限 60、縮放 1280x720（原
   864p120 raw BGRA 管線量太大，N3450 筆電撐不住）；佇列只留
   最新幀，解碼卡住就重連，不累積延遲。硬體解碼失敗自動
   改軟體解碼重試。音訊佇列超過約 0.5 秒重置，避免延遲累積。
4. **按鍵**：H HUD 開關、B BF OSD 跟隨眼鏡/OFF/ON（預設
   跟隨）、M 靜音、F 全螢幕、Q/Esc 離開。狀態列顯示連線、
   HUD seq/age/錯誤數、fps、BF 模式。

限制：技巧分數特效不在即時 HUD 封包內（r113 只錄進
telemetry 後期還原），本程式不繪技巧分數；影像固定
1280x720@60 顯示，非原生解析度/120fps。

## 檔案

- `cx10-pc-hud-live.exe`（中文）SHA-256
  `d377b3b43efe56cd1c015ad8b739a9fbfc213f3ab61ad9071dc9fa8358f8f097`
- `cx10-pc-hud-live-en.exe`（English version）SHA-256
  `c04ed973405eb761aa82c8626091445b1ad06ddd288d19f6af510a031a235091`
- zip `cx10-pc-hud-live.zip` 放 DUMP（含中文 exe + readme，
  不含 Android 檔）；原始碼 `tools/cx10-pc-hud-live-pc-src/`。

## 驗證（host）

- go vet/test 中英 + Windows 交叉 vet PASS：HUD 封包解析
  （current layout、bad magic 拒絕）、TS HUD PES 分割重組
  與 PTS、overlay 繪製非空與 BGRA 合成、等待狀態狀態列。
- 合成 HEVC+AAC TS 驗證 ffmpeg 影/音參數：2 秒得 120 幀
  1280x720 BGRA 與約 2 秒 PCM。
- 未實機確認：視窗顯示、HUD 對齊/更新率、聲音與同步、
  延遲、拔插重連、N3450 負載。

## 測試步驟

1. 眼鏡 r113+、天空端連線有畫面（Lite+ 有麥克風）、
   SYSTEM > USB 直播 ON，關閉 VLC/其他播放器（單一 viewer），
   USB 線接 PC。
2. 解壓 DUMP zip，雙擊 `cx10-pc-hud-live.exe`：確認畫面、
   左右 HUD 面板/status/時鐘約 10Hz 更新且數值同眼鏡、
   HUD 不明顯領先畫面、有聲且大致同步、狀態列 HUD
   seq 遞增、錯誤 0。
3. 按 H/B/M/F 各看一次；同時錄影看至少 2 分鐘；拔插 USB
   應自動重連。異常退 PC 直播 v5（VLC 版），log
   `cx10-pc-hud-live-*.log` 傳回。

---

# PC HUD live viewer [English]

The user asked whether the PC can draw HUD like Android v13 and
whether it still uses VLC; it does not -- this is a standalone
program. Candidate, not hardware-confirmed.

What changed and why:

1. Standalone player, no VLC: VLC ignores the TS private HUD
   PID (0x102) and cannot overlay it, so the program demuxes
   itself. It connects to `/stream.ts` (single viewer; close
   VLC/other players first), tees the TS to two embedded-ffmpeg
   decoders (video to 1280x720 BGRA, audio to 48 kHz PCM via
   waveOut). ffmpeg is embedded in the single exe (same gyan.dev
   essentials build as the PC HUD compose tool, extracted once
   to the temp cache, no downloads).
2. HUD drawn with PC resources in the goggles layout: parses
   the r113 `CX10HUD1` packet (hud_v1 + Betaflight grid +
   clock), reuses the compose tool's canopy renderer (size,
   font and shadow match the goggles), draws ARENA bars/rows,
   BF OSD from the same glyph atlas. HUD is delayed ~250 ms so
   it does not lead the decoded picture; stale HUD clears after
   2.5 s with the reason in the status line. Older firmware
   keeps video/audio with "waiting for HUD (goggles r113+)".
3. Low-latency choices: display capped at 1280x720@60 (raw
   864p120 BGRA would swamp the pipe and the N3450 laptop),
   latest-frame-only queue, reconnect instead of accumulating
   delay, hardware decode falls back to software, audio queue
   resets past ~0.5 s.
4. Keys: H HUD, B BF OSD follow/off/on (follow by default),
   M mute, F fullscreen, Q/Esc quit. Status line shows
   connection, HUD seq/age/errors, fps and BF mode.

Limits: trick-score effects are not in the live HUD packet
(r113 records them in telemetry for post replay), so this
viewer does not draw them; display is fixed 1280x720@60, not
native resolution/120 fps.

Files: `cx10-pc-hud-live.exe` (Chinese) SHA-256
`d377b3b43efe56cd1c015ad8b739a9fbfc213f3ab61ad9071dc9fa8358f8f097`;
`cx10-pc-hud-live-en.exe` (English version) SHA-256
`c04ed973405eb761aa82c8626091445b1ad06ddd288d19f6af510a031a235091`;
zip in DUMP (Chinese exe + readme, no Android files); source in
`tools/cx10-pc-hud-live-pc-src/`.

Host verification: go vet/test (zh/en, Windows cross-vet) pass
(HUD packet parse, TS HUD PES reassembly/PTS, overlay render
and BGRA composite, waiting-state status); synthetic HEVC+AAC
TS through the ffmpeg arguments yields 120 frames of
1280x720 BGRA and ~2 s PCM for 2 s input. Not
hardware-confirmed: window display, HUD alignment/rate, audio
sync, latency, replug, N3450 load.

Test: goggles r113+, air unit linked (Lite+ microphone),
SYSTEM > USB Live ON, close VLC/other players (single viewer),
USB to PC; unzip and run `cx10-pc-hud-live.exe`; check picture,
HUD panels/status/clock at ~10 Hz matching the goggles without
leading the picture, audio in sync, HUD seq advancing with 0
errors; try H/B/M/F, record simultaneously for 2 minutes,
replug for auto-reconnect; fall back to PC stream v5 (VLC) on
trouble and send the `cx10-pc-hud-live-*.log`.
