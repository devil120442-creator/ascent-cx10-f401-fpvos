# Open8030 天空端音頻整合 phase 0（2026-12-15）

候選、未實機確認。地面 r58 已實機確認：原廠天空端錄影聲音正確。

## 重要修正

`audio-air-unit-implementation-plan.md` 原前提「原廠送 AAC fmt2」已被
r57/r58 實機推翻：實際封包 **fmt3 = G.726LE 24kbps、8kHz mono、
LSB-first 打包**（stock 地面 `AV_CODEC_ID_ADPCM_G726LE` 0x11023）。
天空端新建照 fmt3 送，地面 r58 直接可解，不需 AAC 編碼器。

封包規格（port2 com-msg type6，8-byte header）：
`[6, 0x10, 3, seq&0x3f, pts_ms LE32]` + payload。
512 samples = 192 bytes/包，64ms/包，約 15.6 包/秒，24kbps。
（r57 實測 1090 包、516 AAC 幀、offset 47ms 與此吻合。）

## 本階段產出

- `cx10-air-audio-probe.exe`（中文，自用）SHA-256
  `17f565b76c8b86b1a8eb88a063d45e9292eb7d152efc9dda6d6ddc3bec51daf6`
- `cx10-air-audio-probe-en.exe`（English version）SHA-256
  `3f7f2ab3c22fda0875eb7535e48c97d745b4fccb62d97d118c0c62673ee38cd4`
- 原始碼 `upstream-integration/cx10-air-audio-probe-pc-src/`，
  go vet 中英 + test PASS。唯讀、無 YES/y、不寫入裝置。

## 判讀步驟

1. Lite+（fpvOS/Open8030 模式）接 PC USB、供電開機，等約 20 秒。
2. 雙擊中文探測 exe，log 傳回。
3. 判讀分支：
   - `/dev/ai`、`/dev/aenc`、`/dev/acodec` 存在 + ot_a* 模組已載入
     → 驅動就緒，進 phase 1 擷取驗證。
   - node 不存在 → 查載入器；模組在機上可由 start.sh 補 insmod，
     不是死路。
   - MPI 音訊符號預期 NOT found（出貨 libss_mpi.so 是子集）→
     phase 1 走完整 SDK 庫（問 gehee/OpenIPC）或自寫 AI shim +
     軟體 G.726LE 編碼（編碼器標準演算法，地面解碼器可反向驗證）。

## 後續階段

- Phase 1：mic 擷取存檔驗證（8kHz mono PCM，說話/敲擊可辨識）。
- Phase 2：kestrel-air cmd43 旗標 + 傳送執行緒送 fmt3 封包
  （閘門：連線 + 旗標 + 非高負載，照原廠）。
- Phase 3：Open8030 錄影實測同步/漂移，開關預設關。

## 風險與退回

- Phase 0 唯讀，零風險，不改天空端任何狀態。
- Phase 1 起天空端程式變更只在 kestrel-air 層，異常退回原版
  kestrel-air/重刷 fpvOS 天空端映像即可，不碰 kernel/DTB/radio。
- MPI 庫版本須與機上 ot_*.ko 同 SDK build（B051），不符不用。
