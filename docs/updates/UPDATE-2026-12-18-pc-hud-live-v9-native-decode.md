# PC HUD 直播 v9：原生解碼（2026-12-18，候選，未實機確認）

使用者 00:45「PC 改原生解碼」（緊接 Android v19 原生解析度錄影）。v8 預設 AUTO 把 864p 縮成 720p（N3450 面板）或放大 1080p（1080 螢幕）；v9 預設以天空端原生尺寸解碼。

## 改了什麼、為什麼改

1. **預設原生解碼，ffmpeg 不做 scale**：864p 以 1536x864 解碼、1080p 以 1920x1080、720p 以 1280x720；視窗只負責顯示 letterbox/縮放，HUD 以原生尺寸繪製。為什麼：縮 720 丟細節、放大 1080 白耗 CPU，原生尺寸才是串流本身的畫面。
2. **開播 pre-roll 等 SPS**：raw BGRA 幀沒有檔頭，Go 必須先知道幀尺寸才能啟動 ffmpeg，所以 session 先緩衝 TS（上限 2 秒 / 2 MiB）讓 scanner 找到 HEVC SPS，再以原生尺寸啟動解碼器並把緩衝的 TS 一次灌入——不用重連、不丟 keyframe。天空端未連線等不到 SPS 時先以縮放 720p 顯示，之後 SPS 到達自動重連一次切原生；天空端切影像模式同樣自動跟隨重連一次。來源尺寸改為 per-session，不沿用上次連線的舊尺寸。
3. **R 鍵循環 原生->720->1080->原生**：手動縮放覆寫保留（想退回 v8 行為按 R 一次切 720）；`-res 0|720|1080`（0=原生，預設）。狀態列顯示 `NATIVE 1536x864@30 src1536x864`，原生時兩者相同。
4. **負荷誠實註明 + 降級保護**：原生 864p30 BGRA 約 159 MB/s（720p30 約 110、1080p30 約 249），比 v8 在 N3450 的 720p 重；卡到解碼跟不上仍自動降級手動 720（log/狀態註明，R 回原生），不重蹈 v6 卡頓重連循環。幀率上限維持預設 30（T 切 60）。
5. **順修 Dot v8 兩點**（原生解碼靠 SPS 尺寸，必須先修）：SPS 解析器在單層串流（maxNumSubLayersMinus1=0）也跳 reserved_zero_2bits 16 bits，後面欄位全錯位，自製測試 SPS 同樣錯誤所以假通過——已修並以真實 ffmpeg/libx265 HEVC（1536x864、1920x1080、1280x720）交叉驗證解析正確；TS scanner 每包重掃 4 KiB tail 改增量掃描（穩態只留 3 bytes，支援 3-byte start code，拿掉 %8 尺寸過濾避免刷掉裁切尺寸）。

## 檔案

- DUMP：`C:\Users\user\Desktop\DUMP\FPVOS\cx10-pc-hud-live-v9.zip`（42,998,321 bytes，含中文 exe + readme，不含 Android 檔，寫入大小驗證、quarantined:true 同前版標記，請確認資料夾實際看得到，勿繞過隔離）SHA-256 `72666133…3109`
- `cx10-pc-hud-live-v9.exe` SHA-256 `f3c2f055…92b1`；英文版 `cx10-pc-hud-live-v9-en.exe` SHA-256 `75c26f24…02e0` [English version]
- 原始碼 `tools/cx10-pc-hud-live-pc-src/`（exe/zip 未附公開庫）；不動韌體（需 r113+ HUD、r115+ 技巧）。

## 驗證

- build.sh 全跑：go vet/test 中英 + Windows 交叉 vet PASS。新增/改測試：原生尺寸決策（未知來源 720 fallback、pre-roll SPS 不重連、解碼中來源變更重連一次、手動模式不重連、R 三態）、native ffmpeg 參數無 scale、3-byte start code SPS、scanner 穩態緩衝上限、合成 640x360 HEVC TS 原生解碼整合測試（首幀尺寸精確 640x360，證明 pre-roll + 無 scale 全鏈路）；真實 libx265 SPS 三尺寸解析正確。
- 未實機：N3450 原生 864p30 流暢度/延遲/聲音同步、pre-roll 開播時間、天空端切模式跟隨、未連線 fallback 後切原生、降級是否觸發。先讀了 Dot 狀態（Dot 核對 v19，含 v8 SPS/scanner 兩點，本版已修）。

## 測試步驟

1. 眼鏡 r113+（建議 r117）、天空端連線、SYSTEM > USB 直播 ON 且保持 ON，關 VLC/Android/iPhone 其他播放器（單一 viewer），USB 接 PC。
2. 解壓 DUMP zip，雙擊 `cx10-pc-hud-live-v9.exe`（不用按 R）：狀態列應顯示 `NATIVE 1536x864@30 src1536x864`（864p 模式時），畫面/HUD/聲音正常，看至少 2 分鐘確認不卡頓重連。
3. 天空端切 1080p60 / 720p 模式各看一次：狀態列 NATIVE 尺寸應跟著變（重連一次屬預期）；按 R 三次循環 原生->720->1080->原生，比較 N3450 流暢度。
4. H/B/A/M/F 各看一次；同時錄影 2 分鐘；拔插自動重連。異常退 PC HUD v8，視窗截圖（狀態列）+ `cx10-pc-hud-live-*.log` 傳回（log 含 `decoders started: decode ... native=true` 行）。

---

# PC HUD live viewer v9: native decode (2026-12-18, candidate, not hardware-confirmed)

The user asked for native decode on PC right after Android v19 native-size recording. v8 AUTO scaled 864p down to 720p on the N3450 panel or up to 1080p on a 1080p monitor; v9 decodes at the air unit's native size by default (1536x864 / 1920x1080 / 1280x720) with no ffmpeg scale filter -- the window only letterboxes for display and the HUD is drawn at native size. Raw BGRA frames carry no header, so the session pre-rolls (buffers TS up to 2 s / 2 MiB while the scanner finds the HEVC SPS) and then starts the decoders at the native size, flushing the buffered TS in: no reconnect, no lost keyframe. No SPS within the pre-roll (air unit not linked) starts scaled 720p and restarts once at native when the SPS arrives; air-unit mode changes follow the same way, and the source size is per-session, never stale. R cycles NATIVE -> 720 -> 1080 -> NATIVE as a manual scale override; `-res 0|720|1080` (0=native). Native 864p30 BGRA is ~159 MB/s (720p30 ~110, 1080p30 ~249), heavier than v8's 720p on the N3450, so stall auto-degrade still drops to manual 720 (R back to NATIVE) instead of looping reconnects. Also fixes Dot's two v8 findings that native decode depends on: the SPS parser skipped reserved_zero_2bits even for single-layer streams (now fixed and cross-checked against real libx265 SPS at three sizes), and the TS scanner rescanned a 4 KiB tail per packet (now incremental, 3-byte start codes supported, no %8 size filter). Host tests pass including a synthetic 640x360 HEVC TS native-decode integration test; not hardware-confirmed. Fall back to PC HUD v8.
