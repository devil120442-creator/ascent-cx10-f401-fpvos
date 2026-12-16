# CX10 PR 包 A：gehee/fpvOS board target 盤點

日期：2026-12-16（分析整理，未送 PR、未改公開 repo）
硬體：CADDX Ascent Goggles CX10，F401 V2.0，AR9311，board_id 401 / Gnd401
來源：上游 clone `~/workspace/fpvOS-upstream`（next @ `61f4aaa`，2026-12-09；**已落後**，記憶載 next 已至 `2685b58`，送 PR 前必須 rebase 並重驗全部 patch/defconfig）、我方 `~/workspace/fpvOS-ascent-goggles/board-401`、公開 repo `~/workspace/ascent-cx10-f401-fpvos/patches`

## 0. 最重要的誠實前提（PR 描述必須寫明）

- 日常可用的是 **lou .fwu binary 基底＋我方 DTB/runtime**（lou-base，至 r77 candidate）；**我方 clean own-build 顏色仍 garble，root cause 未解**（已排除 DTB/straps/VO 值/GE2D/modeset delay/lou runtime/ADC/MMC builtin/panel→wave5 delay；未測 i2c4 RESET pulse、GM8827C detect）。因此 board target PR **不能宣稱「可從上游樹編出正常顯示的映像」**，只能宣稱：接線/設定依 stock 證據、host build 通過（2026-12-11 對 61f4aaa 完整 Buildroot 編譯＋.fwu 打包驗證）、lou binary 證明硬體/panel 正常、own-build garble 為已知問題待 bisect。建議先在 Discord/issue 與 gee_h 確認接受「experimental board target」定位再送，否則易被要求先解 garble。
- GM8827C I2C bus/address 未定（i2c4 0x39 已證不是它）、PDWN GPIO20 為 lou/stock run.sh 共識（GPIO68 為備選實驗）。DTS/驅動不得把 0x39 寫成已確認。
- 命名需先定：我方 `ascent-f401` / `ascentf401_defconfig` / `BR2_FPVOS_BOARD_ASCENT_F401` vs lou PR #55 的 `goggles-l` / `gogglesl_defconfig` / `BR2_FPVOS_BOARD_GOGGLES_L`。建議沿用我方名（與 board_id 401、Gnd401、profile.json 一致），並在 PR 說明 supersedes #55、請 lou review/credit；或依 gee_h 偏好改名（改名成本：defconfig、Config.in、build.sh、backend、fpvos-usb、flasher 全部同步）。

## 1. 上游 ascent-vrx 結構（對照基準）

`br-external/board/ascent-vrx/`：`dts/ascent-gnd485.dts`、`linux.fragment`、`linux-patches/0009-mtd-ar9311-bank-aware-partitions.patch`、`post-image.sh`、`radio.json`、`radio.md`、`rootfs-overlay/{etc/default/{ar9311-usb,dropbear,kestrel-state},etc/inittab,usr/sbin/{ar9311-media-start,ar9311-platform-check,ar9311-pstore-save},usr/share/kestrel/tx-power-levels}`、`tests/test_format_dvr.py`。
共用層 `board/common/ar9311/`：`dts/ar9311.dtsi`、`linux.defconfig`、`linux.fragment`、`linux.hash`、`busybox.fragment`、`linux-patches/0001–0048`（含 DRM/VO/GE2D/ADC/RTC 等）、rootfs-overlay（S40 usb、S45 sd、fpvos-format-dvr）。
註冊點（新 board 必須全補，漏一處 Kconfig 靜默丟符號）：
- `br-external/board/Config.in`：`BR2_FPVOS_BOARD_<X>`（select `BR2_FPVOS_SOC_AR9311`）
- `br-external/configs/<x>_defconfig`
- `build.sh`：board case＋usage＋`need_native_runtime`
- `br-external/package/{kestrel-native,ar9311-ge2d}/Config.in` depends；`fpvos-recovery/Config.in` depends on update 選項
- `br-external/package/fpvos-update/{Config.in,fpvos-update.mk,backends/<x>/}`（含 `profile.json`，`tools/fpvos-update/boards.py` 由 backend 目錄自動發現，不需改）
- `br-external/external.mk`：kernel partition-parser layout header hook（目前僅 ASCENT_VRX 條件）
- `br-external/package/ar9311-firmware/{Config.in,.mk,.hash}`：codec blob 來源 profile（見 §4）
- `br-external/package/fpvos-usb`：`BR2_PACKAGE_FPVOS_USB_BOARD="<x>"`（board 目錄在 fpvOS_usb repo，經 package patch 帶入）
- 文件：`README.md` 硬體表、`docs/HARDWARE.md`（上游慣例，待補）

## 2. lou PR #55 缺口（本地 `origin/pr/55` 實查）

- 僅 1 檔：`br-external/configs/gogglesl_defconfig`（84 行，commit `80a32ff` "goggles L defconfig"，merge-base 2026-12-10）。**無** `board/goggles-l/` 目錄、無 Config.in 符號、無 build.sh、無 backend、無 DTS/radio.json/linux.fragment/post-image/rootfs-overlay——defconfig 引用的 `board/goggles-l/{rootfs-overlay,post-image.sh,radio.json,linux.fragment,linux-patches,dts}` 與 `BR2_FPVOS_BOARD_GOGGLES_L`、`BR2_PACKAGE_FPVOS_UPDATE_GOGGLES_L` 在 PR 與上游皆不存在，**as-is 無法 configure/build**。
- 內容與我方證據衝突處（PR 描述應禮貌指出並以證據修正）：Open8030 profile 用 `ascent-vrx.c`（CX10 pin-mux 與 VRX 差 10/29 筆，VRX profile 會錯，見 radio.md）；按鍵寫「ADC ch0＋optional I2C-1 0x54」（我方反組譯：SoC ADC 路徑為 dead code，活路徑是 I2C-1 0x54）；`BR2_PACKAGE_FPVOS_USB_BOARD="ascent-vrx"`（借用）；無 squashfs（我方有，runtime 需要）；多 `evtest/mtd-utils/HOST_UBOOT_TOOLS/FACTORY_OPTIONAL`（可評估保留 evtest/mtd 供除錯，FACTORY_OPTIONAL 我方 C2 決議為暫不開）。
- 可取處：BT.1120（無 DSI/LT9611）、i2c4 0x3e ±6V、PWM5、board_id 401/Gnd 與我方一致；codec 用既有 `ASCENT_17_5_15` profile（見 §4 選項 A）。

## 3. 檔案清單：已有 / 缺失 / 需清理

### 3.1 已有（我方 board-401 → 上游目的地）

| 來源（board-401/ 或 patches/） | 上游目的地 | 狀態 |
|---|---|---|
| `ascentf401_defconfig` | `br-external/configs/ascentf401_defconfig` | 已有；2026-12-11 對 61f4aaa 驗證 52–53 符號全落地；**需對新 next rebase 重驗**（含 partition 上限 21,757,952 bytes 教訓，r68 超限） |
| `patches/kconfig-ascent-f401.patch` | `br-external/board/Config.in` | ready（試貼通過） |
| `patches/build-sh-ascent-f401.patch` | `build.sh`（`ascent-f401 [config\|kernel\|all]`） | ready；runtime 用共用 `ascent`，不需新 runtime.hash 行 |
| `patches/board-depends-f401.patch` | `package/{kestrel-native,ar9311-ge2d,fpvos-recovery}/Config.in` | ready |
| `dts/ascent-f401.dts`（613 行，include common `ar9311.dtsi`） | `board/ascent-f401/dts/` | 已有；dtc 通過、DTB ~12KB ≤384KiB；NAND 佈局 kernel 0xb40000/6MiB、dtb 0x1140000/384KiB、userapp0/1 各 21MiB；256+256MiB split、i2c4 okay、BT.1120、無 LT9611/QY45043A0 |
| `linux.fragment` | `board/ascent-f401/linux.fragment` | 已有；無 LT9611，含 GM8827C/panel、GPIO_SYSFS、backlight、I2C_CHARDEV；**需清理實驗段**（見 3.3） |
| `radio.json`＋`radio.md`＋`tools/derive_radio_json.py`＋`radio-pinmux.json` | `board/ascent-f401/` | 已有；由 stock 18.21.17 `bb_config_gnd.json` 衍生（與 18.21.10 相同）、值原樣、MAC 為 vendor placeholder `66000000/66000001`（非裝置身份，同 VRX 慣例）；radio.md 需英譯 |
| `post-image.sh` | `board/ascent-f401/post-image.sh` | 已有；鏡像 VRX（LZ4 kernel.img＋package.py --board ascent-f401） |
| `rootfs-overlay/etc/{inittab,default/{ar9311-usb,dropbear,kestrel-state,ar9311-media},init.d/S45ascent-f401-panel}`、`usr/sbin/ar9311-media-start` | `board/ascent-f401/rootfs-overlay/` | 已有；S45 面板時序（bias 0x3e、VCC→VS→RST→STBYB、PWM5、PDWN GPIO20）；**需清理**（3.3） |
| `profile.json`（board_id 401、Gnd401、limits kernel≤6MiB/DTB≤384KiB/rootfs≤16MiB） | `package/fpvos-update/backends/ascent-f401/profile.json`（**不在 board 目錄**，同 VRX） | 已有，與 backend 副本逐 byte 相同 |
| `patches/backends/ascent-f401/`（11 檔）＋`fpvos-update-config.patch`＋`kernel-partitions-f401.patch`（external.mk hook＋引用 VRX 0009，不複製） | `package/fpvos-update/`、`br-external/external.mk` | gated：實機 GPT 已讀（GPT0 gen1、active userapp0），但安裝路徑未以 own-build 完整驗證；`BOARD_TYPE=Gnd`、`stock_mtd_prefix` 未證實項需在 PR 標明 |
| `patches/ar-display-f401.patch`（0049：BT.1120 profile `ascent-f401-bt1120`、2200×1125、panel driver、bindings） | `board/ascent-f401/linux-patches/` 或 `common/ar9311/linux-patches/`（**編號需對新 next 重排**，common 已至 0048+） | gated（DPI/DVP/PLL 編碼 UNVERIFIED、own-build garble 未解） |
| `patches/gm8827c-bridge-f401.patch`（0050）＋`gm8827c.c`＋`gm8827c-init.json/.md`（15 筆表、detect 0x4401） | 同上 linux-patches | gated D1/D2：compatible 仍 `"TODO,gm8827c"` 佔位、不 bind；**建議 PR 中先不啟用或標 experimental**，避免送入死驅動被拒——可拆成後續 PR |
| `keys.json`/`keys.md`（I2C-1 0x54、8 筆電壓表、±89mV） | board 文件；實作在 kestrel-gnd `gnd401`（外部 repo，見 §5） | 已有（證據）；json 含 stock binary 位址（0x5d5088 等）需清理 |
| `display.md`/`power-temp.md`/`README.md` | `board/ascent-f401/README.md`（英譯合併） | 已有（中文）；需英譯＋更新狀態（現寫「骨架、未上機」已過時） |
| `tests/test_board401.py`（host-only、含否定檢查：不得含 LT9611/Gnd485/VRX 值） | `board/ascent-f401/tests/` | 已有（59–65 項通過）；路徑/斷言需隨清理更新；`__pycache__`、`test_gpt_diag.c` 不送 |

### 3.2 缺失（上游有、我方無或未定）

- `rootfs-overlay/usr/sbin/ar9311-platform-check`、`ar9311-pstore-save`（VRX 有）：評估是否需要（platform check 對防刷錯板有價值，建議補 F401 版）；`usr/share/kestrel/tx-power-levels`：需 CX10 版或確認 runtime 內建。
- `busybox.fragment`：VRX 只用 common 的，我方 defconfig 亦然——不缺，但需確認 S45/i2c-tools 需求已覆蓋（defconfig 已加 `BR2_PACKAGE_I2C_TOOLS`＋`BUSYBOX_SHOW_OTHERS`）。
- RTC：linux.fragment 現寫 SoC RTC（`rtc-artosyn`，抄 VRX），但實機結論是外接 PCF8563（i2c-1 0x51，r56，SoC RTC 不走）——**DTS/fragment/overlay 需補 PCF8563 節點與驅動、移除或修正 SoC RTC 敘述**，否則送入已知錯誤。
- 電池電壓：SAR ADC ch1、divider/fit 未量測（r70 用 fallback）；DTS `&soc_temp` 無 vin-fit（正確，勿抄 VRX board-485 fit），PR 標明電壓為近似/待校正。
- 文件：`README.md` 硬體表列、`docs/HARDWARE.md` 條目、安裝/回 stock 說明（stock bank 保留、GPT 判定、勿用 stock updater 刷非 stock image——RSA 簽章）。
- CI/host tests 整合：確認上游 CI 如何跑 board tests（VRX 有 tests/），把 test_board401 接入或說明手動跑法。
- 對新 next 的 rebase 驗證：defconfig 符號、kernel patch 編號/context、runtime pin（kestrel-gnd 需含 gnd401）、.fwu 大小 ≤ partition 上限。

### 3.3 需清理（送 PR 前必做）

- **實驗殘留**：linux.fragment 的 r29/r30 註解與 ADC/MMC builtin（已排除為 garble 原因，保留與否需以功能理由重述，如電壓讀取/MMC 早期 probe）；inittab 的 r31「sleep 3」實驗行；ar9311-media-start 的 r26「跳過 GE2D」實驗（與 defconfig 選 GE2D 矛盾，需定案：載或不載）；S45 的 persist strap/pdwn 實驗旗標（`strap105/106/108`、`pdwn-gpio`、`force-bridge-init`）與 r14–r24 歷史註解——壓縮為最終時序＋證據摘要。
- **過時敘述**：DTS header「DRAFT, host-only, not tested」、README「骨架、不可刷」、defconfig 內 TODO/DONE 流水帳、kestrel-state「STATE_SIZE 未驗證」註解——改為現況（lou-base 已驗證什麼、own-build 未驗證什麼）。
- **中文文件英譯**：README/display/radio/keys/power-temp/gm8827c-init（上游英文慣例）；保留證據鏈（stock 版本、hash、量測值）但移除 stock binary 內部位址、反組譯位址等無助 review 的細節。
- **不得含入**：stock firmware image/blob（`chagall.bin`、`bb_demo*.img`、`.fwu`、lou binary）、裝置 MAC/serial（radio.json 的 `66000000` 為 placeholder，需在 radio.md 明說）、個人路徑（`~/workspace/...`）、公開 repo 的 r68–r77 runtime patch（中文 UI/audio/pacing 等屬 kestrel-gnd/功能 PR，不屬 board target，勿混入）。
- `ar9311-media-start` 與上游 VRX 版分叉（我方 hash 從 `/etc/default/ar9311-media` 讀、無 SD fallback）：建議回歸上游形狀（hash 內嵌＋SD provisioning fallback）以利 review，或在 PR 說明分叉理由。

## 4. Vendor blob extract 需求

- **Codec `chagall.bin`**（998,144 bytes，SHA-256 `99bc74cd…`）：CX10 stock 18.21.17 抽出，**與 VRX blob byte-identical（已驗證，非假設）**。兩選項：
  - A（建議，先問 gee_h）：直接用既有 `BR2_PACKAGE_AR9311_FIRMWARE_ASCENT_17_5_15` profile（lou PR #55 亦然）——零新 extract、官方 GitHub release 來源已 pin hash；PR 附 hash 相同證據。缺點：來源名為 VRX 17.5.15，需註解說明 CX10 18.21.17 內為同一 blob。
  - B：新增 `ASCENT_CX10_18_21_17` profile（`patches/ar9311-firmware-cx10.patch` 已備：Config.in/.mk/.hash，extractor 本地實測通過）——但官方 Drive 檔案 hash（本地 `1407d442…`）**尚未下載比對**，未比對前不可送。
  - 兩者皆遵循上游模式：build 時下載官方 image→`extract-ascent-vrx-firmware.py` 抽 `usr/bin/chagall.bin`→hash 雙重檢查→`LICENSE=PROPRIETARY, REDISTRIBUTE=NO`，repo 內不放 blob。
- **Radio `bb_demo`**：不進 fpvOS repo；Open8030 profile `ascent-f401.c`（704 defaults 由模擬器還原、29 pin 全列）屬 gehee/Open8030 repo（`patches/ascent-f401.c` 已備，RF 待實機驗證）。defconfig 以字串引用 profile 名＋`board/ascent-f401/radio.json`；`PINS_BEFORE_FACTORY=y`、`EXPLICIT_IO_DOMAINS/FACTORY_OPTIONAL` 不開（C2 決議）。
- **GM8827C init 表**：由 stock `libmpp_service.so` 反組譯衍生的 15 筆暫存器值——屬衍生資料非 blob，PR 需註明來源與「未 bind/未驗證」；同理 keys 電壓表、radio pin-mux 表註明 stock 版本來源。

## 5. 外部相依（不在 gehee/fpvOS 樹內，PR 描述需列為 prerequisites）

1. gehee/Open8030：`profiles/ascent-f401.c`（否則 radio image 無法 build/或被迫借 VRX profile——不可借）。
2. gehee/kestrel-gnd：`gnd401` 按鍵區塊（`patches/kestrel-gnd401-panel.patch` 已備）＋合併後重建 `ascent` runtime 並 re-pin `runtime.hash`（需 Docker 主機 `scripts/native-runtime.sh ascent`）。
3. gehee/fpvOS_usb：`boards/ascent-f401/`（`patches/fpvos-usb-ascent-f401/` 已備，bridge mode 待實機驗證）；過渡期以 `package/fpvos-usb/0002-*.patch` 帶入。
4. gehee/fpvOS_flasher：device 檔（`patches/fpvos-ascent-f401.js` 草稿；live 身份字串/unlock 待實機）——可後續，不擋 board PR。
5. 建議拆 PR 順序：(i) board target 骨架（Config.in/defconfig/build.sh/board 目錄/backend/depends）標 experimental；(ii) kernel display patches 0049（＋0050 待 D1/D2 或標不 bind）；(iii) 外部 repo 三件。先與 gee_h 確認拆法與命名。

## 6. PR 描述草稿要點（英文，附中文對照供使用者確認）

- Title: `Ascent Goggles CX10 (F401, AR9311): experimental board target`（中文：CX10 F401 實驗性 board target）
- What: 新增 `board/ascent-f401/`（DTS、linux.fragment、radio.json/md、post-image、rootfs-overlay 含 S45 面板時序、tests）、`ascentf401_defconfig`、Config.in/build.sh/backend/depends 註冊；supersedes #55（感謝 lou，指出 #55 僅 defconfig 且引用不存在檔案，本 PR 補齊並修正 radio profile/按鍵路徑）。
- Hardware evidence: stock 18.21.17 NAND 佈局、BT.1120→GM8827C→LCD（無 DSI/LT9611）、i2c4 0x3e bias、PWM5 背光、PDWN GPIO20、I2C-1 0x54 按鍵、radio pin-mux 29 筆（與 VRX 差 10 筆）、chagall hash 與 VRX 相同。
- Verified: host build 對 <next SHA> 通過、defconfig 符號全落地、dtc 通過、.fwu 打包/大小驗證、board host tests N 項；lou 的 .fwu 在同硬體顯示/link 正常（證明硬體），我方 DTB/runtime 在 lou-base 上日常使用（link/boot/clock/pairing/audio 已確認）。
- **Known issues（必寫）**：own-build kernel/rootfs 顏色 garble 未解（列已排除項）、GM8827C I2C 未定（驅動不 bind）、電池 fit 未校正、安裝路徑未以 own-build 端到端驗證；因此標 experimental、不建議一般使用者刷。
- No vendor binaries：repo 內無 stock firmware/lou binary/MAC/serial；codec build 時由官方 image extract＋hash 檢查（選項 A/B 擇一說明）；radio.json MAC 為 placeholder。
- Prerequisites: Open8030 profile、kestrel-gnd gnd401＋runtime re-pin、fpvOS_usb board（連結各自 PR）。
- Testing requested: 請 lou/gee_h review 命名與拆法；有 CX10 者可 RAM-boot 驗證（勿先寫 NAND）。

## 7. 送 PR 前 checklist

- [ ] rebase 至最新 next，重跑 defconfig 符號檢查＋完整 host build＋.fwu 大小（≤21,757,952）
- [ ] 定名（ascent-f401 vs goggles-l）並知會 lou（credit/supersede #55）
- [ ] 清理 §3.3 實驗殘留與過時敘述；文件英譯
- [ ] 補 PCF8563 RTC、platform-check/pstore/tx-power-levels 定案、README/HARDWARE 條目
- [ ] codec 選項 A/B 定案（B 需先比對官方 Drive hash）
- [ ] 外部三 repo PR 就緒或至少開 draft 互相連結
- [ ] 全樹 grep：無 stock blob、lou binary、真實 MAC/serial、個人路徑、中文流水帳
