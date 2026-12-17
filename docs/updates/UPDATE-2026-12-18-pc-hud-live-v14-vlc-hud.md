# PC HUD live v14 — VLC streaming + HUD overlay / VLC 串流＋HUD 繪製

Candidate, not hardware-confirmed. / 候選版，未實機確認。

## Problem / 問題原因

v13 still stuttered badly and kept disconnect/reconnecting on the
Celeron N3450 (user report 2026-12-18 01:21 Taipei). The v13 log
proves it: the QSV filter graph was broken (fps filter before
hwdownload, qsv frames unconvertible — "Impossible to convert
between the formats"), zero frames; D3D11VA/DXVA2/software then
produced only 47-64 frames per ~3 s session before the stall
watchdog tore it down and reconnected, over a dozen times,
until the goggles stopped sending (nodata). Root cause: raw
BGRA pipe into Go (hundreds of MB/s at 864p120) + GDI software
scaling saturated the CPU, and lag triggered reconnects. VLC
does not do this: hardware decode feeds a GPU renderer directly,
and when it falls behind it drops late frames instead of
disconnecting.

v13 在 N3450 上仍非常卡且斷線重連（2026-12-18 01:21 回報）。
v13 log 證實：QSV filter graph 壞掉（fps filter 在 hwdownload
前，qsv 幀無法轉換「Impossible to convert between the
formats」）0 幀；D3D11VA/DXVA2/軟解每約 3 秒只出 47-64 幀就
被停滯判定拆 session 重連十幾次，最後眼鏡不再送資料
（nodata）。根本原因：BGRA 原始像素管線（864p120 每秒幾百
MB）＋GDI 軟體縮放塞滿 CPU，且落後就重連。VLC 硬解直送 GPU
渲染，落後丟舊幀、不斷線。

## Fix / 解法（user direction: VLC-like streaming + HUD drawing）

- Installed VLC (mpv/ffplay fallback, auto-detected) does HW
  decode + GPU render + audio sync, with the PC-stream-v5 flags
  already confirmed OK on this PC (300 ms cache, avcodec-hw=any,
  drop-late-frames). The embedded ffmpeg has no SDL2 output
  device (verified in its strings; --enable-sdl2 there is
  ffplay-only), so the proven player itself is used.
- This program connects to the goggles once (single viewer),
  relays the TS to the player over a local HTTP socket, parses
  the HUD private PID 0x102, and draws HUD in a transparent
  click-through layered window tracked over the player's video
  rect (largest video child window for VLC Qt, letterboxed
  client rect otherwise). Status text renders at window size,
  crisp.
- Decoder lag never reconnects: the relay queue (3 MiB) drops
  oldest TS chunks to the live edge (status `drop MB`), HEVC
  intra-refresh repairs the picture. Reconnect only on no data,
  no player window, or player exit; closing the player quits.
- Native resolution and frame rate unchanged. Alarms default
  off. Keys: H HUD, B BF OSD, A alarms, R window size (decode
  unchanged), F fullscreen (player), M mute (player), Q/Esc
  quit, space swallowed so the player does not pause.
- Embedded ffmpeg removed: exe ~43 MB -> ~6 MB. Requires VLC
  installed (videolan.org) or mpv/ffplay.

- 已安裝的 VLC（mpv/ffplay 備援，自動偵測）負責硬解＋GPU
  渲染＋音訊同步，參數同已確認 OK 的 PC 直播 v5（300ms 快取、
  avcodec-hw=any、drop-late-frames）。內嵌 ffmpeg 沒有 SDL2
  輸出裝置（已查其字串，--enable-sdl2 只是 ffplay 用），所以
  直接用已實證的播放器。
- 本程式連眼鏡一次（單一 viewer），TS 經本機 HTTP 轉送給
  播放器，解析 HUD PID 0x102，HUD 畫在透明穿透層疊視窗、
  追蹤播放器影片區（VLC Qt 取最大影片子視窗，否則 client
  區 letterbox）。狀態列以視窗解析度繪字，清晰。
- 解碼落後永不斷線重連：轉送佇列 3MiB 丟最舊 TS 跳回即時
  邊緣（狀態列 drop MB），HEVC intra-refresh 修復畫面。
  只有沒資料、播放器視窗沒出現、播放器結束才重連/離開；
  關播放器視窗即離開。
- 原生解析度與幀率不降。警報預設全關。按鍵 H/B/A/R（視窗
  大小，不改解碼）/F 全螢幕（播放器）/M 靜音（播放器）/
  Q/Esc 離開，空白鍵擋下避免暫停。
- 移除內嵌 ffmpeg：exe 約 43MB -> 6MB。需已安裝 VLC
  （videolan.org）或 mpv/ffplay。

## Test / 測試

1. Goggles r117, air unit linked, SYSTEM > USB Live ON, no
   other viewer, USB to PC, VLC installed.
2. Run cx10-pc-hud-live-v14.exe: VLC window opens with picture
   + sound, HUD overlaid, status shows `NATIVE src1536x864
   VLC`, RX/drop MB. Watch 2+ minutes: no stutter, no
   reconnect (same smoothness as PC stream v5).
3. If HUD is offset or missing: screenshot + log
   cx10-pc-hud-live-*.log (player started / player video
   window found / relay lines). Fallback v13 or PC stream v5.

1. 眼鏡 r117、天空端連線、SYSTEM > USB 直播 ON、無其他
   viewer、USB 接 PC、已裝 VLC。
2. 執行 cx10-pc-hud-live-v14.exe：VLC 視窗開畫面＋聲音、
   HUD 疊加、狀態列 `NATIVE src1536x864 VLC`、RX/drop MB。
   看 2 分鐘以上：不卡、不重連（同 PC 直播 v5 順暢度）。
3. HUD 偏位或沒疊上：截圖＋log 傳回。異常退 v13 或 PC
   直播 v5。

SHA-256:
- cx10-pc-hud-live-v14.exe 3750c73447facd310de2952f94bfaa91ccdaf685a0ab512e28b87258f9ca518d
- cx10-pc-hud-live-v14-en.exe e73c5dc90e46ae3b1971b3392ea9b07afb437649db58440629b4d7c8940d3aa8
