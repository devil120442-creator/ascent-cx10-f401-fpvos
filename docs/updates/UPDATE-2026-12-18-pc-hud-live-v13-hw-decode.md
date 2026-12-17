# PC HUD 直播 v13：原生 864 只 41fps 軟解卡頓修復／GPU 硬解自動偵測／狀態列清晰（2026-12-18，候選，未實機確認）

使用者影片回報 v12「一點都不順」，影格狀態列 `NATIVE 1536x864 src1536x864 41 fps ... SW`，並指出下面狀態列字模糊，要求自動偵測 GPU 硬解。已先讀 Dot 狀態（Dot 核對 v12）——Dot 已指出 864p120 約 637MB/s raw BGRA、16ms timer 顯示管線不可能完整呈現 120fps、狀態 FPS 是解碼計數不是上屏計數。

## 問題原因

1. **41fps 軟解卡頓**：v12 把來源每一幀都下載轉 BGRA（864p120 約 637MB/s 管線）、每幀在 Go 合成 HUD，但面板 60Hz、視窗 timer 本來就丟掉一半沒顯示的幀。N3450 被管線塞滿 → tee 佇列滿 → session 卡住 → 程式從 `-hwaccel auto` 直接降成軟解；軟解 HEVC 864p 在這台約 41fps，就是影片的卡。不是解析度問題，是「轉換了看不到的幀」＋「硬解一卡就整條丟掉」。
2. **狀態列模糊**：狀態列畫在原生尺寸（1536x864）overlay 裡，跟畫面一起被 GDI COLORONCOLOR 最近鄰縮到視窗大小，小字被縮糊。

## 改了什麼、為什麼改（只改 PC 程式，不動韌體；解碼仍原生解析度＋原生幀率，不降）

1. **GPU 硬解自動偵測＋階梯**：啟動讀 ffmpeg `-hwaccels`，只試這台 GPU 真有的路徑，順序 QSV → D3D11VA → DXVA2 → 軟解；一條卡住換下一條，不再直接掉軟解。狀態列/log 顯示實際路徑（QSV/D3D11VA/DXVA2/SW）與偵測結果。為什麼：auto 一卡就軟解是 41fps 的直接原因；盲試不存在的路徑又白等一輪卡住。
2. **轉換限面板更新率**：自動偵測面板 Hz（GetDeviceCaps VREFRESH，異常值退 60），fps 濾鏡放在 `format=bgra` 之前，只下載/轉換/傳輸要上屏的幀（637→約 318MB/s）；硬解本身照樣以來源 120fps、原生 1536x864 解碼，解析度不變、解碼幀率不變，丟的只是面板物理上顯示不出來的幀。
3. **HUD 合成只做上屏幀**：從 reader（每幀）移到 paint（真正顯示的那幀、只合一次），不再合成被 timer 丟掉的幀。
4. **狀態列 GDI 原生字**：不再烘進 overlay，改 paint 後以視窗解析度用 ClearType 字體畫在底部黑條，任何解碼解析度都清晰；狀態列 fps 改「解碼輸出/上屏」雙數字（Dot 建議分列）。
5. 軟解最後手段加 `-threads 0 -skip_loop_filter all` 提速（畫質小損，只在三條硬解都失敗時）。

誠實註明：面板 60Hz 上屏上限就是 60fps，120fps 來源不可能在這台完整呈現；v13 保證的是原生解析度解碼、硬解不掉軟解、上屏滿面板更新率。若三條硬解路徑在這台都卡，仍會落到軟解約 41fps，log 的偵測/路徑行可判讀。

## 檔案

- DUMP：`C:\Users\user\Desktop\DUMP\FPVOS\cx10-pc-hud-live-v13.zip`（含中文 exe + readme，不含 Android 檔）
- `cx10-pc-hud-live-v13.exe` SHA-256 `1f22e4ab…65e3`；英文版 `cx10-pc-hud-live-v13-en.exe` SHA-256 `2c740bfa…6a6b` [English version]
- 原始碼 `tools/cx10-pc-hud-live-pc-src/`（exe/zip 未附公開庫）；不動韌體（需 r113+ HUD、r115+ 技巧、Lite+ 麥克風才有聲音）。

## 驗證

- build.sh 全跑：gofmt、go vet/test 中英 + Windows 交叉 vet PASS。測試更新：硬解階梯 qsv→d3d11va→dxva2→軟解永不降解析度/幀率、原生參數 fps=面板率在 format=bgra 前、無 scale/hwdownload、軟解參數、面板率異常退 60。
- 合成 1536x864@120 HEVC+AAC TS 管線新參數（fps=60,format=bgra）：3 秒出恰好 180 幀原生 1536x864 BGRA（955,514,880 bytes），轉換量減半、尺寸不變。
- 未實機：N3450 QSV/D3D11VA 哪條通、上屏是否滿 60、延遲、聲音、狀態列清晰度。異常退 PC HUD v12。

## 測試步驟

1. 眼鏡 r117、天空端 864p120 連線（Lite+ 麥克風）、SYSTEM > USB 直播 ON 且保持 ON，關其他播放器（單一 viewer），USB 接 PC。
2. 解壓 DUMP zip，雙擊 `cx10-pc-hud-live-v13.exe`：狀態列 `NATIVE 1536x864 src1536x864`、fps 約 60/60、路徑 QSV（或 D3D11VA/DXVA2）不是 SW、AUD 增加、狀態列字清晰；有畫面+HUD+聲音，看至少 2 分鐘不卡不重連。
3. 異常退 PC HUD v12，截圖狀態列 + `cx10-pc-hud-live-*.log` 傳回（log 含 `GPU hw decode detected` 與 `decoders started ... path=` 行）。

---

# PC HUD live viewer v13: native 864p stuck at 41 fps software decode fix, GPU HW-decode auto-detect, crisp status line (2026-12-18, candidate, not hardware-confirmed)

User video: v12 "not smooth at all", status line `NATIVE 1536x864 src1536x864 41 fps ... SW`, plus a blurry bottom status line; user asked for GPU hardware-decode auto-detection. Cause: v12 downloaded/converted every source frame to BGRA (864p120 ~637 MB/s pipe) and composited the HUD on every frame, although the 60 Hz panel/window timer discarded half of them unseen; the saturated N3450 filled the tee queue, the session stalled, and escalation dropped `-hwaccel auto` straight to software decode, which is ~41 fps for HEVC 864p on that CPU. The status text was baked into the native-size overlay and nearest-neighbour downscaled with the picture. v13 keeps native decode resolution and native decode rate and cuts only invisible work: startup reads ffmpeg `-hwaccels` and tries only the GPU paths this machine actually offers (QSV -> D3D11VA -> DXVA2 -> software, one stall walks one step instead of losing HW decode entirely, actual path shown in status/log); an fps filter at the detected panel refresh rate sits before `format=bgra` so only frames the panel can show are downloaded/converted/piped (~318 MB/s), while hardware decode still runs at the full source rate; HUD compositing moved from the reader to paint (shown frame only, once); the status line is drawn by GDI at window resolution with a ClearType font after the blit, and fps is shown as decoder/present. Software fallback adds `-threads 0 -skip_loop_filter all`. A 60 Hz panel cannot present 120 fps; v13 guarantees native-size decode, no silent drop to software, and full panel-rate presentation. Host tests pass; not hardware-confirmed, fall back to PC HUD v12. [English version]
