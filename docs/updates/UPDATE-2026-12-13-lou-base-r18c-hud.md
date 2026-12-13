# lou-base r18c HUD（2026-12-13）

基底 r18b-hud，只重編 zh runtime。kernel/DTB 不變（DTB `5277ef5b…`）。

## 變更（使用者指示）

- **取消反烏龜箭頭標示**：移除 hud_data.cpp 的 `[ 箭頭 ]` 顯示區塊，
  detail 列不再出現反烏龜方向。遙測管線保留（不影響顯示）。
- **眼鏡電壓精校**：r18b 顯示 9.00V、電表實測 8.116V →
  ratio 預設 16380 × 8.116 / 9.00 = **14771 permille**
  （`app/ascent_main.cpp` cx10_vin_mv）。仍可由
  `/persist/fpvos/cx10-vin-ratio` 或 `/mnt/sd/fpvos/cx10-vin-ratio` 覆蓋。
  注意：若裝置上已存在 ratio 覆蓋檔，預設值不會生效，需刪除或改 14771。
- 其餘 r18b 功能不變：GPS 時速/高度、ARMED/DISARMED、
  未連天空端也顯示眼鏡電壓。

## 交付

- `analysis/lou-base/fpvos-cx10-lou-base-r18c-hud.fwu` 21,428,733 bytes
  SHA-256 `5056208fea7ae61c7e2fc35b019ec6a5f73f523c7914f3eac0726d3084a62e3d`
- zh runtime 8,257,536 bytes SHA-256 `8484a7ef…285d7`
- `upstream-integration/cx10-install-lou-base-r18c-hud.exe`
  SHA-256 `91c29edbee50a468149aba2fca35f5ce5c929d66508ab86d69d369a4568601da`
- `upstream-integration/cx10-install-lou-base-r18c-hud-en.exe`（English version）
  SHA-256 `b0702f184fc7d2fdcfee693a03e1d647b96430b9c4f1fd3867fee42a957139af`
  （go vet 中/英、go test PASS）
- 打包 `analysis/lou-base/make-lou-base-r18c-hud.py`；
  exe 建置 `cx10-install-lou-base-pc-src/build-r18c-hud.sh`
- r16b 回復 exe 未動。

## 驗證

1. 刷 r18c-hud，等背光 10–20 秒。
2. 不連天空端：左下眼鏡電壓應約 8.12V（與電表 8.116V 對照）。
3. 連天空端切反烏龜：左側 detail 列不應再出現 `[ 箭頭 ]`。
4. 異常刷回 r16b。
