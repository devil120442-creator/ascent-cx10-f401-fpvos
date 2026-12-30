# CX10 刷入 fpvOS 指南

中文版 | [English](FLASHING.en.md)

> ⚠️ 非官方移植，刷機有變磚與保固失效風險。先讀完本頁再動手。
> `.fwu` 與一鍵安裝 exe 已公開（見「取得韌體與工具」），經 lou 同意；
> 原廠韌體不收入本 repo。
> **前提：眼鏡安裝器走 SSH（192.168.3.1），只適用已在跑 fpvOS
> 的眼鏡。純原廠眼鏡（USB 192.168.3.102、無 SSH）連不上，
> 原廠首裝 bootstrap 目前不公開**（上游 #63 為 build-only、
> NAND 寫入被拒，見 [BUILDING.md](BUILDING.md)）。自行建置
> r118 見 [BUILDING.md](BUILDING.md)。

## 目錄

- [快速開始](#快速開始)
- [適用裝置](#適用裝置)
- [前置準備](#前置準備)
- [取得韌體與工具](#取得韌體與工具)
- [刷機步驟](#刷機步驟)
- [退回原廠](#退回原廠)
- [風險與注意](#風險與注意)
- [版本現況（r58）](#版本現況r58)
- [Open8030 天空端音頻](#open8030-天空端音頻2026-12-15-已實機確認聲音正確)
- [天空端從原廠刷到 fpvOS](#天空端ascent-lite--lite-從原廠刷到-fpvos)
- [FAQ](#faq)

## 快速開始

> [!IMPORTANT]
> 順序：**先刷眼鏡 r58 → 再刷天空端 fpvOS → 最後部署音頻**，每步 bench 驗證，不要三步一次做完才測。

1. 確認眼鏡是 CX10（F401 V2.0、board_id 401），準備 Windows PC、穩定供電、microSD。
2. 下載下方 r58 中文安裝 exe，拆機接內部 USB，雙擊安裝（無確認流程，雙擊即開始）。
3. 背光亮起等 10–20 秒，驗證選單/按鍵/畫面；長按 REC 3 秒切換 STOCK / Open8030。
4. 天空端要 Open8030：依「天空端」章節做降版映像，用官方 Flasher 刷入。
5. 音頻：雙擊音頻部署 v3，DVR「錄音」ON 錄 30 秒確認聲音。
6. 先 bench、近距離低空，再正式飛行。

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

下載（r58，音頻與時鐘已實機確認；[release 頁](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/releases/tag/lou-base-r58)）：

| 檔案 | 說明 | SHA-256 |
|---|---|---|
| [`cx10-install-lou-base-r58.exe`](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/lou-base-r58/cx10-install-lou-base-r58.exe) | Windows 一鍵安裝（中文版，內嵌韌體） | `7817894cd26e98271205d3813db17e03b79eb9a13cdd1344746b4cd108ad3364` |
| [`cx10-install-lou-base-r58-en.exe`](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/lou-base-r58/cx10-install-lou-base-r58-en.exe) | Windows one-click installer (English version, firmware embedded) | `abe32b568896f917f1b9d6521f6fbe241df3cd5ab89759221658f98491f4dec1` |
| [`fpvos-cx10-lou-base-r58.fwu`](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/lou-base-r58/fpvos-cx10-lou-base-r58.fwu) | 韌體映像（21,621,894 bytes） | `75769b58b970d9c65edc3d5ff7346edaf316b7e5b0b01fc435ca889e99f99b47` |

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

| 項目 | 狀態 |
|---|---|
| 中文選單 | ✅ |
| DVR | 解鎖自動錄影/延時、固定 FPV 全解析度錄影、編號檔名 |
| HUD | GPS 時速/高度、ARMED、眼鏡電壓、圖傳模式＋即時功率 |
| 相簿 | 匯出含 HUD（多選/全選、取代原檔） |
| 連線 / 開機 | 約 10 秒 / 約 18 秒（r46 / r51） |
| DVR 錄音 | 原廠天空端＋STOCK，預設關，r58 已實機確認聲音正確 |
| 時鐘 | PCF8563，r56 已實機確認關機走時；選單可調時 |
| 圖傳設定 | 眼鏡全域，連上自動套用 |

逐版紀錄見 `docs/updates/`。

## Open8030 天空端音頻（2026-12-15 已實機確認聲音正確）

fpvOS 天空端（Lite+）原本不送音頻，現已整合：麥克風 PCM 擷取 → 軟體 G.726LE 24kbps 編碼 → 原廠 fmt3 封包（port2 type6、512 samples/192 bytes/64ms）→ 眼鏡 r58 Open8030 模式 DVR 錄音解碼。實機確認錄影有聲音且正確。

- **支援範圍**：Lite+ 有麥克風，支援音頻；Lite 無麥克風，不支援。音頻與解析度無關，各解析度/幀率 FPV 錄影都帶音軌，STOCK 與 Open8030 模式都支援。
- phase 0 探測：天空端開機 USB 預設 serial 刷機模式，工具自動切網路模式（cmd58）+ SSH 唯讀檢查音頻模組。
- phase 1 擷取：AI ioctl shim 錄 10 秒 PCM/WAV 驗證麥克風（RMS 242、peak 7758）。
- phase 2 傳送：修補 kestrel-air，cmd43 啟用才開擷取，預設關；部署工具自動切網路模式、board 472 檢查、備份原版 `kestrel-air.orig-phase2`、試跑驗證後原子替換、重開驗證。
- **softfp 注意**：天空端 binary 必須 softfp（`/lib/ld-musl-arm.so.1`、`-mfloat-abi=softfp`）；hard-float 版裝置無 loader、exec 不起來會連不上（v1/v2 已實測），v3 改 softfp 並加 `/tmp` 試跑驗證才安裝。
- 退回：rollback v2 一鍵還原原版 kestrel-air（以裝置 size/md5 狀態判讀，防 SSH 截斷誤判）；最壞情況 USB serial 重刷 fpvOS 映像。

下載：

| 工具 | 中文版 | English version | SHA-256（中文 / English） |
|---|---|---|---|
| 音頻部署 v3 | [下載](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/air-audio/cx10-air-audio-deploy-v3.exe) | [Download](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/air-audio/cx10-air-audio-deploy-v3-en.exe) | `87feb44eb19215006458c1aee4034cfbd57f4e6685bae5f7092c94ad611bf4b2` / `88a530d8110fc5bab6d50955d03c00f996f7e0fe7005dbe5a60d95363ea467f3` |
| 退回 v2 | [下載](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/air-audio/cx10-air-audio-rollback-v2.exe) | [Download](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/air-audio/cx10-air-audio-rollback-v2-en.exe) | `2faf479b02ed58e8f850559180aae3ace89d67cc791d05a983d1c3a1771c1a6e` / `5bcf873941d8af70dd758360b0cf87c842210fc39bd65cc111da9699c09269e6` |
| 探測 v4 | [下載](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/air-audio/cx10-air-audio-probe-v4.exe) | — | `8f5e633d8f6756e3bd90915fc371008a4e4f620814b8d8081503cabae388783e` |
| 擷取 | [下載](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/raw/main/releases/air-audio/cx10-air-audio-capture.exe) | — | `7ab2f8aab76921550356dfac33a2b6e05a000c9b2efa5b1c01b95852669d187a` |

流程：Lite+ fpvOS 供電、刷機線接 PC、關 Flasher，雙擊部署 v3 → 眼鏡 r58 Open8030 確認畫面 → DVR「錄音」ON 錄 30 秒說話確認聲音。先 bench 測試勿直接裝機飛。逐階段紀錄見 `docs/updates/UPDATE-2026-12-15-air-audio-phase*.md`。

## 天空端（Ascent Lite / Lite+）從原廠刷到 fpvOS

眼鏡 r58 可搭配原廠天空端（STOCK 模式，含錄音）或 fpvOS 天空端
（Open8030 模式，含音頻部署）。要 Open8030 全部功能，天空端也要刷。

### 刷機順序與驗證點（建議）

1. **先刷眼鏡 r58**（上文步驟），驗證：選單/按鍵正常、原廠天空端
   STOCK 模式有畫面。此時系統已可用，任一步失敗都有退路。
2. **再刷天空端 fpvOS**（下文），驗證：眼鏡切 Open8030
   （長按 REC 3 秒）連線出畫面約 10 秒。
3. **最後部署天空端音頻**（上文音頻段 deploy v3），驗證：DVR 錄音
   ON 錄 30 秒說話，SD 檔聲音正確。
每步都先 bench 確認再下一步，不要三步一次做完才測。

### 降版映像製作（原廠 18.21.17 / 18.21.18 必看）

fpvOS 天空端映像基底版本是 18.21.10
（`Ascent_H_Sky_18_21_10.img`，自
[gehee/fpvOS releases](https://github.com/gehee/fpvOS/releases/latest)
下載，檔名可能帶 `fpvOS-<version>-` 前綴）。原廠天空端若是
18.21.17 或出廠 18.21.18，原廠更新器會以「降級」拒絕
（status -6，[gehee/fpvOS#32](https://github.com/gehee/fpvOS/issues/32)）。
已實機驗證的解法：只改 ASW header 的版本 byte，payload/CRC/簽章
不動，檔名改成與裝置現行版本一致。

| 裝置現行原廠版本 | offset 0x10 原值 | 改為 | 刷入檔名（不可改） |
|---|---|---|---|
| 18.21.17 | `0x0a` | `0x11` | `Ascent_H_Sky_18_21_17.img` |
| 18.21.18 | `0x0a` | `0x12` | `Ascent_H_Sky_18_21_18.img` |

製作方式（任一）：

- **Python**（推薦，可驗證）：

  ```python
  import hashlib, sys
  src, ver = sys.argv[1], int(sys.argv[2])   # ver = 17 或 18
  data = bytearray(open(src, 'rb').read())
  assert data[0x10] == 0x0a, hex(data[0x10])  # 不是 0x0a 就停，不要硬改
  data[0x10] = ver
  out = f'Ascent_H_Sky_18_21_{ver}.img'
  open(out, 'wb').write(data)
  print(out, len(data), hashlib.sha256(data).hexdigest())
  ```

  用法：`python make.py Ascent_H_Sky_18_21_10.img 17`（或 `18`）。
- **Hex editor**：開啟映像，跳到 offset `0x10`，把 `0A` 改成
  `11`（17 版）或 `12`（18 版），另存為上表檔名。只改這一個 byte。

驗證（基底 beta1 映像，16,954,273 bytes）：改好的 17 版 SHA-256
`63548ca86f1f94d29fee482a5e193756d4c8f9c3db45fbf52e74773ad5e27d3a`；
18 版 SHA-256
`e6b1e975730f11e203d7d802a50d6d725581c58b39996d8af930f333f191c8b9`。
上游出新版映像時 hash 會不同，以「只差 offset 0x10 一個 byte」為準。
本 repo 不收入改好的映像，請自行製作。

### 刷入步驟（官方工具）

已實機驗證路徑（Caddx 官方 PC 工具）：

1. 天空端裝天線、電池供電（刷機中不可斷電），USB 數據線接 PC。
2. 開 Caddx PC 工具（官方 Flasher），選 **Ascent Lite+** profile
   （Lite 選 Lite；兩者同一映像，裝置自行分辨）。
3. 點 **CHOOSE A LOCAL FILE**，選上文做好的
   `Ascent_H_Sky_18_21_17.img`（或 `_18`）。**檔名不可更改**，
   工具會檢查檔名與版本。
4. 開始刷入，等完成提示；過程中裝置會重開，不要拔線/斷電。
5. 完成後天空端重開即 fpvOS。眼鏡切 Open8030 模式驗證畫面。

替代路徑：[fpvOS Flasher](https://gehee.github.io/fpvOS_flasher/)
（Chrome/Edge 開啟，Connect 選裝置 port，拖入 `.img`，按 Flash；
關閉 Caddx PC 工具與序列終端，避免 port 被佔）。原廠 18.21.10
以下版本可直接刷原檔名映像，不需降版製作。

### 配對（刷完連不上時）

原廠時期已與這副眼鏡配對過的天空端，fpvOS 會讀眼鏡既有配對清單，
通常直接連線。沒配對過、或刷完連不上時重新配對：

1. 眼鏡：**AIR UNIT › RADIO › Bind** 按 OK，或按眼鏡 BIND/match 鍵
   （選單關閉時也可）。
2. 天空端：長按 bind 鍵直到 LED 變紅。
3. 眼鏡顯示倒數（`BINDING 120s`），成功顯示 `BOUND` 並出畫面；
   再按一次 BIND 可取消。
4. 確認眼鏡在 Open8030 模式（fpvOS 天空端）或 STOCK 模式
   （原廠天空端），模式不對不會連線。

### 天空端退回原廠

- **切回原廠 bank**（fpvOS 刷在原廠未用的 bank，原廠還在）：
  [fpvOS Flasher](https://gehee.github.io/fpvOS_flasher/) 連上裝置，
  Advanced/Tools 按 **Switch to stock firmware**，重開即原廠；
  再刷 fpvOS 映像可回來。注意：刷過 fpvOS 更新版可能覆蓋原廠 bank，
  此時此選項會顯示無原廠韌體。
- **重刷原廠映像**：自 Caddx 官網下載對應天空端原廠更新
  （`.img`/`.zip`），用官方 PC 工具或 fpvOS Flasher 同法刷入
  （Flasher 可直接吃 Caddx 的 `.zip`）。檔名保持原樣。
- **只停用音頻部署**：跑 rollback v2 還原原版 kestrel-air
  （見音頻段），天空端仍是 fpvOS。
- 退回原廠後眼鏡切 STOCK 模式，必要時依上文重新配對。

## FAQ

**Q：可以直接從原廠刷到 r58 嗎？**
A：不行，公開安裝器走 SSH（192.168.3.1），前提是眼鏡已在跑
fpvOS；純原廠眼鏡（192.168.3.102、無 SSH）連不上，原廠首裝
bootstrap 目前不公開。已在 fpvOS 的裝置則每版完整韌體、不需
逐版升級，但要拆機接內部 USB，不能用原廠 SD 更新。自行建置
見 [BUILDING.md](BUILDING.md)。

**Q：刷完沒畫面？**
A：背光亮起先等 10–20 秒；再確認模式：原廠天空端 STOCK、fpvOS 天空端 Open8030，長按 REC 3 秒切換。

**Q：天空端刷 fpvOS 被拒絕（status -6）？**
A：原廠 18.21.17/18.21.18 需先做降版映像（改 offset 0x10 版本 byte、檔名對應版本），見「降版映像製作」。

**Q：哪些天空端支援音頻？各解析度都有音軌嗎？**
A：Lite+ 支援、Lite 無麥克風不支援；音頻與解析度無關，各解析度/幀率都帶音軌，STOCK 與 Open8030 都支援。

**Q：SD 卡一定要插嗎？**
A：錄影和設定保存需要 SD，建議插著。r64 起配對/設定存眼鏡內部 NAND 單一副本（`/persist/fpvos/kestrel`），2026-12-15 已實機確認連線問題解決（PERSIST OK、配對 count=6），沒 SD 也能連線、跨重開保留；沒 SD 不能錄影。同日 40MHz bench 成功（bw=40 MHz、link 34.51 Mbps、MCS10），僅 bench 實測，非穩定 40Mbps/外場驗證，飛行請用合法頻道。

**Q：換記憶卡會怎樣？**
A：r62 起換卡不影響配對（存內部 NAND）。錄影檔留在舊卡；新卡需格式化為 exFAT，設定改用新卡的、可能回到預設，換卡後檢查一次圖傳設定（功率/解析度/頻道）。

**Q：怎麼退回原廠？**
A：眼鏡見「退回原廠」、天空端見「天空端退回原廠」；只停用音頻用 rollback v2。
