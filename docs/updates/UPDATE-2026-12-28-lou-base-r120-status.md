# lou-base r120 候選 + 2026-12-28 狀態更新

## 目前狀態（2026-12-28）

- **日常實機版：lou-base r118**（基底 kestrel-gnd 73a812c）。
  r118 → 原廠 18.21.17 → r118 往返已實機確認；r67 為確認過的
  fallback。日常建議鎖 Max Bandwidth 20 MHz（40 MHz 只近距離），
  720p60 目前最順。
- **最新候選：lou-base r120**，追上游 kestrel-gnd `d2bae93`
  （2026-12-24）。**未實機驗證**，先桌測、不要當日常版飛。
  製作腳本：`lou-base/make-lou-base-r120.py`；候選包
  （安裝器/.fwu）未附在本 repo。
- r119（追 c168183）同為未實機候選；r120 已包含 r119 的
  第一波改動，桌測優先 r120，r119 可跳過。

## r120 改了什麼、為什麼

gee_h 做了兩波 AR9311 CPU 降低改動；r118 兩波都沒有。
r120 = CX10 本地樹 merge 上游 d2bae93，只換 runtime 一個
變數：kernel / DTB / open8030.img（仍 ascent-vrx profile，
f401 profile 是另一變數、不要混測）/ open8030.json /
USB gallery 全部與 r118 相同。

- radio video start-code 只搜一次（d2bae93）：live 路徑
  每幀受惠；CX10 PS audio（fmt3）邏輯保留並適配。
- 第一波：錄影降成本、HUD canopy 更新率降低、執行緒排程。
- MP4 writer 少掃少 copy；encoder 提前開啟（修按 REC 卡一下）；
  1080p100 以上（>140 Mpix/s，含 864p120）直錄原始 stream
  不重編碼——這種 clip 只有一個 keyframe、相簿不能跳轉。
- Video Mode 新模式：1080p120、1080p50/720p50、4:3、
  Aspect Ratio / Field of View 選項，中文選單已翻譯
  （控制 ID 維持英文）。新模式在 CX10 1080p60 面板上的
  可用性未測，不要假設能用。
- USB live / PC screen / USB gallery 開機強制 OFF 保留。

Parity / 盲點（host 檢查）：legacy HUD 是否完全吃到 canopy
降更新率未確認；encoder cached 需要 fpvOS kernel patch 0050，
lou kernel 沒有、自動 fallback uncached（安全，拿不到好處）；
analog 選項標籤仍英文。host 驗證：runtime cross-build、
.fwu 結構/上限、安裝器 go vet/test、zip 解壓測試通過；
實機 link/CPU/卡頓/HUD 版面/錄影/聲音/配對全部未測。

.fwu 20,799,062 bytes，SHA-256
959e9d01d7c82205894690df96ed55dfc1316f7bd55a1295a3ba34a2e259aaaf
（分區上限 21,757,952）。異常退 r118，不要反覆刷候選版。

## 上游狀態（2026-12-28）

- fpvOS `next` 57a0ec5（12-27，GT Pro 4W 1080p120）；
  kestrel-gnd `next` 037a5d6（12-28，VRX Pro AUTO 降功率、
  RC Stick 選單、AR9311 FOLLOW 時鐘修正）；
  kestrel-air `next` a2bbeb6（12-28，Nexus X5；另有
  「影片不等 radio 直接送」09cc8a9，與 queue 尖峰方向一致、
  Lite+ 未實測）；Open8030 main c57b7bb / next 2cfe1ba
  （雙天線 STBC，Lite+ 單天線不適用）。以上新 commits
  全部未在 CX10/Lite+ 實機跑過，r120 只追到 d2bae93。
- 卡頓判讀更新：gee_h 實測 retx_count 改值延遲不變；
  尖峰跟隨 MCS 崩落與 radio queue，不是 retry 次數、
  也不是 decoder/frame buffering。方向：鎖 BW20、降
  bitrate cap、LOW LATENCY、queue deadline。

## 上游 PR 狀態（2026-12-28，皆 open、未 merge）

| PR | 狀態 |
|---|---|
| kestrel-gnd #49 / #50 | 已 merge 進 next（2026-12-22）；exact commits 未實機 |
| kestrel-gnd #51 DVR 錄天空端麥克風 | open，無 review；需 rebase + host tests |
| fpvOS #63 CX10 experimental board target | open，CHANGES_REQUESTED、有衝突；需 rebase + exact-head 實機測 |
| Open8030 #1 ascent-f401 profile | open，RF-unverified；f401 實機 link 測試待做 |
| kestrel-air #8 Lite+ 麥克風擷取 | open，無 review |
| lou #55 | 已關閉未 merge（被 #63 取代） |

gee_h 要求：請 merge 的 PR head 必須是實機測過的版本
（他沒有 CX10 可驗）。公開 WebFlasher 目前仍無 CX10/F401
target，不要代用 VRX/VRX Pro target。

## 英文版與私下測試邊界

- r118 全英文 UI 為候選；本 repo 只同步建置腳本
  （tools/cx10-install-lou-base-pc-src/build-r118-english.sh），
  英文 .fwu/exe 未附。
- 一位外部測試者（HipiFPV）經 gee_h 同意私下測試英文候選包：
  2026-12-26 回報配對、錄影、USB live、USB gallery 正常；
  問題：長按 REC 3 秒切 stock radio 黑屏（Lite+ 已 fpvOS、
  stock 側無可連對象，預期行為）、web flasher 驗證訊息、
  Air Unit Info 版本顯示不一致、PC Display 程式漏包（已補）。
  這是單一測試者結果，不等於公開發布或官方支援。
- 私下候選包（first-install / 英文完整包）維持不公開、
  不轉傳；公開發布等上游 merge 與實測版一致後再說。

---

# lou-base r120 candidate + status update 2026-12-28 [English version]

- Daily hardware build: lou-base r118 (kestrel-gnd 73a812c);
  r118 -> stock 18.21.17 -> r118 round trip confirmed, r67
  fallback. Lock Max Bandwidth 20 MHz for daily use, 720p60
  is currently the smoothest mode.
- Latest candidate: lou-base r120 tracking kestrel-gnd
  d2bae93 (2026-12-24), NOT hardware-verified; desk-test
  first. Build script: lou-base/make-lou-base-r120.py;
  installer/.fwu are not included in this repo. r119
  (c168183) is also an untested candidate and r120 includes
  its changes, so test r120 first.
- r120 changes only the runtime: radio start-code scan-once,
  recording/HUD CPU reductions, MP4 writer, encoder
  pre-open, direct-stream recording above 140 Mpix/s
  (single keyframe, no gallery seeking), new Video Modes
  (1080p120/50fps/4:3, untested on the 1080p60 panel).
  Kernel/DTB/open8030 (still the ascent-vrx profile) are
  unchanged from r118. Encoder cached buffers fall back to
  uncached on the lou kernel. .fwu 20,799,062 bytes,
  SHA-256 959e9d01...aaaf. Fall back to r118 on any issue.
- Upstream 2026-12-28: fpvOS next 57a0ec5, kestrel-gnd next
  037a5d6, kestrel-air next a2bbeb6, Open8030 main c57b7bb.
  None of the post-d2bae93 commits are hardware-tested on
  CX10/Lite+ yet. Stutter: gee_h measured that changing
  retx_count does not change latency; spikes follow MCS
  collapse and radio queueing.
- PRs (all open, none merged): kestrel-gnd #51 (no review),
  fpvOS #63 (changes requested, conflicts), Open8030 #1
  (RF-unverified, f401 link test pending), kestrel-air #8
  (no review); #49/#50 merged 2026-12-22, exact commits not
  hardware-tested. Public WebFlasher still has no CX10/F401
  target; do not substitute VRX targets.
- English UI: r118 full-English is a candidate; this repo
  carries the build script only. One external tester
  (HipiFPV), with gee_h's consent, privately tested the
  English candidate and reported pairing/recording/USB
  live/USB gallery working on 2026-12-26, with REC-switch
  black screen on the stock radio side (expected), flasher
  verification messages and a version-display mismatch.
  That is a single-tester result, not a public release.
  Private candidate packages stay private and must not be
  redistributed.
