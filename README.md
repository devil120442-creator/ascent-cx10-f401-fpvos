# fpvOS for CADDX Ascent Goggles CX10 (F401)

中文版 | [English](README.en.md)

📒 [CX10 各版本詳細記錄說明及筆記](docs/CX10-VERSIONS-NOTES.md)（own-build r13–r31、lou-base r1–r89 逐版記錄：目的、原因、實機結果、狀態、回退路徑）

> **目前狀態（2026-12-28）**：日常實機版 **lou-base r118**（r118→原廠→r118 往返確認，r67 fallback，日常鎖 BW20、720p60 最順）；最新候選 **r120**（追 kestrel-gnd d2bae93，未實機驗證，見 [r120 狀態更新](docs/updates/UPDATE-2026-12-28-lou-base-r120-status.md)）。上游 PR #51/#63/Open8030 #1/kestrel-air #8 皆 open 未 merge，公開 WebFlasher 無 CX10/F401 target；英文候選包僅私下單一測試者測試，私下包不公開、不轉傳。下方段落為歷史歷程。

CADDX Ascent HD Goggles CX10（F401 V2.0 主板、AR9311 平台）的 fpvOS 移植歷程與工具。
目前實機確認版為 **lou-base r64**，最新候選版為 **r80**（上游單一副本配對保存，2026-12-15 已實機確認連線問題解決：PERSIST OK、配對 count=6；r58 音頻與時鐘亦已實機確認）。跳過 r63 實測直接採上游模型：/var/lib/kestrel 指向內部 /persist/fpvos/kestrel，S42 嚴格核對 MTD 名稱+大小 23068672、EC header、volume fpv_data、ro_mode，絕不 format；拿掉鏡像合併，SD 只管錄影。同日 40MHz bench 成功：雙端 Open8030 經一鍵工具寫入 gear 5，bw=40 MHz、link 34.51 Mbps、MCS10、畫面保留（bench 實測，非穩定 40Mbps 或外場驗證；飛行請用合法頻道）。r65 照上游 VRX Pro 開 `bw_auto.enable=true` 自動升頻（選單 Max Bandwidth=40 只是上限）；r65b 修復安裝器 quiesce（直接卸 /persist）並已安裝成功；r66 為 HUD 統計 Stats 子集 backport（延遲 p50/p99、碼率歷史、MCS/頻寬/頻道/功率，介面與上游新選單不同，Rebase 待做）；r67 換 Open8030 v0.3.0 radio img（spectator 無 UI、PA/bw_auto 設定保留），已實機確認正常。r68 Rebase 至上游 73a812c 新選單/完整 Stats，但 .fwu 超過分區上限未寫入；r68b 瘦身後刷入卻因缺 gnd401 按鍵定義全鍵無反應；r68c 補回 CX10 ADC 按鍵路徑，使用者確認正常（全英文）；r69 候選接回中文選單與相簿回放 HUD（含舊錄影格式 fallback）；r70 候選補回 HUD 眼鏡電壓（SAR ADC fallback）與 SYSTEM 時間調整；r71 候選把選項值與說明中文化（字形子集擴至 558 字），使用者實測除 720p60/1080p60 外其他解析度卡、刷新同步改 OFF 會跳回 AUTO；r72 修刷新同步 OFF 保存（無 EDID 改固定設定鍵、CX10 預設 OFF）並移植 pre-rebase cx10 pacing（120→60 的 2:1 均勻隔幀），實測卡頓略改善、與 LEAD 體感差不多；120fps 診斷工具 v2（修遞迴掃 SD 錄影卡住、每指令 12 秒 timeout，tools/cx10-120fps-diag-pc-src 中英原始碼，exe 未附）實機 log 證鏈路/解碼乾淨、late 偏高為相機/面板相位問題，LEAD 對照 late 降約三分之一但未根治（docs/updates/UPDATE-2026-12-15-120fps-diag-calibration.md）。r73 候選解鎖固定 `cx10-f401` 螢幕校準 profile（不設 kFollowOk、跳 FOLLOW）並加 pacing newest-first A/B 開關；r74 補 196 處說明中文化與字形子集 558→587；r75 修全形標點被誤判 icon 顯示 ○○（icon 精確 U+E000–E002、全字掃描 BAD []），使用者確認字符 OK；r76 接回雙模式錄影音頻（DVR > 錄音預設 OFF、stock fmt3 G.726LE＋Open8030，相簿匯出保留音軌），使用者實機確認有聲音；r77 候選接回錄影編號檔名 `fpvOS_NNNN.mp4`（最高號+1、刪除不重用、舊時間戳檔不誤讀），未實機確認；r78 修 Refresh Sync LEAD 選項（CX10 60Hz 面板＋864p120 相機為反向整數倍，上游原本不提供/不保持 LEAD，改為相機整數倍亦算同步、固定面板 LEAD 永遠留在選單），使用者回報 LEAD 好一些、關 HUD 後卡頓幾乎沒有；r79 候選把飛行中 HUD＋Betaflight OSD 刷新節流至 10Hz（選單/相簿回放即時），未實機確認；r80 候選為 USB 直播原型（SYSTEM > USB 直播預設 OFF，原始 FPV H.265 經 USB CDC-NCM 網路 http://192.168.3.1:8080/stream.h265 給 ffplay/VLC，無 HUD 無聲音、單一觀看者、有界佇列丟至下一 keyframe），未實機確認、異常退 r79/r67，可行性分析見 docs/usb-video-output-feasibility.md。解析度模式由天空端定義（720p60/100、864p120/144、1080p60/100），無 864p60、真 720p120/1080p120，不加假選項。偶爾通電無 beep 不開機待查，唯讀一鍵探測工具原始碼在 tools/cx10-nobeep-probe-pc-src（中英，exe 未附，docs/updates/UPDATE-2026-12-16-nobeep-probe.md）。2026-12-16 另整理上游 PR 包（docs/pr-package，未送出）：fpvOS board target、kestrel-gnd runtime、kestrel-air 音頻三份盤點，附 gnd401 按鍵與字形 icon 兩支可送 patch 及 PR 文案；送出前需 rebase 重驗並經使用者確認。 另有 864p60 一鍵 probe 工具原始碼（tools/cx10-864p60-probe-pc-src 中英、exe 未附，docs/updates/UPDATE-2026-12-16-864p60-probe.md）：零改韌體驗證天空端是否直接接受 1536x864@60，v3（v2 安全門控備份 md5 三方一致才改設定、還原三項全過才算成功；v3 修實機 log 證明的 preflight 誤拒：選單切換 864p120 後 restored cfg 行仍是舊 720p60，改看天空端回報判目前模式，未寫入、probe 未跑），v1/v2 不要正式跑只可 -dry-run，未實機確認；r80 更新文件見 docs/updates/UPDATE-2026-12-16-lou-base-r80.md。fpvOS #63 四 blocker 分析與 backend DTB/restore 最小 patch 見 docs/pr-package/04-fpvos-63-blockers.md 與 docs/pr-package/patches/0003-f401-backend-dtb-restore.patch（未直接推 #63 分支）。 r80 USB 直播唯讀診斷工具原始碼亦已加入（tools/cx10-usb-stream-diag-pc-src 中英、exe 未附，docs/updates/UPDATE-2026-12-16-usb-stream-diag.md）：瀏覽器播不了原始 Annex-B H.265 屬預期行為、須用 ffplay/VLC，工具唯讀檢查 PC 介面/TCP/串流 NAL 與眼鏡 netstat/設定/log，未實機確認。 r80 USB 直播一鍵開啟工具原始碼亦已加入（tools/cx10-usb-stream-pc-src 中英、exe 未附，docs/updates/UPDATE-2026-12-16-usb-stream-one-click.md）：自動檢查 192.168.3.1:8080 並用 ffplay/VLC 開正確串流網址，免手打，未實機確認。 Pad 5 v8 實機可播但偶爾卡、錄影更嚴重：Android v9 接收/解碼分離佇列 + r87 眼鏡 pool 低時複製不丟幀，候選未實機確認，見 docs/updates/UPDATE-2026-12-17-android-v9-r87-recording-stutter.md。 Pad 5 v9 實機聲音正常但影像第一幀後丟幀：Android v10 餵幀等待 8ms→120ms、佇列過期上限 1.5MB、溢位清 TS/ADTS 半包、畫面停滯 watchdog，候選未實機確認，見 docs/updates/UPDATE-2026-12-17-android-v10-first-frame-drop.md。 r88 候選新增 864p60 選單模式（1536x864@60，與 864p120 同 feature bit，原廠天空端不提供；probe 實機 59.2 fps），見 docs/updates/UPDATE-2026-12-17-lou-base-r88-864p60.md。 Pad 5 v10 實機順約 2 秒後越來越卡、斷線重連重複：Android v11 render 上限 18ms、餵幀等待 1ms 切片回收輸出、temporal layer 卸載、溢位立即重連，候選未實機確認，見 docs/updates/UPDATE-2026-12-17-android-v11-progressive-lag.md。 r89 候選新增 PC 螢幕串流到眼鏡（SYSTEM > PC 螢幕預設 OFF，眼鏡在 USB 網路 192.168.3.1:8081 收 H.265 走相簿解碼路徑取代 FPV 畫面，斷線自動還原；PC 一鍵工具原始碼 tools/cx10-pc-screen-pc-src 中英、exe 未附，內嵌 ffmpeg 擷取桌面 hevc_qsv/libx265 編碼推送），候選未實機確認，見 docs/updates/UPDATE-2026-12-17-lou-base-r89-pc-screen.md。

864p60 probe 中斷斷電修復工具原始碼亦已加入（tools/cx10-864p60-repair-pc-src 中英、exe 未附，docs/updates/UPDATE-2026-12-17-864p60-repair.md）：probe 斷電在還原前會把 1536x864@60 留在 receiver.conf（備份在 /tmp 重開即消失），該模式不在選單模式表所以影像模式空白；修復工具只把精確殘留改回 864p120，備份放 /persist 旁邊 md5 門控、kestrel 停不下就不覆寫，未實機確認。

> [!WARNING]
> 非官方移植，刷機有變磚與保固失效風險。動手前請先讀完[刷機指南](docs/FLASHING.md)。

## 快速開始

1. 確認裝置是 CX10（F401 V2.0、board_id 401），不是 VRX Pro 或 Goggles L。
2. 下載 r58 [中文安裝 exe](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/lou-base-r58/cx10-install-lou-base-r58.exe)（English version 見下方刷機指南）。
3. 依[刷機指南](docs/FLASHING.md)拆機接內部 USB、穩定供電，雙擊安裝 exe。
4. 背光亮起後等 10–20 秒，驗證選單、按鍵與圖傳畫面。
5. 長按 REC 3 秒切換 STOCK（原廠天空端）/ Open8030（fpvOS 天空端）。
6. 先 bench 測試、近距離低空確認，再正式飛行。

## 目前功能（r67 候選）

| 項目 | 狀態 |
|---|---|
| 中文選單 | ✅ |
| DVR 解鎖自動錄影／上鎖結束／延時錄影 | ✅ |
| DVR 錄音（原廠天空端 STOCK、fpvOS 天空端 Open8030） | ✅ 已實機確認聲音正確 |
| HUD：GPS 時速/高度、ARMED、眼鏡電壓、圖傳模式＋即時功率 | ✅ |
| 固定 FPV 全解析度錄影、相簿匯出含 HUD（多選/全選、取代原檔） | ✅ |
| 連線時間 | 約 10 秒（r46 peer 輪換 1 秒）；r64 配對存內部 NAND，連線問題已實機確認解決 |
| 40MHz bench | ✅ 2026-12-15 實測 bw=40 MHz、link 34.51 Mbps、MCS10（bench，非外場/穩定 40Mbps 驗證） |
| 40MHz 自動升頻 | r65 bw_auto 照上游 VRX Pro；r65b 安裝器 quiesce 修復已安裝成功 |
| HUD 統計 Stats | r66 子集 backport（延遲/碼率歷史/MCS/頻寬），非上游完整介面 |
| Open8030 v0.3.0 | r67 候選：只換 radio img，spectator 無 UI，未實機確認 |
| 開機到按鍵反應 | 約 18 秒（r51） |
| 時鐘 | PCF8563 RTC，關機繼續走時（r56 已實機確認） |
| 圖傳設定 | 眼鏡全域，連上自動套用 |
| 回復保留版本 | r23 |

## 目錄

- [快速開始](#快速開始)
- [目前功能（r67 候選）](#目前功能r67-候選)
- [歷程摘要](#歷程摘要2026-12-11--12-12)
- [Open8030 天空端音頻](#open8030-天空端音頻2026-12-15-已實機確認聲音正確)
- [目錄結構](#目錄結構)
- [授權與來源](#授權與來源)
- [刷機指南](#刷機指南)
- [FAQ](#faq)

<details>
<summary>📜 r58 以前逐版詳細歷程（點開展開）</summary>

CADDX Ascent HD Goggles CX10（F401 V2.0 主板、AR9311 平台）fpvOS 移植歷程與工具。
目前最新版 **lou-base r58**（DVR 錄音 fmt3 G.726LE 解包修正，已實機確認聲音正確；r57 實測原廠天空端＋STOCK 模式 port2 1090 包 fmt3=1090 aac_frames=516 offset 47ms、播放有聲音但全雜音，查 stock 地面程式證實 fmt3 是 G.726 24kbps 8kHz mono LSB-first 打包（AV_CODEC_ID_ADPCM_G726LE 0x11023、bit_rate 24000），我們誤用 MSB-first 解包，r58 只改解包順序，fmt2 透傳不變；r57 為 DVR 錄音 fmt2 AAC 透傳候選版，尚未實機確認；原廠天空端實際送 AAC-LC 8kHz mono fmt2、r42 只計數丟棄，r57 透傳 raw/ADTS 幀進 8kHz 音軌、pts 對齊補靜音、首包 hex log，fmt3 G.726 改編 8kHz 同軌，錄音開關預設關；r56 時鐘已實機確認 restored src=pcf8563、vl=0、關機時間前進；r55 實測晶片存在 ack=yes 但 vl=1、同步恆 pcf=busy-or-fail，flock -n /dev/i2c-1 被 kestrel panel 長期持有使寫入從未成功，r56 移除 flock 直接 i2ctransfer 並回讀驗證 VL 清除、log 區分 ok-skip/ok-write/fail-write/fail-verify；r55 為 PCF8563 時鐘候選版，尚未實機確認；r54 實測五種 SoC RTC 寫法皆無效、COUNT 恆 0，查 stock 主程式證實原廠用外接 PCF8563 RTC（i2c-1 位址 0x51，板上有備援電池），r55 改 S47 探測/還原/寫入 PCF8563（flock 非阻塞、清 STOP），tod 保存備援不變；r54 為 RTC 寫入探測修復候選版，尚未實機確認；r53 實測時間保留但關機不走、log rtc_now=0 恆定，LOAD 寫入未進 COUNT，已排除 devmem/printf 轉換與暫存器圖錯誤（對照原廠驅動 patch 0046），r54 log 原始暫存器並背景探測五種寫法（LOAD、INIT+LOAD、直寫 COUNT、CTRL=0+LOAD、MASK+LOAD），同步改用有效寫法，時分秒備援不變；r53 時鐘修復候選版，尚未實機確認；r52 實測仍重置、log rtc=0 saved=none，原因為系統日期開機 1970、選單只設時分使 epoch 太小被 r52 有效性檢查擋下，保存與 RTC 寫入都沒發生，r53 改存本地時分秒、5 秒同步偵測設時跳變、開機寫 RTC CTRL INIT；r52 時鐘開機重置修復候選版，lou kernel 未開 RTC_CLASS、/dev/rtc0 不存在，選單 hwclock -w 靜默失敗且開機無人讀 RTC，r52 新增 S47cx10-clock 以 devmem 直讀 RTC COUNT 還原、SD 保存 epoch 退路、每 60 秒同步回寫；r51 已實機確認開機約 18 秒、i2c uptime 13.31 秒出現，resets 移除成立；r50 觸發 drivers_probe 23 次無效、i2c 仍 23.4 秒出現，查 DTB 發現 lou i2c 帶 stock 沒有的 resets 依賴，r51 移除 i2c@1202000/1208000 resets 對齊 stock，需驗證 panel bias 顏色與按鍵；r50 開機 i2c probe 觸發測試版，r49 實測 i2c 仍 23.64 秒出現，fetch 證實 U-Boot 覆寫 bootargs、DTB 參數未進 kernel，r50 改 userspace S44 觸發 deferred probe、不寫 U-Boot env 避免變磚；r49 開機 deferred probe 測試版，r48 watcher log 定位 i2c-1/i2c-4 同在 uptime 23.66 秒才出現、晚 rcS 結束約 10.1 秒，panel ADC 不可用故按鍵無反應，判讀最可能 deferred probe timeout、module 晚載入已排除，r49 DTB bootargs 加 deferred_probe_timeout=1 單變數驗證、watcher 同查 sysfs 與 /dev 節點、panel ADC retry 改 200ms；r48 開機診斷版，r47 實測開機約 27 秒，rcS log 顯示 init 13.26 秒結束、kestrel 13.16 秒啟動，約 14 秒在 kestrel 啟動到按鍵反應，r48 加 S66 watcher 記錄 i2c/panel 就緒時刻定位，network/crond/dropbear 後移至 kestrel 之後；r46 peer 輪換 1 秒使用者實測連線快了很多、連線問題解決，r47 接著處理開機 26 秒：S44 radio 輪詢 1s→0.1s、rcS 分段 log 寫入 /run/cx10-boot.log 供抓 log 工具判讀，r44 rcS log 只 echo 到 console 且 cut 分隔符遺失故未抓到；r45 輪換 3 秒實測大多 20 秒內，r46 改 1 秒、最壞輪換等待 15→5 秒；r44 diag log 證實慢連線原因是 6 個配對 peer 中 5 個殭屍 peer 每 8 秒輪換、最壞等 40 秒，r45 輪換改 3 秒＋上次連上 peer 優先持久化；r44 連線診斷版，不宣稱修復，尚未實機確認；r43 實測冷開機 25/37/35、只重開飛機 43/39/44，auto_band 與重送加速皆非瓶頸，r44 回 r40 節拍/auto_band 3/0/0 只加時間戳診斷 log；r40 實測 14/24/41/40 秒、r41 加速重送實測 35/37/36 秒更差已撤；r42 錄音候選版（路 A）：原廠天空端＋STOCK 模式，DVR「錄音」開關預設關，開後錄影送 sky cmd 43 啟用天空端麥克風，G.726 解碼升頻編 AAC-LC 16kHz mono 音軌；r41 首畫面前 re-handshake 冷卻 6s→3s）：中文選單、DVR 自動錄影/延時、HUD（GPS 時速/高度、ARMED、眼鏡電壓、圖傳模式+即時功率）、固定 FPV 全解析度錄影、相簿匯出含 HUD（多選/全選、取代原檔）、編號檔名、選單調時、圖傳設定以眼鏡全域為主。r25 已實機確認圖傳可連線（r24 無法連線原因：runtime 以 zig/clang 重編；解法：aarch64 gcc 正規重編），但錄影仍無法用；r26、r27、r28 實機仍不錄影，r29 修 Record 死鍵與 S62 重啟害前面板，r30 修 SCREEN HEVC encoder 未啟用（DTB `artosyn,enable-encoder` + 無 encoder 時退 FPV 錄影），r31 處理 arm 瞬間短片與 VRX 溫度未顯示，r32 修 SCREEN 時間基準、r33–r35 降 compose 負載但實機仍卡，r36 改半解析度 15fps SCREEN 錄影並解除解碼 buffer pin，r37 依使用者指示取消 SCREEN 直錄、固定 FPV 全解析度並完善相簿匯出含 HUD（多選/全選），r38 匯出改取代原檔並補 CJK 字型子集，r39 修 864p glyph atlas 與全形標點缺字，r40 連線前積極掃描（見下）。回復保留 r23。

</details>

![CX10 F401 V2.0 主板與 USB 小板](docs/images/cx10-f401-mainboard-usb.jpg)

*CX10 拆機：F401 V2.0 主板與 USB 小板（USB-C 連接）*

## 歷程摘要（2026-12-11 ~ 12-12）

### 原廠解析（12-11）
- 原廠 `Ascent_L_Gnd_18_21_17` 完整提取：UBI/SquashFS、NAND 佈局（stock=userapp0、fpvOS=userapp1）、DRAM 512MiB
- 顯示鏈：16-bit BT.1120 平行 VO（非 MIPI-DSI）→ GM8827C TTL→LVDS → 1920×1080 面板；i2c4 0x3e bias ±6V；LCD GPIO 序列 VCC→VS→RST→STBYB
- 按鍵：前板 ADC I2C-1 slave 0x54，8 鍵電壓表（SoC ADC 路徑為死碼）
- Radio：reset GPIO3、3V3 GPIO12、vqmmc GPIO35；bb_demo 704 暫存器預設以 RISC-V 模擬器回收
- 原廠更新 RSA-2048 簽章，無法經原廠機制安裝 fpvOS

### 自製版 r13–r31（12-12）
- r13 首次安裝成功（MTD partition parser 修正、backend GPT 判定）
- r14 顯示點亮但黃/紫色階化花屏；radio 於 r19 修復（GPIO35 vqmmc）
- 依序排除：PDWN、GM8827C init/0x39、S45 形狀、GPIO41、runtime、straps（105=UPDN）、VO 值（r25）、GE2D（r26）、modeset 時機（r27）、persist、ADC/MMC builtin（r29/r30）、wave5 時機（r31）
- 自製版花屏根因未定，列背景研究

### lou A/B 與 bisect（12-12）
- carabidulebabat (lou) 的 .fwu 在本機完全正常；組件二分：DTB 無辜（bisect4 正常、上下顛倒因 strap 無人驅動），差異在 kernel/rootfs

### lou-base r1–r9（日常版）
- r1：lou kernel+rootfs + 我們 DTB（strap hog 修方向、adc-keys 節點、radio vqmmc）
- r2：dev runtime 前板 i2c 按鍵路徑（adc-keys 為死路徑）
- r3：DTB 補 i2c aliases（adapter 編號）
- r4：開機時序修復（i2c 節點晚註冊，S62 等節點+重啟 kestrel）→ 按鍵修復
- r5：radio firmware 強制 Open8030（`/etc/default/ar9311-radio` 寫死 bb_demo，選單未生效）+ stored 設定遷移（864p120、150mW）
- r6：選單可切換 STOCK/Open8030，重開機生效（S43 讀 receiver.conf）；選單項本身無反應，PC 工具 cx10-radio-switch 為正式切換方式
- r7：stored 設定雙向同步（stock 1080p60/25mW、open8030 864p120/150mW）；原廠天空端重新配對後正常，雙天空端皆有影像
- r8：選單變更監看自動重開機（S63）；但選單項在 native SDIO 板被禁用（按 OK 無選項列表）
- r9：**長按 REC 3 秒**切換 stock/Open8030 自動重開機（S64 輪詢前板 ADC），不靠 PC；副作用同時觸發錄影開關

### lou-base r10–r62（12-13 ~ 12-15）
- r10–r15：解鎖自動錄影、中文選單、回放全格式、864p 可選修正
- r16b：錄影延時、未連接禁錄、斷訊續錄（r16 黑畫面修復、r17 HUD metric ID 超限取消）
- r18d：HUD GPS/ARMED/眼鏡電壓校準
- r19–r20：GE2D、全解析度 HUD 匯出、DVR SCREEN、快進每撥 5 秒、自動待機持久化
- r21–r22：非60畫面消失（screen lock trim）、120 pacing、SCREEN 30fps 降載、選單調時、編號檔名
- r23：HUD 圖傳模式+即時功率
- r24：錄影修復（編號 max+1、storage 錯誤分開、no-sd 防護），但實機圖傳無法連線，已退回 r23；連線慢/訊號品質評估見 docs/updates
- r25：原因 r24 runtime 以 zig/clang 重編導致圖傳無法連線；解法 aarch64 gcc 正規重編保留錄影修復。實機確認可連線、功率有變動（待機 25mW、解鎖 500mW），錄影仍無法用
- r26：原因編號掃描把舊時間戳檔名讀成超大編號永遠開不了檔、SCREEN 開檔未預建；解法編號只認四位數格式、SCREEN 預建檔案。圖傳設定（功率/解析度/刷新率/頻道）改眼鏡全域，連上自動套用，換天空端不用重設；實機仍不錄影
- r27：原因錄影目錄開機時決定，SD 多分割被 S45 拒掛或掛載競態使 recordings 固定 no-sd，REC 永遠被擋；解法 S45 選最大分割、啟動重跑掛載、錯誤跳畫面 notice，並附 cx10-record-diag 一鍵診斷（中/英）；實機診斷顯示儲存層正常、REC 未送到錄影邏輯
- r28：原因前面板 ADC 只在啟動 open 一次，/dev/i2c-1 延遲註冊時整段按鍵（含 REC）全死，SCREEN 等第一幀無逾時靜默失敗；解法 ADC 每秒重試自恢復、SCREEN 5 秒逾時報錯並退 FPV 錄影。實機仍不能錄
- r29（尚未實機確認）：原因 SSH/evdev Record 是死鍵靜默無作用，S62 重啟 kestrel 害前面板 flock 被占按鍵全死；解法 Record 走實體 REC 同路徑、S62 不再重啟 kestrel，並附 cx10-record-force 強制觸發診斷（中/英）
- r30：原因 SCREEN 錄影需 Wave5 HEVC encoder，但 CX10 DTB 未帶 `artosyn,enable-encoder`，encoder 節點從未註冊而被拒；解法 DTB 加該 property，runtime 無 encoder 時自動退 FPV 錄影並跳 notice。強制診斷 log 判讀見 docs/updates/UPDATE-2026-12-13-record-force-log.md
- r31：arm 瞬間短片（disarm 去抖、SCREEN 等解碼尺寸穩定）與 VRX 溫度（原因 ar9311_temp 模組從未載入；解法 modprobe）；實機錄影檔仍 0 MiB 只錄瞬間
- r32：原因 SCREEN 把 live 幀 pts（天空端圖號）當微秒，30fps 節流要等 33333 幀才編第二幀；解法時間基準改 dec_end_ts（monotonic 微秒）。實機變 1~2 秒才錄一幀
- r33：原因每幀 HUD overlay 進 uncached DRM dumb buffer 再逐像素掃回；解法 cached RAM 稀疏混合。錄音：FPV/SCREEN 皆無音軌（原生無此功能）。實機 SCREEN 錄影卡、實時畫面亦卡，FPV 完全正常
- r34：原因每編碼幀共用 mutex 內複製 8.3MB overlay 致優先權反轉；解法 HUD 重建節流 250ms、decoder mapping 快取。實機仍卡（錄影與實時皆卡）
- r35：log 判讀 encoded=2fps、compose CPU ~400ms/幀、encoder 正常；原因 44.9 萬 HUD 像素在 uncached buffer 逐點混合、錄影佔住解碼 buffer、nice 10 拉長每幀；解法 cached RAM staging 混合、busy 丟幀不 pin、nice 回 0。實機仍卡（約 10fps、實時亦卡）
- r36（尚未實機確認）：原因 wait_frame 複製回傳使解碼 buffer 一路 pin 到 encode 結束（3 張 buffer 只剩 1 張輪轉），全解析度 compose 佔雙核 A53 半核以上；解法 move 取幀、copy-in 後立即釋放、feed 15fps 節流不 pin、大來源半解析度錄影（1536x864→768x432@15fps，FPV 維持全畫質）、55ms duty cycle 保實時優先、log 分段計時
- r37：依使用者指示取消 SCREEN 直錄，固定 FPV 全解析度錄影（SCREEN 即時合成在雙核 A53 pin 解碼 buffer、吃半核以上 CPU，r33–r36 證實）；相簿匯出含 HUD 為原有功能，r37 完善：encoder 節點即時重查、CPU 合成不試 GE2D、匯出上限 60fps，並新增多選/全選匯出佇列
- r38：實機相簿缺字 `?`（CJK 子集只掃 4 個翻譯檔，r37 新字串不在內；解法掃全部原始碼 294→325 字）；匯出成品改直接取代原檔放原位置（不再用 `exports/`），完成/失敗中文大字訊息，取代後刪 telemetry sidecar 防重複燒 HUD
- r39（尚未實機確認）：實機匯出失敗 `Invalid Betaflight glyph atlas`（864p atlas 28x43 不在載入白名單；解法接受所有已烘焙尺寸）＋選單全形標點顯示 OO（字型烘焙只收 ord>=0x2E80 過濾全形標點；解法加收 U+FF00–FFEF）
- r40（實測 14/24/41/40 秒出畫面，波動大仍慢）：連線前積極掃、連上後照原本；其他 fpvOS 裝置 auto_band 皆 3/0/0（原廠 10/3/10），CX10 不更消極。原因 auto_band 為載入時參數、連上改需重載 radio 斷鏈；解法未連線頻道掃描 200ms、狀態輪詢 400ms，連上恢復原節拍，飛行行為不變

- r41（實測 35/37/36 秒，比 r40 更差，撤除）：handshake 本身 10 幀×250ms PA 間隔約 2.5 秒不縮；若遺失，原 video gone 5s＋冷卻 6s 才重送。解法僅首畫面前 gone 2.5s、冷卻 3s，影片流過恢復原節拍；auto_band 不變，新增 first video 計時 log
- r42（錄音候選版，尚未實機確認）：原廠錄影有音軌而 fpvOS 不接音訊鏈；解法 DVR「錄音」開關（預設關，關＝單軌檔案不變），開後錄影啟停送 sky cmd 43（十進位）啟用/停用天空端麥克風，port2 type6 與 port3 PS type2 兩入口都接並 log 計數判讀，G.726 8kHz mono 解碼升頻 x2 編 AAC-LC 16kHz mono 32kbps（vo-aacenc）成第二音軌，pts_ms 對影像 capture stamp 同步；minimp4 per-track fragment、斷電恢復多軌、匯出音軌透傳。fmt2（AAC 8k）只計數丟棄，待實機 log 判讀
- r43（連線測試候選版，尚未實機確認）：基底 r40 fwu，節拍回 r40（撤 r41 重送加速），單變數 Open8030 auto_band scan_count/scan_inr/round_inr 3/0/0→原廠 10/3/10（stock 設定本來即此值不動）；kernel/DTB/runtime 與 r40 相同，JSON 語意 diff 驗證只改三值。同條件計時 3 次判讀，異常退回 r40/r23
- r44（連線診斷版，不宣稱修復，尚未實機確認）：r43 實測冷開機 25/37/35、眼鏡不關機只重開飛機 43/39/44，auto_band 非瓶頸；基底 r40 fwu、節拍回 r40、auto_band 3/0/0，kernel/DTB 不變，只加時間戳診斷 log（1Hz heartbeat、peer 輪換、link 轉換、handshake、silent_check 被擋原因、first video、reopen、rcS 開機各段）；runtime 含 r42 錄音（預設關）為已知差異。冷開機與只重開飛機各測 3 次回傳 log，異常退回 r40/r23
- r45（peer 輪換加速候選版，尚未實機確認）：r44 diag log 證實 paired count=6、正確天空端 peer 0、5 個殭屍 peer 每 8 秒輪換最壞等 40 秒，輪回 peer 0 後 0.42 秒即 linked；解法輪換間隔 8s→3s（最壞等待 40→15 秒）＋開機把上次連上 peer（ar8030_last_peer）移到配對清單最前並持久化；其餘 r44 基底不變（r40 節拍、auto_band 3/0/0、diag log 保留、r42 錄音預設關）。冷開機與只重開飛機各測 3 次，異常退回 r44/r40/r23
- r46（peer 輪換 1 秒候選版，尚未實機確認）：r45 實測大多 20 秒內；原廠 app 層停留 0.5 秒（死碼，原廠實際交 bb 同時匹配），0.5 秒貼邊故改 1 秒，kTryMs 3000→1000，最壞輪換等待 15→5 秒；其餘 r45 基底不變。冷開機與只重開飛機各測 3 次，反而變慢/多繞圈退回 r45
- r47（開機時間候選版，尚未實機確認）：r46 連線已解決；開機到按鍵反應 26 秒。S44 wait_ready 輪詢 1s→0.1s（迴圈 20→200、逾時不變，平均省約 0.45 秒），rcS 分段 uptime log 改寫入 /run/cx10-boot.log 並修正 cut，fetch 工具同步更新抓取；其餘 r46 基底不變。冷開機計時 3 次對比 26 秒，測完不關機跑 fetch 回傳 log 判讀各段；異常退回 r46
- r48（開機診斷候選版，尚未實機確認）：r47 實測約 27 秒；rcS 9.46 秒開始、init 13.26 秒結束、S40/S50 合計約 0.1 秒，約 14 秒在 kestrel 啟動段。S66 watcher 每 0.2 秒記錄 i2c-1/i2c-4、kestrel log、panel ADC、首條 diag 時刻到 /run/cx10-boot.log，network/crond/dropbear 後移 S70–S72（USB gadget 保留，S61/fetch 依賴）；其餘 r47 基底不變。冷開機計時 3 次，測完不關機跑 fetch 回傳 log；異常退回 r47
- r50（開機 i2c probe 觸發測試候選版，尚未實機確認）：r49 實測無效，cmdline 證實 U-Boot 覆寫 DTB bootargs、deferred_probe_timeout=1 未進 kernel。評估後否決手寫 U-Boot env（無 fw_printenv、變磚風險）與 kernel 內建 cmdline（lou 二進位無源碼），改 S44cx10-i2c-probe 背景觸發 drivers_probe + 試寫 sysfs 參數，安全可逆。冷開機計時 3 次對比 27 秒，測完跑 fetch 回傳 log；異常退回 r49
- r54（RTC 寫入探測修復候選版，尚未實機確認）：r53 時間保留但關機不走，log rtc_now=0 恆定，LOAD 未進 COUNT；已排除 devmem/printf 轉換與暫存器圖錯誤。解法 log 原始暫存器、背景探測五種寫法並改用有效者，時分秒備援不變。開機等 15 秒，關機 1 分鐘重開確認前進，fetch 看 clock probe result；異常退回 r53
- r55（PCF8563 時鐘候選版，尚未實機確認）：r54 五種 SoC RTC 寫法皆無效、COUNT 恆 0；stock 主程式證實原廠用外接 PCF8563（i2c-1 0x51，備援電池）。解法 S47 探測暫存器 log 原始值、ACK 且 VL=0 還原完整日期時間、同步迴圈 flock 非阻塞寫入清 STOP，tod 備援不變。設時等 10 秒，關機 1 分鐘重開確認前進，fetch 看 clock pcf probe 與 restored src=pcf8563；異常退回 r54
- r56（PCF8563 時鐘寫入修復候選版，尚未實機確認）：r55 實測 probe ack=yes 晶片存在、vl=1、raw=0x08 0xc0 0xc9 0xd2 0xd5 0xe8 0xcb 0x50 0x00，同步恆 pcf=busy-or-fail。原因 flock -n /dev/i2c-1 被 kestrel panel 長期持有，寫入從未成功、VL 未清。解法移除 flock 直接 i2ctransfer（kernel i2c 交易序列化、0x51 與按鍵 0x54 不同 slave），寫入後回讀驗證 VL=0 與時間同步，log 區分 ok-skip/ok-write/fail-write/fail-verify，VL=1 開機即早寫。設時等 10 秒，關機 1 分鐘重開確認前進，fetch 看 clock pcf early-write 與 restored src=pcf8563；異常退回 r55
- r57（DVR 錄音 fmt2 AAC 透傳候選版，尚未實機確認）：基底 r56（時鐘已實機確認）。原廠天空端送 AAC-LC 8kHz mono fmt2、r42 只計數丟棄；r57 透傳 raw/ADTS 幀進 8kHz 音軌（DSI 0x15 0x88）、pts 對齊、靜音幀補 gap、首包 hex log，fmt3 改編 8kHz 同軌，錄音開關預設關。原廠天空端＋STOCK 模式錄音開 ON 錄 30 秒，fetch 看 fmt2 計數與 head，SD 檔應有 AAC 8kHz mono 音軌；異常退回 r56
- r62（配對清單內部持久化，候選版未實機確認）：實機 bind 後可連、飛機斷電重連約 10 秒（兩台一樣），但眼鏡重開機又需再 bind。原因：開機 SD 未掛載（SD: no card），配對寫入暫存 /run，重開即失，r61 重載救不回從未寫進 SD 的清單。解法：配對清單鏡像到內部 /persist/fpvos/peer，開機/重載合併採用，無 SD 也跨重開保留；r61 SD watcher 與統一搜尋保留。測試：bind 一次後眼鏡重開機不 bind 應自動連上約 10 秒。異常退回 r61/r59/r58/r23
- r61（配對清單重載，候選版未實機確認）：r60 實機連不上，log 顯示開機 SD 未掛載、配對清單在 SD 上讀不到，peers_ 開機即空（BB_SET_CANDIDATES 未清空清單，統一搜尋未被驗證到）；解法 peers_ 空時每 5 秒重讀配對檔與設定、出現即採用並送 candidates，S46 遲掛載 watcher 背景 2 分鐘每 5 秒重試掛載 SD 並 relink 狀態，r60 統一搜尋與 8 秒 fallback 保留。SD 插好刷 r61 應連上（count>=1），遲插測試 2 分鐘內應出現 paired list reloaded；異常退回 r59/r58/r23（勿退 r60 判連線）
- r60（統一 peer search，候選版未實機確認）：基底 r59，只換 runtime。connect 時把全部配對清單（上次連線第一）以 BB_SET_CANDIDATES 送出、接受即停輪換；8 秒未連上自動退回 r46 的 1 秒輪換，清單被拒每輪重送。原廠與 Open8030 模式各測一次，fetch 看 BB_SET_CANDIDATES rc 與 fallback 行。異常退回 r59/r58/r23
- r59（斷電誤觸錄影修復，候選版未實機確認）：基底 r58。飛機斷電偶爾觸發錄影，原因是 arm 邊緣跨未知期間保留、斷電假 armed 訊號被當新解鎖；修法 arm 未知 >5 秒重置邊緣、啟動需 arm=1 持續 1 秒且 link 連上。異常退回 r58
- r58（DVR 錄音 fmt3 G.726LE 解包修正，已實機確認聲音正確）：基底 r57。r57 實測 fmt3=1090 aac_frames=516 offset 47ms，播放有聲音但全雜音；stock 地面程式證實 fmt3 為 G.726 24kbps 8kHz mono LSB-first（AV_CODEC_ID_ADPCM_G726LE），我們誤用 MSB-first，r58 只改解包順序（ffmpeg g726le 向量 LSB SNR +7.7dB vs MSB −20.1dB），fmt2 透傳不變。原廠天空端＋STOCK 模式錄音開 ON 錄 30 秒，SD 檔應聽到正常聲音；異常退回 r57
- r53（時鐘修復候選版，尚未實機確認）：r52 實測仍重置回 00:00，log rtc=0 saved=none；原因系統日期開機 1970、選單只設時分，epoch 太小被 r52 valid(>2020) 擋下，保存與 RTC 寫入都沒發生，60 秒同步太慢，RTC CTRL INIT 未寫。解法改存本地時分秒 clock-tod、5 秒同步偵測設時跳變、開機寫 CTRL INIT、RTC 寫基準日期 epoch。選單設時等 10 秒後重開確認，跑 fetch 看 clock saved/restored；異常退回 r52
- r52（時鐘開機重置修復候選版，實測仍重置）：lou kernel 未開 RTC_CLASS、/dev/rtc0 不存在，選單 hwclock -w 靜默失敗、開機無人讀 RTC；S47cx10-clock 以 devmem 直讀 RTC COUNT（0xa10c000）還原系統時間，SD 保存 epoch 退路，每 60 秒同步回 RTC 與保存檔。選單設時等 1 分鐘後重開確認保留，跑 fetch 看 src=rtc/saved；異常退回 r51
- r51（開機 i2c resets 移除版，已實機確認約 18 秒）：r50 觸發 23 次無效，依賴真的未就緒；lou DTB i2c@1202000/1208000 帶 resets=<reset-controller 0x11/0x14> 而 stock 無 resets，r51 單變數移除兩節點 resets 對齊 stock，其餘 r50 基底不變。冷開機計時 3 次對比 27 秒，確認 panel bias 顏色正常、按鍵有反應，測完跑 fetch 回傳 log；異常退回 r50
- r49（開機 deferred probe 測試候選版，尚未實機確認）：r48 watcher 證實 /dev/i2c-1、/dev/i2c-4 同在 uptime 23.66 秒出現（rcS 13.56 秒結束、晚約 10.1 秒），panel ADC 14.51 秒起不可用；lsmod 無 i2c 模組排除 module 晚載入，時間點吻合 deferred probe timeout。DTB bootargs 加 deferred_probe_timeout=1，watcher 同查 sysfs adapter 與 /dev 節點分清 probe 晚/節點晚，runtime 重編 panel ADC retry 1 秒→200ms；其餘 r48 基底不變。冷開機計時 3 次對比 27 秒（預期約 17 秒級），測完不關機跑 fetch 回傳 log；異常退回 r48

### 天空端
- Ascent Lite+ 原廠 18.21.17 刷 fpvOS 映像（基底 18.21.10）被降級檢查拒絕（status -6，gehee/fpvOS#32）；改 ASW header 版本 byte 0x0a→0x11 + 檔名改 17 版可刷入；出廠 18.21.18 同法（byte 0x12、檔名 18 版）已驗證
- fpvOS 天空端需眼鏡 Open8030；原廠天空端需 STOCK（r6 可切換）


## Open8030 天空端音頻（2026-12-15 已實機確認聲音正確）

fpvOS 天空端（Lite+）原本不送音頻，現已整合：麥克風 PCM 擷取 → 軟體 G.726LE 24kbps 編碼 → 原廠 fmt3 封包（port2 type6、512 samples/192 bytes/64ms）→ 眼鏡 r58 Open8030 模式 DVR 錄音解碼。實機確認錄影有聲音且正確。

- **支援範圍**：Lite+ 有麥克風，支援音頻；Lite 無麥克風，不支援。音頻與解析度無關，各解析度/幀率 FPV 錄影都帶音軌，STOCK 與 Open8030 模式都支援。
- phase 0 探測：天空端開機 USB 預設 serial 刷機模式，工具自動切網路模式（cmd58）+ SSH 唯讀檢查音頻模組。
- phase 1 擷取：AI ioctl shim 錄 10 秒 PCM/WAV 驗證麥克風（RMS 242、peak 7758）。
- phase 2 傳送：修補 kestrel-air，cmd43 啟用才開擷取，預設關；部署工具自動切網路模式、board 472 檢查、備份原版 `kestrel-air.orig-phase2`、試跑驗證後原子替換、重開驗證。
- **softfp 注意**：天空端 binary 必須 softfp（`/lib/ld-musl-arm.so.1`、`-mfloat-abi=softfp`）；hard-float 版裝置無 loader、exec 不起來會連不上（v1/v2 已實測），v3 改 softfp 並加 `/tmp` 試跑驗證才安裝。
- 退回：rollback v2 一鍵還原原版 kestrel-air（以裝置 size/md5 狀態判讀，防 SSH 截斷誤判）；最壞情況 USB serial 重刷 fpvOS 映像。

下載（SHA-256 見刷機指南）：
[部署 v3 中文](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/air-audio/cx10-air-audio-deploy-v3.exe)、[Deploy v3 English](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/air-audio/cx10-air-audio-deploy-v3-en.exe)（English version）、[退回 v2 中文](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/air-audio/cx10-air-audio-rollback-v2.exe)、[Rollback v2 English](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/air-audio/cx10-air-audio-rollback-v2-en.exe)（English version）、[探測 v4 中文](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/air-audio/cx10-air-audio-probe-v4.exe)、[擷取中文](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/air-audio/cx10-air-audio-capture.exe)。
流程：Lite+ fpvOS 供電、刷機線接 PC、關 Flasher，雙擊部署 v3 → 眼鏡 r58 Open8030 確認畫面 → DVR「錄音」ON 錄 30 秒說話確認聲音。先 bench 測試勿直接裝機飛。逐階段紀錄見 `docs/updates/UPDATE-2026-12-15-air-audio-phase*.md`。

## 目錄結構
- `docs/`：歷程文件（display-bringup、flash-package、port plan、updates/ 逐版紀錄）
- `board-401/`：自製版 board 檔案（DTS、S45、keys/radio JSON、測試）
- `tools/`：PC 一鍵工具原始碼（install、diag、key/link diag、radio switch 等 Go 工具；刷機自動錄 boot log、單一 log、無確認流程）
- `lou-base/`、`bisect/`：打包腳本
- `patches/`、`lou-ab-backend/`：upstream 整合 patch 與相容 backend

## FAQ

**Q：可以直接從原廠刷到 r58 嗎？需要逐版升級嗎？**
A：可以，每版都是完整韌體，可直接從原廠刷 r58，不需先裝舊版。但必須拆機接內部 USB 用安裝 exe，不能用原廠 SD 更新（RSA 簽章擋住）。

**Q：眼鏡連不上天空端？**
A：先確認模式對應：原廠天空端用 STOCK、fpvOS 天空端用 Open8030，長按 REC 3 秒切換。模式對了仍連不上，再依刷機指南重新配對。

**Q：哪些天空端支援音頻？**
A：Lite+ 有麥克風，支援；Lite 無麥克風，不支援。音頻與解析度無關，各解析度/幀率 FPV 錄影都帶音軌。

**Q：SD 卡一定要插嗎？**
A：錄影需要 SD，建議插著。r64 配對/設定存眼鏡內部 NAND（`/persist/fpvos/kestrel` 單一副本），2026-12-15 已實機確認連線問題解決（PERSIST OK、配對 count=6），沒 SD 也能連線、跨重開保留。沒 SD 不能錄影。

**Q：換記憶卡會怎樣？**
A：r64 換卡不影響配對與設定（存內部 NAND 單一副本，已實機確認連線解決）。錄影檔留在舊卡；新卡需格式化為 exFAT。

**Q：刷壞了怎麼辦？**
A：保留安裝 log，不要反覆刷。退回原廠與天空端退回方式見[刷機指南](docs/FLASHING.md)。

## 授權與來源
fpvOS 與 lou fork 皆 GPLv3；lou-base 的 kernel/rootfs 出自 carabidulebabat（lou / egrlfpv）的 CX10 Goggles L target，沒有他的工作就沒有這個移植，感謝 lou！經 lou 同意（Discord 2026-12-15），r58 的 `.fwu` 與一鍵安裝 exe（中文版／English version）公開於 `releases/lou-base-r58/` 與 [release 頁](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/releases/tag/lou-base-r58)。原廠韌體不收入 repo。

lou 的項目地址：

- lou GitHub：[carabidulebabat](https://github.com/carabidulebabat)（lou / egrlfpv）
- lou 的 fpvOS fork：[carabidulebabat/fpvOS](https://github.com/carabidulebabat/fpvOS)
- CX10 Goggles L target 分枝：[carabidulebabat-goggle-L-target](https://github.com/carabidulebabat/fpvOS/tree/carabidulebabat-goggle-L-target)
- lou 的上游 PR：[gehee/fpvOS#55「goggles L defconfig」](https://github.com/gehee/fpvOS/pull/55)（仍待 gee_h 合併）
- fpvOS 上游：[gehee/fpvOS](https://github.com/gehee/fpvOS)（gee_h）

PC 工具中英雙版：主要工具（install-lou-base、radio-switch）原始碼以 build tag 分中/英（`main_zh.go` / `main_en.go`），`build.sh` 同時產出中文版 exe 與英文版 `-en.exe`（English version）。

## 刷機指南

其他人刷入 CX10 請看 [docs/FLASHING.md](docs/FLASHING.md)（前置、USB 接線、下載、步驟、驗證、退回原廠、風險；英文版 [docs/FLASHING.en.md](docs/FLASHING.en.md)）。r58 下載：[中文安裝 exe](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/lou-base-r58/cx10-install-lou-base-r58.exe)、[English installer](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/lou-base-r58/cx10-install-lou-base-r58-en.exe)（English version）、[韌體 .fwu](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/lou-base-r58/fpvos-cx10-lou-base-r58.fwu)，或 [release 頁](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/releases/tag/lou-base-r58)（SHA-256 見刷機指南）。

天空端從原廠刷到 fpvOS（降版映像製作、官方 Flasher 步驟、配對、刷機順序、退回原廠）見 [docs/FLASHING.md](docs/FLASHING.md)「天空端」章節。 使用者實機回報 r80 USB 直播可看但延遲約 20 秒：裸 H.265 無時間戳、播放器預設約 25fps 排程使佇列無上限累積；一鍵工具 v2 明給幀率（預設 144，`-fps` 可指定，必須 >= 實際）加低延遲參數，不用重刷眼鏡，候選未實機確認，見 docs/updates/UPDATE-2026-12-16-usb-stream-low-latency.md。 USB 直播 Android／iPhone 版可行性評估見 docs/updates/UPDATE-2026-12-16-usb-stream-mobile-feasibility.md：瓶頸在手機 host 認不認 CDC-NCM（Android 依廠商、host MAC locally-administered bit 為已知風險；iOS 有原生 CDC-NCM 驅動但複合 gadget 未驗），先用 VLC 手機版實測乙太網路與串流再決定是否寫原生 app，未實機確認。 使用者指示先做手機版：Android APK 候選（純 Java、MediaCodec 低延遲、綁乙太網路 transport，解析器 host 測試全過、APK 簽名驗證）與 iOS Swift 原始碼（NWConnection 強制 wiredEthernet、AVSampleBufferDisplayLayer）已加入 tools/cx10-usb-stream-mobile，中英說明與判讀分支見 docs/updates/UPDATE-2026-12-16-usb-stream-mobile.md；iOS workflow 已放入 .github/workflows（手動觸發，macos-15；macos-14 runner 已於 2026-11-02 退役，首次觸發因此被取消），2026-12-16 CI 建置成功產出未簽名 IPA artifact（87,036 bytes，SHA-256 b818fc21…b472），需 AltStore/Sideloadly 以使用者 Apple ID 重簽側載（免費簽名約 7 天），兩邊皆未實機確認、手機認不認 CDC-NCM 仍是最大未知數。 Pad 5 實測未偵測到乙太網路：r81 候選只改 r80 一 byte，USB host MAC `02:93:11:00:00:02` 改 `00:93:11:00:00:02`（清 locally-administered bit，使 Android kernel 命名 ethX 而非被 EthernetTracker 忽略的 usbX），其餘不變，未實機確認、異常退 r80/r67，見 docs/updates/UPDATE-2026-12-16-lou-base-r81.md。 r81 已實機刷入 Pad 5 仍無乙太網路：cdc_ncm 的 FLAG_ETHER 是 2021-06 才加（kernel 5.14 世代），Pad 5 的 4.14 kernel 上 NCM 永遠命名 usbX、與 MAC 無關，r81 改法原理上無效；lou kernel IKCFG 實證無 ECM/RNDIS function，解法為 kernel 加 ECM 雙 function（NCM+ECM+ACM，不可 ECM-only 免斷 Windows 救援）或 Android app 走 USB host API 自己講 NCM 繞過 EthernetTracker，分析見 docs/updates/UPDATE-2026-12-16-pad5-rndis-ecm.md。 唯讀 USB 枚舉診斷 APK 候選已加入 tools/cx10-usb-stream-mobile/android-diag（列枚舉/介面/usbX-ethX/IP 並判讀，不請求權限不傳資料，host 測試與簽名驗證過、未實機），先分清枚舉/kernel 介面/DHCP 三層再決定 ECM kernel 或 app 講 NCM，見 docs/updates/UPDATE-2026-12-16-pad5-usb-diag.md。 iPhone 實機設定看得到「乙太網路」（iOS 已認到 CDC-NCM），但 CX10直播 app v1.0 誤報找不到：舊判準 NWPath satisfied 需要 gateway，眼鏡 DHCP 只給 192.168.3.x 無 gateway；v1.0.1 改看介面清單與本機 192.168.3.x 位址並輪替連線策略，未實機確認，見 docs/updates/UPDATE-2026-12-16-ios-ethernet-fix.md。 iPhone 直播與同時錄影已實機確認正常（錄影聲音未測），但重插 USB 連不上：app v1.0.2 修介面簽名變化即重連、ready 後 waiting 視為斷線、移除不限制策略、503 計數重試；lou-base r82 候選修眼鏡 server 死連線釋放（usb0 carrier 偵測、client poll、舊 viewer 3 秒無送出被新連線搶佔、keepalive），未實機確認、異常退 r81/r80/r67，見 docs/updates/UPDATE-2026-12-16-ios-replug-r82.md。 使用者要求直播聲音：lou-base r83 候選新增 `/stream.ts` MPEG-TS 影音合流（H.265 + AAC-LC 8 kHz mono，fmt3 解碼編碼/fmt2 直通，cmd43 改跟 TS viewer 或錄影），`/stream.h265` 不變；iOS app v1.0.3 改連 stream.ts 並播 AAC、PC 一鍵 v4 改開 stream.ts 且修 ffplay `-hwaccel` 缺值；host 驗證 mux/demux 與 ffprobe 通過，未實機確認、異常退 r82/r81/r67，見 docs/updates/UPDATE-2026-12-16-lou-base-r83-stream-audio.md。 Pad 5 診斷實機報告證實枚舉正常（1d6b:0104、NCM 介面齊全）但 kernel 不建網路介面（ENUM_OK_NCM_NO_NET_IFACE）；使用者選 app 講 NCM，Android 直播 app v2 候選已加入 tools/cx10-usb-stream-mobile/android（USB host API claim NCM、NTB16 + 最小 ARP/IPv4/TCP、靜態 192.168.3.210、丟 AU 等 keyframe，host 測試全過、APK 簽名驗證、apk 未附，未實機確認），見 docs/updates/UPDATE-2026-12-16-pad5-app-ncm.md。 網頁版直播達成方式已查詢（未實作）：推薦眼鏡直接 serve 播放頁 + fMP4 + MSE，iPhone 用 iOS 17.1+ ManagedMediaSource + hvc1 免安裝免開發者模式，WebCodecs/WebRTC 被 secure context 卡住、HLS 延遲 2-5 秒為備案，Pad 5 無網路介面仍靠 app 講 NCM，見 docs/updates/UPDATE-2026-12-16-usb-stream-web.md。 網頁版已製作：lou-base r84 候選眼鏡根目錄直接 serve 播放頁、新增 /stream.mp4 fMP4（H.265 hvc1 + AAC 8 kHz，眼鏡端 minimp4 mux，fragment decode time 改 per-track 修雙軌 tfdt 混加），iPhone Safari ManagedMediaSource 免 app/免開發者模式、503 自動重試，host harness ffprobe hvc1+mp4a 全解碼與 JS 語法驗證過，未實機確認、異常退 r83/r82/r67，見 docs/updates/UPDATE-2026-12-16-lou-base-r84-web-player.md。 Android 直播 app v3 加聲音候選已加入 tools/cx10-usb-stream-mobile/android（改連 r83+ `/stream.ts` MPEG-TS，TS 解封裝 + ADTS AAC 解碼至低延遲 AudioTrack，舊韌體 404 自動退回 stream.h265 無聲並明示；host 測試與真實 TS 還原驗證、APK 簽名驗證、apk 未附，未實機確認），見 docs/updates/UPDATE-2026-12-16-android-stream-audio.md。 lou-base r85 候選修重插乙太網路不回來（S41 watchdog 軟重綁 gadget 強制重新枚舉）與網頁直播約 10 秒卡住（落後 >1.5 秒 seek live edge、卡住 watchdog、fMP4 fragment 100ms 批次），host 建置/語法/打包驗證，未實機確認、異常退 r84/r83/r67，見 docs/updates/UPDATE-2026-12-16-lou-base-r85-replug-web-stall.md。 使用者實機回報 iPhone 網頁靜音延遲巨大、開聲音卡死：lou-base r86 候選修影像 duration 時間軸錨定真實時間（burst 到達不再灌水，模擬舊快 29%）、音訊軌靜音補齊對齊影像、播放頁開聲先跳 live 且落後改重連不 seek 進 GOP，host 建置/模擬/打包驗證，未實機確認、異常退 r85/r84/r67，見 docs/updates/UPDATE-2026-12-17-lou-base-r86-web-delay-unmute.md。 Android 直播 app v3 實機聲音正常但影像卡第一幀；v4 候選修影像餵幀（TS payload 合併交付、餵幀前 drain+短等、等 keyframe 上限 1.5 秒自動重連取新 keyframe、狀態列判讀），host 測試全過、apk 未附、未實機確認，見 docs/updates/UPDATE-2026-12-16-android-v4-first-frame-freeze.md。 使用者實機截圖 v4 卡 SYN（ARP 已回應）畫面破圖殘幀；v5 候選修重連重用固定 port 40000 同 4-tuple 被眼鏡舊 socket challenge ACK 丟棄（輪替 ephemeral port、challenge ACK 回 RST 換 ISN 重送、清 surface、修 NTB 參數 offset 顯示 1073741824），host 測試全過、apk 未附、未實機確認，見 docs/updates/UPDATE-2026-12-17-android-v5-syn-stuck.md。 使用者實機回報 v5 畫面不見；v6 候選研判 v5 用 lockCanvas() 清 MediaCodec producer surface 干擾解碼輸出，改黑色 overlay 遮罩不碰 surface，並加首幀 watchdog 明示無資料/無 AU/解碼器無輸出，host 測試全過、apk 未附、未實機確認，見 docs/updates/UPDATE-2026-12-17-android-v6-picture-gone.md。 使用者實機回報 v6 影像正常但音訊沒進來；v7 候選音訊解碼跨 session 保留、404 fallback 30 秒自動重試 /stream.ts、零音訊封包最多重連 2 次重觸發 cmd43，狀態列分段判讀音訊卡段，host 測試全過、apk 未附、未實機確認，見 docs/updates/UPDATE-2026-12-17-android-v7-audio-missing.md。Android v8 候選修 r85 Pad 重連黑閃迴圈（render 約 60 fps 上限、等 keyframe 4 秒、重連保留上一幀），未實機確認，見 docs/updates/UPDATE-2026-12-17-android-v8-reconnect-loop.md。 幀模式移植評估：上游幀模式是分條／完整幀／完整解碼、沒有跳幀，CX10 灰色顯示完整解碼是實情（Wave5 V4L2 無串流解碼、UI 硬編碼唯讀）；完整幀需 kernel partial AU（20–35%、收益約 1–3 ms 未量測、與 lou-base 衝突），分條在 60 Hz 面板預期更慢（上游註明 100 fps 配 60 Hz 螢幕 +8 到 +16 ms），兩者都不建議，見 docs/updates/UPDATE-2026-12-17-frame-mode-port-feasibility.md。
 r90 候選把 HUD 重繪率做成選項（DISPLAY > HUD 重繪 2/5/10/20/60 Hz，預設 10 同 r79 節流，飛行中 HUD+OSD 依此更新、選單/相簿即時、持久保存）；r89 室外實測開 HUD 120 仍比 60 卡一點、關 HUD 120+LEAD 最順。另附連不上圖傳/反覆重開唯讀監看工具原始碼（tools/cx10-nolink-watch-pc-src 中英、exe 未附：每 5 秒讀 uptime/boot_id/kestrel pid/配對/設定/鏈路 log 監看 3 分鐘，分整機重開/kestrel 重啟/USB 中斷/穩定連不上），候選未實機確認，見 docs/updates/UPDATE-2026-12-17-lou-base-r90-hud-refresh.md。
- 2026-12-17 斷電仍錄影與連不上是否相關：[查核+監看 v2](docs/updates/UPDATE-2026-12-17-recording-after-poweroff-nolink.md)（錄影不停是設計、程式碼上不擋連線；等實機 log）
- 2026-12-17 監看 v3 依 Dot 建議修判讀：[v3](docs/updates/UPDATE-2026-12-17-nolink-watch-v3.md)（跨 SSH 斷線仍判重開並印 boot ID、同檔才算錄影變大、只算監看後新 log 事件、事件時間軸對照拔電時刻；v2 不要再用，未實機確認）
- 2026-12-17 lou-base r91 候選 USB 相簿：[r91](docs/updates/UPDATE-2026-12-17-lou-base-r91-usb-gallery.md)（SYSTEM > USB 相簿預設 OFF；ON 後 gadget 切 MTP-only，PC 檔案總管僅讀相簿錄影資料夾，不能寫入或刪除，看不到 SD 卡其他內容，USB 網路暫停，OFF／重開機恢復；daemon 原始碼 tools/cx10-usb-gallery-mtp，host 協定測試通過，未實機確認，異常退 r90/r89/r67）
- 2026-12-17 lou-base r93 候選 USB 相簿自動回 OFF 修復：[r93](docs/updates/UPDATE-2026-12-17-lou-base-r93-usb-gallery-autoff.md)（r92 切 ON 自動回 OFF=start 失敗 rollback；daemon 主機消失不再退出、GetObjectInfo 欄位修正、stale 清理、失敗步驟記錄，附自動測試 v2 抓 FAIL_STEP，未實機確認，異常退 r92/r90/r67）
- 2026-12-17 lou-base r94 候選 USB 相簿總管無裝置／切不回 OFF 修復：[r94](docs/updates/UPDATE-2026-12-17-lou-base-r94-usb-gallery-explorer-off.md)（r93 已枚舉 WPD 但總管無裝置、OFF 被 verify-once+marker 困住；OFF 永不失敗、單次寫入容器、FriendlyName、/persist 持久 op log、自動測試 v3 監看 OFF 回復，未實機確認，異常退 r93/r90/r67）
- 2026-12-17 lou-base r95 候選 USB 相簿總管顯示修復：[r95](docs/updates/UPDATE-2026-12-17-lou-base-r95-usb-gallery-explorer.md)（r94 test-v3 log 證明 OFF 恢復、WPD 枚舉，但 daemon 收到零個 MTP op；補 DeviceInterfaceGUID extended properties、新 PID 0x0106/序號、D401/SetDevicePropValue、自動測試 v4 PnP 詳細屬性，未實機確認，異常退 r94/r90/r67）
- 2026-12-17 lou-base r96 候選 USB 相簿 GetDeviceStatus 修復：[r96](docs/updates/UPDATE-2026-12-17-lou-base-r96-usb-gallery-devicestatus.md)（r95 test-v4 log：PID_0106/WPD 枚舉、OFF 網路回來，但總管無裝置、daemon 零 MTP op；GetDeviceStatus 回覆改正確 04 00 01 20、MS OS DeviceInterfaceGUID 改 ASCII 編碼、自動測試 v5 ON 當下 PresentOnly PnP，未實機確認，異常退 r95/r94/r90/r67）
- 2026-12-17 lou-base r97 候選 USB 相簿新身分：[r97](docs/updates/UPDATE-2026-12-17-lou-base-r97-usb-gallery-identity.md)（r96 test-v5 log：PID_0106/WPD 枚舉、GetDeviceStatus 回覆寫入 OK、OFF 網路回來，但總管無裝置、daemon 零 MTP op；PID 0106 首次枚舉時 GUID 編碼損壞疑被 Windows 快取，換 PID 0x0107+新序號+bcdDevice 逼重查 MS OS 描述符、OFF 還原原身分，自動測試 v6 抓 registry DeviceInterfaceGUIDs，未實機確認，異常退 r96/r95/r94/r90/r67）
- 2026-12-17 lou-base r99 候選 USB 相簿複製修正：[r99](docs/updates/UPDATE-2026-12-17-lou-base-r99-usb-gallery-copy.md)（r98 test-v7 log：PID_0108/WPD、總管可讀檔案、OFF 網路回來，但複製失敗且 log 尾段被列舉記錄洗掉複製 op；bulk write 64KiB→8KiB、header 跟首塊同送、宣告 GetPartialObject/64、複製 log 留存、新身分 PID 0109、備份不覆寫，自動測試 v8，未實機確認，異常退 r98/r97/r96/r95/r94/r90/r67）
- 2026-12-17 lou-base r100 候選 USB 相簿複製 Dot 修正：[r100](docs/updates/UPDATE-2026-12-17-lou-base-r100-usb-gallery-copy-dot.md)（Dot 19:47：r99 首塊 8192+12 不是 8KiB 上限、小檔也卡 0%、提前 EOF 可能回 OK 少送；首塊含 header ≤8192、依列舉大小封頂、短送不回 OK、逐交易 expected/sent 記錄、新身分 PID 010A，自動測試 v9，未實機確認，異常退 r99/r98/r97/r96/r95/r94/r90/r67）
- 2026-12-17 lou-base r101 候選 USB 相簿自動回 OFF 修正：[r101](docs/updates/UPDATE-2026-12-17-lou-base-r101-usb-gallery-autoff.md)（r100 切 ON 自動切回：PID 0x010A 含字母、configfs 回讀小寫 0x010a、驗證大小寫敏感永遠不符 rollback；改小寫正規化精確比對、新身分 PID 010B，自動測試 v10，未實機確認，異常退 r100/r99/r98/r97/r96/r95/r94/r90/r67）
- 2026-12-17 lou-base r102 候選 USB 相簿自動回 OFF 真因修正：[r102](docs/updates/UPDATE-2026-12-17-lou-base-r102-usb-gallery-bcd.md)（r101 仍自動切回：bcdDevice 0x010B 非合法 BCD 被 kernel 拒寫、verify 回讀原值 0x0618 rollback；改 bcdDevice 0x0102、新身分 PID 010C，自動測試 v11，未實機確認，異常退 r101/r100/r99/r98/r97/r96/r95/r94/r90/r67）
- 2026-12-17 lou-base r103 候選 iPhone USB 相簿：[r103](docs/updates/UPDATE-2026-12-17-lou-base-r103-usb-gallery-iphone.md)（r102 已實機可用；iOS 無 MTP host，新增 MSC 虛擬唯讀 FAT32 磁碟只有 Gallery 供檔案 App 讀取，MTP+MSC composite，PID 010D，自動測試 v12，未實機確認，異常退 r102/r90/r67）
- 2026-12-17 lou-base r105 候選 USB 相簿總管無裝置修復：[r105](docs/updates/UPDATE-2026-12-17-lou-base-r105-usb-gallery-explorer.md)（r104 有枚舉 WPD+USBSTOR 都 OK 但總管無裝置，MSC daemon 卡 blocking bulk read、GetMaxLUN 未回；改 non-blocking CBW 組裝+ep0 優先+逐 CBW log，PID 010F，自動測試 v14，未實機確認，異常退 r104/r102/r90/r67）
- 2026-12-17 lou-base r107 候選 USB 相簿總管無裝置修復：[r107](docs/updates/UPDATE-2026-12-17-lou-base-r107-usb-gallery-format-capacities.md)（r106 ep0 thread 有效：GetMaxLUN write=1、INQUIRY OK，但 Windows 問 MSC READ FORMAT CAPACITIES 0x23 被拒、磁碟探測中止、無磁碟總管無裝置，MTP 只有 4 個 probe op；實作 0x23 照 Linux f_mass_storage 格式＋Dot 20:52 ready/sync 修正，PID 0111，自動測試 v16，未實機確認，異常退 r106/r102/r90/r67）
- 2026-12-17 lou-base r108 候選 USB 相簿 Android 無磁碟＋重插無法識別修復：[r108](docs/updates/UPDATE-2026-12-17-lou-base-r108-usb-gallery-android-mbr.md)（r107 使用者確認 iPhone/電腦正常、Xiaomi Pad 5 無磁碟；虛擬磁碟原為 superfloppy 無分割表，Android vold 需分割表建 volume，改 MBR partition1 type 0x0C 起始 sector 2048＋READ log 加 LBA；重插 OFF→ON 才識別，ON watcher 自動 soft reconnect/rebind＋daemon session reset/UNIT ATTENTION，PID 0112，自動測試 v17，未實機確認，異常退 r107/r102/r90/r67）
- 2026-12-17 lou-base r109 候選 USB 相簿 Pad 5 仍無磁碟修復：[r109](docs/updates/UPDATE-2026-12-17-lou-base-r109-usb-gallery-pad5-cluster.md)（r108 使用者確認重插已修、Xiaomi Pad 5 依然無磁碟，MBR 不是唯一原因；FAT32 cluster 64KiB 改 8KiB 常規幾何供 Android vold/fsck_msdos，watcher 不重置 suspended＋UDC state log，MSC 前 200 CBW log 判讀，PID 0113，自動測試 v18，未實機確認，異常退 r108/r107/r102/r90/r67）
- 2026-12-17 lou-base r110 候選 USB 相簿 Pad 5 仍無磁碟修復：[r110](docs/updates/UPDATE-2026-12-17-lou-base-r110-usb-gallery-pad5-alias.md)（FAT 8.3 短名 223 檔只剩 9 個 alias 的缺陷已確認修掉，Pad 是否因此不掛載待實測；Dot 21:53 更正 trace 主機歸屬，CBW #1144–2140 是 iPhone 非 Pad；唯一短名＋保留區簽名 sector＋1024 free clusters＋per-session log，PID 0114，自動測試 v19，未實機確認，異常退 r109/r108/r107/r102/r90/r67）
- 2026-12-17 lou-base r111 候選 USB 相簿 Pad 5 仍無磁碟修復：[r111](docs/updates/UPDATE-2026-12-17-lou-base-r111-usb-gallery-dotdot.md)（Dot 22:02 離線 FAT 對照：同 223 檔 r110 原樣只錯 Gallery/.. cluster=2、r111 改 0 後 PASS、映像只差 1 byte；Pad 根因未證實；PID 0115，自動測試 v20，未實機確認，異常退 r110/r109/r108/r107/r102/r90/r67）
- 2026-12-17 lou-base r112 候選 USB 直播 PC 延遲/無聲修復：[r112](docs/updates/UPDATE-2026-12-17-lou-base-r112-usb-live-pcr.md)（TS PCR 改每幀送出，原只在 keyframe 讓 VLC 時鐘恢復不足；音訊 PTS 超前牆鐘 256ms 丟幀追回；相簿同 r111 PID 0115，未實機確認，異常退 r111/r110/r102/r90/r67）
- 2026-12-17 Android v14 HUD 對齊眼鏡＋技巧分數＋隱藏除錯候選：[v14](docs/updates/UPDATE-2026-12-17-android-v14-hud-match-tricks.md)（v13 實機可用但大小/字體/陰影與眼鏡不同且無技巧分數；v14 改眼鏡 canopy 字型 atlas＋canopy 投影、無 halo，技巧照 view_tricks 繪製 popup/combo/結算卡，需眼鏡 r115 封包 v2，v1 舊韌體只畫 HUD；UI 只剩左上狀態膠囊，點開控制列、長按開除錯面板，未實機確認，異常退 v13+r114/r113）
- 2026-12-17 Android v13 平板繪製 HUD 候選 + lou-base r113 原始碼候選：[v13/r113](docs/updates/UPDATE-2026-12-17-android-v13-tablet-hud.md)（v12 已實機 OK、音頻略延遲可接受；HUD 以 TS 私有 PID 0x102 送 hud_v1+BF grid+時鐘，平板 Canvas 約 10Hz 繪製並依顯示幀 PTS 對齊，BF 預設跟隨眼鏡；舊韌體影音照常顯示等待 HUD。r113 韌體已建置（含技巧分數錄製），未實機確認，異常退 Android v12 / r112）
- 2026-12-17 lou-base r113 候選技巧分數錄製/合成還原：[r113](docs/updates/UPDATE-2026-12-17-lou-base-r113-trick-recording.md)（trick 狀態+事件 age 寫入 telemetry sidecar，相簿播放/Export with HUD/PC HUD 合成 v5 還原 popup/combo/結算卡；同版建入 Android v13 平板 HUD TS PID 0x102，相簿同 r111 PID 0115，未實機確認，異常退 r112/r111/r110/r102/r90/r67）
- 2026-12-17 lou-base r114 候選 USB 直播/PC 螢幕/USB 相簿互鎖：[r114](docs/updates/UPDATE-2026-12-17-lou-base-r114-usb-interlock.md)（開一項其他自動 OFF、開機直播+PC 只留直播、OFF 恢復逐項檢查；runtime 與 r113 同 hash，相簿同 r111 PID 0115，未實機確認，異常退 r113/r112/r111/r102/r90/r67）
- 2026-12-17 lou-base r115 候選平板 HUD 技巧分數：[r115](docs/updates/UPDATE-2026-12-17-lou-base-r115-live-hud-trick.md)（live HUD 封包 CX10HUD1 v2：header 36 bytes 不變、bytes 34-35 trick 長度、flags bit3、section 在 clock 後，ages 封頂 15 秒仿 sidecar；Android v14 起繪製 popup/combo/結算卡，v13 拒收 v2 封包 HUD 不繪製要用 v13 留 r114-；相簿同 r111 PID 0115，未實機確認，異常退 r114/r113/r112/r111/r102/r90/r67）
- 2026-12-17 lou-base r116 候選 USB 網路就緒閘門：[r116](docs/updates/UPDATE-2026-12-17-lou-base-r116-usb-net-ready.md)（Dot 23:08 缺口：相簿 OFF 不等於網路恢復，stop 永遠回 0 防困死但 netstate 分 restoring/ready/failed，開 USB 直播/PC 螢幕前 net-ensure 驗證連結/UDC/身分/usb0/DHCP，未就緒拒開且相簿保持 OFF；相簿同 r111 PID 0115，未實機確認，異常退 r115/r114/r113/r111）
- 2026-12-17 lou-base r117 候選 USB 直播選項 rollback 修復：[r117](docs/updates/UPDATE-2026-12-17-lou-base-r117-usb-live-rollback.md)（使用者 23:40 回報；r116 閘門對每次開直播都跑、任一檢查不過就 rollback，r117 只在相簿曾開/恢復未完成時擋，位址/DHCP 輕量修復不拆 gadget，身分須讀回 0x0104、DHCP 須為活著的 udhcpd，拒開提示附原因；相簿同 r111 PID 0115，未實機確認，異常退 r116/r115/r114/r113/r111）
- 2026-12-17 PC 直播一鍵 v5 VLC 無聲修復候選：[v5](docs/updates/UPDATE-2026-12-17-pc-stream-v5-vlc-audio.md)（r112 延遲改善但 PC 依舊無聲，Android v12 同 TS 有聲；音訊 PTS 比 PCR 落後 128ms，v4 零快取被 VLC 當遲到丟棄，v5 快取改 300ms＋VLC log 判讀，只改 PC 工具不動韌體，未實機確認，異常退 v4）
- 2026-12-17 PC HUD 直播程式候選：[PC HUD](docs/updates/UPDATE-2026-12-17-pc-hud-live.md)（不用 VLC 的獨立播放器，自己 demux /stream.ts、內嵌 ffmpeg 解影音、解析 HUD PID 0x102 以 PC 資源繪製 canopy/ARENA/BF OSD 同眼鏡版面，1280x720@60、H/B/M/F 按鍵、舊韌體等待 HUD；技巧分數不在即時封包內不繪，未實機確認，異常退 PC 直播 v5）
- 2026-12-17 PC HUD 直播 v2 1080p 候選：[v2](docs/updates/UPDATE-2026-12-17-pc-hud-live-v2-1080.md)（預設 1920x1080@60、R 鍵切 720，N3450 的 1366x768 面板上 1080 只是下縮放無畫質收益且 BGRA 管線約 498 MB/s，卡頓按 R 退 720；HUD 以 1080 設計尺寸 1:1 繪製同眼鏡、frame buffer 回收、視窗不超過螢幕、解析器接受 r115 封包 v2 保 HUD 照常；864p 是放大無多出細節，真 1080 需天空端 1080p60/100，未實機確認，異常退 v1/PC 直播 v5）
- 2026-12-17 PC HUD 直播 v3 修沒畫面候選：[v3](docs/updates/UPDATE-2026-12-17-pc-hud-live-v3-nopicture.md)（使用者 23:52 回報沒畫面；v2 無逾時 HTTP+阻塞 Read，眼鏡不送資料或硬解不出幀就靜止灰屏不重連，v3 加 dial/header 逾時+cancel、首幀/閒置 watchdog 分 nodata/noframe/stalled、有資料無幀自動 HW->SW->720 降級、狀態列顯示 RX/HW-SW/錯誤且無幀也重繪、ffmpeg stderr 入 log；不動韌體，未實機確認，異常退 v2/PC 直播 v5）
- 2026-12-17 PC HUD 直播 v4 修白畫面候選：[v4](docs/updates/UPDATE-2026-12-17-pc-hud-live-v4-white-window.md)（使用者 23:59 截圖 v3 視窗全白，連 placeholder/狀態列都沒有；NULL 背景 brush + 只靠未檢查回傳的 StretchDIBits，blit 沒畫出就停在預設白色且 log 無痕跡，v4 改黑底 brush/WM_ERASEBKGND/FillRect 黑、DIB section+StretchBlt 為主路徑而 StretchDIBits 降為有 log 的 fallback、無幀時 GDI 文字畫狀態列、paint/blit 結果入 log；不動韌體，未實機確認，異常退 PC 直播 v5）
- 2026-12-18 PC HUD 直播 v5 修「有 HUD 沒畫面」候選：[v5](docs/updates/UPDATE-2026-12-18-pc-hud-live-v5-nobuffer.md)（使用者 00:10 回報有 HUD 沒畫面、猜 864 不支援；實為 ffmpeg pipe TS 輸入帶 -fflags nobuffer 永遠探測不完串流，720/864/1080 全零幀零聲，HUD 由 Go scanner 獨立解析所以只剩 HUD，檔案輸入測試抓不到；v5 拿掉 nobuffer 改 probesize/analyzeduration 1M 明確限制探測、參數抽純函式加回歸測試，合成 1536x864@120 pipe 驗證 180 幀+音訊；不動韌體，未實機確認，異常退 PC 直播 v5 VLC 版）
- 2026-12-17 lou-base r106 候選 USB 相簿總管無裝置修復：[r106](docs/updates/UPDATE-2026-12-17-lou-base-r106-usb-gallery-ep0-thread.md)（r105 有枚舉 WPD+USBSTOR 都 OK、GUID 已註冊但總管無裝置無磁碟，MTP 整段 ON 零 op/ep0 未讀、MSC 無 GetMaxLUN/CBW；兩 daemon ep0 改獨立 thread+MTP bulk non-blocking，照 Dot 20:45，PID 0110，自動測試 v15，未實機確認，異常退 r105/r102/r90/r67）
- 2026-12-17 lou-base r104 候選 USB 相簿自動 OFF 修復：[r104](docs/updates/UPDATE-2026-12-17-lou-base-r104-usb-gallery-msc-ready.md)（r103 切 ON 自動回 OFF，msc-daemon-ready fail：MSC descriptors 分段寫入被 FunctionFS 拒；改單次寫入＋短讀回 SCSI 錯誤，PID 010E，自動測試 v13，未實機確認，異常退 r102/r90/r67）
- 2026-12-17 lou-base r98 候選 USB 相簿端點修正：[r98](docs/updates/UPDATE-2026-12-17-lou-base-r98-usb-gallery-endpoints.md)（r97 test-v6 log：PID_0107/WPD、DeviceInterfaceGUIDs 已在 registry、總管出現裝置節點但點進去空、daemon 仍零 bulk op；端點改 Android/uMTP 的 81/02/83、命令單次讀取、session 前查詢放行、OpenSession 冪等、0x65 回覆、新身分 PID 0108 避開快取空裝置、ON/OFF 身分讀回驗證，自動測試 v7，未實機確認，異常退 r97/r96/r95/r94/r90/r67）
- 2026-12-17 lou-base r92 候選 USB 相簿枚舉修復：[r92](docs/updates/UPDATE-2026-12-17-lou-base-r92-usb-gallery-fix.md)（r91 已刷已開但 Windows 無相簿裝置；逐步檢查+狀態讀回驗證+soft_connect 強制重枚舉，daemon 端點對齊 Android MTP，附 PC 自動測試工具查 PnP/SSH log/90 秒枚舉監看，未實機確認，異常退 r91/r90/r67）
- 2026-12-17 Android v12 候選 Pad 5 v11 佇列溢位修復：[v12](docs/updates/UPDATE-2026-12-17-android-v12-queue-overflow.md)（影片 1536x864 AU 90fps 顯示 40–42fps 佇列 524→1217KB 捨層 0 峰值 1535KB 溢位 session=11；全 tid0 捨層永不觸發；批次 chunk、drain 節流、佇列深降 render、捨層 latch 到 keyframe，狀態加輸出 fps/tid峰值，未實機確認，異常退 v8/v11）
- 2026-12-17 Android v15 候選平板錄影：[v15](docs/updates/UPDATE-2026-12-17-android-v15-recording.md)（控制列錄影鈕，H.265+AAC 不重新編碼封裝 MP4 存 Movies/CX10，不燒 HUD、全幀率，keyframe 起錄、SPS 解析寬高、音訊 PTS 取自 TS、音軌等上限 2 秒、斷線/模式變更自動分段、writer 佇列滿停錄影不拖直播；host 測試 RecordTimeline/HevcSPS 新增全過，未實機確認，異常退 v14）
- 2026-12-18 Android v16 候選平板錄影修復：[v16](docs/updates/UPDATE-2026-12-18-android-v16-recording-fix.md)（使用者回報按錄影沒存檔且看不到狀態；原因 intra refresh 串流中途幾乎無 keyframe，v15 待命等不到、狀態又只在隱藏除錯面板；v16 待命逾 1.2 秒自動重連取 keyframe、右上錄影狀態膠囊常駐（待命/REC 計時大小/已存檔名/失敗原因）、音軌等待從按錄影起算、錄影 AU 去 AUD 補參數集；host 測試 HevcAu 新增全過，未實機確認，異常退 v15）
- 2026-12-18 Android v17 + PC HUD v6 HUD 可選低值警報候選：[警報](docs/updates/UPDATE-2026-12-18-hud-low-alarms-android-v17-pc-v6.md)（兩端共用項目/門檻/遲滯，電池 3.50V、RC 30% 預設開，MCS/眼鏡電壓/高度可選，PACK 自動換算串數，只判 valid metric 不誤報，紅色橫幅閃爍+每2秒嗶聲可關；Android 控制列「警報」對話框，PC 按 A 面板 ↑↓←→/空白/S，設定保存；不動韌體需 r113+，未實機確認，異常退 Android v16/PC v5）
- 2026-12-18 Android v18 直接錄畫面+HUD 候選：[v18](docs/updates/UPDATE-2026-12-18-android-v18-screen-hud-recording.md)（使用者要求直接錄接收畫面＋繪製的 HUD、不用等飛機解鎖；v18 按下立刻錄，不等 arm/keyframe/重連，未連線/未解鎖錄黑畫面+HUD，錄影中連線/解鎖/拔插/切模式不中斷不分段；PixelCopy 擷取畫面＋同一 HUD overlay/警報橫幅合成，GL 渲染進編碼器 H.264 720p30+AAC 存 Movies/CX10，UI 不入鏡；聲音不等、軌道佈局最多等 0.7 秒，失敗明示不拖直播；取代 v15–v17 原始 H.265 封裝，host 測試 ScreenRecordClock 新增全過，未實機確認，異常退 v17）
- 2026-12-18 PC HUD 直播 v7 修卡頓/斷線重連感候選：[v7](docs/updates/UPDATE-2026-12-18-pc-hud-live-v7-stutter.md)（使用者 00:30 回報 v6 有畫面但非常卡、像一直斷線重連；v6 預設 1080p60 BGRA 管線約 498 MB/s 對 N3450 1366x768 面板無畫質收益，解碼跟不上 tee 佇列滿就拆 session、降級只在零幀觸發故同設定重連循環；v7 預設改 720p30 約 110 MB/s、R 切解析度/T 切 30/60fps、tee 佇列改 8MiB 位元組上限吸收突發、卡住自動降級 1080->720->30fps->軟體解碼快速重連、overlay 緩衝重用減 GC、fast_bilinear；不動韌體，未實機確認，異常退 PC HUD v6/PC 直播 v5）
- 2026-12-18 PC HUD 直播 v8 自動偵測解析度候選：[v8](docs/updates/UPDATE-2026-12-18-pc-hud-live-v8-auto-resolution.md)（使用者問 PC 能否自動偵測解析度；v8 預設 AUTO，偵測 PC 主螢幕 GetSystemMetrics + 天空端來源 HEVC SPS，螢幕≥1920x1080 且來源>720p 才選 1080，否則 720，N3450 1366x768 自動 720p30 不退步、1080 螢幕+864p/1080p 自動 1080 HUD 1:1、720p 來源不白上採樣；天空端切模式自動跟隨、需換尺寸才重連一次，R 循環 AUTO->720->1080->AUTO 手動覆寫，卡住降級改手動 720 不被 AUTO 拉回，狀態列顯示 AUTO 解析度與 src 來源；不動韌體，host 測試 AUTO 決策表/SPS 解析/跨封包搜尋全過，未實機確認，異常退 PC HUD v7）
- 2026-12-18 Android v19 錄影改原生解析度候選：[v19](docs/updates/UPDATE-2026-12-18-android-v19-native-resolution-recording.md)（使用者問安卓解析度與原生錄影負荷後指示做；負荷全在平板、眼鏡串流不變；v18 固定 1280x720，v19 按下快照目前串流原生尺寸，864p 錄 1536x864、1080p 錄 1920x1080、720p 錄 1280x720，維持 30fps、位元率依像素約 11.5/18/8 Mbps，未連線先按用 1920x1080 立刻開始，錄影中切模式不分段下一段換新尺寸，編碼器拒絕原生尺寸降級 720p 並明示，REC 膠囊顯示實際尺寸；順修 Dot v18 三點：PixelCopy 每幀獨立 bitmap 所有權/逾時 abandoned、影音同以按下為零點、close 非阻塞；host 測試 ScreenRecordClock 擴至 30 項全過，未實機確認，異常退 v18）
- 2026-12-18 PC HUD 直播 v9 原生解碼候選：[v9](docs/updates/UPDATE-2026-12-18-pc-hud-live-v9-native-decode.md)（使用者 00:45「PC 改原生解碼」；v8 AUTO 把 864p 縮 720 或放大 1080，v9 預設原生尺寸解碼 1536x864/1920x1080/1280x720、ffmpeg 不做 scale、視窗只顯示縮放、HUD 原生尺寸繪製；開播 pre-roll 緩衝 TS 等 SPS 再以原生尺寸啟動解碼器灌入緩衝，不重連不丟 keyframe，未連線等不到 SPS 先 720p、連上自動重連切原生，切模式自動跟隨，來源尺寸 per-session 不沿用舊值；R 循環 原生->720->1080->原生，狀態列 NATIVE 尺寸與 src 應相同；原生 864p30 約 159 MB/s 比 v8 的 720p 重，卡住自動降級手動 720 不循環重連；順修 Dot v8 兩點：SPS 單層 reserved_zero_2bits 位元錯誤（真實 libx265 SPS 三尺寸交叉驗證）、scanner 每包重掃 4KiB 改增量+3-byte start code；host 測試含合成 640x360 原生解碼整合全過，不動韌體，未實機確認，異常退 PC HUD v8）
- 2026-12-18 PC HUD 直播 v10 修閃爍/巨大延遲/沒聲音候選：[v10](docs/updates/UPDATE-2026-12-18-pc-hud-live-v10-flicker-delay-audio.md)（使用者回報 v9 畫面一直閃、延遲巨大、沒聲音；三症狀同循環：v9 每 session 清來源尺寸，SPS 晚於 pre-roll 就先 720p 再重連切原生、下一輪再清零，Dot v9 已指出；v10 記住來源尺寸直接原生啟動、同尺寸 SPS 不重連、真換尺寸重連一次且不餵舊解碼器錯切幀；paint 只填黑邊不整片塗黑；tee 佇列 8MiB->2MiB、探測減半+-max_delay 0+-flush_packets 1，延遲上限約 0.7 秒；音訊佇列加深、AUD 計數與首 PCM log 可判讀沒聲音；overlay 合成持鎖修 Dot 競態；host 測試與合成 864p120 管線滴餵全過，不動韌體，未實機確認，異常退 PC HUD v9）
- 2026-12-18 PC HUD 直播 v11 修 864 顯示 720/延遲約1秒候選：[v11](docs/updates/UPDATE-2026-12-18-pc-hud-live-v11-native-delay.md)（使用者回報 v10 不閃但延遲約1秒、開864p120狀態列顯示720；影格證 src1536x864 偵測正確，是原生卡一次就自動降級手動720不再回來、積壓佇列排不掉；v11 第一次卡先原生重同步清積壓、20秒內再卡才降720並在狀態列寫明原因，tee佇列2MiB->768KiB+啟動3秒寬限，paint直接StretchDIBits免每幀複製整張畫面+GDI_ERROR檢查，硬解fps丟幀後才hwdownload只轉保留30fps不轉全部120fps，探測500k->200k/100k+-thread_queue_size 4+-fps_mode passthrough，音訊20ms小塊；host測試與合成864p120管線/滴餵首幀lag 0.30->0.12s全過，HW路徑未實機，不動韌體，未實機確認，異常退 PC HUD v10）
- 2026-12-18 PC HUD 直播 v12 修有HUD無畫面無聲音/原生解析度+原生幀率/警報預設關閉候選：[v12](docs/updates/UPDATE-2026-12-18-pc-hud-live-v12-native-fps.md)（使用者回報 v11 有HUD無畫面無聲音並指示解析度不要降、進來什麼解析度幀數就用什麼、警報預設關閉；原因：v11 探測200k/100ms可能在第一包128ms音訊PES前結束、中途加入SPS可能在200KB後，兩解碼器都認不到串流，加上hwdownload在N3450不保證硬體幀/相容像素格式graph可能不出畫面，Dot v11審查已預警；v12探測恢復1M/1M、拿掉hwdownload回v10 graph、拿掉fps丟幀濾鏡與30/60上限來源幀率直通、卡住同原生尺寸/幀率重同步連續卡只切HW->SW永遠不自動降720/幀率、警報五項預設全OFF；host測試與合成864p120管線240幀原生+音訊PCM全過，864p120全幀率BGRA約635MB/s負荷重誠實註明，未實機確認，異常退 PC HUD v10）
- 2026-12-18 PC HUD 直播 v13 修原生864只41fps軟解卡頓/GPU硬解自動偵測/狀態列清晰候選：[v13](docs/updates/UPDATE-2026-12-18-pc-hud-live-v13-hw-decode.md)（使用者影片狀態列SW 41fps一點都不順、狀態列字模糊、要求自動偵測GPU硬解；原因：v12每幀轉BGRA約637MB/s+每幀合成HUD但60Hz面板丟一半沒顯示幀，N3450塞滿佇列卡住後硬解直接降軟解，軟解HEVC 864p約41fps；狀態列烘在原生overlay跟畫面最近鄰縮小而模糊，Dot v12已指637MB/s與顯示管線；v13解碼仍原生解析度+原生幀率不降，啟動讀ffmpeg -hwaccels自動偵測只試本機有的QSV->D3D11VA->DXVA2->軟解一條卡換下一條、轉換限自動偵測面板更新率fps濾鏡在format=bgra前只轉要上屏幀、HUD合成只做上屏幀、狀態列GDI視窗解析度ClearType繪字、fps分列解碼/上屏與實際路徑；host測試全過，未實機確認，異常退 PC HUD v12）
- 2026-12-18 PC HUD 直播 v15 程式自己硬解候選：[v15](docs/updates/UPDATE-2026-12-18-pc-hud-live-v15-hw-decode.md)（v14 外部 VLC 轉送使用者回報完全不可用、VLC 無畫面，指示製作程式使用硬解；v15 不經 VLC，內嵌 ffmpeg 程式內硬解+自有視窗+HUD 合成；修 v13 QSV graph：每路固定 hwaccel_output_format 並明確 hwdownload,format=nv12 再 fps/format=bgra，自動偵測 QSV→D3D11VA→DXVA2→軟解；落後丟最舊 TS 跳回即時邊緣不斷線重連，原生解析度、警報預設關；host 測試全過，未實機確認，異常退 PC 直播 v5）
- 2026-12-18 PC HUD 直播 v16 修 v15 卡到無法用候選：[v16](docs/updates/UPDATE-2026-12-18-pc-hud-live-v16-display-pipeline.md)（使用者回報卡到無法用；v15 log 證實 QSV 解碼有出畫面，但 120fps 全部下載 NV12 再轉 864p60 BGRA+GDI 縮放，N3450 跟不上、佇列每約 5.5 秒丟 1.1MiB 跳幀；v16 解碼仍原生解析度/幀率，丟幀與縮放移到下載前，QSV 用 vpp_qsv 在 GPU 做幀率轉換+縮放到螢幕尺寸才下載，D3D11VA/DXVA2/軟解先 fps 丟幀，下載/管線/HUD/paint 改顯示尺寸（狀態列 disp 標明、非解碼降級）；host 測試全過，未實機確認，異常退 v15）
- 2026-12-18 PC HUD 直播 v14 VLC串流+HUD繪製候選：[v14](docs/updates/UPDATE-2026-12-18-pc-hud-live-v14-vlc-hud.md)（使用者回報 v13 還是非常卡且斷線重連並指示用類似 VLC 串流加 HUD 繪製；v13 log 證實 QSV filter graph 壞掉 fps 在 hwdownload 前 qsv 幀無法轉換 0 幀，D3D11VA/DXVA2/軟解每約3秒只出47-64幀就被停滯判定重連十幾次到眼鏡 nodata；根本原因 BGRA 管線+GDI 軟體縮放塞滿 N3450 且落後就重連；v14 畫面聲音整條交給已安裝 VLC 硬解+GPU渲染+音訊同步參數同已確認 OK 的 PC 直播 v5 300ms快取 drop-late-frames，mpv/ffplay 備援自動偵測，內嵌 ffmpeg 無 SDL2 輸出裝置已查證；本程式連眼鏡一次、本機 HTTP 轉送 TS、解析 HUD PID 0x102 畫透明穿透層疊追蹤播放器影片區，狀態列視窗解析度清晰繪字；落後丟最舊 TS 跳回即時邊緣不斷線重連，原生解析度幀率不降、警報預設關、移除內嵌 ffmpeg exe 約43MB->6MB，需已裝 VLC；host 測試全過含 relay 整合，未實機確認，異常退 PC HUD v13 或 PC 直播 v5）
- 2026-12-18 lou-base r118 候選 USB直播/PC螢幕/USB相簿開機預設關：[r118](docs/updates/UPDATE-2026-12-18-lou-base-r118-usb-session-only.md)（使用者要求三功能每次開機預設 OFF；查證 r117 相簿本來 session-only，但直播/PC螢幕會把 ON 寫入持久設定、開機保留，r118 在 app 啟動、服務讀設定之前三項一律強制 OFF 並 flush 清除殘留值，選單顯示 OFF、不開 socket、面板維持 FPV、gadget 維持 NCM+ACM，選單手動開/互鎖/r117 rollback 修復保留，kernel/DTB/相簿 daemon/PID 0115 不變；runtime 交叉建置/打包斷言/安裝器 go vet/test 中英 PASS，未實機確認，異常退 r117）
- 2026-12-18 Android v20 Pad 5 螢幕串流到眼鏡候選：[v20](docs/updates/UPDATE-2026-12-18-android-v20-screen-to-goggles.md)（使用者 19:48 核准製作；控制列新增「螢幕→眼鏡」，MediaProjection 擷取 Pad 5 螢幕、GL letterbox 保比例不拉伸、MediaCodec 硬編 H.265 1280x720@30 8Mbps 1秒GOP，Annex-B 直推 TCP 192.168.3.1:8081 同 PC 螢幕工具形狀，眼鏡 r117 韌體零改動；keyframe 統一前置 csd 參數集自包含、送出佇列積壓丟未送 P 幀加 peer window/RTO 重傳、螢幕模式獨立 NCM 連線不動已確認觀眾 session、啟動先停觀眾與錄影、靜態畫面每 500ms 重複幀防眼鏡 10 秒閒置跳回 FPV；無聲音、DRM 內容擷取黑畫面為 Android 系統限制；host 測試全過含新增 ScreenSendTest，未實機確認，異常退 v19）
- 2026-12-18 天空端碼率占比 70% 測試版候選：[share70](docs/UPDATE-2026-12-18-air-share70-test.md)（使用者實測 Max Bitrate 40 / Max Bandwidth 40 實際碼率最高約顯示 cap 六成、全模式近距離皆然；原始碼證據 kestrel-air 目標 = throughput × 70% × 82% ≈ 57.4%，本版只改編譯參數 `KA_VIDEO_SHARE=70` 拉到 70%，但所有 MCS 直接取 70%、負 MCS 也從 35%/50% 拉高，弱訊號崩落/區塊/延遲抖動是測試重點；一鍵部署工具原始碼 tools/cx10-air-share70-deploy-pc-src 中英、exe 未附，Lite+ 身分閘門、pre-share70 備份不覆寫、試跑才替換、裝置端 size+md5 判定、`-rollback` 回復；A/B 同場景 720p60/864p120 × Max BW 40/20MHz 量碼率/MCS/延遲/區塊/弱訊號，先試 Max BW 20MHz 對照 gee_h 區塊假說；host 測試 556 checks 全過，未實機部署/未飛行，異常立即 rollback）
- 2026-12-18 fpvOS #63 rebase 到 next c3348ee：[pr63](docs/updates/UPDATE-2026-12-18-fpvos-pr63-rebase.md)（CX10 experimental board target 零衝突 rebase，新 head `9a54b5f2`、5 commits、0 behind，吃到 kestrel-gnd pin `016c0eb1` 含 gnd401 按鍵 #43 與統一 MP4 #52；config 成功、58 defconfig 符號全落、board host tests 59 checks 全過、backend C syntax-only 與 shell `bash -n` 過；exact head 未實機、clean build 色偏未解、full build/.fwu 未做、Open8030 ascent-f401 profile 仍缺，experimental 定位不變、不宣稱可用）
- 2026-12-19 120→60 pacing 基線桌測＋一鍵擷取工具候選：[pacing](docs/updates/UPDATE-2026-12-19-pacing-capture-tool.md)（Dot 選項 3：864p120 即時不順先量到幀/解碼/上屏節奏，不改韌體/碼率/DVR/圖傳、與 #50 及 share70 分開；基線表固定 Max BW 20MHz、HUD 重繪 10Hz、USB 功能全關、同橫掃場景，依序 720p60/864p60/864p120/864p120 重複各 20 秒，判讀見 [baseline](docs/updates/UPDATE-2026-12-19-pacing-baseline.md)；一鍵工具原始碼 tools/cx10-pacing-capture-pc-src 中英＋Python 分析器、exe/zip 未附，preflight SSH 存 model/uptime/ps/cmdline 證據，現行 r117 類版本未以 `--trace-dir` 啟動時第一級停止、不寫 req/不重啟/不刷機，僅掃描無法確認才退 /tmp req 探測並防舊檔冒充，擷取下載以遠端 stat＋56-byte 對齊驗證完整性、內建分析輸出與 Python 版逐字相同；host vet/test 雙 tag 全過，候選未實機確認，第一次跑很可能只產出證據 log，下一步是否做啟用 trace 的候選版待使用者決定）
- 2026-12-19 Android v21 MediaProjection 前台服務崩潰修復候選：[v21](docs/updates/UPDATE-2026-12-19-android-v21-fgs-fix.md)（v20 在 Pad 5 實機崩潰 `SecurityException: Media projections require a foreground service of type FOREGROUND_SERVICE_TYPE_MEDIA_PROJECTION`；manifest 權限與 `foregroundServiceType="mediaProjection"`、typed `startForeground` 都有，錯在順序——v20 先 `getMediaProjection()` 才啟動前台服務，Android 要求 mediaProjection 前台服務必須已在運行；v21 先啟動 `ScreenStreamService`、等 `startForeground` 完成回呼後才 `getMediaProjection()`，失敗以狀態訊息呈現並停服務不再崩潰，versionCode 21；host 測試全過、APK badging/權限/service type 0x20/apksigner 驗證過，APK 直接交付不進 DUMP 也不進公開 repo；未實機確認，異常退 v19 觀戰）
- 2026-12-19 Android v22-v27 Pad 5 螢幕→眼鏡迭代候選：[v22](docs/updates/UPDATE-2026-12-19-android-v22-screen-diag.md) 診斷修復（螢幕失敗不再被觀戰 8080 狀態覆蓋、等觀戰執行緒完全退出才 claim NCM、8081 ARP/rx/tx/synRetry 診斷）、[v23](docs/updates/UPDATE-2026-12-19-android-v23-screen-entry.md) 常駐大按鈕與狀態前綴、[v24](docs/updates/UPDATE-2026-12-19-android-v24-diag-latch.md) 診斷面板鎖定＋log 複製/分享、[v25](docs/updates/UPDATE-2026-12-19-android-v25-encoder-fallback.md) HEVC 編碼器參數降級（實機 log 證明 8081 已連上、失敗在 vendor encoder configure 拒絕 optional key）、[v26](docs/updates/UPDATE-2026-12-19-android-v26-tcp-first.md) TCP 先握手才啟動擷取＋backlog 上限 256KB（v25 曾連上送 91KB 但眼鏡無畫面）、[v27](docs/updates/UPDATE-2026-12-19-android-v27-syn-fallback.md) SYN 三段相容降級（mss+wscale→mss-only→no-options，v26 加 Window Scale 後 SYN 無回應）＋顯示路徑診斷（key/firstKey/fmt/lastPeerTcp）；versionCode 27，APK 直接交付不進 DUMP 也不進公開 repo；v27 未實機確認，異常退 v19 觀戰）
- 2026-12-20 r118 回原廠再刷回 preflight 檢查表＋唯讀一鍵檢查工具原始碼：[restore-preflight](docs/updates/UPDATE-2026-12-20-restore-preflight-checklist.md)（唯讀準備、不執行刷機，刷機時機由使用者決定；既有 `cx10-restore-stock.exe` 內嵌原廠 18.21.17 kernel+dtb、只寫 dtb+kernel、stock rootfs 與 fpvOS bank 不寫，身份/掛載檢查、backend GPT/bank preflight、寫後比對、UART log，host mock 測試通過、未實機驗證；preflight 一鍵版驗 restore/r118/r117/r67 exe SHA-256，散裝或 zip 內都認、搜尋同資料夾與 `Desktop\DUMP\FPVOS`、眼鏡 SSH port 僅連通不登入、產出時間戳 log，host 實測四檔 hash 全符合（含 zip 內 r118/r117）；工具原始碼 tools/cx10-restore-preflight-pc-src（Go 一鍵版＋先前 .py 版），exe/zip 未附；檢查表含電量與穩定供電、r118 現況、配對/設定、天空端版本、SD 備份、fallback r117/r67 與失敗分支，禁用 lou 原始 modified flasher、不用原廠 updater 刷非原廠映像；round trip 從未實機驗證、首次執行）
- 2026-12-20 restore quiesce＋verify 空白修復候選：[restore-preflight](docs/updates/UPDATE-2026-12-20-restore-preflight-checklist.md)（實機 r118 第一版 S46 stop exit 0 但 /persist 仍掛載、工具安全停止未寫入，修法 sync 後迴圈卸載至消失最多 5 次、每次印 fd/cwd/exe 佔用者診斷、以掛載消失為準；第二版實機 quiesce 已通、UBI 分離、backend preflight stock=userapp0、.fwu hash 通過，但 verify 前景執行連續 5 次 SSH 輸出全空白含 sentinel 安全停止未寫入，判讀為長指令輸出整段遺失而非封包 hash 錯；第三版 verify 改 nohup 背景執行、stdout/stderr/rc/解包清單寫裝置端 /tmp/cx10-verify.out/.rc、小查詢輪詢 60 次×2 秒、先清舊結果防 stale、失敗/逾時印 df/dmesg/ps 診斷，不跳 verify，rc!=0/缺 integrity/逾時都停止不寫入；中英原始碼 tools/cx10-restore-stock-pc-src 同步、preflight hash 已更新，host go vet/test 全過，候選未實機驗證，exe/zip 未附；重跑前重開確認 r118 正常、preflight 全 OK，失敗保留 log 勿反覆刷）
- 2026-12-21 lou-base r119 跟上上游 kestrel-gnd c168183 候選：[r119](docs/updates/UPDATE-2026-12-21-lou-base-r119-upstream-c168183.md)（r118 基底 73a812c 到 c168183 共 90 commit，unified MP4/Draco/MaxBW AUTO/DVR roll 等；CX10 中文/legacy HUD/電壓時間/Refresh Sync OFF+pacing/雙模式音訊/USB三功能開機OFF/864p60/編號檔名/gallery HUD匯出保留；鎖20設定不被AUTO覆蓋；glyph全掃、runtime交叉建置、安裝器go test PASS，候選未實機，退r118/r67）
- 2026-12-24 lou-base r118 全英文 UI 候選安裝器建置腳本：tools/cx10-install-lou-base-pc-src/build-r118-english.sh（同日常 r118、選單/說明/HUD 英文，USB直播/PC螢幕/USB相簿開機預設 OFF session-only；本次僅同步建置腳本，.fwu/exe 未附、UPDATE 文件與英文 .fwu 製作腳本尚未進 repo；腳本中英兩次建置寫入同一個 cx10-install-r118-english.exe、最終檔為英文版；候選未實機確認，異常退中文 r118 安裝器）
- 2026-12-28 lou-base r120 追上游 kestrel-gnd d2bae93 候選 + 狀態更新：[r120](docs/updates/UPDATE-2026-12-28-lou-base-r120-status.md)（只換 runtime：radio start-code 只搜一次、錄影/HUD CPU 降成本、MP4 writer、encoder 提前開啟、1080p100+ 直錄 stream 單 keyframe 不能跳轉、Video Mode 1080p120/50fps/4:3 未測；kernel/DTB/open8030 vrx profile 同 r118、f401 另一變數勿混測，encoder cached fallback uncached；製作腳本 lou-base/make-lou-base-r120.py，安裝器/.fwu 未附，未實機驗證退 r118。日常仍 r118、鎖 BW20、720p60 最順；上游 PR #51/#63/Open8030#1/kestrel-air#8 皆 open 未 merge，WebFlasher 無 CX10 target；英文候選包僅單一外部測試者私下測試正常配對/錄影/USB live/gallery，私下包不公開不轉傳）
