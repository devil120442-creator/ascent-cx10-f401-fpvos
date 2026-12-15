# lou-base r73（2026-12-16）固定校準 profile＋pacing newest A/B，候選未實機

## 原因
r72 120fps 卡頓略改善、體感與 LEAD 差不多。gee_h 指出需最新天空端
image＋校準螢幕一次；CX10 無 EDID，校準入口被拒、profile 不讀不寫。
上游 94ab4ab 改 newest-first（拿掉 in-order），與 cx10_pacing 方向
相反，值得同版 A/B 而非整版追上游（避免疊變數）。

## 解法
- 固定 profile（app/ascent_main.cpp）：CX10 無 EDID 時 screen 用固定
  `cx10-f401` ID（同 r72 Refresh Sync 鍵），Calibrate Screen 可跑、
  結果存 `screen_cal_*_cx10-f401`，LEAD/AUTO 有 profile 依據。
  校準模式經 assets 過濾只試 1080p60/50。
- 不設 kFollowOk：校準 FOLLOW 步在 CX10 跳過（trim 失鎖 r21），
  `can_follow()` 對 CX10 回 false，所有 set_sync_mode 強制
  follow_ok=false。校準完成後上游會把 Refresh Sync 設 AUTO
  （無 follow_ok 時 AUTO 執行 LEAD）。
- pacing A/B（display/ar9311_screen.cpp）：預設同 r72（OFF 時 2:1
  in-order）。`/tmp/cx10-pacing-newest` 存在時 OFF 也 newest-first
  （94ab4ab 行為，不動相機同步），log `cx10 pacing` 行加
  `newest-ab 0/1`。同版同條件切換，只改佇列一項歸因。
  切換：SSH `touch /tmp/cx10-pacing-newest` 開、`rm` 關，重開機失效。
- 基底 r67 fwu 只換 runtime，kernel/DTB/persist/bw_auto/
  Open8030 v0.3.0 原封；runtime 瘦身版（無 ui/1280x720）。
- diff：analysis/lou-base/r73-profile-pacing-ab.patch（含 r68c–r73 累積）

## 已知缺口
錄影沒聲音：雙模式音頻（原廠 fmt3 G.726LE＋Open8030）Rebase 後
未接回，排 r73 之後（r74 方向）。r73 不含音頻修正。

## 檔案
- cx10-install-lou-base-r73.exe（中文）SHA-256 3b676bba62f7b37f04c35bf62b7121b526503075a3bbab68ab82553a69db0a73
- cx10-install-lou-base-r73-en.exe（English）SHA-256 0f71c76ab567d1398e864051074fccad9211c03d1d9681d092b7e2e67393e262
- fpvos-cx10-lou-base-r73.fwu 21,127,862 bytes SHA-256 940c02560575392600d16351e9b25d43803b373f6e150050e120b7b56f003cc1（餘裕 630,090）
- runtime 瘦身 7,942,144 bytes SHA-256 86acc8c6fee33f77a16ca941856238f1f10df528d47bfe845c618563f07a7c43

交叉編譯 450 目標通過（僅 hwclock warning），go vet/test 中英 PASS。
判讀：刷 r73 後 DISPLAY > 螢幕校準可進入（1080p60 回答有畫面），
完成後 Refresh Sync AUTO 執行 LEAD；120fps 同條件比較 OFF in-order
vs touch newest 檔的體感＋diag v2 log（newest-ab 欄位確認）。
異常退 r67。
