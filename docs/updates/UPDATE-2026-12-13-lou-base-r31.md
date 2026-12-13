# lou-base r31（2026-12-13）

基底 r30。回復保留 `cx10-install-lou-base-r23.exe`。
使用者實機回報：解鎖有顯示正在錄影，但相簿裡只有解鎖那一瞬間；
HUD 左邊 VRX 溫度沒顯示。

## 原因及解法

### 解鎖只錄到瞬間

原因（程式碼判讀，無實機 log，未證實是哪一條）：三條路徑都會造成
「顯示錄影、檔案只有瞬間」且原本 log 分不出來——

1. auto-record 停止條件太敏感：MSP_STATUS 逾時 2 秒後 arm 狀態退回
   OSD 刮取推測，一個瞬間的 disarm 字（Record Delay=0 時）就立刻停錄。
2. SCREEN 在解鎖當下就以第一張解碼幀的解析度開 encoder；解鎖會
   重新協商功率/模式，解析度隨即改變，檔案立刻結束，後續重啟若
   失敗整段飛行就只剩瞬間檔。
3. SCREEN feed 停滯時無限靜默等待到按停，檔案只有已編碼的幾幀，
   log 沒有任何說明。

解法：

- disarm 必須持續 2 秒才算數（去抖），之後才套用使用者設定的
  Record Delay；arm 轉換全部 log（`auto-record: arm=…`、
  `disarm seen, confirming for 2s`）。
- SCREEN 建檔前等同一解析度維持 400ms（上限 5 秒），解鎖瞬間的
  模式切換不再產生瞬間檔；解析度改變 log 帶前後尺寸與幀數。
- SCREEN 等幀每 3 秒 log `waiting for decoded frames
  fed=… dropped=… encoded=…`，存檔 log 帶 frames/fed/dropped，
  短檔可由 log 判讀。首幀 duration 不再用絕對 pts。
- SCREEN 剛啟動就死掉時，不再在 FPV fallback 啟動前清掉
  auto-record 狀態（fallback 錄影上鎖能正常停）。

### VRX 溫度沒顯示

先查原有功能：有。HUD 左邊 `VRX nnC` 讀 `ar9311_temp` hwmon 的
`temp1_input`（SoC 溫度），VRX/P1 在 inittab `modprobe
ar9311_temp`。CX10 的 DTB 已有 `temperature@a108000 status=okay`、
lou rootfs 也帶 `updates/ar9311_temp.ko`，但從來沒有任何地方載入
它，hwmon 不出現，HUD 一直顯示 `VRX --C`——不正常，是漏載模組。

解法：`ar9311-media-start` 加 `modprobe ar9311_temp`（失敗不擋
開機，log 印溫度值）。不加 vin-channel（該路徑先前黑屏；供電維持
userspace scheme B，溫度 driver 無 vin 時只啟用溫度引擎，不碰
ADC 採樣）。runtime log `vrx-temp: … mC` 一次，找不到每 60 秒
 log 一次 unavailable。

r30 全部修復保留（DTB `artosyn,enable-encoder` 與 r30 相同
SHA-256、SCREEN 無 encoder 退 FPV、Record 死鍵、S62 不重啟、
panel ADC 重試、四位數編號、眼鏡全域設定、中文選單等）；
kernel 不變。

## 交付

- `analysis/lou-base/fpvos-cx10-lou-base-r31.fwu` 21,510,741
  SHA-256 `225d8114…eea`
- `upstream-integration/cx10-install-lou-base-r31.exe` 27,329,536
  SHA-256 `ebbedb01…a8f`
- `upstream-integration/cx10-install-lou-base-r31-en.exe`
  (English version) 27,330,048 SHA-256 `8f6ec0bd…877`
- zh runtime 8,331,264（正規 aarch64-linux-gnu gcc 13.3，
  SHA-256 `6e454a6f…483`）；DTB 與 r30 相同 `f27d6a60…21a`
- go vet 中/英 + go test 中/英 PASS（build-r31.sh 內含）
- 打包 `analysis/lou-base/make-lou-base-r31.py`；exe
  `upstream-integration/cx10-install-lou-base-pc-src/build-r31.sh`

## 驗證（未實機確認）

1. 刷 r31，等背光 10–20 秒判顏色，圖傳連線。
2. HUD 左邊應顯示 `VRX nnC`（不再是 `--C`）。
3. auto-record 開：解鎖錄 30 秒、上鎖（等去抖 2 秒+Record
   Delay）後相簿播放應為完整長度；SCREEN 與 FPV 各測一次。
4. 仍只有瞬間：跑 `cx10-record-force-v2.exe` 傳回 log，看
   `auto-record: arm=`、`screen-record: size settling / waiting /
   saved … frames=`、`vrx-temp:` 行。異常刷回 r23。
