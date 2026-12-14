# lou-base r42（2026-12-14）錄音候選版（路 A），未實機確認

基底 r41。回復保留 `cx10-install-lou-base-r41.exe` / r23。
使用者原廠錄影有音軌（AAC 44.1kHz 立體聲約 57kbps），選路 A：
原廠天空端＋stock bb_demo＋lou-base 眼鏡，接收/解碼/mux。

## 原因及解法（候選，非根因宣稱）

fpvOS 錄影原本完全不接音訊鏈：不送 enable 命令、port2/port3 的
音訊封包被分派丟棄、DVR 單軌。stock 逆向（ar_ldy_gnd DWARF）證實
原廠作法：錄影啟動送 sky cmd **43（十進位，0x2B）**
`SG_MSG_ID_SET_AUDIO_SEND_EN`、payload `[0x00,en]`，停止送 en=0；
天空端回傳 8-byte header 音訊封包（fmt 3 = G.726 8kHz mono
24kbps、fmt 2 = AAC 8kHz mono），原廠解 PCM 後編 AAC 再 mux。

r42 解法：
- DVR 選單新增「錄音」開關（`dvr_audio_record`，預設關；控制 ID
  英文不翻譯，字型子集補「音/聲/下」並重烘）。開關關＝維持現行
  單軌檔案完全不變。錄影中途切換開關，下次錄影生效。
- 開關開且錄影啟動（REC/自動錄影皆同）送 cmd43 en=1、停止 en=0，
  走既有可靠設定佇列（ACK 重送、逾時 1000ms、最多 3 次）。
  注意 cmd43 是十進位，0x43 已被 kestrel-air 的 max-exp 佔用。
- 兩入口都接：(A) port2 com-msg type 6；(B) port3 PS frame
  type 2（現有 42-byte header 即 PS header 去掉 start code，
  h[3]=2、長度 h[4..7]、尾 magic EE 29 55 9F，整包分流不切碎）。
  Lite+ 實際走哪條未知，log 計數判讀（見驗證）。
- fmt 3 G.726 自寫 ITU-T G.726 解碼（MSB-first 打包），升頻 x2
  線性內插，vo-aacenc 0.1.3（Apache-2.0，tarball SHA 與 Buildroot
  package hash 一致）編 AAC-LC **16kHz mono 32kbps** 落檔。
  選 16k 不選 8k：8kHz AAC-LC 部分播放器不收；不選 44.1k 立體聲：
  G.726 只有 8kHz mono，升頻立體聲只是灌水且加重負載。16k mono
  相容性佳、A53 負載可忽略（每 64ms 一幀）。
- fmt 2（AAC 8k）封包 r42 只計數丟棄（幀邊界未知）；若 log 顯示
  只有 fmt_other 在漲，下一輪做 passthrough。
- 同步：首包 pts_ms 對首張影像 capture stamp 算 offset，log 記錄；
  offset 正補靜音、負裁頭；|offset|>2s 判定時鐘無關、對齊到達
  時間；封包遺失造成 pts 跳躍補靜音維持同步（單次上限 1s）。
  漂移不校正。
- 無音訊封包時：開關開先加音軌（moov 時機限制），正常停止
  finalize 後空音軌自動消失、檔案照常可播；斷電留下的 fMP4
  帶空音軌，host ffprobe 可讀，實機播放器未驗。
- minimp4 fragment 狀態改 per-track（音訊插入不再 flush 未完成
  picture）；斷電恢復（dvr_recover）改多軌 finalize，空音軌丟棄；
  相簿 HUD 匯出音軌透傳（取代原檔不丟聲音）；相簿時長讀第一軌
  （影像）不變；眼鏡內播放找 HEVC 軌、忽略音軌不變。
- kernel/DTB/radio 設定不變。

## 交付

- `analysis/lou-base/fpvos-cx10-lou-base-r42.fwu` 21,615,274
  SHA-256 `f6f9f1a049c93c778adb49ffd8c30da18a8ade2f3edd87b7b0574e48e13c5556`
- `upstream-integration/cx10-install-lou-base-r42.exe`
  SHA-256 `f5bd3eeebcdd3db333b100b5f6e120dcfa3f9b0263f07dca64ce94d4b635f5b5`
- `upstream-integration/cx10-install-lou-base-r42-en.exe` (English version)
  SHA-256 `15443b0e33ce1233353a77b92ecd27572f685cc9fd5221bec2af93a5959d037b`
- zh runtime 8,437,760（aarch64 gcc，KG_REV `ac54934-zh-r42`，
  SHA-256 `e03a372e705444216e99a2ad604a2ee375dc495ddeef58712e9873dc983c5f8b`）
- go vet/test 中英 PASS（build-r42.sh）；安裝工具無 YES/y、
  preflight、單一 log 含 UART boot log（沿用 r41 工具）

## host 測試（已跑）

- G.726：ITU 方程手算向量 exact；ffmpeg 編碼 3 秒訊號我方解碼
  與 ffmpeg 解碼 SNR 相當（ffmpeg 非 ITU bit-exact，已註明）。
- AAC：vo-aacenc 16kHz mono 產出 ffprobe 驗證（aac/16000/1ch）。
- minimp4 雙軌 fMP4：finalize 與未 finalize（模擬斷電）ffprobe
  皆讀到影像+音軌與正確時長。
- in-tree `audio_record_test`：雙軌錄影、無封包空軌消失、開關關
  單軌、斷電恢復雙軌/空軌、export source 讀音軌，全部 PASS；
  產出檔 ffprobe：hevc + aac 16000Hz mono。
- 既有 export_test PASS；stream_recorder_test 有一項 legacy 資料夾
  失敗，r41 原始碼同邏輯（零幀停止報錯與測試預期不符），非 r42
  回歸。

## 驗證（未實機確認）

1. 刷 r42，等背光 10–20 秒判讀顏色；DVR 選單確認「錄音」列顯示
   正常（非缺字）。
2. **原廠天空端＋STOCK 模式**（長按 REC 3 秒切換確認為 STOCK），
   DVR「錄音」開 ON，錄影約 30 秒（對天空端說話/敲擊），停止。
3. log 判讀：
   - `audio: send ON (sky cmd 43)` 與 `ar8030: set audio send = 1
     (cmd 0x2B)`、ack accepted。
   - `audio: port2_pkts=N port3_pkts=M`：哪邊漲就是走哪條入口。
   - 前 3 包 hex dump：header 應為 `06 10 03 ..`（port2）或
     `.. 10 03 ..`（port3），fmt=3。
   - 停止 log `DVR: audio port2_pkts=.. fmt3=.. aac_frames=..
     offset_ms=..`：aac_frames 約為秒數/0.064。
4. 檔案判讀：SD 卡錄影檔應有 AAC 16kHz mono 音軌，聲音與畫面
   大致同步；相簿匯出含 HUD 後音軌仍在。
5. 判讀分支：兩邊計數都 0＝enable 未生效或天空端不送（回傳
   log）；只有 fmt_other 漲＝天空端送 AAC 8k，下一輪 passthrough；
   有音軌但聲音怪＝回傳前 3 包 hex（bit packing 判讀）；
   offset_ms implausible＝時鐘無關、已對齊到達時間，看同步程度。
   異常刷回 r41 或 r23。
