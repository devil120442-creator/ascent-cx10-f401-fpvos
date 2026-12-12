# 上游整合（upstream integration）— Board 401 草稿

寫於 2026-12-11，2026-12-11 追加更新。靜態分析已在 2026-12-10 完成
（主機端檢查 59 項全通過），剩下的三個硬體衝突只能實機量測
（見 `hardware-verify.md`），但上游整合不須等量測：Kconfig、defconfig、
檔案對照表都可以先備好。兩個 blocker 的狀態見 §3（Blocker 1 已解決：
704 筆 defaults 已由有界模擬還原並寫入 `ascent-f401.c`，`#error` 已移除，
profile 已可編譯且通過 `validate_board` 條件，仍待實機驗證；
Blocker 2 後端 fork 草稿已完成，待實機 GPT 驗證）。
Patch 草稿見 `patches/`，推進清單見 `WRITE-PLAN.md`。

本目錄是**草稿**，不在上游樹裡。上游樹
`~/workspace/fpvOS-upstream`（commit `61f4aaa`）未被修改。

## 1. 已驗證：上游接新板的固定模式

對照 `ascent-vrx` 與 `p1-goggle`（最接近的眼鏡參考板）：

| 上游位置 | VRX / P1-goggle 的做法 | F401 對應 |
|---|---|---|
| `br-external/board/Config.in` | `BR2_FPVOS_BOARD_ASCENT_VRX` / `BR2_FPVOS_BOARD_P1_GOGGLE`，`select BR2_FPVOS_SOC_AR9311` | 新增 `BR2_FPVOS_BOARD_ASCENT_F401`（草稿見 §2） |
| `br-external/configs/<board>_defconfig` | `ascentvrx_defconfig`、`p1goggle_defconfig` | `board-401/ascentf401_defconfig` 已存在（草稿，內有兩個已過期的 TODO，見 §4） |
| `br-external/board/<board>/` | `dts/`、`linux.fragment`、`post-image.sh`、`radio.json`、`rootfs-overlay/`、`tests/` | `board-401/` 內已有全部對應物（`dts/ascent-f401.dts`、`linux.fragment`、`post-image.sh`、`radio.json`、`rootfs-overlay/`、`tests/test_board401.py`） |
| `build.sh` | `ascent-vrx [config\|kernel\|all]`、`p1-goggle [config\|kernel\|all]` 等 case | 尚無 `ascent-f401` case，需補（§2） |
| Open8030 profile | defconfig 設 `BR2_PACKAGE_OPEN8030_PROFILE="ascent-vrx.c"`（VRX）/ `"betafpv-p1-goggle.c"`（P1 眼鏡），profile 在 gehee/Open8030 的 `profiles/` | `BR2_PACKAGE_OPEN8030_PROFILE="ascent-f401.c"` — 草稿在 `patches/ascent-f401.c`（704 defaults 已還原，`validate_board` PASS），尚未進 pinned Open8030，見 §3 Blocker 1 |
| Radio config | defconfig 設 `BR2_PACKAGE_OPEN8030_CONFIG="$(BR2_EXTERNAL_FPVOS_PATH)/board/ascent-vrx/radio.json"` | `board-401/radio.json` 已由 `tools/derive_radio_json.py` 從 18.21.17 `bb_config_gnd.json` 衍生（52 條差異，與 18.21.10 完全相同） |
| Updater backend | `BR2_PACKAGE_FPVOS_UPDATE_ASCENT_VRX` / `_P1_GOGGLE`，choice 在 `br-external/package/fpvos-update/Config.in`，實作在 `backends/ascent-vrx/` | 尚無 `BR2_PACKAGE_FPVOS_UPDATE_ASCENT_F401` — **見 §3 blocker 2** |
| Transport / role | VRX 與 P1 眼鏡皆 `OPEN8030_TRANSPORT_SDIO=y`、ground（DEV）role | F401 草稿 defconfig 同樣用 SDIO；P1 眼鏡另開 `PINS_BEFORE_FACTORY`、`EXPLICIT_IO_DOMAINS`、`FACTORY_OPTIONAL`，F401 是否需要，等 `ascent-f401.c` 推導時再定，不要先抄 |

## 2. 可直接貼上的草稿

### Kconfig（加進 `br-external/board/Config.in`，放在 P1_GOGGLE 條目附近）

草稿已完成：`patches/kconfig-ascent-f401.patch`（對上游 commit `61f4aaa`
`patch --dry-run` 通過）。新增 `BR2_FPVOS_BOARD_ASCENT_F401`
（`Caddx Ascent Goggles CX10 (Gnd401, AR9311)`，`select BR2_FPVOS_SOC_AR9311`），
插在 `ASCENT_VRX` 與 `P1_AIR` 條目之間；help 文字明列 GM8827C bus／位址、
PDWN GPIO20 vs 68、GPIO65 衝突三項待實機驗證。原內嵌草稿已移入 patch 檔，
不再重複貼上。

### build.sh（加一個 case，仿 `ascent-vrx`）

草稿已完成：`patches/build-sh-ascent-f401.patch`（對上游 commit `61f4aaa`
`patch --dry-run` 通過）。新增 `ASCENT_F401_OUT="$ROOT/output/ascent-f401"`、
頂部 usage 註解一行、`ascent-f401 [config|kernel|all]` case
（`ascentf401_defconfig`，`all` 先 `need_native_runtime ascent`），以及
結尾 usage 字串。runtime 缺口**已決議**（2026-12-11，見
`patches/kestrel-runtime-f401.md`）：CX10 用共用的 `ascent` runtime，
不需新 `runtime.hash` 行；但 runtime 內嵌的 kestrel-gnd pin 尚無
`gnd401` 區段，`gnd401` 合併後需重建（`scripts/native-runtime.sh ascent`，
需 Docker）並 re-pin `runtime.hash` 的 `ascent` 行。

## 3. 兩個 blocker（2026-12-11 更新，不可抄 VRX/P1 的值）

### Blocker 1 — Open8030 `profiles/ascent-f401.c`：部分解決

- Profile 不是設定檔，是從原廠 `bb_demo` 推導出的 C 表：
  VRX 的 `ascent-vrx.c` 是 29 筆 pin record，對照 18.21.10 boot
  routine `0x20513a` 與 function table `0x2675e0` 校驗過；
  P1 眼鏡的 `betafpv-p1-goggle.c` 是 704 筆 register-default，
  從原廠 `bb_demo_gnd_d.img` 的 runtime segment（offset `0x4600`）
  做有界解譯（bounded interpretation）還原。
  （來源：gehee/Open8030 `profiles/README.md`，2026-12-11 查閱；
  方法論 clone 在 `~/workspace/Open8030-ref/`。）
- **2026-12-11 推導結果**（完整記錄見 `bb-demo-derivation.md`，
  草稿見 `patches/ascent-f401.c`）：
  - Early initializer **已定位在 `0x20529a`**（入口 `0x204000` →
    `0x216aba` → `0x20529a` → `0x24daec`）。容器 magic `0x41528030`，
    runtime segment file offset `0x4600`、長 410,688、load `0x204000`；
    映像 SHA-256 `fc8449ccb206308a…`。
  - Pin records **26／26 已驗證**：`0x20529a` 的 26 次 `pinmux_set`，
    function id 經 function table `0x266a6c` 解析為 mux nibble，
    與 `board-401/radio-pinmux.json` 完全一致（缺席的 A0、A3、B2
    恰好是該檔的 null；29 是 slot 數，不是設定數）。Pad 僅 D0–D3
    = `0x12`。
  - FCH keys **25／25 已驗證**：runtime `0x253a40` 的 100-byte blob
    （與 P1／VRX 鍵表位元組相同，但由 CX10 映像直接讀出，非抄錄）。
  - Flash table **19／19 已驗證**（本次新確認）：runtime `0x263b3c`
    的 19×32-byte JEDEC 表，容量映射全數自洽。
  - I/O-domain mask **部分**：bit 2 = SET 已證（`0x242872(a0=0)`）；
    bit 1 從未被 reachable code 寫入，reset 值未證實。草稿用
    `io_domains = 0`（driver 預設 mask 6），不可假設 mask 6 是原廠值。
  - **Register defaults 704 筆：704／704，已還原（2026-12-11 下午）。**
    以有界 RISC-V + T-Head 模擬器（`analysis/bb-demo/rv32emu.py`，
    約 340k steps/sec）執行 init 函數 `0x223abc`（args 0,0,0，
    dispatcher tail-call 條件），寫入全部 704 個 profile offset
    （blocks 0–4 與 8–13；0x500–0x7ff 不屬 profile 格式），共 794 次
    BB 寫入，302 個 nonzero word；兩次執行 BB 陣列完全相同。輸出
    `analysis/bb-demo/defaults.json`，C 陣列由 `emit_defaults_c.py`
    產生，已寫入 `patches/ascent-f401.c`，`#error` 防護已移除。
    交叉核對：Phase 1 pinmux 完全吻合；first-write 值與反組譯立即數
    一致（BB+0x0 0x1801007c、0x8 0x80000e02、0xb00 0x14080173、0xb20
    0x140a4173、0xb28 0x300f、0xb3c 0x42004008）；CX10 與 P1 的差異處
    皆為硬體差異（0x18、0x1c、0x20、0x34、0x38、0xb20、0xc00、0xc04），
    共享處吻合。**無 VRX／P1 值抄錄。**`gcc -fsyntax-only` 通過；
    以 Open8030 `ar_boot.h` 連結測試：`defaults_length=5632`、
    `pins_length=104`、`keys_length=100`、`flash_part_count=19`，
    `boot.c` 的 `validate_board` 條件 **PASS**。仍是主機端草稿，
    未經實機驗證；radio association／video 待硬體驗證。完整記錄與
    假設清單見 `bb-demo-derivation.md` §13。
  - 草稿 `patches/ascent-f401.c` **已可編譯**（`#error` 防護已於表還原
    且交叉核對通過後移除），但仍標明 DRAFT／HOST-SIDE ONLY／NOT
    VERIFIED ON HARDWARE。分析工具已遷入 `analysis/bb-demo/`（T-Head
    解碼、call graph、FCH／flash 抽取、模擬器、defaults 產生器）。

### Blocker 2 — fpvos-update `ascent-f401` backend：fork 草稿已完成，待 GPT 驗證

- 後端 fork 草稿已完成：`patches/backends/ascent-f401/`（11 檔 + README，
  產品字串全改：board_id 401、`Gnd401`、`ascent-f401.dtb`、
  `profile.json` 與 `board-401/profile.json` 逐 byte 相同）；
  `Config.in` choice 寫法與 `fpvos-update.mk` 註冊見
  `patches/fpvos-update-config-note.md`。
- 好消息不變：CX10 18.21.17 的 NAND 映像清單與 VRX 後端寫死的
  Gnd485 GPT 佈局**數值完全相同**——kernel `0xb40000`/6 MiB、
  dtb `0x1140000`/384 KiB、userapp0 `0x11a0000`/21 MiB、
  userapp1 `0x26a0000`/21 MiB
  （`board-401/README.md`；對照
  `br-external/package/fpvos-update/backends/ascent-vrx/layout.h`
  的 `offsets[]`/`sizes[]`）。`layout.h` 的 offsets／sizes 與 GPT
  判定邏輯**未改**，但註記「數值與映像清單相符、待實機 GPT 讀數驗證」。
- 仍須驗證：`layout.h` 的 `ar9311_stock_bank()` 是讀**實機 NAND
  上的 GPT 紀錄**來判定原廠槽位，映像清單的偏移 ≠ 實機 GPT 證明。
  在拿到 CX10 實機 GPT 讀數（或 `F401_GPT_OK` 預檢結果）之前，
  後端只能標「佈局數值相符、待 GPT 驗證」，不能宣稱可安裝。
- Fork 時挖出的兩個實證修正（已寫進檔案與 README）：
  - CX10 18.21.17 `app.version` 寫 `BOARD_TYPE=Gnd`（不是 `Gnd401`），
    故 `nand.c` 的閘門改為 `Gnd`，但同時標註這是比 `Gnd485` 更弱的
    判別子，實機驗證前不可信任。
  - `stock_mtd_prefix` 未證實：CX10 原廠 DTB `bootargs` 沒有 `mtdparts`
    字串，實機 `/proc/cmdline` 是否含該 exact map 未證實——原文照留、
    加 TODO，不假裝已確認。另 `bootstrap-ram.sh` 的 kill 清單中
    `GlassesUI`／`daemon_sdio` 在 CX10 stock `run.sh` 查無，標註待實機
    `ps` 確認。
- 其餘缺口（2026-12-11 更新）：kestrel-native runtime 缺口已決議
  （用共用 `ascent`，見 `patches/kestrel-runtime-f401.md`）；flasher
  的 fpvOS-side device 草稿已完成（`patches/fpvos-ascent-f401.js`＋註冊
  註解，`.fwu` 格式本身不用改）；stock-side 有兩項**新驗證**：ASW board＝1、
  stock RSA 公鑰與 VRX 逐 byte 相同（DER SHA-256 `8a655791…`），簽章驗證
  可共用（見 `patches/flasher-ascent-f401-note.md`）；仍待實機：USB 身份
  字串與 unlock 流程，stock-side entry 未起草。

## 4. 草稿 defconfig 的 TODO 狀態（2026-12-11 更新）

`board-401/ascentf401_defconfig` 原先寫：

- `radio.json` 的 TODO 說「等 18.21.17 `bb_config_gnd.json`
  取出後再衍生」——實際上 2026-12-10 已衍生完成，
  註解已改為已完成狀態。
- `chagall.bin` 的 TODO 說「雜湊要先記錄」——實際上
  18.21.17 `chagall.bin` SHA-256 `99bc74cd…`（998,144 bytes，
  與 VRX blob 相同）已在 2026-12-10 解出並填入啟動設定，
  註解已更新；韌體包草稿見 `patches/ar9311-firmware-cx10.md`
  （新增映像來源即可，blob 雜湊已在上游 hash 檔內）。
- 仍有效的 TODO（2026-12-11 更新）：`BR2_FPVOS_BOARD_ASCENT_F401`
  （patch 已完成，見 §2，defconfig 檢查通過）、`ascent-f401.c`
  （defaults 已還原並寫入，見 §3 Blocker 1，仍待實機驗證；
  尚未進 pinned Open8030）、`BR2_PACKAGE_FPVOS_UPDATE_ASCENT_F401`
  （fork 草稿＋Config patch 已完成，待 GPT，見 §3 Blocker 2）、
  `BR2_PACKAGE_AR9311_FIRMWARE_ASCENT_CX10_18_21_17`
  （patch 已完成，defconfig 已選；官方 Drive 檔案比對待辦，見
  `patches/ar9311-firmware-cx10.md`）。defconfig 註解已同步更新
  （Kconfig／backend／Open8030／韌體四處皆改為 DONE／NOTE）。
  `make ascentf401_defconfig` 在複製品上通過：52 個符號全數落地，
  0 丟棄、0 變更（檢查中發現並修掉 `board-depends-f401.patch`
  的三個符號缺口：`KESTREL_NATIVE`、`AR9311_GE2D`、`FPVOS_RECOVERY`）。

## 5. 下一步順序（建議，2026-12-11 更新）

1. ~~**建立有界 RISC-V + T-Head 模擬器**，還原 704 筆 register defaults~~
   **已完成（2026-12-11 下午）：**模擬器 `analysis/bb-demo/rv32emu.py`
   已執行 `0x223abc` 還原 704／704 筆 defaults，寫入 `ascent-f401.c`
   並移除 `#error`；完整記錄見 `bb-demo-derivation.md` §13。
2. 實機量測三個衝突（`hardware-verify.md`，唯讀，不動 NAND），
   外加 GPIO+0 bit 1 reset 值（Blocker 1 的 io_domains 未證實項）
   與電池 divider。
3. 拿實機 GPT 讀數驗證 backend 佈局（Blocker 2 的最後一關），
   同時確認實機 `/proc/cmdline`（`stock_mtd_prefix`）與 `ps` 行程清單。
4. 把 `board-401/` 整批移入上游 `board/ascent-f401/`，
   按 `patches/README.md` 的順序貼上 patch（五個 fpvOS 樹 patch 已在
   複製品上試貼通過；`ar-display-f401.patch` 是 kernel patch，放進
   `linux-patches/`），跑 `./build.sh ascent-f401 all`，先對 `profile.json` 的
   limits（kernel ≤6 MiB、DTB ≤384 KiB、rootfs ≤16 MiB）
   檢查產物大小，再談實機。Kestrel `gnd401` 合併後，`ascent` runtime
   需重建並 re-pin（見 `patches/kestrel-runtime-f401.md`）。

## 限制（重申）

- 這是草稿與對照表，不是可刷版本，沒有編出的 kernel/DTB/`.fwu`，
  沒有上實機。RAM 啟動、NAND 辨識、正式安裝仍未驗證。
- 不含任何 U-Boot 密碼繞過、窮舉或 USB RAM-mode 入口做法。

## 2026-12-12 BT.1120 + 刷入套件

顯示改 BT.1120 VO、PDWN GPIO20、GM8827C ID-gated I2C；新 .fwu 與本地 flasher-cx10 見 upstream-integration/flash-package.md。實機未驗證。
