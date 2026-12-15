# lou-base r68b（2026-12-15）r68 瘦身版，候選未實機

## 原因
r68 `.fwu` 22,265,591 bytes 超過 fpvos 分區可用上限 21,757,952
（userapp 0x1500000 − DATA_START 256KiB）達 507,639 bytes，
backend 寫入前拒絕（`NAND operation failed`），裝置仍是 r67，
未寫入 NAND。打包腳本只檢查個別元件上限、安裝器
`checkEmbedded` 只查 hash/board_id/kind，都沒查整包大小。

## 解法
- runtime squashfs 移除未用的 `ui/1280x720/` 資產（7 檔、
  未壓縮 21,204,838 bytes）：CX10 面板 1920x1080，上游
  `ascent_main.cpp` 只在該目錄存在時才提供 720 螢幕模式，
  且僅在 `screen_h!=1080` 且無 profile 時才報錯。二進位與
  1920 資產逐檔 SHA-256 與 r68 相同，squashfs 參數不變
  （xz、block 262144）。runtime 9,080,832 → 7,733,248 bytes。
- 打包腳本 `make-lou-base-r68b.py` 加整包斷言
  （≤21,757,952 且 ≤21,600,000）。
- 安裝器 `checkEmbedded` 加整包大小上限檢查
  （`checkFirmwareSize`，中英同步，含單元測試），
  build 腳本建置時也擋超限包。preflight 在 quiesce 前
  就會拒絕超限包，不再白跑。

## 檔案
- `cx10-install-lou-base-r68b.exe`（中文）SHA-256 `9929caddeda1f0360f61a80ba8f63674971a88bef7fce888a2ace82a2dd0832a`
- `cx10-install-lou-base-r68b-en.exe`（English）SHA-256 `3ed1b121de84c4ef55c75c3ea39b0fef8ddb9d281a71a2a0c0b264826cb38db8`
- `fpvos-cx10-lou-base-r68b.fwu` 20,918,854 bytes SHA-256 `e97bc948002c9a55ea3f2d6c21b1f73245109123426886bf442cce08878d57f3`（分區餘裕 839,098 bytes）
- runtime SHA-256 `461f0ddcd2dc93c7649087c4ee685035253bd522116c3da18792f09ad1e84b7c`
- r68 原版逐檔清冊：`analysis/lou-base/runtime-rebase-r68-manifest.txt`

go vet/test 中英 PASS（含新增大小上限測試）。判讀：刷 r68b
等背光後 10–20 秒，英文新選單出現、按鍵可操作、基本連線
有畫面、完整 Stats 可開。異常退 r67。中文與 CX10 功能
未接回，屬階段 3/4。
