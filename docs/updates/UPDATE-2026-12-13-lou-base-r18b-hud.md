# lou-base r18b HUD 修正版（2026-12-13）

基底 r18-hud，只重編 zh runtime。kernel/DTB 不變（DTB `5277ef5b…`）。

## 修正

- **反烏龜箭頭位置**：只在反烏龜模式（FLIP OVER AFTER CRASH）啟用且
  遙測新鮮時顯示，位於左側 HUD detail 列**開頭**，格式 `[ ^ ]`
  （八方向 ASCII：`^ ^> > v> v v< < ^<`，指向天空在機身座標的方向）。
  r18 原本在 detail 列尾端、無括號，不易找到。未啟用反烏龜時不顯示。
- **眼鏡電壓校準**：實際供電 8.19V、r18 顯示 0.5V（pin 電壓）→
  ratio 預設改 **16380 permille**（8190/500×1000），顯示改兩位小數。
  pin 顯示解析度 0.1V，ratio 有 ±10% 不確定；精校可寫
  `/persist/fpvos/cx10-vin-ratio` 覆蓋預設。
- **未連天空端也顯示眼鏡電壓**：未連時 link_visual 原本隱藏 HUD
  panel；現左 panel 在有本地電壓讀值時強制可見，左下 VRX 溫度旁
  顯示供電電壓。

## 交付

- `analysis/lou-base/fpvos-cx10-lou-base-r18b-hud.fwu` 21,444,653 bytes
  SHA-256 `91e3afab657016742fa5956a20a8a11e82e63f0e54e56619e24deee1ceef296a`
- zh runtime 8,269,824 bytes SHA-256 `f57a8d2c…bdd9f`
- `upstream-integration/cx10-install-lou-base-r18b-hud.exe`
  SHA-256 `01388539fbc5ce6c7351693380d0f24442379dad84d210515f987f612e3a0d6e`
- `upstream-integration/cx10-install-lou-base-r18b-hud-en.exe`（English version）
  SHA-256 `18752fc4151ef654be27d8015aa8213d3f52c7f737901c50837fa0a59d44ec42`
  （go vet 中/英、go test PASS）
- 打包 `analysis/lou-base/make-lou-base-r18b-hud.py`；
  exe 建置 `cx10-install-lou-base-pc-src/build-r18b-hud.sh`
- r16b 回復 exe 未動。

## 驗證

1. 刷 r18b-hud，等背光 10–20 秒。
2. 不連天空端：左下應顯示約 8.19V 眼鏡電壓。
3. 連天空端切反烏龜：左側 detail 列開頭出現 `[ 箭頭 ]`。
4. 電壓偏差大：傳電表值 + 顯示值，精算 ratio。
