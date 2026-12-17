# PC HUD 直播 v7：修卡頓 / 斷線重連感（2026-12-18，候選，未實機確認）

## 使用者回報

2026-12-18 00:30 使用者回報 v6「Pc端有畫面了 但非常卡 一直斷線重連的感覺」。

## 判讀（原因）

先讀了 Dot 狀態（Dot 核對 v6，提醒 1080p60 DIB copy 理論增加約 498 MB/s、`-hwaccel auto` 配 CPU scale 在 N3450 無真機結果）。程式碼路徑判讀，未取得實機 log，不宣稱根因已證實：

- v6 預設 1920x1080@60：ffmpeg 把 864p 上採樣到 1080p、BGRA 管線約 498 MB/s 進 Go、HUD 合成、複製 8.3 MB 進 DIB、GDI 再下縮放到 N3450 的 1366x768 面板。1080 在該面板沒有畫質收益，負載卻是 720p 的 2.25 倍。
- 解碼跟不上時，128 chunk 的 tee 佇列填滿就整段 session 拆掉重連（`video decoder stalled`）；而自動降級（HW→SW→720）只在「零幀」時觸發，有畫面後卡住重連用的是同一組設定，於是卡頓→重連→卡頓循環，正是使用者說的斷線重連感。
- HUD overlay 每 100 ms 重新配置 8.3 MB canvas + sparse slice，約 83 MB/s 配置量，GC 停頓也加在卡頓上。

## 改了什麼、為什麼改（只改 PC 程式，不動韌體/HUD 封包）

1. **預設改 1280x720@30**（`-res`/`-fps` 可指定啟動值）：BGRA 管線約 110 MB/s，接近 N3450 面板尺寸。R 鍵切 720↔1080、新增 T 鍵切 30↔60 fps，強一點的 PC/外接 1080 螢幕可按 R+T 回 1080p60。狀態列顯示目前 `解析度@幀率`。
2. **tee 佇列改位元組上限 8 MiB**（原 128 chunk）：25 Mbps 下約吸收 2.5 秒突發/GC/繪圖停頓，不再一卡就拆 session；持續跟不上仍會觸發上限，延遲有界不無限長大。log 記錄佇列峰值。
3. **卡住自動降級、不重蹈同設定**：session 因 `decoder-stalled`/`stalled` 結束（即使已有畫面）依序降 1080→720→30 fps→軟體解碼，300 ms 快速重連；`noframe`（有資料零幀）維持 HW→SW→720→30 fps；`nodata`（眼鏡沒送）不降級。失敗原因以型別化 `sessionError` 傳給 session loop，降級動作寫 log。
4. **overlay 緩衝重用**：canvas 緩衝重用、sparse 三槽輪替（繪製下一槽時上一槽可能還在合成，不撕 HUD），消除 10 Hz 的大塊配置。
5. **scale 改 `fast_bilinear`**：觀眾畫面看不出 bilinear 差異，CPU 省一點；fps filter 在 scale 前，只有保留幀做 scale/format。

## 檔案

- DUMP：`C:\Users\user\Desktop\DUMP\FPVOS\cx10-pc-hud-live-v7.zip`（42,987,921 bytes，寫入大小已驗證、回報 `quarantined:true` 同前版標記，請確認資料夾實際看得到；含中文 exe + readme，不含 Android 檔）SHA-256 `6a8e8eee…dbec6d`
- `cx10-pc-hud-live-v7.exe` SHA-256 `5dd8ee27…a7b2f`；英文版 `cx10-pc-hud-live-v7-en.exe` SHA-256 `0bfabce3…9008`

## 驗證（host，未實機）

- go vet/test 中英 + Windows 交叉 vet PASS（build.sh 全跑；新增 escalate 卡住降級階梯、tee 位元組上限、fps/fast_bilinear 參數測試）。
- 合成 1536x864@120 HEVC+AAC TS pipe 餵入新參數（720p30）：影像 90 幀（3 秒@30，331,776,000 bytes BGRA）+ 音訊 584,032 bytes PCM。
- 未實機：N3450 實際流暢度/延遲、自動降級是否觸發、聲音同步、拔插重連。天空端解碼輸入仍是 864p120（720p30 只降輸出管線，不降解碼輸入），若仍卡，log 的降級/佇列峰值行可判讀下一刀（例如明確 QSV 路徑）。

## 測試步驟

1. 眼鏡 r113+（建議 r117）、天空端連線、SYSTEM > USB 直播 ON 且保持 ON，關 VLC/Android/iPhone 其他播放器（單一 viewer），USB 接 PC。
2. 解壓 DUMP zip，雙擊 `cx10-pc-hud-live-v7.exe`：預設 1280x720@30，狀態列 fps 應接近 30、畫面/HUD/聲音正常，看至少 2 分鐘確認不再卡頓重連。
3. 按 T 切 60 fps、R 切 1080 比較流暢度（N3450 預期 720p30 最順）；若切高後卡住，應自動降級快速恢復而不是一直重連。
4. H/B/A/M/F 各看一次；同時錄影 2 分鐘；拔插自動重連。異常退 PC HUD v6 或 PC 直播 v5（VLC 版），視窗截圖（狀態列）+ `cx10-pc-hud-live-*.log` 傳回。

---

# PC HUD live viewer v7: stutter / reconnect-loop fix (2026-12-18, candidate, not hardware-confirmed)

User report 2026-12-18 00:30: v6 has picture but is very stuttery and feels like it keeps disconnecting/reconnecting. DOT-STATUS was read first (Dot reviewed v6, noting the ~498 MB/s DIB copy at 1080p60 and untested `-hwaccel auto` + CPU scale on the N3450). Code-path diagnosis, no device log yet: v6 defaulted to 1920x1080@60, so ffmpeg upscaled 864p to 1080p and pushed ~498 MB/s of BGRA through a pipe, Go composited the HUD, copied 8.3 MB into a DIB and GDI downscaled to the 1366x768 panel, with no quality gain on that panel. When the decoder fell behind, the 128-chunk tee queue filled and the session was torn down, then reconnected with the same settings because escalation only ran with zero frames: stutter, reconnect, stutter. The HUD overlay also allocated an 8.3 MB canvas plus sparse slice at 10 Hz (~83 MB/s of GC pressure).

Changes (PC program only, no firmware/HUD packet change): default is now 1280x720@30 (~110 MB/s BGRA, near panel size; `-res`/`-fps` flags, R toggles 720/1080, new T toggles 30/60 fps, status line shows resolution@fps); the video tee queue is bounded by bytes (8 MiB, ~2.5 s of burst absorption at 25 Mbps, peak logged) instead of 128 chunks; a session ending in `decoder-stalled`/`stalled` auto-degrades 1080p -> 720p -> 30 fps -> software decode with a 300 ms reconnect even after frames arrived (`noframe` keeps HW -> SW -> 720p -> 30 fps, `nodata` never degrades), with typed session errors and logged degrade actions; overlay canvas/sparse buffers are reused (triple-buffered sparse slots); scale uses `fast_bilinear` after the fps filter. [English version]

Host verification: go vet/test zh+en and Windows cross-vet pass via build.sh, including new degrade-ladder, tee byte-limit and fps/fast_bilinear arg tests; synthetic 1536x864@120 HEVC+AAC TS via pipe with the new 720p30 args produced 90 frames (331,776,000 bytes BGRA) + 584,032 bytes PCM. Not hardware-confirmed: N3450 smoothness/latency, whether auto-degrade triggers, audio sync, replug. Note the decoder input is still 864p120; 720p30 only lightens the output pipeline. Test: goggles r113+ (r117 recommended), USB Live ON, single viewer, run the exe, expect 1280x720@30 near 30 fps for 2 minutes without the reconnect loop, try T/R to compare, fall back to PC HUD v6 or PC stream v5 (VLC) with a status-line screenshot + log on failure.
