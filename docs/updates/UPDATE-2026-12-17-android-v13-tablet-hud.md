# Android v13 平板繪製 HUD + lou-base r113 原始碼候選（2026-12-17）

實機回報：Android v12 測試 OK，僅音頻略為延遲但可接受。使用者接著
要求評估/實作平板接收 HUD 資訊並以平板資源繪製。已先讀
`DOT-STATUS.md`（Dot 2026-12-17 22:48 核對 r112；提醒 r112 只修
TS，不修 Safari fMP4，也不讓裸 `/stream.h265` iPhone app 生出音軌）。

## 改了什麼、為什麼改

1. **傳輸方式：HUD 放進既有 `/stream.ts` 私有 PID，不另開連線、
   不在眼鏡端燒進影像。** 為什麼：眼鏡端燒 HUD 需要解碼/合成/
   再編碼或第二條編碼串流，耗眼鏡 CPU 且增加延遲；另開 HTTP
   連線會撞單一 viewer 設計，也難與影像對齊。既有 TS 加一個
   private-data PES（PID `0x102`、stream_type `0x06`、
   stream_id `0xBD`），PTS 與影像同一時間軸，不懂的播放器
   （VLC/ffplay）忽略它，平板自己畫。
2. **封包內容沿用既有 `hud_v1`，不另設計 HUD 欄位。** 眼鏡錄影
   telemetry 已用 `hud_ipc::encode(HudData)` 保存完整 display-ready
   HUD（canopy 左右面板、status、theme、metrics、text scale、
   arena）。新封包 `CX10HUD1` 只加外框：sequence、眼鏡 monotonic
   capture time、flags（OSD fresh / 眼鏡 BF OSD 開關 / grid
   present）、`hud_v1`、53×20 Betaflight grid、clock text。
   約 10 Hz、每包數 KB，約 35 KB/s，相對影像可忽略。
3. **眼鏡端在 UI thread 取 HUD，server thread 只 mux 最新一包。**
   為什麼：controller/model 不是給 stream server thread 讀的；
   UI loop 每 100 ms 以 `hud_data(now,false)` 取與眼鏡畫面一致的
   狀態（HUD OFF/menu/arena 都照鏡像，不用錄影 snapshot 的強制
   顯示），sink 只保留最新包，慢 viewer 丟舊 HUD 不排隊，
   capture 超過 500 ms 或早於串流 epoch 的包直接跳過。
4. **Android v13 以 Canvas overlay 繪製，不碰 codec surface。**
   透明 `HudOverlayView` 在 MediaCodec `SurfaceView` 上方、
   status/按鈕下方，依 letterbox 影像矩形對齊，只 invalidate
   overlay，約 10 Hz。畫 canopy 左右 wedge、primary/secondary/
   state/detail、segmented tracks、rails、REC/WiFi/DBG、警示色、
   theme、status、clock；ARENA/ARENA FULL 畫 bars/rows。
   Betaflight OSD 用與眼鏡/PC 工具相同的 glyph atlas
   （`assets/betaflight.kui.gz`），圖示一致。左下按鈕：
   `HUD ON/OFF`、`BF 跟隨眼鏡/OFF/ON`（預設跟隨眼鏡設定）。
5. **HUD 依已顯示幀 PTS 排程，不收到就畫。** 為什麼：平板解碼/
   顯示有延遲，收到就畫會讓 HUD 領先畫面。TS demuxer 回報
   video PES PTS，影像改以 TS PTS 餵 MediaCodec，輸出幀 PTS
   決定哪一包 HUD 到期；700 ms 未到期也畫，避免 PTS 路徑異常
   時永遠無 HUD；2.5 秒無新包清除並在狀態列明示。
6. **舊韌體相容。** 眼鏡沒有 HUD PID 時，v13 影音照常，狀態列
   顯示「等待 HUD（眼鏡需 r113+）」，不重連、不黑屏。裸
   `/stream.h265` fallback 顯示無 HUD。半包 HUD（封包遺失）
   丟棄不解析，解析錯誤計數並顯示原因。

## 檔案與狀態

- Android v13 APK：
  `cx10-usb-stream-android-v13.apk`，121 KB，versionCode 13，
  SHA-256
  `72d7220b1cbdd1f8deae0221becac69fe6191427562e32bb0e74a6d6c2c3dd1c`。
  Android 檔直接交付，不放 DUMP（使用者 2026-12-17 指示）。
- 眼鏡端 r113 目前是**原始碼候選，尚未建置成韌體**：
  `tools/cx10-usb-stream-web/live_hud.hpp`（新）、
  `live_stream.hpp/.cpp`、`ts_mux.hpp`、`ts_mux_host_test.cpp`、
  `patches/r113-usb-live-hud.patch`（`ascent_main.cpp` UI loop
  整合）。基底為 r112（PCR 每幀 + 音訊 PTS bound 不動），
  相簿 daemon/身分 PID `0x0115` 不動。
- **阻塞原因**：本機 runtime build tree
  `~/workspace/.fpvos-build` 先前被執行風險檢查標記，依限制
  不能在其中執行/建置/複製產物；沒有已建立的乾淨建置路徑可
  產出與 r112 等價的 runtime。因此本次不宣稱有 r113 `.fwu`/
  安裝器，也不把 Android v13 說成已能顯示 HUD。需要使用者/
  主代理明確核准使用該 build tree，或提供乾淨 source/build
  路徑，才能建 r113、打包 zip 放 DUMP 並實機測。

## 驗證（host）

- C++：`ts_mux_host_test` PASS（packets=43、video starts=5、
  PCR=5、RAI=1、audio starts=5、HUD starts=1、HUD packets=14、
  PMT 含 HUD PID）；ffprobe 見 hevc `0x100` + aac `0x101` +
  bin_data `0x102`。
- Android：`build-apk.sh` 全 host tests PASS（AnnexB、NcmTcp、
  TsAudio、LoadShedder、HudPacketTest 12 項：封包/hud_v1/
  arena/grid/clock、bad magic 拒絕、TS HUD PES 分割/順序/PTS、
  半包丟棄）；APK 簽署驗證通過，badging versionCode 13，
  assets 含 `betaflight.kui.gz`。
- 未實機確認：Pad 5 v13 影音回歸、HUD 繪製/對齊/更新率、
  BF 跟隨/切換、錄影同時、長時間、拔插、佇列/session 是否
  因 overlay 或 TS PTS 餵幀退步；r113 韌體本身未建置。

## 測試步驟

先測 Android v13 + 現有眼鏡韌體（回歸，不需 r113）：

1. Pad 5 安裝 v13（覆蓋 v12），眼鏡 USB 直播 ON、天空端連線、
   單一 viewer，USB-C 直連開 app。
2. 確認影音同 v12（音頻略延遲可接受）、狀態列 HUD 顯示
   「等待 HUD（眼鏡需 r113+）」、不重連、佇列/session 正常。
   異常退 v12 並截圖狀態列。

r113 韌體建置後再測 HUD：

1. 刷 r113，USB 直播 ON、天空端連線（Lite+ 有麥克風）、
   單一 viewer，Pad 5 開 v13。
2. 確認左右 HUD 面板/status/時鐘約 10 Hz 更新，電壓/速度/
   ARMED/REC 等數值與眼鏡一致，HUD 不明顯領先畫面；狀態列
   HUD「繪製中 seq=… age=…ms」、HUD 錯誤 0。
3. 切 HUD OFF/ON；BF 跟隨眼鏡/OFF/ON 各看一次；眼鏡切
   CANOPY/ARENA、HUD OFF、menu，確認平板鏡像。
4. 同時錄影、看至少 2 分鐘、拔插重連，確認影音/佇列/
   session 不退步。異常退 r112 + Android v12，log/截圖傳回。

---

# Android v13 tablet-drawn HUD + lou-base r113 source candidate [English]

Hardware report: Android v12 is OK, audio slightly delayed but
acceptable. The user then asked for the tablet to receive HUD
information and draw it with tablet resources. `DOT-STATUS.md`
was read first (Dot checked r112 on 2026-12-17 22:48; r112 fixes
TS only, not Safari fMP4, and does not give the raw
`/stream.h265` iPhone app an audio track).

What changed and why:

1. HUD rides the existing `/stream.ts` as a private-data PES
   (PID `0x102`, stream_type `0x06`, stream_id `0xBD`) with PTS
   on the video timeline. No extra connection (single-viewer
   design), no goggles-side burn-in (decode/composite/re-encode
   cost and latency); players that do not know the PID ignore it.
2. The payload reuses the existing `hud_v1`
   (`hud_ipc::encode(HudData)`) plus a `CX10HUD1` frame:
   sequence, capture time, flags, Betaflight 53x20 grid and
   clock text. About 10 Hz, a few KB per packet.
3. The goggles UI thread snapshots `hud_data(now,false)` every
   100 ms only while a TS viewer is connected; the sink keeps
   only the newest packet and drops stale ones, so HUD never
   queues latency or backpressures radio/UI/decoder.
4. Android v13 draws canopy/arena panels, status, clock and
   Betaflight OSD (same glyph atlas as the goggles/PC tool) on a
   transparent Canvas overlay above the codec surface, aligned
   to the letterboxed video, at HUD packet rate. Buttons:
   HUD ON/OFF, BF follow-goggles/OFF/ON (follow by default).
5. HUD is scheduled against the rendered frame PTS (video is
   fed to MediaCodec with TS PTS), with a 700 ms fallback so a
   broken PTS path cannot hide HUD forever; stale HUD clears
   after 2.5 s and the status line says why.
6. Old firmware without the HUD PID keeps working video/audio
   with "waiting for HUD (goggles r113+)" in the status line and
   no reconnect loop.

Files and status: Android v13 APK (versionCode 13, SHA-256
`72d7220b1cbdd1f8deae0221becac69fe6191427562e32bb0e74a6d6c2c3dd1c`),
delivered directly, not in DUMP. The goggles side is an r113
**source candidate only, not yet built into firmware**
(`live_hud.hpp`, `live_stream.*`, `ts_mux.hpp`,
`patches/r113-usb-live-hud.patch`, on the r112 base, gallery
PID `0x0115` unchanged). Blocker: the local runtime build tree
`~/workspace/.fpvos-build` was flagged by an execution-risk
check and must not be executed/built/copied from under the
current restriction, and no clean equivalent build route is
established. Building r113 needs explicit approval to use that
tree or a clean source/build route; no r113 `.fwu`/installer is
claimed here.

Host verification: C++ TS muxer test passes (HUD PES/PMT,
PCR/RAI unchanged), ffprobe sees hevc + aac + bin_data
`0x102`; Android host tests all pass including HudPacketTest
(packet/hud_v1/arena/grid/clock, TS HUD PES split/order/PTS,
partial-packet discard); APK signature and badging verified.
Not hardware-confirmed: Pad 5 v13 regression, HUD drawing/
alignment/update rate, BF follow/toggle, recording, long play,
replug, and the r113 firmware itself.

Test: install v13 on the Pad 5 with current firmware first
(video/audio as v12, HUD waiting, no reconnect; fall back to
v12 on trouble). After r113 is built and flashed, check HUD
panels/status/clock at ~10 Hz matching the goggles, HUD/BF
toggles, canopy/arena/HUD-off/menu mirroring, recording, two
minutes of play and replug; fall back to r112 + Android v12.
