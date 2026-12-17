# PC HUD 直播 v12：有 HUD 無畫面無聲音修復／原生解析度+原生幀率／警報預設關閉（2026-12-18，候選，未實機確認）

使用者 01:07 回報 v11「有hud 無畫面無聲音」，並指示：解析度不要降、進來什麼解析度幀數就用什麼、警報預設關閉。已先讀 Dot 狀態（Dot 核對 v11，blob `77f64b71`）——Dot 在 v11 審查已預警兩個嫌疑，本次症狀吻合。

## 問題原因

HUD 是 Go 程式自己解析 TS 私有 PID 繪製，不經 ffmpeg；畫面與聲音都經 ffmpeg 解碼。v11 兩個改動可讓兩個解碼器同時零輸出：(1) 探測縮到 200k/100ms——音訊 PES 每 128ms 一包，100ms 分析窗可能在第一包音訊前結束；中途加入串流時 SPS/參數集可能落在 200KB 之後，視訊串流也認不到。(2) 新增的 `fps,hwdownload,format=bgra` 在 `-hwaccel auto` 下不保證解碼輸出是硬體幀、也沒選相容的軟體像素格式，N3450 上 filter graph 可能整條失敗不出畫面。host 合成測試 SPS 在串流開頭、且無 d3d11va，兩點都測不到。

## 改了什麼、為什麼改（只改 PC 程式，不動韌體）

1. **探測恢復 1M/1M**（v5 已實機有畫面的值），拿掉 `-thread_queue_size 4`。為什麼：先認得到串流才有畫面聲音，延遲其次。
2. **拿掉 hwdownload**，回到 v10 解碼 graph（`-hwaccel auto` + `format=bgra`）。為什麼：v10 實機有畫面，v11 的 hwdownload 是新增變因。
3. **原生解析度+原生幀率直通**：拿掉 fps 丟幀濾鏡與 30/60 上限（T 鍵無作用），864p120 進來就 1536x864@120 出；狀態列不再顯示 @上限，fps 是實測值。手動 R 仍可切 720/1080（使用者自己按才變）。
4. **永遠不自動降解析度/幀率**：卡住以同樣原生尺寸/幀率重同步清積壓；20 秒內再卡只切 HW->SW 解碼；noframe 同樣只切 SW。為什麼：使用者明確指示進來什麼就用什麼。
5. **警報預設全部關閉**：電池/RC 原本預設 ON，改五項全 OFF；舊 `cx10-hud-alarms.json` 仍會覆蓋預設，按 A 逐項關或刪檔才全關。

誠實註明：原生 864p120 全幀率 BGRA 約 635MB/s，N3450 負荷重，可能卡頓/重同步閃一下；程式不會偷偷降解析度或幀率。

## 檔案

- DUMP：`C:\Users\user\Desktop\DUMP\FPVOS\cx10-pc-hud-live-v12.zip`（含中文 exe + readme，不含 Android 檔）
- `cx10-pc-hud-live-v12.exe` SHA-256 `c7433c10…2fa4`；英文版 `cx10-pc-hud-live-v12-en.exe` SHA-256 `c503cf54…f576` [English version]
- 原始碼 `tools/cx10-pc-hud-live-pc-src/`（exe/zip 未附公開庫）；不動韌體（需 r113+ HUD、r115+ 技巧、Lite+ 麥克風才有聲音）。

## 驗證

- build.sh 全跑：gofmt、go vet/test 中英 + Windows 交叉 vet PASS。測試更新：escalate 永不改解析度/幀率、原生參數無 scale/fps/hwdownload、探測 1M、無 thread_queue_size、警報預設全 OFF。
- 合成 1536x864@120 HEVC（intra-refresh）+AAC TS 管線驗證新參數：視訊恰好 240 幀原生 1536x864 BGRA（1,274,019,840 bytes）、音訊 PCM 389,120 bytes，影音都出。
- 未實機：N3450 原生 120fps 流暢度/延遲、聲音、重同步頻率。異常退 PC HUD v10。

## 測試步驟

1. 眼鏡 r117、天空端 864p120 連線（Lite+ 麥克風）、SYSTEM > USB 直播 ON 且保持 ON，關其他播放器（單一 viewer），USB 接 PC。
2. 解壓 DUMP zip，雙擊 `cx10-pc-hud-live-v12.exe`：狀態列 `NATIVE 1536x864 src1536x864`、fps 接近來源幀率、AUD 增加；有畫面+HUD+聲音，看至少 2 分鐘，解析度/幀率不應自己變小。
3. 按 A 確認警報五項預設關閉（舊設定檔存在時先刪 `cx10-hud-alarms.json` 再開）。
4. 異常退 PC HUD v10，截圖狀態列 + `cx10-pc-hud-live-*.log` 傳回。

---

# PC HUD live viewer v12: HUD-only no picture/no sound fix, native resolution + native frame rate, alarms default off (2026-12-18, candidate, not hardware-confirmed)

The user reported v11 shows HUD but no picture and no sound, and directed: never drop resolution, use whatever resolution and frame rate come in, alarms default off. Dot's v11 review had flagged both suspects. Cause: HUD is drawn by the Go scanner, but picture/sound go through ffmpeg; v11 probing at 200k/100k can end before the first 128 ms-cadence audio PES and before a mid-GOP SPS, so neither decoder identifies its stream, and the new explicit hwdownload after -hwaccel auto is not guaranteed a hardware frame or compatible pixel format on the N3450, so the graph can emit nothing. v12 restores v5 probing (1M/1M), removes hwdownload (back to the v10 graph), removes the fps drop filter and 30/60 cap (source rate passes through, T is a no-op), removes -thread_queue_size 4, and escalation never changes resolution or fps again -- a stall resyncs at the same native size/rate, a repeat stall only switches HW -> SW decode. All five low-value alarms default OFF (an existing cx10-hud-alarms.json still overrides; delete it or toggle via A). Native 864p120 BGRA is ~635 MB/s, heavy on the N3450; the viewer will resync rather than silently degrade. Host tests pass; synthetic 864p120 pipe test yields all 240 native frames plus audio PCM. Not hardware-confirmed; fall back to PC HUD v10. [English version]
