# 8030 天空端音頻 phase1：麥克風擷取驗證候選版（2026-12-15）

**候選版，未實機確認。**

## 原因

- phase0 log（`cx10-air-audio-probe-20261215-013307.log`）證實：自動切網路模式成功、SSH 成功、`/dev/ai` `/dev/aenc` `/dev/acodec` `/dev/aio` `/dev/ab` 節點存在、ot_ai/aenc/acodec/aio 模組檔在機上。
- 出貨 `libss_mpi.so` 是子集，無 `ss_mpi_ai_*` 符號，無法直接呼叫 MPI 採集。
- 計畫文件原前提「原廠送 AAC fmt2」已被 r57/r58 實機推翻：實際 fmt3 G.726LE 24kbps、8kHz mono、LSB-first，地面 r58 已能解。天空端只需 PCM 採集＋軟體 G.726LE 編碼，不需 AENC/AAC。

## 解法

- 從原廠映像提取 `ar_ldyhs_sky` 逆向 AI ioctl（報告：`analysis/ascent-air/audio-phase1/REPORT.md`，shim：`ai_pcm_shim.c`）：
  - audio_init：`/dev/ab` ioctl `0x7307`、`/dev/sys` `0x5924`
  - `/dev/ai` bind `0x40045a00`、set_dev_attr `0x40285a01`（原廠值 `{8000,1,0,0,0,5,1024,1,1,0}`）、enable `0x5a03`、get_pool_id `0x80045a05`、AB pool info `0xc0287309`＋MMZ mmap
  - acodec cfg：reset `0x4100`、fs `0xc0044101`=1（8kHz）、input_mode `0xc0044102`=2、mic vol `0xc0044103`=30
  - direct get_frame `0xc0785a08`（VQE-bypass 正式路徑）、release `0x40705a09`
  - 鏡像原廠順序：init 後 ai_disable，enable 時 re-enable＋enable_chn
- shim 以 ARM32 靜態編譯（361,668 B stripped），嵌入一鍵工具。
- 一鍵工具（中英）：自動偵測 USB serial 切網路模式 → SSH 上傳 shim 到 `/tmp/ai_pcm` → 錄 10 秒 → 分段 base64 下載 PCM（SSH 截斷防護）→ 包 WAV＋算 RMS/peak 判讀。無 YES/y。

## 檔案

- `upstream-integration/cx10-air-audio-capture.exe`（中文版，自用）SHA-256 `7ab2f8aab76921550356dfac33a2b6e05a000c9b2efa5b1c01b95852669d187a`
- `upstream-integration/cx10-air-audio-capture-en.exe`（English version）SHA-256 `5d32db08e8d56d6df37d2f34b4583495b252727dd46e85f75374eceb6172297a`
- 原始碼 `upstream-integration/cx10-air-audio-capture-pc-src/`（含 `ai_pcm.bin`）
- go vet 中英＋test PASS；host 失敗路徑實跑確認進度/log 正常。

## 判讀步驟

1. Lite+ fpvOS 模式供電、刷機線接 PC、關閉 Flasher。
2. 雙擊中文版；看到「開始錄音」後對天空端說話/敲擊 10 秒。
3. 工具產出 log＋wav：RMS>50 且 peak>500＝擷取成立，播放 wav 確認可辨識，log+wav 傳回。
4. 無聲/失敗：log 傳回看每步 ioctl 回傳、pool 欄位、frame len/pts/seq。frame len 預期 2048 B（1024 samples）但未證，不要預設。
5. 風險：只寫 `/tmp`，不改天空端韌體；異常重開天空端即還原。audio_exit 可能拆共用狀態，standalone 測試可接受，嵌入 kestrel-air 時再評估。
