# CX10 刷入 fpvOS 指南

中文版 | [English](FLASHING.en.md)

> ⚠️ 非官方移植，刷機有變磚與保固失效風險。先讀完本頁再動手。
> `.fwu` 與一鍵安裝 exe 已公開（見「取得韌體與工具」），經 lou 同意；
> 原廠韌體不收入本 repo。

## 適用裝置

- CADDX Ascent HD Goggles CX10，F401 V2.0 主板（board_id 401，AR9311）
- 不是 Ascent VRX Pro、不是 Walksnail Avatar Goggles L
- 原廠韌體基準：`Ascent_L_Gnd_18_21_17`
- 目前版本：lou-base **r58**（音頻已實機確認正確、時鐘 r56 已實機確認）；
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

lou-base = lou 的 kernel+rootfs + 本 repo 的 DTB 與打包腳本
（`lou-base/make-lou-base-rXX.py`）。

**功勞標註：kernel/rootfs 出自 carabidulebabat（lou / egrlfpv）的
CX10 Goggles L target，沒有他的工作就沒有這個移植。經 lou 同意公開
（Discord 2026-12-15："Yes no issue feel free to use the fw"）。感謝 lou！**

lou 的項目地址：

- lou GitHub：[carabidulebabat](https://github.com/carabidulebabat)（lou / egrlfpv）
- lou 的 fpvOS fork：[carabidulebabat/fpvOS](https://github.com/carabidulebabat/fpvOS)
- CX10 Goggles L target 分枝：[carabidulebabat-goggle-L-target](https://github.com/carabidulebabat/fpvOS/tree/carabidulebabat-goggle-L-target)
- lou 的上游 PR：[gehee/fpvOS#55「goggles L defconfig」](https://github.com/gehee/fpvOS/pull/55)（仍待 gee_h 合併）
- fpvOS 上游：[gehee/fpvOS](https://github.com/gehee/fpvOS)（gee_h）

下載（r58，音頻與時鐘已實機確認；release 頁：https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/releases/tag/lou-base-r58）：

- [`cx10-install-lou-base-r58.exe`](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/lou-base-r58/cx10-install-lou-base-r58.exe)
  Windows 一鍵安裝（中文版，內嵌韌體），SHA-256
  `7817894cd26e98271205d3813db17e03b79eb9a13cdd1344746b4cd108ad3364`
- [`cx10-install-lou-base-r58-en.exe`](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/lou-base-r58/cx10-install-lou-base-r58-en.exe)
  Windows one-click installer (English version, firmware embedded), SHA-256
  `abe32b568896f917f1b9d6521f6fbe241df3cd5ab89759221658f98491f4dec1`
- [`fpvos-cx10-lou-base-r58.fwu`](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/lou-base-r58/fpvos-cx10-lou-base-r58.fwu)
  韌體映像（21,621,894 bytes），SHA-256
  `75769b58b970d9c65edc3d5ff7346edaf316b7e5b0b01fc435ca889e99f99b47`

也可自行建置：用 `lou-base/make-lou-base-r58.py` 打包，再用
`tools/cx10-install-lou-base-pc-src/` 的 build 腳本建置一鍵安裝 exe
（需 Go；中英雙版，英文版檔名帶 `-en`）。官方 fpvOS CX10 target
（lou 的 PR）仍待 gee_h 合併。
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

## 版本現況（r58）

中文選單、DVR 自動錄影/延時、HUD（GPS 時速/高度、ARMED、眼鏡電壓、
圖傳模式+即時功率）、固定 FPV 全解析度錄影、相簿匯出含 HUD
（多選/全選、取代原檔）、編號檔名、選單調時、圖傳設定眼鏡全域、
peer 輪換 1 秒（連線約 10 秒）、開機約 18 秒（r51）、
DVR 錄音（原廠天空端+STOCK，預設關，r58 已實機確認聲音正確）、PCF8563 時鐘（r56 已實機確認關機走時）。
逐版紀錄見 `docs/updates/`。

## Open8030 天空端音頻（2026-12-15 已實機確認聲音正確）

fpvOS 天空端（Lite+）原本不送音頻，現已整合：麥克風 PCM 擷取 → 軟體 G.726LE 24kbps 編碼 → 原廠 fmt3 封包（port2 type6、512 samples/192 bytes/64ms）→ 眼鏡 r58 Open8030 模式 DVR 錄音解碼。實機確認錄影有聲音且正確。

- phase 0 探測：天空端開機 USB 預設 serial 刷機模式，工具自動切網路模式（cmd58）+ SSH 唯讀檢查音頻模組。
- phase 1 擷取：AI ioctl shim 錄 10 秒 PCM/WAV 驗證麥克風（RMS 242、peak 7758）。
- phase 2 傳送：修補 kestrel-air，cmd43 啟用才開擷取，預設關；部署工具自動切網路模式、board 472 檢查、備份原版 `kestrel-air.orig-phase2`、試跑驗證後原子替換、重開驗證。
- **softfp 注意**：天空端 binary 必須 softfp（`/lib/ld-musl-arm.so.1`、`-mfloat-abi=softfp`）；hard-float 版裝置無 loader、exec 不起來會連不上（v1/v2 已實測），v3 改 softfp 並加 `/tmp` 試跑驗證才安裝。
- 退回：rollback v2 一鍵還原原版 kestrel-air（以裝置 size/md5 狀態判讀，防 SSH 截斷誤判）；最壞情況 USB serial 重刷 fpvOS 映像。

下載（SHA-256 見刷機指南）：
[部署 v3 中文](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/air-audio/cx10-air-audio-deploy-v3.exe)、[Deploy v3 English](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/air-audio/cx10-air-audio-deploy-v3-en.exe)（English version）、[退回 v2 中文](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/air-audio/cx10-air-audio-rollback-v2.exe)、[Rollback v2 English](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/air-audio/cx10-air-audio-rollback-v2-en.exe)（English version）、[探測 v4 中文](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/air-audio/cx10-air-audio-probe-v4.exe)、[擷取中文](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/air-audio/cx10-air-audio-capture.exe)。
流程：Lite+ fpvOS 供電、刷機線接 PC、關 Flasher，雙擊部署 v3 → 眼鏡 r58 Open8030 確認畫面 → DVR「錄音」ON 錄 30 秒說話確認聲音。先 bench 測試勿直接裝機飛。逐階段紀錄見 `docs/updates/UPDATE-2026-12-15-air-audio-phase*.md`。

SHA-256：deploy-v3 `87feb44eb19215006458c1aee4034cfbd57f4e6685bae5f7092c94ad611bf4b2`、deploy-v3-en `88a530d8110fc5bab6d50955d03c00f996f7e0fe7005dbe5a60d95363ea467f3`、rollback-v2 `2faf479b02ed58e8f850559180aae3ace89d67cc791d05a983d1c3a1771c1a6e`、rollback-v2-en `5bcf873941d8af70dd758360b0cf87c842210fc39bd65cc111da9699c09269e6`、probe-v4 `8f5e633d8f6756e3bd90915fc371008a4e4f620814b8d8081503cabae388783e`、capture `7ab2f8aab76921550356dfac33a2b6e05a000c9b2efa5b1c01b95852669d187a`。
