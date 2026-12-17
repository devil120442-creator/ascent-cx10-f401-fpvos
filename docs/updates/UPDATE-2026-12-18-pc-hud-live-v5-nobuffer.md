# PC HUD 直播 v5：修「有 HUD 沒畫面」（2026-12-18，候選，未實機確認）

## 使用者回報

2026-12-18 00:10 使用者回報 v4「有 HUD 沒畫面」，猜測程式不支援 864。

## 判讀（原因）

不是 864 不支援，是 ffmpeg 參數問題，任何解析度都中：

- HUD 有畫面，證明 TS 有進來、Go 的 TS scanner 有解析到 HUD PID 0x102；沒畫面的是兩個 ffmpeg 解碼子程序（影像 + 音訊）。
- 舊版（v1–v4）給 ffmpeg 的輸入是 pipe 餵 TS，參數帶 `-fflags nobuffer+discardcorrupt`。host 重現：合成 1536x864@120 HEVC+AAC TS 用 pipe 餵、帶 nobuffer，影像 0 bytes、音訊 0 bytes；720p、1080p 合成串流同樣 0 bytes。同一組參數改檔案輸入就正常——這就是先前 host 測試（檔案輸入）沒抓到的原因。
- HW→SW→720 自動降級每一輪都保留 nobuffer，所以永遠救不回來，只剩 HUD 在黑底 placeholder 上。
- 已先讀 Dot 狀態（Dot 核對 v3，未提 ffmpeg 探測參數）。

## 改了什麼、為什麼改（只改 PC 程式，不動韌體/HUD 封包，預設仍 1080p60）

1. **拿掉 `-fflags nobuffer`**（影像、音訊兩個解碼器都拿）：pipe TS 輸入下它讓 ffmpeg 探測不完串流、零幀零聲。保留 `discardcorrupt` + `low_delay`。
2. **明確限制探測量**：`-probesize 1000000 -analyzeduration 1000000`。為什麼：不用預設值（5MB/5 秒）拖慢開播；host 即時餵入測試首幀約 0.6–1.1 秒，中途加入（等下一個關鍵幀）也正常出幀。
3. **參數抽成純函式 + 回歸測試**：`videoFFmpegArgs`/`audioFFmpegArgs`，測試釘住「不得含 nobuffer、必須有 probe 上限」，避免以後又加回去。

## 檔案

- DUMP：`C:\Users\user\Desktop\DUMP\FPVOS\cx10-pc-hud-live-v5.zip`（含中文 exe + readme，不含 Android 檔）
- `cx10-pc-hud-live-v5.exe` SHA-256 `f7b485eb…f653`；英文版 `cx10-pc-hud-live-v5-en.exe` SHA-256 `3ddf8906…45fa8`

## 驗證（host，未實機）

- 合成 1536x864@120 HEVC+AAC TS，pipe 餵入：舊參數影像/音訊皆 0 bytes；v5 參數影像 180 幀（1920x1080 BGRA，3 秒）+ 音訊 581,632 bytes PCM。即時速率餵入首幀約 0.6–1.1 秒；中途加入串流正常。
- go vet/test 中英 + Windows 交叉 vet PASS（含新增 nobuffer 回歸測試）。
- 未實機：真畫面/HUD/聲音、864p120 實流、N3450 硬解、拔插重連。

## 測試步驟

1. 眼鏡 r113+（建議 r117）、天空端連線（864p 模式即可，不用切）、SYSTEM > USB 直播 ON 且保持 ON，關 VLC/Android/iPhone 其他播放器（單一 viewer），USB 接 PC。
2. 解壓 DUMP zip，雙擊 `cx10-pc-hud-live-v5.exe`：約 1 秒應出畫面 + HUD + 聲音，狀態列 fps>0、RX 持續增加。
3. H/B/R/M/F 各看一次（N3450 按 R 切 720 比較流暢度）；同時錄影 2 分鐘；拔插自動重連。
4. 異常退 PC 直播 v5（VLC 版），視窗截圖 + `cx10-pc-hud-live-*.log` 傳回。

---

# PC HUD live viewer v5: "HUD but no picture" fix (2026-12-18, candidate, not hardware-confirmed)

User report 2026-12-18 00:10: v4 shows the HUD but no picture; the user guessed 864p was unsupported. It is not resolution-specific: both ffmpeg decoders were fed TS over a pipe with `-fflags nobuffer`, and ffmpeg then never finishes probing the pipe stream, producing zero video frames and zero audio at 720p, 864p and 1080p alike (host-reproduced with a synthetic 1536x864@120 HEVC+AAC TS over a pipe; the same args on a file input work, which is why earlier file-based host tests passed). The HUD still drew because the Go TS scanner parses PID 0x102 independently of ffmpeg, and the HW->SW->720 escalation kept nobuffer in every attempt so it could never recover. DOT-STATUS was read first (Dot reviewed v3, did not cover ffmpeg probe args).

Changes (PC program only, no firmware/HUD packet change, still 1080p60 default): drop `-fflags nobuffer` from both decoders, keep `discardcorrupt` + `low_delay`, and bound probing explicitly with `-probesize 1000000 -analyzeduration 1000000` so startup stays ~0.6-1.1 s (host drip test; mid-stream join also verified). Args are now pure builder functions with a regression test pinning "no nobuffer, probe bound present".

Host verification: synthetic 1536x864@120 TS via pipe, old args 0 bytes video+audio, v5 args 180 frames at 1920x1080 BGRA + 581,632 bytes PCM; go vet/test zh+en and Windows cross-vet pass. Not hardware-confirmed: real picture/HUD/audio, live 864p120, N3450 hardware decode, replug. Test: goggles r113+ (r117 recommended), 864p mode is fine, USB Live ON, single viewer, run the exe; expect picture+HUD+audio in ~1 s; fall back to PC stream v5 (VLC) with a screenshot + log on failure.
