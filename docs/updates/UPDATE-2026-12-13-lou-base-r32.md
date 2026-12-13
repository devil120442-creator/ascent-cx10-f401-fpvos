# lou-base r32（2026-12-13）

基底 r31。回復保留 `cx10-install-lou-base-r23.exe`。
使用者實機回報：r31 一樣只錄一瞬間。

## 原因及解法

### SCREEN 只錄瞬間（真根因）

原因：`ScreenRecorder::session()`（`app/ascent_main.cpp`）把 live
解碼幀的 `frame->pts` 當微秒用，但 live 路徑的 `pts` 是天空端圖號
計數器（`radio/video_out.cpp` `au_pts_=pic`，逐幀 +1；decoder 以
V4L2 timestamp 傳遞還原）。後果：

1. 30fps 節流 `pts-last_pts>=33333` 要等 33333 幀才放行第二幀
   （60fps 約 9.3 分鐘），正常飛行只編第一幀＝解鎖瞬間。
2. r31 settling 等 `pts-since>=400000` 永遠到不了，燒滿 5 秒
   deadline 才建檔；加 disarm 去抖 2 秒，牆鐘約 7 秒、內容 1 幀，
   與實機影片吻合。

r30 啟用 encoder 只是讓 session 第一次走到編碼；r31 去抖/settling
都建立在 pts=µs 錯誤假設上。離線匯出餵 `AscentExportWriter` 的是
真 µs（mp4 timescale），writer 本身沒問題，錯在 live 餵入端。

解法：session 時間基準改 `frame->dec_end_ts`（CLOCK_MONOTONIC µs，
V4L2 與 strips 兩條 live 路徑都有填）：settling 400ms、30fps 節流
33333µs、duration ticks、encoder timestamp 全改用它；`dec_end_ts`
為 0 時以 `last_us+33333` 計防下溢；saved log 加 `duration_us=`。
DTB/kernel/去抖/VRX 溫度不變。

## 交付

- `analysis/lou-base/fpvos-cx10-lou-base-r32.fwu` 21,512,080
  SHA-256 `151df535…681`
- `upstream-integration/cx10-install-lou-base-r32.exe` 27,330,560
  SHA-256 `eb3962c1…732`
- `upstream-integration/cx10-install-lou-base-r32-en.exe`
  (English version) 27,330,560 SHA-256 `27e0ab6d…4ad`
- zh runtime 8,335,360（aarch64-linux-gnu gcc 13.3，
  SHA-256 `fe510ce2…aac`）；DTB 與 r30/r31 相同 `f27d6a60…21a`
- go vet 中/英 + go test 中/英 PASS（build-r32.sh 內含）
- 打包 `analysis/lou-base/make-lou-base-r32.py`；exe
  `upstream-integration/cx10-install-lou-base-pc-src/build-r32.sh`

## 驗證（未實機確認）

1. 刷 r32，等背光 10–20 秒判顏色，圖傳連線，HUD VRX 溫度。
2. SCREEN 解鎖錄 30 秒、上鎖後相簿播放應連續完整；FPV 各測一次。
3. log 預期：建檔約 0.4 秒、`saved … frames≈900 duration_us≈30M`。
   仍瞬間跑 `cx10-record-force-v2.exe` 傳 log。異常刷回 r23。
