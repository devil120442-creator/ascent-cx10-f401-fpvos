# lou-base r30（2026-12-13）

基底 r29。回復保留 `cx10-install-lou-base-r23.exe`。
使用者實機 log `cx10-record-force-v2-20261213-205759.log`：SD/按鍵/
圖傳皆正常，強制觸發與實體 REC 都到 `record: toggle ... screen=1`，
之後 `panel: SCREEN recording needs a HEVC encoder (updated firmware)`，
`recording=0`、無檔案；auto-record 同樣被擋。

## 原因及解法

原因（程式碼+二進位證實）：SCREEN 錄影開始前
`hal::find_hevc_encoder()` 掃 `/dev/video0..63` 找 V4L2 M2M
（MPLANE、capture 格式 HEVC）的 encoder 節點，找不到就拒絕。
Wave5 encoder 本身在 lou 的 `wave5.ko` 裡（有
`wave5_vpu_enc_register_device` 等符號），但它是 opt-in：kernel
patch 0013 規定 DT 的 video-codec 節點必須帶
`artosyn,enable-encoder` property 才註冊 encoder 裝置。VRX 的
dts 有設（`&vpu { artosyn,enable-encoder; }`），CX10 的 DTB
`video-codec@a080000` 從來沒設，所以 encoder 節點從未出現，
SCREEN（以及同樣用此 encoder 的 HUD 匯出）永遠被擋。這不是
硬體缺 encoder，也不需要 H.264 fallback：原有路徑就是 HEVC
encoder，只是沒被啟用。FPV 模式（stream copy、不重編碼）不受
影響，本來就可錄。

解法一（主修）：DTB 只加 `artosyn,enable-encoder;` 一個
property（fdtput；打包時斷言 fdtdump diff 只有這一行）。
kernel 不變、codec-memory 與 VRX 相同（0x30000000/256MiB）、
driver 先註冊 decoder 再註冊 encoder，decoder 的
`/dev/video0` 不被搶號（VRX 同樣配置已運作）。

解法二（保險）：runtime 的 `toggle_recording` 在 SCREEN 且
找不到 encoder 時，不再拒絕：自動改錄 FPV 串流、跳 notice
「SCREEN recording needs a HEVC encoder … -- FPV recording
started instead」、log 印 `record: SCREEN encoder=none` 與
fallback 行。REC 與 auto-record 同路徑，一併受惠。順修
auto-record 失敗時仍印「armed, recording started」的誤導 log
（改印 `(not recording)`，成功才印 started）。

r29 全部修復保留（Record 死鍵、S62 不重啟、panel ADC 重試、
四位數編號、眼鏡全域設定、中文選單、SD 最大分割區等）；
rootfs 變更與 r29 相同，僅 runtime 重編 + DTB 一行。

## 交付

- `analysis/lou-base/fpvos-cx10-lou-base-r30.fwu` 21,512,736
  SHA-256 `b704519a…abe`
- `upstream-integration/cx10-install-lou-base-r30.exe` 27,331,584
  SHA-256 `a27760cd…1c8a`
- `upstream-integration/cx10-install-lou-base-r30-en.exe`
  (English version) 27,332,096 SHA-256 `0cc3bc43…1ebf4`
- zh runtime 8,335,360（正規 aarch64 gcc，SHA-256
  `e30e0f0f…368`）；DTB 12,904（SHA-256 `f27d6a60…1a`）
- go vet 中/英 + go test 中/英 PASS（en test 斷言改接受中英
  UI 字串，r29 只跑 zh test；install exe 無 YES/y、單一 log
  含 UART bootlog，沿用既有工具行為）
- 打包 `analysis/lou-base/make-lou-base-r30.py`；exe
  `upstream-integration/cx10-install-lou-base-pc-src/build-r30.sh`

## 驗證（未實機確認）

1. 刷 r30，等背光 10–20 秒判顏色，圖傳連線。
2. DVR 來源 SCREEN：按 REC 錄 30 秒再停，相簿播放（應有 HUD
   燒入、`fpvOS_####_screen.mp4`）。log 應有
   `record: SCREEN encoder=/dev/videoN`。
3. DVR 來源切 FPV：錄 30 秒再停，相簿播放。
4. auto-record 開：解鎖自動錄、上鎖延時停。
5. 順帶 HUD 匯出應一併可用（同一 encoder）。
仍失敗：跑 `cx10-record-force.exe` 傳回 log，看
`record: SCREEN encoder=` 行。異常刷回 r23。
