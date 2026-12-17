# CX10 各版本詳細記錄說明及筆記

> CADDX Ascent HD Goggles CX10（F401 V2.0、AR9311）fpvOS 移植逐版記錄。彙整日期：2026-12-17。
> 資料來源：專案 `UPDATE-*.md` 共 151 份逐檔原文、`~/memory/topics/cx10-*.md`、`~/MEMORY.md`、repo README 版本表。
> 判讀約定：**已確認**＝使用者實機確認或 log 證明；**候選**＝已做/已交付但未實機確認（不寫成完成）；**淘汰/勿重跑**＝已證失敗或已被取代。
> ⚠️ 後續確認更正（優先於內文舊標示）：r64 配對持久化已實機確認（`/persist`、`PERSIST OK`）；r67 Open8030 v0.3.0 已實機確認正常、為凍結 fallback；40MHz 自動升寬自 r65b 起跟隨上游（bench 實測 34.51 Mbps/MCS10，飛行行為未驗）。內文 r39–r67 段以該版文件當下記載為準，與此更正衝突時以此為準。

## 目錄

1. 目前狀態總覽、版本編號體系、工具清單、上游 PR、鐵則教訓（Part 4）
2. own-build r13–r31 ＋ lou-base r1–r38 逐版（Part 1）
3. lou-base r39–r67 ＋ 附屬工具逐版（Part 2）
4. lou-base/Rebase r68–r89 ＋ USB 直播系列逐版（Part 3）

---
# CX10 筆記片段 Part 4：目前狀態、版本體系、工具、PR、鐵則

> 來源：`~/memory/topics/cx10-*.md` 全部（build-history、early-probe-flash-garble、hardware、lou-base-recording-link-boot-clock-audio、pairing-40mhz-upstream-chase、r77-r80-resolution-usb、rebase-r67-r76、upstream-prs-2026-12-16）、`~/MEMORY.md`、`~/workspace/ascent-cx10-f401-fpvos/README.md`。
> 標記原則：（已確認）＝使用者實機確認或原文明確寫已解決；（候選/未確認）＝已做/已刷但未實機確認、或僅 host 驗證；（未解）＝尚無根因或未查。README 開頭與功能表有舊段落（仍寫 r64/r67/r80），但同檔後段已追加至 r89，引用時以較新段落為準並註明落差。

## 1. 目前狀態總覽

### 1.1 一句話狀態

- 裝置：CADDX Ascent Goggles CX10（Ascent HD Goggles、4.5 吋 box 型），F401 V2.0 主板、AR9311 平台，原廠 `Ascent_L_Gnd_18_21_17`；CX10 是眼鏡板名，不是 Cheerson CX-10。（已確認）
- 日常路線：lou-base（lou 的 kernel+rootfs ＋ 我們的 DTB/strap hog/adc-keys、保留 radio vqmmc）為正式/日常基底；2026-12-15 因介面與上游差太多，使用者指示 Rebase 到上游 runtime（`73a812c`），r68 之後即 Rebase 線，仍沿用同一組 r 編號往上加。（已確認方向）
- 最新版：**r89 候選**（README 追加段）：新增 PC 螢幕串流到眼鏡，`SYSTEM > PC 螢幕` 預設 OFF，眼鏡在 USB 網路 `192.168.3.1:8081` 收 H.265、走相簿解碼路徑取代 FPV 畫面，斷線自動還原；PC 一鍵工具原始碼 `tools/cx10-pc-screen-pc-src`（中英、exe 未附），內嵌 ffmpeg 擷取桌面、以 hevc_qsv/libx265 編碼推送。**未實機確認。（候選）**
- 已確認 fallback：**r67**（Open8030 v0.3.0、只換眼鏡 radio img、PA/bw_auto 設定保留、spectator 無 UI、天空端免重刷），使用者實機確認正常，是 Rebase 出事時的退回點。（已確認）README 亦多次寫異常退 r67（r80/r82–r86 等）；r88 文件寫 fallback r87/r86/r67，即近版候選可先退、最終退 r67。
- 其他已確認里程碑（lou-base/Rebase 線）：連線約 10 秒（r46 peer 輪換 1 秒）、開機約 18 秒（r51 移除 i2c resets）、時鐘外接 PCF8563（i2c-1 0x51，r56 關機續走）、無 SD 配對保存（r64 `/persist`、`PERSIST OK`）、雙模式錄影音頻（r58 stock fmt3、Open8030 cmd43；Rebase 後 r76 接回，使用者回「有聲音」，模式未註明）、r75 字形「字符ok」、r78 LEAD 較好且關 HUD 卡頓幾乎消失、r80 PC USB 直播（約 0.55 秒端到端）、iPhone 直播＋同時錄影＋錄影音頻、Android 直播 v8 為可用 fallback（偶爾卡、錄影時更嚴重）。（已確認）

### 1.2 近版演進（r67 之後，確認/候選分開）

| 版本 | 內容 | 狀態 |
|---|---|---|
| r67 | Open8030 v0.3.0 radio img | （已確認）正常，fallback |
| r68 | Rebase 上游 `73a812c` | （未安裝）.fwu 22,265,591 bytes 超過 fpvos 分區可用上限 21,757,952，寫入前被拒、裝置留在 r67；**不要重跑 r68** |
| r68b | 瘦身（移除未用 ui/1280x720 資源，20,918,854 bytes） | 已刷入但主畫面無反應：上游無 CX10 前板按鍵定義 |
| r68c | 移植 gnd401 按鍵路徑（I2C-1 0x54、原廠 8 鍵表、ADC retry） | （已確認）正常，但全英文 |
| r69–r71 | 中文選單/說明、舊 HUD decode fallback、回放尺寸放寬、眼鏡電壓、SYSTEM 調時 | 已接回，**未逐項明確確認**（使用者逐版回報下一個問題） |
| r72 | Refresh Sync OFF 保存（固定鍵 `display_lock_cx10-f401`）＋ `cx10_pacing` | 使用者：卡頓「有好一點但差別不大」，未解決 |
| r73 | 固定 `cx10-f401` 螢幕校準 profile（跳 FOLLOW、不設 `kFollowOk`） | 使用者回報螢幕已校準；卡頓未解 |
| r74–r75 | 說明中文化、字形子集 558→587、修全形標點被當 icon | （已確認）r75「字符ok」 |
| r76 | 雙模式錄影音頻接回（`DVR > 錄音` 預設 OFF） | （已確認）「有聲音」（模式未註明） |
| r77 | 錄影編號檔名 `fpvOS_NNNN.mp4` | （候選）未實機確認 |
| r78 | LEAD 在 60Hz 面板＋864p120 真正保持（半刷新格） | （已確認）LEAD 較好；關 HUD 卡頓幾乎消失→HUD 重繪為主嫌 |
| r79 | 飛行 HUD/Betaflight OSD 刷新節流 10Hz | （已取消）節流已併入 r80+，對卡頓效果未確認 |
| r80 | USB 直播原型（`SYSTEM > USB 直播` 預設 OFF、CDC-NCM、單觀看者、無 HUD） | （已確認）PC 可看，約 0.55 秒 |
| r81 | 改 USB host MAC locally-administered bit | 已刷，Pad 5 仍無乙太網路；原理上無效（Pad 4.14 kernel 無 cdc_ncm host 介面） |
| r82 / r85 | 重插後乙太網路不回來：server 釋放死連線／USB watchdog 軟重綁 | （候選）未確認 |
| r83 | `/stream.ts` TS/AAC 直播音頻 | 功能已隨後續使用，但 r83 本身原文多處寫候選未確認；觀眾音頻要從手機/平板喇叭出 |
| r84 / r86 | iPhone 眼鏡 serve 網頁播放 `http://192.168.3.1:8080/`；r86 修時間軸/靜音補齊/開聲跳 live edge | r84 實測約 10 秒凍結、延遲大；**r86（候選）未確認** |
| r87 | radio pool 壓力下複製 live-sink 幀（錄影時直播卡） | （候選）未確認 |
| r88 | 新增 864p60 選單模式（1536x864@60，與 864p120 同 feature bit、僅 fpvOS 天空端、原廠不提供） | probe 已實機證明天空端接受（59.2 fps、已還原 120）；**選單切換/流暢度/重開保存（候選）未確認** |
| r89 | PC 螢幕串流到眼鏡（見 1.1） | （候選）未實機確認，最新版 |

### 1.3 待實機確認清單（候選，不得當已完成）

- 眼鏡韌體：r77 編號檔名；no-beep/no-boot 一鍵探測（須在開機前啟動）；r80+ HUD 10Hz 節流對卡頓效果；LEAD 戶外測試；r82/r85 重插 USB 後乙太網路免重開眼鏡恢復；r86 iPhone 網頁版；r87 錄影時直播複製幀；r88 864p60 選單模式；r89 PC 螢幕串流；gallery HUD export（r39 起，含匯出取代原檔）；864p 回放；r18d 電壓校準結果（預期約 8.10V，未回報）；r19 auto-power 修復；40MHz 外場/長期行為（bench 已成功，見下）；動態/自動功率行為；r80 是否顯示溫度（`ar9311_temp` r31 已加 modprobe，使用者未明確確認）。
- 天空端/工具：`cx10-air-flash.exe` 在原廠機上（自動判 18.21.10/17/18、已是 fpvOS 或身分不明拒刷）；air-audio deploy v7（v6 修 SSH 截斷誤判、v7 size+md5 視為成功）；web-flashable 音頻天空端韌體（Lite+ only，17/18.img、檔名不可改）；PC HUD 合成工具 v4；r59 guard（且可調延時/關機保護已於 2026-12-16 被使用者刪出範圍，保留上游 Record on Arm 原樣：disarm 後固定 3 秒停、預設 OFF）。
- 手機直播：Android v11 候選（render 上限 18ms、1ms 餵幀切片、temporal layer 卸載、溢位立即重連），fallback 為 v8；v9 聲音正常但首幀後丟幀、v10 約 2 秒後漸卡重連，皆已退步勿再推。iPhone 走眼鏡網頁版（使用者不要付費開發者帳號/開發者模式/7 天重簽），Android 留 app（Pad 5 kernel 無 cdc_ncm，只能 app 自己講 CDC-NCM）。
- Rebase 剩餘缺口：radio_fw 顯示偵測（寫死 Open8030 可能誤報 stock）、persist 診斷狀態、export CPU fallback。

### 1.4 已知未解 / 已排除 / 已擱置

- （未解）自製版（own-build）顏色花屏根因：lou.fwu 顏色完全正常證明硬體/面板無事；bisect 證 DTB 無辜，差異在 kernel 或 rootfs。已排除：DTB、straps、kernel VO 值、GE2D、modeset delay、lou runtime/persist 設定、ADC/MMC builtin、panel→wave5 delay、GM8827C init 到 i2c4 0x39、PDWN/bridge@39/fork S45、GPIO41、pinned runtime。未測：i2c4 RESET pulse、GM8827C detect。此為背景研究（乾淨可重現上游 build），不擋日常使用；lou.fwu 與其 fork 不一致（fork 按鍵/radio 較弱、缺 GM8827C I2C init），信.fwu binary 不信 fork。
- （未解）GM8827C I2C bus/address 與 PDWN pin（GPIO20 vs GPIO68；i2c4 0x39 不是 GM8827C，0x3e 是 LCD bias）；需 D1/D2 儀器量測或合法登入憑證。原廠 Linux 只有 root 且使用者無密碼，shell 探測卡住；**不得繞過/爆破 root 或 U-Boot 密碼**。
- （未解）非 60fps 卡頓：60fps 模式最順；90/100/144→60 judder 是物理問題，LEAD 只對齊相位；診斷證鏈路/解碼乾淨、是相位問題非掉幀；HUD 重繪主嫌，節流效果未確認，若無效下一步查 overlay scanout。上游 `next` `2685b58` 移除 in-order（與 `cx10_pacing` 相反，值得 A/B）。
- （未解）偶爾通電無 beep 不開機（2026-12-16 回報，未調查）；選單 radio firmware 項目仍不可用，長按 REC 3 秒是可用切換法，勿宣稱選單路徑可用。
- （限制）解析度模式由天空端定義：720p60/100、864p120/144、1080p60/100，另 r88 候選 864p60；不加假選項。OS02K10 規格到 1080p120，但 720/1080 線上 120 實際約 100，卡在天空端 ISP/encoder；真 1080p120 可行性評估約 25–40%。幀模式（分條/完整幀；上游無跳幀解碼）2026-12-17 使用者決定「那先不要」，低延遲方向＝864p60＋LEAD，勿自行重啟。
- （限制）頻道/功率：不是快速跳頻，AUTO 搬到安靜 ≥6dB 的頻道、AUTO HOP 由天空端韌體決定、FIXED 不跳；AUTO 只從眼鏡時區決定的國家清單選（無時區＝無 AUTO）；台灣無免執照 FPV 頻段（業餘 5650–5850 MHz），飛行用合法頻道。20MHz 上限約 25–26 Mbps；40MHz bench 成功（34.51 Mbps、MCS10），條件：雙端 Open8030、Max Bandwidth=40（非 AUTO）、Max Bitrate 手動 25–40（AUTO 上限 20），完整 40 Mbps 未必可達，外場未驗。Lite+ 單天線，2TX_STBC diversity 對該鏈路無幫助；AR8030 原生 2 天線/2 接收鏈，勿刷 ant_num=4。
- （擱置）頭追不重要、已刪出 CX10 範圍（MPU6509 不做、GPIO65 衝突不再是 blocker）；SCREEN 直錄已放棄（固定 FPV 全解析度錄影、HUD 於相簿匯出時加、取代原檔）；多選 HUD export、可調錄影延時/關機保護已刪範圍，勿復活。

## 2. 版本編號體系：own-build vs lou-base/Rebase

- **兩條 r 編號重疊，絕不可混**（build-history 開頭明文）：own-build 線（2026-12-12，自製 kernel/rootfs，顏色花屏）與 lou-base/Rebase 線（lou-base r1 起，日常版）。同一個「r24/r25」在兩條線是完全不同的東西，引用必註明哪條線。
- own-build 線（2026-12-11～12）：r13 kernel partition-parser 修正後跑起完整 fpvOS（root 在 userapp1）；r14 顯示首次點亮（logo/Ready 銳利、幾何正確、黃紫色階化）；r19 修 radio（補 GPIO35 vqmmc 節點、`/dev/arlink0` 就緒）；r18–r31 逐項排除花屏嫌疑（見 1.4）。此線未成為日常版，根因研究中。
- lou A/B 與 bisect（2026-12-12）：lou.fwu 本機顏色正常＋連線；bisect2b（我們 kernel＋lou dtb＋我們 rootfs）花屏、bisect4（lou kernel+rootfs＋我們 DTB）正常但上下顛倒（GPIO105 UPDN strap 無人驅動）；bisect1/1b 因身分/模組格式不符黑屏進 USB recovery，**不能用來判顏色**。
- lou-base 線（r1 起）：r1 畫面正常但按鍵全死（lou adc-keys 是死掉的 SoC-ADC 路徑）→ r4 S62 panel 修復按鍵可用 → r9 長按 REC 3 秒切 stock/Open8030 確認 → r10–r15 解鎖自動錄影原型/中文選單/回放放寬 → r16b 錄影保護（r16 黑畫面是 kestrel segfault）→ r21/r22 pacing → r24 zig/clang 重編 runtime 害圖傳連不上、r25 aarch64-gcc 重編恢復 → r30–r36 SCREEN 直錄攻防後放棄 → r37–r39 相簿 HUD export → r44 診斷證殭屍 peer → r46 連線約 10 秒 → r51 開機約 18 秒 → r56 PCF8563 時鐘 → r58 雙模式音頻 → r60–r62 配對保存失敗（SD 未掛載/tmpfs/未掛 `/persist` 靜默失敗）→ r64 上游單一副本模型解決 → r65b 40MHz bw_auto → r66 Stats 子集 → **r67 確認 fallback**。
- Rebase 線（r68 起，編號延續 lou-base 線不歸零）：基底換上游 runtime `73a812c`，CX10 功能逐項接回（按鍵 r68c、中文 r69–r75、電壓/調時 r70、pacing r72、校準 r73、音頻 r76、編號 r77、LEAD r78、USB 直播 r80 起、864p60 r88、PC 螢幕 r89）。判讀時分清：日常版是 Rebase 線近版候選，PR 基底是上游 `next` 從 r77 內容 rebase（r78 LEAD 有留、r79 節流與 r80 USB 直播不在 PR 內，PR 版英文、無 pacing/中文/USB 直播），兩者不是同一包。
- 天空端版本另計：原廠 18.21.10/17/18；Lite+ 原廠 18.21.18 不能直接降版，要用版本 byte 改過的映像（只改 byte 10→18、`Ascent_H_Sky_18_21_18.img`、檔名不可改、官方 Flasher 本地檔＋Lite+ profile）；各天空端要對應映像才刷 fpvOS。README 另記：Lite+ 18.21.17 刷基底 18.21.10 的 fpvOS 被降級檢查拒（status -6），改 ASW header 版本 byte＋檔名對應版本可刷，18 版同法已驗證。

## 3. 工具清單表（一鍵工具：用途／版本／確認狀態）

> 原則（記憶）：PC 工具一鍵 exe、免 YES/y 確認、所有相依打包單檔（勿首次執行下載像當機）、有 UI 時開真 UI、自動判變體、刷機自動錄 UART boot log 並存檔附關鍵行摘要（無 UART 只警告不擋刷）、安全靠 preflight/不寫入失敗模式/單一 log/救援路徑。中文版自用、英文版（-en，標 English）給 GitHub 他人。

| 工具 | 用途 | 版本/形式 | 確認狀態 |
|---|---|---|---|
| `cx10-install-lou-base-r58.exe`（+`-en`） | 眼鏡安裝 lou-base r58（拆機接內部 USB） | r58 中英 exe＋.fwu 公開於 repo `releases/lou-base-r58/`（lou 同意公開） | （已確認）可從原廠直刷 r58、不需逐版；快速開始仍指向此版（README 未更新到近版安裝包，引用時註明） |
| 各版 lou-base/Rebase 安裝 exe（r64–r89） | 刷對應版眼鏡韌體、自動錄 boot log | 逐版一鍵 exe | 依該版狀態：r64/r67 已確認；r68 勿重跑（超分區）；近版多為候選（見 1.2） |
| `cx10-radio-switch.exe` | PC 切換 stock/Open8030 radio firmware | 中英 | （已確認）可用（選單項不可用時的正式法之一；眼鏡端長按 REC 3 秒亦可） |
| `cx10-air-flash.exe` | 天空端刷 fpvOS，自動判原廠 18.21.10/17/18、已 fpvOS/身分不明拒刷 | 中英一鍵 | （候選）未在原廠機實機確認 |
| air-audio deploy | Lite+ 部署 Open8030 音頻（cmd58 切網路、board 檢查、備份、試跑後原子替換、重開驗證） | v3 中英公開版；後續 v6 修 SSH 截斷誤判、v7 size+md5 判成功 | v3（已確認）聲音正確；**v7（候選）**，已部署機免重跑 |
| air-audio rollback | 還原原版 kestrel-air（以裝置 size/md5 判讀防 SSH 截斷誤判） | v2 中英 | 曾實際 rollback 救回 hard-float 事故（已確認） |
| air-audio probe / capture | phase0 唯讀探音頻模組；phase1 AI ioctl 錄 PCM/WAV 驗麥克風 | probe v4、capture 中文 | （已確認）（RMS 242、peak 7758） |
| `cx10-air-audio-webflash.zip` | 網頁/官方 Flasher 本地檔刷音頻天空端韌體（17/18.img、檔名不改、Lite+ only） | zip | （候選）未確認 |
| `cx10-record-diag` | 錄影儲存層一鍵診斷 | 中英（r27 附） | 實機用過：儲存正常、REC 未送到錄影邏輯 |
| `cx10-record-force` | 強制觸發錄影診斷 | 中英（r29 附） | 實機 log 判讀用過（定位 SCREEN encoder 未註冊） |
| `cx10-120fps-diag.exe` | 120fps 卡頓診斷（抓 pacing late/鏈路計數） | v2（v1 遞迴 grep SD 錄影卡死；v2 有界 find/tail、每 SSH 指令 12 秒硬逾時）；原始碼 `tools/cx10-120fps-diag-pc-src` 中英、exe 未附 | （已確認）實機 log 證鏈路/解碼乾淨、相位問題 |
| no-beep probe | 偶爾無 beep 不開機唯讀探測（**須開機前啟動**） | 原始碼 `tools/cx10-nobeep-probe-pc-src` 中英、exe 未附 | （候選）未實機確認 |
| 864p60 probe | 零改韌體驗天空端是否接受 1536x864@60（改 `receiver.conf` fps、45 秒觀察、必還原） | v3；原始碼 `tools/cx10-864p60-probe-pc-src` 中英、exe 未附；**v1 不可正式跑（只可 -dry-run）、v2 誤拒未寫入** | v3（已確認）59.2 fps 接受、三項還原檢查全過；/tmp 備份弱點仍在 |
| `cx10-864p60-repair.exe` | 修 probe 中斷斷電殘留 864@60 害影像模式空白（只改精確殘留、備份放 /persist 旁 md5 門控、kestrel 停不下不覆寫） | 原始碼 `tools/cx10-864p60-repair-pc-src` 中英、exe 未附 | 曾實際修復並重跑 probe 成功；README 段落仍寫未實機確認，引用時分清「修復成功過」與「文件標示」 |
| USB 直播一鍵開啟 | 自動檢查 `192.168.3.1:8080` 並用 ffplay/VLC 開正確串流（免手打、給幀率＋低延遲參數） | v2 給幀率修 20 秒延遲；`cx10-usb-stream-v3.exe` auto fps＋低延遲；v4 改開 `/stream.ts` 並修 ffplay `-hwaccel` 缺值；原始碼 `tools/cx10-usb-stream-pc-src` 中英、exe 未附 | v3（已確認）順、約 0.55 秒；v4 隨 r83 音頻、狀態同 r83 |
| USB 直播唯讀診斷 | 查 PC 介面/TCP/串流 NAL 與眼鏡 netstat/設定/log（瀏覽器播不了裸 Annex-B H.265 是預期） | 原始碼 `tools/cx10-usb-stream-diag-pc-src` 中英、exe 未附 | （候選）未實機確認 |
| Android 直播 app | Pad 5 等無 cdc_ncm 裝置：app 走 USB host API 自己講 CDC-NCM＋TS/AAC 解碼 | v8 可用；v9/v10 退步；**v11 候選**；另有唯讀枚舉診斷 APK（判 `ENUM_OK_NCM_NO_NET_IFACE`） | v8（已確認）fallback（偶爾卡）；v11（候選） |
| iPhone 直播 | 眼鏡 serve 網頁 `http://192.168.3.1:8080/`（Safari 17.1+ ManagedMediaSource＋fMP4，免 sideload/開發者模式） | r84 網頁版、r86 修延遲/開聲凍結；舊 iOS app 1.0.1–1.0.3 已非主路 | r84 實測凍結延遲大；**r86（候選）** |
| PC HUD 合成工具 | PC 端燒 HUD（UI、相依全打包單檔、版面 1:1 鏡像眼鏡、Betaflight OSD 預設關＋勾選才燒整格） | v4 | （候選）未確認；使用者計畫移植進 fpvOS companion app（v1.2.2 已發、含 Gallery HUD compose） |
| PC 螢幕串流工具 | 擷取 PC 桌面編 H.265 推到眼鏡 r89 | 原始碼 `tools/cx10-pc-screen-pc-src` 中英、exe 未附、內嵌 ffmpeg | （候選）隨 r89 未確認 |
| fetch/log 抓取工具 | 抓 `/run/cx10-boot.log` 等診斷 log 回 PC 判讀 | 隨各版更新 | 多次實機使用（已確認）；須防 SSH 截斷（見鐵則） |
| 40MHz bench（一鍵寫 gear 5） | 雙端 Open8030 經工具寫入 40MHz gear、無畫面自動退 | runtime `/tmp/bw.req`、SSH | （已確認）bench 34.51 Mbps；非外場驗證 |

## 4. 上游 PR 狀態（2026-12-16 送出與拆分；勿未經指示回覆/修改 PR）

> 背景：使用者 Discord 貼 CX10 狀態，gee_h（fpvOS 作者）邀請送 PR。PR 對作者用英文，中文只給使用者確認。每日 PR watch 只回報、不自行回覆。

| PR | 內容 | 狀態 |
|---|---|---|
| gehee/kestrel-gnd#43 | gnd401 前板按鍵 | （已 merged）2026-12-16 併入 `next` |
| gehee/kestrel-gnd#44 | font-bake icon 範圍 E000–E002 | （已 merged）2026-12-16 併入 `next` |
| gehee/kestrel-gnd#45 | runtime 大 PR（145 files：中文 i18n、vo-aacenc vendoring、pacing、編號等） | （已拆分關閉）gee_h 要求拆小 PR、rebase `next`、build＋ctest 綠、英文 strings、註解無內部 rNN；#45 在新 `next` 建不過（pacing 用已移除 API、audio test 用已移除 `dvr::ExportSource`、8 tests 失敗）；拆完留言 superseded 關閉（read-back 確認） |
| gehee/kestrel-gnd#51 | DVR audio fmt3（22 files；Buildroot vo-aacenc find_library、無庫時 video-only stub、刪 fmt2、只在錄音開時掃音頻、只在可錄裝置顯示列） | （open 待 gee_h）host build 綠、ctest 40/41（`stream_player` 失敗在乾淨 `next` 也有）；fpvOS AR9311 defconfig 需 `BR2_PACKAGE_VO_AACENC=y` 才有出貨音頻（已在 #63 補）；**未上實機**。gee_h 最想併這支 |
| gehee/kestrel-gnd#49 | BSP board fact：`bsp::ascent_board()` 唯一讀 compatible，宣告 Gnd401 | （open 待 gee_h）host build 綠；未上實機 |
| gehee/kestrel-gnd#50 | Refresh Sync 無 EDID 面板（固定 `cx10-f401` screen ID＋no-trim BSP fact、pacing 已拿掉），stacked on #49 | （open 待 gee_h）LEAD 在 60Hz 面板＋120fps 真正保持**不在** #50 內，是 follow-up；未上實機 |
| gehee/fpvOS#63 | experimental board target（誠實寫自製版花屏）＋後補電壓 DT（`&soc_temp` vin-channel=1、vin-ratio-permille=15216 近似值、`&adc` IIO 停用防雙重 SAR 取樣） | （open、尚不可 merge）gee_h 四 blocker：backend compatible 錯（gnd485 vs f401）、無 return-to-stock、stock check 要求 cmdline mtdparts（CX10 stock bootargs 未實證）、target 建不起來（上游無 Open8030 `ascent-f401.c`、按鍵未落地）；另要共用 ascent backend 取代約 1,300 行複製、刪死碼 0050 GM8827C、VO 暫存器 dump（`0x08810000`）查花屏。使用者「能修的先修」後已推：backend/staged dtb 改 f401＋host test 防回歸、restore 宣告 [3,2]＋before 檔、刪 0050、backlight 預設 0、S45 找不到 gpio base 就失敗不 fallback 0、0049 改 dev_dbg、defconfig 加 VO_AACENC。仍未驗：host test 重跑、restore round trip、stock live cmdline、Open8030 profile/pin bump（target 仍不能完整 build）、共用 backend、VO dump。電壓 DT 有黑屏史，啟用須實機測 |
| gehee/kestrel-air#8 | Lite+ 音頻（fmt3 G.726LE、cmd43 預設 OFF、softfp 註明；`make test` 533 checks PASS） | （open、無回覆未 merged）音頻鏈未閉合（眼鏡 #51＋天空端 #8 都未併）；上游尚無 merged 錄影音頻 |
| gehee/fpvOS#55（lou） | lou 的 defconfig-only PR（原題 goggles L defconfig） | （open）gee_h 2026-12-16 請 lou 改題「Walksnail Ascent HD Goggles」再 rebase/merge；**as-is 只是 defconfig、建不出完整 target**，勿描述成只等 merge；命名須與 #63 協調；**勿未經指示改 lou 的 PR** |
| kestrel-gnd issues #46/#47/#48 | 中文 i18n（英文 key string table＋語言設定、CJK atlas 不依賴建置機字型路徑、advance 用 CJK 字型）／編號檔名（`next` 時鐘未設時已編號，還需要嗎）／時鐘設定（通用 SYSTEM > Clock，勿在 UI thread 設系統時鐘跑 hwclock） | （open）gee_h 未回覆 |
| 已放棄/擱置（gee_h 意見） | legacy HUD decoder（只服務 Rebase 前錄影）、回放尺寸放寬（要就另開 PR＋改 tests）、CX10 pacing（先在新 `next` 建得起來＋戶外 A/B 對 newest-first） | 不進目前 PR；pacing 待戶外 A/B |

## 5. 鐵則教訓（違反必出事，逐條附事故）

1. **SSH 截斷是常態**：CX10 USB 上 SSH 輸出反覆截斷。工具必須驗完整性、截斷查詢自動重讀、狀態改變步驟以裝置實際狀態判讀（size/md5/回讀），不可只看回傳字串。事故：air-audio deploy v6 修 trial-help 截斷誤判；rollback 以 size/md5 判讀；舊 exe 混淆、身分/型號變體誤判亦同類——install/restore 必須接受兩種 identity/model 變體（bisect1b 型號變 Goggles L 曾擋還原）。
2. **天空端 binary 必須 softfp**：裝置 loader 是 `/lib/ld-musl-arm.so.1`，編譯 `-mcpu=cortex-a7 -mfpu=neon-vfpv4 -mfloat-abi=softfp`。hard-float（`ld-musl-armhf`）版 exec 不起來、天空端連不上（deploy v1/v2 實測），rollback 才救回。部署前先 `/tmp` 試跑 `--help` 再原子替換，並驗 ABI。
3. **zig/clang 重編 runtime 禁用**：lou-base r24 runtime 以 zig/clang 重編導致圖傳無法連線，r25 以 aarch64-gcc 正規重編恢復。runtime 只用正規 aarch64 gcc。
4. **字形子集每加字必查**：中文 UI 用 CJK 子集＋hardcoded strings；每個新 UI 字串都要對子集掃描，缺字顯示 `?`（r38 只掃 4 個翻譯檔漏新字串；r74 掃出 29 缺字、子集 558→587、烘焙 686 glyph）。全形標點不可當 icon：font baking 曾把 U+FF08–FF1F 當 icon 顯示 ○○，r75 icon 精確範圍 U+E000–E002、全字掃描（692 字）才乾淨。掃描時勿把全形標點誤判 icon。
5. **control ID 與專有名詞不翻譯**：翻譯 control ID 曾弄壞影像模式可用性。選單/說明可中文化，control ID、proper noun 保持英文（r69 起 161 處翻譯即守此則）。
6. **HUD metric ID ≤ 20**：r17 turtle 指標用 ID 21 直接弄垮主 HUD，turtle 已取消。新增 HUD 指標先查 ID 上限。HUD 顯示實際鏈路模式與即時功率，不可顯示選定上限（寫死 OPEN8030 字串曾誤報 stock 模式）。
7. **trim=0、勿開 FOLLOW**：CX10 無 EDID，校準用固定 `cx10-f401` profile，但絕不設 `kFollowOk`（trim loss-of-lock）、跳過 FOLLOW 步；`cx10_pacing` trim 保持 0、2:1 in-order held queue 只在 sync OFF 時、讓位 LEAD/AUTO。r22 證 trim-disable 破壞 pacing（120→60 repeat/drop 卡頓）；上游 #50 亦以 no-pixel-clock-trim BSP fact 表達。
8. **備份驗證後才寫、還原驗 checksum**：改裝置設定的工具必須先確認備份成功才寫入，還原以設定 checksum/md5 驗證而非只看回報值，並備斷電/中斷救援路徑。事故：864p60 probe v1 備份未確認＋還原只看 fps 有 false-success 風險（Dot 指出，v1 不可正式跑）；probe 中斷斷電把 864@60 留在 `receiver.conf`、/tmp 備份消失、影像模式空白，靠 repair 工具救回（備份改放 /persist 旁、md5 門控）。v3 標準：備份三方 md5 一致才改、還原要 conf md5＋1536x864@120 回讀＋重開後 864p120 log 三項全過；ack 不等於接受，要看天空端回報模式/幀率。
9. **partition 上限先算**：fpvos 分區可用上限 21,757,952 bytes；r68.fwu 22,265,591 超限、寫入前被拒（幸未寫 NAND）。打包/安裝器要加 size-cap 檢查（r68b 起），超限不刷、勿重跑超限包。`/persist` 同理：S42 嚴格核對 MTD 名稱/大小（23,068,672）、UBI header、volume `fpv_data`、rw UBIFS，**絕不 format**。
10. **判讀等候 10–20 秒**：背光亮起後等 10–20 秒再判畫面（own-build r15/r16「無畫面」可能判太早）；刷機指南快速開始亦寫此步。連線/開機計時同理分清冷開機與只重開飛機。
11. **不靜默失敗**：功能失敗要上畫面＋進 log。事故：r62 `/persist` 未掛載鏡像寫進 ramdisk 靜默消失；r28 前板 ADC 只 open 一次、延遲註冊整段按鍵全死（改每秒 retry）；SCREEN 等首幀無逾時靜默失敗（改 5 秒逾時報錯退 FPV）；S62 重啟 kestrel 占住前板 flock 害按鍵全死（S62 不再重啟）；flock `/dev/i2c-1` 被 kestrel 長期持有害 PCF8563 寫入永遠 busy（r56 移除 flock、kernel i2c 序列化、回讀驗證）。
12. **先查原軟體/上游怎麼做，不重造輪子**：修功能前先查原廠內建選項（電壓偏移校正原軟體已有）、上游 fpvOS 現行做法與使用者實際硬體（2026-12-13 使用者指正）。自創配對鏡像靜默失敗兩輪，上游單一副本模型一輪解決。修完錯誤要告訴使用者原因＋對應解法。
13. **刷機安全邊界**：不 force-flash lou 原版 modified flasher（return-to-stock 已壞）；不經原廠 updater 試刷非原廠映像（RSA-2048 簽章＋刪重建所有 NAND 分區、無 rollback）；stock bank 與 GPT 不動、寫入前 preflight；天空端映像檔名不可改（降版 byte 法靠檔名對應版本）；眼鏡刷機走內部 USB＋一鍵安裝 exe，不是 SD 卡（VTX update plug 剪空 pin 才能插 CX10 是接線說明，不改刷機路徑）。
14. **候選就標候選**：未實機確認的 build/工具一律標候選並寫失敗能排除什麼、異常退哪版（如退 r67），不宣稱找到根因；已確認與候選不混寫（本文件即依此）。交付時檔案＋編號步驟＋URL＋待測清單同捆，陷阱先講（錄音預設 OFF、USB 直播預設 OFF、probe 須開機前啟動、串流 URL 與可用播放器），保持單一現行待測清單、勿再推已被取代版（如 r79、Android v9/v10）。
15. **圖傳設定眼鏡全域**：功率/解析度刷新/頻道是眼鏡全域、連上哪台天空端自動套用，不逐台設（2026-12-13 使用者指示）；動態功率待機停 25mW、解鎖 AUTO 到選定上限後依約 22dB SNR 目標下調（radio firmware 內）。

---
# CX10 版本記錄片段 Part 1：own-build r13–r31 ＋ lou-base r1–r38

> 範圍：`~/workspace/fpvOS-ascent-goggles/UPDATE-2026-12-12-r13..r31.md`（own-build，自製 build）、
> `UPDATE-*-lou-base-r1..r38`（含 r3-key-diag-v2、r16b、r18-calib、r18-hud、r18b/c/d-hud）、
> `UPDATE-2026-12-13-black-screen-r13-recovery.md`、`UPDATE-2026-12-13-record-force-log.md`、
> `UPDATE-2026-12-13-restore-stock.md`。逐檔讀原文彙整，非僅靠摘要。
>
> **判讀約定**：多數 UPDATE 檔是「交付當下」的紀錄，實機結果常寫在**下一版的判讀前提**裡；
> 本彙整把該結果回填到對應版本並註明來源。原文只有驗證清單、無回報者，一律標「未確認」，
> 不以 host 測試（go vet/test、board-401 tests、打包 hash 驗證）冒充實機確認。
> 狀態詞彙：**已確認**（實機證實）／**候選**（已交付未實機確認）／**淘汰**（實機失敗或被取代）／
> **勿重跑**（已知有害或無意義，重跑只會重現失敗）。

> **版號撞名警告（務必區分）**：
> - own-build r13–r31（2026-12-12，自製 kernel/rootfs）與 lou-base r13–r31（2026-12-13，lou kernel/rootfs 基底）是兩條完全不同的線。
> - lou-base 內另有兩個「r18b」：r18-calib 檔內的 r18b（S62 強化修黑畫面，**失敗**）與 r18b-hud（HUD 箭頭/電壓校準）。下文分別標「r18b（calib 線）」與「r18b-hud」。
> - r16 文件自稱「目前版」，但後續 r16b 文件證實 r16 實機 segfault 黑畫面；以 r16b 的實機紀錄為準。

---

## A. own-build r13–r31（2026-12-12）

背景：自製 fpvOS build 首次刷入 CX10（F401/AR9311）。r13 解決「刷不進去」，r14 解決「黑畫面」，
r15 起進入長達十餘版的「顏色花屏（黃/紫色階化）」單一變因 bisect，最終未在 own-build 線解出，
改採 lou 版為基底（見 B 線 r1）。radio 在 r19 通、按鍵路徑後來證實另有 alias 問題（lou r3 附帶發現）。

### own r13（2026-12-12）partition parser 根因 + SSH 一鍵安裝
- **目的/改了什麼**：defconfig 加 ascent-vrx linux-patches/0009（bank-aware partition parser）+ F401 layout header hook；backend whole-flash fallback（唯一 MTD、幾何嚴檢）；新工具 `cx10-install.exe`（SSH 上傳→preflight→verify→輸入 YES→install→詢問 reboot）。
- **原因**：diag log 證實 GPT 有效（active userapp0、fpvOS 應寫 userapp1 @0x26a0000），先前 GPT 歸因錯誤；recovery kernel 無分割裝置（僅 mtd0），backend 開不到 `boot-protected` 誤報 GPT 拒絕。defconfig 漏了 0009、external.mk hook 只對 VRX。
- **實機結果**：交付當下「首次寫入未實機驗證」；r14 前提證實已刷入並開機（Kestrel/SSH 正常、DRM connected/enabled 1920x1080，但黑畫面無背光）。
- **狀態**：已確認（安裝路徑通）；顯示未通（r14 處理）。
- **注意/回退**：失敗保持供電、保留 log、不要重跑 install；`cx10-flasher.exe` 內嵌 r13 .fwu，r14 起不要用它刷新版。

### own r14（2026-12-12）黑畫面根因修正（S45 未呼叫 + gpio-hog + backlight driver 缺失）
- **目的/改了什麼**：DTS 移除 sequenced pins（17/19/107/109/20）gpio-hog（只留 straps 105/106/108、USB 9/10）；inittab 在 S46 後、S60 前呼叫 `S45ascent-f401-panel`；`CONFIG_BACKLIGHT_CLASS_DEVICE=y`+`CONFIG_BACKLIGHT_PWM=y`，背光預設亮度 0→10，S45 寫 max brightness（class 缺席 fallback PWM sysfs ch5）；加真 i2c-tools；S45 重寫逐步 log 到 `/tmp/cx10-panel.log`，PDWN 預設 GPIO20（`cx10_pdwn=68` 實驗路徑），釋放後 rebind gm8827c 重跑 ID gate；diag 工具加 panel log 段與空輸出重試。
- **原因**：四疊加缺陷——inittab 從未呼叫 S45（LCD 電源序列一次沒跑）；gpio-hog 讓 S45 sysfs export EBUSY；backlight driver 未編入、DTS 預設亮度 0； i2c-tools 未明確打包。GM8827C `2-0039 ID 0x0000` 未解（D1）。
- **實機結果**：r15 前提：install 成功；S45 有被呼叫但 `/sys/class/gpio/export` 不存在（見 r15）；照片顯示 logo/Ready 清晰、幾何正確、顏色嚴重錯誤（黃/紫色階化），背光已亮。
- **狀態**：背光修復已確認；面板序列仍未真執行（r15）；顏色花屏成為主線問題。
- **注意/回退**：r14 的 `cx10-flasher.exe` 未更新（仍 r13），勿用。
- **r14.1（13:57 實機回報）**：舊 install exe 被 `/persist` 掛載檢查誤擋、未寫入。修：工具偵測預期掛載時先 quiesce（停 S60、卸 /opt/kestrel、停 S46 sync+umount+UBI 分離、停 S45ar9311-sd）；未知持久掛載仍拒絕。
- **r14.2（14:20）**：從運行中 r13 更新時 overlay root 被誤擋。改走 fpvOS 既有更新路徑：偵測 running 環境→YES→`update-helper clean`→reboot 進 recovery RAM→自動重連→再一次 YES 寫入；最多兩輪。
- **r14.3**：`/proc/mounts` SSH 輸出截斷誤擋；改 sentinel+root 行驗完整性，唯讀重讀最多 5 次。
- **r14.4**：SSH 截斷全面韌性——關鍵唯讀查詢 sentinel+exit code 驗證、截斷自動重讀；quiesce 逐步以裝置狀態驗證（不依賴輸出文字）；install/clean 結果寫裝置端結果檔，串流截斷查檔確認，**寫入絕不重跑**。此韌性設計成為後續所有 PC 工具的基準。

### own r15（2026-12-12）GPIO sysfs 啟用，S45 序列真執行
- **目的/改了什麼**：`CONFIG_GPIO_SYSFS=y`；S45 在 PDWN 拉高+rebind 後把 gm8827c dmesg 行寫入 panel log。不改 CSC/DPI_CTRL/LVDS（無證據不盲改）。
- **原因**：r14 boot log 證實 kernel 未啟 GPIO_SYSFS，GPIO109/107/17/19/20 export 全 FAIL，序列與 PDWN 從未執行；r14 面板能亮是浮接/上拉+ bias 預設 0x14+strap 預設鎖 BT.1120。根因排序首位：GM8827C 未 init（PDWN 未拉高、ID 0x0000、15 筆原廠表未送），BT.1120 YCbCr 被按 RGB 解讀的型態。
- **實機結果**：r16 前提：install 成功，S45 GPIO 全 OK（序列真執行），但 bias 0x3e 讀寫全 ERR；使用者：有背光、無畫面。gm8827c ID 仍 0x0000。
- **狀態**：淘汰（無畫面）；GPIO_SYSFS 本身為必要修正，保留。
- **注意**：r15/r16「無畫面」後來使用者自承可能等待不足誤判（r22 前提）；判讀畫面須等背光亮後 10–20 秒。

### own r16（2026-12-12）bias 時序修正——原廠順序，bias 先設
- **目的/改了什麼**：S45 `configure_bias` 移到拉低 rails 之前（原廠 run.sh 順序），i2cget/i2cset 加 `-f`；bias 失敗時 rails 上電後自動重試+readback；log 印 GPIO68 狀態（僅證據）。
- **原因**：原廠先設 bias（IC 由浮接 rails 供電）才拉低 RST/STBYB/VS/VCC；r15 先拉 rails=0 再設 bias，IC 無電故 ERR，面板無 ±6V。
- **實機結果**：r17 前提：bias 0x14 readback OK、序列 OK、背光 OK、PDWN GPIO20 0→1、ID 仍 0x0000；使用者：有背光、無畫面（等待不足疑慮同 r15）。
- **狀態**：淘汰（當時判無畫面）；bias 先設的順序知識保留，但 r21 後改採 fork 形狀（bias 在 VS_EN 後）。
- **注意**：建置方式為 rootfs cpio 替換 S45 重包（VM 重啟工具鏈遺失），kernel/dtb 不變。

### own r17（2026-12-12）GPIO68 PDWN 實驗 + PDWN 不拉低
- **目的/改了什麼**：PDWN 預設改 GPIO68（clean script 的 GM8827C_PDWN），序列後直接設 1、永不拉低；GPIO20 完全不驅動（浮接，同 r14 有畫面狀態）；可切回 GPIO20。
- **原因**：逐項對照原廠 run.sh 唯一差異是 PDWN——原廠從不拉低 GPIO20，r15/r16 先拉低約 1 秒。使用者已確認 GPIO68 實驗。
- **實機結果**：r18 前提：畫面回來，logo/Ready 清晰、幾何正確、黃/紫色階化（同 r14）；bias/rails/背光 OK；**GPIO68 設 1 但 readback=0**（非一般輸出腳或被占用，PDWN 假設未證實）；ID 仍 0x0000。
- **狀態**：畫面恢復已確認、花屏未解；GPIO68=PDWN 假設不成立/未證實，後續棄用。
- **注意**：背光/面板電源/VO 輸出/同步/解析度/時序至此已證實，故障收斂到色彩格式或橋接器 init。

### own r18（2026-12-12）實驗：強制送 GM8827C init 表到 i2c4/0x39
- **目的/改了什麼**：S45 在 PDWN 釋放+reprobe 後讀 0x39 ID；非 0x4401 時強制送完整原廠序列（前置 2 筆+15 筆表+final `00 08`，源自 stock libmpp_service.so 反組譯），逐筆 readback log，不因 mismatch 中止；`/persist/fpvos/no-force-bridge-init` 可關。單一變因，不改 VO。
- **原因**：ID gate 擋下 init 表；0x39 是 i2c4 上唯一未解釋應答者（0x3e bias 已證實），D1 未定。風險評估：暫存器寫入一般不入 NAND、重開機還原，無法完全排除非揮發觸發。
- **實機結果**：r19 前提：17/17 write ACK、**readback 全 0**（match 4/17 皆預期 0）、ID 仍 0x0000、仍花屏。判讀：0x39 非 GM8827C 或讀取協定不符，bridge init 路徑排除。fork 作者 CX10 顯示正常且不做 GM8827C I2C init，與此一致。
- **狀態**：淘汰/勿重跑（force-init 後續預設關閉、改 opt-in）。
- **注意**：D1（GM8827C I2C bus/位址）與 D2（PDWN 腳位）至此仍未證實；0x39 不是橋接器。

### own r19（2026-12-12）PDWN 改回 GPIO20 直接釋放 + radio vqmmc GPIO35
- **目的/改了什麼**：S45 PDWN 預設改回 GPIO20 直接釋放、永不拉低，GPIO68 不驅動；force-init 預設關。DTS 加 GPIO35 radio_vqmmc regulator（3.3V always-on）+ mmc0 vqmmc-supply。
- **原因**：fork/原廠驅 GPIO20 直接設 1；r17/r18 驅 GPIO68 從未真正釋放、GPIO20 浮接，花屏最嫌疑為 PDWN 未釋放使 bridge 誤解 BT.1120。Radio 依原廠 DTB regulator-vqmmc-sdmmc0 與 VRX/fork 證據鏈。
- **實機結果**：r20 前提：序列/bias/背光全 OK、PDWN GPIO20=1 readback=1、**Radio `/dev/arlink0` ready（圖傳通了）**；使用者：顯示一樣花屏。PDWN 乾淨釋放不是色彩根因（假設排除）。
- **狀態**：radio vqmmc 已確認（里程碑，勿動）；顯示假設淘汰。
- **注意**：VO kernel patch 與 fork 全同（DPI_CTRL=0x00110211、DVP=0x002c0181、BT.709 CSC、dither），VO 色彩暫存器當時排除——但 r25 證實 lou 實際 .fwu 值不同於其 fork branch，此「全同」只對 fork branch 成立。

### own r20（2026-12-12）移除 bridge@39 節點
- **目的/改了什麼**：DTS 移除 `bridge@39`，gm8827c driver 不再 probe i2c4/0x39；S45 移除 unbind/bind reprobe。單一顯示變因，其餘不變。
- **原因**：fork vs 我們剩餘差異表判讀，bridge@39 為首要剩餘差異（fork/原廠 DTB 皆無此節點）。
- **實機結果**：r21 前提：序列全 OK、無 bridge@39 probe、radio ready；使用者：還是花屏。bridge@39 probe 干擾假設排除。
- **狀態**：淘汰（假設）；移除節點本身保留（0x39 非 bridge，無理由 probe）。

### own r21（2026-12-12）S45 改 fork 形狀
- **目的/改了什麼**：S45 逐行等效 fork `S45goggles-l-panel`：全部拉低（含 PDWN）→VCC→VS→**bias（VS_EN 後）**→RST→STBYB→背光→PDWN=1（低約 0.6s、無初始 sleep）；保留 log/readback。
- **原因**：fork 作者顯示正常；與 r15/r16 無畫面版差異在 bias 位置/初始 sleep/PDWN 低時長。
- **實機結果**：r22 前提：fork 形狀全 OK、radio ready，使用者等候後仍花屏。S45 形狀排除。
- **狀態**：淘汰（假設）；fork 形狀後續保留為基準形狀。

### own r22（2026-12-12）GPIO41 always-on regulator A/B
- **目的/改了什麼**：DTS 加 fork 式兩級電源 radio_power（GPIO41 always-on）→radio_vmmc（GPIO12），mmc0 vmmc-supply 改指之。單一變因。
- **原因**：三路深挖（DTS/pinmux、kernel config/patches、kestrel overlay）後，唯一實體 pin 差異是 fork 開機早期拉高 GPIO41（原廠 CX10 證據為零，fork 抄 VRX）；假設該 net 為 bridge/panel strap/enable，面板上電取樣。
- **實機結果**：r23 前提：仍黃/紫花屏，radio 維持 ready。DTS 層排除。
- **狀態**：淘汰（假設）；GPIO41 後續版本保留未移除（陰性即移除的原計畫未執行，r25 起仍在）。

### own r23（2026-12-12）官方 pinned runtime 對照版
- **目的/改了什麼**：只換 kestrel runtime 為官方 release 2026.11.beta1 VRX .fwu 抽出的 pinned runtime（無本地修改）；kernel/dtb/S45/radio 不變。代價：暫失 gnd401 按鍵（官方 runtime 無此 namespace），僅供判讀。
- **原因**：軟體設定層全排除後，runtime binary（dev 自編+本地 panel 修改 vs 官方建置）是剩餘候選；使用者選擇先做此對照，邏輯分析儀延後。
- **實機結果**：r24 前提：仍花屏，runtime 排除。
- **狀態**：淘汰（假設）；勿作日常版（無按鍵）。

### own r24（2026-12-12）strap 翻轉實驗版（JEIDA/VESA 嫌疑）
- **目的/改了什麼**：DTS 移除 105/106/108 gpio-hog；S45 依 persist 旗標驅 straps（預設原廠 0/0/1）；runtime 用回 dev 版（按鍵恢復）；新工具 `cx10-strap.exe` 逐隻翻轉+reboot。
- **原因**：幾何正確、顏色太陽化符合 LVDS JEIDA/VESA mapping MSB 錯位；mapping 由 bridge strap/暫存器決定，UPDN/SHLR/ROM 功能未驗證。
- **實機結果**：r25 前提：我們 r24 仍黃/紫花屏；lou 全版 .fwu 在使用者 CX10 顯示完全正常、圖傳可連；bisect2b（我們 kernel+lou dtb+我們 rootfs）仍花，**DTB 排除**，差異在 kernel 或 rootfs。三隻 strap 逐隻翻轉的個別結果原文未記錄。
- **狀態**：淘汰（strap 非 mapping 決定者，或至少未解）；strap 改 S45 旗標驅動的副作用：bisect4/lou-base r1 前畫面上下顛倒（無人驅 strap），lou-base r1 以 DTB hog 修復。

### own r25（2026-12-12）採納 lou kernel VO 輸出設定
- **目的/改了什麼**：僅 kernel patch 0049 F401 分支整組採 lou 實際 .fwu 值：Output CSC 停用（VO+0x1f20 寫 0）、DVP_OUT_CTRL `0x002c0181→0x0000a189`、DPI_CTRL `0x00110211→0x00110200`、MIPI TX PLL 改 lou 序列（含 0x04/0x2c8 未知語意暫存器、尾段 0xd/0xf+udelay）。其餘全不變。
- **原因**：kernel binary diff（ar_vo_pipe_enable profile 6）找到輸出格式差異；**lou 實際 .fwu 值不同於其 fork branch**（fork 值即 r14–r24 用的那組）——信 .fwu binary 不信 fork 的教訓來源。
- **實機結果**：r26 前提：仍黃/紫花屏（照片幾何正確、logo 銳利）；install 成功、radio ready、S45 全 OK。kernel VO 設定組排除（或非充分條件）。VO readback 行只在 dmesg，boot log 無法確認 latch（binary 反組譯已確認新值入 kernel）。
- **狀態**：淘汰（假設）；lou VO 值後續保留。

### own r26（2026-12-12）停用 GE2D 載入（rootfs 候選①）
- **目的/改了什麼**：`ar9311-media-start` 移除 `modprobe ar9311_ge2d`（.ko 仍打包、只不載入），單一變因。
- **原因**：我們獨有載入 GE2D、lou 版無；GE2D probe 碰共享 DC syscon。
- **實機結果**：r27 前提：仍花屏，boot log 有 `GE2D load skipped`、S45 全 OK、radio ready。GE2D 排除。
- **狀態**：淘汰（假設）。注意與 lou-base 線區別：lou-base r19 後來把 GE2D ko 補進 rootfs 且顏色正常，GE2D 載入本身不致花屏。

### own r27（2026-12-12）panel→modeset 延遲 3 秒（rootfs 候選②）
- **目的/改了什麼**：inittab 在 media-start 後、S60 前加 sleep 3。
- **原因**：lou rcS 順序 panel 到 modeset 間隔數秒，我們幾乎立即。
- **實機結果**：r28 前提：仍花屏。時機排除。
- **狀態**：淘汰（假設）。

### own r28（2026-12-12）lou runtime 換測（rootfs 候選③）
- **目的/改了什麼**：runtime 換 lou 客製版（含 goggles-l panel 路徑）；保留 r25 VO、r26 GE2D 停用、r27 延遲。代價：按鍵 namespace 可能失效，僅判讀色彩。
- **實機結果**：r29 前提已排除清單含「lou runtime（r28）」，即仍花屏。runtime 排除（與 r23 官方 runtime 對照一致）。
- **狀態**：淘汰（假設）。

### own r29（2026-12-12）ADC builtin（kernel 候選①）
- **目的/改了什麼**：`CONFIG_IIO=y`+`CONFIG_ARTOSYN_ADC=y`；runtime 恢復 dev 版。只測 probe 副作用，不加 vin consumer（電池 divider 未知）。
- **原因**：bisect4（lou kernel+lou rootfs+我們 dtb）顏色正常（上下顛倒為 strap 無人驅），DTB 無辜、persist 殘留排除；lou kernel ADC builtin probe 寫 0xa108000 bank，我們從未碰。
- **實機結果**：r30 前提：仍花屏，ADC probe 副作用排除。
- **狀態**：淘汰（假設）；ADC builtin 後續保留。

### own r30（2026-12-12）MMC builtin（kernel 候選②）
- **目的/改了什麼**：MMC/MMC_BLOCK/MMC_DW/MMC_DW_PLTFM/PWRSEQ_EMMC/PWRSEQ_SIMPLE 全 builtin；保留 ADC builtin 等。
- **原因**：lou kernel MMC builtin 早期 probe（SDIO radio+SD host 時序），我們原為模組晚載。
- **實機結果**：r31 前提：仍花屏（boot log S45 全 OK、bias 0x14、radio ready、decoder ready）。MMC 排除。
- **狀態**：淘汰（假設）；MMC builtin 後續保留。

### own r31（2026-12-12）panel→wave5 延遲 3 秒（init 候選①）
- **目的/改了什麼**：r27 的 3s 延遲由 media-start 後移到 media-start 前（panel→sleep 3→wave5→S60，與 lou 順序對齊）。kernel/DTB/radio 不變。
- **原因**：IKCONFIG 全組比對後 kernel config 層無新候選；rootfs init diff 發現 r27 延遲在 wave5 之後，wave5 probe 相對 panel/PDWN 的時機從未單獨延後。後續候選列：kestrel-native 背光寫入②、移除 ar9311_temp early modprobe③、S46 移到 panel 後④、radio firmware⑤。
- **實機結果**：**本範圍原文未記錄**（下一份文件已是 lou-base r1，使用者提議改以 lou 版迭代）。own-build 線至此擱置，顏色花屏根因未解（差異在 kernel 或 rootfs，DTB 已排除）。
- **狀態**：候選/未確認，實務上被 lou-base 路線取代；own-build 清潔可重現 build 的根因追查屬背景研究。
- **注意/回退**：無畫面/變差用 `cx10-install-lou.exe` 刷回 lou 版（r25 起的標準回退）。


---

## B. lou-base r1–r38（2026-12-12 晚 ～ 2026-12-13）

基底組成（r1 起不變的骨架）：lou kernel.img + lou rootfs（後續逐版改腳本/runtime）+
我們 board-401 DTB（lou identity shim + strap hog + adc-keys + radio vqmmc GPIO35）。
使用者提議以 lou 版做更迭，lou-base 成為正式/日常線。授權註記：fpvOS/lou fork 皆 GPLv3，
kernel/rootfs 為 lou binary 原封不動，正式散布前應向 lou 索取對應原始碼/commit。

### lou-base r1（2026-12-12）改以 lou 版為基底的正式版
- **目的/改了什麼**：bisect4 基底補齊——DTB 加回 strap hog（105=0/106=0/108=1，與 lou DTB 相同，修上下顛倒）；DTB 補回 lou adc-keys（8 鍵 threshold/code 相同）；radio vqmmc 保留。runtime 先保持 lou 版（dev runtime 列 r2 候選，單一基底最小變因）。
- **原因**：bisect4 顏色正常但上下顛倒（strap 無人驅動）、我們 DTB 無 adc-keys 使 lou 按鍵路徑斷裂。
- **實機結果**：r2 前提：**畫面正常、方向正確、radio arlink0 ready、圖傳可連，按鍵無反應**。
- **狀態**：顯示/radio 已確認；按鍵未通（r2 處理）。
- **注意/回退**：異常刷 `cx10-install-lou.exe` 回 lou 全版。

### lou-base r2（2026-12-12）dev runtime 前板按鍵
- **目的/改了什麼**：lou rootfs 內 runtime.squashfs 換 dev runtime（含 gnd401 namespace：compatible `caddx,ascent-f401`、/dev/i2c-1、0x54、8-entry 電壓表），runtime.sha256 同步；其餘不變，單一變因。
- **原因**：lou 按鍵路徑 adc-keys（SoC ADC ch0 梯）經原廠 `ar_ldy_gnd` 反組譯證實是死碼，活路徑是前板 ADC（I2C-1 slave 0x54、reg 0 讀 2 bytes BE）；lou 版按鍵在 CX10 本來就沒通，不是 r1 弄壞，修 adc-keys 無意義。
- **實機結果**：r3 前提：按鍵仍無反應；boot log `WARN /dev/i2c-4 not present`。
- **狀態**：淘汰（單換 runtime 不夠）；dev runtime 本身保留為後續基底。
- **注意**：顏色風險低（own r28 換 runtime 顏色不變）。

### lou-base r3（2026-12-12）DTB i2c aliases 修按鍵
- **目的/改了什麼**：DTB 加 `i2c1="/soc/i2c@1202000"`、`i2c4="/soc/i2c@1208000"`（同 lou），其餘不動；kernel/rootfs 取 r2 payload byte-identical。
- **原因**：我們 DTB aliases 只有 serial0，無 alias 時 kernel 動態編號，`/dev/i2c-1` 實際是 1206000 而非按鍵 bus 1202000，gnd401 讀錯 bus；lou panel script 找的 `/dev/i2c-4` 不存在。**附帶發現：自製 build DTB 同樣缺 alias**，回頭修 own-build 必須一併加（與花屏是兩回事）。
- **實機結果**：r3-key-diag-v2/r4 前提：畫面正常、按鍵仍無反應；boot log S45 仍 `WARN /dev/i2c-4 not present`，但開機後節點存在。
- **狀態**：alias 修正必要但不充分；按鍵問題轉時序（r4）。
- **注意**：此版 install exe 與「去 YES/y 流程」並行修改，hash 會再變。

### lou-base r3 按鍵診斷 v2（2026-12-12，工具，非韌體版）
- **目的/改了什麼**：`cx10-key-diag.exe` 唯讀 SSH 單一 log：runtime 來源/hash、kestrel 程序/fd、current.log 全文、dmesg、aliases/i2c 節點、0x54 採樣、本地判讀分類。
- **靜態分析定論**：S60 無條件 mount runtime.squashfs、不驗 runtime.sha256、無 SD override；r2/r3 rootfs 內確為 dev runtime；`kestrel-native` 的 PANEL_BOARD/ADC_MODE 未 export、dev runtime 不讀 env，無影響；panel open 只做一次、失敗不重試，成敗印 `panel: ADC=ready|unavailable`（v1 diag grep 抓不到此行是盲點）；時序嫌疑：init 早期 /dev/i2c-1 尚未出現。
- **實機結果**：r4 前提引用 diag log：runtime 為 dev 版、gnd401 有分派，但 `panel: ADC=unavailable LINK=n/a beeper=ready`；無程序占用 i2c-1；硬體後來讀取正常（按住 OK raw=0x0690、1354mV、key="ok"），供電/reg/讀法/電壓表全對。
- **狀態**：診斷定案（open 時序失敗），r4 修法依據。

### lou-base r4（2026-12-12）S62 等 i2c 節點後重啟 kestrel 修按鍵
- **目的/改了什麼**：rootfs 新增 `S62cx10-panel-fix`：背景等 /dev/i2c-1 與 /dev/i2c-4 出現（上限 60s）、補寫 LCD bias 0x14、若 log 有 ADC=unavailable 則重啟 S60 一次。kernel/DTB 與 r3 相同，單一變因。
- **原因**：rcS 期間 i2c devtmpfs 節點尚不存在（deferred probe 晚註冊），panel 在 S60 只 open 一次失敗不重試，整段 session 按鍵死亡；S45 bias 寫入同樣錯過（畫面仍正常，bias 預設值）。
- **實機結果**：原文未直接回報按鍵逐鍵結果；後續 r6/r8/r9 的選單/REC 操作前提顯示按鍵路徑可用。S62 重啟 kestrel 的繞法後來被證實有競態風險，r29 移除重啟、改 panel 自行重試（見 r28/r29）。
- **狀態**：已確認可用（後續操作前提）；S62 重啟機制後淘汰。
- **注意**：install exe 自此無確認流程、單一 log（含自動 boot log）。

### lou-base r5（2026-12-12）強制 Open8030 radio + 設定遷移
- **目的/改了什麼**：`/etc/default/ar9311-radio` 改 open8030.img/open8030.json；新增 S59 設定遷移（stored camera cfg 1920x1080@60→1536x864@120、air power 25→150）。kernel/DTB 與 r4 相同。
- **原因**：選單顯示 Open8030 但 dmesg 實載 `bb_demo_gnd_3v3.img`——lou rootfs 寫死 stock firmware 且無機制把選單設定寫回；天空端 Open8030+眼鏡 bb_demo 混搭=連上、handshake 完成、無影像。
- **實機結果**：r6 前提：使用者要求選單可切換（暗示 Open8030 影像已通、但配原廠天空端可能連不上）。
- **狀態**：Open8030 強制已確認方向；缺切換（r6）。
- **注意**：改後原廠天空端可能無法連線，要配原廠需刷回 r4/lou 全版（r6 前）。

### lou-base r6（2026-12-12）radio firmware 可切換（選單）
- **目的/改了什麼**：新增 `S43cx10-radio-fw`（S44 前）：先跑 S45/S46 掛 SD state，讀 receiver.conf `ar8030_firmware`（0 stock/1 Open8030），無鍵退 persist 旗標，再無則 open8030，寫 `/etc/default/ar9311-radio` 供 S44 載入。備用 PC 工具 `cx10-radio-switch.exe`。
- **原因**：選單值存 receiver.conf，但 native SDIO `restart_with()` 空路徑、S44 只讀 /etc/default，選單切了沒生效。
- **實機結果**：r7 前提：**PC 工具切 STOCK 成功**（boot log `cx10-radio-fw: stock`）但原廠天空端連不上；Open8030 有影像。選單路徑後證實按了沒反應（r8）。
- **狀態**：PC 切換已確認；選單切換未通（r8/r9）；stock 連不上另有原因（r7）。
- **注意**：選單切換重開機生效；無 SD 時 receiver.conf 在 tmpfs、選單值重開機即失，靠 persist 旗標。

### lou-base r7（2026-12-12）stored 設定跟隨 radio 切換
- **目的/改了什麼**：S59 改雙向依實載 firmware 判斷：open8030→1536x864@120/150mW；stock→1920x1080@60/25mW。kernel/DTB 與 r6 相同。
- **原因**：r5 的 S59 每次開機無條件改成 fpvOS 值，切 STOCK 後原廠天空端收到不支援的 camera cfg（r4 已知可連值 1080p60/25mW）。
- **實機結果**：原文未直接回報 stock 影像恢復；r8 問題轉為選單切換沒反應。若仍連不上需重新配對（peer 記錄可能被 fpvOS 天空端覆寫）。
- **狀態**：候選（host mock 雙向測試通過）；設定組同步機制後續保留。

### lou-base r8（2026-12-13）選單切換 radio 自動生效
- **目的/改了什麼**：新增 `S63cx10-radio-watch` 背景監看 receiver.conf，值與實載不同且穩定 3 秒→寫旗標、sync、自動 reboot，S43+S59 開機套用。
- **原因**：選單操作是 OK→上下鍵改值→OK 套用（左右鍵切 tab）；native SDIO 即時套用不做事、S43 只在開機讀，看起來像沒反應；PC log 證實選單先前未寫入該鍵。
- **實機結果**：r9 前提：**選單項在 native SDIO 板被禁用**（使用者確認按 OK 無選項列表），watch 永遠等不到寫入。
- **狀態**：淘汰（選單路徑不可用）；S63 保留但無作用。選單 radio 項至今不可用，勿宣稱可用。

### lou-base r9（2026-12-13）長按 REC 3 秒切換 radio
- **目的/改了什麼**：新增 `S64cx10-radio-key` 輪詢前板 ADC（REC=400mV），長按 REC 3 秒→寫 receiver.conf+ persist 旗標→sync→reboot，S43+S59 套用。kernel/DTB 與 r8 相同。
- **原因**：r8 選單路徑被禁用，改按鍵組合。
- **實機結果**：r13 前提（切 stock 後選單仍顯示 OPEN8030）證實切換本身有效；長按 REC 成為標準切換方式。
- **狀態**：已確認。
- **注意**：長按 REC 同時觸發錄影開關，已知副作用。

### lou-base r10（2026-12-13）解鎖自動錄影原型
- **目的/改了什麼**：新增 `S65cx10-auto-record`：tail current.log 監看 `msp: armed=0/1` 轉換，送 `--send-key record` 開始/停止；首次狀態不觸發、armed=-1 忽略；persist 開關可停用/上鎖不停。
- **原因**：kestrel 無 arm 自動錄影，但 MSP telemetry 有 armed 狀態、control socket 按鍵表含 record。
- **實機結果**：未確認；且 r29 後證實 `--send-key record` 在 Live/Menu 場景是死鍵（落空靜默），此原型路徑實際上送不到錄影邏輯。r11 起改原生觸發、S65 退役為 no-op。
- **狀態**：淘汰（原型被原生實作取代，且 send-key 路徑本身不通）。

### lou-base r11（2026-12-13）DVR 選單 Auto Record 開關
- **目的/改了什麼**：改 runtime 原始碼重編：DVR 選單新增 Auto Record 列（存 `dvr_auto_record` 預設 ON）；`frame_timers()` armed 0→1 觸發 toggle、1→0 只停 auto 自己開始的；S65 退役 no-op。install exe 未交付（與 r12 中文化合併後一併出）。
- **原因**：選單是 C++ 編譯期定義，非設定檔驅動。
- **實機結果**：r13 查證：r11 patch 改的是 legacy OSD（hud/osd_*），ascent binary 實際不編入該路徑，**r11/r12 的 Auto Record 列與觸發在實機上不存在**。
- **狀態**：淘汰（改錯路徑）；教訓：改選單前先確認 ascent 實際編入的 lvgl 路徑。

### lou-base r12（2026-12-13）選單中文化
- **目的/改了什麼**：以 r11 為基底只換 zh runtime：選單繁體中文約 280 處字串（HUD 數字/單位/長篇說明保留英文）；Noto Sans CJK TC 子集 287 字烘入 40px canopy atlas，glyph 上限 256→1024，含 CJK 文字改 canopy atlas 縮放繪製。
- **實機結果**：中文選單後續版本持續使用（r13 起前提）；版面不溢出為 host 估算、當時未實機驗證。Auto Record 部分同 r11 不存在於實機。
- **狀態**：中文化已確認方向；字型子集缺字問題在 r16b/r38 再現（新增字串必須查 subset）。

### lou-base r13（2026-12-13）中文化 + DVR 解鎖自動錄影 + 韌體顯示同步
- **目的/改了什麼**：在 lvgl/ascent 路徑實作「解鎖自動錄影」列+backend control `dvr_auto_record`+armed 觸發（需未錄影/有即時影像/儲存就緒）；韌體顯示改讀 S43 寫入的實載 firmware（原硬編碼 `radio_fw=1`，切 stock 仍顯示 OPEN8030）。只換 runtime。
- **實機結果**：black-screen 文件稱 r13 為「使用者曾回報正常（中文選單、自動錄影，僅 DVR 回放待修）」；r16b 前提亦「r13 正常」。成為已知正常回復版（獨立 r13 exe 保留）。
- **狀態**：已確認（已知正常版）。
- **注意/回退**：後續多版異常時刷 r13 exe 回復判讀。

### lou-base r14（2026-12-13）DVR 回放支援所有錄影格式
- **目的/改了什麼**：`stream_player.cpp` 原要求 track 恰好 1920x1080，改接受任意 ≤1920x1080 尺寸（864p120/1080p60/720p），只保留安全上限。基底 r13 只換 runtime。
- **原因**：Open8030 錄的 1536x864@120 回放按 OK 無反應（預覽正常、立刻退回瀏覽）。
- **實機結果**：原文未直接回報回放結果；r16b 前提「r15 正常」（含 r14 基底）。回放全格式後續保留。
- **狀態**：候選→後續基底採用，未見失敗回報。

### lou-base r15（2026-12-13）修天空端影像設定顯示「不可用」
- **目的/改了什麼**：model.cpp tab 0 的 control ID 恢復英文、顯示名稱維持中文；重編 zh runtime，基底 r14。
- **原因**：中文化把 control ID 一併譯成中文，但 backend.controls 以英文 ID 為 key，查不到落入 unavailable；EV/3D DNR 未被翻譯所以正常。與 capability/camera cfg/sensor 無關。**教訓：永不翻譯 control ID/專有名詞。**
- **實機結果**：r16b 前提「r15 正常」。
- **狀態**：已確認。

### lou-base r16（2026-12-13）錄影延時 + 未連接禁錄/斷訊續錄
- **目的/改了什麼**：DVR「錄影延時」0/5/10/15/30/60 秒（上鎖倒數才停、倒數中再解鎖不斷檔，只影響 auto 錄影）；未連接且未解鎖禁錄（提示 `No video link: recording blocked`，固定行為無開關）；錄影中斷訊不停止、連續 60 秒無影像才收尾；查證 fMP4+每秒 fsync+dvr-recover 的斷電保護既有機制。另說明 864p120 HUD 顯示「864 60」為面板幀率、正常。
- **實機結果**：r16b 前提：**r16 kestrel segfault 黑畫面**（r13/r15 正常）。r16 文件頭「目前版」註記與實機結果矛盾，以 r16b 為準。
- **狀態**：淘汰（該 binary 黑畫面，勿刷）；功能本身由 r16b 乾淨重編保留。
- **注意**：精確 fault 指令未取得（無 core dump），r16b 判讀為該顆 binary 本身（build/layout 特定）問題，非 DVR 邏輯/字型必然結果——此點誠實保留未證實。

### lou-base r16b（2026-12-13）r16 黑畫面 / r17 HUD 消失修復版
- **目的/改了什麼**：基底 r15 乾淨重編 zh runtime，保留 r16 功能（延時/禁錄/斷訊續錄/fMP4），不含 r17 HUD 改動；移除 turtle 遙測管線（r16 build 前已落地）回 r15 layout；字型 subset 補「繼續斷等」（394 glyph）；`dvr_record_delay` 非法值視為 0。
- **原因/查證**：四版 runtime 完整性皆正常（非檔案損壞），kernel/DTB 相同只有 runtime 不同。**r17 HUD 消失根因已定位**：新增 `HudMetricId::Turtle=21`，但 protocol encode/decode 拒絕 id>20，每幀丟例外、HUD 消失、錄影正常。r16 segfault：r17 含全部 r16 程式碼+同一字型卻能跑，故判 binary 特定問題。
- **實機結果**：r18-hud 文件稱「基底 r16b（實機正常）」。
- **狀態**：已確認（回復基底）；r16b exe 保留為回復版。
- **注意/回退**：若 r16b 仍黑，刷 r13 已知正常版並回傳 log（將排除 binary 特定假設、指向 persist/SD 殘留）。

### lou-base r17（2026-12-13）【已取消】HUD 反烏龜 + GPS 時速/高度計
- **目的/改了什麼**：以 r16 為基底：反烏龜模式顯示 `TURT`/`TURTLE`+metrics，GPS 時速（右側 primary）+左側 `ALT` 高度；不顯示座標/衛星/home。
- **實機結果**：HUD 主畫面消失但錄影有（根因見 r16b：metric id 21 超 protocol 上限）。**2026-12-13 使用者取消 HUD 改動**，目前版回到 r16 行為（後由 r16b 承接），r17.fwu 保留作紀錄、不再交付。
- **狀態**：淘汰/勿刷。
- **注意**：GPS 時速/高度後來在 r18-hud 以不新增 metric id 的方式重新實作；反烏龜字樣使用者更正不要（r18-hud 改方向箭頭，r18c 又取消箭頭）。

### lou-base r18-calib（2026-12-13）HUD RX SUPPLY 分壓比校準版（含 r18b-calib 線修復，失敗）
- **目的/改了什麼**：基底 r16，DTB `temperature@a108000` 加 `artosyn,vin-channel=<1>`+`vin-ratio-permille=<1000>`，啟用 hwmon in0_input 顯示 RX SUPPLY（校準版顯示 pin mV、偏低正常）；`cx10-vin-calib.exe` 唯讀取樣算 ratio。CX10 分壓比未知、不可抄 VRX/P1，必須實測。
- **實機結果**：**黑畫面**（02:41）。r18b（calib 線）強化 S62（等節點 60→120s、bias 晚設或 ADC unavailable 都重啟 kestrel）後**仍黑畫面**（10:55，install 成功、boot log 無 panel-fix 行但正常版亦無此行、不能據此判 S62 未執行）。兩次黑畫面共同變因只剩 DTB vin 屬性啟用 `ar9311_temp` vin 路徑（反組譯：probe 寫 ADC 暫存器 0xa108000 bank；是否干擾 i2c4 probe 或 HUD 路徑未證實）。
- **狀態**：淘汰/勿重跑 DTB vin 方案；處置為換回 r16 exe 回復畫面，改方案 B（userspace /dev/mem 讀 ADC，不改 DTB，見 r18-hud）。診斷工具 `cx10-vin-diag.exe` 備查。
- **注意**：此 r18b 與 r18b-hud 無關；單點校準假設分壓線性過零點。

### 黑畫面判讀：刷 r13 已知正常版（2026-12-13，專題檔）
- **背景**：r18 校準版黑畫面後，r18b（calib 線）、刷回 r16 皆黑；diag 證實面板硬體正常（i2c-4 存在、bias 0x14、背光有），黑畫面是 kestrel-gnd segfault crash loop（signal 11 累積至 8）；設定重置/還原備份、還原 receiver.conf+stock radio 皆未解，排除 radio 與 receiver.conf。
- **處置**：交付獨立 r13 exe（內嵌 r13.fwu 與原始紀錄相符）覆寫 kernel/DTB/rootfs 判讀：r13 正常→r16 rootfs/binary 損壞或與殘留狀態不相容；r13 仍 crash→指向 SD/persist 殘留或硬體，下一步清 SD 設定/拔 SD 開機。
- **實機結果**：本檔為交付判讀計畫；後續 r16b 文件以「r13 正常、r15 正常」為前提，r16b 修復成立。
- **狀態**：判讀路徑已確認有效；r13 exe 為標準回復工具。

### lou-base r18-hud（2026-12-13）HUD 新增（反烏龜箭頭/GPS/ARMED/RX SUPPLY 方案 B）
- **目的/改了什麼**：基底 r16b 只重編 zh runtime，**未改 DTB**。反烏龜方向八方向 ASCII 箭頭（不顯示 TURTLE 字樣，使用者更正）；GPS 時速+`ALT` 高度；左側常駐 `ARMED`/`DISARMED`（計時附加顯示）；RX SUPPLY 改 userspace `/dev/mem` 同原廠序列讀 SAR ADC ch1（pin mV=887+(code-ref)*1.98），ratio 讀 persist/SD 設定檔、預設 1000（校準前顯示 pin 電壓偏低正常），每分鐘 log `cx10-vin:` 供校準。**未新增任何 HudMetricId**（全部 ≤UiCadence 20，不重蹈 r17）。
- **實機結果**：r18b-hud 前提：實際供電 8.19V、r18 顯示 0.5V（pin 電壓，符合預期）；箭頭在 detail 列尾端無括號不易找。
- **狀態**：已確認可跑（HUD 未消失）；電壓待校準、箭頭位置待改。
- **注意**：userspace ADC 序列是否干擾顯示當時未證實，本版即小步驗證；異常刷 r16b。

### lou-base r18b-hud（2026-12-13）箭頭位置 + 電壓粗校 + 未連也顯示電壓
- **目的/改了什麼**：箭頭只在反烏龜啟用且遙測新鮮時顯示於 detail 列開頭 `[ ^]`；ratio 預設改 16380 permille（8190/500×1000）、顯示兩位小數（pin 解析度 0.1V，ratio ±10% 不確定）；未連天空端左 panel 有本地電壓時強制可見。
- **實機結果**：r18c 前提：r18b 顯示 9.00V、電表 8.116V（偏高，需精校）。
- **狀態**：已確認顯示路徑；ratio 待精校。

### lou-base r18c-hud（2026-12-13）取消反烏龜箭頭 + 電壓精校
- **目的/改了什麼**：依使用者指示移除 `[ 箭頭]` 顯示（遙測管線保留）；ratio 預設 16380×8.116/9.00=**14771** permille。
- **實機結果**：r18d 前提：r18c 顯示 7.84~7.89V（中值 7.865V）、實測 8.102V（偏低）。
- **狀態**：已確認；ratio 再校。
- **注意**：裝置若有 ratio 覆蓋檔，預設值不生效，需刪或改新值。

### lou-base r18d-hud（2026-12-13）電壓再精校
- **目的/改了什麼**：ratio 14771×8.102/7.865≈**15216** permille；其餘同 r18c（GPS 時速/高度、ARMED/DISARMED、未連顯示電壓、無反烏龜標示）。
- **實機結果**：原文驗證預期「不連天空端左下約 8.10V」；r19 以 r18d 為基底，未見電壓異常回報。精確對表結果本範圍未直接記錄。
- **狀態**：候選（後續基底採用）；電壓偏移另有原有內建選項（r19 查證，未重造）。


### lou-base r19（2026-12-13）GE2D ko 進 rootfs + HUD 匯出全解析度 + SCREEN 錄影後端 + 多項查證
- **目的/改了什麼**：基底 r18d。①GE2D ko 放進 rootfs（lou media-start 本來就 modprobe、只缺 ko；depmod 重生、insmod fallback）——匯出/SCREEN 前提，顏色風險明講必須實機驗證。②HUD 匯出白名單改通用（偶數尺寸 320x240～1920x1080），新增烘焙 1536x864 profile，無精確 profile 以最近 profile 渲染+GE2D 裁切/補邊；1536 profile 省略 idle-scenes（rootfs 上限）。③DVR 來源 FPV/SCREEN 可切換（持久化、預設 FPV、錄影中不可切）+SCREEN 後端（PreviewSink 攔截解碼幀+LVGL damage overlay+GE2D compose+Wave5 encoder，60fps cap，8Mbps，不寫 telemetry；GE2D/encoder 不可用直接報錯不偷改 FPV）。④播放長按快進加速 5→15→30s、seek 落最後 keyframe。⑤電壓偏移查證原有內建可用、未改。⑥FPS 計數改 `VID/UI/MAX` 分清瓶頸；解碼執行緒 RT 12；90/100/144→60 judder 屬比例物理限制。⑦自動待機 bug 修：選擇持久化+handshake 後重推（原只送一次、重連 silently 失效）；功率 AUTO 路徑查證無誤。
- **實機結果**：r20 前提：**1 顏色正常（GE2D 載入不致花屏）；2 HUD 匯出仍不能用；3 SCREEN 可切換但錄影無 HUD；4 快進有反應但不會快進**。
- **狀態**：GE2D/顏色已確認；匯出/SCREEN HUD/快進未通（r20 修）。

### lou-base r20（2026-12-13）匯出不被 GE2D 閘門擋 + SCREEN 全幅 overlay + 快進精確 seek
- **目的/改了什麼**：①匯出可用性即時重查、只要求 worker+HEVC encoder，啟動 log 印三者狀態；worker GE2D 失敗改 CPU compose（YUV420+ARGB alpha blend），匯出不再依賴 GE2D。②SCREEN 開始後第一幀取全幅 overlay 快照（原只累積錄影後 damage，靜態 HUD 幾乎全透明）；SCREEN 加 CPU compose fallback。③快進改使用者指定每撥 ±5s（移除長按加速、repeat 忽略）；seek 精確落目標時間（pre-roll 解碼），修 keyframe 稀疏有反應不前進。
- **實機結果**：r21 前提：SCREEN 錄影 HUD 依然沒錄進（靜態 HUD 可能不重繪、全幅快照等不到 presentation change；GE2D compose 在 CX10 產出無 HUD）。匯出結果本範圍未直接回報（後續 r30 才證實 encoder 節點根本不存在，匯出一直被擋）。
- **狀態**：SCREEN HUD 未通；CPU compose 路徑保留。

### lou-base r21（2026-12-13）非 60fps 畫面消失修 + SCREEN 強制快照/CPU compose + 選單調時間 + 編號檔名
- **目的/改了什麼**：①CX10/Goggles L/F401 上 screen lock trim 固定 0、lock 停用。②SCREEN 需要 overlay 時強制快照，直接 CPU compose（GE2D 產出無 HUD）。③SYSTEM 新增「時間 › 小時/分鐘」（原只有時區），`clock_settime`+`hwclock -w`。④錄影檔名編號 `fpvOS_0001.mp4`/`_screen.mp4` 遞增找空號。
- **原因**：CX10 是 BT.1120+GM8827C、無 DSI/LT9611，screen lock 寫 clock_trim_ppb 漂移 VO pixel clock（曾見 -2276ppm），非 60 模式約 10 秒橋接失鎖（連接正常、切回 60 恢復）。
- **實機結果**：r22 前提（使用者回報）：**非60畫面消失已解決、卡頓依舊、錄影失效**。
- **狀態**：失鎖修復已確認；卡頓/錄影未解。編號檔名後證實引入兩個確定性 bug（r26）。

### lou-base r22（2026-12-13）in-order pacing（不寫 trim）+ SCREEN 30fps/降優先級
- **目的/改了什麼**：CX10 啟用 in-order held queue pacing（120 每隔一張均勻呈現），不寫 trim（r21 修復保留）；SCREEN 上限 30fps、透明列跳過、錄影 thread nice 10。FPV 路徑未改。
- **原因**：r21 停 trim 連帶停 in-order pacing，120→60 newest-first 週期性重複/掉幀；r21 CPU compose 全幅 60fps 飽和 A53，encoder/decode 被餓死致錄影失效。
- **實機結果**：r24 前提：r23 錄影依然不可用（FPV/SCREEN）；r22 本身卡頓/錄影結果未直接記錄。
- **狀態**：候選；SCREEN 效能問題延續至 r33–r36 才有 log 定量。

### lou-base r23（2026-12-13）HUD 顯示圖傳模式/即時功率
- **目的/改了什麼**：HUD mode 改用解碼圖到達率 source_fps（選 120 顯示 120，不再顯示面板 60）；功率改用即時 live dBm→mW（原有 Open8030 event 14 路徑，lvgl HUD 原用已選上限），未回報才 fallback。
- **原因**：先查原有功能——即時功率路徑已存在、舊 OSD 已用，只是 lvgl HUD 用錯欄位。
- **實機結果**：r26 前提「功率有變動（待機 25、解鎖 500）」證實即時功率顯示有效；r24 前提：r23 錄影依然不可用、圖傳連線有時很久。
- **狀態**：顯示已確認；錄影未解。r23 exe 後續長期作回復保留版。

### lou-base r24（2026-12-13）錄影阻擋原因分開 + 編號 max+1 + 連線慢/訊號評估
- **目的/改了什麼**：阻擋原因分開顯示（playback busy/storage unavailable/no video link）；編號改 max+1 掃描（含伴隨檔、不重用）；no-sd RAM 目錄永遠 storage_ready=false；SCREEN 同步編號。連線慢只評估未改 radio（handshake 10幀×250ms 送兩次、bind poll 500ms 量化約 5.5s，建議後續 A/B）；訊號品質列原有選項（AUTO 封頂、頻寬 20、MCS 封頂、FIXED 安靜頻道）。
- **實機結果**：r25 前提：**r24 圖傳無法連線**。
- **狀態**：淘汰（該 build 不可連）；錄影修復內容由 r25 正規重編保留。
- **注意**：根因見 r25（zig/musl runtime），非錄影修復本身。

### lou-base r25（2026-12-13）正規交叉編譯器重編 runtime
- **目的/改了什麼**：apt 重裝 aarch64 gcc 13.3，正規 cross-build-zh.sh 重編（runtime 回到 8,331,264 bytes）；刪除 buildroot host/bin 內 zig shim；保留 r24 錄影修復。基底 r23+r24 修復。
- **原因**：r24 建置時 VM 重啟遺失交叉編譯器，改 zig/clang musl 靜態重編（6,557,696 bytes），圖傳/handshake 路徑在該 build 無法連線；kernel/DTB/radio 未改，問題在 runtime binary。**教訓：runtime 必須正規 aarch64 gcc 建置，體積異常即警訊。**
- **實機結果**：r26 前提：已可連線、功率有變動、錄影依然無法用；使用者要求設定以眼鏡為主。
- **狀態**：連線已確認恢復；錄影未解。

### lou-base r26（2026-12-13）錄影編號/SCREEN 預建修 + 設定以眼鏡為主
- **目的/改了什麼**：編號只認 `fpvOS_NNNN[_screen].mp4` 與 sidecar（4–5 位數）；SCREEN 錄影前 O_CREAT|O_EXCL 預建輸出檔。新增眼鏡全域 `airunit_*` 設定，handshake 改讀眼鏡這一份自動套用（首次採用該天空端舊設定一次、能力差異只夾限本次、鏡像寫回 per-peer 相容）。另說明動態功率：待機 25mW 是天空端 park（13dBm）、AUTO 是先頂上限再降（目標 SNR 22dB）。
- **原因**：r21 編號兩個確定性 bug——`sscanf("fpvOS_%d")` 把舊時間戳檔名讀成編號 20261213 超迴圈上限永遠開不了檔（SD 有一支舊錄影就中）；SCREEN writer 開檔不帶 O_CREAT 且沒預建。設定原以天空端 MAC 為 key 存 per-peer。
- **實機結果**：r27 前提：依舊不錄影。眼鏡全域設定結果本範圍未直接回報（機制後續保留）。
- **狀態**：檔案層修復必要但不充分；錄影根因在更上層（r27–r30）。

### lou-base r27（2026-12-13）SD 掛載/recordings 目錄修 + 錄影診斷工具
- **目的/改了什麼**：S45 多分割卡選最大分割掛載（原 `count != 1` 拒絕）；kestrel-gnd-run SD 未掛時重跑 S45、目錄建不了退 `/mnt/sd/recordings`、log 印實際目錄；runtime 每次 REC log 嘗試參數、非同步錯誤跳 notice、0 幀顯示原因、storage_ready 加可寫檢查。新工具 `cx10-record-diag.exe`（自動判讀 SD-NOT-MOUNTED/MULTI-FS/READONLY 等）。
- **原因**：錄影目錄開機時決定，SD 未掛/多分割拒掛→固定 no-sd、storage_ready=false、REC 永遠被擋；錯誤只藏選單 reason、0 幀檔靜默刪除，看起來像沒錄。
- **實機結果**：r28 前提（附 diag log）：依舊不錄影；儲存層已排除（exFAT rw、目錄正確、1MB 寫入成功、0 檔），`cx10_dvr_screen: true`，log 無 `record: toggle`，`panel: ADC=unavailable`。
- **狀態**：儲存修復保留；真因轉按鍵/SCREEN 靜默（r28）。

### lou-base r28（2026-12-13）panel ADC 自行重試 + SCREEN 首幀逾時/退 FPV
- **目的/改了什麼**：panel poll 每秒重試 open ADC（成功 log `panel: ADC recovered`），不靠 S62 重啟；SCREEN 首幀 5 秒逾時拋錯（含 fed/dropped 計數）+notice，啟動失敗自動退 FPV。
- **原因**：①panel 只 open 一次，/dev/i2c-1 延遲註冊時整段 session 按鍵（含 REC）全死、無 log。②SCREEN 無限等第一張 prime_fd 幀，幀不到永遠 requested、無檔案無錯誤。
- **實機結果**：r29 前提：還是不能錄。record-force-log 專題（下）證實其中一次是無影像防誤按正確擋下、非故障。
- **狀態**：ADC 重試保留（正確方向）；錄影未解。

### 錄影強制診斷 log 判讀（2026-12-13 20:49，lou-base r28，專題檔）
- **結論**：該次 log 不是儲存故障也不是實體 REC 故障，而是**當時無影像、被防誤按正確擋下**（uptime 約 20s、video_fps=0、storage_ready=1、free 約 63GB、video_fresh=0、arm=-1、`panel: key=rec` 有到）；工具本身兩個判讀缺陷修成 v2。
- **工具缺陷**：①強制觸發前未等影像，無影像必被擋卻判 `[FORCE-DEAD-KEY]` 誤導；②WRITE-SKIP 摘要原因寫錯（殘留檔 vs 未掛載）。v2：觸發前輪詢等 video_fps>0（約 60s）、逾時判 `[NO-VIDEO]` 不送觸發；DEAD-KEY 僅有影像時才給；寫入測試唯一檔名+殘留安全清理；log 改 v2 檔名。
- **驗證狀態**：host-verified（vet/test 15 項、shell 模擬）；**v2 未實機確認、r29 當時尚未刷**，`[FORCE-OK]` 為預期非已驗證。下一步：刷 r29、天空端有畫面等 10–20 秒再操作。
- **教訓**：無影像時不給錄是正確行為；診斷工具判讀錯誤會把人帶去查錯層。

### lou-base r29（2026-12-13）Record 死鍵修 + S62 不重啟 kestrel + 強制觸發工具
- **目的/改了什麼**：Controller 相簿外收到 Record 直接 apply_receiver("record")（與實體 REC 同路徑）；S62 保留 bias 修正、拿掉 kestrel 重啟；panel 重試每約 10 秒 log 原因（open 失敗 vs flock 被占）。新工具 `cx10-record-force.exe`（先收集證據再 socket 強制觸發約 10 秒，判讀 FORCE-OK/DEAD-KEY/NO-VIDEO/PANEL-SEEN 等）。
- **原因**：①control socket `--send-key record` 與 evdev KEY_RECORD 在 Live/Menu 每分支落空靜默，前面板一死就無任何路徑能錄、SSH 也無法強制判讀（own/lou r10 原型同病）。②S62 重啟若舊 kestrel 沒死乾淨，新實例永遠 flock 不到 i2c-1，整段按鍵全死。
- **實機結果**：r30 前提（record-force-v2 log）：SD/按鍵/圖傳皆正常，強制觸發與實體 REC 都到 `record: toggle ... screen=1`，之後被 encoder 擋下——死鍵修復有效、錄影邏輯終於可判讀。
- **狀態**：死鍵/S62 修復已確認；錄影卡在 encoder（r30）。

### lou-base r30（2026-12-13）DTB 啟用 Wave5 encoder + SCREEN 無 encoder 退 FPV
- **目的/改了什麼**：DTB 只加 `artosyn,enable-encoder;` 一個 property（fdtput，斷言 diff 只有一行）；runtime SCREEN 找不到 encoder 時自動改錄 FPV+notice（原直接拒絕）；auto-record 失敗 log 不再誤印 started。
- **原因（錄影 saga 真根因之一）**：SCREEN 開始前掃 /dev/video0..63 找 HEVC encoder，找不到拒絕；Wave5 encoder 在 wave5.ko 裡但 opt-in，kernel patch 0013 規定 DT video-codec 節點須帶 `artosyn,enable-encoder` 才註冊，VRX 有設、CX10 DTB 從未設，encoder 節點從未出現，SCREEN 與同用此 encoder 的 HUD 匯出永遠被擋。不是硬體缺 encoder、不需 H.264 fallback；FPV stream copy 不受影響本來可錄。
- **實機結果**：r31 前提：解鎖有顯示正在錄影，但相簿只有解鎖那一瞬間；HUD VRX 溫度沒顯示。encoder 啟用有效（session 第一次走到編碼），新問題是只錄瞬間。
- **狀態**：encoder 啟用已確認（里程碑，DTB 此後固定含此 property）；SCREEN 內容未通。

### lou-base r31（2026-12-13）disarm 去抖 + SCREEN 解析度 settling + VRX 溫度模組
- **目的/改了什麼**：disarm 持續 2 秒才算數再套 Record Delay、arm 轉換全 log；SCREEN 建檔前等同解析度維持 400ms（上限 5s）；等幀每 3 秒 log、存檔 log 帶 frames/fed/dropped；`ar9311-media-start` 加 `modprobe ar9311_temp`（不加 vin-channel，供電維持方案 B），runtime log 溫度。
- **原因**：只錄瞬間三條可能路徑（MSP 逾時退 OSD 推測瞬間 disarm、解鎖重協商解析度改變結束檔案、feed 停滯靜默）當時無 log 分不出來；VRX 溫度是漏載模組（DTB 節點與 ko 都在、從沒人載入，HUD 一直 `--C`）。
- **實機結果**：r32 前提：**一樣只錄一瞬間**。去抖/settling 建立在錯誤時間基準上（r32 定案）。
- **狀態**：溫度模組修復保留；瞬間問題未解。

### lou-base r32（2026-12-13）SCREEN 時間基準改 dec_end_ts（pts 誤用定案）
- **目的/改了什麼**：session 時間基準改 `frame->dec_end_ts`（CLOCK_MONOTONIC µs）：settling 400ms、30fps 節流、duration、encoder timestamp 全改用它；0 時防下溢；saved log 加 duration_us。DTB/kernel/去抖/溫度不變。
- **原因（真根因）**：live 解碼幀 `frame->pts` 是天空端圖號計數器（逐幀 +1），被當微秒用：30fps 節流 `>=33333` 要等 33333 幀才放第二幀（60fps 約 9.3 分鐘），只編第一幀=解鎖瞬間；r31 settling 等 400000 永遠到不了燒滿 5 秒。離線匯出餵的是真 µs，writer 本身沒問題、錯在 live 餵入端。
- **實機結果**：r33 前提：SCREEN 變成 **1~2 秒才錄一幀**（瞬間問題解除、效能問題浮現）；使用者問是否錄聲音（答：FPV/SCREEN 都無音軌，原生不錄音、DTB 無音訊路徑，非未啟用）。
- **狀態**：pts 修復已確認有效；SCREEN 效能未通。

### lou-base r33（2026-12-13）SCREEN sparse compose + 每秒診斷 log
- **目的/改了什麼**：overlay 不再進 DRM dumb buffer，變更時從 cached RAM 列非透明 HUD 像素清單，每幀只稀疏混合（`cpu_compose_yuv_hud_sparse`）；加每秒診斷 log（fed/dropped/encoded/compose_ms/encode_ms/dec_delta_us/hud_px）。GE2D 不重啟（r21 產出無 HUD）。
- **原因**：每幀把 overlay 複製進 uncached dumb buffer 再逐像素掃回，每幀數 MB uncached 讀取、跑在 nice 10 thread。dec_end_ts 單位查證無誤。
- **實機結果**：r34 前提：SCREEN 還是卡、**連實時畫面也卡**，切 FPV 完全正常；使用者問是否 A53 不行（答：解碼/編碼/顯示/圖傳皆硬體，FPV 正常即證據，卡在 SCREEN CPU compose 擋住其他 thread）。
- **狀態**：未通；診斷 log 成為後續定量依據。

### lou-base r34（2026-12-13）HUD snapshot 節流 4Hz + mmap 快取
- **目的/改了什麼**：HUD snapshot 複製+hud_pixels 重建節流至多每 250ms（錄影 HUD 4Hz，實時不受影響），x 映射查表免除法；decoder prime_fd mapping 以 (buf_epoch, prime_fd) 快取、session 結束才 munmap；nice 改明確指定錄影 thread（查證 who=0 只影響呼叫 thread、從未降整個 process，此項非修復本身）。
- **原因**：每編碼幀在共用 mutex 內複製整個 1920x1080 overlay（約 8.3MB）+全掃重建，低優先權 thread 持 mutex 做大複製，UI/feed 排隊（優先權反轉），錄影與實時一起卡；每幀 mmap/munmap 的 TLB shootdown IPI 每秒打擾其他核心 30 次。
- **實機結果**：r35 前提（附 log）：一樣卡；log 定量 encoded=2fps、compose 600~870ms（CPU 365~412）、encode 8~12ms 正常、fed 約 100/s、hud_px 衝到約 449k、`video link lost` 反覆。
- **狀態**：未通；瓶頸定量確認在 compose 非 encoder。

### lou-base r35（2026-12-13）cached staging compose + busy 丟幀 + nice 回 0
- **目的/改了什麼**：compose 改 cached RAM staging（HUD 像素建表預算 YUV+alpha、cached 混合、逐列 memcpy 進 dumb buffer，uncached 只剩循序複製）；compose/encode 期間 feed 直接丟幀（busy_dropped）不 pin latest_；錄影 thread nice 回 0；overlay damage 複製節流 4Hz。30fps/原生解析度保留未降規。
- **原因**：44.9 萬 HUD 像素在 uncached 逐點 read-modify-write+每像素色值轉換/除法，compose CPU 約 400ms/幀只剩 2fps；解碼只有 3 張 buffer，顯示 1+錄影 2 佔滿，實時卡、圖傳判 lost；nice 10 把牆鐘拉長一倍。
- **實機結果**：r36 前提（附 log）：一樣卡；encoded=9~12fps、compose 71~96ms（CPU 48~63）、encode 9~11ms 正常、saved 196 幀/19.3s、FPV 完全正常。
- **狀態**：改善但未通（2→約 10fps）。

### lou-base r36（2026-12-13）解碼 buffer move 釋放 + 半解析度 15fps + duty cycle
- **目的/改了什麼**：wait_frame 改 move 取走 latest_；compose 三段（copy-in→立即釋放→blend→write-out）；feed 15fps 節流、未到期直接丟不 pin；大來源半解析度錄影（864p→768x432、1080p→960x540，FPV 維持全畫質）；上限 15fps、nice 5、每幀 55ms duty cycle 保證解碼/顯示空檔；rebuild 移到取幀前、log 分段計時。原則：實時優先不卡，其次錄影連續，代價 SCREEN 768x432@15fps。
- **原因**：wait_frame 複製回傳 latest_ 仍持 reference，frame.reset() 沒還 buffer，pin 到 encode 結束；雙核 A53 全解析度 compose 每幀約 4MB uncached、CPU 48~63ms 佔半核以上；rebuild 在 pin 期間執行且混入 compose_ms。
- **實機結果**：r37 前提：r33–r36 log 證實 SCREEN 即時合成 pin buffer、吃半核以上，錄影與實時一起卡，**降半解析度/15fps 仍卡**。
- **狀態**：淘汰（SCREEN 直錄路線整體放棄，r37 取消）；「未實機確認，不宣稱已修好」的交付態度為範例。

### lou-base r37（2026-12-13）取消 SCREEN 直錄、固定 FPV + 相簿匯出完善 + 多選/全選匯出
- **目的/改了什麼**：依使用者指示：DVR 來源固定 FPV 全解析度（選 SCREEN 回明確訊息、已存 SCREEN 設定開機遷移回 FPV、解碼幀不再 tap/pin）；匯出 encoder 節點即時重查、worker 改 CPU 合成不試 GE2D、上限 60fps stride、無 telemetry 檔明確報錯；相簿新增多選/全選匯出佇列（MENU 全選、REC 開始、BACK 取消目前+清空、解鎖取消全部、防重複排入）。先查原有功能：相簿匯出含 HUD 本來就存在，r37 是完善非重造。
- **原因**：SCREEN 即時合成 r33–r36 證實卡實時，FPV 串流錄影完全正常且全解析度原生 fps；匯出先前不可用是 encoder 節點不存在被閘門擋（r30 前）+GE2D 靜默產出無 HUD 可能「成功但沒 HUD」。
- **實機結果**：r38 前提：相簿字型缺字 `?`、按匯出後檔案去哪了、`exports` 資料夾無檔案（匯出未產出）。
- **狀態**：SCREEN 取消方向已確認（使用者決策）；匯出產出/字型未通（r38 修）。多選匯出後來被使用者刪除出範圍（本範圍外，2026-12-16），勿復活。

### lou-base r38（2026-12-13）字型子集全掃描 + 匯出取代原檔
- **目的/改了什麼**：CJK 子集改掃全部原始碼（294→325 字，補 31 字含全形括號）；匯出完成直接取代原檔同名同位置（partial 在錄影目錄、成功 fsync 後原子 rename、失敗不動原檔、不再用 exports/）；完成/失敗中文大字訊息；取代後刪 telemetry sidecar 防重複燒 HUD。另評估 SCREEN 從螢幕輸出端錄製不可行（BT.1120→GM8827C 無擷取硬體、DRM 無 writeback 證據），離線匯出是正確替代。
- **原因**：子集只掃 4 個翻譯檔，r37 相簿新字串不在子集顯示 `?`；r37 成品寫 exports/ 相簿不顯示、完成訊息英文小字，失敗 partial 清掉無成品且原因不顯眼。取代原檔為使用者指示（原始無 HUD 版不再保留）。
- **實機結果**：**本範圍未確認**（驗證清單：選單無 `?`、匯出取代原檔同名播放含 HUD、多選/全選依序取代）。
- **狀態**：候選。

### 回原廠一鍵工具（2026-12-13，專題檔，非 lou-base 版號）
- **目的/改了什麼**：`cx10-restore-stock.exe`（中/英）寫回原廠 18.21.17 kernel+dtb 進原廠系統；stock rootfs（userapp0）與 fpvOS bank 皆不寫，日後可再刷 fpvOS。流程比照 install：身份/掛載檢查→quiesce/clean 進 recovery→preflight→verify→無 YES/y 直接寫→寫後比對→自動 reboot 錄 UART log；任一檢查失敗即停，寫入失敗 backend 以 RAM 備份還原。
- **實機結果**：**未實機驗證**（host mock NAND 測試通過：逐 byte、fpvOS bank 未動、竄改拒絕）。
- **狀態**：候選；風險：穩定外接供電、寫入勿斷電、回原廠可能需重新配對、異常保留 log 勿反覆刷。

---

## C. 里程碑根因筆記

### 1. 顏色花屏 bisect（own r14–r31，未解 → lou-base 轉向）
- **症狀型態**：logo/Ready 清晰、幾何/同步/解析度正確、無錯位條紋，黃/紫色階化。幾何正確排除 raster/porch；指向色彩格式解讀（YCbCr/RGB、LVDS mapping）或橋接器狀態。
- **已排除（逐版單一變因實機）**：GM8827C I2C init/0x39（r18，readback 全 0、0x39 非 bridge）、PDWN GPIO20 乾淨釋放（r19）、bridge@39 probe（r20）、S45 fork 形狀（r21）、GPIO41/DTS 層（r22）、官方 pinned runtime（r23）、straps（r24）、lou VO 值組 CSC/DVP/DPI/PLL（r25）、GE2D 載入（r26，lou-base r19 再證 GE2D 載入顏色正常）、panel→modeset 時機（r27）、lou runtime（r28）、ADC builtin（r29）、MMC builtin（r30）。DTB 經 bisect2b/bisect4 排除（lou kernel+rootfs+我們 dtb 顏色正常）。
- **未排除/未確認**：panel→wave5 時機（r31，本範圍無結果）、kestrel-native 背光寫入、ar9311_temp early modprobe、S46 位置、kernel 更深 diff（VO 以外函數）、GM8827C 實際 I2C bus/PDWN 腳位（D1/D2）、邏輯分析儀抓原廠 i2c4+BT.1120（一直延後）。
- **關鍵教訓**：①lou 實際 .fwu binary 與其 fork branch 不一致（VO 值、按鍵路徑皆然），信 binary 不信 fork。②判讀畫面等背光亮後 10–20 秒，r15/r16「無畫面」可能等待不足。③單一變因+判讀基準先寫明，陰性結果也是排除證據；十餘版陰性後轉 lou-base 是正確止損，own-build 根因留作背景研究、不擋日常使用。

### 2. 按鍵（lou r1–r4、r28–r29，三層根因疊加）
- **層一（路徑錯誤）**：lou adc-keys（SoC ADC 梯）是死碼，活路徑前板 I2C-1 0x54 電壓表，須 dev runtime gnd401 namespace（r2）。
- **層二（bus 編號）**：DTB 缺 i2c1/i2c4 aliases，/dev/i2c-1 指到錯 bus（r3）；自製 build 同病。
- **層三（open 時序）**：deferred probe 使 /dev/i2c-1 晚註冊，panel 只 open 一次不重試，整段 session 按鍵死（r4 S62 重啟繞法→r28 panel 自行重試→r29 移除 S62 重啟防 flock 競態）。硬體/電壓表本身一直正常（OK raw=0x0690）。
- **附帶**：control socket/evdev Record 是死鍵（r29 修），前面板死時無備援路徑；選單 radio 項 native SDIO 被禁用，長按 REC 3 秒是標準切換（r8/r9）。

### 3. 錄影 saga（lou r10–r32，多層根因逐層剝）
依序發現的阻擋層，每層修好才露出下一層：
1. auto-record 改錯路徑（legacy OSD 不編入 ascent，r11→r13 lvgl 實作）。
2. 回放格式限制 1920x1080（r14）、control ID 被翻譯致設定不可用（r15）。
3. r16 binary segfault 黑畫面、r17 metric id 21 超上限 HUD 消失（r16b 乾淨重編+移除管線）。
4. DTB vin 啟用黑畫面兩次（r18-calib，改 userspace 方案 B）。
5. 編號檔名 sscanf 吃舊時間戳+SCREEN 未預建檔（r21 引入、r26 修）；zig/musl runtime 圖傳不連（r24→r25 正規重編）。
6. SD 多分割拒掛/recordings 固定 no-sd（r27）；panel ADC 死致 REC 無 log、SCREEN 首幀無限等（r28）；Record 死鍵+S62 flock 競態（r29）；無影像防誤按被工具誤判死鍵（record-force-log）。
7. **Wave5 encoder 未啟用**（DTB 缺 `artosyn,enable-encoder`，r30）——SCREEN 與 HUD 匯出共同真根因，FPV stream copy 不受影響。
8. SCREEN pts 圖號當微秒（r32）——只錄瞬間真根因；r31 去抖/settling 建立在錯誤假設上。
- **教訓**：錯誤必須顯示在畫面/log、不可靜默（0 幀刪檔、reason 藏選單、誤導 log 皆拖慢判讀）；診斷工具先等影像再判讀；先查原有功能/選項再修（電壓偏移、即時功率、匯出皆原有）。

### 4. SCREEN 取消（lou r19–r37）
- SCREEN 直錄從 r19 後端、r20 全幅快照、r21 強制快照/CPU compose（GE2D 在 CX10 產出無 HUD）、r22 30fps、r30 encoder 啟用、r32 pts 修復後，效能戰 r33–r36 以 log 定量：compose 600~870ms/2fps→71~96ms/約10fps，encoder 一直正常（8~12ms），瓶頸是雙核 A53 上 uncached 逐點混合、mutex 優先權反轉、3 張解碼 buffer 被 pin、nice 牆鐘拉長；降半解析度/15fps 仍卡實時。
- 使用者決策（r37）：不要 SCREEN 直錄，固定 FPV 全解析度原生 fps，相簿離線匯出含 HUD。螢幕輸出端擷取亦不可行（無 writeback 硬體，r38 評估）。此決策後續維持，勿復活 SCREEN 直錄。

### 5. HUD 匯出（lou r19–r38）
- 原有功能（FPV 錄影帶 telemetry 軌、相簿離線 worker 合成+Wave5 編碼），不可用主因是 encoder 節點不存在被啟動時閘門擋（r30 前）+GE2D 靜默無 HUD；r19 全解析度 profile、r20 CPU compose fallback/即時重查、r37 CPU 合成+60fps stride+多選佇列、r38 取代原檔+字型子集全掃描。
- 本範圍結束時 r38 匯出取代原檔**未實機確認**；多選匯出後被使用者刪出範圍（範圍外紀錄）。

### 6. 其他里程碑
- **安裝工具韌性**（own r14.1–r14.4）：quiesce、running→recovery 兩段 YES、SSH 截斷 sentinel 重讀、狀態驗證不依賴輸出、結果檔確認、寫入絕不重跑——後續一鍵工具（無 YES/y、單一 log 含 boot log）皆承此。
- **radio**：GPIO35 vqmmc 使 arlink0 ready（own r19）；選單顯示與實載不一致（lou r5/r13）、設定組跟隨切換（r7）、眼鏡全域設定（r26）、即時功率/模式顯示（r23）。
- **顯示時序**：screen lock trim 漂移致非 60 模式約 10 秒失鎖，CX10 停 trim（lou r21）+in-order pacing 不寫 trim（r22）；90/100/144→60 judder 物理限制。
- **中文化**：control ID 不可翻譯（r15）、新增字串查 glyph subset（r16b/r38）、HUD 英文保留。

---

## D. 缺漏與未確認清單（本範圍）

- **版號缺漏**：own-build r13–r31 連續無缺（r14 含 .1–.4 工具修正）；lou-base r1–r38 連續無缺，另有 r3-key-diag-v2、r16b、r18-calib、r18-hud、r18b/c/d-hud 及三份專題檔（black-screen-r13-recovery、record-force-log、restore-stock），皆已納入。注意兩個 r18b 撞名（calib 線失敗版 vs hud 版）。
- **未實機確認（原文僅交付/驗證清單）**：own r31（wave5 延遲，無結果即轉 lou-base）；lou r7 stock 影像恢復、r14 回放、r18d 電壓對表、r26 眼鏡全域設定套用、r38 匯出取代原檔/字型、restore-stock 回原廠、record-force v2 工具（當時）。
- **已確認失敗/淘汰勿重跑**：own r15/r16（當時無畫面）、r18 force-init 0x39、lou r8 選單 watch、r10/r11 auto-record 路徑、r16 binary、r17 HUD、r18-calib DTB vin（含 r18b-calib 線）、r24 zig runtime、SCREEN 直錄（r33–r36 效能、r37 取消）。

---
# CX10 版本記錄片段 Part 2：lou-base r39–r67 與附屬工具

> 範圍：`UPDATE-*-lou-base-r39..r67`（含 r65b），以及 pc-hud-compose、air-audio phase0/1/2、air-audio-deploy-v7、air-flash-one-click、40mhz-bench-tool、120fps-diag-calibration，共 38 檔逐檔讀原文彙整。
> 狀態判讀原則：以該版檔案當下記載為準；若本範圍後續檔案有實機回報，註明「後續確認／推翻」。檔案未寫實機結果者一律列候選，不以「已成為下一版基底」推定確認。
> 通用注意：刷機後等背光 10–20 秒再判讀顏色；多數版回復保留 r23，個別版另註。

## lou-base r39（2026-12-14）
- **目的**：修相簿「匯出含 HUD」失敗與選單不明符號「OO」。
- **原因**：① r19 新增 1536x864 UI profile，Betaflight glyph atlas 為 28x43，但載入端 `BetaflightAtlas` 白名單只收 1080p 36x54、720p 24x36，匯出 864p 錄影建 View 時 throw；實時 HUD 用 1920 profile 故平常無事。② 全形標點（），：；？雖在 zh_chars.txt，字型烘焙 `ui_font_bake.py` 只收 `ord >= 0x2E80`，U+FF08 等被濾掉，canopy atlas 缺 glyph 呈現 OO；r38 只補漢字、未補此層。
- **解法**：載入端接受已烘焙尺寸（寬 8–72、高 12–108，512 glyph 不變）；烘焙加收 U+FF00–FFEF，重編 canopy-font.kuf 425 glyph，含 0xff08/09/0c/1a/1b/1f 已驗證。kernel/DTB/radio 不變。
- **實機結果**：修前使用者回報畫面「匯出失敗OO原檔未變更OOInvalid Betaflight glyph atlas」、選單「匯出含 HUDOO取代原檔OO」。修後未實機確認；go vet/test 中英 PASS。
- **狀態**：候選（本範圍內無後續檔案確認匯出修復）。
- **注意／回退**：驗證看選單應顯示「匯出含 HUD（取代原檔）」無 OO、864p 匯出完成取代原檔且播放含 HUD；失敗傳 `export:` log。異常刷回 r23。

## lou-base r40（2026-12-14）
- **目的**：使用者要求連線前積極掃、連線後照原本，加快出畫面；並查 fpvOS 其他裝置掃描參數。
- **原因**：查證 ascent-vrx、p1-goggle、p1-nano-vrx 的 `auto_band` 皆 `scan_count=3, scan_inr=0, round_inr=0`，與 CX10 `open8030.json` 一致；原廠 stock 為 10/3/10。`auto_band` 是 radio 載入時參數、無 runtime API，連上後改須重載 radio 會斷鏈，不能字面切換。可改的是 kestrel 節拍：頻道掃描未開掃描畫面時 2 秒一次、ar_libre 連線狀態輪詢 5 秒安全網，事件延遲/遺失時多等數秒才 handshake。
- **解法**：未連線（link_state != 2）掃描 2s→200ms、狀態輪詢 5s→400ms；連上恢復原節拍；log 印 `ar8030: scan pace aggressive/normal`。handshake 250ms 間隔保留（PA brownout 防護）；kernel/DTB/radio 設定不變。
- **實機結果**：r41 記載使用者實測 r40 約 20 秒出畫面、仍慢；r43 同條件計時（眼鏡冷開機到按鍵有反應，再飛機上電同時計時）14/24/41/40 秒，波動大，40 秒級代表多輪重試。
- **狀態**：已實測、未達目標，節拍保留為後續基底（r43/r44 回到 r40 節拍）；積極輪詢省多少未證實。
- **注意／回退**：需同位置 A/B 計時天空端開機到畫面；若無改善瓶頸在晶片 auto_band/handshake。異常刷回 r23。

## lou-base r41（2026-12-14）
- **目的**：r40 約 20 秒仍慢，使用者要求 handshake 加速版。
- **原因（候選假設）**：handshake 10 幀×250ms 約 2.5 秒不縮；若 handshake 遺失（如緊接 AUTO 搬頻、link 重組），`video_silent_check` 等 5 秒判定 video gone 再加 6 秒 re-handshake 冷卻，單輪多等約 8 秒，與 20 秒體感相符，但無 log 證明。
- **解法**：僅首畫面前（`last_data_ms == 0`）gone 判定 5s→2.5s、冷卻 6s→3s；影片流過後恢復原節拍。新增 log `ar8030: first video bytes, Nms after last handshake (rehandshakes=K)`。不改 auto_band；kernel/DTB/radio 不變。
- **實機結果**：r43 記載 r41 計時 35/37/36 秒，「比 r40 更差且穩定慢——重送加速沒治到，撤除」。
- **狀態**：已實測失敗／撤除（r43 起基底回 r40）。
- **注意／回退**：飛行須確認無更頻繁搬頻/重連；異常刷回 r40 或 r23。此結果排除 re-handshake 冷卻為瓶頸。

## lou-base r42（2026-12-14）錄音候選版（路 A）
- **目的**：原廠錄影有音軌（AAC 44.1kHz 立體聲約 57kbps），使用者選路 A：原廠天空端＋stock bb_demo＋lou-base 眼鏡，接收/解碼/mux 錄音。
- **原因**：fpvOS 錄影原本不接音訊鏈：不送 enable、port2/port3 音訊封包被丟棄、DVR 單軌。stock 逆向（ar_ldy_gnd DWARF）：錄影啟動送 sky cmd **43（十進位 0x2B）** `SG_MSG_ID_SET_AUDIO_SEND_EN` payload `[0x00,en]`；天空端回 8-byte header 音訊封包（fmt3=G.726 8kHz mono 24kbps、fmt2=AAC 8kHz mono），原廠解 PCM 後編 AAC mux。
- **解法**：DVR 選單新增「錄音」開關 `dvr_audio_record` 預設關（關＝單軌檔案完全不變，中途切換下次錄影生效）；開且錄影啟動送 cmd43 en=1、停止 en=0，走可靠設定佇列（ACK 重送、逾時 1000ms、最多 3 次）。雙入口接：port2 com-msg type6、port3 PS frame type2，log 計數判讀 Lite+ 走哪條。fmt3 自寫 ITU-T G.726 解碼（**MSB-first** 打包，後證為錯，見 r58），升頻 x2，vo-aacenc 編 AAC-LC 16kHz mono 32kbps；fmt2 只計數丟棄。同步以首包 pts_ms 對首張影像 capture stamp 算 offset，正補靜音、負裁頭、|offset|>2s 對齊到達時間、pts 跳躍補靜音（單次上限 1s），漂移不校正。無封包時空音軌 finalize 自動消失；minimp4 per-track、斷電多軌恢復、相簿 HUD 匯出音軌透傳。kernel/DTB/radio 不變。
- **實機結果**：host 測試全 PASS（G.726 向量、AAC 16k ffprobe、雙軌 fMP4 finalize/斷電、in-tree `audio_record_test`；既有 stream_recorder_test 一項 legacy 失敗為 r41 既有、非回歸）。實機未確認；r44 起 runtime 含 r42 錄音（預設關）。
- **狀態**：候選；前提後被修正——實際封包是 fmt3 而非 fmt2（r57），且 MSB-first 解包錯誤（r58）。
- **注意／回退**：cmd43 是十進位，0x43 已被 kestrel-air max-exp 佔用，勿混。驗證須原廠天空端＋STOCK 模式（長按 REC 3 秒）、錄音 ON 錄 30 秒，看 `audio: send ON (sky cmd 43)`、port2/port3 計數、前 3 包 hex、`aac_frames≈秒數/0.064`。異常刷回 r41 或 r23。

## lou-base r43（2026-12-14）
- **目的**：單變數試 auto_band 原廠值是否為慢連線瓶頸。
- **原因（候選假設）**：Open8030 `auto_band` 3/0/0 vs 原廠 10/3/10；load-time 參數只能整包換值 A/B。背景實測：r40 14/24/41/40 秒、r41 35/37/36 秒更差已撤。
- **解法**：以 r40 fwu 為基底，只改 rootfs `lib/firmware/open8030.json` auto_band 三值 3/0/0→10/3/10；stock `bb_config_gnd.json` 本就是 10/3/10 不動；kernel/DTB/runtime 與 r40 完全相同。打包腳本以 JSON 語意 diff 驗證只有三值不同。
- **實機結果**：r44 記載 r43 冷開機 25/37/35 秒；眼鏡不關機只重開飛機 43/39/44 秒。暖重啟比冷開機更慢。
- **狀態**：已實測、未改善；auto_band 排除為瓶頸，r44 回 3/0/0。
- **注意／回退**：勿同時疊加其他節拍修改；異常刷回 r40 或 r23。暖重啟更慢指向連線遺失後清理/舊狀態（殭屍 peer 等假設，見 r44）。

## lou-base r44（2026-12-14）連線診斷版
- **目的**：只加診斷 log 定位慢連線，不宣稱修復。
- **原因**：r40/r41/r43 實測顯示 auto_band 與 re-handshake 節奏皆非瓶頸；眼鏡開機到按鍵反應約 26 秒。候選假設：8 秒 peer 輪換×多個配對 peer（殭屍 peer 使正確天空端每 8×N 秒才被命名一次）、斷線 12 秒 reopen 打斷 association、AUTO 搬頻吞掉 link 轉換使 handshake 不重送。
- **解法**：基底 r40 fwu（節拍回 r40、auto_band 3/0/0、kernel/DTB 與 r40 逐 byte 相同），只加 monotonic ms 時間戳診斷 log（前綴 `ar8030: diag t=`）：未連線/影像過期 1Hz heartbeat（ls、events、peer idx/n、peer_try/lost/data/ctrl/hs age、reopened、rehs、timeouts、auto/hop/fixed/freq、region retry/move age）、peer 輪換、link 轉換、handshake start/end、silent_check 被擋原因、first video bytes、reopen、scan pace、paired count；rcS 加開機各段 uptime log。明寫已知差異：runtime 由當時樹重編，含 r42 錄音（預設關），與 r40 不只差診斷 log。
- **實機結果**：r45 記載「r44 diag log 證實」：配對 peer 共 6 個、正確天空端是 peer 0、其餘 5 個殭屍 peer，每個試 8 秒才輪換，最壞等 40 秒；輪回 peer 0 後 0.42 秒即 linked、handshake 2.52 秒，飛機早已就緒、純等輪換。
- **狀態**：診斷目的達成（根因證實，見里程碑）；本身非修復版。
- **注意／回退**：判讀分支——heartbeat peer idx 在轉且 paired count>1＝peer 輪換成立；斷線+12s reopen 後 ls 重新爬升＝reopen 打斷；events 增但無 link 轉換、silent_check talking=0＝轉換被吞；first video 早但畫面晚＝resync gate。異常退回 r40/r23。

## lou-base r45（2026-12-14）peer 輪換加速版
- **目的**：修殭屍 peer 輪換造成的慢連線。
- **原因**：r44 log 證實 6 peer、5 殭屍、每 peer 固定試 8 秒（`try_next_peer` kTryMs=8000），最壞 5×8=40 秒；解釋 r40 14/24/41/40、r43 冷開機 25/37/35、只重開飛機 43/39/44 的波動與穩定慢。auto_band、re-handshake 已排除。
- **解法**：輪換間隔 8s→3s（最壞等待 40→15 秒；linked 偵測約 0.42 秒，3 秒窗口足夠）；上次連上 peer 優先——`identify_peer()` 已存 `ar8030_last_peer` 並移至清單最前持久化，r45 再於開機建構時把 last peer 移到最前並持久化順序。其餘 r44 基底不變（r40 節拍、auto_band 3/0/0、diag log、r42 錄音預設關）。
- **實機結果**：r46 記載 r45 改 3 秒＋上次連上優先後「實測大多落在 20 秒內」。
- **狀態**：已實測有效、被 r46 取代（使用者決定再縮至 1 秒）。
- **注意／回退**：仍有 30 秒級回傳 diag log（`cx10-link-diag-fetch.exe`）；飛行中異常重連/搬頻變頻繁退回 r44。另可刪不用天空端的配對立即緩解。

## lou-base r46（2026-12-14）peer 輪換 1 秒版
- **目的**：輪換間隔再縮短，進一步加快連線。
- **原因**：原廠 app 層（死碼）每候選停留 0.5 秒；原廠實際把候選清單交 bb 韌體同時匹配。0.5 秒貼邊（可能未掃到頻道就跳過正確 peer），使用者決定改 1 秒。
- **解法**：kTryMs 3000→1000，6 peer 最壞輪換等待 15→5 秒；其餘 r45 基底不變。
- **實機結果**：r47 記載「r46 連線速度使用者實測快了很多、連線問題解決」；r60 記載 r46 實測連線約 10 秒。
- **狀態**：**實機確認**（連線問題解決），後續版基底。
- **注意／回退**：若反而變慢/多繞圈（1 秒窗口掃不到）退回 r45 並回傳 diag log；飛行異常重連/搬頻變頻繁退回 r45。

## lou-base r47（2026-12-14）開機時間版
- **目的**：r46 連線解決後處理開機時間；先取得可用的分段 log。
- **原因**：眼鏡開機到按鍵反應實測 26 秒，遠高於依 script 固定等待推估的 9–15 秒。r44 rcS 分段 log 沒被抓 log 工具抓到（0 行）：rcS 只 echo 到 console 未寫檔，且 `cut -d -f1` 分隔符遺失，uptime 值不可靠。
- **解法**：S44 radio `wait_ready` 輪詢 1s→0.1s（迴圈 20→200、總逾時維持 20 秒，平均省約 0.45 秒）；rcS 分段 log 改寫 `/run/cx10-boot.log`（tmpfs，同時 tee console）、修正 `cut -d' ' -f1`、加 rcS start/end；抓 log 工具同步更新先 `cat /run/cx10-boot.log`、舊 grep fallback。其餘 r46 基底不變，runtime 沿用 r46。
- **實機結果**：r48 記載 r47 實測開機到按鍵反應約 27 秒；rcS log 顯示 rcS uptime 9.46 秒才開始（U-Boot+kernel 佔 9.46 秒）、全部 init 13.26 秒結束、kestrel 13.16 秒啟動、S40/S50 合計約 0.1 秒、S44 radio 1.87 秒、S45 panel 0.64 秒，剩約 14 秒在 kestrel 啟動到按鍵反應之間。
- **狀態**：診斷 log 修復成立、開機時間未改善（27 秒）；為 r48 定位提供數據。
- **注意／回退**：測完不要關眼鏡，接 PC 跑更新版 fetch 回傳 log；異常（radio 未起、連線變慢）退回 r46。

## lou-base r48（2026-12-14）開機診斷版
- **目的**：定位 kestrel 啟動後約 14 秒的卡點。
- **原因**：r47 分段顯示 init 13.26 秒結束，但按鍵反應約 27 秒，卡點在 panel ADC / i2c deferred probe / settings / radio 前置之間，需時間戳定位。
- **解法**：新增 `S66cx10-boot-watch` 背景 watcher，每 0.2 秒檢查並把轉換時刻 append 到 `/run/cx10-boot.log`（/dev/i2c-1、/dev/i2c-4 出現、kestrel log、`panel: ADC=`、首條 ar8030 diag；未就緒每 2 秒 heartbeat、60 秒逾時）；非畫面服務後移至 kestrel 之後（S40network→S70、S50crond→S71、S50dropbear→S72，SSH 稍晚可用，合計僅約 0.1 秒主要排除干擾）；S40ar9311-usb 保留（S61 bridge 與 fetch 依賴 USB gadget，約 0.05 秒）。runtime/kernel/DTB 相同。
- **實機結果**：r49 記載 r48 watcher log：/dev/i2c-1 與 /dev/i2c-4 同在 uptime 23.66 秒才出現，rcS 13.56 秒已結束、晚約 10.1 秒；panel ADC 14.51 秒起 unavailable，按鍵在 i2c 出現前不可能有反應（牆鐘約 27 秒）。排除 module 晚載入（built-in、S11 僅 0.01 秒）；時間點吻合 deferred probe timeout（共同依賴未滿足整批延遲約 10 秒後強制 probe）；mdev 節點晚可能性低但未 100% 排除。
- **狀態**：診斷定位成立（卡點=i2c adapter 晚出現）；開機時間本身未修。
- **注意／回退**：異常（SSH 不起、連線變慢）退回 r47。

## lou-base r49（2026-12-14）開機 deferred probe 測試版
- **目的**：單變數驗證 deferred probe timeout 假設。
- **原因**：r48 顯示 i2c 晚約 10.1 秒，吻合 deferred probe timeout。
- **解法**：DTB chosen/bootargs 加 `deferred_probe_timeout=1`（FDT 結構編輯，其餘 bootargs 不變）；S66 watcher 同查 sysfs（adapter probe 時刻）與 /dev 節點分清 probe 晚 vs 節點晚；runtime 重編 panel ADC retry open 1s→200ms（節點出現後最多再省約 0.8 秒）。其餘 r48 基底不變、kernel 相同。
- **實機結果**：r50 記載 r49 實測 i2c 仍在 uptime 23.64 秒出現；fetch log 證實 `/proc/cmdline` 無 `deferred_probe_timeout=1`——U-Boot 覆寫 DTB chosen/bootargs，參數根本沒進 kernel，r49 等於沒改。sysfs 與 /dev 同時出現，晚的是 adapter 本身、非 mdev。
- **狀態**：已實測無效（參數未生效，非假設被推翻）。
- **注意／回退**：異常退回 r48/r46/r23。教訓：DTB bootargs 不可信，須以 `/proc/cmdline` 驗證。

## lou-base r50（2026-12-14）開機 i2c probe 觸發測試版
- **目的**：userspace 觸發 deferred probe，繞過 U-Boot 覆寫 bootargs。
- **原因／路徑評估**：改 U-Boot env 否決（rootfs 無 fw_printenv，手寫 NAND env CRC/格式錯誤可能落回預設 env 無法開機、無 UART shell 不可逆、變磚風險高）；kernel 內建 cmdline 不可行（lou kernel 二進位無源碼、patch 壓縮 kernel 不安全）；userspace 觸發安全可逆、採用。
- **解法**：新增 `S44cx10-i2c-probe` 背景執行（不擋 rcS）：先試寫 `/sys/module/kernel/parameters/deferred_probe_timeout=1`（存在才寫、log 前後值），再每 0.5 秒把 `1202000.i2c`、`1208000.i2c` 寫入 `/sys/bus/platform/drivers_probe`，直到 i2c-1/i2c-4 出現或 25 秒預算結束，全程 log。其餘 r49 基底不變。
- **實機結果**：r51 記載 r50 觸發 drivers_probe 23 次無效，i2c 仍在 uptime 23.4 秒出現、sysfs param 不存在，代表依賴真的未就緒。
- **狀態**：已實測無效；排除「只差觸發」。
- **注意／回退**：低風險，最壞只是觸發無效維持 27 秒；異常退回 r49/r23。下一步查 DTB 依賴 provider。

## lou-base r51（2026-12-14）開機 i2c resets 移除測試版
- **目的**：單變數試驗 A——移除 i2c 節點 resets 依賴。
- **原因**：r50 證明依賴真的未就緒。查 DTB：lou 的 i2c@1202000/1208000 帶 `resets=<reset-controller 0x11/0x14>`，stock DTB 沒有 resets（只有 clocks）；reset 依賴是頭號嫌疑。
- **解法**：DTB 移除兩 i2c 節點 resets 屬性對齊 stock，其餘 r50 基底不變（kernel/rootfs 逐 byte 相同，含 S44 i2c-probe 與 watcher）；fdtdump 驗證無 resets、clocks 保留。
- **實機結果**：r52 記載「基底 r51 已實機確認：i2c uptime 13.31 秒出現，冷開機到按鍵反應約 18 秒（原 27 秒），resets 移除成立」。
- **狀態**：**實機確認**（開機 27→約 18 秒）。
- **注意／回退**：stock 本來就無 resets，reset 脈衝由 U-Boot/預設狀態承擔；須驗證 panel bias 顏色正常與按鍵反應（i2c-4 bias、i2c-1 按鍵正是受影響 bus）。異常退回 r50/r23。

## lou-base r52（2026-12-14）
- **目的**：修時鐘每次開機重置（使用者 2026-12-14 回報，插隊於音頻之前）。
- **原因**：lou kernel 未開 `CONFIG_RTC_CLASS`（IKCONFIG 證實），`/dev/rtc0` 不存在；r21 選單調時間 `clock_settime` + `hwclock -w 2>/dev/null` 寫 RTC 靜默失敗、回傳未檢查；開機無 init 讀 RTC、kernel 無 HCTOSYS；DTB `rtc@a10c000`（artosyn,ar9301-rtc）存在且 okay、只是驅動缺席。暫存器圖（上游 patch 0046）：COUNT +0x00 epoch 秒、LOAD +0x08、CTRL +0x0c。
- **解法**：新增 `S47cx10-clock`（S46 之後、kestrel 之前）：`devmem 0xa10c000` 直讀 RTC COUNT，合理範圍（2020–2100）則 `date -s @epoch` 還原；RTC 無效或保存值比 RTC 新超過 120 秒時退用 SD persist `/var/lib/kestrel/clock-epoch`；背景每 60 秒同步系統時間回 RTC LOAD 與保存檔；全程 log。其餘 r51 基底不變。
- **實機結果**：r53 記載 r52 實測重開仍重置回 00:00，fetch log `clock rtc=0 saved=none sys=13`。
- **狀態**：已實測失敗。
- **注意／回退**：異常退回 r51/r23。失敗根因見 r53（epoch 有效性檢查擋下保存）。

## lou-base r53（2026-12-14）
- **目的**：修 r52 保存從未寫入的問題。
- **原因**：系統日期開機為 1970（sys epoch 約 13），選單只設小時/分鐘、epoch 仍極小；r52 `valid()` 要求 epoch>2020，保存檔與 RTC 寫入全被擋下，故 saved=none、rtc=0；保存路徑本身無誤。另背景同步每 60 秒太慢、設時後很快重開會錯過；RTC CTRL INIT（bit2）從未寫入，COUNT 可能未啟動。
- **解法**：只改 `S47cx10-clock`：改存本地時分秒 `clock-tod`（epoch 有效時一併存 `clock-epoch`），開機依 RTC epoch／保存 epoch／保存時分秒還原；同步改每 5 秒、偵測選單設時跳變後才保存（避免開機 00:00 覆寫），每次保存 log 結果/路徑/RTC 回讀；開機寫 RTC CTRL INIT（0xa10c00c=4）；時分秒模式下 RTC LOAD 寫基準日期 2026-01-01 epoch。
- **實機結果**：r54 記載 r53 實測「時間保留但關機不繼續走」，fetch log 每 5 秒保存皆 `rtc_now=0`（tod 還原正常，`clock restored src=tod`），LOAD 寫入未進 COUNT。
- **狀態**：部分成立（tod 還原），關機走時未修。
- **注意／回退**：設時後等至少 10 秒再關機；異常退回 r52/r51/r23。

## lou-base r54（2026-12-15）
- **目的**：探測 SoC RTC 五種寫法，取得原始暫存器證據。
- **原因（已排除）**：devmem/printf 轉換無誤（busybox 1.37 devmem 輸出 `0x%0*llX`、printf `%d` base 0 解析，讀值 0 是 COUNT 真為 0）；暫存器圖/寫入順序與原廠驅動一致（patch 0046）；lou kernel 6.18.36 未開 RTC_CLASS；DTB rtc 節點 okay、32.768kHz fixed-clock、無 regulator/pinctrl 依賴。未定：LOAD 為何不生效。
- **解法**：只改 `S47cx10-clock`：開機 log 原始暫存器與 /dev/rtc0 是否存在；背景依序探測五種寫法（LOAD、INIT+LOAD、直寫 COUNT、CTRL=0+LOAD、MASK+LOAD），每種寫後等 2 秒檢查 COUNT 並 log；同步迴圈改用探測成功寫法；tod 備援不變；時間未知時不探測。
- **實機結果**：r55 記載 r54 實測五種寫法皆無效（`clock probe result method=none`），COUNT 恆 0，關機時間不前進；tod 還原正常。
- **狀態**：已實測失敗；證明 SoC RTC 路徑不通（原因見 r55：敲錯顆）。
- **注意／回退**：開機後等至少 15 秒探測完成；異常退回 r53/r51/r23。

## lou-base r55（2026-12-15）
- **目的**：改走原廠實際使用的 PCF8563 外部 RTC。
- **原因**：CX10 原廠根本不用 SoC RTC 走時。stock `ar_ldy_gnd`（DWARF 未 strip）含 `rtc_pcf8563.c` 全套，`fpv_rtc_time_init` 無條件啟動 `Fxn_rtc_pcf8563_thread`；CX10（prj_type 1、board 401）開 `/dev/i2c-1`、slave 0x51（與前面板按鍵 ADC 0x54 同 bus），標準 PCF8563 協議，板上有備援電池。SoC RTC 的 32.768kHz 域在 CX10 上沒在跑，r52–r54 敲錯顆。唯一未證實：PCF8563 是否真的焊在 F401 上。
- **解法**：只改 `S47cx10-clock`：開機先 tod 還原備援；背景等 `/dev/i2c-1`（r51 後約 uptime 13.31 秒），`i2ctransfer` 唯讀探測 PCF8563 暫存器 0x00–0x08 並 log；ACK 且 VL=0 且 BCD 合理則還原完整日期時間（`src=pcf8563`）；同步迴圈每 5 秒存 tod 並寫 PCF8563（Control1=0 清 STOP、Control2=0、BCD 時分秒日期），以 `flock -n` 非阻塞避免擋按鍵讀取。BCD 轉換 host 測試通過。
- **實機結果**：r56 記載 r55 log（`cx10-link-diag-20261215-003126.log`）：`clock pcf probe ack=yes raw=0x08 0xc0 0xc9 0xd2 0xd5 0xe8 0xcb 0x50 0x00`，晶片存在、i2c-1 0x51 確認 PCF8563、留有舊日期時間（10/28 15:52:49）；但 `vl=1`，每次同步皆 `pcf=busy-or-fail`，寫入從未成功、VL 未清，關機時間仍不前進（tod 正常）。
- **狀態**：晶片存在確認、寫入失敗（flock 問題，見 r56）。
- **注意／回退**：`ack=no`＝晶片不存在；`vl=1`＝備援電池問題；異常退回 r54/r51/r23。

## lou-base r56（2026-12-15）
- **目的**：修 PCF8563 寫入被 flock 擋下的問題。
- **原因**：r55 以 `flock -n /dev/i2c-1 i2ctransfer ...` 寫入，但 kestrel panel 對 `/dev/i2c-1` 長期持有 flock，`flock -n` 永遠拿不到鎖，寫入從未送出；探測讀取在 kestrel 啟動前完成故 ack=yes，同步迴圈（uptime 20 秒起）全數失敗，log 只寫 `busy-or-fail` 無法區分。
- **解法**：移除 flock 直接 `i2ctransfer`——kernel i2c core 對同一 adapter 交易本來序列化，PCF8563（0x51）與按鍵 ADC（0x54）不同 slave、按鍵讀取是單一交易，交錯只在交易邊界、安全。寫入後回讀驗證（等 1 秒、VL=0、BCD 合理、晶片時間與系統差 ≤3 秒）；log 明確區分 `pcf=ok-skip`（已有效同步跳過寫入）/`ok-write vl=0 diff=N`/`fail-write rc=N err=...`/`fail-verify`；VL=1 且 tod 已還原時探測後立即早寫一次清 VL 啟動振盪。tod 備援不變。
- **實機結果**：r57 記載「基底 r56（PCF8563 時鐘已實機確認：`restored src=pcf8563`、`vl=0`、關機期間時間前進）」。
- **狀態**：**實機確認**（時鐘修復完成）。
- **注意／回退**：按鍵若異常（理論上不應）回報；異常退回 r55/r51/r23。

## lou-base r57（2026-12-15）DVR 錄音 fmt2 AAC 透傳候選版
- **目的**：讓原廠天空端錄影有聲音（接續 r42）。
- **原因**：r42 前提修正——當時認為原廠天空端實際送 AAC-LC 8kHz mono 16kbps（fmt2，天空端反組譯證實），r42 對 fmt2 只計數丟棄故無聲。（此前提後再被 r58 實機推翻：實際是 fmt3。）
- **解法**：只改 runtime。錄音開關/ cmd43 路徑不變；fmt2 幀透傳進 8kHz AAC-LC mono 音軌（DSI `0x15 0x88`，每幀 1024 samples=128ms），raw AAC 與 ADTS 兩種都接受（ADTS 剝 header 可拆多幀），首包 log head hex；同步沿用 r42（offset、補靜音/裁頭、pts 跳躍補靜音上限約 1s，靜音幀 vo-aacenc 產生）；fmt3 改解碼後編 8kHz AAC 同軌（r42 為 16kHz），首包 fmt 決定模式、另一 fmt 計數丟棄。不解碼重編理由：地面端無 AAC 解碼器、faad2 GPL-2.0-only 不適合連結；8kHz AAC-LC 部分播放器不收是已知取捨。
- **實機結果**：r58 記載 r57 實機（原廠天空端＋STOCK、錄音 ON）：`DVR: audio port2_pkts=1090 port3_pkts=0 fmt3=1090 fmt_other=0 aac_frames=516 gap_ms=270 dropped=0 offset_ms=47`，SD 檔播放「有聲音但全是雜音」。封包路徑、cmd43 啟用、pts 對齊都通，壞在解碼參數；實際全是 fmt3、無 fmt2。
- **狀態**：已實測、路徑通但聲音雜音；fmt2 前提推翻。
- **注意／回退**：host `audio_record_test`/`export_test` PASS、fmt2 產出 ffprobe hevc+aac 8000Hz mono。異常刷回 r56 或 r23。

## lou-base r58（2026-12-15）DVR 錄音 fmt3 G.726LE 解包修正候選版
- **目的**：修 r57 雜音，正確解碼 fmt3。
- **原因**：查 stock 地面 `ar_ldy_gnd`（18.21.17 DWARF）：`Fxn_receive_audio_data` 8-byte header 後 payload 自 offset 8 直接餵 `fpv_audio_g726_soft_re_enc`，與我方解析一致；`audio_g726dec_init(8000, 24000)` 以 `avcodec_find_decoder(0x11023)` 開解碼器，DWARF enum 證實 **0x11023 = AV_CODEC_ID_ADPCM_G726LE**（非 LE 的 G726 是 0x1100b），bit_rate=24000、sample_rate=8000、channels=1。即 fmt3 真實格式 G.726 24kbps（3 bit/sample）、8kHz mono、**LSB-first 連續打包**；位元率/取樣率原本就對，錯的只有打包順序——r42–r57 用 MSB-first 拆包，code 順序全錯解出雜音。fmt3 的 32000 是 AAC 落檔位元率、不是 G.726 位元率，勿誤改 32kbps（4 bit）。host 向量：ffmpeg `adpcm_g726le` 24kbps 編 440Hz，LSB-first 解 SNR +7.7dB、MSB-first −20.1dB，與實機吻合。
- **解法**：只改 runtime：`g726.hpp` `decode()` 改 LSB-first 連續拆包（ITU-T 方程不動）；測試 pack helper 改 LSB-first 並加 ffmpeg 向量首位元組 `0xdf`＝codes 7,3,3 明確檢查防回歸。fmt2 透傳、pts 對齊、錄音開關預設關、匯出透傳不變。
- **實機結果**：air-audio phase0 記載「地面 r58 已實機確認：原廠天空端錄影聲音正確」；phase2 亦載原廠天空端＋STOCK 已可錄。
- **狀態**：**實機確認**（雙模式音頻地面端完成，見里程碑）。
- **注意／回退**：驗證原廠天空端＋STOCK、錄音 ON 錄 30 秒應聽到正常可辨識聲音大致同步；仍雜音回傳 log 與 ffprobe。異常刷回 r57 或 r23。

## lou-base r59（2026-12-15）斷電誤觸錄影修復
- **目的**：修飛機斷電後偶爾觸發錄影（使用者回報）。
- **原因**：arm auto-record 邏輯（`app/ascent_main.cpp`）：armed 來源 MSP_STATUS BOXARM 為主、OSD timer scrape 備援（timer 變化=armed 持續 3 秒）；`arm_state` 以 flight stamp 2 秒內為新鮮、逾時未知（-1），但 `arm_seen` 只在 arm 已知時更新、未知期間邊緣一直保留；無連線防啟動只有「影像新鮮（2 秒內）」，無 link 檢查、無 armed 持續確認。斷電瞬間 FC brownout 可能送假 armed MSP，或 OSD timer 變化/歸零被誤判 armed 3 秒；影像還新鮮，舊邊緣讓假訊號被當新解鎖觸發錄影；偶爾發生與 brownout 時序有關。延時錄影本身無誤，問題在啟動端。
- **解法**：只換 runtime。arm 未知超過 5 秒重置邊緣（`arm_seen=-1`，與開機「第一個已知狀態不觸發」同原則）；自動錄影啟動需 arm=1 持續 1 秒（候選窗 10 秒內）且 link 連上（`telemetry.connected`）＋影像新鮮＋儲存就緒；正常解鎖約延遲 1 秒開始錄；上鎖延時、延時中再解鎖續錄、飛行中 link loss 續錄 60 秒不變；log 新增 `auto-record: arm unknown 5s, edge reset`。
- **實機結果**：檔案未載；本範圍後續檔案無確認記載。
- **狀態**：候選、未實機確認。
- **注意／回退**：判讀——正常解鎖約 1 秒後錄、上鎖依 Record Delay 停；上鎖狀態拔電池不應新觸發（重複多次）；link loss 續錄 60 秒不變。異常退回 r58/r23。

## lou-base r60（2026-12-15）追上游 1 統一 peer search
- **目的**：使用者指定先追上游項目 1、3、4、5，r60 先做最安全的 1（統一 peer search）；3 gallery/Stats 第二、4 Refresh Sync LEAD 第三、5 Open8030 v0.3.0 最後（評估表載規模/風險：上游 next cfad9ce / kestrel-gnd bd1f6e4，我們基底 ac54934 差 55 commit）。
- **原因**：CX10 原狀 native 路徑不送 candidates，靠 r46 的 1 秒輪換（6 顆配對最壞約 5 秒等待、實測連線約 10 秒）。上游做法：第一顆 named（BB_SET_AP_MAC）、全部候選（BB_SET_CANDIDATES），radio 接受 named 或任一候選，identify_peer() 讀誰回應；只有拒絕清單的 radio 才輪換。
- **解法**：只換 runtime，音頻/中文/時鐘/錄影保留。connect 時把全部配對清單（上次連線第一）以 BB_SET_CANDIDATES 送出，rc=0 停輪換；CX10 自加安全網（上游沒有）：清單接受後 8 秒沒連上自動退回 r46 的 1 秒輪換；清單被拒（rc!=0）每輪重送；單顆配對不變；log 新增 `BB_SET_CANDIDATES(N peers, connect) -> rc` 與 fallback 行。
- **實機結果**：r61 記載 r60 圖傳連不上：`paired air units count=0`、`peer=0/0 ls=0` 持續掃頻；安裝 log 開機 `SD: no card; persistent storage unavailable`、`Kestrel: no writable SD; settings are temporary`。配對清單在 SD，SD 未掛載時 `peers_` 開機即空、搜尋無對象。**BB_SET_CANDIDATES 沒有清空清單**：log 無任何 BB_SET_CANDIDATES 行，`push_candidates()` 有 `peers_.size() < 2` 保護直接返回，清單在 connect 前已空，統一搜尋本身未被驗證到。
- **狀態**：已實測連不上，但根因是 SD/配對持久化、非統一搜尋；統一搜尋未驗證。
- **注意／回退**：判讀須多顆配對只開非上次那顆計時、原廠與 Open8030 兩模式各測 candidates 接受度。異常退回 r59/r58/r23；r61 明言勿退 r60 判連線（同受 SD 問題影響）。

## lou-base r61（2026-12-15）配對清單重載
- **目的**：SD 遲掛載時救回配對清單。
- **原因**：r60 log 判讀如上——SD 未掛載、配對清單空。
- **解法**：① runtime：`peers_` 空時每 5 秒重讀配對檔（`/var/lib/kestrel/peer` 與 `/mnt/sd/fpvos/kestrel/peer`）及設定 sky_ 條目，出現即採用（BB_SET_AP_MAC 命名第一顆、`push_candidates("reload")` 送清單）。② S46 遲掛載 watcher：SD 未掛載時背景 2 分鐘每 5 秒重試掛載，成功後 relink `/var/lib/kestrel` 到 SD 狀態。r60 統一搜尋與 8 秒 fallback 保留；kernel/DTB/radio 不變。
- **實機結果**：r62 記載實機回報（2026-12-15 13:10）：「依然連不上，但兩邊 bind 後就可以；飛機斷電再重連約 10 秒，兩台都一樣；眼鏡重開機後又是一樣狀況（需再 bind）」。
- **狀態**：已實測未解決（重載只能採用已存在於 SD 的清單，清單從未寫進 SD 就救不回）。
- **注意／回退**：先確認 SD 插好接觸正常；遲插測試無 SD 開機 2 分鐘內插 SD 應出現 `paired list reloaded`。異常退回 r59/r58/r23。

## lou-base r62（2026-12-15）配對清單內部持久化
- **目的**：配對不依賴 SD，鏡像到內部 NAND。
- **原因**：配對未跨眼鏡重開保留。清單寫 `/var/lib/kestrel/peer`，而 `/var/lib/kestrel` 是 S46 開機決定的 symlink：SD 有掛載才指 `/mnt/sd/fpvos/kestrel`，否則指暫存 `/run/kestrel-state`；r60 log 證明 SD 未掛載，bind 把 peer 寫進 tmp，同次開機內重連正常、眼鏡重開 tmp 清空只能再 bind。radio/頻道/天空端正常（bind 後立刻連、重連 10 秒、兩台一致）。附帶：SD 未掛載同時錄影不可用、設定暫存。
- **解法**：runtime（`radio/native_pairing.hpp`）：每次存清單除原路徑外鏡像一份到內部 NAND `/persist/fpvos/peer`（UBI，與 S43 radio-fw 同持久區）；載入時合併 `/persist/fpvos/peer`（開機建構與 r61 重載同一函式）；開機清單非空同步回寫兩處；log 新增 `paired list mirrored to /persist/fpvos/peer (N peers)`。只換 runtime。
- **實機結果**：r63 記載實機回報（2026-12-15 15:42，r62、無記憶卡）：bind 後關機重開不重連、狀況依舊；log `SD: no card`、`paired air units count=0`、無任何 mirror/persist 行。
- **狀態**：已實測失敗（/persist 從未掛載，見 r63）。
- **注意／回退**：異常退回 r61/r59/r58/r23。

## lou-base r63（2026-12-15）掛載內部 /persist
- **目的**：真正掛載 /persist，讓 r62 鏡像落地。
- **原因**：lou-base 從未掛載 `/persist`：rootfs 無 ubiattach/ubifs 掛載、`/persist` 目錄甚至不存在；r62 鏡像 `mkdir("/persist/fpvos")` 因父目錄不存在失敗、寫入失敗又靜默（只印成功），配對只存在 ramdisk/tmp 重開即失；S43 的 `/persist/fpvos/radio-fw` 旗標同樣一直是暫存。
- **解法**：① 新增 `S42cx10-persist`：以 MTD 名稱找 `fpv_data`，ubiattach 後掛 UBIFS 到 `/persist`（S43/S46 之前），絕不 format，失敗印阻擋原因並寫狀態檔。② runtime 鏡像失敗印 `paired list mirror FAILED ... errno mounted=`、載入印 `persist peer load: mounted= mirror_peers=`，狀態檔 `/run/kestrel-gnd/persist-status`。③ 螢幕配對列顯示 `PERSIST NOT MOUNTED` / `PEER MIRROR FAILED`。④ S46 遲掛載 watcher relink 後驗證 readlink 才印成功（Dot 重現誤報）。安裝工具 quiesce 已支援卸載 /persist＋分離 fpv_data UBI。
- **實機結果**：r64 記載使用者 2026-12-15 16:17 決定跳過 r63 實測、直接做 r64 上游模型。
- **狀態**：候選、未實機（被跳過）。
- **注意／回退**：判讀看 `cx10-persist: PERSIST OK`、`mirrored ... mounted=1`、`mirror_peers>=1`；螢幕顯示 PERSIST NOT MOUNTED 時 fetch log 看阻擋步驟。異常退回 r62/r59/r58/r23。

## lou-base r64（2026-12-15）上游單一副本配對保存
- **目的**：照上游 fpvOS next 模型，配對/設定單一權威副本存內部，不依賴 SD。
- **原因**：配對/設定原本存 SD、無 SD 退暫存 `/run` 重開即失（r59–r62 實機）；r62 雙副本鏡像合併有解除配對後舊副本復活風險，且 /persist 從未掛載鏡像實際寫 ramdisk。
- **解法**：① `/var/lib/kestrel` 直接 symlink 到 `/persist/fpvos/kestrel`（內部 fpv_data UBIFS），SD 只管錄影（`persistent` marker，遲插 watcher 只設 marker、不再 relink state、不合併 peer）。② `S42cx10-persist` 嚴格核對（上游 `S46kestrel-state-ubifs` 做法）：MTD 名稱 `fpv_data` 唯一＋大小 23068672（0x1600000）、EC header `UBI#` 才 attach、volume 以 sysfs mtd 對應查找（不假定 `ubi0_0`）、volume 名稱 `fpv_data`（實機 log 證實）、`ro_mode=0`、mount 後 `/proc/mounts` 驗證 rw ubifs；絕不 format/resize；設定檔 `/etc/default/kestrel-state` 同上游 Ascent VRX 值。③ runtime 拿掉鏡像合併，`load/save_native_peers` 只讀寫單一配對檔，log 印 `pairing load/save ... persist_mounted=`，螢幕顯示 `PERSIST NOT MOUNTED` / `PEER SAVE FAILED`；r61 空清單 5 秒重讀保留但只讀單一副本。④ 一次性種子：內部無 `receiver.conf`/`peer` 且 SD 有舊 state 時複製一次，之後內部權威、舊 SD peer 永不再合併；內部不可用時 RAM fallback 並明示暫存。⑤ kernel/DTB/radio 不變；S43 radio-fw 旗標改落已掛載 /persist 跨重開保留。
- **實機結果**：本檔未載；本範圍後續檔案未有明確確認句（40mhz-bench 寫「r64 配對確認後再跑」、r65 以 r64 為基底、r65b 載裝置仍 r64），故依原文列候選待確認，不推定。
- **狀態**：候選（設計目標：無 SD 可連、換卡不影響配對，未實機確認前僅為目標）。
- **注意／回退**：刷後可無 SD、bind 一次、關機重開不 bind 應自動連約 10 秒，log 應有 `PERSIST OK (fpv_data mtd… ubifs)`、`settings and pairing saved in internal storage`、`count>=1`；解除配對後冷啟不應復活。異常退回 r63/r59/r58/r23。

## lou-base r65（2026-12-15）bw_auto 自動升頻
- **目的**：Open8030 模式自動升 40MHz（使用者 2026-12-15 18:28 決定「直接照 fpvOS 改」）。
- **原因**：選單 Max Bandwidth=40 只是上限（runtime 送 SET 22 抬眼鏡 radio 上限、通知天空端 CAM_MAX_BW cap），不會主動升寬；lou config `bw_auto.enable=false`，停在 20MHz、碼率約 26Mbps 上限。40MHz bench 工具手動寫 gear 5 已實測升寬成功（bw=40MHz、link 34.51Mbps、MCS10），證明雙端能跑 40MHz，缺自動升寬驅動。
- **解法**：照上游 VRX Pro（`gnd-config.py` 對 VRX Pro/SteadyDigital 設 `bw_auto.enable=true`、range low 5/high 20 不變，靠 SET 22 cap 抬到 40 才升得上去，radio 依 SNR 自動升降寬、天空端跟隨）。CX10 只改 `lib/firmware/open8030.json` 一處 `bw_auto.enable: false -> true`；原廠 `bb_config_gnd.json`、kernel、DTB、runtime 不變（單一變數，r65 與 r64 rootfs 557 entry 只差 open8030.json 六個 byte，已逐檔比對）。上游同時換 MCS 表，r65 沒跟換（CX10 MCS 表是 lou/原廠回收值，先只開 bw_auto 避免兩變數難判讀）。
- **實機結果**：r65b 記載 r65 安裝兩次都在 quiesce 中止、未寫入 NAND，裝置仍 r64，故 r65 韌體本身未實機。
- **狀態**：候選、未實機確認（安裝先卡住，見 r65b）。
- **注意／回退**：雙端須 Open8030（原廠天空端無 40 路徑停 20 正常）；Max Bandwidth=40（不能 AUTO，AUTO 不送 SET 22）、Max Bitrate 手動 25–40（AUTO 上限 20Mbps）；合法頻道近距離強訊號應自行升 bw=40、碼率>26，弱訊號降回 20/10/5，切換約 0.7s 無畫面正常。40MHz 佔頻倍增、功率譜密度降約 3dB，距離/抗干擾下降，飛行用合法頻道與功率。異常退回 r64（配對保存不受影響）。

## lou-base r65b（2026-12-15）安裝器 quiesce 修復
- **目的**：修 r65 安裝器 quiesce 中止，讓 r65 韌體能寫入。
- **原因**：r65 安裝兩次都在 quiesce 中止、未寫 NAND、裝置仍 r64。r64 的 S42/S46 非 start 路徑直接 exit 0 不卸載，安裝器預期 S46 stop 卸 /persist，驗證失敗安全中止；r64 起後續安裝都會卡同一步。
- **解法**：安裝器 quiesce 改為停 kestrel → 卸 /opt/kestrel → sync 後直接 `umount /persist`（乾淨卸載、無 force/lazy，卸不掉即中止不寫入）→ sync → 停 SD → ubidetach fpv_data → sync，不依賴 S46 stop。韌體與 r65 相同（bw_auto，.fwu SHA-256 同 r65）。
- **實機結果**：檔案未載；go vet/test 中英 PASS。
- **狀態**：候選、未實機。
- **注意／回退**：眼鏡當時 kestrel 已停，重開機恢復 r64 後再跑 r65b。判讀同 r65（雙端 Open8030、Max Bandwidth=40、Max Bitrate 25–40、合法頻道近距離自行升 bw=40、碼率>26）。異常退 r64/r23。

## lou-base r66（2026-12-15）HUD 統計 Stats
- **目的**：backport 上游 Stats 畫面到 CX10 現有選單模型。
- **原因**：上游 73a812c 把 VRX Pro Stats 搬到 AR9311（HUD > Stats），但靠 ui/ui_lvgl 新選單模型，我們 ac54934 沒有、無法 cherry-pick，故獨立 backport 子集到現有 LVGL 頁面模型。
- **解法**：HUD 選單新增「統計」列（新字串全過 CJK 字形子集檢查，缺字「下切換窗」已避開）：延遲 p50/p99、鏈路/影像碼率 3 分鐘歷史柱狀（250ms 取樣）、MCS/實際頻寬/頻道/功率列，上下切換 2s/5s/10s/60s/180s 時間窗，BACK 關閉，解鎖自動關閉；Refresh Sync stub 顯示 `--`（LEAD 項目 4 未移植）。基底 r65b（配對+bw_auto 保留），kernel/DTB/radio 不變。
- **實機結果**：檔案未載；go vet/test 中英 PASS。
- **狀態**：候選、未實機。
- **注意／回退**：判讀 HUD > 統計開啟、連線時延遲/碼率/MCS/頻寬有值、上下切換時間窗、BACK 關閉。異常退 r65b/r64。

## lou-base r67（2026-12-15）Open8030 v0.3.0
- **目的**：追上游項目 5 先交付，Open8030 radio 韌體升 v0.3.0。
- **原因**：現行 open8030 pin 6efc12c 在 gehee 分支側，mh1412 v0.3.0（spectator 接收模式）在另一側，main 合併點 82d8018；兩者 diff 僅 spectator（rf_device/main/ar_frame＋文件）與 P1 profile 改名，config schema 不變。
- **解法**：先辨識 lou blob：ascent-vrx.c profile＋`-DAR_FACTORY_OPTIONAL` @6efc12c byte-for-byte 命中；同 profile/flag @82d8018 重建 open8030.img（147456 bytes），只換 img+version，open8030.json（PA power_calibration、bw_auto=true、MCS 表）原封保留，kernel/DTB/runtime 不變。天空端 AP 不需同步（spectator 是 DEV 接收側、AP 上下文拒絕）；選單無 spectator UI、功能 inert。
- **實機結果**：本檔未載；go vet/test 中英 PASS。並行分析：zh rebase 到 bd1f6e4 高風險（上游 ui/ui_lvgl 搬家＋介面重定義，zh 選單需重新落點；完整 Stats 需 ascent_main 新增 latency/flip/resend 餵料），建議凍結 r66/r67 fallback 先搬家編譯走查再接 Stats。
- **狀態**：候選、未實機（依本檔）。
- **注意／回退**：判讀 bench 雙端 Open8030 連線、配對保留、bw_auto 升 40、原廠模式不受影響。異常退 r66/r65b。

## PC HUD 合成工具 pc-hud-compose（2026-12-14，含 v2/v3/v4）
- **目的**：使用者要求 PC 端把 HUD 燒進 FPV 錄影。
- **原因／先查原有功能**：fpvOS 上游與既有 PC 工具都沒有電腦端合成程式；HUD 資料錄在 telemetry sidecar（`<name>.mp4.telemetry.jsonl`，kestrel.telemetry v1），眼鏡端相簿匯出（r37–r39）是唯一既有合成路徑。本工具 PC 重用同一資料與 glyph atlas，不重造格式。
- **解法（初版）**：讀 sidecar snapshot/update、53x20 Betaflight OSD grid、`hud_v1` 左右 canopy panels；BF OSD 用眼鏡同一 glyph atlas（1536x864、28x43、gzip 內嵌）與 cell 幾何，左右 panels 用同一 canopy font atlas 平面排版（非透視逐像素複刻）；overlay RGBA pipe 給 ffmpeg 全幀合成，864p120 不抽幀不降解析度，overlay 上限 60Hz、eof_action=repeat；輸出 HEVC（libx265 crf18 veryfast、hvc1）`<name>_hud.mp4`，原檔不動。一鍵雙擊掃描所在資料夾含子資料夾所有有 telemetry 錄影，也可拖檔/資料夾；已存在輸出跳過（`-overwrite` 重做）；`-codec hevc_nvenc` 硬編。ffmpeg 先找 exe 旁/PATH，找不到自動下載 gyan.dev essentials 一次快取。
- **實機結果（初版）**：host 合成測試 PASS（1536x864@120、2 秒 HEVC＋合成 telemetry → 輸出 1536x864 HEVC 120fps 240 幀全幀、含 BF grid/panels/時鐘，批次重跑跳過）；VM libx265 veryfast 約 6.5 倍慢於實時。未實機錄影確認。
- **GUI 版（2026-12-14）**：改 Windows 原生視窗（純 Go Win32、免安裝單檔）：拖放/加入檔案資料夾多選、清單移除/清空、雙擊自動掃描預載、編碼器下拉（libx265/libx264/hevc_nvenc）、覆寫勾選、進度條＋狀態＋log、可取消（終止 ffmpeg、不完整成品不保留）；主控台批次保留 `-cli`。go vet/test PASS，未 Windows 實機確認。
- **v2（2026-12-14 00:38 實機回報「沒有回應」）**：原因① Go 主 goroutine 未鎖 OS thread，Win32 視窗屬建立它的 thread，訊息迴圈可能被搬到別 thread，GetMessageW 在錯誤 queue 永久阻塞；② 啟動預載在 UI thread 同步遞迴掃描 cwd＋exe 資料夾，掃完前訊息迴圈未開始，大資料夾凍結，cwd==exe 資料夾還掃兩次；③ log channel 滿時 log() 阻塞、UI thread 自己呼叫死結。解法：`runtime.LockOSThread()`；addPaths 改 goroutine 背景掃描、結果以 wmAppAdd 訊息回 UI；collect() 去重根目錄並跳過 .git/node_modules/$RECYCLE.BIN/System Volume Information；log() 非阻塞（滿了丟棄）、buffer 256→1024。版本命名 v2 避免下載舊檔。Windows 實機待確認。
- **v3（2026-12-14 00:44）ffmpeg 內嵌免下載**：原因 v2 首次自動下載約 119MB（訊息誤寫 30MB）、無進度、逾時 10 分鐘、失敗靜默重下載一次看起來像卡住。解法 ffmpeg 9.1 essentials `ffmpeg.exe` 壓縮 39MB 內嵌，首次合成解壓到 `%TEMP%\cx10-hud-compose\` 一次，免下載免安裝（ffprobe 非必須未內嵌，exe 46MB）；旁邊/PATH 已有 ffmpeg 優先，內嵌解壓失敗才下載（每 2 秒進度、30 秒無資料中止、取消可中止、只下載一次）。未 Windows 實機確認。注意 `assets/ffmpeg.exe.zip` 39MB 不應同步進 GitHub repo。
- **v4（2026-12-14 01:19 實機回報）版面對齊眼鏡＋BF OSD 預設關**：原因① PC 左右 panels 是自創平面底角方框（470px、逐行堆疊），非眼鏡 canopy 翼面版面，文字重疊位置不同；② BF OSD grid 無條件燒入，但眼鏡上是設定開關（bf_osd）使用者沒開，PC 成品多一層 BF OSD（FIREFLY/ON 計時/電壓/溫度等）與 canopy 重疊。解法 canopy 版面 1:1 移植眼鏡原始碼（canopy.go：frame/project/text_quad 幾何 1200x620、0.26rad 翼面 yaw、3.4° slant；panel 組成 wedge/rail/CELL/SAG 與 RC RSSI/VIDEO 分段軌/各列座標字級；perspective_text homography 透視扭曲；wedge alpha mask；hud_theme 五主題色；時鐘/status 對齊）；BF OSD 改預設關（GUI 勾選「包含 Betaflight OSD（眼鏡上預設不顯示）」、主控台 `-bf` 才燒入）；回歸測試 BF 關時上緣零像素、panels 左右下角、中央下緣無重疊，host 預覽圖目視確認與眼鏡一致。
- **狀態**：v4 候選、未 Windows 實機確認；舊版 v3 不要再用（版面錯誤）。
- **注意／回退**：SD 錄影複製到 PC 須連同 `.mp4.telemetry.jsonl` 一起複製（無 sidecar 無 HUD 資料）；成品 `*_hud.mp4` 原檔保留。

## 天空端音頻 phase0（2026-12-15）
- **目的**：Open8030 天空端音頻整合前置探測（唯讀），確認 Lite+ 音訊驅動/節點狀態。
- **原因／重要修正**：原計畫前提「原廠送 AAC fmt2」已被 r57/r58 推翻：實際 fmt3=G.726LE 24kbps、8kHz mono、LSB-first（stock `AV_CODEC_ID_ADPCM_G726LE` 0x11023）；天空端照 fmt3 送、地面 r58 直接可解，不需 AAC 編碼器。封包規格 port2 com-msg type6、8-byte header `[6, 0x10, 3, seq&0x3f, pts_ms LE32]`＋payload，512 samples=192 bytes/包、64ms/包、約 15.6 包/秒、24kbps（r57 實測 1090 包、516 AAC 幀、offset 47ms 吻合）。地面 r58 已實機確認原廠天空端錄影聲音正確。
- **解法**：交付 `cx10-air-audio-probe.exe` 中英，唯讀、無 YES/y、不寫入裝置；go vet/test PASS。
- **實機結果**：phase1 記載 phase0 log（`cx10-air-audio-probe-20261215-013307.log`）證實自動切網路模式成功、SSH 成功、`/dev/ai` `/dev/aenc` `/dev/acodec` `/dev/aio` `/dev/ab` 節點存在、ot_ai/aenc/acodec/aio 模組檔在機上；出貨 `libss_mpi.so` 是子集、無 `ss_mpi_ai_*` 符號。
- **狀態**：探測目的達成；phase0 本身候選未實機確認的記載已被 phase1 log 更新。
- **注意／回退**：唯讀零風險。判讀分支：節點存在＋ot_a* 已載入→phase1；node 不存在→查載入器（模組可由 start.sh 補 insmod）；MPI 符號預期 NOT found→phase1 走完整 SDK 庫或自寫 AI shim＋軟體 G.726LE。MPI 庫版本須與機上 ot_*.ko 同 SDK build（B051），不符不用。後續 phase1 mic 擷取、phase2 cmd43＋傳送、phase3 Open8030 錄影同步/漂移。

## 天空端音頻 phase1（2026-12-15）麥克風擷取驗證
- **目的**：驗證 Lite+ 麥克風 PCM 擷取路徑（8kHz mono，說話/敲擊可辨識）。
- **原因**：phase0 證實節點/模組存在，但出貨 libss_mpi.so 無 AI 符號無法直接呼叫 MPI；天空端只需 PCM 採集＋軟體 G.726LE 編碼，不需 AENC/AAC。
- **解法**：從原廠映像提取 `ar_ldyhs_sky` 逆向 AI ioctl（報告 `analysis/ascent-air/audio-phase1/REPORT.md`、shim `ai_pcm_shim.c`）：audio_init `/dev/ab` ioctl `0x7307`、`/dev/sys` `0x5924`；`/dev/ai` bind `0x40045a00`、set_dev_attr `0x40285a01`（原廠值 `{8000,1,0,0,0,5,1024,1,1,0}`）、enable `0x5a03`、get_pool_id `0x80045a05`、AB pool info `0xc0287309`＋MMZ mmap；acodec cfg reset `0x4100`、fs `0xc0044101`=1（8kHz）、input_mode `0xc0044102`=2、mic vol `0xc0044103`=30；direct get_frame `0xc0785a08`（VQE-bypass 正式路徑）、release `0x40705a09`；鏡像原廠順序 init 後 ai_disable、enable 時 re-enable＋enable_chn。shim ARM32 靜態編譯嵌入一鍵工具：自動切網路模式→SSH 上傳 `/tmp/ai_pcm`→錄 10 秒→分段 base64 下載 PCM（SSH 截斷防護）→包 WAV＋RMS/peak 判讀，無 YES/y。
- **實機結果**：phase2 記載「phase1 擷取成立（RMS 242、peak 7758、wav 可辨識）：Lite+ 麥克風 PCM 路徑通」。
- **狀態**：**實機確認**（擷取成立）。
- **注意／回退**：判讀 RMS>50 且 peak>500＝成立；frame len 預期 2048B（1024 samples）未證不要預設。只寫 `/tmp` 不改韌體，異常重開天空端還原；audio_exit 可能拆共用狀態，standalone 可接受、嵌入 kestrel-air 再評估。

## 天空端音頻 phase2（2026-12-15，含 v3 修復）kestrel-air 音頻傳送
- **目的**：fpvOS 天空端在 Open8030 模式送 fmt3 音頻，讓地面 r58 可錄。
- **原因**：phase1 擷取成立；kestrel-air 原本完全沒做音頻，cmd43（0x2b）只有 log stub，地面 r58 在 Open8030 模式錄不到聲音（原廠＋STOCK 已可錄）。
- **解法**：修補 kestrel-air（上游 pin `e075f6e8`）：`src/audio/audio.c` cmd43 啟用時開 AI 擷取執行緒（ioctl 照 phase1 路徑：input_mode=2、vol=30、8kHz mono、direct get_frame），停用/錯誤照原廠順序拆解，Lite（無麥克風）忽略；`src/audio/g726_enc.h` 軟體 G.726 24kbps 編碼器、狀態更新與地面 r58 解碼器逐式鏡像、LSB-first 打包，host 編碼→r58 解碼 SNR 31.4dB、512 samples=192 bytes；封包照原廠 fmt3（port2 type6、header `[6,0x10,3,seq&0x3f,pts_ms LE]`＋192 bytes、64ms 一包，經 `ground_send`，pts 以樣本計數推進單調無漂移累積）；預設關，沒收到 cmd43 enable 不開 AI 不送封包。一鍵部署工具中英：自動切網路→SSH 身分檢查（board type 472 才寫）→上傳驗 SHA-256→原版備份 `/usrdata/fpv/air/kestrel-air.orig-phase2`（只備份一次不覆寫）→原子替換＋sync→重開機→SSH 驗證程序，無 YES/y。
- **實機結果（v1/v2 失敗）**：v3 修復段記載 v1/v2 部署後天空端連不上。部署 binary 是 hard-float（interpreter `/lib/ld-musl-armhf.so.1`、VFP register arguments），但 Lite+ 原版 softfp（`/lib/ld-musl-arm.so.1`、NEON/VFPv4、無 VFP args）；裝置無 armhf loader，kestrel-air exec 不起來，影像與 USB 網路 gadget 一起起不來，與音頻路徑無關（cmd43 未啟用前就死）。原版已用 rollback v2 退回並確認有畫面。
- **解法（v3，2026-12-15 凌晨）**：softfp 重新交叉編譯（arm-linux-musleabi sysroot、`-mcpu=cortex-a7 -mfpu=neon-vfpv4 -mfloat-abi=softfp`、interpreter `/lib/ld-musl-arm.so.1`），ELF 屬性與原版一致、NEEDED 相同、未定義符號全可在 vendor libs＋libc 解析（僅 weak TM clone 除外），新 binary 124,972 bytes。防再犯：deploy v3 上傳 `/tmp` 後先試跑 `--help`（走 loader＋全部 vendor libs BIND_NOW、不碰相機管線），`TRIAL-RC=0` 才替換；試跑失敗中止不動現行 binary。
- **狀態**：v3 候選、未實機確認（本檔）；v1/v2 已實測失敗並 rollback 確認恢復。
- **注意／回退**：退回工具加 `-rollback`，或 SSH `cp /usrdata/fpv/air/kestrel-air.orig-phase2 /usrdata/fpv/air/kestrel-air && sync && reboot`；最壞無畫面仍可 USB serial 刷機模式重刷 fpvOS 映像，備份/部署不碰 kernel/DTB/radio/GPT。替換的是天空端應用本體，不相容會無影像（run-kestrel-air.sh 崩潰重開上限 3 次後停 serial 可刷狀態）；部署前確認 bench 環境、不要裝機飛行測試。判讀：眼鏡 r58 切 Open8030、錄音 ON 錄 30 秒，地面 log `fmt3≈秒數/0.064`、`aac_frames≈秒數/0.128`、SD 檔可辨識大致同步；port2_pkts=0 查天空端 `/tmp/air.log` 的 `audio:` 行。

## 天空端音頻部署工具 v7（2026-12-15，phase2-v7）
- **目的**：修 v6 部署成功卻誤報失敗。
- **原因**：v6 一次部署中裝置上音頻版 kestrel-air 大小（124972 bytes）與 md5 都與預期吻合、部署本體正確落地，但備份檔大小 SSH 讀取連續 10 次回空白（USB gadget SSH 輸出截斷/空白已知現象），v6 把「備份大小讀不到」當失敗條件，誤報「deploy not confirmed」。該台已部署成功不需要重跑。
- **解法**：部署判定只看本體 size **且** md5 都吻合才成功，任一不符或重試後仍讀不到維持失敗、不盲目重跑寫入；備份大小讀不到（空白或 0）改警告、不擋已驗證部署、繼續重開機，警告提醒 rollback 前先確認備份存在；備份 `wc -c` 失敗先用 `ls -l` 解析備援讀一次（哨兵字串與空白重試），讀得到以該值為準不發警告。中英同步、版號 `phase2-v7`、不覆蓋 v6。
- **實機結果**：go vet/test 中英通過（測試涵蓋 size+md5 吻合＋備份空白→成功＋警告、不符/讀不到→失敗、備份存在→成功無警告、`ls -l` 解析含備份不存在與誤認本體行）；兩 exe 為 PE32+ x86-64 含 phase2-v7 與警告文案。尚未在天空端實際跑過 v7。
- **狀態**：候選、未實機確認。
- **注意／回退**：下次部署或退回以 log 判讀；備份警告出現時 rollback 前先確認備份存在。

## 天空端一鍵刷 fpvOS air-flash-one-click（2026-12-15）
- **目的**：Lite/Lite+ 原廠天空端一鍵刷 fpvOS，自動偵測版本免選。
- **原因**：原廠版本 18.21.10/17/18 需對應映像，手動選易錯。
- **解法**：`cx10-air-flash.exe` 中英：自動偵測 Lite/Lite+ USB serial（VID/PID 候選＋cmd60 身分驗證）；讀原廠版本自動判斷 18.21.10/17/18，內嵌 fpvOS beta1 映像只改 ASW 版本 byte（0x10）對應版本（17/18 映像 SHA-256 與先前實機刷過的降版映像逐 byte 相同）；已是 fpvOS（detail normal/bridge/clean RAM mode）直接拒寫，未知版本/身分不符拒寫；流程 cmd3 clean 重開進更新模式→身分/版本再驗證→cmd114/115/116/117 傳檔（MD5、每 chunk ack 計數驗證、不重送 data chunk）→cmd118 寫入進度→重開後 cmd60 驗證韌體名。參數 `-port COMx`、`-wait 秒`、`-dry-run` 只偵測不寫入。
- **實機結果**：檔案未載。
- **狀態**：候選、未實機確認（未在原廠天空端實刷驗證）。
- **注意／回退**：刷機中勿斷電勿拔線，失敗 log 回傳判讀；退回原廠用 fpvOS Flasher Switch to stock firmware 或重刷原廠映像。

## 40MHz bench 工具（2026-12-15）
- **目的**：免重刷手動升寬驗證 40MHz 是否可跑、碼率能否破 26Mbps。
- **原因**：碼率最高約 26Mbps 是 20MHz 上限；眼鏡 SET 22 與天空端 CAM_MAX_BW 都只是上限，兩端主動升寬預設關；runtime 有實驗介面 `/tmp/bw.req` 可免重刷切 gear。
- **解法**：`cx10-40mhz-bench.exe` 中英：SSH 眼鏡 preflight（型號 CX10/F401/Goggles L、近期 link stats、caps 行，缺一拒絕不寫入）→寫 `echo 5 > /tmp/bw.req`（gear 5=40MHz）→監控 log `bandwidth gear`/`bw=`/`link=`/`video=` 約 20 秒→判讀存單一 log。go vet/test 中英 PASS、`-h` 無副作用。
- **實機結果**：本檔當下候選未實機；r65 記載「40MHz bench 工具手動寫 gear 5 已實測升寬成功（bw=40 MHz、link 34.51 Mbps、MCS10）」，證明雙端硬體/韌體能跑 40MHz。
- **狀態**：bench 升寬**實機確認**（34.51Mbps/MCS10）；自動升寬（r65 bw_auto）仍候選。
- **注意／回退**：使用前提 r64 配對確認後再跑；雙端 Open8030 連上、Max Bandwidth=40（不能 AUTO）、Max Bitrate 手動 25–40、FIXED 合法頻道低功率近距離 bench 不飛行。成功標準 40MHz 保持且 link/video>26Mbps、錄 60 秒不掉鏈才算穩定（40Mbps 可能到不了滿，上游註解 MCS10 約 34.5Mbps）。切換約 0.7 秒無畫面正常；3 秒沒新畫面 runtime 自動退回舊 gear（程式初始記錄 gear 2=5MHz、不一定 20MHz），等升回 20 再判讀，必要時重開眼鏡；重開機即失效不保存。原廠天空端忽略升寬、無 40 路徑。

## 120fps 卡頓診斷＋螢幕校準路徑（2026-12-15，含 2026-12-16 v2 與判讀）
- **目的**：一鍵唯讀診斷 120fps 卡頓分流，並評估 CX10 無 EDID 的螢幕校準路徑與最新天空端差異。
- **解法（診斷工具 v1）**：`cx10-120fps-diag.exe` 中英，唯讀 SSH 不寫入：型號、display_lock 設定、screen lock/pacing 行、監控 30 秒 pacing 計數（held dropped/replaced/late）、link 統計 delta（lost/damaged/resent/stalled、video/link/SNR/MCS/bw）、Stats/latency/spacing 行、diag tail，單一 log＋自動判讀分流（無 pacing 行／鏈路解碼掉幀／late 偏高／replaced 偏高／pacing 乾淨偏 frame spacing 相位）。用法 r72、刷新同步 OFF、864p120 或 1080p120 連上、USB 連 PC 雙擊、監控期間緩慢移動鏡頭。
- **螢幕校準路徑（CX10 無 EDID）**：上游校準逐模式試 1080p60/50、720p120/100/60/50＋FOLLOW trim 步，結果存 screen_cal_ok/no/conv_<EDID ID>、screen_cal_sync_<ID>（kFollowOk bit），FOLLOW 只在校準看過才提供、LEAD 需模式與相機同步、AUTO 依 follow_ok 選 FOLLOW/LEAD。CX10 擋點：校準入口 screen.empty() 直接拒絕（"no EDID ID: nothing found could be kept"），ScreenProfile id 空時不讀不寫、follow_ok 永遠 false。能否寫死：可以，面板固定正適合；比照 r72 sync_screen="cx10-f401" 用固定 ID、預置 profile（ok=1080p60 等實際面板模式、sync 不設 kFollowOk）。注意 FOLLOW 是 trim pixel clock、CX10 上曾造成失鎖（r21），寫死絕不能設 follow_ok、校準 FOLLOW 步也應跳過（can_follow 可能回 true 需擋）。寫死主要解鎖 Calibrate 入口、DONE 顯示、LEAD/AUTO 判定有依據，不會直接修 120 卡頓。建議先跑診斷分流再決定。
- **最新天空端 image 差異（上游 next 2685b58）**：kestrel-air pin e075f6e8→523cff1 只有 2 commit、18 檔（P1 Air 720p100＋各模式 FOV、AR9311 strip 提前），Lite+ 音頻/cmd43/CAM_MAX_BW/camera lock 未動、音頻 patch 可直接重打；Open8030 pin 6efc12c→82d8018（r67 已用 v0.3.0 眼鏡 img，天空端 img 差異未逐項核對）；kestrel-gnd 73a812c（r72 基底）→8df31678 共 162 檔，與卡頓相關 94ab4ab「每刷新顯示最新幀、永不 in-order」（上游拿掉 held queue、理由 OFF 時貴一刷新約 60ms，與我們 cx10_pacing 方向相反值得 A/B）、9362ed6 LEAD 永遠提供＋短 TDD frame、bd78621 export HUD 移除。Rebase 追版是中型工程，先診斷分流再決定。
- **v2（2026-12-16）卡住修正**：實機 log `cx10-120fps-diag-20261216-001316.log` 卡在 refresh-sync setting 段：v1 用 `grep -ra 'display_lock'` 遞迴掃 `/persist/fpvos`、`/var/lib/kestrel`（symlink 到 persist）、`/mnt/sd/fpvos`，掃進 SD 錄影等大檔，且 SSH 無 timeout 無限等待。解法 display_lock 只查深度 2、256KiB 以下一般檔案（find 不跟 symlink、最多 40 檔）；kestrel log grep 先 `tail -n 3000`；每個 SSH 指令 12 秒硬 timeout、逾時關 session 最多重試 1 次、該段失敗也繼續跑完判讀。go vet/test PASS。候選未實機確認（當下）。
- **diag v2 實機判讀（2026-12-16 00:18 log）**：log 跑完未卡；`display_lock_cx10-f401: 0` 證明刷新同步 OFF、pacing 2:1 in-order 啟用。監控期 held dropped 約 302–305/5s（120→60 隔幀丟棄、預期量）、replaced 0，但 late 192–253/5s 偏高（早期歷史段 late 僅 1–59、監控期明顯惡化），screen lock 在 newest-first 與 in-order 間翻轉。鏈路/解碼乾淨：lost/damaged/resent/stalled delta 全 0、MCS6、bw 20MHz、link 12.93Mbps、video 約 7.5Mbps、SNR 15.5–16.4dB、freq 5839，v4l2 decoded dropped=0、queue_overflows=0、peak_wait 16.9ms，不是空口或解碼掉幀。延遲抖動 capture->all slices p50 約 17.3–17.8ms、p99 24–27ms、抖動約 7–9ms 接近一個 120fps 幀間隔，幀到達相位漂移造成 late 翻轉與卡頓感吻合。分流結論：相機/面板相位問題、非鏈路。注意工具判讀混入監控前歷史（Dot 已指出），以監控期段落為準。
- **LEAD 對照判讀（2026-12-16 00:22，diag v2 002201 vs OFF 001838）**：LEAD 生效證據 `display_lock_cx10-f401: 4`、`menu: refresh sync AUTO`、`screen lock: Refresh Sync LEAD`（AUTO 未校準時選 LEAD 為執行模式；天空端是否接受相位控制未證明）。監控期 LEAD `held dropped 0, replaced 301–305, late 111–187/5s`（平均約 140），OFF `held dropped 302–305, replaced 0, late 192–253/5s`（平均約 214），late 樣本降約三分之一但仍偏高。注意（Dot 核對）`late` 是 `lock_late_` slack 偏離中位值的幀樣本、不是實際晚翻轉/漏 VBlank 數；LEAD 在 2:1 停用自訂 in-order（replaced 約 303 即 newest-first）同時牽涉相機同步，此 A/B 不能單獨歸因 LEAD 相位對齊。鏈路/解碼仍乾淨（delta 0、MCS6、bw 20MHz、link 12.93Mbps、video 約 6.1–7.1Mbps、SNR 15.7–16.2dB），capture->all slices p50 約 17.5–18.1ms、p99 約 22.8–29.8ms 與 OFF 相近。結論 LEAD late 較少但未根治，下一步需實際呈現間隔/漏 VBlank 數據（Stats frame spacing）與體感對照，再決定固定 cx10-f401 profile 或追上游 94ab4ab newest-first；先不改 profile/刷機證明。
- **狀態**：診斷工具 v2 已實機跑完並產出判讀；卡頓根因分流為相位問題、未根治；校準寫死與追上游皆未做（建議階段）。

---

# 里程碑根因彙整

## 1. 連線慢＝殭屍 peer 輪換（r40–r46，確認）
- 現象：出畫面 14–44 秒波動，暖重啟（只重開飛機 43/39/44）比冷開機更慢。
- 排除：auto_band 3/0/0 vs 原廠 10/3/10（r43 無改善）、re-handshake 冷卻加速（r41 35/37/36 更差撤除）、積極掃描節拍（r40 仍約 20 秒）。
- 根因（r44 diag log 證實）：配對清單 6 peer、正確天空端 peer 0、其餘 5 個殭屍 peer；未連線每 peer 固定試 8 秒（kTryMs=8000）才輪換，最壞等 5×8=40 秒；輪回 peer 0 後 0.42 秒 linked、handshake 2.52 秒，飛機早已就緒純等輪換。
- 修法：r45 輪換 8s→3s＋上次連上 peer 優先（實測大多 20 秒內）；r46 再縮 1 秒（使用者決定，0.5 秒貼邊不用），實測快很多、連線問題解決、約 10 秒。r60 統一 peer search（BB_SET_CANDIDATES 全清單交 radio）為上游式根治方向，但當時因配對清單空未驗證到，保留 8 秒 fallback 退回 r46 輪換。

## 2. 開機慢＝i2c resets deferred probe（r47–r51，確認）
- 現象：開機到按鍵反應 26–27 秒。
- 分段（r47/r48 log）：rcS uptime 9.46 秒才開始（U-Boot+kernel），init 13.26 秒結束、kestrel 13.16 秒啟動，S44 radio 1.87 秒、S45 panel 0.64 秒；/dev/i2c-1 與 i2c-4 同在 uptime 23.66 秒才出現（晚約 10.1 秒），panel ADC 14.51 秒起 unavailable，按鍵在 i2c 前不可能反應。
- 排除：module 晚載入（built-in）、mdev 節點晚（sysfs 與 /dev 同時出現）、DTB bootargs 加 deferred_probe_timeout=1（r49：U-Boot 覆寫 chosen/bootargs、`/proc/cmdline` 無此參數）、userspace drivers_probe 觸發（r50：23 次無效、sysfs param 不存在，依賴真的未就緒）。改 U-Boot env 與 patch kernel 皆評估否決（變磚/不安全）。
- 根因（r51 單變數證實）：lou DTB i2c@1202000/1208000 帶 `resets=<reset-controller 0x11/0x14>`，stock DTB 無 resets；reset 依賴未滿足使整批 deferred probe 延遲約 10 秒。移除 resets 對齊 stock 後 i2c uptime 13.31 秒出現、冷開機到按鍵反應約 18 秒（原 27 秒），實機確認。

## 3. 時鐘重置＝PCF8563 外部 RTC（r52–r56，確認）
- 現象：時鐘每次開機重置、關機不走時。
- 彎路：lou kernel 未開 CONFIG_RTC_CLASS 無 /dev/rtc0；r52 devmem 直讀 SoC RTC COUNT＋SD 保存，因系統 epoch 約 13（1970、選單只設時分）被 `valid()` epoch>2020 擋下從未保存（`rtc=0 saved=none sys=13`）；r53 改存時分秒 tod 還原成立但 `rtc_now=0` 關機不走；r54 五種 SoC RTC 寫法（LOAD/INIT+LOAD/直寫 COUNT/CTRL=0+LOAD/MASK+LOAD）皆 `method=none`、COUNT 恆 0。
- 根因（r55）：原廠根本不用 SoC RTC——stock `ar_ldy_gnd` 含 `rtc_pcf8563.c`，CX10（board 401）走 `/dev/i2c-1` slave 0x51 的 PCF8563（與按鍵 ADC 0x54 同 bus、板上有備援電池）；SoC RTC 32.768kHz 域沒在跑，r52–r54 敲錯顆。r55 探測 `ack=yes`、舊時間 10/28 15:52:49、但 `vl=1` 且寫入全 `busy-or-fail`。
- 第二層根因（r56）：寫入用 `flock -n /dev/i2c-1`，kestrel panel 長期持有 flock 永遠拿不到鎖、寫入從未送出。移除 flock（kernel i2c core 本來序列化、不同 slave 安全）＋回讀驗證＋VL 早寫後，r57 載 r56 已實機確認：`restored src=pcf8563`、`vl=0`、關機期間時間前進。

## 4. 配對不持久＝SD 依賴＋/persist 未掛載（r60–r64，設計完成、確認狀態見下）
- 現象：bind 後可連、飛機斷電重連約 10 秒，但眼鏡重開又需再 bind（r61/r62 實機原話）；r60 `paired air units count=0` 持續掃頻。
- 根因鏈：配對/設定存 SD `/mnt/sd/fpvos/kestrel`，`/var/lib/kestrel` symlink 由 S46 開機決定，SD 未掛載（`SD: no card; persistent storage unavailable`）退暫存 `/run/kestrel-state`，bind 寫進 tmp、重開清空。r61 重載救不了從未寫進 SD 的清單；r62 鏡像 `/persist/fpvos/peer` 因 lou-base 從未掛載 /persist（無 ubiattach/ubifs、目錄不存在）mkdir 失敗又靜默，實際寫 ramdisk；S43 radio-fw 旗標同樣一直暫存。
- 修法演進：r63 新增 S42 掛載 /persist＋失敗明示（螢幕 PERSIST NOT MOUNTED），但使用者跳過實測；r64 照上游單一副本模型：`/var/lib/kestrel` 直接 symlink 到 `/persist/fpvos/kestrel`（fpv_data UBIFS 嚴格核對名稱/大小 23068672/EC header/volume/ro_mode/mount 驗證、絕不 format），SD 只管錄影，一次性種子後內部權威、舊 SD peer 永不合併（避免解除配對復活），內部不可用 RAM fallback 明示。
- 狀態：本範圍檔案未載 r64 明確實機確認句（後續版以其為基底、bench 工具寫「r64 配對確認後再跑」），依原文列候選待確認；判讀標準為無 SD bind 後重開不 bind 自動連約 10 秒、log `PERSIST OK`＋`count>=1`、解除配對不復活。

## 5. 雙模式音頻＝fmt3 G.726LE LSB-first（r42、r57、r58＋天空端 phase0–2，地面確認）
- 地面端：fpvOS 原本不接音訊鏈。r42 依 stock 逆向送 sky cmd 43（十進位 0x2B）enable、雙入口（port2 type6/port3 type2）接封包、DVR「錄音」開關預設關、pts offset 對齊/補靜音、空軌消失、匯出透傳。r57 實機封包全是 fmt3（port2_pkts=1090、fmt3=1090、offset_ms=47）但聲音全雜音，推翻「原廠送 fmt2 AAC」前提，證明路徑/cmd43/pts 都通。
- 根因（r58）：stock 解碼器 `avcodec_find_decoder(0x11023)`＝AV_CODEC_ID_ADPCM_G726LE，fmt3=G.726 24kbps（3 bit/sample）8kHz mono **LSB-first** 打包；r42–r57 用 MSB-first 拆包 code 全錯。改 LSB-first 後 r58 原廠天空端＋STOCK 錄影聲音正確，實機確認（phase0/phase2 載）。注意 32000 是 AAC 落檔位元率、勿改 G.726 為 32kbps。
- 天空端（Open8030 模式）：phase0 探測證實 /dev/ai 等節點存在但 libss_mpi.so 無 AI 符號；phase1 逆向原廠 AI ioctl 自寫 shim 擷取成立（RMS 242、peak 7758、wav 可辨識）；phase2 kestrel-air 加 cmd43 執行緒＋軟體 G.726LE 編碼（host SNR 31.4dB）送 fmt3，預設關。v1/v2 因 hard-float binary 在 softfp 裝置 exec 不起來連不上（與音頻無關）、rollback 確認恢復；v3 softfp 重編＋試跑 `--help` 才替換，候選未實機。deploy v7 修 SSH 截斷造成的誤報（備份大小讀不到改警告、判定只看本體 size+md5），候選未實機。

## 6. 40MHz bench（工具＋r65，bench 確認、自動升寬候選）
- 現象：碼率上限約 26Mbps＝20MHz 上限；選單 Max Bandwidth=40 與 SET 22/CAM_MAX_BW 都只是上限，兩端主動升寬預設關（`bw_auto.enable=false`）。
- bench 證明：工具 SSH preflight 後寫 `echo 5 > /tmp/bw.req`（gear 5=40MHz）監控 log，實測 bw=40MHz、link 34.51Mbps、MCS10（r65 載），雙端硬體/韌體能跑 40MHz；40Mbps 可能到不了滿（MCS10 約 34.5Mbps）。切換約 0.7s 無畫面、3 秒無新畫面自動退舊 gear、重開失效不保存；原廠天空端無 40 路徑。
- 自動化（r65）：照上游 VRX Pro 只改 open8030.json `bw_auto.enable: false->true`（range 5/20 不變、靠 SET 22 cap 抬 40，MCS 表未跟換保持單變數）；須 Max Bandwidth=40（非 AUTO）、Max Bitrate 手動 25–40、雙端 Open8030、合法頻道。r65 安裝卡 quiesce（r64 S42/S46 stop 不卸 /persist）由 r65b 修安裝器；bw_auto 自動升寬本身在本範圍檔案仍候選未實機。40MHz 功率譜密度降約 3dB、距離/抗干擾下降。

## 狀態總表（確認 vs 候選，依本範圍原文）
- **實機確認**：r46 連線解決（約 10 秒）、r51 開機約 18 秒、r56 PCF8563 時鐘、r58 原廠模式錄音聲音正確、phase1 天空端 mic 擷取、40MHz bench 升寬 34.51Mbps/MCS10、diag v2 跑完判讀（相位問題非鏈路）。
- **已實測失敗／撤除／推翻**：r41 重送加速、r43 auto_band 原廠值、r49 bootargs 參數（未生效）、r50 drivers_probe 觸發、r52/r54 SoC RTC 路徑、r57 fmt2 前提與 MSB-first 解包、r61 重載、r62 鏡像（/persist 未掛載）、phase2 v1/v2 hard-float、pc-hud v3 版面（勿用）。
- **部分成立**：r40 積極節拍保留但未達目標、r44/r48 診斷定位成立、r45 輪換 3 秒有效被 r46 取代、r53 tod 還原、r55 PCF8563 存在但寫入失敗、r57 音頻路徑通但雜音、r60 統一搜尋未驗證（清單空）、LEAD late 降約三分之一未根治。
- **候選未實機（本範圍原文）**：r39 匯出/字形修復、r42 錄音初版（後由 r58 取代確認）、r59 斷電誤觸修復、r63（跳過實測）、r64 配對單一副本、r65/r65b bw_auto 自動升寬、r66 Stats、r67 Open8030 v0.3.0、pc-hud v4、phase2 v3、deploy v7、air-flash 一鍵刷、120fps 校準寫死/追上游建議。

---
# CX10 版本記錄片段（之三）：lou-base／Rebase r68–r89 與 USB 直播系列

> 範圍：`~/workspace/fpvOS-ascent-goggles/UPDATE-*-lou-base-r68..r89`（含 r68b/c、r83-stream-audio、r84-web-player、r85、r86、r88、r89；r82 見 ios-replug-r82、r87 見 android-v9-r87）＋ USB 直播／Android v4–v11／iOS／Pad 5／864p60 probe+repair／frame-mode／nobeep／usb-stream 系列 UPDATE 文件，逐檔讀原文彙整。
> 狀態用語：**已確認**＝原文或後續文件有使用者實機回報；**候選**＝僅 host 驗證、未實機或未回報，不寫成完成。後續文件回報前一版結果者，註明出處。
> 通則：r68 起各版皆以 r67 `.fwu` 為基底、只換 runtime（r81 改 rootfs 一 byte、r85 起另加 watchdog），kernel/DTB/persist 配對/bw_auto/Open8030 v0.3.0 原封；r67 凍結為 fallback。安裝器中英雙版、go vet/test PASS 為各版共通 host 驗證，下文不逐版重述。

## 里程碑總覽

- **Rebase（r68–r76）**：runtime 基底由舊 ac54934 搬到上游 73a812c（新選單模型、完整 Stats）。r68 超分區上限未裝、r68b 按鍵全死、r68c 修按鍵後使用者確認正常（全英文）；r69–r75 逐項接回中文選單/說明、相簿 legacy HUD、眼鏡電壓、調整時間、字形全字檢查（r75 使用者確認「字符 OK」）；r76 雙模式錄影音頻接回並實機確認有聲音。至此 Rebase 主要功能大致對上 r67，仍缺：錄影編號（r77 候選）、radio_fw 顯示、persist 診斷、多選匯出與錄影延遲/防誤觸（使用者已刪除不做）。
- **卡頓 LEAD／pacing／HUD throttle（r72–r79）**：r72 修 Refresh Sync OFF 存不進去＋移植 cx10_pacing（2:1 in-order），實機卡頓略改善、與 LEAD 體感差不多；r73 固定校準 profile 讓 LEAD 有依據＋pacing newest A/B；r78 修 LEAD 在 60Hz 面板＋120fps 相機下從選單消失，使用者回報 LEAD 好一些、關 HUD 後卡頓幾乎沒有；r79 HUD/Betaflight OSD 飛行中節流至 10Hz（候選，其節流隨後續版延續，卡頓改善未單獨確認）。90/100/144fps 非整數倍 judder 為物理限制，不在此修。
- **USB 直播 PC（r80＋一鍵工具 v1–v4）**：r80 原始 H.265 over CDC-NCM（192.168.3.1:8080/stream.h265，SYSTEM > USB 直播預設 OFF、單一 viewer、無 HUD 無聲）。實機可播但延遲約 20 秒（裸流無時間戳、播放器假設 25fps 累積）；一鍵工具 v2 給幀率提示、v3 自動量測幀率＋低延遲參數，逐幀分析延遲約 0.5 秒。r83 新增 /stream.ts（TS 影音＋PTS），PC 一鍵 v4 改連 TS。
- **USB 直播 iPhone（app v1.0.1–1.0.3、r82–r86 網頁版）**：iOS 原生認 CDC-NCM（設定看得到乙太網路）；app 判準修正後直播＋同時錄影確認正常、錄影聲音後續亦確認；重插 USB 連不上（app 介面物件失效＋眼鏡死連線佔名額）→ r82 候選修兩邊。r84 網頁版（眼鏡 serve 播放頁＋fMP4/ManagedMediaSource，免側載）實機有畫面有聲音但約 10 秒卡住、重插乙太網路不回來；r85 watchdog 重綁 gadget＋播放頁追趕修正後，實機變成靜音延遲巨大、開聲音卡死；r86 修 fMP4 時間軸灌水與音訊軌錯位，候選未確認。
- **USB 直播 Android／Pad 5（r81、診斷、app v2–v11）**：Pad 5（4.14 世代 kernel）cdc_ncm 無 FLAG_ETHER、介面永遠 usbX 被 EthernetTracker 忽略，r81 改 host MAC 實機無效；診斷 APK 證實枚舉正常但 kernel 不建網路介面。改走 app 自己講 CDC-NCM（v2）實機可用、延遲正常；v3 加聲音後聲音正常但畫面卡第一幀，v4 卡 SYN、v5 畫面不見、v6 影像正常但音訊沒進來、v7 修音訊、v8 修重連黑閃迴圈後成為可播 fallback（偶爾卡、錄影更嚴重）；v9 接收/解碼分離＋r87 pool 複製後聲音正常但影像第一幀後丟幀，v10 順約 2 秒後越來越卡並重連循環，v11（render 上限/temporal 卸載）候選未確認。
- **864p60（probe v1–v3、repair、r88）**：零改韌體 probe 改 receiver.conf 驗天空端是否接受 1536x864@60；v1 有假成功路徑不可正式跑，v2 補安全門控，v3 修 preflight 誤拒。v3 實跑中途斷電留下 864@60 殘留使影像模式選單空白→ repair 工具修復（候選）；其後 probe v3 實機成功：天空端回報 1536x864@60、解碼約 59.2fps、還原 864p120 三項全過。r88 把 864p60 做成選單模式（僅 fpvOS 天空端出現），候選未確認選單切換。
- **PC 螢幕串流 r89**：反向串流，PC 桌面（gdigrab＋H.265）推到眼鏡取代 FPV 畫面（192.168.3.1:8081、SYSTEM > PC 螢幕預設 OFF、斷線自動回 FPV），預期延遲 0.15–0.4 秒級，候選未實機。

---

## 一、lou-base／Rebase r68–r79

### r68（2026-12-15）Rebase 階段 2 搬家編譯走查
- 來源：`UPDATE-2026-12-15-lou-base-r68.md`
- 目的/原因：r66 Stats 子集介面與上游完整版完全不同；使用者確認 r67 正常（19:27）後啟動 Rebase，runtime ac54934 → 上游 73a812c（ui/ui_lvgl 新選單、完整 Stats），英文原版，先確認新選單在 CX10 面板/按鍵上活著。中文與 CX10 專屬功能（雙模式音頻、時鐘、錄影延遲、相簿匯出、REC 切 radio）未接回，屬階段 3/4。
- 實機結果：**未安裝**——`.fwu` 22,265,591 bytes 超過 fpvos 分區上限 21,757,952 達 507,639 bytes，backend 寫入前拒絕（`NAND operation failed`），裝置仍是 r67、未寫入 NAND（見 r68b 文件）。
- 狀態：候選作廢，由 r68b 取代；**不要重跑 r68**。
- 注意/回退：異常退 r67。判讀原訂：背光後等 10–20 秒，英文新選單、按鍵、基本連線、完整 Stats。

### r68b（2026-12-15）r68 瘦身版
- 來源：`UPDATE-2026-12-15-lou-base-r68b.md`
- 目的/原因：修 r68 超限。打包腳本只查個別元件、安裝器只查 hash/board_id/kind，都沒查整包大小。
- 解法：runtime 移除未用 `ui/1280x720/` 資產（CX10 面板 1920x1080），runtime 9,080,832 → 7,733,248 bytes，整包 20,918,854（餘裕 839,098）；打包腳本加整包斷言（≤21,757,952 且 ≤21,600,000），安裝器 preflight 加 `checkFirmwareSize`（中英同步含單元測試）。
- 實機結果：刷入成功、進主畫面顯示 HD Ready，但**所有按鍵無反應**（見 r68c 文件）。
- 狀態：已實機、按鍵失效，不可作 fallback。
- 注意/回退：退 r67，不要退 r68b。

### r68c（2026-12-15）r68b 按鍵修復
- 來源：`UPDATE-2026-12-15-lou-base-r68c.md`
- 原因：上游 73a812c 無 gnd401（CX10）按鍵定義，`board_is` 只認 gnd485 與 steadydigital，CX10 compatible `caddx,ascent-f401` 落入 no front panel，前面板 ADC 從未開啟；畫面/連線本身正常。
- 解法：移植最小按鍵路徑——gnd401 namespace（ADC `/dev/i2c-1`、位址 0x54、原廠 8 鍵表 REC 400/ESC 600/Up 800/Left 1000/Right 1200/Ok 1400/Down 1600/MATCH 1800 mV，±89 mV 窗；不可用 VRX 表）、`open_gnd401()`（無 LINK GPIO、1800 mV MATCH 本身即 Link、蜂鳴器走上游 BoxBeeper）、ADC retry-open（200ms 重試）；host decode 測試 PASS。整包 20,920,194（餘裕 837,758）。
- 實機結果：**使用者確認正常，但全英文**（見 r69 文件）；相簿回放 HUD 不可用。
- 狀態：已確認（Rebase 基底成立）。
- 注意/回退：異常退 r67（不要退 r68b）。log 應見 `panel: ADC=ready LINK=n/a`。

### r69（2026-12-15）Rebase 階段 3/4：中文選單＋相簿 HUD
- 來源：`UPDATE-2026-12-15-lou-base-r69.md`
- 原因：r68c 全英文；舊錄影 hud_v1 為 pre-rebase panel 格式被上游 decode_data 拒絕，相簿 HUD 不可用；上游回放只接受與顯示管線同尺寸，864p 錄影被拒。
- 解法：中文選單（字形子集 328 字＋CJK 烤製＋font_atlas 上限放寬，翻譯 161 處；控制 ID 如 Video Mode/Max Bitrate/Strips 保持英文、顯示名中文，字形 missing 空）；hud_protocol 加 legacy fallback 映射舊格式；回放尺寸放寬至解碼器能力內。
- 未對上清單（文件明列）：雙模式音頻、解鎖錄影延遲可調+防誤觸（r59）、相簿 HUD 匯出多選/全選/原地取代、錄影編號檔名、電壓/GPS HUD 自訂、864p 選單細節。已對上：persist 配對、bw_auto、Open8030 v0.3.0、REC 長按切 radio、PCF8563 時鐘、完整 Stats、Record on Arm（上游版固定 3s 停）。
- 實機結果：後續 r70 文件顯示 HUD 無眼鏡電壓、調整時間未接回，即 r69 已上機使用；中文/相簿 HUD 本身未見單獨確認回報。
- 狀態：候選→已被後續版取代。
- 注意/回退：異常退 r67。

### r70（2026-12-15）眼鏡電壓＋調整時間
- 來源：`UPDATE-2026-12-15-lou-base-r70.md`
- 原因：上游 SupplyReader 只讀 BSP 指定 hwmon `ar9311_temp/in0_input`，CX10 DTB 無 vin-channel（啟用曾兩次黑屏），回傳 0，RX SUPPLY 不顯示；SYSTEM 小時/分鐘調整時間 Rebase 後未接回。
- 解法：移植 pre-rebase scheme B `cx10_vin_mv()`（/dev/mem 直讀 SAR ADC ch1、64 取樣去頭尾平均、ratio 預設 15216 可由 `/persist/fpvos/cx10-vin-ratio` 覆寫），僅 SupplyReader 回 0 且 compatible 為 f401 時 fallback；電壓偏移選單照常套用。時間接回 clock_hour/clock_minute（立即生效、S47cx10-clock 同步寫 PCF8563）。
- 實機結果：使用者回報 r70 部分選項與說明仍英文（見 r71 文件），即已上機；電壓/時間本身未見單獨確認回報。
- 狀態：候選→已被後續版取代。
- 注意/回退：異常退 r67（r69 電壓/時間缺，勿當此項 fallback）。

### r71（2026-12-15）選項與說明中文化
- 來源：`UPDATE-2026-12-15-lou-base-r71.md`
- 原因：r69 只譯選單名稱與部分說明，help 長文、選項值、子頁面多數未譯。文件附完整殘留英文檢查清單（HUD/警示/顯示/系統/影像/無線電/DVR/資訊/其他）。
- 解法：清單全部翻譯接回，控制 ID 不變；保留英文慣例/專有名詞（OFF/ON/AUTO/FIXED、HUD、DVR、MSP、MCS、Betaflight、Open8030、STOCK、LEAD/FOLLOW、Stats/HUD 標籤）。字形子集 328 → 558 字，missing 空。
- 實機結果：使用者回報 r71 除 720p60/1080p60 外其他解析度卡、120fps 也卡，想改 Refresh Sync OFF 驗證卻跳回 AUTO（見 r72 文件），即已上機。
- 狀態：候選→已被後續版取代。
- 注意/回退：異常退 r67。

### r72（2026-12-15）刷新同步 OFF 保存＋cx10 pacing
- 來源：`UPDATE-2026-12-15-lou-base-r72.md`
- 原因：(1) CX10 內建 BT.1120 面板無 EDID ID，上游 `saved_sync()` 在 screen 為空時固定回 AUTO、apply 只在 screen 非空時保存，OFF 永遠存不進去。(2) 上游 ar9311_screen 在 2:1（120→60）直接 newest-first，相機/面板時鐘漂移就重複＋丟幀交替；pre-rebase r21/r22 的 cx10_pacing 未移植。
- 解法：無 EDID 時 Refresh Sync 改固定鍵 `display_lock_cx10-f401` 保存，未保存過預設 OFF（LEAD/FOLLOW 在 CX10 未驗證）；螢幕校準仍拒絕。cx10_pacing 移植：trim 固定 0、clock lock 不啟動，ratio 2:1 且 OFF 時 held in-order queue（最多 2 張）均勻呈現隔幀，LEAD/AUTO 時 pacing 退讓；5 秒 `cx10 pacing [2:1]:` log 接回。
- 實機結果：120fps 卡頓**略改善、體感與 LEAD 差不多**（見 r73 文件）。
- 狀態：已上機、部分改善，非根治。
- 注意/回退：90/100/144 非整數倍 judder 為物理限制不在此修；異常退 r67。

### r73（2026-12-16）固定校準 profile＋pacing newest A/B
- 來源：`UPDATE-2026-12-16-lou-base-r73.md`
- 原因：gee_h 指出需最新天空端 image＋校準螢幕一次；CX10 無 EDID 校準入口被拒、profile 不讀不寫。上游 94ab4ab 改 newest-first（拿掉 in-order）與 cx10_pacing 方向相反，值得同版 A/B 而非整版追上游。
- 解法：無 EDID 時 screen 用固定 `cx10-f401` ID，Calibrate Screen 可跑（只試 1080p60/50）、結果存 `screen_cal_*_cx10-f401`；不設 kFollowOk（校準 FOLLOW 步跳過、can_follow 對 CX10 回 false），校準完成後 Refresh Sync 設 AUTO（無 follow_ok 時 AUTO 執行 LEAD）。pacing A/B：預設同 r72，`/tmp/cx10-pacing-newest` 存在時 OFF 也 newest-first，log 加 `newest-ab 0/1`，重開機失效。
- 實機結果：r74 文件顯示 r73 仍有說明英文、字形錯誤，即已上機；校準/pacing A/B 結果未見單獨回報（後續 r78 文件顯示 LEAD 選項消失問題仍在）。
- 已知缺口：錄影沒聲音（雙模式音頻未接回），排 r73 之後。
- 狀態：候選→已被後續版取代。
- 注意/回退：異常退 r67。

### r74（2026-12-16）全說明中文化＋字形補齊
- 來源：`UPDATE-2026-12-16-lou-base-r74.md`
- 原因：r73 仍有說明英文（螢幕校準全流程、保留模式提示、待機/配對、相簿/統計、技巧庫、頻道頁頁尾等）；使用者回報很多地方字形錯誤出現不正確符號——字形子集 558 字缺 29 字，缺字回退 '?'。
- 解法：翻譯 196 處（控制 ID 與專有名詞保持英文）；zh_chars 558 → 587，烘焙後 font-40.kuf 686 glyphs、zh 缺字 []。
- 實機結果：r74 照片顯示全形標點變雙圓框（`ENTER○○配對` 等，見 r75 文件），即已上機且暴露下一問題。
- 已知缺口：錄影沒聲音不含此版；HUD 專有標籤與 log/CLI 維持英文。
- 狀態：候選→已被 r75 取代。
- 注意/回退：異常退 r67。

### r75（2026-12-16）全形標點字形修正＋全字檢查
- 來源：`UPDATE-2026-12-16-lou-base-r75.md`
- 原因：字串本身是全形標點（`ENTER：配對`），每個顯示成兩個圓框、寬度兩倍。根因在 `ui_font_bake.py`：icon 字形是 U+E000–E002，但判斷寫 `code >= 0xE000`，全形標點 U+FF08/FF09/FF0C/FF1A/FF1B/FF1F 全被當 icon 烘成雙圓框；r74 缺字檢查只查字在不在子集，沒抓到。
- 全字檢查：掃描全部原始碼字串 692 不同字元、非 ASCII 599 個，逐字驗證 atlas；壞字形只有上述 6 個全形標點；另缺地區名 5 字（Å ô ’ ç é）且 has_cjk 舊判斷不認 Latin-1 等；終端 printf 方框字非 UI 不補。
- 解法：icon 判斷改精確三碼；zh_chars 587 → 607；has_cjk 改逐 codepoint。Host 驗證新 atlas 707 glyphs、BAD []、全形標點 advance 40 正常。
- 實機結果：**使用者確認 r75 字符 OK**（見 r76 文件）。
- 已知缺口：錄影沒聲音不含此版；偶爾通電無 beep 不開機（2026-12-16 回報）記錄待查，本版不含修正。
- 狀態：已確認（字形）。
- 注意/回退：異常退 r67。

### r76（2026-12-16）雙模式錄影音頻接回
- 來源：`UPDATE-2026-12-16-lou-base-r76.md`
- 原因：Rebase r68–r75 上游 runtime 無音頻（fpvOS 原版不支援音檔），錄影沒聲音；r58 已實機的雙模式音頻在舊樹 work-zh。
- 解法：逐 hunk 移植回 work-rebase，保留上游新功能：radio CAM_AUDIO_SEND、CMD_SET_AUDIO_SEND_EN=43（stock/Open8030 雙模式都送）、port2 type6/port3 PS type2 音頻入口；recorder g726.hpp（fmt3 G.726LE 24kbps 3bit 8kHz LSB-first）、aac_encoder＋vo-aacenc 0.1.3、音軌 pts 對齊/靜音填補/fmt2 passthrough；export 音軌、dvr_recover 雙軌修復；選單 DVR > 錄音 OFF/ON（**預設關**，下次錄影生效）。Host audio_record_test 通過，交叉編譯 481 目標。
- 實機結果：**使用者已實機確認有聲音**（見 r77 文件）。
- 已知缺口：無 beep 待查；多選匯出、編號、錄影延遲/防誤觸、radio_fw 顯示、persist 診斷仍未接回。
- 狀態：已確認（音頻）。
- 注意/回退：判讀需 DVR > 錄音 ON，STOCK 與 Open8030 Lite+ 各錄一段；異常退 r67（或 r75）。

### r77（2026-12-16）錄影編號檔名接回
- 來源：`UPDATE-2026-12-16-lou-base-r77.md`
- 原因：Rebase 後檔名回到上游時間戳 `fpvOS_YYYYMMDD_HHMMSS.mp4`；使用者指示先做錄影編號（多選匯出、錄影延遲/防誤觸已刪除不做）。
- 解法：`fpvOS_NNNN.mp4`（FPV）/`_screen.mp4`/`fpvOS_NNNN.h265`（RAW），下一號＝卡上最高號＋1、sidecar 計入、刪號不重用；只有完全符合編號形狀才計數（舊時間戳檔不誤讀成編號 20261213，r21–r25 sscanf bug）；兩條錄影路徑都改；相簿依 mtime 排序；SD log 維持時間戳。Host recording_name_test 通過。
- 實機結果：r78/r79/r80 文件均註「r77 編號仍待測」，**未確認**。
- 已知缺口：無 beep 待查（另有一鍵探測工具）；radio_fw 顯示、persist 診斷未接回。
- 狀態：候選。
- 注意/回退：異常退 r76（音頻已確認）或 r67。

### r78（2026-12-16）Refresh Sync LEAD 選項修復
- 來源：`UPDATE-2026-12-16-lou-base-r78.md`
- 原因：上游只在「刷新是相機幀率整數倍」時提供/保持 LEAD（120Hz 螢幕+60fps 相機）；CX10 固定 60Hz 面板＋864p120 相機是反過來，LEAD 從選單消失，AUTO→LEAD 實際也沒保持（lead_ok=false）；未連線/原廠天空端時也會消失。
- 解法：相機是刷新整數倍也算同步，LeadRunner 以半刷新網格跑鎖定；CX10 固定面板 LEAD 永遠留在選單（未連線/原廠時說明提示天空端不保持）；100/144fps 仍不同步，LEAD 可選但不會保持、說明提示。Host 測試 ALL OK。
- 實機結果：使用者回報 **LEAD 好一些；關 HUD 後卡頓幾乎沒有**（見 r79 文件）。
- 狀態：已上機、LEAD 改善確認；卡頓未根治，HUD 重繪成新嫌疑。
- 注意/回退：異常退 r77/r67；r77 編號、無 beep probe 仍待測。

### r79（2026-12-16）HUD 更新節流
- 來源：`UPDATE-2026-12-16-lou-base-r79.md`
- 原因：鏈路/飛行數值幾乎每 UI 幀都變，HUD renderer＋LVGL 重繪＋overlay copy 最高 60Hz，與解碼/顯示搶 A53 與記憶體頻寬；關 HUD 即停這條路、卡頓消失。
- 解法：飛行中（選單關閉）HUD＋Betaflight OSD 刷新節流至 10Hz（100ms）；選單開啟、HUD 開關、相簿回放即時。
- 解析度查證（非缺漏）：模式由天空端定義 720p60/100、864p120/144、1080p60/100；720p100/1080p100 線上送 120 實際跑 100；無 864p60、真 720p120、真 1080p120，加假選項會要求天空端不支援的感測模式，故不加（864p60 後由 probe 證實可接受，見後）。
- 實機結果：文件本身候選未實機；後續文件未單獨回報 r79 節流對卡頓的效果（節流隨 r80+ 延續）。
- 狀態：候選（效果未單獨確認）。
- 注意/回退：異常退 r78/r67。

---

## 二、USB 直播眼鏡端 r80–r89

### r80（2026-12-16）USB 網路串流原始 H.265 原型
- 來源：`UPDATE-2026-12-16-lou-base-r80.md`
- 形態：SYSTEM > USB 直播**預設 OFF**（OFF 不開 socket、不 queue picture）；ON 後 USB CDC-NCM `192.168.3.1:8080` 提供 `GET /` 說明頁與 `GET /stream.h265` 原始 FPV H.265 Annex-B（參數集在前、keyframe 起播）。PC 用 ffplay/VLC；無 HUD、無聲音、**單一 viewer**。LiveStreamSink：radio thread 只 queue picture reference（pool 低/不完整直接丟棄 resync，不 copy），viewer 落後丟到下一個 keyframe 並要求天空端 keyframe，絕不反壓 radio/decoder。
- Host 驗證：假 picture 餵入 curl 抓流，NAL 順序 VPS/SPS/PPS → IDR → trailing 正常。
- 實機結果：PC 可直播（後續文件）；延遲約 20 秒（見 usb-stream-low-latency）；Pad 5 接 r80 未偵測到乙太網路（見 r81）；iPhone 設定看得到乙太網路但 app 說找不到（見 ios-ethernet-fix）。
- 狀態：原型已上機可用（PC），延遲/手機問題另行處理。
- 注意/回退：瀏覽器播不了裸 H.265 屬預期；天空端未連線時只有 header 等 keyframe；異常退 r79/r67。

### r81（2026-12-16）Android USB 乙太網路 MAC 修正
- 來源：`UPDATE-2026-12-16-lou-base-r81.md`
- 症狀/原因假說：Pad 5 接 r80 未偵測乙太網路。Linux usbnet 以 host MAC locally-administered bit 決定介面名（`02:`→usbX、bit=0→ethX），舊 Android EthernetTracker 只追蹤 ethX；CX10 `USB_HOST_MAC=02:93:11:00:00:02` 正是 02 開頭。但文件明言 Pad 5 kernel 是否有 CDC-NCM host 驅動未證明，r81 是單一變數驗證。
- 解法：r80 只改一 byte，host MAC 改 `00:93:11:00:00:02`；其餘全不變。PC 會看到新 host MAC、Windows 可能新增網路設定檔屬正常。
- 實機結果：**已刷入、Pad 5 仍無乙太網路**（見 pad5-usb-diag、pad5-rndis-ecm 文件）——MAC 假說對 Pad 5 這代 kernel 原理上無效（cdc_ncm FLAG_ETHER 是 kernel 5.14 才有，Pad 5 為 4.14 世代，介面永遠 usbX）。
- 狀態：已實機、對 Pad 5 無效（排除假說）；MAC 00 保留至今。
- 注意/回退：異常退 r80/r67。

### r82（2026-12-16）iPhone 重插修正（app v1.0.2 + lou-base r82）
- 來源：`UPDATE-2026-12-16-ios-replug-r82.md`
- 實機回報（前置）：iPhone 直播正常、同時錄影正常、錄影檔案不卡（錄影聲音當時未測），但重新插拔 USB 後連不上。
- 原因（兩邊）：App 重插後舊 NWInterface 失效、ready 轉 waiting 永遠等不到、策略含「不限制」可能連到別台、`.other` 介面誤判乙太網路存在；眼鏡 server 拔線無 FIN，死連線佔住單一 viewer 名額，沒畫面時永遠不發現，新連線一直 503。
- 解法：iOS app v1.0.2 (3) 介面簽名一變立刻重連、waiting 視為斷線、拿掉不限制策略、排除 Wi-Fi/VPN 位址、503 每 1.5 秒重試顯示次數等；r82 server 每 250ms 查 usb0 carrier 連續兩次 0 結束 session、poll client socket、舊 viewer 3 秒無送出時新連線搶佔、TCP keepalive、header 讀完整才進串流。iOS 免費簽名約 7 天。
- 實機結果：文件候選未確認；後續 r83 文件回報 iPhone 直播/同時錄影正常（重插是否修好未明言），r85 文件回報重插乙太網路仍不回來（眼鏡重開機才有）——即名額問題與乙太網路枚舉問題是兩層，後者未解。
- 狀態：候選（重插未確認修好）。
- 注意/回退：測試先只換 app、再刷 r82 分開歸因；異常退 r81/r80/r67。

### r83（2026-12-16）USB 直播聲音（r83 + iOS v1.0.3 + PC 一鍵 v4）
- 來源：`UPDATE-2026-12-16-lou-base-r83-stream-audio.md`
- 原因：r80–r82 `/stream.h265` 裸流無音訊軌無時間戳；天空端麥克風音訊只進錄影檔，cmd43 只在錄影時請求。使用者要求直播輸出聲音。
- 解法：新增 `GET /stream.ts` MPEG-TS（H.265＋AAC-LC 8kHz mono，雙軌 PTS）；fmt3 解碼後 AAC 編碼、fmt2 直通；PAT/PMT 於 keyframe 與每 500ms 重送；cmd43 改「錄影有音軌 OR TS viewer 在線」，直播不用先錄影就有聲、同時錄影共用。`/stream.h265` 不變。iOS v1.0.3 改連 TS 解封裝播放 AAC（需 r83）；PC 一鍵 v4 改開 TS（有 PTS 不再猜幀率，順修 v3 ffplay `-hwaccel` 缺值）。
- Host 驗證：TS muxer 產出 ffprobe 見 hevc＋aac 8000Hz mono、ffmpeg 全解碼；解封裝鏡像測試還原通過。
- 實機結果：後續文件顯示 iPhone 直播/同時錄影/錄影聲音正常（android-stream-audio 文件），Android v3 連 TS 聲音正常（v4 文件）——TS 音訊路徑已實機成立；PC v4/iOS v1.0.3 本身未單獨回報。
- 狀態：眼鏡端 TS 已確認可用；Android app 當時尚未改 TS（後由 v3 接上）。
- 注意/回退：Lite+ 有麥克風才有聲，Lite 無聲正常；單一 viewer；異常退 r82/r81/r67。

### r84（2026-12-16）USB 直播網頁版
- 來源：`UPDATE-2026-12-16-lou-base-r84-web-player.md`（達成方式評估見 `UPDATE-2026-12-16-usb-stream-web.md`，下節）
- 背景：使用者指示網頁版（安卓維持 app，網頁主要給 iPhone 免側載/免開發者模式；Pad 5 無網路介面瀏覽器連不到，仍用 app 講 NCM）。上游 webstream 是 VRX Pro SCREEN 重編 H.264 路徑，CX10 從未啟動、SCREEN 直錄已取消；CX10 走 FPV 原始 H.265 直出不解碼不重編。
- 解法：`GET /` 直接 serve 播放頁；新增 `GET /stream.mp4` fragmented MP4（hvc1＋AAC 8kHz mono，一張畫面一個 fragment），頁面 MSE（Android/PC Chrome）或 ManagedMediaSource（iPhone iOS 17.1+，`disableRemotePlayback=true`）sequence mode append、追 live edge（目標落後 350ms）、靜音自動播點一下開聲、狀態/診斷列、503 每 1.5 秒自動重試。順修 minimp4 fragment decode time 雙軌共用總和 bug（音訊軌長度 24.9 秒→正確，錄影 fragmented 路徑同受惠）。
- Host 驗證：合成 HEVC+AAC 產出 ffprobe hvc1+mp4a、全解碼、軌長度正確；JS node --check 通過。風險點文件明列：AAC 8kHz 進 MSE、120fps 丟幀、MMS 長時間 buffer、SPS 改變需重連。
- 實機結果：**網頁版有畫面有聲音，但直播約 10 秒後卡住**（截圖 6.8 Mbps、落後約 4446ms、1536x864、CATCHING UP）；**iPhone 重插後乙太網路沒有回來**（Pad 5 診斷亦同，眼鏡重開機才有）（見 r85 文件）。
- 狀態：已上機、基本成立但卡住與重插未解。
- 注意/回退：異常退 r83/r82/r67。

### r85（2026-12-16）重插乙太網路不回來＋網頁約 10 秒卡住
- 來源：`UPDATE-2026-12-16-lou-base-r85-replug-web-stall.md`
- 原因研判：重插兩平台共用眼鏡端、第一次可枚舉重插消失重開恢復，指向 gadget 斷線後未重新枚舉（configfs 仍綁 UDC），不是 503/DHCP/app 判準。網頁卡住：r84 落後 >4.35 秒才 seek、追趕 1.25 倍，截圖正卡門檻邊；fMP4 每畫面一 moof（864p120 即 120 fragment/秒）MSE 負擔高、緩衝保留 15 秒偏大；碼率仍 6.8 Mbps 符合播放端跟不上非串流中斷。
- 解法：新增 `S41cx10-usb-watch` watchdog——host 曾 configured 後 carrier 遺失 ≥4 秒軟斷開重綁 configfs（UDC 清空再寫 `8000000.usb`）強制重新枚舉、每約 8 秒重試，carrier=1 永不觸碰、第一次插之前不動作，重綁後重設 usb0 位址、udhcpd 死了重啟，log `/run/cx10-usb-watch.log`；若仍不回來故障在 configfs 之下（DWC2/VBUS），下一步驅動層 reset。播放頁落後 >1.5 秒 seek、追趕上限 1.1、凍結 watchdog、緩衝保留約 6 秒、狀態列加 seek/readyState/decoded/dropped。fMP4 fragment 改約 100ms 批次 flush（延遲 +≤100ms、append 降約 12 倍）。
- 實機結果：r86 文件回報 r85 網頁**靜音延遲巨大、點開聲音直接卡死**；Android v8 文件影片判讀顯示 r85 下 Pad 畫面一直在（重連迴圈非拔插問題）、裝置全程在線。重插乙太網路是否回來未見確認回報。
- 狀態：已上機、網頁問題未解（轉 r86）；watchdog 效果未確認。
- 注意/回退：異常退 r84/r83/r67。

### r86（2026-12-17）iPhone 網頁不開聲音延遲巨大、開聲音卡死
- 來源：`UPDATE-2026-12-17-lou-base-r86-web-delay-unmute.md`
- 原因研判：影像 duration 用到達間隔 clamp [375,4500]（90kHz），畫面成串 pop 出 ring 時 clamp 下限把時間軸灌水——host 模擬 120fps 四張一串，9.88 秒內容變 12.73 秒時間軸（快 29%），落後無上限累積。音訊軌從第一幀 AAC 算 0，但 cmd43 在第一 keyframe 後才開始，音訊軌落後影像；開聲 Safari 同步到已結束在播放頭之前的音訊軌直接卡死。播放頁 seek 進 GOP 中段亦加重。
- 解法：影像 duration 錨定真實時間（累計＝750＋真實經過，burst 誤差抵銷；真空檔 >250ms 暫停時間軸）；音訊落後 >250ms 補靜音 AAC 對齊、超前 >500ms 丟棄；播放頁開聲先跳 live edge 倍速回 1 再 unmute，落後 >2.5 秒持續 1 秒或 append 佇列 >2MB 就重連（新 keyframe 空 buffer）不再 seek 進 GOP，追趕上限靜音 1.05/有聲 1.0，狀態列加佇列 KB。Watchdog 不變。
- Host 驗證：時間軸模擬舊 12.73 秒 vs 新 9.88 秒（真實 9.88 秒）。
- 實機結果：未見確認回報（後續 r87/r88 測試步驟以 r86 為基底/退版選項）。
- 狀態：**候選，未實機確認**。
- 注意/回退：異常退 r85/r84/r67；卡住截圖狀態列（落後 ms、q KB、recovered）。

### r87（2026-12-17，見 android-v9-r87 文件）錄影時直播卡頓
- 來源：`UPDATE-2026-12-17-android-v9-r87-recording-stutter.md`
- 實機回報（前置）：Pad 5 v8 已可播，但偶爾卡一下，開啟錄影更嚴重。
- 原因研判（眼鏡端）：live sink 在 radio picture pool 剩餘 <8 時直接丟幀 resync 等 keyframe；錄影 DVR 持有 pool buffer，開錄影 pool 壓力上升、直播等長 GOP keyframe 凍結。DVR sink 本來就 pool 低時複製畫面，live sink 沒做。（App 端原因見 Android v9。）
- 解法：pool 低時 live sink 複製畫面出來（在途上限 2MB，超過才丟幀 resync），log `usb-stream: pool low - picture copied out`；每圈音訊 drain 兩次改一次。r86 基底只換 runtime。
- 實機結果：未見確認回報；測試步驟要求先只換 app v9、再刷 r87 分開歸因。
- 狀態：**候選，未實機確認**。
- 注意/回退：異常退 r86/r67（app 退 v8）。

### r88（2026-12-17）864p60 選單模式
- 來源：`UPDATE-2026-12-17-lou-base-r88-864p60.md`
- 前置：864p60 probe v3 實機成功（2026-12-17）——天空端回報 `1536x864@60`、解碼約 59.2fps、還原 864p120 三項全過；使用者要求製作選單模式。
- 解法：`kFpvModes` 新增 `{ "864p60", 1536, 864, 60, 0x40 }`，與 864p120 同 feature bit，只有宣告 864p120 能力的天空端（fpvOS Lite/Lite+）才出現 864p60，原廠天空端不出現（未驗證不提供）；列在 864p120 之前（720p60/90/100、864p60/120/144、1080p60/100）。模式以尺寸+幀率比對儲存，probe 殘留設定也能正確顯示不再空白。60fps 對 60Hz 面板整數比，預期比 864p120 更順（待確認）。
- Host 驗證：sky_modes_test 新增檢查全 PASS。
- 實機結果：選單出現/切換、順暢度、錄影/直播、長穩**未實機**。
- 狀態：**候選**（probe 本身已確認，選單模式未確認）。
- 注意/回退：異常退 r87/r86/r67，回報選單截圖與 HUD fps。

### r89（2026-12-17）PC 螢幕串流到眼鏡
- 來源：`UPDATE-2026-12-17-lou-base-r89-pc-screen.md`
- 做法：反向 USB 直播。眼鏡 SYSTEM > PC 螢幕**預設 OFF**，ON 時在 `192.168.3.1:8081` 聽 TCP 收 H.265 Annex-B，AU 切分後走相簿播放解碼路徑（SourceDecoder playback＋hold_video）取代 FPV 畫面；無線電照常接收/錄影。斷線、拔線、閒置 10 秒或切 OFF 自動回 FPV；相簿播放與 PC 螢幕互斥拒絕；解碼跟不上丟至下一 keyframe（1 秒 GOP），outstanding 上限 6 張。PC 一鍵工具內嵌 ffmpeg，gdigrab 擷取桌面（含滑鼠）縮放 1280x720@30，H.265 編碼先探測 hevc_qsv 不可用退 libx265 ultrafast，無 B 幀、8 Mbps；參數 `-fps/-bitrate/-size/-encoder/-addr/-dry-run`，按 Enter 停止。
- 預期延遲：擷取+編碼+USB+解碼+AU 切分約 0.15–0.4 秒級，未量測。無聲音，HUD 仍疊（FPV 遙測值）。
- Host 驗證：AU 切分器單元測試、真實 libx265 串流切分、接收器 loopback 測試 PASS；內嵌 ffmpeg 含 gdigrab/hevc_qsv/libx265。
- 實機結果：眼鏡出 PC 畫面、延遲、文字可讀性、hevc_qsv 在 Celeron N3450 是否可用、同時錄影、拔線還原、長穩**皆未實機**。
- 狀態：**候選，未實機確認**。
- 注意/回退：卡住不還原切 OFF 或重開眼鏡；異常退 r88/r87/r67。

---

## 三、USB 直播 PC 工具與評估文件

### usb-stream-diag（2026-12-16）r80「網頁無反應」診斷工具
- 來源：`UPDATE-2026-12-16-usb-stream-diag.md`
- 判讀：瀏覽器播不了裸 Annex-B H.265 是預期行為（要用 ffplay/VLC，說明頁是根目錄）；天空端未連線等 keyframe、單一 viewer 被佔、PC 不在 USB 網路亦常見。程式碼盲點：server bind 失敗 r80 靜默每 2 秒重試不 log，下一版應 log errno 並考慮綁 INADDR_ANY。
- 工具：唯讀測介面位址、TCP :22/:8080、GET / 與串流 NAL，SSH 查眼鏡介面/netstat/設定/log；抓串流短暫佔 viewer 後斷開，不寫入眼鏡。本機假 server 判讀正確。
- 狀態：候選工具，未實機回報。

### usb-stream-one-click v1（2026-12-16）
- 來源：`UPDATE-2026-12-16-usb-stream-one-click.md`
- 原因/解法：手打 VLC 網址易打錯埠（實例 8000 誤打，正確 8080）；工具自動查說明頁（不佔 viewer）、找 ffplay/VLC 用正確網址低延遲參數開啟，播放器 4 秒內結束判讀無 keyframe/viewer 被佔，等待眼鏡最多 30 秒，單一 log 不寫入。
- 實機結果：可直播但延遲約 20 秒（見 low-latency 文件，v1 只設 network-caching 沒給幀率）。
- 狀態：已被 v2/v3/v4 取代，舊 v1 不要再用。

### usb-stream-low-latency v2（2026-12-16）
- 來源：`UPDATE-2026-12-16-usb-stream-low-latency.md`
- 實機回報：2026-12-16 21:43 可以直播，延遲約 20 秒。
- 原因：眼鏡端不是瓶頸（ring 64 張約 0.5 秒、落後丟 keyframe、TCP_NODELAY）；裸流無時間戳，ffplay/VLC 假設約 25fps 排程，864p120 每幀都「太早到」永不判 late、佇列無上限累積。關鍵：幀率高估只丟幀（延遲有界），低估才積延遲。
- 解法（只改 PC 工具不重刷）：明給幀率預設 144（最高模式），ffplay `-framerate 144` 等、VLC `--hevc-fps=144` 等；`-fps N` 必須 ≥ 實際幀率。
- 實機結果：v2 後延遲好很多但仍有感（見 v3 文件）。
- 未驗證：PC 軟解 864p120 能力；長期解法帶時間戳封裝（後由 r83 TS 落實）。

### usb-stream-v3（2026-12-16）進一步低延遲
- 來源：`UPDATE-2026-12-16-usb-stream-v3.md`
- 剩餘延遲研判：VLC 100ms caching＋clock 同步、120fps 軟解/frame threading 排隊、fps 高估 144 使播放器時鐘跑快成串丟幀。
- 解法：自動量測實際幀率（短暫開串流數 HEVC picture 約 1.5 秒，吸附 60/100/120/144，量不到退 144）；VLC caching 全 0、硬解、threads 2；ffplay `-sync ext`、framedrop（`-hwaccel` 缺值問題後由 v4 修正為 `-hwaccel auto`）；新增 mpv low-latency 支援。預期 PC 端約 0.2–0.5 秒級。
- 實機結果：feasibility 文件記載 v3 後影片逐幀分析延遲約 0.5 秒。
- 狀態：PC 路徑已確認可用；後由 v4（TS）接替。

### usb-stream-mobile-feasibility（2026-12-16）Android／iPhone 可行性
- 來源：`UPDATE-2026-12-16-usb-stream-mobile-feasibility.md`
- 結論：兩邊都做得到，瓶頸在手機當 USB host 認不認 CDC-NCM，先用 VLC 手機版實測再決定寫不寫 app。主觀成功率（未實機）：Pad 5 Android app 60–75%（kernel CDC-NCM＋Ethernet 服務接不接 usb0）、泛 Android 50–65%；iPhone 15 Plus 技術面 70–85%（iOS 內建 CDC-NCM），摩擦在側載（免費簽名約 7 天）。
- 已查證：眼鏡 gadget CDC-NCM+CDC-ACM、VID:PID `1d6b:0104`、DHCP .200–.209；Android EthernetTracker 只認 ethX、CDC 建 usbX，部分機型介面存在不被接管；host MAC locally-administered bit 問題（後證實對 Pad 5 非主因）；解碼兩邊都有硬解低延遲路徑，須自己切 AU、到達時間當 PTS；眼鏡 DWC2 peripheral-only，手機供 VBUS/角色協商是第一實測點。
- 狀態：評估文件，後續實測路線大致照此（但實際先做了 app）。

### usb-stream-mobile（2026-12-16）手機版 app 候選＋iOS CI
- 來源：`UPDATE-2026-12-16-usb-stream-mobile.md`
- Android v1：可側載 APK（debug 簽名、minSdk 26），純 Java，socket 綁 Ethernet transport 直連串流，Annex-B 解析、MediaCodec 低延遲、到達時間 PTS、只呈現最新幀，狀態列判讀（未偵測乙太網路/503/等 keyframe）。Host 解析器測試全過，未上機。
- iOS：Swift UIKit 原始碼，NWConnection 強制 wiredEthernet、手寫 HTTP、AVSampleBufferDisplayLayer 硬解；本機無 Mac，GitHub Actions macOS runner 建未簽名 IPA 側載。初版 workflow 因 token 缺 workflow scope 未啟用；使用者補 scope 後啟用，首次 run 因 macos-14 runner 退役被取消，改 macos-15 後成功（run 49818649141），IPA 結構正常，免費簽名約 7 天。
- 實機結果：Pad 5 未偵測乙太網路（→r81/診斷）；iPhone 設定看得到乙太網路但 app 說找不到（→v1.0.1）。
- 未驗證：兩邊 CDC-NCM 認定、延遲、長穩；無 HUD 無聲音單一 viewer。

### ios-ethernet-fix v1.0.1（2026-12-16）
- 來源：`UPDATE-2026-12-16-ios-ethernet-fix.md`
- 實機回報：iPhone 設定看得到「乙太網路」，app 卻顯示找不到。
- 原因：舊版以 `NWPathMonitor(requiredInterfaceType: .wiredEthernet)` 的 path satisfied 判存在；眼鏡 DHCP 無 gateway/DNS，iOS 判 unsatisfied，即使介面存在有 IP——是判準錯誤，iOS 已認到 CDC-NCM。
- 解法：存在判準改 availableInterfaces＋getifaddrs 本機 192.168.3.x；連線策略輪替（指定介面/禁 Wi-Fi·行動/不限制/舊行為，每種 4 秒）；畫面明示介面清單/IP/策略與本機網路權限提示。版號 1.0.1 (2)。
- 實機結果：後續 iPhone 直播正常（r82 文件前置回報）。
- 狀態：已確認有效（直播成立）。

### usb-stream-web（2026-12-16，查詢未實作）網頁版達成方式
- 來源：`UPDATE-2026-12-16-usb-stream-web.md`
- 結論：能，推薦眼鏡 serve 播放頁＋fMP4＋MSE。更正先前說法：iPhone 無一般 MediaSource，但 iOS 17.1+ Safari 有 ManagedMediaSource 且原生硬解 HEVC，卡點是封裝不是解碼。成功率估計（未實機）：iPhone Safari 70–85%、Android Chrome（乙太網路通）75–85%、PC Chrome/Edge 60–80%、Mac Safari 約 85%；延遲估計 0.4–1.2 秒。網頁版救不了 Pad 5（kernel 不建介面，瀏覽器連不到）。
- 方案比較：A MSE/MMS+fMP4 推薦（iPhone 須 `disableRemotePlayback=true`、HEVC 須 hvc1 tag；轉封裝可放 JS 或眼鏡端 /stream.mp4，後者即 r84 實作）；B HLS 延遲 2–5 秒備案；C progressive fMP4 不作正式；D WebCodecs 被 secure context 卡住排除；E WebRTC 工程量不符排除；F WASM 軟解/轉 H.264 排除。
- 狀態：評估文件，A 方案後由 r84 實作並實機有畫面有聲音。

---

## 四、Pad 5 診斷與 Android app v2–v11

### pad5-usb-diag（2026-12-16）枚舉診斷 APK
- 來源：`UPDATE-2026-12-16-pad5-usb-diag.md`
- 為什麼：r81 已刷 Pad 5 仍無乙太網路；在決定 kernel 加 ECM 或 app 講 NCM 前，唯讀分清枚舉/kernel 介面/IP 三層。不請求權限、不 claim、不傳資料。
- 判讀分支：NO_DEVICE_ENUMERATED／DEVICE_BUT_NOT_CX10／ENUM_OK_NCM_NO_NET_IFACE（缺或未綁 cdc_ncm）／ENUM_OK_USB_IFACE_IGNORED（usbX 被忽略）／ENUM_OK_ETH_IFACE_NO_GOGGLES_IP（DHCP）／ENUM_OK_ETHERNET_IP_OK。
- 實機結果：2026-12-16 22:52 報告——枚舉正常（`1d6b:0104`、NCM control/data alt1 bulk 齊全），kernel 沒建任何 usb/eth 介面，判讀 `ENUM_OK_NCM_NO_NET_IFACE`（見 pad5-app-ncm 文件）。
- 狀態：已確認（診斷結論成立）。

### pad5-rndis-ecm（2026-12-16）RNDIS／ECM 還有解嗎
- 來源：`UPDATE-2026-12-16-pad5-rndis-ecm.md`
- 結論：有解但不是改設定。r81 MAC 改法對 Pad 5 原理上無效：EthernetTracker 只追蹤 ethX（regex `eth\d`），usbnet 命名 ethX 需驅動有 FLAG_ETHER 且 MAC 非 locally-administered；ECM/RNDIS 自古有，cdc_ncm 的 FLAG_ETHER 2021-06（kernel 5.14）才加，Pad 5 是 4.14 世代，NCM 永遠 usbX 與 MAC 無關。r81 單一變數已排除 MAC 假說。
- 眼鏡端實證：lou kernel 只有 CONFIGFS_NCM/ACM/F_FS，ECM/RNDIS/EEM 皆未啟用，改腳本加 function 會直接失敗，必須重編 kernel；原廠 RNDIS 是原廠 4.9 kernel 不能沿用；自編 kernel 有顯示色偏未解風險。
- 方案：A kernel 加 ECM 雙 function NCM+ECM+ACM（cdc_ether default y，Pad 有驅動機率最高；不可 ECM-only 否則 Windows 失去救援；顯示正常約五成、認 ECM 70–85%）；B 加 RNDIS（驅動存在未證實、iOS 不支援）；C app 走 USB host API 自己講 NCM（不改韌體、成功率約 60–70%、無 garble/救援風險）；D adb overlay 改 regex 多半無效。建議先枚舉診斷、再 C 求快或 A 修所有 Android。
- 狀態：評估文件；使用者選定 C（見下）。

### pad5-app-ncm／Android v2（2026-12-16）app 自己講 NCM
- 來源：`UPDATE-2026-12-16-pad5-app-ncm.md`
- 結論：使用者選方案 C，不改眼鏡韌體；ECM kernel 方案保留日後選項。
- 解法：系統乙太網路有 192.168.3.x 才走 socket 路徑，否則 USB NCM 直連——找 `1d6b:0104`、請求權限、force claim control 與 data alt1、CDC-NCM class requests（NTB16、無 CRC、packet filter、input size 16384，best-effort）；NTB16 framing 解析 NDP chain/多 datagram/padding；最小 TCP client（ARP 靜態 192.168.3.210 避 DHCP 池、ARP 無回應 3 秒用已知 gadget MAC 試 SYN、重傳/delayed ACK/gap dup ACK/keepalive/64KiB window，payload 同步交付 window 誠實不積延遲）；丟 AU 後等 keyframe 才再餵。Host Annex-B＋NcmTcpTest 全過。
- 實機結果：**Pad 5 直播可用、延遲正常**（見 android-stream-audio 文件）。
- 狀態：已確認（Pad 5 無聲版成立）；無 HUD、無聲音、單一 viewer。
- 注意/回退：權限對話框點允許；503 表示 viewer 被佔。

### Android v3（2026-12-16）加聲音
- 來源：`UPDATE-2026-12-16-android-stream-audio.md`
- 前置實機：Pad 5 v2 直播可用延遲正常；iPhone 直播/同時錄影/錄影聲音正常。使用者要求安卓也加聲音。
- 解法：改連 `/stream.ts`（TSDemuxer＋AdtsParser，鏡像 iOS）；AAC MediaCodec＋低延遲 AudioTrack（約 250ms 緩衝上限，忙丟幀、滿 flush 重同步，低延遲優先於同步精度）；舊韌體 404 自動退回 `/stream.h265` 無聲並明示需 r83+，重連先重試聲音路徑；雙傳輸路徑共用解封裝。
- Host 驗證：TsAudioTest 全 PASS，真實 TS 還原 60 AU＋17 音訊幀。
- 實機結果：**聲音正常，但影像卡在第一幀**（見 v4 文件）。
- 狀態：聲音已確認，影像回歸待修；異常退 v2（無聲畫面正常）。

### Android v4（2026-12-16）修卡第一幀
- 來源：`UPDATE-2026-12-16-android-v4-first-frame-freeze.md`
- 原因研判（未實機證實）：聲音正常證明 NCM/TCP/TS/AAC 通，問題在影像餵幀——TSDemuxer 每約 184-byte payload 呼叫一次 parser、整 AU 複製重掃拖慢接收執行緒；feedCodec 零等待取 buffer 且不 drain 輸出，buffer 滿丟幀；丟幀後等 keyframe 無上限，長 GOP 凍在最後一幀、聲音照常。
- 解法：同 PID payload 合併交付；餵幀前 drain 輸出、非 keyframe 短等 4ms、重試一次才丟；等 keyframe 上限 1.5 秒自動重連取新 keyframe；狀態列明示等待判讀。
- 實機結果：2026-12-17 00:05 截圖卡 SYN、畫面破圖殘幀（見 v5 文件）——v4 重連機制引出新問題。
- 狀態：候選→已被 v5 取代；異常退 v2。

### Android v5（2026-12-17）修卡 SYN、畫面破圖
- 來源：`UPDATE-2026-12-17-android-v5-syn-stuck.md`
- 實機：00:05 截圖狀態「NCM 連線中：SYN（ARP 已回應）」、破圖殘幀、`NTB in/out=16384/1073741824`。
- 原因研判：ARP 通證明枚舉/NCM/L2/L3 正常，卡 SYN 是眼鏡沒回 SYN-ACK——v4 自動重連每次用固定 local port 40000 同一 4-tuple，舊 socket 殘留時 Linux 回 challenge ACK 丟棄新 SYN，舊 TcpClient 只認 SYN-ACK，永遠重演。破圖是上一 session 殘幀。NTB out 顯示 bug：dwNtbOutMaxSize 在 offset 16，v4 讀 offset 14。
- 解法：每連線輪替 ephemeral port 40000–59999；SYN 階段 challenge ACK 依 RFC 793 回 RST 清舊 socket、換 ISN 重送，stale RST 不誤判；session 開始清 surface 為黑；NTB offset 修正，狀態列加 port/synRetry/rx。
- 實機結果：00:10 回報覆蓋安裝 v5 後「畫面不見了」（見 v6 文件）。
- 狀態：候選→已被 v6 取代；異常退 v2。

### Android v6（2026-12-17）修畫面不見
- 來源：`UPDATE-2026-12-17-android-v6-picture-gone.md`
- 原因研判：v5 畫面相關變更只有 session 開始用 `lockCanvas()` 清 SurfaceView；該 surface 是 MediaCodec producer surface，軟體 canvas 鎖定在部分裝置干擾/斷開解碼器輸出→黑畫面。v5 黑畫面無首幀判讀一併補。
- 解法：不碰 producer surface，改上方黑色 overlay View 遮殘幀、首幀到達隱藏；首幀 watchdog（HTTP 連上 5 秒無顯示幀分三種判讀明示並自動重連）；狀態列加 session 與上次錯誤。v5 port 輪替/challenge ACK/NTB 修正保留。
- 實機結果：00:15 回報 v6「影像正常但音訊沒進來」（見 v7 文件）。
- 狀態：影像已恢復，音訊待修；異常退 v2。

### Android v7（2026-12-17）修影像正常但音訊沒進來
- 來源：`UPDATE-2026-12-17-android-v7-audio-missing.md`
- 前置：v3 曾聲音正常，v4–v6 音訊解碼路徑未改。
- 原因研判（三候選，v6 狀態列分不出）：session 重連頻繁 `releaseAudioCodec()` 反覆重建 AAC/AudioTrack；`/stream.ts` 404 fallback 黏住無聲路徑自動重連不重試；眼鏡未送音訊封包（viewer 先連 cmd43 未觸發，或 Lite 無麥克風）。
- 解法：AAC+AudioTrack 跨 session 保留只 flush；404 fallback 30 秒後自動重試 TS；影像已出但 8 秒零音訊封包自動重連最多 2 次重觸發 cmd43，之後明示停住（Lite 不無限重連）；狀態列分段判讀音訊卡段；feedAudio 先 drain 短等 4ms。
- 實機結果：v8 文件影片判讀（r85，77 秒）顯示畫面一直在但每隔幾秒黑一下、約 50 秒重連 13 次——音訊是否恢復未在該文件明言，問題轉為重連迴圈。
- 狀態：候選→已被 v8 取代；異常退 v2。

### Android v8（2026-12-17）修重連迴圈
- 來源：`UPDATE-2026-12-17-android-v8-reconnect-loop.md`
- 影片判讀：不是拔插不回來，Pad 畫面一直在只是每隔幾秒黑一下；session 9 秒=18、58 秒=31，等 keyframe 丟棄 50–116 幀、AU 75–115fps、顯示 1–2fps，黑畫面約 11/15/34/38/57 秒各約 1 秒。
- 原因研判：解碼器忙丟一幀後等 keyframe，長 GOP 撞 1.5 秒上限重連、每 session 蓋黑遮罩成黑閃迴圈；120fps 全 render 進 60Hz SurfaceView 背壓輸出佇列。r85 watchdog 與此無關（裝置全程在線）。
- 解法：render 上限約 60fps（中間幀 release 不 render，參考鏈照解）；等自然 keyframe 1.5→4 秒才重連；input buffer 等待 4→8ms；重連保留上一幀不蓋黑。
- 實機結果：**v8 已可播，偶爾卡一下、開啟錄影更嚴重**（見 r87 文件）——成為工作 fallback。
- 狀態：已確認可播（偶爾卡）；長穩/重插/影音同步未單獨確認。
- 注意/回退：異常退 v2（無聲但畫面正常）。

### Android v9＋r87（2026-12-17）偶爾卡、錄影更嚴重
- 來源：`UPDATE-2026-12-17-android-v9-r87-recording-stutter.md`（r87 眼鏡端見上）
- App 端原因研判：v8 在接收執行緒解封裝+餵解碼器，feedCodec 每幀最多等 8ms，解碼器忙就卡 USB 讀取與 TCP ACK，眼鏡送出成 burst、ring 滿丟幀等 keyframe；錄影時負載高 burst 更大。
- 解法 v9：接收/解碼分離——接收執行緒只入 3MB 佇列，解碼執行緒 demux/餵幀/drain；溢位丟 chunk resync 等 keyframe 不重連，狀態列加佇列 KB/溢位；TCP ACK 每 MSS 即送、延遲 ACK 40→10ms；執行緒提高優先級。
- 實機結果：**v9 聲音正常，影像進第一幀後就丟幀**（見 v10 文件）。
- 狀態：回歸，候選作廢；異常退 v8/r86/r67。測試原訂先 app 後 r87 分開歸因。

### Android v10（2026-12-17）修第一幀後丟幀
- 來源：`UPDATE-2026-12-17-android-v10-first-frame-drop.md`
- 原因研判：v9 分離佇列但 feedCodec 仍只等 8ms；v8 靠 USB 到達節奏自然間隔，v9 佇列成串交付，解碼器忙丟一 AU、相依幀全等長 GOP keyframe，畫面停第一幀聲音照常。分離用意正是讓解碼執行緒能等、佇列吸收，8ms 把好處抵銷。
- 解法：餵幀等待 8→120ms（keyframe 200ms）分段 drain；佇列過期上限 3→1.5MB，超過清佇列 resync 不播舊畫面；溢位一併清 demuxer/parser 半包；畫面停滯 watchdog（出畫後 4 秒無解碼幀但資料在流自動重連）；狀態列加「餵入」計數。
- 實機結果：**v10 順約 2 秒後越來越卡，再斷線重連重複循環**（見 v11 文件）。
- 狀態：回歸，候選作廢；異常退 v8。

### Android v11（2026-12-17）修漸進卡頓重連循環
- 來源：`UPDATE-2026-12-17-android-v11-progressive-lag.md`
- 原因研判（未證實）：120ms 等待把丟幀換成佇列累積，解碼/渲染回收跟不上 120fps 時 1.5MB 佇列（約 2 秒串流）填滿→延遲長大→溢位等長 GOP 重連循環。回收慢嫌疑：render 上限 16ms=62.5fps 餵 60Hz 面板 buffer queue 緩慢填滿；餵幀等待 10ms 切片 drain 延遲回收；音訊同執行緒阻塞最多 4ms。
- 解法：render 上限 16→18ms 低於面板 60Hz；餵幀等待切片 10→1ms 即時回收；音訊等待 4→1ms；temporal layer 卸載（佇列 >192KB 捨 tid>=2、>512KB 捨 tid>=1，base 參考鏈不受影響；若編碼全 tid 0 不觸發，狀態列「捨層」計數可判讀）；溢位立即重連；狀態列加佇列峰值/捨層/等待峰值。
- 實機結果：未見確認回報。文件建議仍循環時切 864p60（r88）對照分辨 120fps 解碼/回收速率。
- 狀態：**候選，未實機確認**；工作 fallback 仍是 v8。
- 注意/回退：異常退 v8（偶爾卡但可播）。

---

## 五、864p60 probe／repair、frame-mode、nobeep

### 864p60 probe v1–v3（2026-12-16）
- 來源：`UPDATE-2026-12-16-864p60-probe.md`
- 目的：零改韌體驗證天空端是否直接接受 `1536x864@60`（先前估直接接受 20–35%）。機制：`load_sky_config()` 載入 receiver.conf 的 ch0 w/h/fps，握手後送 SET_CHN_RES  exactly 這些值；不在 kFpvModes 表內不會被 fallback 取代。判讀三證據：SET_CHN_RES 有送、ack、天空端回報 864@60，再加解碼幀率約 60，只 ack 不算接受。
- 工具行為：唯讀 preflight（型號、已連 864p120、統計、conf 一致，任一不符拒絕不寫入）→備份 conf 到 /tmp→停 kestrel 只改已連天空端 fps 120→60→監看約 45 秒→無論結果自動還原（md5 比對）重啟驗回報 864p120，未驗證明說手選/重開、不要飛行。`-dry-run` 只 preflight。
- v1：有假成功路徑（備份結果被丟棄、還原只看回報不判 md5、stale log 假陽性、停 kestrel 未驗消失），**不要正式跑**，只可 dry-run。
- v2（Dot 指正）：備份三方 md5 gate；還原三項全過（conf md5、讀回 864@120、新 log 行回報，marker 分隔新舊 log）；runChecked 非零回 error；stop/start 以程序狀態驗證；sed 後驗範圍。Host 測試 PASS，未實機。
- v3：修 preflight 誤拒——實機 log 已連 864p120，但 `restored camera cfg` 只在連線時印（舊 720p60）、選單切換不更新，v2 只看 restored 行誤拒、未寫入任何東西、對 864p60 無證據。v3 改看 log 順序最後模式事件（restored 之後回報優先），host 測試重現四種情況 PASS。v2 只可 dry-run 且同樣誤拒。
- 實機結果：v3 正式跑中途斷電（見 repair）；其後 probe v3 成功——天空端回報 1536x864@60、解碼約 59.2fps、還原三項全過（見 r88 文件，2026-12-17）。
- 狀態：**864p60 被天空端直接接受已確認**；probe 備份在 /tmp 的弱點仍在（再斷電重演，建議 v4 備份放 /persist 並啟動偵測殘留，未做）。

### 864p60 repair（2026-12-17）probe 斷電修復工具
- 來源：`UPDATE-2026-12-17-864p60-repair.md`
- 現象/原因：跑 probe v3 中途斷電，重開選單影像模式空白（照片 00:39 台北）。probe 改 receiver.conf（在 /persist）fps 120→60、結束才還原，備份在 /tmp 重開消失；864@60 不在 kFpvModes 表，找不到選單項顯示空白，也不會 fallback。
- 解法：一鍵工具唯讀 preflight，只修精確 1536x864@60 殘留改回 @120，其他不在表模式只報告不猜測；備份寫 conf 旁邊（/persist，重開不消失）三方 md5 gate；kestrel 停不下來就不覆寫；改完驗範圍、重啟看新 log，天空端未開無回報不算失敗；無殘留不寫入明示，conf 不存在/空拒絕不重建；`-dry-run` 只 preflight。
- 實機結果：文件候選未確認；後續 probe 成功顯示設定已恢復可跑（修復是否經此工具未明言）。
- 狀態：**候選，未實機確認**。
- 注意：顯示「設定正常」但選單仍空白或未驗證訊息，傳 log、不要連續重跑、不要飛行。

### frame-mode 移植評估（2026-12-17）
- 來源：`UPDATE-2026-12-17-frame-mode-port-feasibility.md`
- 先更正：上游幀模式沒有跳幀解碼，三種是分條（slice 到就解、上半先上屏、可能撕裂）／完整幀（slice 到就解、整張上屏、上游預設）／完整解碼（整張到齊才送解碼器，**CX10 現在就是這個**，選單灰色是實情）。
- 為什麼灰色：UI 層 AR9311 路徑硬編碼唯讀；解碼層分條/完整幀依賴串流解碼，只有 Rockchip VdecRK 回報 stream_supported，CX10 Wave5 VdecV4l2 為 false。只解鎖選單無效果、不做假解鎖。
- 完整幀移植：需改 kernel wave5 驅動加 runtime stream 實作，與 lou-base（lou kernel binary）衝突、自建 kernel 色偏未解；收益估 1–3ms 未量測；成功可能性 20–35%，建議不做。
- 分條移植：另需上半部通知、第二 video plane、halves renderer；收益為負——上游明文 halves 只在螢幕明顯快於影片時值得，100fps 配 60Hz 慢 +8 到 +16ms，CX10 60Hz 面板配 60/100/120fps 分條只會排隊更久；成功 <15% 且預期變差，建議不做。低延遲方向是 864p60 整數比＋LEAD 相位對齊。
- 字面跳幀：丟 AU 斷 P 幀參考鏈不可取；唯一安全丟 temporal 高層幀，前提串流有分層未驗證，眼鏡解碼器非已知瓶頸，成功 40–60%（若有分層），先不做、先抓串流看 temporal_id 分布。
- 狀態：評估結論不投入；未驗證 Wave5 整張解碼耗時、天空端 temporal_id 分布。

### nobeep probe（2026-12-16）無 beep 不開機一鍵探測工具
- 來源：`UPDATE-2026-12-16-nobeep-probe.md`
- 問題：偶爾通電無 beep 且不開機（2026-12-16 01:04 回報）；當下無 SSH，須通電前開始監看抓失敗輪。
- 工具：唯讀，UART 被動錄製不送字元（1152000，自動偵測 COM 優先 COM23，沒接 UART 也能跑分流較粗），SSH 只讀。用法：眼鏡斷電接 PC/UART，雙擊按 Enter 開始監看立刻通電，監看 45 秒（UART 第一筆、SSH port 斷→通），一輪結束斷電重複到抓到不開機；失敗輪問 beep/LED/背光/畫面，成功輪自動抓開機證據，單一 log 傳回。
- 分流判讀：UART 全無＋SSH 未通→電沒進 SoC/U-Boot 前（供電/接觸/電源鍵/PMIC 或 UART 接線，先確認成功輪 UART 有輸出）；停 U-Boot→沒載入 kernel；kernel 起沒到 init/SSH→驅動/rootfs/persist 卡；到 init 但 SSH 未通→卡網路/gadget，可能有開機只是沒畫面沒 beep。
- 實機結果：r77/r78/r79 文件均註無 beep probe 仍待測，**未確認**，偶爾無 beep 原因未查明。
- 狀態：候選工具，未實機。
