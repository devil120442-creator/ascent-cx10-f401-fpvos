# lou-base r17（2026-12-13）【已取消】

> **2026-12-13 使用者取消 HUD 改動**（反烏龜指標、GPS 時速/高度計）。
> 目前版回到 **r16 行為**：`cx10-install-lou-base.exe` 已換回內嵌
> r16 .fwu（SHA-256 `72883b12…cf9a7`，exe `70d89a9e…cbe2`，
> 英文版 `d113afe3…5980`，與原始 r16 交付一致）。
> 已刷 r17 的裝置刷回 r16 exe 即回復。r17 .fwu 與本文件保留作紀錄，
> 不再作為目前版交付。

## HUD 反烏龜指標 + GPS 時速/高度計

以 r16 為基底，只重編 zh runtime。

- 反烏龜（FLIP OVER AFTER CRASH，Betaflight box permanent id 35）：
  `msp_telem.cpp` 解析 flight mode flags 新增 turtle，模式字串顯示
  `TURT`（優先序 RESC > FAIL > TURT > ANGL/HOR/ACRO），HUD 左側
  state 顯示 `TURTLE`，metrics 新增 TURTLE ON/OFF，錄影 HUD 資料
  同步記錄 `flight.turtle`。
- GPS 只加時速與高度計（使用者指定，不顯示座標/衛星數/home）：
  時速為既有右側 primary（km/h，GPS fix 時取 MSP_RAW_GPS 速度），
  高度計新增於左側 detail 列 `ALT <m>`（MSP_ALTITUDE 相對高度）。
  GPS 欄位（fix/sats/lat/lon/home）原本已解碼但 HUD 未畫，本版
  依需求只畫 speed/alt。

## 交付

- `fpvos-cx10-lou-base-r17.fwu` 21,424,829 bytes
  SHA-256 `ec4a40e10c6154da4ab2729984ccc8eca8eb385e8b293d2958424b3a0c5a48be`
- `cx10-install-lou-base.exe` SHA-256 `ce4ae0b3…a76`（go vet 中/英、test PASS）
- `cx10-install-lou-base-en.exe` SHA-256 `df82c1bf…501`（English version）
- 打包腳本 `analysis/lou-base/make-lou-base-r17.py`

## 驗證

刷 r17 → 連 fpvOS 天空端：HUD 左側見 `ALT` 高度、右側時速；
切反烏龜模式（需 DShot + 飛控 Modes 設定）HUD 顯示 `TURTLE`/`TURT`；
r16 錄影延時/斷訊續錄、中文選單、自動錄影不變。
