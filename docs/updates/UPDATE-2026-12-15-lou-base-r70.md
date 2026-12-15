# lou-base r70（2026-12-15）眼鏡電壓＋調整時間，候選未實機

## 原因
r69 HUD 左邊沒有眼鏡電壓：上游新版 SupplyReader 只讀 BSP 指定的
hwmon `ar9311_temp/in0_input`，CX10 DTB 無 vin-channel（啟用曾兩次
黑屏），該輸入不存在，回傳 0，RX SUPPLY 不顯示。調整時間功能
（SYSTEM 小時/分鐘）Rebase 後也未接回。

## 解法
- 電壓：移植 pre-rebase scheme B `cx10_vin_mv()` 到 ascent_main，
  /dev/mem 直讀 SAR ADC ch1（vendor sequence、64 取樣去頭尾平均、
  ratio 預設 15216 可由 /persist/fpvos/cx10-vin-ratio 覆寫、每分鐘
  log `cx10-vin:`）。僅在 SupplyReader 回 0 且 compatible 為
  `caddx,ascent-f401` 時 fallback，不影響其他板。電壓偏移選單
  （calibrated_voltage_mv）照常套用。
- 時間：region_controls owns/update/apply 接回 `clock_hour`/
  `clock_minute`（0-23/0-59，clock_settime 立即生效，
  S47cx10-clock 同步寫入 PCF8563）；menu_rows SYSTEM 加「時間」
  heading＋小時/分鐘列（字形已在子集內）。
- diff：analysis/lou-base/r70-voltage-clock.patch

## 檔案
- cx10-install-lou-base-r70.exe（中文）SHA-256 31d5dd329848466babacc36d520bd40fe5389304939b5c0138f66cf859dfa7d5
- cx10-install-lou-base-r70-en.exe（English）SHA-256 68ae7060c9531a9477017421907819ee9d4803330b446bba90fb7e19cdd4d323
- fpvos-cx10-lou-base-r70.fwu 21,055,114 bytes SHA-256 fea06938540abaf0bbc770878e30337f2eda67b311d0b08285fe28c109489cd5（餘裕 702,838）
- runtime 瘦身 7,868,416 bytes SHA-256 2ba3656a78e8c32956499d39ef9f914744e4b81e7c22eed48c442277936aee1b

交叉編譯 450 目標通過，go vet/test 中英 PASS。
判讀：HUD 左邊 RX SUPPLY 顯示眼鏡電壓（未連線也應顯示）；
SYSTEM > 時間 > 小時/分鐘可調，改後時鐘立即變、重開機保留。
異常退 r67（r69 電壓/時間缺，勿當此項 fallback）。
