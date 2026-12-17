# lou-base r90：HUD 重繪率選項 + 連不上/反覆重開監看工具（候選，未實機確認）

## 背景

r89 室外實測（使用者 2026-12-17）：開 HUD 時 120 仍比 60 卡一點、
LEAD 與 OFF 幾乎沒差；關 HUD 時 120+LEAD 最順、120 OFF 第二、
60 的 LEAD/OFF 差不多。HUD 重繪仍是 120 卡頓的主要嫌疑，r79 起
固定節流 10Hz。使用者問能否做成選項——r90 做成選項，可自行
往下調（更順）或往上調（數值更即時）對照。

另有回報連不上圖傳、反覆重開（對象/階段未明），附唯讀監看工具
分流，不先猜根因。

## 做法

- 眼鏡 r90（r89 基底，只換 runtime，kernel/DTB/MAC/watchdog 不變）：
  DISPLAY > HUD 重繪，2/5/10/20/60 Hz，預設 10（同 r79–r89 行為，
  不改預設不變順暢度）。飛行中（選單關閉）HUD + Betaflight OSD
  依此率更新；選單開啟、HUD 開關、相簿回放仍即時。設定持久保存
  （`hud_refresh_hz`），重開機保留；非法值回 10。60 Hz 等於不節流。
  建議對照：864p120 + LEAD + HUD 開，分別試 10（現況）→ 5 → 2，
  看卡頓與數值延遲；2 Hz 數值 0.5 秒才跳一次，警告類數值
  （電壓/鏈路）反應較慢，飛行慎用。
- 連不上/反覆重開監看工具 `cx10-nolink-watch.exe`（中文）/
  `cx10-nolink-watch-en.exe`（English version）：唯讀，USB SSH
  每 5 秒讀眼鏡 uptime/boot_id/kestrel pid/配對數/pc_screen、
  usb_stream、hud_refresh 設定/鏈路 log 尾段，監看 3 分鐘，
  單一 log。判讀分五類：整機重開（boot_id/uptime 歸零）、
  kestrel 程序重啟（pid 變）、SSH/USB 中斷、眼鏡穩定只是連不上
  （配對/stock-Open8030 模式/天空端供電天線）、全程 SSH 不通。
  工具不寫入眼鏡。

## 檔案

- `cx10-install-lou-base-r90.exe` SHA-256 `1116f4a99119e10db922ef0b0f87e10813a8c65ad59386c18bce01eb45003403`
- `cx10-install-lou-base-r90-en.exe`（English version）SHA-256 `be53e4d46b36506464be9733f1c1e391a6d6e88678c0de84adbf672ef2d6e83d`
- `cx10-nolink-watch.exe` SHA-256 `2423b5421e08c3224701a29854c6ff5910dfc7fd5cf054871df9a5717ae6462d`
- `cx10-nolink-watch-en.exe`（English version）SHA-256 `494dbc21253ba972ce8d5b06dd90352ea813bf6b667970d9d5f6f2d2f789c2d9`
- `.fwu` 21,251,271 bytes，SHA-256 `6d612b055f16c50b2c1e38ed0534781b7aa7d7493ece845bdaf4a286bb3c4cc2`（分區餘裕 506,681）
- runtime SHA-256 `9004b436d0e6a0971da9a18ad26fc61a355989d5a09701a7194cf9af2e77defe`

## 驗證（host）

- runtime aarch64 交叉建置成功；squashfs 內 kestrel-gnd 含
  `hud_refresh` 字串；新中文（HUD 重繪/說明）逐字查字形子集全在。
- 打包斷言 r89 基底雜湊/watchdog/CRC/分區上限通過；
  安裝器 go vet/test 中英 PASS；監看工具 go vet/test 中英 PASS
  （parse + 五類判讀分類單元測試）。
- patch 完整含五檔：hud/settings、ui/model、ui/menu_rows、
  ui_lvgl/view、app/ascent_main（選單/設定/套用/控制值）。
- 未實機：選單出現與切換、重開保留、各 Hz 順暢度對照、
  連不上/反覆重開的實際分類（等監看 log）。

## 使用步驟

1. 先查連不上：眼鏡開機 USB 連 PC、天空端照常開機重現狀態，
   雙擊 `cx10-nolink-watch.exe` 監看 3 分鐘，期間不拔線不切模式；
   記下眼鏡畫面是重開（logo 重現）/閃斷/一直 Ready 連不上，
   log 傳回。先不要刷 r90，避免混變數。
2. 刷 r90：雙擊安裝器，DISPLAY > HUD 重繪先確認顯示 10 Hz。
3. 864p120 + LEAD + HUD 開，依序試 5 Hz、2 Hz、20 Hz，
   同場景對照卡頓與數值更新；選定後重開機確認保留。
4. 異常退 r89/r88/r67，回報選單照片與對照結果。

---

# lou-base r90: HUD refresh-rate option + no-link/reboot watch tool (candidate, not hardware-confirmed)

## Background

r89 outdoor test (user, 2026-12-17): with HUD on, 120 still
stutters slightly more than 60 and LEAD vs OFF barely differs;
with HUD off, 120+LEAD is smoothest, 120 OFF second, 60 LEAD/OFF
about equal. HUD redraw remains the prime 120 stutter suspect;
it has been throttled at a fixed 10 Hz since r79. Asked whether
it can be an option — r90 makes it one, adjustable down
(smoother) or up (fresher values) for comparison.

A separate report of no link to the air unit with repeated
rebooting (which end/stage unclear) gets a read-only watch tool
to classify it before guessing a cause.

## How it works

- Goggles r90 (r89 base, runtime only; kernel/DTB/MAC/watchdog
  unchanged): DISPLAY > HUD refresh, 2/5/10/20/60 Hz, default 10
  (same behaviour as r79-r89). While flying (menu closed) HUD +
  Betaflight OSD update at that rate; menu, HUD toggle and
  gallery replay stay immediate. Persisted (`hud_refresh_hz`),
  survives reboot; invalid values fall back to 10. 60 Hz is
  effectively unthrottled. Suggested comparison: 864p120 + LEAD
  + HUD on, try 10 (current) -> 5 -> 2 for stutter vs value lag;
  at 2 Hz values step every 0.5 s, warning values (voltage/link)
  react slower — care in flight.
- No-link/reboot watch tool `cx10-nolink-watch.exe` (Chinese) /
  `cx10-nolink-watch-en.exe` (English version): read-only, polls
  goggles uptime/boot_id/kestrel pid/paired count/pc_screen,
  usb_stream, hud_refresh settings/link log tail over USB SSH
  every 5 s for 3 minutes, one log. Verdict classes: whole-
  goggles reboot (boot_id/uptime reset), kestrel restart (pid
  change), SSH/USB loss, stable goggles simply not linking
  (pairing/stock-Open8030 mode/air-unit power/antenna), SSH never
  up. Writes nothing to the goggles.

## Files

- `cx10-install-lou-base-r90.exe` SHA-256 `1116f4a99119e10db922ef0b0f87e10813a8c65ad59386c18bce01eb45003403`
- `cx10-install-lou-base-r90-en.exe` (English version) SHA-256 `be53e4d46b36506464be9733f1c1e391a6d6e88678c0de84adbf672ef2d6e83d`
- `cx10-nolink-watch.exe` SHA-256 `2423b5421e08c3224701a29854c6ff5910dfc7fd5cf054871df9a5717ae6462d`
- `cx10-nolink-watch-en.exe` (English version) SHA-256 `494dbc21253ba972ce8d5b06dd90352ea813bf6b667970d9d5f6f2d2f789c2d9`
- `.fwu` 21,251,271 bytes, SHA-256 `6d612b055f16c50b2c1e38ed0534781b7aa7d7493ece845bdaf4a286bb3c4cc2` (partition headroom 506,681)
- runtime SHA-256 `9004b436d0e6a0971da9a18ad26fc61a355989d5a09701a7194cf9af2e77defe`

## Verification (host)

- aarch64 runtime cross-build succeeds; kestrel-gnd in the
  squashfs contains the `hud_refresh` strings; new Chinese
  (menu label/help) checked character by character against the
  glyph subset, all present.
- Packaging assertions (r89 base hash, watchdog, CRC, partition
  limit) pass; installer go vet/test pass zh/en; watch tool
  go vet/test pass zh/en (parse + five-class verdict tests).
- The patch is complete across five files: hud/settings,
  ui/model, ui/menu_rows, ui_lvgl/view, app/ascent_main
  (menu/setting/apply/control value).
- Not on hardware yet: menu presence/switching, reboot
  persistence, per-Hz smoothness comparison, and the actual
  no-link/reboot classification (awaiting the watch log).

## Steps

1. No-link first: goggles on, USB to PC, air unit powered as
   usual reproducing the state; double-click
   `cx10-nolink-watch.exe`, watch 3 minutes without unplugging
   or switching modes; note reboot (logo again) / flicker /
   stuck Ready, send the log back. Do not flash r90 first —
   avoid mixing variables.
2. Flash r90 with the installer; DISPLAY > HUD refresh should
   show 10 Hz.
3. 864p120 + LEAD + HUD on: try 5 Hz, 2 Hz, 20 Hz in the same
   scene for stutter vs value updates; reboot and confirm the
   choice persists.
4. On any issue fall back to r89/r88/r67; send a menu photo and
   the comparison result.
