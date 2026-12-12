# 前面板按鍵輸入路徑設計稿（B8）

寫於 2026-12-11。**設計稿、主機端、未驗證**：本文件只寫要怎麼
在 fpvOS 上實現 CX10 的 8 顆按鍵，不改上游樹、不含可刷版本。
協議與電壓表已由 stock 解出（`board-401/keys.json` /
`keys.md`，`ar_ldy_gnd` + DWARF，測試比對 `.rodata` 原始位元組）；
剩下的工作是選實作路徑、接進 Kestrel／evdev，實機驗證在最後。

## 現況（證據都已在手）

- 實際路徑：**I2C-1、7-bit 位址 0x54 的前面板 ADC**。
  board 401 → prj_type 1 → `/dev/i2c-1`；VRX（485）→ prj_type 2
  → `/dev/i2c-3`。**不要抄 VRX 的 i2c3**。
- 協議：I2C_RDWR，先寫 1 byte（暫存器 0），再讀 2 bytes（大端）。
  換算：`mV = ((raw >> 4) & 0xff) * 12.9`（12-bit ADC 取高 8 bits，
  滿量程約 3.3 V），讀 10 次去頭去尾取平均。
- 按鍵表（容差 **±89 mV**）：

  | code | mV | 名稱 | code | mV | 名稱 |
  |------|-----|------|------|-----|------|
  | 3 | 1200 | right | 4 | 1400 | ok |
  | 2 | 1000 | left | 5 | 1800 | match |
  | 0 | 800 | up | 6 | 400 | rec |
  | 1 | 1600 | down | 7 | 600 | esc |

- code 5（match／對頻鍵）**不走 key_send**：stock 是設 flag
  （I2C 路徑的 `0x6886c4`），由 `Fxn_bb_match_thread` 輪詢後跑
  `do_bb_match`。fpvOS 端也要把 match 當成「觸發對頻」的事件，
  不是一顆普通按鍵。
- 死碼（不要用）：SoC ADC 按鍵梯（`Fxn_key_detect`，ADC ch 0，
  表 1120/915/705/1525/1320/1725/290/500 mV，±79 mV）沒有 caller；
  GPIO2 match 鍵只在 prj_type 2（VRX）用。
- DTS 現況：`&i2c1` 已開（400 kHz，hold/fall 時間與 VRX 相同），
  **沒有加任何 client 節點**——因為上游還沒有這個 ADC 的驅動，
  而且 `&adc`（SoC ADC）與按鍵無關（DTS 註解已寫明）。
  `board-401/linux.fragment` 已開 `CONFIG_I2C_CHARDEV=y`，
  註解寫明是為了讓 userspace 能探測 panel ADC。

## 上游現成的兩種模式（對照所得）

| | VRX（Ascent VRX） | P1 眼鏡 |
|---|---|---|
| 機制 | 同一顆前面板 ADC（0x54），`&i2c3` 只開 bus，**不綁 client 驅動**；DTS 註解：`Kestrel owns decoding/debounce through i2c-dev. Do not bind an EEPROM driver solely because the address resembles one.` | SoC ADC 按鍵梯：DTS `adc-keys` 節點（`io-channels = <&adc 0>`）+ `CONFIG_KEYBOARD_ADC=y` + `CONFIG_ARTOSYN_ADC=y`，走 kernel evdev |
| 對 CX10 的適用性 | **可直接套用模式**，只差 bus（i2c-1 不是 i2c-3）與電壓表 | 不適用：CX10 的 SoC ADC 按鍵梯是死碼，按鍵不在 SoC ADC 上 |

## 建議：走 VRX 模式（首選，工作量最小）

**Kestrel userspace reader，經 `/dev/i2c-1` 讀 0x54。**

1. DTS：`&i2c1` 保持現狀（只開 bus，不加 client 節點），
   與 VRX 的 `&i2c3` 寫法一致。`CONFIG_I2C_CHARDEV=y` 已開。
2. Kestrel 端新增一個 CX10 前面板 reader：每輪 poll 時對
   `/dev/i2c-1` 做 I2C_RDWR（寫 reg 0、讀 2 bytes BE），
   換算 `((raw >> 4) & 0xff) * 12.9`，10 次取平均（去頭去尾，
   與 stock 相同），再對 8 筆表做 ±89 mV 視窗比對。
   讀不到／超出所有視窗時視為「無按鍵」，不要誤觸。
3. 按鍵語義：up／down／left／right／ok／rec／esc 送進 UI 的
   按鍵事件；**match（1800 mV）不送普通按鍵事件**，改觸發
   Kestrel 的對頻流程（對應 stock 的 `do_bb_match`）。
   送進 evdev 之前，先確認 Kestrel 的 VRX 前面板 reader
   是怎麼把 code 轉成 UI 事件的——CX10 應該沿用同一條
   事件路徑，只換 bus 與電壓表，不要另開一條。
4. 去抖動：stock 是 10 次取平均；Kestrel 端沿用 VRX reader
   的 debounce 邏輯（DTS 註解已明言 Kestrel 負責 debounce），
   不要在 DTS 或 kernel 層再加一層。

## 備選：新寫 kernel input 驅動（不建議先做）

一個 `i2c` client 驅動（例如 `artosyn,front-panel-adc`），
在 kernel 內做 reg 0 讀取、12.9 換算、8 筆表比對，經 evdev
送出按鍵事件；match 鍵要另外定義一個語義（不是標準 keycode）。
缺點：上游要多一個新驅動 + DT bindings + Kconfig，審核面大；
優點：與 P1 的 `adc-keys` 模式一致、事件路徑標準。
**只有在 Kestrel 無法接手（例如 VRX reader 是寫死 i2c-3／
寫死 VRX 電壓表、無法參數化）時才走這條。**決定前先看
Kestrel 的 VRX reader 實作——本設計稿寫成時 Kestrel 源码
不在 `~/workspace/fpvOS-upstream` 樹內（獨立 repo），
所以這一點標為「待確認」，不要假設。

## 待確認（寫設計稿時無法回答的事）

1. ~~Kestrel 的 VRX 前面板 reader：bus 與電壓表是否可參數化
   （CX10 要 i2c-1 + 上表）；match 鍵在 Kestrel 是怎麼觸發對頻的。~~
   **已回答（2026-12-11，見下節）：不可參數化，需新增 `gnd401`
   block；patch 已寫好並通過 `git apply --check` 與語法檢查。**
2. 8 顆鍵對應的 evdev／UI 語義：stock code 0–7 只有名稱，
   沒有 Linux keycode 對照；由 Kestrel 整合時決定，不要自創。
   （patch 內暫定：esc → `Key::Back`、match → `Key::Link`，
   見下節；UI 語義仍待上游確認。）
3. 讀取頻率與功耗：stock 的 poll 間隔不在解出的檔案裡；
   沿用 VRX reader 的間隔，不要自訂。（patch 沿用 VRX 的
   20 ms poll 迴圈，未改。）

## B8 實查結果：Kestrel reader 不可參數化（2026-12-11）

查閱 kestrel-gnd 原始碼（`https://github.com/gehee/kestrel-gnd.git`，
上游 pin `ac54934bac5ea3672abe26937befccba747a8ee1`，
`br-external/package/kestrel/kestrel.mk` 的 `KESTREL_SITE`／
`KESTREL_PIN`；本機只在 `/tmp` 做唯讀 checkout，未改上游樹）：

- VRX reader 在 `bsp/ascent_panel.hpp` 的 `namespace gnd485`：
  `adc_device = "/dev/i2c-3"`、`adc_address = 0x54`、`levels[]` 7 筆、
  `decode()`（±89 mV 視窗，換算 `((word >> 4) & 255) * 3300 / 256`，
  即 stock 的 12.9 mV／LSB）——全部是 compile-time 常數，
  **沒有參數化入口**。
- 板子選擇在執行時按 DT compatible 分派
  （`platform/ascent_panel.cpp` 的 `board_is()`）：
  `"caddx,ascent-gnd485"` → `open_gnd485()`、
  `"skyzone,steadydigital"` → evdev keys、其他 → 無面板。
  CX10 的 DTS compatible 是 `"caddx,ascent-f401"`，
  在目前的 kestrel-gnd 裡會落到「無面板」。
- 附帶證實：`docs/ascent-input-feedback.md` 記載 VRX 的表是
  7 筆、1800 mV 是 Back（非 Match）、LINK 走 GPIO2——與本專案
  從 `ar_ldy_gnd` 解出的 CX10 表（8 筆、1800 mV 是 match、
  600 mV 是 esc、GPIO2 只給 VRX）不同，**再次確認不可抄 VRX 的表**。

### 產出：`kestrel-gnd401-panel.patch`

- 新增 `namespace gnd401`：compatible `"caddx,ascent-f401"`、
  `/dev/i2c-1`、0x54、8 筆表（Rec 400、Back／esc 600、Up 800、
  Left 1000、Right 1200、Ok 1400、Down 1600、Link／match 1800）、
  `decode()`。
- 1800 mV 映到 `Key::Link`：`PanelDebouncer` 已把 Link 的 tap
  變成 Link 事件、8 秒以上 hold 變成 Upgrade，恰好就是 stock
  的行為（tap＝對頻、8 秒 hold＝升級請求）；esc 600 mV 映到
  `Key::Back`（暫定語義，待上游確認）。
- CX10 不開 LINK GPIO（GPIO2 是 VRX 專用）；beeper 沿用 VRX
  的設定（PWM controller `1000000.pwm`、ch 0、1 kHz，
  與 stock `run.sh` 一致）。
- `Pwm::start` 改為帶 controller／channel／period／duty 參數
  （原先寫死 gnd485）；`Impl` 存所選板子的 `decode()`；
  新增 `open_gnd401()`；constructor 按 compatible 分派。
- 驗證：對 pin `ac54934b` 的全新 checkout 跑 `git apply --check`
  通過、實際套用通過；兩個被改的檔案 `g++ -fsyntax-only`
  通過（只用主機編譯器，未跑完整 kestrel-gnd build）。
- Runtime 影響：見 `kestrel-runtime-f401.md`——CX10 不需新增
  `runtime.hash` 行（自動對應 `ascent`），但 `ascent` runtime
  須在 `gnd401` block 進入 kestrel-gnd 後重建並重新 pin。

## 驗證清單（實機）

1. 原廠系統上先確認：`i2cdetect -y 1` 看到 0x54，
   讀 reg 0 的值隨按鍵變化（按住某鍵時 mV 落在對應視窗內）。
2. fpvOS 上：每顆鍵按下／放開各 10 次，確認無誤觸、無漏鍵、
   無重複觸發；match 鍵觸發對頻、且不送出普通按鍵事件。
3. 同時按兩顆鍵時不應誤判為第三顆鍵（梯形電阻網路的限制，
   stock 沒有處理，fpvOS 也不必處理，但要記錄行為）。

## 不要做的事

- 不要用 VRX 的 i2c3 binding，也不要把 P1 的 `adc-keys`／
  SoC ADC 電壓表抄過來（CX10 的 SoC ADC 按鍵梯是死碼）。
- 不要因為 0x54 看起來像 EEPROM 就綁 EEPROM 驅動
  （VRX DTS 註解已警告過）。
- 不要把 GPIO2 當作 CX10 的 match 鍵（那是 VRX 專用）。
- 不要自創 Linux keycode 對照表；語義由 Kestrel 整合時決定。
