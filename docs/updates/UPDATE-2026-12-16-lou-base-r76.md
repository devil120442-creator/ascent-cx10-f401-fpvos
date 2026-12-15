# lou-base r76（2026-12-16）雙模式錄影音頻接回，候選未實機

## 原因
Rebase r68–r75 上游 runtime 無音頻（fpvOS 原版不支援音檔），
錄影沒聲音。r58 已實機的雙模式音頻在舊樹 work-zh，本版逐 hunk
移植回 work-rebase，保留上游新功能（camera_track、CAM_LOCK、
Stats、校準/LEAD、r75 字形）。

## 解法
- radio：CAM_AUDIO_SEND（enum 最後）、CMD_SET_AUDIO_SEND_EN=43
  （十進位，payload {0,en}，stock/Open8030 雙模式都送）、
  set_audio_sink/set_audio_send、port2 type6 feed_audio_ctrl、
  port3 PS type2 音頻入口（magic 守衛）。
- recorder：g726.hpp（fmt3 G.726LE 24kbps 3bit 8kHz LSB-first）、
  aac_encoder + vo-aacenc 0.1.3（Apache-2.0）、stream_recorder
  音軌（pts 對齊、靜音填補、fmt2 passthrough/fmt3 encode）、
  dvr_audio_record 設定（預設關）。
- export：export_source 音軌讀取、ascent_export_writer
  set_audio/put_audio、ascent_export passthrough；dvr_recover
  雙軌 fragmented 修復。
- 選單：DVR > 錄音 OFF/ON（external control，apply 存設定，
  下次錄影生效）；cmd43 en 隨實際有音軌的錄影開/停。
  新字「麥克風」補入 zh_chars 兩份（607→611 含既有差異，
  實際 set 611）。
- 基底 r67 fwu 只換 runtime，瘦身版無 ui/1280x720。
- diff：analysis/lou-base/r76-audio.patch（tracked 累積；
  新增檔 dvr/g726.hpp、aac_encoder.*、third_party/vo-aacenc/、
  tools/test/audio_record_test.cpp、tools/zh_chars.txt 與舊樹相同）。

## 驗證（host，未實機）
- 交叉編譯 481 目標通過（僅 hwclock warning）。
- 主機 audio_record_test 通過：G.726 向量、AAC、雙軌錄影、
  空音軌、fragmented 雙軌修復、export 讀音軌。
- go vet/test 中英 PASS。
- 使用者確認 r75 字符 OK。

## 已知缺口
- 偶爾通電無 beep 不開機待查，不含此版。
- 多選匯出、編號、錄影延遲/防誤觸、radio_fw 顯示、
  persist 診斷仍未接回。

## 檔案
- cx10-install-lou-base-r76.exe（中文）SHA-256 77b266ddbda00632615d0939cc402f35fd42400bde8a8da6ecc07e6b57544c79
- cx10-install-lou-base-r76-en.exe（English）SHA-256 16a8556b2c27eaf70f3f5dde7f82c26c1d3ea2a067949913103ddb918fd091be
- fpvos-cx10-lou-base-r76.fwu 21,226,688 bytes SHA-256 c3af3926c129793ceeee00c1e8726c0de0735abcb8173d170a53e72c109a48a5（餘裕 531,264）
- runtime 瘦身 8,040,448 bytes SHA-256 00b78ff7e8830807340a69b2b5e1ea2e908639ad135a1a8acd22afe74ec0babf

判讀：刷 r76 後 DVR > 錄音 ON，STOCK 原廠天空端與 Open8030
音頻 Lite+ 各錄一段說話，回放/檔案有正確聲音；錄音 OFF 錄影
單軌如前；相簿匯出含 HUD 影片保留聲音。異常退 r67（或 r75）。
