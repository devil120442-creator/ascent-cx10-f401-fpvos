# CX10 USB 直播 Android 版 / Android viewer

眼鏡 USB 直播的 Android 觀看 app v19（原生解析度錄畫面+HUD：控制列「● 錄影」按下立刻以目前串流原生尺寸錄接收畫面＋繪製的 HUD/警報橫幅，864p 錄 1536x864、1080p 錄 1920x1080、720p 錄 1280x720，維持 30fps、位元率依像素縮放約 11.5/18/8 Mbps，H.264+AAC 存 Movies/CX10，不用等飛機解鎖/keyframe/重連，未連線先按用 1920x1080、未解鎖錄黑畫面+HUD，錄影中切模式不分段下一段換新原生尺寸，編碼器拒絕原生尺寸自動降級 720p 並明示，UI 不入鏡，候選未實機確認。v18 為同錄影固定 1280x720。v15–v17 為原始 H.265+AAC 封裝、不燒 HUD、keyframe 起錄，已被 v18 取代。v14（HUD 對齊眼鏡 + 技巧分數 + 隱藏除錯：v13 實機可用但大小/字體/陰影與眼鏡不同且無技巧分數；v14 改用眼鏡 canopy 字型 atlas 與 canopy 投影（1200x620、0.26 rad yaw、3.4° slant、wedge alpha 0.66/0.34/0.11/0、面板字無 halo），技巧分數照眼鏡 view_tricks 繪製（popup/combo 環/結算卡，4 對角描邊+階級 glow），需眼鏡 r115 封包 v2 送 trick 狀態，舊韌體 v1 封包照常只畫 HUD。UI 改為左上狀態膠囊，點膠囊開控制列（錄影/HUD/BF/除錯/重新連線，6 秒自動隱藏），除錯面板預設隱藏，長按膠囊或控制列除錯鈕開啟。結算卡標籤維持英文 NEW BEST/BEST COMBO/BEST TRICK，因 canopy 字型子集缺「佳/招」字。候選，未實機確認。v13 平板繪製 HUD：眼鏡以 TS 私有 PID 0x102 送 hud_v1 + Betaflight grid + 時鐘，r113 原始碼候選；app 以 Canvas 約 10Hz 繪製 canopy/arena、status、時鐘與 BF OSD，依顯示幀 PTS 對齊，左下 HUD/BF 按鈕，BF 預設跟隨眼鏡。舊韌體無 HUD PID 時影音照常、狀態列顯示等待 HUD，不重連。候選，未實機確認。v12 使用者 2026-12-17 實機確認 OK，音頻略延遲但可接受。v12 修 Pad 5 v11 影片 2026-12-17：1536x864、AU 90 fps、顯示 40–42 fps、佇列 524→1217KB、捨層 0、峰值 1535KB 溢位重連 session=11；編碼全 tid0，temporal 捨層永不觸發。v12 批次處理佇列 chunk（64KB）、輸出 drain 節流 4ms、音訊 drain 50ms、餵幀等待 4ms 切片，佇列深時降 render（18→33/100ms，解碼鏈不動），捨層改 LoadShedder latch 到 keyframe（Dot v11 建議），狀態列加輸出 fps/tid峰值。v10：v9 實機聲音正常但影像第一幀後丟幀：餵幀等待 8ms→120ms、佇列過期上限 1.5MB、溢位清 TS/ADTS 半包、畫面停滯 watchdog；v9 接收/解碼分離佇列修偶爾卡頓、錄影加重，狀態列加佇列/溢位判讀；v8 修 r85 Pad 重連黑閃迴圈：render 上限約 60 fps、等 keyframe 放寬 4 秒、重連保留上一幀；v7 加聲音；v6 實機影像正常但音訊沒進來，v7 音訊解碼跨 session 保留、404 fallback 30 秒自動重試 /stream.ts、零音訊封包最多重連 2 次重觸發 cmd43，狀態列分段判讀音訊卡在哪一段）：USB-C 資料線
直連，眼鏡 r83+ 以 CDC-NCM（192.168.3.1）送 MPEG-TS
（H.265 + AAC-LC 8 kHz mono 麥克風聲音，`/stream.ts`），
MediaCodec 低延遲硬解影音、AudioTrack 低延遲播放。舊韌體
無 `/stream.ts`（HTTP 404）自動退回裸 Annex-B H.265
`/stream.h265` 無聲畫面，狀態列明示，按重新連線重試聲音
路徑。兩條路徑：系統乙太網路有 192.168.3.x 位址時綁
Ethernet transport 走 socket；否則 app 用 USB host API
claim NCM 介面自己講 NTB16 + ARP/IPv4/TCP（Pad 5 等 kernel
不建可用網路介面的機型，診斷實證 ENUM_OK_NCM_NO_NET_IFACE；
Pad 5 v2 已實機確認可播、延遲正常）。HUD 需眼鏡 r113+，單一 viewer。
Lite+ 有麥克風才有聲音，Lite 無麥克風沒聲屬正常。

Android viewer v19 (record picture+HUD at native resolution: control-bar REC starts immediately at the current stream's native size -- 1536x864 in 864p mode, 1920x1080 in 1080p, 1280x720 in 720p -- still 30 fps with bit rate scaled by pixels (~11.5/18/8 Mbps), H.264+AAC MP4 under Movies/CX10, no waiting for arm/keyframe/reconnect, 1920x1080 if pressed before link-up, black+HUD while disarmed, no segmenting on mid-recording mode change (next recording uses the new native size), encoder refusal of a native size falls back to 720p and says so, UI not recorded; candidate, not hardware-confirmed. v18 was the same recording fixed at 1280x720. v15-v17 muxed raw H.265+AAC without HUD from a keyframe and are replaced by v18. v14 (goggles-matched HUD + Trick Score + hidden debug: v13 worked on hardware but size/font/shading differed from the goggles and Trick Score was missing; v14 uses the goggles canopy font atlas and canopy projection (1200x620, 0.26 rad yaw, 3.4 degree slant, wedge alpha 0.66/0.34/0.11/0, no halo on panel text) and draws Trick Score like the goggles view_tricks (popup/combo ring/flight card, 4-diagonal outline + tier glow), needing goggles r115 packet v2 for trick state; v1 packets from older firmware still draw HUD only. UI is now a status pill top-left; tap it for the control bar (record/HUD/BF/debug/reconnect, auto-hides after 6 s), debug panel hidden by default via long-press on the pill or the debug button. Flight-card labels stay English NEW BEST/BEST COMBO/BEST TRICK because the canopy glyph subset lacks the Chinese characters. Candidate, not hardware-confirmed. v13 tablet-drawn HUD: the goggles send hud_v1 + Betaflight grid + clock as TS private PID 0x102, r113 source candidate; the app draws canopy/arena panels, status, clock and BF OSD with Canvas at ~10 Hz, scheduled against the rendered frame PTS, HUD/BF buttons bottom-left, BF follows the goggles by default. Old firmware without the HUD PID keeps video/audio and the status line says HUD is waiting, with no reconnect loop. Candidate, not hardware-confirmed. v12 was user-confirmed OK on the Pad 5 on 2026-12-17, audio slightly delayed but acceptable. v12 fixed the Pad 5 v11 video 2026-12-17: 1536x864, AU 90 fps, display 40-42 fps, queue 524->1217 KB, shed 0, overflow at 1535 KB peak, session=11; the encoder marks every AU tid 0 so temporal shedding never fired. v12 batches queued chunks (64 KB), throttles output drain to 4 ms and audio drain to 50 ms, waits for input buffers in 4 ms slices, sheds render load while the queue is deep (18->33/100 ms, decode chain untouched), latches the temporal-shed ceiling until the next keyframe (Dot v11 review), and shows decoder output fps / max temporal id. v10: v9 hardware sound normal but picture dropped after the first frame; feed wait 8 ms to 120 ms, stale queue bound 1.5 MB, overflow clears TS/ADTS partials, frozen-picture watchdog; v9 receive/decode split queue fixes occasional stutter, worse while recording, queue/overflow in status line; v8 fixes the r85 Pad reconnect black-flash loop: ~60 fps render cap, 4 s keyframe wait, last frame kept across reconnects; v7 with audio; v6 picture was normal on hardware but no audio came in, v7 keeps the audio decoder across sessions, retries /stream.ts 30 s after a 404 fallback, reconnects at most twice on zero audio packets to retrigger cmd43, and names the stalled audio stage in the status line) for the CX10 USB live stream:
MPEG-TS (H.265 + AAC-LC 8 kHz mono microphone audio,
`/stream.ts`, goggles r83+) over CDC-NCM, MediaCodec low-latency
video decode plus AAC decode to a low-latency AudioTrack. Older
firmware without `/stream.ts` (HTTP 404) falls back automatically
to raw Annex-B H.265 `/stream.h265` video-only, stated in the
status line; reconnect retries the audio path. Socket bound to
the Ethernet transport when Android provides a 192.168.3.x
Ethernet network; otherwise the app claims the NCM interfaces
over the USB host API and speaks NTB16 + ARP/IPv4/TCP itself
(Pad 5-class kernels; v2 hardware-confirmed playing on Pad 5).
HUD needs goggles r113+, single viewer. Sound needs a Lite+ microphone; the Lite
has none.

## 安裝與測試（候選，未實機確認）

1. 把 `cx10-usb-stream-android-v19.apk` 傳到手機/平板
   （Xiaomi Pad 5），允許安裝未知來源 app 後安裝（覆蓋舊版，
   versionCode 19）。Android 檔直接交付，不放 DUMP。
2. 眼鏡 r113+ 才有 HUD、r115+ 才有技巧分數（聲音需 r83+；
   舊韌體先測影音/HUD 回歸與「等待 HUD」狀態）：天空端連線有畫面（Lite+ 有
   麥克風），SYSTEM > USB 直播切 ON（預設 OFF）。
3. 關掉 PC/iPhone 端播放器（單一 viewer，佔住會回 503）。
4. USB-C 資料線眼鏡直連，開啟 app，USB 權限對話框點允許，
   平板音量開大、對天空端說話/敲擊。
5. 看狀態列判讀並回報：
   - 「直播中」+ 解析度/Mbps/fps +「聲音 8000Hz 1ch 音訊幀
     增加」：影音成功，揮手/說話對照延遲與同步。
   - HUD「繪製中 seq=… age=…ms」且左右面板/時鐘約 10Hz 更新、
     數值/大小/字體/陰影與眼鏡一致：HUD 成功；點左上膠囊開
     控制列可切 HUD ON/OFF、BF 跟隨眼鏡/OFF/ON，長按膠囊
     或按除錯鈕開除錯面板（預設隱藏）。
   - 做技巧：popup 技巧名/+分、combo 環、落地結算卡應與
     眼鏡同步出現（需 r115）；無技巧時不應有殘留。
   - 錄影：飛機不用解鎖，控制列按「● 錄影」應立刻
     `●REC m:ss` 計時（無待命）；錄 1 分鐘按 ■ 停止，狀態
     「錄影已存 Movies/CX10/…（畫面+HUD，含聲音）」，相簿
     播放應有畫面+HUD/技巧/警報、聲音同步、無 UI；錄影中
     直播不應變卡，拔插/切模式不中斷不分段。
   - HUD「等待 HUD（眼鏡需 r113+）」：眼鏡未送 HUD PID，影音
     應照常，不應重連；截圖狀態列回報。
   - 「無聲（眼鏡需 r83+）」：眼鏡韌體太舊，刷 r83+ 後按
     重新連線。
   - 有畫面但音訊幀不增加：天空端未連線、Lite 無麥克風，
     或截圖狀態列回報。
   - 「找不到 CX10」：線材/角色/眼鏡未開機，狀態列會列目前
     USB 裝置 VID:PID。
   - 「NCM 連線中 ARP/SYN」卡住：截圖狀態列（含 NTB in/out）。
   - HTTP 503：viewer 被佔，關其他播放器後按重新連線。
   - TCP 已連但等 keyframe：天空端未連線或眼鏡無畫面。

## 設計

- 純 Java、無 androidx、無 Gradle：`build-apk.sh` 用 javac + d8 +
  aapt2 + apksigner 建置（JDK 17、SDK platform/build-tools 34），
  建置前先跑 Annex-B 解析器 host 測試。
- `AnnexBParser`：增量切 NAL、以 AUD/first-slice 組 access unit、
  參數集變更通知；host 測試涵蓋跨 chunk 邊界、雙 slice AU、
  垃圾前綴 resync、3-byte start code。
- 低延遲：到達時間當 PTS（不用猜的 fps 排程）、
  `KEY_LOW_LATENCY`（Android 11+）、輸出只呈現最新幀；
  餵幀前先 drain 解碼器輸出並短等 input buffer（v3 零等待
  丟幀後等 keyframe，GOP 長就卡第一幀、聲音照常）；丟 AU
  後等 keyframe 但上限 1.5 秒，逾時自動重連取新 keyframe，
  狀態列明示「等 keyframe（已丟棄 N 幀）」。TS payload 同
  一次 feed 內同 PID 合併交付，不再每 184-byte packet 讓
  Annex-B parser 重掃整個待組 AU。
- `TSDemuxer` + `AdtsParser`：MPEG-TS 解封裝（video PID
  0x100 / audio PID 0x101 / HUD PID 0x102）與 ADTS AAC 解析
  （去頭、csd-0 由 header 推導、格式變更重啟解碼器），
  host 測試 `TsAudioTest` 涵蓋跨 chunk、adaptation stuffing、
  垃圾 resync、CRC header、半幀等待；另以 ffmpeg 產生的真實
  HEVC+AAC 8 kHz TS 驗證 60 AU / 17 音訊幀還原。
- 聲音低延遲：AAC MediaCodec + `PERFORMANCE_MODE_LOW_LATENCY`
  AudioTrack（約 250 ms 緩衝上限），解碼忙丟 128 ms 幀、
  AudioTrack 緩衝滿就 flush 重同步，不讓聲音延遲累積
  （環境音，低延遲優先於影音同步精度）。
- `Ncm` + `TcpClient`：NTB16 framing 與最小 ARP/IPv4/TCP
  client，純 Java、host 測試（`NcmTcpTest`）涵蓋 NTB
  往返/padding/多 datagram/畸形拒絕與 TCP 重傳/gap/RST/FIN。
  靜態 192.168.3.210 避開眼鏡 DHCP 池；結束切 alt 0 重置，
  插拔自動重連。
- HUD：`HudData` 解析 CX10HUD1 封包 v1/v2（v2 加 trick
  section）與 hud_v1（current + legacy fallback）、arena、
  grid、clock；`CanopyFont` 解析眼鏡 canopy 字型 atlas
  （assets/canopy-font.kuf.gz，與 PC 合成工具同一資產）；
  `HudOverlayView` 在
  MediaCodec SurfaceView 上方以 Canvas 繪製，不碰 codec surface，
  只 invalidate overlay。影像改用 TS PTS 餵 codec，HUD 依已顯示
  幀 PTS 排程，700ms 未到也繪製避免 PTS 異常時永遠無 HUD；
  2.5 秒無新包清除。BF glyph atlas 與眼鏡/PC 工具相同。
  host 測試 `HudPacketTest` 涵蓋封包、arena、grid、TS HUD PES
  分割/順序/PTS、半包丟棄。
- 網路 socket 只在乙太網路有 192.168.3.x 位址時使用並綁
  `TRANSPORT_ETHERNET`，避免流量走 WiFi 或誤抓其他網段。

## 未驗證

- Pad 5 已實證枚舉正常但 kernel 不建網路介面
  （ENUM_OK_NCM_NO_NET_IFACE），v2 app 講 NCM 已實機確認可播、
  延遲正常（使用者 2026-12-16 回報）；v3 實機聲音正常但
  影像卡第一幀；v4 影像修復、影音同步、重插恢復、長時間
  穩定性未實機驗證。
- 其他 Android 機型（廠商 kernel 差異大）。
