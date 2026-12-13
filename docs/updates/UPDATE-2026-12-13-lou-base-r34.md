# lou-base r34（2026-12-13）

基底 r33。回復保留 `cx10-install-lou-base-r23.exe`。
使用者實機回報：r33 SCREEN 錄出來的還是卡、連飛機實時畫面也卡，
切 FPV 模式完全正常；問是否處理器（A53）不行。

## 結論先講：不是 A53 不行

- 解碼（Wave5）、編碼（Wave5 HEVC）、顯示（VO/BT.1120→GM8827C→
  面板）、圖傳（AR8030）都是硬體，A53 只做控制與 SCREEN 模式的
  CPU compose（YUV 複製 + HUD 混合）。
- FPV 模式完全正常就是證據：同一顆 A53、同一條解碼/顯示/圖傳/
  儲存路徑都沒問題，卡頓只在 SCREEN 多出來的 CPU compose 路徑，
  而且實時畫面一起卡，指向 compose 路徑「擋住」了其他 thread，
  不是單純算力不足。
- 原廠/VRX 用 GE2D 硬體 compose（零 CPU），但 CX10 的 GE2D 在
  r21 實機產出無 HUD 已停用，本版不重啟 GE2D，改把 CPU 路徑的
  無謂工作拿掉。

## 原因及解法

### 原因 1（主因）：每幀在共用 mutex 內複製整個 HUD overlay

HUD 以顯示速率 damage，`overlay_version_` 幾乎每幀都變。r33 的
session 迴圈每一編碼幀（30fps）都在 `mutex_` 內把整個
1920x1080 overlay（約 8.3MB）複製成 snapshot，再掃 w×h 重建
hud_pixels（且每像素一次 64-bit 除法，864p 約 130 萬次/幀）。
同一個 `mutex_` 被 UI thread 的 `overlay_damage()`（每次
presentation）與解碼 `feed()` 共用，而錄影 thread 是 nice 10：
低優先權 thread 持有 mutex 做大複製，實時顯示/解碼排隊等它
（優先權反轉），所以錄影與實時畫面一起卡。

解法：HUD snapshot 複製 + hud_pixels 重建節流至多每 250ms 一次
（首幀立即），x 座標映射改預先算好的查表（不再每像素除法）。
代價明講：錄影裡的 HUD 更新率變 4Hz（數字每 0.25 秒跳一次），
實時畫面 HUD 不受影響。

### 原因 2：每幀 mmap/munmap 解碼畫面

`cpu_compose_yuv_hud_sparse` 每幀 mmap decoder 的 prime_fd、用完
munmap；munmap 的 TLB shootdown IPI 會打擾其他核心（解碼/顯示）
每秒 30 次。加上 YUV 全幀複製進 uncached dumb buffer（864p 約
2MB 讀 + 2MB 寫/幀，這部分保留，是編碼器輸入格式所需）。

解法：session 內以 `(buf_epoch, prime_fd)` 為 key 快取 mapping
（prime_fd 號碼只在同一 epoch 內唯一，見 `hal/picture.hpp`；
epoch 變更即清快取），每個 entry `dup` 一份 fd 防 buffer 被
釋放，session 結束才 munmap。compose 新增接受已 map 指標的
`cpu_compose_yuv_hud_sparse_mapped`，dma-buf sync ioctl 每幀保留。

### 原因 3（查證後修正）：nice 並未降整個 process

原懷疑 `setpriority(PRIO_PROCESS, 0, 10)` 的 who=0 是整個
process。實測 Linux 語意（本機 C 程式驗證）：who=0 只影響呼叫
的 thread，其他 thread nice 不變——整個 kestrel 從未被降優先權。
r34 仍改成明確以 `syscall(SYS_gettid)` 指定錄影 thread，讓意圖
無歧義；行為不變，這項不是修復本身，真正擋住實時畫面的是
原因 1 的 mutex 優先權反轉。

### 診斷 log

保留 r33 每秒診斷 log，新增 `hud_rebuild` 計數（預期 ≤4/秒）：

```
screen-record: 1s fed=… dropped=… encoded=… compose_ms=牆鐘/執行緒CPU max=… encode_ms=牆鐘/執行緒CPU max=… dec_delta_us=… hud_px=… hud_rebuild=…
```

kernel/DTB/radio 不變（DTB 與 r30–r33 相同，
`f27d6a60…21a`，make script 內 fdtput 邏輯保留）。

### 若仍不足的下一步（本版先不降）

使用者要流暢，本版不降規。若 r34 實機仍卡，依 log 判讀：
compose CPU 仍高 → 剩下的成本是 YUV 複製進 uncached buffer，
選項是 SCREEN 降 15fps（compose 成本減半，錄影流暢度降）或
降 720p（複製量約減 30%，畫質降）；encode 高 → Wave5 等待，
與 CPU 無關；fed 低 → 解碼餵幀問題。先看 r34 的 1s log 再決定，
不預先犧牲流暢度。

## 交付

- `analysis/lou-base/fpvos-cx10-lou-base-r34.fwu` 21,515,162
  SHA-256 `3b064981098aad80a4a16ca74d849929b5bd33fb18408a2aad7642c6bf3414f6`
- `upstream-integration/cx10-install-lou-base-r34.exe` 27,333,632
  SHA-256 `a18b1f8581e4f7ab703801239ad1ea27a36b641ffc5de20d49f1f50131136d6f`
- `upstream-integration/cx10-install-lou-base-r34-en.exe`
  (English version) 27,333,632
  SHA-256 `4840390cb2f8b68267a885d9a0b3dcac6a9b839ee0cae0fb162e458eff7bc569`
- zh runtime 8,335,360（aarch64-linux-gnu gcc 正規重編，
  KG_REV `ac54934-zh-r34`，RUNTIME_BUILD_OK，
  SHA-256 `b06f3993f70f8ad62447c77eb3946fe922a452fd49157c453e73c516a0b8db33`）；
  DTB 與 r30–r33 相同 `f27d6a60…21a`
- go vet 中/英 + go test 中/英 PASS（build-r34.sh 內含）
- 打包 `analysis/lou-base/make-lou-base-r34.py`；exe
  `upstream-integration/cx10-install-lou-base-pc-src/build-r34.sh`

## 驗證（未實機確認）

1. 刷 r34，等背光 10–20 秒判顏色，圖傳連線。
2. SCREEN 模式錄 30 秒：錄影當下實時畫面應不再卡；停錄後相簿
   播放應連續（約 30fps，HUD 數字 4Hz 更新屬預期）。
3. log 預期：每秒 `screen-record: 1s … encoded≈30 hud_rebuild≤4`、
   `saved … frames≈900 duration_us≈30M`。仍卡：傳回 log，看 1s
   行 compose/encode/fed 哪一項異常，再評估 15fps/720p 取捨。
   異常刷回 r23。
