# PC HUD 直播 v8：自動偵測解析度 AUTO（2026-12-18，候選，未實機確認）

## 使用者需求

2026-12-18 00:36 使用者問「PC能自動偵測解析度嗎」。v7 為了修 N3450 卡頓把預設改成固定 720p30、靠 R 鍵手動切 1080；換到強一點的 PC/外接 1080 螢幕時要自己記得按 R，切錯又卡。

## 改了什麼、為什麼改（只改 PC 程式，不動韌體/HUD 封包）

1. **預設 AUTO，兩端都偵測**：PC 主螢幕解析度用 `GetSystemMetrics`（DPI-aware 後讀，log 寫 `primary screen detected`）；天空端來源解析度由 TS scanner 從 video PID 的 HEVC SPS 解析（`sps.go`，移植 Android `HevcSps.java` 同欄位/同 conformance crop 處理，跨 TS 封包的 SPS 用 rolling buffer 搜尋，尺寸變更才回報）。為什麼兩端都要：只看螢幕，720p 天空端在 1080 螢幕上會白白上採樣；只看來源，864p/1080p 天空端在 N3450 的 1366x768 面板上又回到 v6 的 498 MB/s 卡頓。
2. **AUTO 決策**（純函式 `auto1080`，有決策表測試）：螢幕 ≥1920x1080 且來源 >720p（或來源尚未偵測到）才選 1920x1080，否則 1280x720。N3450 面板自動 720p30（同 v7 預設，不退步）；1080p 螢幕 + 864p/1080p 天空端自動 1080p，HUD 回到 1:1 設計尺寸；1080p 螢幕 + 720p 天空端自動 720p，不做無收益上採樣。螢幕偵測不到（0）保守選 720p。
3. **來源切模式自動跟隨**：天空端切影像模式（例如 720p→1080p）時 SPS 尺寸變更，AUTO 重新決策；需要換顯示尺寸才重連一次（intended restart，300 ms），尺寸不變不打擾直播。狀態列顯示 `AUTO 1280x720@30 src1536x864`，log 寫 `source resolution detected`。
4. **R 鍵改循環 AUTO→720→1080→AUTO**：手動覆寫保留（多螢幕時程式只看主螢幕，視窗在副螢幕可用 R 覆寫）；同尺寸切換（AUTO↔手動 720）不重連、不閃爍。`-res 0|720|1080` 指定啟動模式（0=AUTO，預設）。
5. **卡住降級改手動 720 覆寫**：v7 降級只翻布林；v8 若 AUTO 選了 1080 又卡住，降級會切成手動 720，避免 AUTO 下一輪又選回 1080 形成循環；log/狀態會註明 manual override，按 R 可回 AUTO。

## 檔案

- DUMP：`C:\Users\user\Desktop\DUMP\FPVOS\cx10-pc-hud-live-v8.zip`（42,995,328 bytes，含中文 exe + readme，不含 Android 檔）SHA-256 `277fa88e…6d9fc8`
- `cx10-pc-hud-live-v8.exe` SHA-256 `20a4a8a7…16489`；英文版 `cx10-pc-hud-live-v8-en.exe` SHA-256 `b8886381…28d1` [English version]

## 驗證（host，未實機）

- go vet/test 中英 + Windows 交叉 vet PASS（build.sh 全跑）。新增測試：AUTO 決策表 8 例（N3450/1080 螢幕/720p 來源/未知螢幕/未知來源/1440p 螢幕）、R 循環三態與同尺寸不重連、來源尺寸翻轉才重連、SPS 解析（864p/1080p/720p/crop/灰階 chroma/無 start code/非 SPS/截斷拒絕）、TS scanner 跨封包 SPS 搜尋與只報變更、escalate 降級改手動 720。
- 未實機：N3450 實際偵測值（螢幕 1366x768、來源 1536x864 應選 AUTO 720）、1080p 螢幕自動 1080、天空端切模式自動跟隨、多螢幕主螢幕判定。先讀了 Dot 狀態（Dot 核對到 v6 警報，v7/v18 尚未核對；本段不動警報邏輯）。

## 測試步驟

1. 眼鏡 r113+（建議 r117）、天空端連線、SYSTEM > USB 直播 ON 且保持 ON，關 VLC/Android/iPhone 其他播放器（單一 viewer），USB 接 PC。
2. 解壓 DUMP zip，雙擊 `cx10-pc-hud-live-v8.exe`（不用按 R）：N3450 狀態列應顯示 `AUTO 1280x720@30 src1536x864`（864p 模式時），畫面/HUD/聲音正常、fps 接近 30，看至少 2 分鐘。
3. 天空端切 1080p60 / 720p 模式各看一次：狀態列 src 應跟著變，N3450 仍維持 AUTO 720 不重連循環；若有外接 1080 螢幕（設為主螢幕）重開程式，864p/1080p 來源應自動變 `AUTO 1920x1080`。
4. 按 R 三次循環 AUTO→720→1080→AUTO，確認狀態列模式字樣與畫面尺寸；H/B/A/M/F 各看一次；同時錄影 2 分鐘；拔插自動重連。異常退 PC HUD v7，視窗截圖（狀態列）+ `cx10-pc-hud-live-*.log` 傳回（log 含螢幕/來源偵測行）。

---

# PC HUD live viewer v8: AUTO resolution detection (2026-12-18, candidate, not hardware-confirmed)

The user asked whether the PC can detect the resolution itself. v8 defaults to AUTO: it detects the primary screen size (`GetSystemMetrics`, DPI-aware) and the source size (HEVC SPS parsed from the video PID in the TS scanner, ported from the Android `HevcSps.java`), and picks 1920x1080 only when the screen is at least 1920x1080 and the source is above 720p; otherwise 1280x720. The N3450's 1366x768 panel therefore stays at 720p30 (no v6 stutter regression), a 1080p monitor with an 864p/1080p air unit gets 1080p with the HUD at its 1:1 design size, and a 720p source is never upscaled for nothing. An air-unit mode change re-evaluates AUTO and reconnects once only if the size flips. R cycles AUTO -> 720 -> 1080 -> AUTO as a manual override (multi-monitor: only the primary screen is detected); `-res 0|720|1080` picks the start mode. Stall auto-degrade now sets a manual 720 override so AUTO cannot pick 1080 again and loop. Status line shows e.g. `AUTO 1280x720@30 src1536x864`; the log records the detected screen/source. Host tests pass (AUTO decision table, R cycle, source-flip restart, SPS parsing incl. crop, split-SPS TS scan, degrade override); not hardware-confirmed. Fall back to PC HUD v7.
