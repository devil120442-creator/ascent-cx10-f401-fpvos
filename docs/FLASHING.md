# CX10 刷入 fpvOS 指南

中文版 | [English](FLASHING.en.md)

> ⚠️ 非官方移植，刷機有變磚與保固失效風險。先讀完本頁再動手。
> 本 repo 不含 lou 的二進位 `.fwu`、exe 與原廠韌體（GPL/授權因素）；
> 沒有 lou 的 .fwu 就無法完成 lou-base 安裝，見「取得韌體」。

## 適用裝置

- CADDX Ascent HD Goggles CX10，F401 V2.0 主板（board_id 401，AR9311）
- 不是 Ascent VRX Pro、不是 Walksnail Avatar Goggles L
- 原廠韌體基準：`Ascent_L_Gnd_18_21_17`
- 目前版本：lou-base **r53**（時鐘修復候選版，尚未實機確認）；
  r51 已實機確認開機約 18 秒、r46 連線約 10 秒。回復保留 r23。

![CX10 F401 V2.0 主板與 USB 小板](images/cx10-f401-mainboard-usb.jpg)

## 前置準備

1. Windows PC（安裝工具為 Windows x64 exe；原始碼在 `tools/`）
2. 穩定外部供電給眼鏡，刷機中不可斷電、不可拔線
3. microSD 卡（錄影與設定保存）
4. 拆機工具：USB 連接埠在眼鏡內部 USB 小板上（USB-C），需拆開眼鏡
   才能接線；可用改裝的 Lite+ 升級線（移除一支 pin）引出 USB。
   拆機與焊接風險自負，短路可能損壞主板。
5. 拔除其他 Ascent 裝置，避免刷錯目標

## 取得韌體與工具

lou-base = lou 的 kernel+rootfs（二進位，未收入本 repo）+ 本 repo 的
DTB 與打包腳本（`lou-base/make-lou-base-rXX.py`）。

- 向 lou（carabidulebabat）取得其 CX10 `.fwu`，或等官方 fpvOS 支援
  CX10 target（lou 的 PR 已送出，待 gee_h 合併）。
- 有 .fwu 後，用 `lou-base/make-lou-base-r53.py` 打包，再用
  `tools/cx10-install-lou-base-pc-src/` 的 build 腳本建置一鍵安裝 exe
  （需 Go；中英雙版，英文版檔名帶 `-en`）。
- 安裝工具內嵌韌體與 backend，刷前自動 preflight：board_id 401、
  header CRC、payload SHA-256、GPT/bank、壞塊檢查，寫後比對。
  任何檢查失敗都不會寫入。

## 刷機步驟

1. 眼鏡接穩定供電，USB 線接 PC。
2. 雙擊安裝 exe（無 YES/y 確認流程，雙擊即開始；先確認目標無誤）。
3. 等待寫入與自動重開機；工具自動記錄 UART boot log 併入單一 log 檔。
4. 背光亮起後等 10–20 秒再判斷畫面（早期無畫面多為誤判）。
5. 驗證：選單可操作、按鍵有反應、與天空端連線出畫面。
   - fpvOS 天空端需 Open8030 模式；原廠天空端需 STOCK 模式。
   - 長按 REC 3 秒切換 STOCK/Open8030 並自動重開機。
   - 連線約 10 秒、開機到按鍵反應約 18 秒為正常。
6. 先 bench 測試、近距離低空確認圖傳，再正式飛行。

## 退回原廠

- 工具原始碼：`tools/cx10-restore-stock-pc-src/`，只寫回原廠
  kernel+dtb（18.21.17），不動原廠 rootfs（userapp0 一直保留）。
- 尚未實機驗證；穩定供電、不可中斷。退回後可能需重新配對，
  並以原廠 SD 更新確認完整性。異常保留 log，不要反覆刷。

## 風險與注意

- kernel/dtb 為單槽，刷入後沒有「切 bank 回原廠」的開關。
- 原廠更新有 RSA-2048 簽章，無法經原廠機制安裝 fpvOS；
  不要用原廠更新器刷非原廠映像。
- 不要 force-flash lou 原始改裝 flasher（退回原廠路徑已壞）。
- SSH 截斷 over USB 為已知現象；工具以完整性驗證與重讀處理。
- 飛行安全：beta 韌體先 bench、視線內飛，直到信任為止。

## 版本現況（r53）

中文選單、DVR 自動錄影/延時、HUD（GPS 時速/高度、ARMED、眼鏡電壓、
圖傳模式+即時功率）、固定 FPV 全解析度錄影、相簿匯出含 HUD
（多選/全選、取代原檔）、編號檔名、選單調時、圖傳設定眼鏡全域、
peer 輪換 1 秒（連線約 10 秒）、開機約 18 秒（r51）、
錄音候選（r42，原廠天空端+STOCK，預設關）、時鐘修復候選（r53）。
逐版紀錄見 `docs/updates/`。
