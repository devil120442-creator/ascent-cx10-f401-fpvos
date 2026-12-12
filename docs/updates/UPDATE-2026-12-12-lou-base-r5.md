# UPDATE lou-base r5（2026-12-12）：強制 Open8030 radio + 設定遷移

## 根因

選單顯示 Open8030 但 dmesg 實載 `bb_demo_gnd_3v3.img`
（link-diag 20261212-225546）。S44ar9311-radio 預設
open8030.img/open8030.json，但 lou rootfs
`/etc/default/ar9311-radio` 寫死
`firmware=bb_demo_gnd_3v3.img config=bb_config_gnd.json`，
且無任何機制把選單設定寫回該檔。天空端 fpvOS Open8030 +
眼鏡 stock bb_demo 混搭 = 連上、handshake 完成、無影像。

## r5 變更

- `etc/default/ar9311-radio` 改 open8030.img / open8030.json
- 新增 `etc/init.d/S59cx10-settings-migrate`（S60 前）：備份
  `.bak-r5` 後把 stored camera cfg 1920x1080@60 改
  1536x864@120、air power 25 改 150（僅明文 key=value/token）
- kernel/DTB 與 r4 byte-identical

注意：改後原廠天空端（stock radio）可能無法連線；要配原廠
天空端需刷回 r4 或 lou 全版。

## 交付

- `analysis/lou-base/fpvos-cx10-lou-base-r5.fwu`：21,318,139 bytes，
  SHA-256 `4a04f8026d00e2aa39a650f16bdeed2d3da01e85cf380a5188c1df5a0644139c`
- `upstream-integration/cx10-install-lou-base.exe`（標題 lou-base r5）：
  SHA-256 `909d0e571149b23173c347212257e7e883547ba1ae8c7b5f88b391f59467138d`，
  無確認流程、單一 log、go vet/test PASS
- 打包腳本 `analysis/lou-base/make-lou-base-r5.py` 可重現

## 驗證清單

雙擊 exe 直接刷（自動 reboot 錄 log），等 10–20 秒：

- boot log dmesg 上傳 `open8030.img`（非 bb_demo）
- `cx10-settings-migrate:` 行
- 開 fpvOS 天空端：圖傳有影像、864p120
- 顏色/方向/按鍵正常
- 異常刷 cx10-install-lou.exe 回 lou 全版，log 傳回
