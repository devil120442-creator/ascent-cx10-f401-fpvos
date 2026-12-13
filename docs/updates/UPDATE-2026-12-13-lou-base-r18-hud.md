# lou-base r18 HUD 版（2026-12-13）

基底 r16b（實機正常），只重編 zh runtime（`cross-build-zh.sh`
乾淨重編）。kernel/DTB 與 r13/r15/r16b 完全相同（DTB
`5277ef5b…`，**未改 DTB**），rootfs 腳本不變。保留 r16b 全部：
中文選單、DVR 自動錄影、錄影延時、未連接禁錄、斷訊續錄、
回放全格式。

## HUD 新增

- **反烏龜方向指示**：FLIP OVER AFTER CRASH（Betaflight box 35）
  啟用時，左側 detail 列顯示八方向 ASCII 箭頭（`^ ^> > v> v v< < ^<`，
  HUD 字型無箭頭 glyph），指向天空在機身座標的方向（正立 `^`、
  倒置 `v`、右側朝下 `<`），由 pitch/roll 計算。**不顯示
  TURTLE/TURT 模式字樣**（使用者更正）；模式字串維持
  RESC/FAIL/ANGL/HOR/ACRO。
- **GPS 時速 + 高度計**：時速為既有右側 primary（km/h，GPS fix
  時）；高度新增左側 detail 列 `ALT <m>`（MSP_ALTITUDE 相對高度）。
  不顯示座標/衛星數/home。
- **解鎖/上鎖狀態**：左側 state 常駐 `ARMED` / `DISARMED`；
  解鎖計時改為附加顯示 `ARMED 1'23"`，不再取代狀態字樣。
- **眼鏡供電電壓 RX SUPPLY（方案 B，userspace ADC）**：DTB 無
  vin-channel（啟用曾兩次黑畫面），改由 kestrel 以 `/dev/mem`
  同原廠序列（`ar9311_temp.c`）讀 SAR ADC ch1，含 reference
  校準，pin mV = 887 + (code-ref)*1.98。分壓比（permille）讀
  `/persist/fpvos/cx10-vin-ratio` 或 `/mnt/sd/fpvos/cx10-vin-ratio`；
  **預設 1000，校準前 HUD 顯示的是 pin 電壓（偏低，正常）**。
  kestrel log 每分鐘一行 `cx10-vin: code= ref= pin_mv= ratio=`
  供校準：電表量供電 V，ratio = 供電mV/pin_mv*1000，寫入上述
  檔案重開機即顯示真實供電。hwmon in0 存在時仍優先用 hwmon。

## metric ID（勿重蹈 r17）

**未新增任何 HudMetricId**：反烏龜/高度走 panel detail 文字，
ARMED 走既有 FlightState（9）、時速 Speed（12）、高度
Altitude（13）、RX SUPPLY ReceiverVoltage（6），全部 ≤
UiCadence（20）。r17 的 Turtle=21 已移除且未復活。

## 交付

- `analysis/lou-base/fpvos-cx10-lou-base-r18-hud.fwu` 21,444,745 bytes
  SHA-256 `40082d0fcb62bef8c63672c3766a668fa9a5255526b657fccf38c6ac93920602`
  （kernel `769bbcd0…`、DTB `5277ef5b…` 與 r16b 相同；
  rootfs 15,735,108 ≤ 16MiB 上限）
- zh runtime 8,273,920 bytes
  SHA-256 `4efc3a83b4939d99a20c6b54e109fbc410ba67af3d6dcfae045999a2a8639b10`
- `upstream-integration/cx10-install-lou-base-r18-hud.exe`
  SHA-256 `98765ad5af1edc0c2d37154e3f5e5af6a7e27518d6099d674c385697c3b0ffd3`
- `upstream-integration/cx10-install-lou-base-r18-hud-en.exe`
  （English version）
  SHA-256 `6bef4bc237c86b8d365a10c0ad949b4b18889f863a3cdf0f267036f8238a6300`
  （go vet 中/英、go test PASS）
- 打包腳本 `analysis/lou-base/make-lou-base-r18-hud.py`；
  exe 建置腳本 `cx10-install-lou-base-pc-src/build-r18-hud.sh`
- **r16b 回復 exe 未動**：`cx10-install-lou-base-r16b.exe`
  SHA-256 `13ee16c6…b55e` 與原交付一致；r13 亦保留。

## 驗證步驟

1. r16b 正常狀態雙擊 `cx10-install-lou-base-r18-hud.exe` 刷；
   重開機等背光亮後 **10–20 秒**判讀，HUD 主畫面應正常
   （r17 HUD 消失不應再現）。
2. 連天空端：左側見 `ARMED`/`DISARMED` 與 `ALT`、右側時速、
   左下 RX SUPPLY 電壓（校準前偏低為 pin 電壓）。
3. 切反烏龜模式：左側 detail 出現方向箭頭、無 TURTLE 字樣；
   倒置機身箭頭應指向天空方向。
4. 校準 RX SUPPLY：電表量供電電壓，傳回 kestrel log 的
   `cx10-vin:` 行 + 電表讀值，計算 ratio 寫入設定檔。
5. 異常（黑畫面/HUD 消失）：刷 `cx10-install-lou-base-r16b.exe`
   回復，並傳 r18-hud install log。注意 userspace ADC 序列本身
   是否干擾顯示未實機證實，本版即小步驗證。
