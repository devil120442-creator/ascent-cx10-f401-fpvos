# PC HUD 直播 v4：修白畫面（2026-12-17，候選，未實機確認）

## 使用者回報

2026-12-17 23:59 使用者截圖：v3 視窗全白，連深灰 placeholder 與狀態列都沒有（v1/v2「沒畫面」應是同一視窗）。

## 判讀（原因）

視窗類別 `hbrBackground` 為 NULL、paint 只靠 `StretchDIBits` 畫 top-down DIB，且不檢查回傳值：blit 一旦沒畫出東西，client area 就停在預設白色，沒有狀態文字、log 也無痕跡，跟「眼鏡沒送資料」分不出來。overlay 本身是透明底 + 深色狀態條（程式碼核對），不會把畫面洗白；問題在視窗繪圖路徑，不在串流/解碼。已先讀 Dot 狀態（Dot 核對 v3，未提 paint 路徑）。

## 改了什麼、為什麼改（只改 PC 程式，不動韌體/HUD 封包，預設仍 1080p60）

1. **黑底保證**：類別背景改黑色 stock brush、`CS_HREDRAW|CS_VREDRAW`、攔截 `WM_ERASEBKGND`、paint 先 `FillRect` 黑色。為什麼：任何失敗都不該是白畫面，letterbox 黑邊也正確。
2. **DIB section + StretchBlt**：幀複製進 top-down DIB section 再 `StretchBlt`（標準 GDI 影像路徑），`StretchDIBits` 降為有 log 的 fallback。為什麼：換掉唯一且未驗證的繪圖路徑，兩條路結果都入 log。
3. **無幀時 GDI 文字狀態**：placeholder 上再用 `TextOutW` 畫標題 + 狀態列（RX/fps/解碼/錯誤）。為什麼：就算 DIB 路徑全掛，視窗也要自己說為什麼沒畫面。
4. **paint 診斷入 log**：第一次 paint 與第一次成功 blit 記錄 client/frame 尺寸、fresh、blitOK；blit 失敗記錄 StretchBlt 與 StretchDIBits 兩邊結果 + GetLastError。letterbox 計算抽成純函式加單元測試。另加 `SetProcessDPIAware`（同 HUD 合成工具）。

## 檔案

- DUMP：`C:\Users\user\Desktop\DUMP\FPVOS\cx10-pc-hud-live-v4.zip`（含中文 exe + readme，不含 Android 檔）
- `cx10-pc-hud-live-v4.exe` SHA-256 `2cee061e…a9282`；英文版 `cx10-pc-hud-live-v4-en.exe` SHA-256 `51dcc12c…f8c`

## 驗證（host，未實機）

go vet/test 中英 + Windows 交叉 vet PASS（含新增 letterbox 測試）。未實機：真畫面/HUD/聲音、黑底狀態文字、blit 路徑、拔插重連。

## 測試步驟

1. 眼鏡 r113+（建議 r117）、天空端連線、SYSTEM > USB 直播 ON 且保持 ON，關 VLC/Android/iPhone 其他播放器（單一 viewer），USB 接 PC。
2. 解壓 DUMP zip，雙擊 `cx10-pc-hud-live-v4.exe`：應出畫面 + HUD + 聲音；還沒畫面時應是黑底 + 左上狀態文字，不再全白。
3. 看狀態文字判讀：RX 0.0MB = 眼鏡沒送；RX 增加 fps 0 等自動降級（HW->SW->720）。
4. H/B/R/M/F 各看一次；同時錄影 2 分鐘；拔插自動重連。異常退 PC 直播 v5（VLC 版），視窗截圖 + `cx10-pc-hud-live-*.log` 傳回。

---

# PC HUD live viewer v4: white-window fix (2026-12-17, candidate, not hardware-confirmed)

User screenshot 2026-12-17 23:59: the v3 window was all white, not even the dark placeholder or status line (v1/v2 "no picture" was likely the same window). Cause: NULL class background brush and paint relying solely on unchecked StretchDIBits of a top-down DIB, so a blit that drew nothing left a silent white client area with no status text and no log trace, indistinguishable from "goggles not sending". The overlay itself is transparent with a dark status strip (code-checked) and cannot whitewash the frame; the fault is the window paint path, not stream/decode. DOT-STATUS was read first (Dot reviewed v3, did not cover paint).

Changes (PC program only, no firmware/HUD packet change, still 1080p60 default): black stock-brush class background + CS_HREDRAW|CS_VREDRAW + WM_ERASEBKGND claimed + FillRect black first, so no failure can be white; frame copied into a top-down DIB section and StretchBlt (standard GDI video path) with StretchDIBits only as a logged fallback; no-frame state draws title + status line with plain GDI TextOutW over the placeholder; first paint / first successful blit and any blit failure (both paths + GetLastError) logged; letterbox math extracted as a pure function with a unit test; SetProcessDPIAware added (same as the HUD compose tool).

Host verification: go vet/test zh+en and Windows cross-vet pass (including the new letterbox test). Not hardware-confirmed: real picture/HUD/audio, black status window, blit path, replug reconnect. Test: goggles r113+ (r117 recommended), USB Live ON, single viewer, run the exe; expect picture+HUD+audio, or a black window with status text (never all white); fall back to PC stream v5 (VLC) and send a window screenshot + log on failure.
