# lou-base r15（2026-12-13）

## 修復：天空端影像設定顯示「不可用」

已連 fpvOS 天空端時，影像分頁的影像模式、最大位元率、旋轉、場景、
白平衡、飽和度、對比、銳利度、對焦模式（及分條/最大曝光/防閃爍）
顯示「不可用」，EV 與 3D DNR 正常。

根因：中文化翻譯時把 control ID 一併譯成中文（`影像模式` 等），
但 `backend.controls` 以英文 ID 為 key（`Video Mode`、`Max Bitrate`、
`Rotate`、`Scene`、`White Balance`、`Saturation`、`Contrast`、
`Sharpness`、`Focus Mode`、`Strips`、`Max Exposure`、`Anti-Flicker`），
`hud/lvgl/model.cpp` tab 0 查不到對應 control，落入 unavailable 分支。
EV/3D DNR 未被翻譯所以正常。與 capability 協商、camera cfg、
sensor os02k10 支援模式無關；MAX 12.5 為當下鏈路值，非故障。

修法：model.cpp tab 0 的 ID 恢復英文、顯示名稱維持中文；
重編 zh runtime，以 r14 為基底打包。kernel/DTB/rootfs 腳本不變。

## 交付

- `fpvos-cx10-lou-base-r15.fwu` 21,418,785 bytes
  SHA-256 `2fb7ffbace223cff0830ba0a07a5258dbb5d1a25dcd84c0fb829ae8b771e84a4`
- `cx10-install-lou-base.exe` SHA-256 `7f2ad700…a8d6`（go vet 中/英、test PASS）
- `cx10-install-lou-base-en.exe` SHA-256 `daaf0948…27d`（English version）
- 打包腳本 `analysis/lou-base/make-lou-base-r15.py`

## 驗證

刷 r15 → 連 fpvOS 天空端 → 影像分頁各項顯示目前值且可左右鍵調整；
中文選單、DVR 解鎖自動錄影、長按 REC 切換、回放全格式不變。
