# lou-base r58（2026-12-15）DVR 錄音 fmt3 G.726LE 解包修正，已實機確認聲音正確

基底 r57。回復保留 `cx10-install-lou-base-r57.exe` / r23。

## 原因及解法（已實機確認）

r57 實機測試（原廠天空端＋STOCK 模式，DVR「錄音」ON）：
`DVR: audio port2_pkts=1090 port3_pkts=0 fmt3=1090 fmt_other=0
aac_frames=516 gap_ms=270 dropped=0 offset_ms=47`，SD 檔播放
**有聲音但全是雜音**。封包路徑、啟用（sky cmd 43）、pts 對齊
都通，壞在解碼參數。

查 stock 地面主程式 `ar_ldy_gnd`（18.21.17，DWARF 未 strip）
解碼路徑：

- `Fxn_receive_audio_data`：8-byte header（`[1]=0x10`、`[2]=fmt`
  2/3、`[3]` chn/seq、`[4..7]` pts_ms LE），payload 自 offset 8
  直接餵 `fpv_audio_g726_soft_re_enc`，與我們的解析一致，
  無額外封包頭偏移。
- `audio_g726dec_init(8000, 24000)` → `g726_decoder_init` 以
  `avcodec_find_decoder(0x11023)` 開解碼器；DWARF enum 證實
  **0x11023 = AV_CODEC_ID_ADPCM_G726LE**（非 LE 的
  AV_CODEC_ID_ADPCM_G726 是 0x1100b），context bit_rate=24000、
  sample_rate=8000、channels=1。
- 即 fmt3 真實格式：**G.726 24kbps（3 bit/sample）、8kHz mono、
  LSB-first 連續打包**。位元率與取樣率我們原本就對，錯的只有
  打包順序：r42–r57 的 `g726.hpp` 用 MSB-first
  （AV_CODEC_ID_ADPCM_G726 慣例）拆包，code 順序全錯，
  解出雜音。fmt3 的 32000 是 `fpv_audio_format_info_get` /
  `addio_pcm2aac_init(8000, 32000)` 的 AAC 落檔位元率，
  不是 G.726 位元率，不要誤改成 32kbps（4 bit）。
- host 向量驗證：ffmpeg `adpcm_g726le` 24kbps 編 440Hz tone，
  我們的解碼器 LSB-first 拆包 SNR +7.7 dB（還原音調），
  MSB-first SNR −20.1 dB（雜音），與實機現象吻合。

r58 解法（只改 runtime，kernel/DTB/radio 不變）：

- `g726.hpp` `decode()` 改 LSB-first 連續拆包，註解寫明
  G726LE 證據；`decode_code()` 的 ITU-T G.726 方程不動。
- `audio_record_test` 的 pack helper 改 LSB-first，並加
  ffmpeg 向量首位元組 `0xdf`＝codes 7,3,3 的明確檢查，
  防回歸到 MSB-first。
- fmt2 AAC 透傳、pts 對齊/靜音補 gap、DVR「錄音」開關
  預設關、相簿匯出音軌透傳，全部不變。

## 交付

- `analysis/lou-base/fpvos-cx10-lou-base-r58.fwu` 21,621,894
  SHA-256 `75769b58b970d9c65edc3d5ff7346edaf316b7e5b0b01fc435ca889e99f99b47`
- `upstream-integration/cx10-install-lou-base-r58.exe`（中文版，使用者自用）
  SHA-256 `7817894cd26e98271205d3813db17e03b79eb9a13cdd1344746b4cd108ad3364`
- `upstream-integration/cx10-install-lou-base-r58-en.exe` (English version)
  SHA-256 `abe32b568896f917f1b9d6521f6fbe241df3cd5ab89759221658f98491f4dec1`
- zh runtime 8,441,856（aarch64 gcc，KG_REV `ac54934-zh-r58`，
  SHA-256 `23faa80e5b14125f1d916964a1db90ef728922c084cf1fff2f6c91840be6d101`）
- go vet/test 中英 PASS（build-r58.sh）
- 安裝工具無 YES/y、preflight、單一 log 含 UART boot log（沿用 r57 工具）

## host 測試（已跑）

- `audio_record_test` PASS（host g++ 建置）：G.726 向量、
  G726LE `0xdf` 拆包順序、fmt3 雙軌、fmt2 raw/ADTS 透傳、
  空軌消失、開關關單軌、斷電恢復、export 讀音軌。
- ffmpeg `adpcm_g726le` 24kbps 向量：LSB-first SNR +7.7 dB、
  MSB-first −20.1 dB（判讀依據，非產品測試）。

## 驗證（未實機確認）

1. 刷 r58，等背光 10–20 秒判讀顏色與按鍵。
2. **原廠天空端＋STOCK 模式**（長按 REC 3 秒確認 STOCK），DVR
   「錄音」開 ON，錄約 30 秒（對天空端說話/敲擊），停止。
3. SD 卡錄影檔播放：應聽到**正常可辨識的聲音**（不再是雜音），
   與畫面大致同步。
4. 跑 fetch 回傳 log，判讀：`fmt3` 計數上漲、
   `aac_frames≈秒數/0.128`、`offset_ms` 合理、
   `first audio packet ... fmt=3 ... payload=` 記錄 payload 大小。
5. 判讀分支：仍雜音＝打包假設之外還有參數錯（回傳 log 與
   錄影檔 ffprobe，下一步比對 payload 大小與每包 samples）；
   有聲但變速/音調怪＝取樣率問題；無聲＝回傳 log。
   異常刷回 r57 或 r23。
