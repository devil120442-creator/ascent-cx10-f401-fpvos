# lou-base r57（2026-12-15）DVR 錄音 fmt2 AAC 透傳候選版，未實機確認

基底 r56（PCF8563 時鐘已實機確認：`restored src=pcf8563`、`vl=0`、
關機期間時間前進）。回復保留 `cx10-install-lou-base-r56.exe` / r23。

## 原因及解法（候選，非根因宣稱）

r42 錄音候選版的前提已修正：原廠天空端實際送 **AAC-LC 8kHz mono
16kbps（fmt 2）**，不是 G.726（天空端反組譯證實，見
`upstream-integration/audio-air-unit-implementation-plan.md`）。
r42 對 fmt2 只計數丟棄，所以原廠天空端錄影不會有聲音。

r57 解法（只改 runtime，kernel/DTB/radio 不變）：

- DVR「錄音」開關（`dvr_audio_record`，預設關）不變：開關關＝單軌
  檔案完全不變；開後錄影啟動送 sky cmd 43 en=1、停止 en=0
  （r42 既有路徑）。
- fmt2 幀**透傳**進 8kHz AAC-LC mono 音軌（DSI `0x15 0x88`，
  每幀 1024 samples＝128ms）：payload 是 raw AAC 或 ADTS 包裝
  未實機證實，兩種都接受（ADTS 剝 header、可拆多幀），首包
  log 印 head hex 判讀。
- 同步沿用 r42 策略：首包 pts_ms 對首張影像 capture stamp 算
  offset；正補靜音幀、負裁頭幀、|offset|>2s 對齊到達時間；
  pts 跳躍（封包遺失）補靜音幀維持同步（單次上限約 1s）。
  靜音幀由 vo-aacenc 編碼產生。
- fmt3（G.726，其他機型路徑）改解碼後編 **8kHz** AAC 同軌
  （r42 是升頻 16kHz）；首包 fmt 決定該檔模式，另一 fmt 計數丟棄。
- 為何透傳不解碼重編 16kHz：地面端沒有 AAC 解碼器，faad2 是
  GPL-2.0-only 授權不適合連結；透傳是 phase 驗證步——先證實
  封包路徑與可聽，8kHz AAC-LC 部分播放器不收是已知取捨
  （ffmpeg/mpv 類可播）。若實機證實封包正常但播放器相容性
  成問題，下一輪再評估解碼器選型。
- 相簿 HUD 匯出音軌透傳、斷電 fMP4 恢復多軌 finalize 沿用 r42；
  無封包時空音軌 finalize 自動消失。

## 交付

- `analysis/lou-base/fpvos-cx10-lou-base-r57.fwu` 21,622,597
  SHA-256 `875343182bb2d0b1e68ac68cbfd6defb50bbd32a4a375d7caa88b38aa87f5c4d`
- `upstream-integration/cx10-install-lou-base-r57.exe`（中文版，使用者自用）
  SHA-256 `b7e109724e83f1135589c236537e0d0cfec37ca3c0da83f868815681aa69c57c`
- `upstream-integration/cx10-install-lou-base-r57-en.exe` (English version)
  SHA-256 `db065d0052830a1a6d914e91ecb619afbd761483fddd13adcf626ead0abeb7d0`
- zh runtime 8,441,856（aarch64 gcc，KG_REV `ac54934-zh-r57`，
  SHA-256 `fc16a4b61cbba3079bc18412fb63f4d23f3625cb15fe6011a02950f78c37ba98`）
- go vet/test 中英 PASS（build-r57.sh）
- 安裝工具無 YES/y、preflight、單一 log 含 UART boot log（沿用 r56 工具）

## host 測試（已跑）

- `audio_record_test` PASS：G.726 向量、AAC 8kHz 編碼、fmt3 雙軌
  （8kHz mono、DSI 0x15 0x88）、無封包空軌消失、開關關單軌、
  **fmt2 raw 與 ADTS 兩種封包透傳（幀 bytes 不變、duration 1024）**、
  斷電恢復雙軌/空軌、export source 讀音軌。
- fmt2 產出檔 ffprobe：hevc + aac 8000Hz mono。
- `export_test` PASS。

## 驗證（未實機確認）

1. 刷 r57，等背光 10–20 秒判讀顏色與按鍵；DVR 選單確認「錄音」列。
2. **原廠天空端＋STOCK 模式**（長按 REC 3 秒確認 STOCK），DVR
   「錄音」開 ON，錄約 30 秒（對天空端說話/敲擊），停止。
3. 跑 fetch 回傳 log，判讀：
   - `audio: send ON (sky cmd 43)` 與 ack accepted。
   - `DVR: first audio packet port2 fmt=2 ... payload=~256 head=...`：
     head 以 `fff1`/`fff9` 開頭＝ADTS，否則 raw AAC。
   - 停止 log `DVR: audio port2_pkts=N fmt2=N fmt3=0 aac_frames=~秒數/0.128
     offset_ms=...`。
4. SD 卡錄影檔：應有 AAC 8kHz mono 音軌，聲音與畫面大致同步；
   相簿匯出含 HUD 後音軌仍在。
5. 判讀分支：port2_pkts=0＝enable 未生效或天空端不送（回傳 log）；
   fmt2 漲但 aac_frames=0＝幀解析問題（回傳 head hex）；
   有音軌但無聲/怪聲＝回傳 head hex 與檔案 ffprobe；
   offset_ms implausible＝時鐘無關已對齊到達，看同步程度。
   異常刷回 r56 或 r23。
