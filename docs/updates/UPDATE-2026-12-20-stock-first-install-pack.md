# CX10 原廠首次安裝包 — 繁體中文使用說明書

> 適用：CADDX Ascent HD Goggles CX10（F401 V2.0、board 401、AR9311），原廠 18.21.17。
> 不是 VRX Pro、不是 Walksnail Goggles L。非官方移植，刷機有變磚與保固失效風險，風險自負。
> 實機驗證（2026-12-20）：r118→原廠→r118 round trip 成功且可連天空端；Pad 5 螢幕串流 v27 成功。
> 功勞：kernel/rootfs 出自 carabidulebabat（lou），經其同意公開；fpvOS 上游 gee_h。

## 包內容
- `01-PC首次安裝/cx10-stock-to-r118-flasher.exe`：原廠眼鏡首次刷 r118（WebFlasher bootstrap，內嵌韌體，雙擊開瀏覽器）。
- `02-PC更新與回原廠/cx10-install-lou-base-r118.exe`：已是 fpvOS 時的更新安裝器（SSH，原廠狀態連不上是正常）。
- `02-PC更新與回原廠/cx10-restore-preflight.exe` + `cx10-restore-stock.exe`：回原廠前唯讀檢查 + 回原廠（只寫 dtb/kernel，保留原廠 rootfs）。
- `02-PC更新與回原廠/天空端-LitePlus刷機-cx10-air-flash.exe`：Lite+ 天空端原廠→fpvOS 一鍵工具（自動偵測 18.21.10/17/18，已是 fpvOS/身份不明拒絕）。
- `03-Android程式/cx10-usb-stream-android-v27.apk`：平板觀戰 HUD + 螢幕串流到眼鏡。
- SHA-256 見 `04-說明文件/SHA256SUMS.txt`，下載後先核對。

## 前置準備
1. Windows PC + Chrome/Edge（Web Serial 必須）；穩定外接供電，不要只靠電池。
2. 眼鏡內部 USB 需拆機接線（USB-C 小板）；拆機短路風險自負。拔除其他 Ascent 裝置（空 serial 無法區分）。
3. microSD、資料傳輸 USB 線；刷機全程不拔電、不拔線、不關視窗。
4. 先記錄原廠版本、配對、設定；回原廠/刷回後可能需重新配對。

## 眼鏡首次安裝（原廠→r118）
1. 原廠正常開機、外接供電、USB 接 PC。
2. 雙擊 flasher exe；SmartScreen 選「其他資訊→仍要執行」；用 Chrome/Edge 開 http://127.0.0.1:8000/ 。
3. Connect 選 USB `1d6e:0101`，確認 F401 + stock 18.21.17；不符/unsupported 立即停並保存 log。
4. 韌體選內嵌 lou-base-r118（勿選其他 .fwu/.img），EXPERIMENTAL 警告為預期，確認供電後刷入。
5. 眼鏡重開後再選 RAM updater `1d6b:0104`；選錯會自動中止不送韌體。
6. 完成重開進 r118，背光亮等 10–20 秒再判畫面；驗選單/按鍵/FPV。
7. USB 直播/PC 螢幕/USB 相簿開機預設 OFF，要用在 SYSTEM 手動開，三項互鎖只能開一項。

## 天空端 Lite+（原廠→fpvOS）
- 線材：升級座是 HSG0.8 5-pin 0.8mm（不是 JST-GH），用原廠升級線或對應線材，勿硬插。
- 版本路徑：18.21.18 不能直接降級。需 version-byte patch 映像（僅 byte 0x10 由 10 改 18，檔名不變 `Ascent_H_Sky_18_21_18.img`），用官方 Flasher 本地檔 + Lite+ profile 刷；每台需對應 18.21.17/18 映像後才能刷 fpvOS。原廠映像不收入本包，請自官方取得。
- 一鍵工具：雙擊天空端 exe，自動偵測原廠版本；已是 fpvOS 或身份不明會拒絕（防重刷）。候選工具，未在原廠機完整確認前請 bench 驗證、保留 log。
- 配對：眼鏡與天空端同為 fpvOS/Open8030 才能連；原廠天空端需眼鏡 STOCK 模式（長按 REC 3 秒切換 stock/Open8030 並重開，選單切換項不可用）。
- 回原廠天空端：用官方 Flasher 刷回對應原廠映像後，與原廠眼鏡重新配對（已實機確認可連）。
- Lite+ 單天線，2TX_STBC 無幫助；Lite 有相機 IMU、Lite+ 沒有。

## Android 程式 v27
1. 平板安裝 APK（允許未知來源），USB-C 資料線直連眼鏡，權限對話框點允許。
2. 觀戰：眼鏡 SYSTEM>USB 直播 ON，天空端連線有畫面，平板繪 HUD，可原生解析度錄畫面+HUD 存 Movies/CX10，不用等解鎖。
3. 螢幕→眼鏡：眼鏡 SYSTEM>PC 螢幕 ON（直播/相簿 OFF），按大按鈕允許擷取；無音訊、DRM 黑畫面、直式黑邊為已知限制；取代 FPV，飛行中勿切。
4. 失敗看診斷 log 複製回報：找不到 CX10=線材/角色；RST=服務未開；等 ARP rx=0=眼鏡 USB 網路未回應，先 PC 螢幕 OFF 等 10 秒 ON、拔插線、必要時眼鏡重開只開 PC 螢幕。

## 回原廠（眼鏡）
1. 跑 preflight 四行全 OK、人工清單全勾（供電/記錄/SD 備份）。
2. 跑 restore-stock，全程 log 保存；失敗安全停止未寫入，重開恢復 fpvOS，勿反覆刷、勿用 lou 原始 modified flasher、勿用原廠 updater 刷非原廠映像（RSA 簽章、重建 NAND 無 rollback）。
3. 原廠確認畫面/選單/配對；刷回 fpvOS 用 01 首次安裝包（原廠無 SSH，更新安裝器連不上正常）。

## 常見失敗分支
- GPT/clean 被拒：未寫入，保存 log 停手。
- RAM updater 未出現：未送韌體，重開應回原廠。
- 寫入中斷電：kernel/dtb 可能損壞，需 USB RAM recovery，勿自行反覆刷。
- 黑畫面：先等背光 10–20 秒，記嗶聲/HUD/選單再判讀。
- 頻道法規：台灣無免執照 FPV 頻段（業餘 5650–5850MHz），飛行前查當地法規；40MHz 需合法頻道，Max BW=40 非 AUTO、Max Bitrate 手動 25–40。

## English summary
Stock CX10 (F401, 18.21.17) → r118 via the WebFlasher bootstrap exe in `01-` (Chrome/Edge, pick 1d6e:0101 then RAM updater 1d6b:0104). Air unit Lite+ via the air-flash exe in `02-` (HSG0.8 5-pin cable; 18.21.18 needs the version-byte-patched image + official Flasher first). Android v27 APK in `03-` for spectator HUD and screen-to-goggles. Restore-to-stock tools in `02-`; stock has no SSH. Unofficial port, brick/warranty risk yours. Credit: lou (kernel/rootfs, consented), gee_h (fpvOS upstream).
