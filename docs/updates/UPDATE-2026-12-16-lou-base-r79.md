# lou-base r79 候選：HUD 更新節流（未實機）

## 使用者回報
LEAD 好一些；關 HUD 後卡頓幾乎沒有。另問 720 無 120、864 無 60、1080 無 120。

## 原因（HUD）
鏈路/飛行數值幾乎每 UI 幀都變，HUD renderer + LVGL 重繪 + overlay copy
最高 60Hz，與解碼/顯示搶 A53 與記憶體頻寬。關 HUD 即停這條路，卡頓消失。

## 解法
飛行中（選單關閉）HUD + Betaflight OSD 刷新節流至 10Hz（100ms）；
選單開啟、HUD 開關、相簿回放即時。數值是讀數，100ms 無感。

## 解析度選項（查證，非缺漏）
模式由天空端定義：720p60、720p100、864p120、864p144、1080p60、1080p100。
720p100/1080p100 線上送 120、實際跑 100（上游刻意標 100）；
864 只有 120/144。無 864p60、真 720p120、真 1080p120，
加假選項會要求天空端不支援的感測模式，故不加。

## 驗證（host）
交叉編譯 481 目標 PASS；go vet/test 中英 PASS。

## 檔案
- cx10-install-lou-base-r79.exe SHA-256 2f680a8360d024cb4c2c316641a5f8fe4ca3501d6a85a31947b4b1d8b244aa96
- cx10-install-lou-base-r79-en.exe SHA-256 bab289e8445585d87d6c76c867f001097da72525bbe572576a7687f1c3080187
- fpvos-cx10-lou-base-r79.fwu 21,228,588 bytes SHA-256 89bea35efc568527b11ab9b62a3b6b2d372928a88442b9c035531ab032f01568（餘裕 529,364）
- runtime 8,044,544 SHA-256 da2aa5ed925901711ee909970ace79023c673d49e1703a2b80f9dd97bee4f064
- patch analysis/lou-base/r79-hud-throttle.patch

## 測試步驟
1. 刷 r79，864p120 + LEAD + HUD 開，比較卡頓 vs r78 HUD 開 / HUD 關。
2. HUD 數值應正常更新（10Hz），選單開啟即時。
3. 異常退 r78/r67。r77 編號、無 beep probe 仍待測。
