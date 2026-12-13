# lou-base r35（2026-12-13）

基底 r34。回復保留 `cx10-install-lou-base-r23.exe`。
使用者實機回報：r34 SCREEN 一樣卡、實時畫面也卡，並傳回 log
`cx10-record-force-v2-20261213-225913.log`。

## log 判讀（這次有實機證據）

1536x864 SCREEN 錄影，每秒診斷行：

- `encoded=2`（目標 30fps，實際 2fps）
- `compose_ms=600~870 / CPU 365~412`（牆鐘/CPU），max 到 1139ms
- `encode_ms=8~12`：Wave5 編碼器完全正常，不是瓶頸
- `fed=~100/s dropped=0`：解碼餵幀充足
- `hud_px` 由 140k 跳到 ~449k（畫面 1.33M 像素的 34%）
- `auto-record: video link lost` 反覆出現：實時路徑被拖垮

## 原因及解法

### 原因 1（主因）：44.9 萬 HUD 像素在 uncached 記憶體逐點混合

r33/r34 的 sparse blend 直接在 DRM dumb buffer（uncached）裡對每個
HUD 像素做 read-modify-write，外加每像素每幀做 RGB→YUV 色值轉換與
除法。hud_px 449k 時 compose CPU ~400ms/幀，錄影只剩 2fps。

解法：compose 改 cached RAM staging——解碼畫面先循序複製進 packed
YUV staging buffer，HUD 像素在建表時預算好 YUV+alpha
（`hud_pixel_yuv`），在 cached RAM 混合，最後逐列循序 memcpy 進
dumb buffer。uncached 流量只剩循序複製，不再有逐點 RMW。

### 原因 2：錄影佔住解碼 buffer，實時畫面一起卡

解碼器只有 3 張 whole-picture buffer（wave5_strips count=3）：
顯示佔 1 張，r34 錄影 current + latest_ 再佔 2 張，解碼無 buffer
可用，實時畫面卡頓、圖傳被判 lost。

解法：compose/encode 期間 `feed()` 直接丟幀（計 `busy_dropped`），
不再 pin latest_；解碼幀在 encode 等待前就釋放。

### 原因 3：nice 10 拉長每一幀、overlay 複製拖 UI

log 牆鐘 600~870ms ≫ CPU ~400ms，nice 10 搶佔把每幀（與 buffer
佔用時間）拉長一倍；overlay damage 每個 presentation 在 UI thread
複製進 overlay_ 搶 mutex_。

解法：錄影 thread nice 回 0（實時保護改由 busy 丟幀 + 下項負責）；
overlay damage 複製節流 4Hz（錄影 HUD 本來就是 4Hz）。

30fps 上限與原生解析度保留，未降規。若 r35 仍卡，1s log 新增
`busy_dropped`，看 compose_ms 是否降到 <33ms；仍高再降 15fps/720p。

kernel/DTB/radio 不變（DTB 與 r30–r34 相同 `f27d6a60…21a`）。

## 交付

- `analysis/lou-base/fpvos-cx10-lou-base-r35.fwu` 21,514,659
  SHA-256 `ff73f1f1c4ef0a80e27d7c85de6385178849704354f6f72e03c7b2ccf65359eb`
- `upstream-integration/cx10-install-lou-base-r35.exe`
  SHA-256 `0c5819f45728da76c3e3d6296e10489f085cbad6646990fbff15e212b9a6a9b6`
- `upstream-integration/cx10-install-lou-base-r35-en.exe`
  (English version)
  SHA-256 `e873a2052cc99d54a2aecb4032552b1c9b0d5dffdc17230d63284cd1b768d101`
- zh runtime 8,335,360（aarch64-linux-gnu gcc 正規重編，
  KG_REV `ac54934-zh-r35`，RUNTIME_BUILD_OK，
  SHA-256 `0cb85a6956b942b7cf466f29b67cb5567d075c5bb144a0fdf08f51e9a719566f`）
- go vet 中/英 + go test 中/英 PASS（build-r35.sh 內含）
- 打包 `analysis/lou-base/make-lou-base-r35.py`；exe
  `upstream-integration/cx10-install-lou-base-pc-src/build-r35.sh`

## 驗證（未實機確認）

1. 刷 r35，等背光 10–20 秒判顏色，圖傳連線。
2. SCREEN 錄 30 秒：實時畫面應不再卡，相簿播放應連續約 30fps
   （HUD 數字 4Hz 更新屬預期）。
3. log 預期：`encoded≈30 compose_ms` 大幅下降、`busy_dropped`
   只在 compose 期間累計。仍卡傳 record-force log；異常刷回 r23。
