# UPDATE lou-base r6（2026-12-12）：radio firmware 可切換（選單）

## 背景

r5 強制 Open8030，配原廠天空端可能連不上。使用者要求在眼鏡
選單切換。

查 kestrel 原始碼：選單 RADIO > VRX Radio Firmware 把
`ar8030_firmware`（0 stock、1 Open8030，預設 1）存進
`/var/lib/kestrel/receiver.conf`（`key: value` 逐行），但 native
SDIO 板 `restart_with()` 直接返回、無即時套用路徑，S44 開機載
`/etc/default/ar9311-radio` 指定的 firmware。所以選單切了沒生效。

## r6 變更

新增 `etc/init.d/S43cx10-radio-fw`（S44 前）：

1. 先跑 S45ar9311-sd + S46kestrel-state 把 SD state 掛起來
   （receiver.conf 在 SD 上，正常順序 S45/S46 在 S44 之後；
   兩腳本冪等，rcS 重跑無害）
2. 讀 receiver.conf 的 `ar8030_firmware`：0 → stock
   （bb_demo_gnd_3v3.img / bb_config_gnd.json），1 → open8030
   （open8030.img / open8030.json）
3. 無此鍵時退 persist 旗標 `/persist/fpvos/radio-fw`
   （stock|open8030），再無則 open8030（設定預設值）
4. 寫 `/etc/default/ar9311-radio`，S44 照常載入；boot log 印
   `cx10-radio-fw:` 行

kernel/DTB 與 r5 byte-identical，S59 設定遷移保留。S43 邏輯
本機 mock 測 6 組合全過（conf 優先於旗標、異常值退預設）。

## 使用方式

- **主要（選單）**：眼鏡選單 RADIO > VRX Radio Firmware 選
  STOCK（配原廠天空端）或 OPEN8030（配 fpvOS 天空端），
  **重開機生效**（native SDIO 無即時重啟路徑，選完不會立即
  換）。注意：設定存 SD，無 SD 卡時 receiver.conf 在 tmpfs，
  選單值重開機即失、退回旗標/預設 open8030。
- **備用（PC）**：`cx10-radio-switch.exe` 雙擊顯示目前設定，
  選 1 STOCK / 2 OPEN8030 直接寫 receiver.conf + persist
  旗標、sync、reboot 錄 log（單一檔案，無確認流程）。
  無 SD 時靠旗標持久化。

## 交付

- `analysis/lou-base/fpvos-cx10-lou-base-r6.fwu`：21,318,777 bytes，
  SHA-256 `3498a06c855885070a53556c180d84fb0462d4d3302a585dcda065086a20f691`
- `upstream-integration/cx10-install-lou-base.exe`（標題 lou-base r6）：
  27,137,024 bytes，SHA-256
  `daf97069a4f6afe89cfdaabcb4e20f1c6ed79ef873ca1b7a58f83cd50d42e95b`，
  無確認流程、單一 log、go vet/test PASS
- `upstream-integration/cx10-radio-switch.exe`：4,637,696 bytes，
  SHA-256 `67d8d95f61e39215ad09d773647f8021d1c6c5ce0365765b12c1265f57cdd456`，
  源碼 `cx10-radio-switch-pc-src/`，go vet/test PASS
- 打包腳本 `analysis/lou-base/make-lou-base-r6.py` 可重現

## 驗證清單

雙擊 install exe 直接刷（自動 reboot 錄 log），等 10–20 秒：

- boot log `cx10-radio-fw:` 行與選單設定一致，dmesg 上傳對應
  firmware（stock=bb_demo_gnd_3v3.img、open8030=open8030.img）
- 選單切 STOCK 重開機 → 原廠天空端圖傳有影像
- 選單切 OPEN8030 重開機 → fpvOS 天空端圖傳有影像
- 顏色/方向/按鍵正常
- 異常刷 cx10-install-lou.exe 回 lou 全版，log 傳回
