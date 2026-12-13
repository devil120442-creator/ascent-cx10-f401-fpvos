# lou-base r36（2026-12-13）

基底 r35。回復保留 `cx10-install-lou-base-r23.exe`。
使用者實機回報：r35 SCREEN 一樣卡、實時畫面也卡，並傳回 log
`cx10-record-force-v2-20261213-231042.log`。

## log 判讀（實機證據）

1536x864 SCREEN 錄影，每秒診斷行：

- `encoded=9~12`（目標 30fps，實際約 10fps）
- `compose_ms=71~96 / CPU 48~63`（牆鐘/CPU），max 120~181ms
- `encode_ms=9~11`：Wave5 編碼器正常，不是瓶頸
- `hud_px≈140k`、`busy_dropped` 每秒累計約 +90~130（120fps 來源）
- `auto-record: video link lost` 反覆出現：實時路徑被拖垮
- saved frames=196、duration 19.3s；FPV 模式完全正常

## 原因及解法

### 原因 1（主因，程式碼證實）：解碼 buffer 被 pin 住不放

解碼器只有 3 張 whole-picture buffer。r35 的 `wait_frame()` 用複製
回傳 `latest_`，`latest_` 仍持有同一張 buffer 的 reference，所以
compose 後的 `frame.reset()` 其實什麼都沒還回去——buffer 一路被
pin 到 encode 結束（約 90ms）；兩幀之間 `latest_` 又持續 pin 住
最新幀。顯示佔 1 張、錄影佔 1 張，解碼只剩 1 張在 120fps 下
輪轉，實時畫面卡、圖傳被判 lost。

解法：`wait_frame()` 改 move 取走 `latest_`；compose 拆三段
（copy-in → 立即釋放解碼 buffer → blend → write-out），pin 時間
只剩 copy-in；`feed()` 改 15fps 節流，未到期的幀在解碼 thread
直接丟棄（計 `paced_dropped`）、不 pin 任何 buffer，到期第一幀
才接受並立即 compose。

### 原因 2：全解析度 compose 的 uncached 流量 + 雙核 CPU 佔用

CX10 是雙核 A53。1536x864 全幀 compose 每幀搬約 4MB uncached
記憶體（解碼讀 2MB + dumb buffer 寫 2MB），CPU 48~63ms × 約
11fps 已佔半顆核以上，nice 0 時與解碼/顯示搶 CPU，牆鐘被拉到
71~96ms。

解法：大來源改半解析度錄影（1536x864 → 768x432、1920x1080 →
960x540；小來源維持原尺寸，FPV 來源維持全畫質）：每隔一列循序
複製進 cached row buffer 再水平 pair-average，uncached 流量降到
約 1.5MB/幀，HUD blend 清單約變 1/4。上限改可持續的 15fps
（encoder 同步 15fps）；錄影 thread nice 5（r34 nice 10 曾把牆鐘
拉長一倍，不重蹈）；每幀 55ms duty cycle，compose+encode 提早
完成也 sleep 補滿（期間 busy 保持、feed 丟幀不 pin），保證
解碼/顯示每幀都有 CPU 空檔。原則：實時優先不卡，其次錄影連續；
代價是 SCREEN 檔案為 768x432@15fps。

### 原因 3：HUD rebuild 在 pin 期間執行、且算進 compose_ms

r35 rebuild 每 250ms 在 `mutex_` 內複製整個 1920x1080 overlay
（約 8.3MB）再全掃，且發生在已取幀、pin 住 buffer 之後，
`compose_ms` 也混入這段成本，無法判讀 80ms 去向。

解法：rebuild 移到取幀之前執行（永遠不在 pin 期間），只快照
輸出實際取樣的 overlay 列、以輸出解析度建清單；log 新增分段
計時 `copy_ms`（即 pin 時間）/`blend_ms`/`write_ms`/`rebuild_ms`
與 `paced_dropped`，既有欄位全保留（注意 `compose_ms` 自 r36 起
不含 rebuild）。

GE2D compose 未重啟（r21 實機產出無 HUD，無新證據不盲目重啟）。
kernel/DTB/radio 不變（DTB 與 r30–r35 相同 `f27d6a60…21a`）。

## 交付

- `analysis/lou-base/fpvos-cx10-lou-base-r36.fwu` 21,517,388
  SHA-256 `a8a4503f60f9c391a24057d8e38c833febbe3934324ebed3b26ff166736675e5`
- `upstream-integration/cx10-install-lou-base-r36.exe`
  SHA-256 `d2e8c3d4f5dc528cd32e6a0b3dde22a97eb80b28b13b87f149de054ea827b445`
- `upstream-integration/cx10-install-lou-base-r36-en.exe`
  (English version)
  SHA-256 `b843b2ae09a1c7ec6193682d32aeedb9f341260570bfa79f4d4b64eea6e7b541`
- zh runtime 8,339,456（aarch64-linux-gnu gcc 正規重編，
  KG_REV `ac54934-zh-r36`，RUNTIME_BUILD_OK，
  SHA-256 `7294bb0b313281098b60a7b890ef96533c2b3071b4120a576a1a3c6b08629ccc`）
- go vet 中/英 + go test 中/英 PASS（build-r36.sh 內含）
- 打包 `analysis/lou-base/make-lou-base-r36.py`；exe
  `upstream-integration/cx10-install-lou-base-pc-src/build-r36.sh`

## 驗證（未實機確認，不宣稱已修好）

1. 刷 r36，等背光 10–20 秒判顏色，圖傳連線。
2. SCREEN 錄 30 秒：實時畫面應不再卡、不再反覆 video link lost；
   相簿檔案應為 768x432、連續約 15fps（HUD 數字 4Hz 更新屬預期）。
3. log 預期：`encoded≈15`、`compose_ms` 大幅下降（copy/blend/
   write 分段可讀）、`paced_dropped` 每秒約 +105（120fps 來源）、
   `busy_dropped` 只在 compose/encode/duty 期間累計。仍卡傳
   record-force log 看分段欄位；異常刷回 r23。
