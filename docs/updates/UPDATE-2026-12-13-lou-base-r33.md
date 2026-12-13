# lou-base r33（2026-12-13）

基底 r32。回復保留 `cx10-install-lou-base-r23.exe`。
使用者實機回報：r32 SCREEN 變成 1~2 秒才錄一幀；並問目前是否
包含錄製聲音。

## 原因及解法

### SCREEN 1~2 秒一幀

先查時間基準（懷疑 `dec_end_ts` 單位不符）：證實無誤。兩條 live
路徑都填 CLOCK_MONOTONIC 微秒——V4L2 路徑
`hal/v4l2/vdec_v4l2.cpp` `frame->dec_end_ts = now_us()`
（`clock_gettime(CLOCK_MONOTONIC)`，秒×1e6+奈秒/1000）；strips 路徑
`hal/artosyn/wave5_strips.cpp` `dec_end_ts = done`，`done` 來自
`get_time_us()`（`base/time_util.h`，同為微秒）。r32 的 30fps 節流
`>=33333` 單位正確，不是這次的原因。

真正瓶頸在 session 迴圈本身（程式碼判讀，未實機證實是哪一段佔
大頭，見下方診斷 log）：每一編碼幀都把 HUD overlay 複製進 DRM
dumb buffer（uncached/write-combining 記憶體），再由
`cpu_compose_yuv_hud` 逐像素把整個 surface 掃回來找非透明像素
——每幀數 MB 的 uncached 讀取，跑在 nice 10 的錄影 thread 上。
GE2D 硬體 compose 是原有路徑，但 r21 實機證實在 CX10 產出無 HUD
而停用，不重啟。

解法：overlay 不再進 dumb buffer。overlay 變更時從 cached RAM
列出非透明 HUD 像素清單（最近鄰縮放到錄影解析度），每幀只稀疏
混合這些像素（新 `cpu_compose_yuv_hud_sparse`），YUV 複製不變。
另加每秒診斷 log，可判讀剩餘成本落在哪一段：

```
screen-record: 1s fed=… dropped=… encoded=… compose_ms=牆鐘/執行緒CPU max=… encode_ms=牆鐘/執行緒CPU max=… dec_delta_us=… hud_px=…
```

牆鐘≫CPU 表示被 nice 10 搶佔；compose CPU 高表示複製/混合仍重；
encode 高表示 Wave5 encoder 等待；fed 低表示解碼餵幀本身慢；
`dec_delta_us` 為 `dec_end_ts` 原始步進（60fps 來源節流後約
33333）。

kernel/DTB/radio 不變（DTB 與 r30–r32 相同）。

### 錄製聲音：目前沒有，FPV 與 SCREEN 都無音軌

先查原有功能：fpvOS DVR 原生不錄音，沒有錄音選項可開。

- FPV（`dvr/stream_recorder.cpp`）：天空端 HEVC 串流直接寫入，
  `mp4_h26x_write_init` 只建一條視訊軌，另有 telemetry sidecar；
  無音訊軌、無音訊解碼/編碼程式碼。
- SCREEN（`dvr/ascent_export_writer.hpp`）：同樣只建一條 HEVC
  視訊軌。
- 整個 kestrel-gnd 搜尋 audio/mic/ALSA/AAC：只有匯出端要求
  「native HEVC recording without audio」（`dvr/export_source.cpp`
  斷言 track_count==1），與 minimp4 函式庫本身的未使用音訊支援。
- CX10 DTB 無 sound/I2S/codec 節點，無麥克風/音訊路徑證據；
  ar_libre/天空端串流處理也無音訊通道。

所以不是「原有支援但 CX10 未啟用」，無法在 r33 一併啟用。要錄音
需先證實天空端是否送音訊（原廠錄影是否有聲音可判讀），再新增
音訊來源、AAC 編碼、MP4 音軌與影音同步，屬新功能研究。

## 交付

- `analysis/lou-base/fpvos-cx10-lou-base-r33.fwu` 21,513,399
  SHA-256 `a6611bbe…624`
- `upstream-integration/cx10-install-lou-base-r33.exe` 27,332,096
  SHA-256 `82ccfa35…3e8`
- `upstream-integration/cx10-install-lou-base-r33-en.exe`
  (English version) 27,332,096 SHA-256 `9dbb7400…115`
- zh runtime 8,335,360（aarch64-linux-gnu gcc 13.3 正規重編，
  SHA-256 `63e526d5…a64`）；DTB 與 r30–r32 相同 `f27d6a60…21a`
- go vet 中/英 + go test 中/英 PASS（build-r33.sh 內含）
- 打包 `analysis/lou-base/make-lou-base-r33.py`；exe
  `upstream-integration/cx10-install-lou-base-pc-src/build-r33.sh`

## 驗證（未實機確認）

1. 刷 r33，等背光 10–20 秒判顏色，圖傳連線。
2. SCREEN 解鎖錄 30 秒、上鎖後相簿播放應連續完整（約 30fps）；
   FPV 各測一次。
3. log 預期：每秒 `screen-record: 1s … encoded≈30`、
   `saved … frames≈900 duration_us≈30M`。仍慢：跑
   `cx10-record-force-v2.exe` 傳回 log，看 1s 行的
   compose/encode/fed 哪一項異常。異常刷回 r23。
