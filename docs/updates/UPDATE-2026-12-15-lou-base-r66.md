# lou-base r66（2026-12-15）HUD 統計 Stats，候選未實機

## 原因
上游 73a812c 把 VRX Pro Stats 畫面搬到 AR9311（HUD > Stats），但靠 ui/ui_lvgl 新選單模型，我們 ac54934 沒有，無法 cherry-pick。獨立 backport 子集到現有 LVGL 頁面模型。

## 解法
HUD 選單新增「統計」列（新字串全過 CJK 字形子集檢查，缺字「下切換窗」已避開）：延遲 p50/p99、鏈路/影像碼率 3 分鐘歷史柱狀（250ms 取樣）、MCS/實際頻寬/頻道/功率列，上下切換 2s/5s/10s/60s/180s 時間窗，BACK 關閉，解鎖自動關閉。Refresh Sync stub 顯示 `--`（LEAD 項目 4 未移植）。基底 r65b（配對+bw_auto 保留），kernel/DTB/radio 不變，runtime aarch64 gcc 建置。

## 檔案
- `cx10-install-lou-base-r66.exe`（中文）SHA-256 `b59964af5437c31a541ad5dabc7b42237ea22e54f0ba6800fe8dcbfd2c52d19a`
- `cx10-install-lou-base-r66-en.exe`（English）SHA-256 `700d3a06463a800052e28f6a0629943a6f8109b6510c1a673b4e2db79ba839a8`
- `fpvos-cx10-lou-base-r66.fwu` 21,636,963 bytes SHA-256 `5fc90399394a2b9dbd4b3a5d650e441b28b60423fcd317a22b6da98ac3c42b62`
- runtime SHA-256 `c8b0c404d00629c1416785b0faadb4d4c7c686f70e826d0d156636d51b93d7c7`

go vet/test 中英 PASS。判讀：HUD > 統計開啟，連線時延遲/碼率/MCS/頻寬有值，上下切換時間窗，BACK 關閉。異常退 r65b/r64。
