# CX10 PR 包子任務 B：kestrel-gnd runtime patches 盤點

日期：2026-12-16。範圍：Rebase 上游 kestrel-gnd `73a812c` 之上的 runtime 改動
（r68c、r70–r77；r69 無獨立 patch，內容併入 r71 累積 patch）。
來源：`~/workspace/fpvOS-ascent-goggles/analysis/lou-base/r*.patch`、
實際工作樹 `~/workspace/.fpvos-build/output/kestrel-runtime/work-rebase/kestrel-gnd`
（HEAD=`73a812c`，改動全未 commit）、各版 `UPDATE-2026-12-1*-lou-base-r*.md`。
公開 repo `~/workspace/ascent-cx10-f401-fpvos/patches/` 的 9 個 patch 與本地逐 byte 相同。
本文件只盤點與建議切分，不實際送 PR。

## 0. 最重要的結構事實：patch 不是增量序列

- 只有 r68c、r70 是乾淨的增量 patch。r71、r73、r74、r75、r76 是
  **對上游 73a812c 的累積 diff**（含先前所有功能）；r72、r77 只含 2／5 個檔案，
  但那幾個檔案也是對上游的累積版（r72 的 `ascent_main.cpp` 含 r70 電壓碼；
  r77 的 `stream_recorder.cpp`/`cmake/ascent.cmake` 含 r76 音頻碼）。
  依序 `git apply` 全部 patch 會衝突／重複，不能當 commit 序列用。
- patch 不完整、單靠 patch 建不起來：新增檔案多為 untracked、未進 patch
  （r71 起引用 `tools/zh_chars.txt`，到 r75 才以 2 行進 patch；r76 缺
  `dvr/g726.hpp`、`dvr/aac_encoder.{hpp,cpp}`、`third_party/vo-aacenc/`、
  `tools/test/audio_record_test.cpp`；r77 缺 `dvr/recording_name.hpp`、
  `tools/test/recording_name_test.cpp`）。
- 最終工作樹全貌（r77 狀態）：61 個 tracked 檔 +1666/−672，
  加 87 個 untracked 檔（vo-aacenc 80 檔／856K，其餘 7 檔）。
  送上游前必須從工作樹重新切 commit，不要修補這些 patch 檔。

## 1. 逐 patch 盤點

| patch | 檔案 | +/− | 性質 | 目的 | 實機狀態 |
|---|---|---|---|---|---|
| r68c-gnd401-panel | 3 | +118/−9 | 增量、乾淨 | 前面板按鍵：`bsp/ascent_panel.hpp` 新增 gnd401（compatible `caddx,ascent-f401`、I2C-1 0x54 reg0、原廠 8 鍵表 400–1800mV±89，ESC 600=Back、MATCH 1800=Link、無 LINK GPIO）；`platform/ascent_panel.cpp` board_is 分支＋ADC retry-open（200ms 重試、10s 印因）；panel test +15 行 | 使用者確認正常 |
| （r69 無 patch） | — | — | 併入 r71 | 中文選單首版（zh_chars 328 字、font bake CJK、atlas 上限、has_cjk）＋相簿 legacy HUD decode＋回放尺寸放寬 | 進行中未逐項確認 |
| r70-voltage-clock | 3 | +116/−1 | 增量，但非 git diff 格式（`--- /tmp/*.orig`、路徑缺 `app/` 前綴） | 眼鏡電壓：`ascent_main.cpp` /dev/mem 直讀 SAR ADC ch1（vendor sequence、64 取樣去頭尾、ratio 15216 可由 `/persist/fpvos/cx10-vin-ratio` 覆寫），僅 SupplyReader 回 0 且 compatible 為 f401 時 fallback；時鐘：`region_controls.hpp` clock_hour/minute（clock_settime 立即生效，rootfs `S47cx10-clock` 同步 PCF8563）＋ menu_rows SYSTEM 時間列（已含中文「小時/分鐘」） | 候選，未逐項確認 |
| r71-zh-options | 27 | +637/−395 | **累積**（r68c+r69+r70+本版） | 選項值與 help 說明全面中文化（menu_rows 285 行、model、receiver、channel、refresh_sync_menu、osd_menu_rows、view 等）；zh_chars 328→558 | 候選 |
| r72-refresh-sync-pacing | 2 | +135/−5 | 2 檔累積版 | Refresh Sync 持久化：無 EDID 時固定鍵 `display_lock_cx10-f401`、CX10 預設 OFF；cx10_pacing：`ar9311_screen.cpp` model 含 Goggles L/CX10/F401 時 trim=0、2:1 且 OFF 時 in-order queue（≤2 張）、5s log | 卡頓「有好一點但差別不大」 |
| r73-profile-pacing-ab | 28 | +710/−405 | **累積** | 固定校準 profile `cx10-f401`（Calibrate Screen 可跑、結果存 `screen_cal_*_cx10-f401`）；CX10 永不 FOLLOW（can_follow false、set_sync_mode 強制 follow_ok=false）；pacing A/B：`/tmp/cx10-pacing-newest` 存在時 newest-first | 螢幕校準完成（使用者確認） |
| r74-zh-glyph | 42 | +868/−563 | **累積** | 校準流程/相簿/統計/技巧庫等剩餘說明中文化（196 處）；zh_chars 558→587、全形標點入子集 | 候選 |
| r75-glyph-audit | 43 | +890/−564 | **累積**（含 zh_chars.txt） | 字形 bug 修復：`ui_font_bake.py` icon 判斷 `code>=0xE000` 誤判全形標點（U+FF08 等）→ 精確 `{0xE000,0xE001,0xE002}` 三處；CJK filter 改收 zh_chars 全部非 ASCII（補地區名 Å ô ’ ç é）；`perspective_text.cpp` has_cjk 逐 codepoint；zh_chars 587→607 | 使用者確認「字符ok」 |
| r76-audio | 58 tracked | +1625/−632 | **累積**＋缺 untracked 新檔 | 雙模式錄影音頻眼鏡端：radio cmd43（CMD_SET_AUDIO_SEND_EN、port2 type6 ctrl、port3 PS type2 入口、magic 守衛）；recorder fmt3 G.726LE 24kbps/3bit/8kHz LSB-first 解碼→AAC（vendored vo-aacenc 0.1.3 Apache-2.0）、fmt2 passthrough、pts 對齊/靜音填補；export 音軌 passthrough；dvr_recover 雙軌 fragmented 修復；DVR>錄音選單（預設 OFF、external control `dvr_audio_record`）；zh_chars→611（麥克風） | 使用者確認「有聲音」（模式未註明） |
| r77-numbered-names | 5 | +379/−44 | 5 檔累積版＋缺 untracked 新檔 | 錄影編號檔名 `fpvOS_NNNN.mp4`（_screen／RAW .h265）：下一號=卡上最高+1、sidecar 計入、刪號不重用、舊時間戳檔不誤讀；StreamRecorder 與 DvrRecorder 兩路徑；相簿依 mtime 排序；SD log 維持時間戳 | **未實機確認** |

最終樹中各功能主要落點（tracked +/−）：音頻 `dvr/stream_recorder.cpp` +333/−7、
`dvr/export_source.cpp` +76/−26、`dvr/dvr_recover.cpp` +69/−35、radio 三檔 +97；
`app/ascent_main.cpp` +140/−7（電壓 71 行、profile/sync 約 40 行、音頻接線約 30 行）；
中文翻譯散布約 35 檔（menu_rows +129/−158 最大）；按鍵 panel 兩檔 +103/−9；
pacing `display/ar9311_screen.cpp` +45/−3；編號 `dvr/dvr.{hpp,cpp}` +28/−29＋
recording_name.hpp 74 行（untracked）。

## 2. CX10 專屬 vs 通用

**CX10 專屬（應 gate 在 board 判斷後，屬 CX10 target 的一部分）：**
- 前面板按鍵 gnd401（I2C-1 0x54、8 鍵表）— 乾淨、已有 test。
- SAR ADC 電壓 fallback（/dev/mem、ratio 檔）— 專屬且手段粗糙（見 §3）。
- 固定 profile `cx10-f401`＋永不 FOLLOW＋Refresh Sync 預設 OFF。
- cx10_pacing（trim=0、2:1 in-order）— 行為專屬，偵測方式待改（見 §3）。

**通用（對所有 kestrel-gnd 板子有價值，可獨立 PR）：**
- 字形烘焙 bug 修復（icon 精確判斷、全形標點、地區名字元被丟棄）—
  純 bugfix，不帶中文翻譯也能送；has_cjk 逐 codepoint 同理。
- font_atlas 上限放寬（256→1024 glyph、1MiB→4MiB、文字 256→1024 bytes）。
- 相簿 legacy HUD decode fallback（`hud_protocol.cpp` +43）；
  回放尺寸放寬（`stream_player.cpp`，864p 等可播、安全上限保留）。
- 錄影音頻整套（cmd43、G.726LE→AAC、export/recover 雙軌）— stock 與
  Open8030 天空端都適用、預設 OFF；是功能 PR 不是 CX10 專屬。
- 錄影編號檔名 — 通用但屬**全板行為變更**（取代時間戳），政策性最高。
- 手動時鐘設定（clock_hour/minute）— 無 NTP 的板子都可用，但目前依賴
  rootfs `S47cx10-clock` 寫 PCF8563，kestrel-gnd 內不完整。

**可泛化後送（現在寫死 CX10，上游多半會要求抽象）：**
- 無 EDID 固定 profile：泛化為「內建面板無 EDID 時用 board 固定 ID」
  而非 `cx10_board()` 特判。
- 電壓 fallback：應進 BSP（supply reader per-board），而非 ascent_main 內
  /dev/mem＋compatible 字串解析；`cx10_board()` 與 panel 的 `board_is`
  重複實作，應統一成 BSP board id。
- pacing：model 字串 `strstr("Goggles L"/"CX10"/"F401")` 脆弱，應改
  board capability 旗標。

## 3. 送上游前需拆分／清理事項

1. **中文翻譯必須獨立、且先談機制**：現況是把英文 UI 字串整批換成中文的
   「中文 fork」，約 35 檔、menu_rows 一檔 ±287 行。上游若直接收，
   所有板子變中文。所以：(a) 先以 issue 問 gee_h 要 i18n 框架、
   build variant 還是語言設定；(b) 字形/atlas 基礎建設（bake CJK 子集、
   has_cjk、atlas 上限、icon bugfix）可先獨立 PR，不含翻譯字串；
   (c) 翻譯字串最後、依 (a) 結論重做。r70 時鐘列的「小時/分鐘」、
   r76「錄音/麥克風」等中文也須從功能 PR 剝出、功能 PR 先用英文。
2. **控制 ID 審計**：現行做法正確（`external("refresh_sync","刷新同步",…)`，
   ID 英文、顯示中文；Video Mode/Max Bitrate 等 external id 未譯）。
   但送出前需機械審計：翻譯過的 choice 值（FULL→完整幀等
   `frame_mode_label`、BEEP/SCREEN/BOTH、IDLE ONLY…）與
   `sync_verified::why_not` 錯誤字串，確認沒有任何地方拿顯示字串做
   比較/查詢/存檔（過去譯到控制 ID 曾弄壞 video-mode 可用性）。
   建議附一支 grep 審計腳本結果在 PR 說明。
3. **字形烘焙可重現性**：`ui_profiles_bake.py` 寫死
   `/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc`、只烘
   pixels=40 一個 atlas；CI/他人機器未必有此字型。需改為參數/偵測＋
   缺字型時明確失敗，並附 Noto CJK 的 OFL 授權說明（現只有 canopy OFL）。
   zh_chars.txt 611 字、2 行（第二行僅「麥克風」），格式可接受但應註明
   由 `verify-glyphs.py` 全字掃描維護；該腳本目前不在 kestrel-gnd 樹內，
   應一併進 tools/ 或 test。font_atlas 錯誤訊息仍寫「exceeds 256 bytes」
   與新上限 1024 不符，一併改。
4. **註解去內部化**：大量註解引用 rNN 版號、pre-rebase、work-zh、
   「CX10 r42」等內部脈絡；上游版改寫為硬體事實與理由（多數註解內容
   本身很好，只需去版號）。`/tmp/cx10-pacing-newest` A/B 開關、
   每分鐘 `cx10-vin:` printf、ratio 覆寫檔路徑（/persist、/mnt/sd）
   都要嘛移除、要嘛在 PR 說明中辯護。
5. **pacing 先別送**：上游 next 已往 newest-first 走（94ab4ab 拿掉
   in-order；next 已到 2685b58），與 cx10_pacing 方向相反，且戶外
   A/B 未做、體感差異小。建議先 rebase 到目前 upstream next、
   戶外同條件 A/B 後再決定是 PR、RFC issue 還是放棄；profile/持久化
   部分（r72/r73 的 ascent_main）與 pacing 拆開，前者可先送。
6. **音頻 vendoring 先談**：vo-aacenc 80 檔 vendored（授權 COPYING 與
   README.fpvos 齊全、來源 hash 有記）是最大包袱；上游可能偏好
   Buildroot package/系統函式庫。先 issue 確認再送。cmd43 協定需文件化，
   且依賴天空端（stock 原生支援、Open8030 需 patched kestrel-air）
   — 眼鏡端 PR 說明要寫清配對關係、預設 OFF、OFF 時檔案與現行完全相同。
   附 audio_record_test（285 行，host PASS）是加分項。
7. **編號檔名政策**：全板預設改名影響相簿排序、loop 刪除、使用者習慣；
   建議先問是否要 setting 開關（預設維持時間戳、CX10 預設編號之類），
   且 r77 尚未實機確認，確認後再送。recording_name_test（32 行）附上。
8. **時鐘完整性**：kestrel-gnd 只有設定 UI＋clock_settime，PCF8563
   同步在 rootfs 腳本；PR 需說明或一併處理 RTC 寫回，否則重開機遺失
   的板子會覺得功能壞掉。
9. **測試缺口**：已有 panel/audio/recording_name host test；
   電壓、時鐘、profile 持久化、pacing、字形皆無自動測試 —
   字形至少把 verify-glyphs 掃描做成可跑的檢查。
10. **Rebase 成本**：基底 73a812c 已落後 upstream next（2685b58）；
    所有 PR 前先 rebase 工作樹、逐功能重切 commit 並重跑 host test＋
    交叉編譯，實機至少確認按鍵/連線/錄影一輪（r77 編號先補確認）。

## 4. 建議 PR 切分與順序

前置（不送 PR）：rebase 到 upstream next → 從工作樹重切 commit
（git add 全部 untracked）→ 補 r77 實機確認、pacing 戶外 A/B。

1. **gnd401 前面板按鍵**（r68c 原樣，3 檔 +118/−9）— CX10 target 的
   阻擋項、最小、最乾淨、已實機確認，第一個送。
2. **字形/atlas 基礎建設＋bugfix**（ui_font_bake icon 精確判斷與
   非 ASCII 收字、perspective has_cjk、font_atlas 上限；不含 zh 翻譯、
   zh_chars 可先不進或僅作範例）— 通用 bugfix，易審。
3. **相簿 legacy HUD＋回放尺寸放寬**（hud_protocol、stream_player，
   約 +49/−4）— 小而通用；回放放寬的安全上限在說明中辯護。
4. **無 EDID 固定 profile／Refresh Sync 持久化**（ascent_main 部分，
   泛化 board 判斷、FOLLOW 禁用改 capability）— 不含 pacing。
5. **CX10 電壓（BSP 化後）**與**手動時鐘**，拆兩個 PR；
   時鐘 PR 附 RTC 寫回說明，UI 先英文。
6. **錄影音頻**（先 issue 談 vo-aacenc vendoring 與 cmd43 文件；
   含 radio/recorder/export/recover/test，預設 OFF）— 最大功能 PR，
   與 kestrel-air 端改動在說明中互相引用。
7. **錄影編號檔名**（先確認政策/開關；實機確認後送）。
8. **中文翻譯**（最後；先有 i18n 機制結論。字形子集烘焙接線
   ——ui_profiles_bake 的 CJK 參數、zh_chars.txt、cmake 依賴——
   可隨此 PR 或在第 2 步以 opt-in 形式先進）。

暫緩：cx10_pacing（等 A/B 與上游方向定案，可能只發 RFC）。

## 5. 一句話摘要

9 個 patch 實際是「2 個增量＋7 個累積快照」，且缺 untracked 新檔、
單獨建不起來；真正可送的是工作樹的 61 tracked＋87 untracked 檔，
須 rebase 後重切。按鍵、字形 bugfix、legacy HUD/回放可立即切小 PR；
音頻與編號先談政策（vendoring／全板改名）；中文翻譯是語言 fork、
必須獨立且先定 i18n 機制，控制 ID 目前守住英文但送出前要機械審計；
pacing 與上游方向相反，先 A/B 再決定。
