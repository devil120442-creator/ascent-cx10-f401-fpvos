# 8030 天空端音頻 phase2：kestrel-air 音頻傳送候選版（2026-12-15）

**已實機確認聲音正確（2026-12-15，deploy v3）。**

## 原因

- phase1 擷取成立（RMS 242、peak 7758、wav 可辨識）：Lite+ 麥克風 PCM 路徑通。
- fpvOS 天空端 kestrel-air 原本完全沒做音頻：cmd43（0x2b）只有 log stub，地面 r58 在 Open8030 模式錄影收不到聲音（原廠天空端＋STOCK 模式已可錄）。

## 解法

- 修補 kestrel-air（上游 pin `e075f6e8`，patch 與新模組在 `analysis/ascent-air/audio-phase2/`）：
  - `src/audio/audio.c`：cmd43 啟用時開 AI 擷取執行緒（ioctl 照 phase1 實機驗證路徑：acodec input_mode=2、vol=30、8kHz mono、direct get_frame），停用/錯誤時照原廠順序拆解；Lite（無麥克風）直接忽略。
  - `src/audio/g726_enc.h`：軟體 G.726 24kbps 編碼器，狀態更新與地面 r58 解碼器逐式鏡像，LSB-first 打包；host 驗證編碼→r58 解碼 SNR 31.4 dB、512 samples＝192 bytes。
  - 封包照原廠 fmt3：port2 com-msg type 6，header `[6,0x10,3,seq&0x3f,pts_ms LE]`＋192 bytes，512 samples/64ms 一包，經既有 `ground_send` 送出；pts 以樣本計數推進（單調、無漂移累積）。
  - 預設關：沒收到 cmd43 enable 不開 AI、不送封包，行為與原版相同。
- 以 ARM32 musl 交叉編譯（interpreter `/lib/ld-musl-armhf.so.1`，vendor libs 依賴清單與原版同形），stripped 125,000 bytes，SHA-256 `51cbd107b65f817ffad782077e2b60f74778a57d3e5389091ac4df43e061c395`。
- 一鍵部署工具（中英）：自動切網路模式 → SSH 身分檢查（board type 472 才寫）→ 上傳並驗 SHA-256 → 原版備份為 `/usrdata/fpv/air/kestrel-air.orig-phase2`（只備份一次、不覆寫）→ 原子替換＋sync → 重開機 → SSH 回來驗證程序。無 YES/y。

## 檔案

- `upstream-integration/cx10-air-audio-deploy.exe`（中文版，自用）SHA-256 `19046ed89306d865d866ac4b0ae824db17334e5377b532c207e1d1f23711c03a`
- `upstream-integration/cx10-air-audio-deploy-en.exe`（English version）SHA-256 `5aa4b5c6b8d8e27266c292cbc191de20b2dfdc70c0aca5759517a37f0de1d9c0`
- 原始碼 `upstream-integration/cx10-air-audio-deploy-pc-src/`（含嵌入 binary）；kestrel-air patch `analysis/ascent-air/audio-phase2/`
- go vet 中英＋test PASS；host 失敗路徑實跑（-wait 4）進度/log 正常；編碼器 host SNR 31.4 dB。

## 判讀步驟

1. Lite+ fpvOS 模式供電、刷機線接 PC、關閉 Flasher，雙擊中文部署 exe，等重開機後工具顯示 deploy done，log 傳回。
2. 眼鏡 r58 切 Open8030 模式（長按 REC 3 秒確認），連上天空端畫面。
3. DVR「錄音」開 ON，錄約 30 秒對天空端說話/敲擊，停止。
4. 眼鏡跑 fetch 看地面 log：`audio: port2_pkts` 增長、停止 log `fmt3=N`（約秒數/0.064）、`aac_frames≈秒數/0.128`；SD 檔播放應有可辨識聲音且大致同步。
5. 無聲判讀：port2_pkts=0＝cmd43 未到天空端或執行緒未起（查天空端 `/tmp/air.log` 的 `audio:` 行）；fmt3 漲但雜音＝編碼/打包問題，傳 log＋錄影檔。

## 退回路徑

- 工具加 `-rollback` 執行：還原備份原版 kestrel-air 並重開機。
- 或 SSH 手動：`cp /usrdata/fpv/air/kestrel-air.orig-phase2 /usrdata/fpv/air/kestrel-air && sync && reboot`。
- 最壞情況（新 binary 起不來、無畫面）：天空端仍可 USB serial 刷機模式重刷 fpvOS 映像；備份與部署都不碰 kernel/DTB/radio/GPT。
- 風險：替換的是天空端應用程式本體，若 binary 與機上 vendor libs 不相容會無影像（run-kestrel-air.sh 崩潰重開上限 3 次後停在 serial 可刷狀態）；部署前先確認眼鏡/天空端 bench 環境、不要裝機飛行測試。

## 實機確認結果

deploy v3 部署成功（trial run OK、DEPLOY-OK、重開 SSH 驗證通過），眼鏡 r58 Open8030 + DVR 錄音 ON 錄影有聲音且正確。退回工具 rollback v2 亦已實機驗證可還原原版並恢復畫面。
