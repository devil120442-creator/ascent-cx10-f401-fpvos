# 天空端音頻韌體（Ascent Lite+ / fpvOS）

這是**部署到已刷 fpvOS 的天空端的音頻韌體**，不是完整刷機映像（.img）。
天空端必須先是 fpvOS（原廠天空端請先用一鍵刷天空端工具或官方 Flasher 刷 fpvOS），
再部署本包，錄影才會有聲音。僅 Lite+（board 472，有麥克風）支援；Lite 無麥克風不支援。

## 內容

- `kestrel-air-audio.bin` — 音頻版 kestrel-air（ARM softfp，124,972 bytes，
  SHA-256 `6f3eb89d12c3eae9d538302a32d3126bbc3c33830ea53a6412ddc4ae4929a630`）。
  cmd43 啟用時擷取麥克風、G.726LE 24kbps 編碼、fmt3 封包送地面；
  地面眼鏡 r58 已能解碼錄影，STOCK/Open8030、各解析度都帶音軌。
- `cx10-air-audio-deploy-v4.exe` — 中文一鍵部署工具（自用中文版），
  SHA-256 `42af8319556bc8b8b4951feb2c9202a17f4aa5c2cb1e52ac7bdce70fa9fb11b2`。
  內嵌上述 binary，不需另外處理 .bin。
- `cx10-air-audio-deploy-v4-en.exe` — English version，
  SHA-256 `35b36f801e6d933627805fa80641473a11e2a867db5be1b384b14f0909279646`。

v4 修復：board 檢查改以 serial 身分（cmd60，FPV-Ascent-Sky-472）為準，
SSH 讀取被截斷回空值不再誤擋部署；SSH 與 serial 衝突仍中止不寫入。
部署前先在 /tmp 試跑 --help 驗證 loader/vendor libs，成功才替換；
原版備份為 `kestrel-air.orig-phase2`，可退回。

## 用法

1. Lite+ 供電、天線裝好、刷機線接 PC、關閉 Flasher。
2. 雙擊中文版 exe（英文使用者用 -en 版）。
3. 工具自動切網路模式、SSH、上傳、試跑、備份、替換、重開機驗證。
4. 眼鏡 Open8030 確認畫面，DVR「錄音」ON 錄 30 秒說話，確認 SD 檔聲音正確。

異常退回：`cx10-air-audio-rollback-v2.exe` 還原原版 kestrel-air。
音頻版已於 2026-12-15 實機確認聲音正確；v4 工具本身未實機確認。
