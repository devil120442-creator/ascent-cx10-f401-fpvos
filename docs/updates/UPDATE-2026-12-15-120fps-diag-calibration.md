# 120fps 卡頓診斷工具＋螢幕校準路徑＋最新天空端差異（2026-12-15）

## 一鍵診斷工具（候選，未實機）
- cx10-120fps-diag.exe（中文）SHA-256 e4a72a3a6234a3ff3bb296db9aa99912a382facf6ffb55545eac05f8b7977830
- cx10-120fps-diag-en.exe（English）SHA-256 73893b2b79963b68acc7893265ddf438a6db18fa2c9a13a30f72581a1647aaaf
- 原始碼 upstream-integration/cx10-120fps-diag-pc-src/，go vet/test 中英 PASS
- 唯讀 SSH 不寫入：型號、display_lock 設定、screen lock/pacing 行、
  監控 30 秒 pacing 計數（held dropped/replaced/late）、link 統計
  delta（lost/damaged/resent/stalled、video/link/SNR/MCS/bw）、
  Stats/latency/spacing 行、diag tail，單一 log＋自動判讀分流：
  無 pacing 行（非 r72/OFF/120）、鏈路解碼掉幀、late 偏高、
  replaced 偏高、pacing 乾淨偏 frame spacing/相位。
- 用法：r72、刷新同步 OFF、864p120 或 1080p120 連上畫面，
  USB 連 PC 雙擊，監控期間看畫面緩慢移動鏡頭，log 傳回。

## 螢幕校準路徑（CX10 無 EDID）
- 上游校準（display/ascent_calibration.hpp＋screen_profile.hpp）：
  逐模式試 1080p60/50、720p120/100/60/50＋FOLLOW trim 步，
  結果存 screen_cal_ok/no/conv_<EDID ID>、screen_cal_sync_<ID>
  （kFollowOk bit）；FOLLOW 只在校準看過才提供，LEAD 需模式與
  相機同步，AUTO 依 follow_ok 選 FOLLOW/LEAD。
- CX10 擋點：app/ascent_main.cpp 校準入口 screen.empty() 直接拒絕
  （"no EDID ID: nothing found could be kept"），ScreenProfile
  load/save 在 id 空時不讀不寫，follow_ok 永遠 false。
- 能否寫死：可以，且面板固定正是適合寫死的情況。做法比照 r72
  sync_screen="cx10-f401"：校準/profile 也用固定 ID，預置
  profile（ok=1080p60 等實際面板模式、sync 不設 kFollowOk）。
  注意 FOLLOW 是 trim pixel clock，CX10 上曾造成失鎖（r21），
  寫死時絕不能設 follow_ok；校準的 FOLLOW 步也應跳過
  （can_follow 查 trim 參數可寫，CX10 可能回 true 需擋）。
  寫死校準主要解鎖：Calibrate 入口不拒絕、DONE 顯示、
  LEAD/AUTO 判定有 profile 依據。不會直接修 120 卡頓。
- 建議：先跑診斷工具分流，再決定寫死 profile＋LEAD 對照。

## 最新天空端 image 差異（上游 next 2685b58）
- kestrel-air pin e075f6e8（我們音頻版基底）→ 523cff1：
  只有 2 commit、18 檔 +246/-28：P1 Air 720p100＋各模式 FOV、
  AR9311 strip 提前（SC231AI 1080p）。Lite+ 音頻/cmd43/
  CAM_MAX_BW/camera lock 路徑未動，音頻 patch 可直接重打。
- Open8030 pin 6efc12c → 82d8018（r67 已用 v0.3.0 眼鏡 img，
  天空端 img 差異未逐項核對）。
- kestrel-gnd 73a812c（r72 基底）→ 8df31678：162 檔，
  與卡頓相關：94ab4ab「每刷新顯示最新幀、永不 in-order」
  （上游主動拿掉 held queue，理由 OFF 時貴一刷新約 60ms；
  與我們 cx10_pacing 方向相反，值得 A/B）、9362ed6 LEAD
  永遠提供＋短 TDD frame、bd78621 export HUD 移除。
  Rebase 追版是中型工程，先診斷分流再決定。
