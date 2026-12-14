# Lite+ 原廠音訊回傳錄影 → fpvOS lou-base 可行性研究（2026-12-14）

使用者陳述：原廠可從 Lite+ 回傳聲音進錄像。本文件只做分析，未刷機、未改版。
證據來源：stock 18.21.17 提取（`analysis/stock-usrdata/`、`analysis/stock-userapp/`）、
kestrel-gnd 原始碼（`~/workspace/kestrel-gnd-src/`）、Open8030-ref。

## 結論先講

- **原廠音訊鏈確實存在且完整**（地面端證據充足，見下）。不是眼鏡麥克風，是天空端回傳。
- **fpvOS 現況：整條鏈每一環都沒接**——天空端 kestrel-air 不採集/不編碼/不送，
  地面端 kestrel-gnd 不接收/不解碼，DVR muxer 無音軌。不是開開關。
- 分兩條路，難度差很多：
  - **路 A（stock 天空端 + stock bb_demo radio + lou-base 眼鏡）**：音訊封包可能已在鏈路上，
    只差地面端接收+解碼+混音。**成功可能性：中**，前提是先抓包證實封包存在與格式。
  - **路 B（fpvOS 天空端 Open8030/kestrel-air）**：天空端要從零做麥克風採集+編碼+傳輸，
    地面端同路 A。**成功可能性：低～中，研究級**，且 Lite+ 麥克風在 fpvOS DT/驅動下
    是否可用完全未驗證。

## 原廠音訊鏈（stock 地面端證據）

`analysis/stock-usrdata/fpv/ar_ldy_gnd`（原廠地面主程式）strings 直接證明：

- 錄影帶音訊開關：`create new record file, ..., au_en=%d(%d), ...`、`audio_rec_is_en`、
  `fpv_record_audio_enable`、`is_audio_en`、`lg_audio_en`
- 傳輸格式 **G.726**：`AUDIO_FORMAT_G726_8K_16BIT_24kbps_MONO`、`fpv_audio_stream.c`、
  `audio_g726dec.c`、`fpv_audio_g726_soft_re_enc`、`data_g726_in/len`、`PT_G726`、
  `MEDIA_G726_16K/24K/32K/40K`。即天空端送 G.726 ADPCM（8kHz mono，24kbps 為已知格式之一），
  地面端軟解碼成 PCM。
- 落檔格式 **AAC**：`audio_pcm2aac_enc`、`audio_pcmtoaac.c`、`fpv_audio_soft_re_enc`
  （註解 `pcm fast than aac` 是同步處理）、`warning!!!, audio mp4 pts err...`（音訊 PTS 對齊）、
  `: at.aac`。即 PCM 軟編碼 AAC 後與 HEVC 一起 mux 進 MP4。
  另有 `AUDIO_FORMAT_AAC_48K_16BIT_MONO`、`AUDIO_FORMAT_AAC_8K_16BIT_16kbps_MONO` 兩種格式列舉，
  實際用哪種未定（需原廠錄影檔確認）。
- 啟用控制：`fpv_video_set_audio_send_enable`、`uav_ar_audio_enable/disable, cur=%d`——
  地面端有「叫天空端送音訊」的控制點。**這是關鍵未知**：音訊是天空端主動送，
  還是地面端下命令才送；若要下命令，命令在 sky 協定哪個欄位未知。
- 函式庫：stock rootfs 有 `usr/lib/libaac_codec.so`、`usr/lib/libmpi_aaccodec.so`、
  `usr/lib/libar_g711.so`（userapp0-listing.txt）；`ar_fpv_mp_service` 連 `libar_g711.so`。
  G.711 也在，但錄影路徑證據指向 G.726。
- libmpp_service.so 有 acodec/i2s/AO（audio out）字串——SoC 有音訊硬體路徑，
  但 CX10 眼鏡本身無麥克風證據（與先前結論一致），這是天空端回傳、非眼鏡採集。
- bb_config_gnd.json 無任何 audio 欄位：**音訊不是 radio 層設定，是應用層封包**，
  bb_demo/Open8030 只負責搬運 port 封包，本身不懂音訊。

## fpvOS 現況：鏈斷在哪

1. **天空端（kestrel-air）**：無麥克風採集、無 G.726/AAC 編碼、無音訊送出。
   Open8030-ref 全樹 grep audio 無結果——radio 韌體不傳音訊（也不需要，應用層的事）。
2. **地面接收（kestrel-gnd radio/）**：只開 video port 3 與 telemetry/control port 2
   （`ar8030_link_bb.cpp` 註解：stock 抓包 video port3、telemetry port2）。
   video stream 內的 side-channel 封包（首 byte 0x80，RTP-like）除每 slice 的
   metadata header 外**一律丟棄**（`ar8030_link_video.cpp` emit_nal）。
   若原廠音訊走 video side-channel 或另一個 bb port，現在都被丟/沒開。
   streams.hpp 只有 FcFeed（0x02 MSP）與 ImuFeed（SEI）兩條側通道，無 audio feed。
3. **sky 協定**：SET_CONFIG 59-byte body 已知欄位無 audio enable
   （`ar8030_sky.hpp`；未識別 byte 保留 stock 值——所以 handshake 可能已原樣帶著
   stock 的 audio 相關 byte，但沒人知道是哪個、值對不對）。
4. **DVR muxer**：`dvr/` 全目錄無 audio（唯一命中是 export 要求
   "native HEVC recording without audio"）。third_party/minimp4.h 本身支援音軌
   （soun/AAC object type），但 writer/stream_recorder 沒接；fMP4 分段+fsync 的
   斷電保護邏輯也要擴到音軌。gallery 匯出/HUD 合成/PC 工具也都要跟著處理音軌
   （至少不能弄丟）。

## 需逆向什麼（依順序）

1. **原廠錄影檔音軌格式**（最便宜）：ffprobe 一支原廠錄的 MP4——AAC profile、
   sample rate、channels、bitrate、音軌起始 offset（同步方式）。定落檔目標格式。
2. **音訊封包在哪**：stock 天空端 + lou-base 眼鏡 stock bb_demo 模式下抓
   bb port 流量——有沒有未知 port 的封包、或 video side-channel 裡非 metadata
   的 0x80 封包；封包大小/節奏是否符合 G.726 24kbps（=3KB/s，如 20ms 一包約 60 bytes）。
3. **啟用命令**：若抓不到封包，代表要地面端先下 enable。需對照 stock 地面端行為
   （`fpv_video_set_audio_send_enable` 的呼叫路徑/sky 欄位），或逐一試 SET_CONFIG
   未識別 byte（有風險：寫錯欄位可能改到別的設定，sky_cfg 已有 CAM_STANDBY 前例）。
4. **G.726 參數**：bps（16/24/32/40K）、打包方式（每包 samples 數、有無 header/PTS）。
   G.726 解碼本身是標準演算法，可用現成實作，不必逆向。
5. **同步**：音訊封包有無時間戳；無則以到達時間對 video capture stamp 對齊，
   原廠 `audio mp4 pts err` 警告顯示原廠也是用 base_time 對齊、會漂移要修正。

## 最小驗證步驟（stop-loss，任一步失敗就停）

1. 使用者提供一支**原廠錄影 MP4**（stock 眼鏡或 stock 模式錄的，含聲音）→ ffprobe 分析。
   同時確認：錄影時天空端是 stock 韌體、眼鏡選單有無「錄音」開關（原廠內建選項先查）。
2. lou-base 切 stock bb_demo + stock 天空端，地面端加**唯讀抓包**（log 未知 port/
   side-channel 封包的長度與節奏，不改行為）→ 確認 G.726 封包是否存在。
   - 有封包 → 路 A 成立：寫 G.726 解碼 + AAC 編碼（或先存 WAV 驗證聽得到）→ 再接 DVR 音軌。
   - 無封包 → 卡在啟用命令，評估逆向 sky 欄位的成本再決定。
3. 路 B（fpvOS 天空端）另案：先確認 Lite+ 麥克風硬體（codec 型號、I2S/PDM、
   fpvOS air DT 有無節點），這步沒過不談後面。

## 成本與風險

- 路 A 地面端工程：接收 feed + G.726 解碼（標準、輕量）+ AAC 軟編碼
  （8kHz mono 16kbps 或 48kHz，A53 負載小，與 SCREEN 合成量級完全不同）+
  DVR fMP4 音軌 + 匯出/PC 工具保留音軌。中等工程，主要不確定性在抓包結果。
- 同步漂移、斷電保護（fMP4 音軌 fragment）、無音訊時檔案相容（舊播放器）都要處理。
- 路 B 額外：天空端麥克風驅動/採集/編碼/傳輸全新建，且 Open8030 模式下
  頻寬要分 24kbps 給音訊（相對 26Mbps 可忽略），但天空端 CPU/即時性未驗證。

## 未驗證/未知（不要當事實）

- Lite+ 麥克風規格、原廠錄影實際 AAC 參數、音訊封包所在 port/格式、
  enable 命令欄位、stock 天空端在 fpvOS 眼鏡 stock 模式下是否主動送音訊。
- 本文件未查天空端 stock 韌體內部（只有 .img，未提取分析 sky app）。
