# PC HUD 直播 v10：修閃爍／巨大延遲／沒聲音（2026-12-18，候選，未實機確認）

使用者 00:52 回報 v9「畫面一直閃且延遲巨大」，接著「而且沒聲音」。三個症狀同一個循環：v9 每個 session 都清掉來源尺寸，SPS 只要比 pre-roll（2 秒／2 MiB）晚到，session 先以縮放 720p 啟動、晚到 SPS 再重連切原生、下一輪又清零再來一次——每輪重連就是一次畫面閃爍、音訊解碼器/waveOut 被殺掉還沒建立聲音、又重新緩衝數秒 TS（pre-roll＋8 MiB tee 佇列，25 Mbps 約 2.7 秒）永遠追不到即時邊緣。Dot v9 審查已指出這個遲來 SPS 重連循環。

## 改了什麼、為什麼改

1. **記住來源尺寸，不再每輪重連**：上次確認的來源尺寸跨 session 保留，NATIVE 直接以該尺寸啟動解碼器（pre-roll 只在從沒看過 SPS 時）；晚到 SPS 確認同尺寸不重連。天空端斷線期間換模式時，第一個 SPS 尺寸不同才重連一次，且攜帶新 SPS 的那塊資料不再餵給舊尺寸解碼器（raw BGRA 無幀頭，舊尺寸會錯切幀造成亂畫閃爍，Dot v9 指出）。
2. **畫面只填黑邊，不再整片塗黑**：v4–v9 每幀 StretchBlt 前先把整個 client area 塗黑，N3450 上 GDI 縮放慢，黑底在幀與幀之間露出來就是閃爍。v10 只填 letterbox 黑邊，保留不白屏保證。
3. **延遲上限壓到約 0.7 秒**：tee 佇列 8 MiB→2 MiB（25 Mbps 約 2.7 秒→0.7 秒緩衝；解碼跟不上時更早觸發自動降級手動 720，不再越積越晚）；ffmpeg 探測量減半（probesize/analyzeduration 1M→500k）＋`-max_delay 0`＋輸出 `-flush_packets 1`；幀佇列 2→1 只留最新幀。host 合成 1536x864@120 HEVC+AAC TS 管線滴餵驗證：新參數影音輸出位元組數與舊參數相同，首幀 0.27→0.12 秒，沒有重演 v5 nobuffer 零輸出。
4. **沒聲音可判讀**：音訊 tee 佇列 128→512 塊（丟塊會腐蝕 AAC PES 序列，ffmpeg 丟棄音訊到重新同步，聽起來就是沒聲音），丟棄計數寫 log；影音解碼器加 `-an`/`-vn` 減少 demux 負擔；首個 PCM 寫 log，狀態列新增 AUD 計數（AUD 0 = 沒收到聲音資料，AUD 增加但沒聲 = PC 輸出端問題）。
5. **overlay 合成持鎖**：Dot v7/v9 指出的 sparse buffer 三槽輪轉競態，videoReader 與 placeholder 合成改在 app lock 內完成。

## 檔案

- DUMP：`C:\Users\user\Desktop\DUMP\FPVOS\cx10-pc-hud-live-v10.zip`（42,991,768 bytes，含中文 exe + readme，不含 Android 檔，寫入大小驗證、quarantined:true 同前版標記，請確認資料夾實際看得到，勿繞過隔離）SHA-256 `c5dadfbc…f0b3`
- `cx10-pc-hud-live-v10.exe` SHA-256 `af0a8471…7a4bb`；英文版 `cx10-pc-hud-live-v10-en.exe` SHA-256 `d3d4e58b…5173` [English version]
- 原始碼 `tools/cx10-pc-hud-live-pc-src/`（exe/zip 未附公開庫）；不動韌體（需 r113+ HUD、r115+ 技巧、Lite+ 麥克風才有聲音）。

## 驗證

- build.sh 全跑：gofmt、go vet/test 中英 + Windows 交叉 vet PASS。新增測試：記住尺寸同尺寸 SPS 不重連/真換尺寸重連且 restartGen 遞增、tee 上限釘住 2 MiB、探測量釘住 500k；既有合成原生解碼整合、watchdog、警報測試全過。ffmpeg 新參數另以合成 864p120 TS 管線滴餵實測影音輸出不變、首幀更快。
- 未實機：N3450 閃爍是否消失、延遲實際值、聲音是否建立、原生 864p30 負荷與降級觸發。先讀了 Dot 狀態（Dot 核對 v9，遲來 SPS 循環/錯切幀/8MiB 延遲/overlay 競態，本版逐項處理）。

## 測試步驟

1. 眼鏡 r113+（建議 r117）、天空端連線（Lite+ 麥克風）、SYSTEM > USB 直播 ON 且保持 ON，關 VLC/Android/iPhone 其他播放器（單一 viewer），USB 接 PC。
2. 解壓 DUMP zip，雙擊 `cx10-pc-hud-live-v10.exe`：狀態列 `NATIVE 1536x864@30 src1536x864`、fps 接近 30、AUD 持續增加；畫面不閃、延遲約 1 秒內、有聲音，看至少 2 分鐘。
3. 按 R 切 720 比較流暢度與延遲；H/B/A/M/F 各看一次；同時錄影 2 分鐘；拔插自動重連且聲音應恢復。
4. 異常退 PC HUD v9 或 PC 直播 v5（VLC 版），視窗截圖（狀態列含 AUD）+ `cx10-pc-hud-live-*.log` 傳回（log 含 first audio PCM、audio tee drops、tee queue peak）。

---

# PC HUD live viewer v10: flicker / huge delay / no sound fix (2026-12-18, candidate, not hardware-confirmed)

The user reported v9 flickering with huge delay and no sound. All three share one loop: v9 cleared the source size every session, so whenever the SPS arrived later than the 2 s / 2 MiB pre-roll the session started scaled 720p, the late SPS restarted it at native, and the next session cleared the size again -- every cycle is a visible reconnect flicker, kills the audio decoder/waveOut before sound establishes, and re-buffers seconds of TS (pre-roll + 8 MiB tee queue, ~2.7 s at 25 Mbps) so the picture never catches the live edge. Dot's v9 review flagged this late-SPS loop. v10 remembers the last confirmed source size across sessions and starts native immediately (pre-roll only when no size was ever seen; a genuinely different SPS still restarts once, and the chunk carrying it is no longer fed to the old-size decoder, which mis-sliced raw BGRA frames). Paint fills only the letterbox bars instead of blacking the whole client area before every StretchBlt (the black flash between frames on the slow GDI downscale). The tee queue drops 8 MiB -> 2 MiB, probing halves with -max_delay 0 / -flush_packets 1, and the frame queue holds only the newest frame, capping buffered delay at ~0.7 s and degrading sooner when the decoder cannot keep up. Audio gets -vn, a deeper tee queue (dropped TS chunks corrupt the AAC PES sequence and read as "no sound"), first-PCM logging and an AUD counter in the status line. Overlay compositing now holds the app lock (Dot sparse-buffer race). Host tests pass; synthetic 864p120 TS pipe drip test shows identical A/V output bytes with the new ffmpeg args and a faster first frame. Not hardware-confirmed; fall back to PC HUD v9.
