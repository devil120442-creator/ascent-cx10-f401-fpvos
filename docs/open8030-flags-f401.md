# Open8030 三個編譯旗標 — CX10 F401 決議（2026-12-11）

> **狀態：主機端決議，待實機驗證。不是可刷版本。**
> 來源：WRITE-PLAN.md §C2 的待決項，在 C1（704 筆 defaults 已還原、
> `patches/ascent-f401.c` 已可編譯）完成後，依原廠證據與上游對照決定。
> 決議只寫進本文件與 WRITE-PLAN，不改 `ascent-f401.c` 的數值、
> 不改上游樹、不碰實機。

## 決議總表

| 旗標 | CX10 決議 | 對照 |
|---|---|---|
| `AR_PINS_BEFORE_FACTORY` | ✅ 開 | P1 goggles／P1 air 都開；VRX 不開 |
| `AR_EXPLICIT_IO_DOMAINS` | ❌ 不開（現階段） | P1 goggles／P1 air 都開；VRX 不開 |
| `AR_FACTORY_OPTIONAL` | ⏳ 暫不開，等首次 RAM-boot 實測結果 | P1 全開；VRX 不開 |

對應的 Buildroot 選項（`br-external/package/open8030/Config.in`）：
`BR2_PACKAGE_OPEN8030_PINS_BEFORE_FACTORY=y`；
`BR2_PACKAGE_OPEN8030_EXPLICIT_IO_DOMAINS` 留空；
`BR2_PACKAGE_OPEN8030_FACTORY_OPTIONAL` 留空（待觸發條件見 §3）。
defconfig 草稿（`board-401/ascentf401_defconfig`）尚未寫入這三項，
寫入時以本文件為準。

---

## 1. `AR_PINS_BEFORE_FACTORY` — 開

**語義**（`Open8030-ref/src/boot.c` `initialize()`，loader 路徑）：
先跑 pin-mux（含 `ar_rf_set_io_domains`），再讀 factory flash。
註解原話：factory flash 可能掛在 pin-mux 要先接通的腳位上，
mux 沒接好 SPI 讀不到。非 loader 路徑不受影響（pins 本來就在
factory 之後）。

**CX10 證據（開的理由）：**

1. 原廠開機順序就是 pins 先行：入口 `0x204000` 先呼叫 early init
   `0x20529a`（26 次 pin-mux），之後才進 radio init `0x223abc`／
   factory 讀取（`bb-demo-derivation.md` §2、§13）。
2. 同類機種先例：P1 goggles（同為 DEV／眼鏡、loader／RAM-boot 路徑）
   在 `p1goggle_defconfig` 與 `p1gnd_defconfig` 都開了這項；
   上游 README 亦載明 fpvOS 的 P1 build 選了 pins-before-factory。
3. CX10 走的正是 loader／RAM-boot 整合路徑，這旗標只在該路徑生效。

**未證實處（誠實標記）：** 沒有直接證據證明 CX10 的 factory SPI
掛在哪幾支 mux 過的腳位上；決議依據是原廠執行順序＋同類先例，
不是腳位對照。風險低：pin-mux 本來就是開機第一步要做的事，
順序調換不改變最終 mux 值。

## 2. `AR_EXPLICIT_IO_DOMAINS` — 不開（現階段）

**語義**（上游 `0001-stock-p1-sdio-transport.patch`）：
有此旗標時，`ar_rf_setup_pins` 以 profile 的 `io_domains` 值
**取代** GPIO+0（`0x0a10a000`）的 bit 1–2；沒有時，只做 OR（設位），
而 `io_domains == 0` 時走預設分支：有用 bank 2 → 設 bit 1，
有用 bank 3 → 設 bit 2（`Open8030-ref/src/rf_device.c`）。

**CX10 證據（不開的理由）：**

1. CX10 草稿 `io_domains = 0`（`patches/ascent-f401.c:506`），
   與 VRX profile 相同（VRX 根本沒填此欄位，預設亦為 0）。
   `io_domains == 0` 時，有沒有這旗標行為完全一樣——都會走到
   bank-based 預設分支。開了等於沒開，只是多一個無效開關。
2. P1 的值**不可抄**：P1 goggles `io_domains = 2`（stock「設 bit 1、
   清 bit 2」），CX10 原廠行為相反——early init `0x2428a2`
   （`a0=0`）執行 `GPIO+0 |= 4`，即 **bit 2 是 SET**
   （`bb-demo-derivation.md` §6）。若抄 P1 的 2＋開 EXPLICIT，
   會把原廠設起的 bit 2 清掉。
3. bit 1 至今未證實：reachable code 從未寫 bit 1，reset 值靜態
   不可知。預設分支（bank 2 在用 → 設 bit 1）與「設 bit 2」的原廠
   行為一致，合起來等效 mask 6，是目前最不壞的假設。

**翻案觸發條件（寫死在這裡，免得日後憑印象改）：**
實機量測 stock boot 後讀 GPIO+0（`hardware-verify.md` 的量測項）。
若 bit 1 讀到 0，則把 profile 改為 `io_domains = 4`，**同時**
開 `AR_EXPLICIT_IO_DOMAINS`（以 4 取代 bits，bit 1 清、bit 2 設）；
若 bit 1 讀到 1，維持現狀（`io_domains = 0`、不開旗標）。

## 3. `AR_FACTORY_OPTIONAL` — 暫不開，等實測

**語義**（`boot.c`）：沒有此旗標時，factory 讀取失敗（除 partition
階段外）即 boot 失敗；有此旗標時，允許無 factory 資料繼續，
由 host 端合併／提供 calibration（`Open8030-ref/profiles/README.md`：
「permits host-supplied calibration when radio-local factory
storage is unavailable」）。

**CX10 證據（暫不開的理由）：**

1. CX10 **有** radio-local factory 資料路徑：profile 帶 19 筆 JEDEC
   flash 表（來自 CX10 映像，非抄 VRX），factory read 走 SPI flash
   識別——與 VRX 相同結構。VRX 不開此旗標，factory 讀取預期成功。
   P1 goggles 開此旗標是因為它 `flash_parts = NULL`（SFDP-only，
   無 JEDEC 後備表），情況與 CX10 不同，不可照抄。
2. 上游 `Config.in` 的 help 明寫：「Select only for boards whose
   profile has been validated without mandatory factory data.」
   CX10 尚未在無 factory 資料下驗證過，現在開等於預設「沒校準也行」，
   有 TX 功率失準的風險——功率校準走 `ar_config_resolve_power`，
   無 factory record 時用 host 設定頂替。
3. 此旗標只在 factory 讀取失敗時才有差別；若實機讀取成功，
   開與不開結果相同，所以「暫不開」不擋住首次 RAM-boot 測試。

**翻案觸發條件：** 首次 RAM-boot 實測時 factory 讀取失敗
（`boot.factory_stage`／`factory_error` 有記錄），或確認 host 端
（Kestrel）能穩定提供合併後的 calibration，則改開此旗標。
在那之前，factory 失敗應視為「要修的整合問題」，不是「可跳過的步驟」。

---

## 4. 與 WRITE-PLAN 的對應

- C2（本決議）✅ 已決議：三旗標各有結論＋翻案條件，見上。
- B2 缺口仍在：kestrel-native runtime hash 缺 `ascent-f401` 條目，
  需 pin 專屬 runtime 或確認 `ascent` runtime 適用 CX10——
  與本決議無關，仍待處理。
- D1–D3、D5–D6 實機量測仍是唯一能翻案的證據來源，
  尤其 GPIO+0 bit 1（§2 的翻案條件）與 factory 讀取結果（§3）。

## 5. 證據來源

- `~/workspace/Open8030-ref/src/boot.c`（`initialize()`、三旗標語義）
- `~/workspace/Open8030-ref/src/rf_device.c`（`ar_rf_set_io_domains`、
  `ar_rf_setup_pins` 預設分支；`update(reg, mask, value)`）
- `~/workspace/Open8030-ref/profiles/betafpv-p1-goggle.c:383`（`io_domains = 2`）
- `~/workspace/Open8030-ref/profiles/ascent-vrx.c:425-430`（無 `io_domains` 欄位）
- `~/workspace/fpvOS-upstream/br-external/configs/p1goggle_defconfig:44-48`、
  `p1gnd_defconfig:43-48`（三旗標全開）
- `~/workspace/fpvOS-upstream/br-external/configs/ascentvrx_defconfig:31-33`
  （三旗標全不開）
- `~/workspace/fpvOS-upstream/br-external/package/open8030/Config.in`
  （三選項 help 文字）、`open8030.mk`（CFLAGS 對應）
- `~/workspace/fpvOS-upstream/br-external/package/open8030/0001-stock-p1-sdio-transport.patch`
  （EXPLICIT 語義：`update(0x0a10a000, 6, io_domains)`）
- `upstream-integration/bb-demo-derivation.md` §2、§6、§13
  （early init 順序、bit 2 SET、704 筆還原）
- `upstream-integration/patches/ascent-f401.c:506`（`.io_domains = 0`）
