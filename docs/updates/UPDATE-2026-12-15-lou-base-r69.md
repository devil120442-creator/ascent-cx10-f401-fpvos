# lou-base r69（2026-12-15）Rebase 階段 3/4，候選未實機

## 原因
r68c 使用者確認正常但全英文；相簿回放顯示 HUD 不可用。
舊錄影 hud_v1 是 pre-rebase panel 格式，上游 decode_data 拒絕，
playback_telemetry_error 使 HUD 顯示不可用。另上游回放只接受與
顯示管線完全相同尺寸，864p 錄影會被拒。

## 解法
- 中文選單：字形子集 tools/zh_chars.txt（328 字）+ ui_font_bake
  CJK 烤製（pixels=40 canopy atlas）+ font_atlas 上限放寬
  （1024 glyph/4MiB/1024 bytes）+ perspective_text has_cjk 走
  canopy atlas。翻譯落點 ui/model.cpp、ui/menu_rows.cpp、
  ui_lvgl/view.cpp 等 161 處；控制 ID（Video Mode/Max Bitrate/
  Strips/Max Exposure/Anti-Flicker/Rotate/Scene 等 external id 與
  controls.count 查詢）保持英文，顯示名中文。字形檢查 missing 空。
- 相簿 HUD：hud_protocol decode_data 加 legacy fallback，舊格式
  映射到新 panel；回放尺寸放寬至解碼器能力內（CX10 r14 行為）。

## r68c 與 r67 功能差異（未對上清單）
已對上（rootfs/上游保留）：配對持久化 persist、bw_auto、
Open8030 v0.3.0、REC 長按切 radio（rootfs S64）、PCF8563 時鐘
（rootfs）、完整 Stats、Record on Arm（上游版，固定 3s 停）。
未對上（runtime 缺，後續階段）：雙模式音頻 G.726/AAC 錄音、
解鎖錄影延遲可調+防誤觸（r59）、相簿 HUD 匯出多選/全選/原地
取代、錄影編號檔名、電壓/GPS HUD 自訂、864p 選單細節。
r69 先接中文+相簿回放 HUD，其餘逐項後續候選，異常退 r67。

## 檔案
- cx10-install-lou-base-r69.exe（中文）SHA-256 7f49306c7f0650978fe2ea723961cfa0f03f3f3d62312168c2e2b81612d3e724
- cx10-install-lou-base-r69-en.exe（English）SHA-256 b8f04954b432146d9147d4d5559fb3161862b20ad02753441d2a5479479c4e58
- fpvos-cx10-lou-base-r69.fwu 21,050,851 bytes SHA-256 6ef6f0f12d189cfa0ebc3840f86c3be674eb5967cd8c8bf29aa0c7ecaa8e54d6（餘裕 707,101）
- runtime 瘦身 7,864,320 bytes SHA-256 fae5edf33879f542b2ac3124ef066b5e76b97c018e390063cf5f43dfe3ef19fc

交叉編譯 450 目標通過，go vet/test 中英 PASS。
判讀：中文選單無 ?、相簿回放舊錄影 HUD 顯示、Stats/連線正常。
