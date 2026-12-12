# lou-base r16（2026-12-13）【目前版】

> 2026-12-13 使用者取消 r17 HUD 改動（反烏龜/GPS 時速高度計），
> 目前版為 r16。install exe 已換回內嵌 r16 .fwu 重新交付
> （exe hash 與下方原始交付一致）。

基底 r15，只重編 zh runtime。kernel/DTB/rootfs 腳本不變。

## 1. 864p120 HUD 顯示「864 60」為正常
CX10 面板 60Hz，864p120 輸入顯示抽幀 120→60，HUD 顯示面板幀率。
錄影仍為 864p120 原始格式。延遲較低、解析度低於 1080p60。

## 2. DVR 錄影延時選單
DVR 分頁新增「錄影延時」：0/5/10/15/30/60 秒（`dvr_record_delay`，
預設 0，左右鍵選、OK 套用、重開機保留）。
上鎖後倒數延遲秒數才停止自動錄影；倒數中再解鎖取消倒數繼續錄
（同一檔案）。只影響自動錄影自己開始的錄影，手動 REC 不受影響。

## 3. 未連接禁錄 vs 斷訊續錄（狀態機）
- 啟動：未連接圖傳且未解鎖時，REC 鍵與選單錄影皆禁止啟動
  （防誤按），畫面提示 "No video link: recording blocked"。
  已解鎖或有即時影像可啟動。固定行為，無選單開關。
- 錄影中斷訊：不停止，檔案保持開啟等重連（凍結/無新幀）；
  連續 60 秒無影像才停止收尾；或上鎖延遲到期停止。

## 4. 斷電/斷連檔案不損毀（查證既有機制）
- 分段 MP4（fmp4）：moov 先寫、每幀一 fragment，斷電檔案仍可讀。
- DvrWriter 每秒 fsync 落卡，最多遺失約 1 秒尾段。
- 開機 dvr-recover 自動把未收尾分段檔修復為可播普通 MP4。
- 斷連（天空端斷電）眼鏡端照常收尾，檔案完整。

## 交付
- `fpvos-cx10-lou-base-r16.fwu` 21,426,988 bytes
  SHA-256 `72883b126f235666879b84c9a28026c78b4a775fbd4e2a06d7fceab55bbcf9a7`
- `cx10-install-lou-base.exe` SHA-256 `70d89a9e…cbe2`
- `cx10-install-lou-base-en.exe` SHA-256 `d113afe3…5980`（English version）
- 打包腳本 `analysis/lou-base/make-lou-base-r16.py`；go vet 中/英、test PASS

## 驗證
刷 r16 → DVR 見「錄影延時」可選秒數；解鎖錄影、上鎖倒數內再解鎖
不斷檔；未連天空端按 REC 被擋；錄影中關天空端，檔案續錄、60 秒後
停止且可回放。
