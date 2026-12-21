# lou-base r119：跟上上游 kestrel-gnd c168183 候選（2026-12-21）

使用者「將版本跟上上游」。r118 基底是上游 73a812c，到
c168183 實際 90 個 commit（不只最近 20 條），含 unified
MP4 (#52)、analog、gallery strip、Companion web、Draco、
Max Bandwidth AUTO 40MHz、AR9311 strips fallback、DVR FAT
4GiB roll、Record on Arm retry、Bind armed guard、Supply
warning、Screen Mode Auto EDID 排序等。CX10 76 檔本地修改
與上游合併，35 檔衝突逐一解。

Parity 保留：中文選單/help（控制 ID 英文、glyph 子集
617 字全掃通過）、legacy HUD、電壓 SAR、PCF8563 時間、
Refresh Sync OFF 預設 + cx10_pacing（上游刪 in-order，
CX10-only held queue 重新引入，僅 120→60）、calibration
cx10-f401、雙模式錄音音訊（錄音預設 OFF）、USB 直播/
PC 螢幕/相簿開機強制 OFF + 互鎖、864p60、編號檔名、
LEAD、HUD 重繪選項、相簿 HUD 匯出（新 strip 選單：
Down/REC → 匯出含 HUD/刪除；export 後端發佈到 exports/
原檔保留，與 r118 實際行為相同）、trick 記錄、sidecar
telemetry（unified MP4 並行寫，export 前提）。

Max Bandwidth：已存鎖 20 不被覆蓋（ar8030_max_bw_mhz
合法值原樣保留）；AUTO（0）才在 link-up 送 40MHz，
不寫回設定。日常鎖 20 不受影響，選 AUTO 行為改變。

代價/盲點：export 產物不帶 GPMF/overlay/JSON data
tracks；sidecar 回來與上游一檔方向相悖；analog 新架構
未實機；screen_start_fallback 新行為（模式被判不可用
自動換模式）實機看 log；校準 skip/stuck 新流程未實測；
canopy_arena_styles 中文標籤既有誤譯未改；menu_rows/
controller host test 英文期望與中文列名不一致（既有）。

檔案：.fwu 20,771,692 bytes SHA-256
b0f3fd849965bec89f27628a7932f092495f6720f3d69fe2c9f3ea6a77aa5cf1，
分區餘裕 986,260。runtime 7,225,344 SHA-256
8edd55d550cc4aa9b330c1646887cac975c6e9285149706270a9d90018c0e13f。
安裝器中 0bb220bb…、英 56fd7a19…。候選未實機，
fallback r118（日常）/r67。

測試步驟：1) 刷 r119 等 10-20 秒看畫面/按鍵/中文選單。
2) 確認 Max Bandwidth 仍鎖 20、連天空端、720p60 與
864p120 各看 2 分鐘區塊。3) 錄影開/關音訊各一段回放。
4) USB 三功能開機 OFF、手動開可用。5) 相簿匯出含 HUD
一段。異常：黑畫面/無連線/設定被改 → 退 r118 安裝器，
把 log 給我。先桌測，不要直接實飛。

Dot 警告引用：pacing 先量基線不要為了量測刷候選；
share70 部署器防線未補；#52 不等於 #51/#50 已含
（本版音訊/Refresh Sync 是 CX10 本地接回，未上硬體）。

---

# lou-base r119: upstream kestrel-gnd c168183 candidate (2026-12-21) [English version]

Merged upstream c168183 (90 commits from the r118 base
73a812c) into the CX10 tree, resolving 35 conflicts.
CX10 parity kept: Chinese menu/help + glyph subset,
legacy HUD, voltage/PCF8563 clock, Refresh Sync OFF +
cx10_pacing, calibration, dual-mode recording audio
(default OFF), USB live/PC screen/gallery session-only,
864p60, numbered filenames, LEAD, HUD refresh option,
gallery HUD export. Locked 20 MHz Max Bandwidth is
preserved; AUTO now sends 40 MHz at link-up. Candidate,
not hardware-verified; fall back r118/r67. [English version]
