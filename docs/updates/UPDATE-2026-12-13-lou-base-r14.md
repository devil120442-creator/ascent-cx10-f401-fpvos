# lou-base r14：DVR 回放支援所有錄影格式（2026-12-13）

## 內容
- 修 DVR 回放按 OK 無反應：`dvr/stream_player.cpp` 原要求錄影
  track 恰好 1920x1080，Open8030 模式錄的 1536x864@120 被擋下
  （預覽圖正常、OK 後立刻退回瀏覽）。
- 改為接受所有錄影格式（864p120 / 1080p60 / 720p 等任意
  ≤1920x1080 尺寸），交給解碼器處理；僅保留安全上限：
  寬高非零且不超過顯示管線能力 1920x1080。
- 基底 r13（中文化 + DVR 解鎖自動錄影 + 韌體顯示同步），
  只換重編 zh runtime，kernel/DTB/rootfs 腳本不變。

## 交付
- `analysis/lou-base/fpvos-cx10-lou-base-r14.fwu`：21,423,192 bytes，
  SHA-256 `28479eee64db73cd0fda3875eb4bb1e75d53115fa47bc282449151a9a68b5f90`
  （rootfs 15,713,555 ≤ 16MiB 上限）
- zh runtime SHA-256
  `10e25c7cf39b0e4dce96b278e30e21a8a28896c9c46ac07d4c6821709bfe9875`
- `upstream-integration/cx10-install-lou-base.exe`（r14，
  SHA-256 `18ac4794…f9e`）與英文版
  `cx10-install-lou-base-en.exe`（`842611c7…8b8`），
  go vet（中/英）/test PASS
- 打包腳本 `analysis/lou-base/make-lou-base-r14.py` 可重現

## 驗證步驟
1. 雙擊 install exe 直接刷（等背光亮後 10–20 秒）。
2. DVR 回放：864p（Open8030 錄）與 1080p（stock 錄）皆可播放。
3. 中文選單、解鎖自動錄影、長按 REC 切換顯示不變。
