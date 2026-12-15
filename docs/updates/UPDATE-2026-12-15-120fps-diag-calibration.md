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

## v2（2026-12-16）：診斷工具卡住修正

- 實機 log `cx10-120fps-diag-20261216-001316.log` 卡在 refresh-sync
  setting 段：v1 用 `grep -ra 'display_lock'` 遞迴掃
  `/persist/fpvos`、`/var/lib/kestrel`（symlink 到 persist）、
  `/mnt/sd/fpvos`，會掃進 SD 錄影等大檔，且 SSH 指令無 timeout，
  整支工具無限等待。
- 解法：display_lock 只查深度 2、256KiB 以下的一般檔案
  （find 不跟 symlink、最多 40 檔）；所有 kestrel log grep 先
  `tail -n 3000` 限範圍；每個 SSH 指令加 12 秒硬 timeout，
  逾時關 session 並最多重試 1 次，該段失敗也繼續往下跑完判讀。
- 檔案：`cx10-120fps-diag-v2.exe`（中文）SHA-256
  `8d8bd6de69bd65b5e9e6dfd6c62958153ae44c456fe9d8b886def205d38d5f37`；
  `cx10-120fps-diag-v2-en.exe`（English）SHA-256
  `068fa1eb225f4bf1a2bfa06cc6b903936611e69894a560dcc7be742d771b9f92`。
  go vet/test 中英 PASS（含 timeout 不重試 5 次的回歸測試）。
  候選，未實機確認；用法同 v1，log 檔名改 v2 前綴。

## diag v2 實機判讀（2026-12-16 00:18 log）

- log `cx10-120fps-diag-v2-20261216-001838.log` 跑完未卡；
  `display_lock_cx10-f401: 0` 證明刷新同步 OFF，pacing 2:1 in-order
  啟用。監控期 held dropped 約 302–305/5s（120→60 隔幀丟棄，
  屬預期量）、replaced 0，但 late 192–253/5s 偏高，早期歷史段
  late 僅 1–59，監控期明顯惡化，screen lock 在 newest-first 與
  in-order 間翻轉。
- 鏈路/解碼乾淨：lost/damaged/resent/stalled delta 全 0，
  MCS6、bw 20MHz、link 12.93Mbps、video 約 7.5Mbps、
  SNR 15.5–16.4dB、freq 5839；v4l2 decoded dropped=0、
  queue_overflows=0、peak_wait 16.9ms。不是空口掉幀或解碼掉幀。
- 延遲抖動：capture->all slices p50 約 17.3–17.8ms、
  p99 24–27ms，抖動約 7–9ms，接近一個 120fps 幀間隔；
  幀到達相位漂移造成 late 翻轉，與卡頓感吻合。
- 分流結論：相機/面板相位問題，非鏈路。下一步同條件只切
  刷新同步 LEAD 再跑 diag v2 對照 late；若 LEAD 因無校準
  profile 不生效，再做固定 cx10-f401 profile 解鎖（不設
  kFollowOk）。注意工具判讀混入監控前歷史（Dot 已指出），
  本判讀以監控期段落為準。

## LEAD 對照判讀（2026-12-16 00:22，diag v2 002201 vs OFF 001838）

- LEAD 生效證據：`display_lock_cx10-f401: 4`、`menu: refresh sync AUTO`、`screen lock: Refresh Sync LEAD`（AUTO 未校準時選 LEAD 為執行模式；天空端是否接受相位控制未證明）。
- 監控期 pacing：LEAD `in order 0s, held dropped 0, replaced 301–305, late 111–187/5s`（平均約 140）；OFF `in order 5s, held dropped 302–305, replaced 0, late 192–253/5s`（平均約 214）。late 樣本降約三分之一，但仍偏高。
- 注意（Dot 核對）：`late` 是 `lock_late_` slack 偏離中位值的幀樣本，不是實際晚翻轉/漏 VBlank 數；LEAD 在 2:1 停用自訂 in-order（replaced 約 303 即 newest-first），同時牽涉相機同步，此 A/B 不能單獨歸因於 LEAD 相位對齊。
- 鏈路/解碼仍乾淨：lost/damaged/stalled delta 0、MCS6、bw 20MHz、link 12.93Mbps、video 約 6.1–7.1Mbps、SNR 15.7–16.2dB、freq 5839；v4l2 dropped=0、queue_overflows=0。capture->all slices p50 約 17.5–18.1ms、p99 約 22.8–29.8ms，與 OFF 相近，延遲分布未明顯改善。
- 結論：LEAD 模式 late 樣本較少但未根治；下一步需實際呈現間隔/漏 VBlank 數據（Stats frame spacing）與體感對照，再決定固定 cx10-f401 profile 或追上游 94ab4ab newest-first。先不改 profile/刷機證明。
