# PC HUD 直播 v11：修 864 顯示 720／延遲約 1 秒（2026-12-18，候選，未實機確認）

使用者 00:59 回報 v10「不閃了，但延遲約 1 秒，且解析度不對，我開 864 120 下面顯示 720」，附影片。影格狀態列讀到 `1280x720@30 src1536x864 30 fps RX 30.0MB AUD 7.2MB HW`，且沒有 NATIVE 前綴——來源尺寸偵測正確（src1536x864），是原生 session 卡住一次（decoder-stalled）後自動降級成手動 720 就不再回來；積壓的佇列在 720 也排不掉（解碼只跑即時速度，積壓不會自己消失），所以延遲停在約 1 秒。已先讀 Dot 狀態（Dot 核對 v10：2MiB 只是視訊佇列不是端到端延遲、AUD 增加不證明喇叭有聲、GDI_ERROR 判定未修，本版逐項處理前後兩點）。

## 改了什麼、為什麼改

1. **第一次卡住先原生重同步，不直接降 720**：重型（原生 864/1080）尺寸第一次 stall 改以同樣尺寸重連、清掉積壓追回即時邊緣，狀態列顯示「原生尺寸重同步（清積壓）」；20 秒內再卡才降手動 720，狀態列寫明「PC 跟不上已降 720（R 回原生）」。為什麼：一次卡住可能是啟動/探測突發，不該永久丟掉使用者要的原生解析度；連續卡才是真的跟不上。
2. **串流佇列 2MiB→768KiB + 啟動 3 秒寬限**：佇列上限就是解碼跟不上時的穩態延遲（25 Mbps 下 2MiB 約 0.7 秒、768KiB 約 0.25 秒），壓低上限讓延遲有界、更早重同步；啟動寬限（硬上限 4MiB）讓 pre-roll flush 與 ffmpeg 探測突發不誤觸 stall 降級。
3. **paint 不再每幀複製整張畫面**：改 StretchDIBits 直接從 frame buffer 繪製（v4–v10 先 copy 進 DIB section 再 StretchBlt，原生 864p30 約 159 MB/s 複製量），GDI_ERROR 回傳正確檢查（Dot v4 指出），DIB+StretchBlt 降為有 log 的 fallback，黑底/黑邊保證不白屏不變。
4. **硬解先丟幀再下載**：`fps=30,hwdownload,format=bgra`（縮放版 `fps,hwdownload,scale,format=bgra`），只下載/轉換保留的 30fps；沒有明確 hwdownload 時 filter graph 可能在 fps 之前就把全部 120fps 下載轉 BGRA（864p 約 635 MB/s），正是原生跟不上、佇列填滿降級的可能主因。硬解找不到裝置時 hwdownload 會讓 graph 失敗，走既有 noframe 降級軟體解碼（軟體參數不含 hwdownload）。
5. **ffmpeg 緩衝再壓**：探測 500k/500k→200k/100k（探測期間到的幀輸出時已經舊了，解碼即時速度排不掉，探測窗直接變成永久延遲；host 滴餵實測首幀 lag 0.30s→0.12s，影音輸出不變）、`-thread_queue_size 4` 限制 demuxer 佇列、`-fps_mode passthrough` 不讓輸出同步扣幀。音訊小塊 100ms→20ms、waveOut 佇列上限 0.5s→0.3s。

## 檔案

- DUMP：`C:\Users\user\Desktop\DUMP\FPVOS\cx10-pc-hud-live-v11.zip`（42,993,029 bytes，含中文 exe + readme，不含 Android 檔，寫入大小已驗證、quarantined:true 同前版標記，請確認資料夾實際看得到，勿繞過隔離）SHA-256 `59838e71…f64`
- `cx10-pc-hud-live-v11.exe` SHA-256 `60963b83…777`；英文版 `cx10-pc-hud-live-v11-en.exe` SHA-256 `a64701bf…c74d` [English version]
- 原始碼 `tools/cx10-pc-hud-live-pc-src/`（exe/zip 未附公開庫）；不動韌體（需 r113+ HUD、r115+ 技巧、Lite+ 麥克風才有聲音）。

## 驗證

- build.sh 全跑：gofmt、go vet/test 中英 + Windows 交叉 vet PASS。新增/更新測試：第一次 stall 原生重同步、20 秒內再 stall 降 720 且狀態訊息正確、tee 768KiB 上限與啟動寬限/硬上限、HW 參數 fps 在 hwdownload 之前且軟體參數不含 hwdownload、-thread_queue_size/-fps_mode 釘住。
- 合成 1536x864@120 HEVC+AAC TS（intra-refresh）管線驗證：新參數（SW 路徑）恰好 90 幀 1536x864 BGRA、音訊 PCM 完整；即時滴餵首幀 lag 探測 500k 時 0.30s、200k/100k 時 0.12s。HW hwdownload 路徑 host 無 d3d11va 可測，未實機。
- 未實機：N3450 原生 864p30 是否守得住不降級、延遲實際值、聲音、重同步是否閃一下。異常退 PC HUD v10。

## 測試步驟

1. 眼鏡 r113+（建議 r117）、天空端 864p120 連線（Lite+ 麥克風）、SYSTEM > USB 直播 ON 且保持 ON，關 VLC/Android/iPhone 其他播放器（單一 viewer），USB 接 PC。
2. 解壓 DUMP zip，雙擊 `cx10-pc-hud-live-v11.exe`：狀態列應顯示 `NATIVE 1536x864@30 src1536x864`、fps 接近 30、AUD 持續增加；不閃、延遲明顯低於約 1 秒、有聲音，看至少 2 分鐘確認不降 720。
3. 若狀態列短暫顯示「原生尺寸重同步」後回到 NATIVE 1536x864，屬預期（清積壓）；若變 1280x720 且顯示「PC 跟不上已降 720」，代表原生連續卡兩次，按 R 回原生再看一次。
4. H/B/A/M/F 各看一次；同時錄影 2 分鐘；拔插自動重連。異常退 PC HUD v10，視窗截圖（狀態列）+ `cx10-pc-hud-live-*.log` 傳回（log 含 resync/degrade 原因、tee queue peak、first audio PCM）。

---

# PC HUD live viewer v11: 864p showing 720 / ~1 s delay fix (2026-12-18, candidate, not hardware-confirmed)

The user reported v10 no longer flickers but delays ~1 s and shows 720 while the air unit is 864p120. A video frame reads `1280x720@30 src1536x864 30 fps HW` with no NATIVE prefix: the source was detected correctly, but one decoder stall had auto-degraded the native session to manual 720 permanently, and the queued backlog never drained at realtime decode speed, pinning the delay at ~1 s. v11 resyncs at the same native size on a first stall (dumping the backlog to the live edge, reason shown in the status line) and only degrades to manual 720 on a repeat stall within 20 s; the tee bound drops 2 MiB -> 768 KiB with a 3 s startup grace (4 MiB hard cap) so the pre-roll flush and probing burst cannot trip a stall; paint blits StretchDIBits directly from the frame with no full-frame DIB copy (GDI_ERROR checked, DIB+StretchBlt as logged fallback); HW decode drops frames before hwdownload (`fps,hwdownload,...`) so only kept frames are downloaded/converted instead of all 120 fps; probing drops to 200k/100k with `-thread_queue_size 4` and `-fps_mode passthrough` (host drip test first-frame lag 0.30 s -> 0.12 s, identical A/V output); audio chunks 20 ms and the waveOut cap 0.3 s. Host tests pass; the HW hwdownload path is not host-testable and the build is not hardware-confirmed. Fall back to PC HUD v10. [English version]
