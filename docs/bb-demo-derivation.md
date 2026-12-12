# CX10 bb_demo 有界解譯 — 推導記錄（18.21.17）

> **狀態：主機端草稿，待實機驗證。不可刷機。**
> 來源映像：`analysis/stock-usrdata/fpv/boot_ar8030/bb_demo_gnd_3v3.img`（429,056 bytes）
> SHA-256：`fc8449ccb206308ab33e36960e1437aab179cbc97ca92de44f503bab4a70814f`
> 日期：2026-12-11。靜態分析 only；未碰實機、未寫 NAND、未動上游樹。

本文件記錄 Caddx Ascent HD Goggles CX10（F401，AR9311）原廠 18.21.17 baseband
映像 `bb_demo` 的解譯過程：容器格式、early initializer 定位、已推導的表
（pin、FCH keys、flash）、以及**取不出的 704 筆 register-defaults** 與原因、
下一步。產物：`upstream-integration/patches/ascent-f401.c`（草稿，含 `#error`
防護，未完成）。

方法論對照：`~/workspace/Open8030-ref/profiles/README.md`（VRX `ascent-vrx.c`
29 pin record 對照 18.21.10 boot routine `0x20513a` 與 function table
`0x2675e0`；P1 goggles 704 筆 register-default 由有界解譯
`0x20bc98`–`0x20cf72` 取得，`gp=0x244440`、`a0=1`、`a1=1`（DEV）、config word
`0x242758=0x200`；FCH keys 在 runtime `0x238638`；pin functions 來自 early
initializer `0x208678` 經 function table `0x242cd0`）。

---

## 1. 容器格式（已確認）

| 項目 | 值 |
|---|---|
| 檔案 | `bb_demo_gnd_3v3.img`，429,056 bytes |
| Magic | `0x41528030`（file offset 0） |
| Runtime segment | file offset `0x4600`，長度 410,688 bytes（`fw_size` u32 @ `0x1c` = `0x64440`），load address `0x204000`（u32 @ `0x18`） |
| Runtime SHA-256 | `93e9a4a417069ec54c676469dc0806b7e22b1c18f8253a3b9ce6e4b44d29f1ae` |
| Config section | 內嵌 JSON，file offset `0x600`，16,384 bytes（`cfg_size` u32 @ `0x2c`）；開頭 `{"system": {}, "baseband": {"basic": {"role": "ap",...` —— 注意：內嵌 JSON 寫的是 AP，與 P1 goggles 情況相同，**不可直接用於 DEV build** |
| Trailer | fw section 後 448 bytes 全零（file offset 428,608–429,056） |
| Header u32（0x00–0x3c） | `0x41528030, 0x400001, 0xa0186d67, 0x1, 0x0, 0x0, 0x204000, 0x64440, 0xa098a00, 0x3b0, 0x200000, 0x4000, 0x0, 0x97768346, 0xbcbf17ff, 0x0` |

對照：18.21.10 Goggles 版 428,544 bytes；VRX 18.21.10 版 431,104 bytes，
SHA-256 `dc58247910af564376350404383c5c411cbec21663873fba24e70c61a3584e3c`。
本地無 VRX/P1 的 bb_demo 映像可供比對（只有 CX10；另有一份相同副本在
`dist/CX10-F401-fpvos-port-2026-12-11/analysis/stock-usrdata/fpv/boot_ar8030/`）。

## 2. Early initializer — 已定位：`0x20529a`

入口 `0x204000`：`gp = 0x268440`（auipc gp,0x64 → 0x268000；addi 0x440；
**更正**：本記錄先前寫 `0x208440` 為算術筆誤，模擬器以直接 word 解碼確認
為 `0x268440`）；清零 `[gp, 0x26df80)`（0x5b40 bytes；先前寫 `0x20df80`
亦為筆誤）；填 `[0x2ff000, 0x300000)` 為 `0x7e5aa5e7`；`sp = 0x300000`；
依序呼叫 `0x216aba`（低階 MMIO/CSR init）、`0x20529a`（主 early init）、
`0x24daec`（main-task init）。

`0x20529a` 先做 PMP 設定，接著 26 次 pin-mux 呼叫、4 次 pad-setter 呼叫，
再呼叫 context/clock/GPIO init（`0x242872`、`0x23a5f0`、`0x23c784`、
`0x218a8e`、`0x23cbae`），並直接寫 MMIO `0x0a104004/0x14/0x10`（clock/reset；
**更正**：clock base 為 `0x0a104000`，非 `0xa104000`——`lui x,0xa104` =
`0x0a104000`；本記錄先前在 GPIO/mux/clock 位址多寫了一個零，見 §13.1）。
其後函數（約 `0x205606`）讀 config word `0x263e00` 做 mode switch，經
byte-write helper `0x20555e` 寫 BB 暫存器
`0xa110009/0x5b/0x83/0x85/0x58/0x5e/0x54/0x55/0x50/0x51/0x4d`。

## 3. Pin-mux — 26 筆（已驗證）

呼叫簽章：`pinmux_set(a0=bank 0–3, a1=pin, a2=function id)`，經 trampoline
`0x2394de` → `0x218208`。26 次呼叫（bank, pin, func）：

| Pin | bank | pin | func | mux |
|---|---|---|---|---|
| A1 | 0 | 1 | 25 | 0 |
| A2 | 0 | 2 | 26 | 0 |
| A4 | 0 | 4 | 28 | 0 |
| B0 | 1 | 0 | 9 | 7 |
| B1 | 1 | 1 | 12 | 7 |
| B3 | 1 | 3 | 152 | 1 |
| B4 | 1 | 4 | 151 | 1 |
| C3 | 2 | 3 | 158 | 2 |
| C4 | 2 | 4 | 157 | 2 |
| C0 | 2 | 0 | 75 | 2 |
| C1 | 2 | 1 | 70 | 2 |
| C2 | 2 | 2 | 74 | 6 |
| C5 | 2 | 5 | 71 | 4 |
| D0 | 3 | 0 | 92 | 2 |
| D1 | 3 | 1 | 94 | 2 |
| D2 | 3 | 2 | 95 | 2 |
| D3 | 3 | 3 | 93 | 2 |
| D4 | 3 | 4 | 127 | 1 |
| D5 | 3 | 5 | 128 | 1 |
| D6 | 3 | 6 | 129 | 1 |
| D7 | 3 | 7 | 130 | 1 |
| D8 | 3 | 8 | 131 | 1 |
| D9 | 3 | 9 | 132 | 1 |
| D10 | 3 | 10 | 50 | 0 |
| D11 | 3 | 11 | 156 | 7 |
| D12 | 3 | 12 | 155 | 7 |

與 `board-401/radio-pinmux.json` 的 "goggles" 值完全一致；缺席的三個 pin
（A0、A3、B2）恰好就是該檔案中的 null。**`a2` 是 function id，不是 mux
nibble**（D4–D9 func 127–132 = 0x7f–0x84，對應 Open8030 註解 "bank 3 pins
4-9: functions 0x7f-0x84"；C4 func 157，不同於 P1 的 38）。

### 3.1 Function table 與 mux nibble 解析（已解決，26 pin 全數）

- Function table base：runtime `0x266a6c`（`0x218208` 內算出：
  `lui a5,0x267; addi a5,-0x594`；entry = base + idx\*0x78，idx = pin（bank 0）、
  pin+5（bank 1）、pin+10（bank 2）、pin+16（bank 3），與
  `Open8030-ref/tools/pin_extract.py` 的 idx 映射相同）。每 entry：14 個
  8-byte 子項（fid u32 LE、value byte、3 pad bytes `00 00 00`），以 value
  byte `0xff` 終止。
- `pinmux_set`（`0x218208`）流程：經 `0x217356` 算 idx，掃表找 fid ==
  func id，把 value byte 當作 4-bit mux nibble 寫入 GPIO mux 暫存器
  `0x0a10a02c`（bank 0）、`0x30`（bank 1）、`0x34`（bank 2）、
  `0x38/0x3c`（bank 3，pins 0–7/8–12），並在 `0x0a090140` 設 2-bit direction。
  （**更正**：mux base 為 `0x0a10a000`、GPIO base 為 `0x0a090000`；本記錄先前
  寫 `0xa10a002c`/`0xa090140` 為多一個零的筆誤，見 §13.1。）
- 交叉驗證：C2→6、C5→4、D4–D9→1、B3/B4→1 與 P1-goggles 同 pin 的值一致，
  方法可信；與 P1 的差異是真實的（B0 7 vs P1 0；C4 2 vs P1 0；D11/D12 7
  vs P1 0），另有 CX10 獨有 pin（B1、C0、C1、C3、D0–D3）。
- 另一 pinmux 呼叫者在 `0x20b14a`（C3 func 37、C4 func 38，即 plain-GPIO
  function 0x18+index），但在 direct-jal call graph 中無呼叫者，**不是**
  early-init boot path；`0x20529a` 才是 profile 的權威來源。
- 完整解析表：`analysis/bb-demo/pinmux_resolved.json`。

### 3.2 Pad bytes（已解決）

- Pad setter 是 `0x2187ec`（經 trampoline `0x2394e2`），參數
  (bank, pin, pad_arg)；其計算與 `ar_rf_setup_pins` 完全一致
  （`pad&8?0x30: pad&4?0x20: pad&2?0x10: 0`，再加
  `pad&0x40?0: pad&0x20?2: 1`），寫 6-bit 欄位到 GPIO+0x14/0x18（bank 2）
  或 0x1c/0x20/0x24（bank 3），shift 為 (pin%4)\*8。這是 CX10 對應 VRX
  "stock 0x219b78 argument" 的函數。
- Early init 只呼叫 4 次：(bank 3, pins 0–3, pad `0x12`)。其餘 pin pad 0。
  `0x2394e2` trampoline 的唯一呼叫者是 `0x20529a`；`0x2187ec` 的另一呼叫者
  是 `0x209d86`（direct，runtime path，非 early init）。
- 因此 profile 的 pad：D0–D3 = `0x12`，其餘 0。

### 3.3 Profile 格式對照

Open8030 要求（`src/rf_device.c` `ar_rf_setup_pins`、`src/boot.c`
`validate_board`）：record `{bank, pin, mux, pad}`，mux 0–15，
pin < pin_count[bank] = {5,5,6,13}，最多 29 筆，pad 非零只允許 bank 2–3。
CX10 的 26 筆全數合規。

## 4. FCH keys — 25 筆（已確認）

Runtime `0x253a40`（fw offset `0x4fa40`），前有字串 "al_code_len"，後有
"bb_phy_sctx_es"。25 個 u32 LE（完整 100-byte blob 以 byte search 驗證）：

```
0x00000002, 0x00000001, 0x00000000, 0x00000100, 0x00000200,
0x00010000, 0x00010100, 0x00010200, 0x00020000, 0x00020100,
0x00020200, 0x00030000, 0x00030100, 0x00030200, 0x00040000,
0x00040100, 0x01010000, 0x01010100, 0x01010200, 0x01020000,
0x01020100, 0x01020200, 0x01030000, 0x01030100, 0x01030200
```

與 P1-goggles / VRX / P1-air 的鍵表位元組完全相同（這是同廠商共用鍵表，
但此處是從 CX10 映像直接讀出，非抄錄）。產生腳本：
`analysis/bb-demo/extract_fch_flash.py`。程式引用尚未完整追蹤（僅見兩處
`lui 0x253`：`0x20dfa4` 算出 `0x252800`，`0x217caa` 在 session-setup 函數
`0x217b00` 內，均非直接指向 `0x253a40`）；鍵值本身已確認。

## 5. Flash table — 19 筆（已確認，來自 CX10 映像本身）

Runtime `0x263b3c`，19 entries × 32 bytes。Entry 佈局（由映像位元組推導）：

| 欄位 | 內容 |
|---|---|
| [0..2] | JEDEC ID（manufacturer, type, density） |
| [3] | 0 |
| [4..7] | `0x30000`（id_length 3） |
| [8..11] | `0x8000`（sector 32 KiB） |
| [12..15] | `0x1000000 \| (capacity/32768)` |
| [16..19] | 0 |
| [20..23] | 1 |
| [24..27] | flags（僅 entry 5 = 7，其餘 0） |
| [28..31] | 名稱字串指標（指向 `0x258a60` 的字串表） |

容量映射 `(field3 & 0xffff) * 32768` 驗證：19 筆全數自洽
（0x19→16 MB、0x16→4 MB、0x15→2 MB、0x17→8 MB）。19 筆：

| # | JEDEC ID | 容量 | 名稱 |
|---|---|---|---|
| 0 | ef 60 19 | 16 MB | mx25u25643g |
| 1 | c2 25 39 | 16 MB | mx25u12835f |
| 2 | c2 25 38 | 16 MB | mx25l25635e |
| 3 | c2 20 19 | 16 MB | gd25lb256ey |
| 4 | c8 67 19 | 16 MB | w25q256jviq |
| 5 | ef 40 19 | 16 MB | w25q256jvim（flags=7） |
| 6 | ef 70 19 | 16 MB | w25q32jv |
| 7 | ef 40 16 | 4 MB | w25q16jwiq |
| 8 | ef 60 15 | 2 MB | w25q16jwim |
| 9 | ef 80 15 | 2 MB | xm25qu16cu |
| 10 | 20 50 15 | 2 MB | fm25w16a |
| 11 | a1 28 15 | 2 MB | gt25q16a |
| 12 | c4 60 15 | 2 MB | zb25lq16 |
| 13 | 5e 50 15 | 2 MB | gd25q16e |
| 14 | c8 40 15 | 2 MB | xt25f64fssigt |
| 15 | 0b 40 17 | 8 MB | 名稱指標與 entry 11 相同（0x258ae4） |
| 16 | c4 60 16 | 2 MB | gd25lq64eqig |
| 17 | c8 60 17 | 2 MB | gt25q32a |
| 18 | c4 60 16 | 4 MB | （名稱指標 NULL） |

注意：entry 16 與 18 同 JEDEC ID（c4 60 16）但容量不同（2 MB vs 4 MB），
與 VRX profile 的兩筆 c4 60 16（2 MB、4 MB）對應；entry 15 的名稱指標重複
與 entry 18 的 NULL 指標是映像原有的特徵，照實記錄。程式引用尚未追蹤
（data 區無 `0x263b3c` 指標；`lui 0x263/0x264` + `addi` 的組合未在
reachable code 內找到——SPI driver 可能經間接呼叫抵達）。P1 goggles 用
SFDP-only（`flash_parts=NULL`）；CX10 映像內確實有此 JEDEC 表，故草稿採用
19 筆 JEDEC 表（來自 CX10 映像，非抄 VRX）。

對應 Open8030 格式：`struct ar_flash_part { uint8_t id[6], id_length,
reserved; uint32_t capacity; }`（`include/ar_flash_spi.h:21`）。

## 6. I/O-domain mask — 部分確定（bit 2 = SET；bit 1 未證實）

- Reachable code 中唯一寫 GPIO+0（`0x0a10a000`）之處在 `0x2428a2`
  （**更正**：先前寫 `0xa10a0000` 為筆誤）
  （經 `0x242872`，early init 以 `a0=0` 呼叫一次）：arg==1 → `GPIO+0 &= ~4`
  （清 bit 2）；否則 → `GPIO+0 |= 4`（設 bit 2）。Early init 傳 `a0=0`，
  故 **bit 2 是 SET**。
- Bit 1 從未被任何 reachable code 寫入（raw 掃描：`ori a4,a4,2` 僅在
  `0x225a02`，上下文是 struct byte 操作 `0x70(s0)`，非 GPIO+0；
  `ori a4,a4,4` 在 `0x23cc76`、`0x23fa28`、`0x2428da`，前兩者亦為 struct
  欄位操作）。因此 mask = 4 +（bit 1 的 reset 值，靜態無法得知）。
- P1 goggles 用 `io_domains=2`（"stock sets bit 1 and clears bit 2"）——
  CX10 在 bit 2 上與之相反。**不可假設 mask 6**；bit 1 需實機量測
  （stock boot 後讀 GPIO+0）或正確 reset model 的模擬。
- 草稿採用 `io_domains = 0`：driver 預設（bank 2 見 → bit 1，bank 3 見 →
  bit 2，即 mask 6，因 CX10 用 bank 2+3）。這與 stock「設 bit 2」的行為一致，
  bit 1 則留給預設值，待實機驗證。

## 7. Register defaults（704）— 靜態掃描未找到；已由有界模擬還原（§13）

> **狀態更新（2026-12-11 下午）：**本節的靜態掃描皆失敗，但有界模擬器
> （§13）已由 init 函數 `0x223abc` 還原 **704 / 704** 筆，寫入
> `patches/ascent-f401.c` 並移除 `#error` 防護。本節保留失敗的靜態嘗試
> 作為方法記錄；成功的方法見 §13。

### 7.1 嘗試過的靜態表掃描（皆失敗）

- P1/VRX 格式的靜態表（u16 off ≤0xdfc、%4==0、u16 pad==0、u32 val）：
  最長有效 run 僅 301 筆（nz=1 的零區）；放寬 pad 條件亦同（max 301）。
- P1 的 704 個 offset **不是**完整連續掃描 0x0–0xdfc（那會是 896 個 word）；
  **更正**：經驗證為 `{0x000–0x4fc} ∪ {0x800–0xdfc}`（各 320 + 384 = 704），
  排除 0x500–0x7ff（P1 與 VRX 皆然，見 §13.1）。CX10 映像中僅 9 個 P1 的
  (offset, value) pair 出現，最長 in-order P1-record run 為 1——CX10 的
  defaults **不是以表格存放，也大多不等於 P1 的值**。
- `Open8030-ref/tools/extract_profile.py --dump`：defaults NOT FOUND，
  pins NOT FOUND，FCH candidates 在 `0x24cd8c` 是 function-table 區的誤報。

### 7.2 嘗試過的「單一 704 迴圈」搜尋（皆失敗）

- BB-write helper `0x205764` 的語義已解碼：`bb_write(a0=reg, a1=value)`，
  `a2 = a0>>16`（MMIO word offset，自 base `0xa110000`），
  `a6 = a0[15:8]`（bit 位置，`th.extu a6, a0, 15, 8`），mask =
  `(1<<(a0&0x1f))-1`（若 `a0&0xe0==0`）否則全 1；read-modify-write bitfield
  insert（`th.lrw`/`th.srw`，addr = `0xa110000 + (a0>>16)`）。
  Byte-write helper `0x20555e`：寫 byte a1 到 address a0（mask/shift 依
  `a0&3`）；其呼叫者包括 `0x224a78`/`0x224a86` 與 mode-switch 函數
  `0x20558e`（**更正**：先前寫「唯一呼叫者是 0x224a78/0x224a86」不完整，
  該呼叫者清單來自未含 `0x20558e` 的 reachable-set traversal）。
- `0x205764` 有 44 個呼叫者（`analysis/bb-demo/callers.json`）。逐一分析後，
  最大 loop-enclosed writer 是 `0x224a78`（479 insns、2 迴圈、5 個 enclosed
  sites——常數/係數表 builder，非 BB defaults）、`0x22b682`（4 sites）、
  `0x21daf0`（loop bound 0x60=96、3 sites——per-channel setup）。`0x2c0`
  立即數皆為 address offset（channel+0x2c0），非 704 count。`0x22cd4e`
  （266 insns）是 channel-config applier，非 defaults writer。
- Context 建立鏈：`0x20529a` → `0x242872` → `0x23c97e(a0=1,a1=1)` →
  `0x23c900`（allocator：`malloc(a0*a1+0x50)`，呼叫 `0x23a5bc`、`0x238adc`、
  `0x23a610`——mutex/refcount helpers，非 register writer）。其餘 early-init
  callee（`0x23a5f0`、`0x23c784`、`0x218a8e`、`0x23cbae`）皆為小型
  context/mutex glue。
- 另有數個大型函數（`0x224a78`、`0x22b682`、`0x209fa2`、`0x20c42c`、
  `0x221e1c`）在 direct-jal call graph 中**無呼叫者**——radio stack 大量使用
  function pointer / task dispatch，靜態 call graph 到此為止。
  `0x209fa2` 參考 `0x263340`（flash 表與 config word 附近的資料結構），
  是 config/parameter loading，非 defaults writer。

### 7.3 結論

CX10 18.21.17 的初始 BB register 值由**程式碼**產生（經 `0x205764` 的
bitfield 寫入、`0x20555e` 的 byte 寫入、直接 MMIO store、以及讀 config word
`0x263e00` 的 mode switch），分散在眾多小型 applier 中；**只能以有界模擬
（bounded emulation）完整還原，無法以表掃描取得**。該模擬已建立並成功
還原 704 / 704 筆（§13）；靜態掃描的失敗本身就是「無靜態表」的證據。

## 8. T-Head 自訂指令 — 已解決（反組譯用）

韌體跑在 T-Head core 上：capstone 5.0.7 無法解 opcode `0x0b`（custom-0），
曾使線性反組譯中斷（例：`0x205770` word `0x3c85380b` = `th.extu a6, a0, 15, 8`）。
解法：解析 spec 的 wavedrom 編碼（111 個 custom encoding），
參考 `toolchain.json` 引用的 `T-head-Semi/thead-extension-spec`（已複製
`.adoc` 到 `analysis/bb-demo/thead-spec/`）。
工具：`analysis/bb-demo/thead_util.py`（spec parser + `thead_decode`）、
`traverse2.py`（recursive traversal；現為 4,447 reachable insns、88
functions、僅 6 個未解碼停止點，之前為 2,171 個）、`dumpfn.py`（單函數
dump，jal target 已解析）、`callgraph2.py`（per-function call graph →
`callers.json`、`funcsizes.json`）、`find_funcs.py`（prologue 掃描 →
`functions2.txt`，1,097 candidates）、`bbwrite_callers.py`。
已解碼的 T-Head 助記符：`th.lrw`、`th.srw`、`th.lrbu`、`th.srb`、
`th.lrhu`、`th.srh`、`th.ext`、`th.extu`、`th.mula`、`th.addsl`、`th.lwib` 等。
語義以 spec 確認：`th.extu rd,rs1,imm1,imm2` → `rd = rs1[imm1:imm2]`
zero-extended；`th.lrw rd,rs1,rs2,imm2` → `rd = mem[rs1 + (rs2<<imm2)]`；
`th.mula rd,rs1,rs2` → `rd = rd + rs1*rs2`（用於 table index
`0x266a6c + 0x78*idx`）。注意：`dumpfn.py`/`traverse2.py` 印出的 jal
target 為絕對位址（capstone 印 PC-relative offset；target = PC + offset，
已對 jal 編碼手動驗證，例如 `0x20406a` → `0x216aba`）。

## 9. 產出檔案

| 檔案 | 內容 |
|---|---|
| `upstream-integration/patches/ascent-f401.c` | 草稿 profile：26 pins、25 FCH keys、19 flash parts 已填；defaults 缺失處有 `#error` 防護，**不可編譯、不可當 profile 用** |
| `upstream-integration/bb-demo-derivation.md` | 本文件 |
| `analysis/bb-demo/thead_util.py`、`traverse2.py`、`dumpfn.py`、`callgraph2.py`、`find_funcs.py`、`bbwrite_callers.py` | T-Head-aware 反組譯與分析工具（已由 `/tmp/cx10/` 遷入，路徑已修正） |
| `analysis/bb-demo/thead-spec/` | T-Head extension spec 的 `.adoc`（163 檔，解碼器所需） |
| `analysis/bb-demo/extract_fch_flash.py` | 由映像重新產生 FCH keys 與 flash 表的 C 陣列 |
| `analysis/bb-demo/pinmux_resolved.json` | 26 pin 的 func→mux 解析結果 |
| `analysis/bb-demo/callers.json`、`funcsizes.json`、`functions2.txt`、`reachable2.txt`、`calls2.txt` | Call graph 與 traversal 輸出 |
| `analysis/bb-demo/SIMULATOR-PLAN.md` | 模擬器工作量評估（指令子集、MMIO 行為、難點與不確定處） |
| `analysis/bb-demo/rv32emu.py` | RV32IMC + M + Zicsr + T-Head 模擬器（§13） |
| `analysis/bb-demo/run_defaults.py` | 執行 `0x223abc` 並輸出 `defaults.json` 的驅動程式 |
| `analysis/bb-demo/defaults.json` | 還原出的 704 筆 defaults（含每筆寫入來源與假設清單） |
| `analysis/bb-demo/emit_defaults_c.py` | 由 `defaults.json` 產生 `ascent-f401.c` 的 `defaults[]` C 陣列 |

## 10. 表格筆數總覽

| 表 | 筆數 | 狀態 |
|---|---|---|
| register-defaults（704） | **704 / 704** | **已還原**（§13：有界模擬 `0x223abc`，302 nonzero，寫入 `ascent-f401.c`，`#error` 已移除） |
| pin records | 26 / 26 | 已驗證（§3） |
| FCH keys | 25 / 25 | 已驗證（§4） |
| flash table | 19 / 19 | 已驗證（§5，來自 CX10 映像） |
| I/O-domain mask | 部分 | bit 2 = SET 已證；bit 1 未證實（§6） |

## 11. 下一步

**有界模擬器已完成，704 筆 defaults 已還原（§13）。**剩下的工作：

1. **實機驗證（最關鍵）：**用 stock 18.21.17 開機後量測，確認模擬假設
   （§13.4）與三個靜態分析已窮盡的衝突（GM8827C I2C bus/address、
   GM8827C PDWN GPIO20 vs GPIO68、GPIO65 MPU6509 CS vs ADV7280_INT），
   以及 GPIO+0 bit 1 reset 值（io_domains）。見
   `upstream-integration/hardware-verify.md`。
2. **上游整合：**`ascent-f401.c` 已可編譯且通過 `validate_board` 條件
   （defaults_length 5632、pins 104、keys 100、flash 19），但仍是主機端
   草稿；接續 Kconfig／updater backend／firmware package／display profile
   的上游整合，並以實機 radio association／video 驗證。

較小的待查項（便宜，可先做）：
1. 檢查 `0x225a02` 的 `ori a4,a4,2` 上下文（已查：struct byte 操作，非 GPIO+0——bit 1 仍未證實）。
2. 追蹤 flash 表 `0x263b3c` 的程式引用（SPI driver 經間接呼叫抵達）。
3. ~~辨識含 `0x205606` 的 mode-switch 函數及其呼叫者~~（已辨識：mode-switch
   函數起點為 `0x20558e`，讀 config word `0x263e00`，以 byte-write 寫 BB；
   無 direct-jal 呼叫者，經 function pointer 抵達——見 §13.3）。

## 12. 邊界遵守

- 未做 U-Boot 密碼繞過、窮舉、patch、USB RAM/download mode 入口。
- 未宣稱可刷機或已驗證；所有產出標明主機端草稿／待實機驗證。
- 未把 VRX/P1 的硬體值抄到 CX10：defaults 由 CX10 映像模擬得出
  （§13），`#error` 防護已於表還原且交叉核對通過後移除；
  FCH keys 與 flash 表雖與 VRX 列表相同，但皆由 CX10 映像位元組直接讀出並
  驗證（FCH 100-byte blob、flash 19×32-byte entries 含容量欄位與名稱字串），
  非抄錄。Pin 與 I/O-domain 的 CX10 獨有差異（B0 mux 7、C4 mux 2、
  D11/D12 mux 7、bit 2 SET）已如實記錄。

## 13. 有界模擬 — 704 筆 defaults 已還原（2026-12-11 下午）

### 13.0 結果總覽

- 模擬器：`analysis/bb-demo/rv32emu.py`（RV32IMC + M + Zicsr 子集 +
  T-Head 子集 + 最小單精度 FP），評估見 `SIMULATOR-PLAN.md`。
  速度約 340k steps/sec。
- 目標函數：**`0x223abc`**（CX10 的 radio init 函數，相當於 P1 的
  `0x20bc98`）。入口 args (0,0,0)——dispatcher `0x22612a` 的 tail-call
  條件（a0==0 且 a1==0）；函數在第一次 BB 寫入前已覆寫 a0–a3，故 entry
  args 不影響 BB 寫入。
- 結果：**704 / 704 個 profile offset 皆由 `0x223abc` 寫入，共 794 次
  BB 寫入，302 個 nonzero word**。兩次執行得完全相同的 BB 陣列
  （deterministic）。輸出：`analysis/bb-demo/defaults.json`（每筆含寫入
  來源 PC 與假設清單），C 陣列由 `emit_defaults_c.py` 產生，
  已寫入 `patches/ascent-f401.c`，`#error` 防護已移除。
- 驗證：`gcc -fsyntax-only` 通過；以 Open8030 `include/ar_boot.h`
  連結測試程式檢查：`defaults_length=5632`（704×8）、`pins_length=104`、
  `keys_length=100`、`flash_part_count=19`，`boot.c` 的
  `validate_board` 條件 **PASS**。抽查值：BB+0x0 `0x1801007c`、
  BB+0x8 `0x80000e02`、BB+0xb00 `0x14080173`、BB+0xd50 `0x76543210`。
- 仍是主機端草稿：未經實機驗證；radio association／video 仍待硬體驗證。

### 13.1 本節修正先前記錄的錯誤

1. **gp = 0x268440，不是 0x208440。**直接 word 解碼：`0x204000` 的
   `auipc gp, 0x64` → 0x268000；`addi gp, gp, 0x440` → 0x268440
   （= fw image 末端 0x204000+410688 = RAM globals 起點）。先前記錄的
   `0x208440` 是把 imm 0x64 當成 0x4 的算術筆誤。BSS 清零區間為
   `[0x268440, 0x26df80)`（0x5b40 bytes，5,840 words），是真實迴圈
   （非 no-op）；先前寫的 `0x20df80` 亦為筆誤。
2. **MMIO base 是 `0x0a0xxxxx`，不是 `0xa0xxxxxx`（BB 除外）。**
   `lui x,0xa090` = 0x0a090000（GPIO）、`lui x,0xa10a` = 0x0a10a000
   （mux，暫存器 0x0a10a02c/0x30/0x34/0x38/0x3c）、
   `lui x,0xa104` = 0x0a104000（clocks）、direction 0x0a090140、
   io_domains GPIO+0 = 0x0a10a000。僅 BB base 是 0xa110000
   （`lui x,0xa110`）。先前記錄在 GPIO/mux/clock 位址多寫了一個零。
   `rv32emu.py` 與 `SIMULATOR-PLAN.md` 已修正。
3. **P1 的 704 個 offset 不是 0x0–0xdfc 連續掃描。**經驗證為
   `{0x000–0x4fc} ∪ {0x800–0xdfc}`（320 + 384 = 704），排除
   0x500–0x7ff；P1 與 VRX 皆然。BB register file 本身是 0x0–0xdfc
   = 896 words，profile 只用其中 704 個。
4. **先前摘要中的靜態立即數有轉錄錯誤**（缺／多零）。以模擬器
   first-write 值與反組譯為準：BB+0x0 = 0x1801007c、BB+0x8 =
   0x80000e02、BB+0xc = 0x7074000、BB+0x10 = 0xc0800000、BB+0x14 =
   0xfdf8、BB+0x18 = 0x16000000（或 0x23000000，依 bit 9）。
5. **BB 視窗 bug（重要，導致早期誤判 512/704）。**
   模擬器最初把 BB 陣列設為 704 words，BB_END = 0xa110b00，於是
   blocks 11–13（0xb00–0xdfc）的寫入被 `_region` 分類為「未知 MMIO」
   而靜默 stub 掉，早期執行誤報「`0x223abc` 只寫 512 個 offset，
   缺 blocks 11–13」。修正為 896 words（BB_END = 0xa110e00）後，
   `0x223abc` 寫入全部 704 個 offset。**blocks 11–13 並非由另一函數寫入，
   而是 `0x223abc` 本身經直接 store（0x224904 起）與 bb_write
   （0x205796）寫入。**此 bug 的教訓：MMIO 視窗邊界必須與暫存器檔案
   大小一致，否則靜默丟失寫入。
6. **byte-write helper `0x20555e` 的呼叫者**不只 `0x224a78`/`0x224a86`，
   mode-switch 函數 `0x20558e` 也呼叫它（見 §7.2 更正）。

### 13.2 驗證：Phase 1 入口路徑

`rv32emu.py entry`：由 `0x204000` 跑 131,606 steps 至 scheduler-start
呼叫 `0x21415c`，乾淨停止；BB nonzero words 0（early init 不寫 BB
defaults，符合預期）；MMIO 讀 67、寫 304。
**Pinmux 完全吻合**：26 次 mux 寫入最終值 bank 0（0x0a10a02c）= 0x0、
bank 1（0x0a10a030）= 0x11077、bank 2（0x0a10a034）= 0x422622、
bank 3 pins 0–7（0x0a10a038）= 0x11112222、bank 3 pins 8–12
（0x0a10a03c）= 0x77011，與 `pinmux_resolved.json` 完全一致。
此驗證確認模擬器的解碼、執行與 MMIO stub 正確。

### 13.3 驗證：`0x223abc` 與交叉核對

- **寫入分佈：**794 次寫入，704 個 distinct offset，blocks 0–4 與
  8–13 各 64 個；最後一次 BB 寫入在 step 221,837，之後至 20M steps
  皆無 BB 寫入（函數進入涉及 mutex/queue 的 wait loop，不返回——它是
  radio task 主體，非一次性 init；但 BB 寫入皆在 init 階段完成）。
  從 post-Phase-1 狀態重跑結果相同（struct `0x2633ec` 不變）。
- **First-write 值與反組譯立即數一致**（見 §13.1.4）；最終值與
  first-write 不同處為後續 bb_write 覆寫（例：BB+0xb28 先寫 0x300f，
  後由 bb_write 改為 0xc8c3c8c）。
- **與 P1 的結構對照（僅作結構參考，值絕未抄錄）：**共享處吻合
  （BB+0x0 0x1801007c、0x8 0x80000e02、0x10 0xc0800000、0x14
  0x0000fdf8、0x28 0x50400100、0x2c 0x2、0xb00 0x14080173、0xb38
  0x300f、0xb3c 0x42004008、0xd10 0x10、0xd50 0x76543210）；CX10
  獨有處不同（BB+0x18 0x16000000 vs P1 0x23000000、0x1c 0x666666 vs
  0x3d0ad7、0x20 0xd00505 vs 0x700404、0x34 0x2d2d6c00 vs 0x2dbd6c00、
  0x38 0xbcbc58 vs 0xbc9858、0xb20 0x140a4173 vs 0x14080173、0xc00
  0x4cbeff56 vs 0x0cbe0046、0xc04 0x0aa15e10 vs 0x95515e10）。此對照
  強烈顯示模擬器產生的是真正的 CX10 值。
- **Blocks 11–13 直接 store 的反組譯驗證**（函數 0x224904 起）：
  `lui a2,0x14080; addi 0x173` → BB+0xb00 = 0x14080173；
  `lui a2,0x140a4; addi 0x173` → BB+0xb20 = 0x140a4173；
  `c.lui a2,3; addi 0xf` → BB+0xb28 = 0x300f、BB+0xb38 = 0x300f；
  `lui a2,0x42004; addi 8` → BB+0xb3c = 0x42004008。皆與模擬器
  first-write 一致。51 次 blocks 11–13 寫入來自 bb_write 本身
  （0x205796 的最終 store），其餘來自 0x224904 起的直接 store。
- **Mode-switch 函數**起點為 **`0x20558e`**（非 0x205606）：
  args (a3, a4, a5)，依頻率選 band s0 = 0..5；讀 config word
  `[0x263e00]`（映像值 0xffffffff =「尚未套用任何 band」），若等於
  s0 則立即返回，否則經 `0x20555e` 寫該 band 的 BB byte 並存 s0。
  無 direct-jal 呼叫者，經 function pointer 抵達。Band 寫入皆在
  block 0（0x09/0x50/0x54/0x55/0x58/0x5b/0x5e/0x83/0x85），不影響
  blocks 11–13。
- **Dispatcher `0x22612a`**：a0==1 → 0x2263c8；a0==2 → 0x227dde；
  a0==0 且 a1==1 → 0x226356；a0==0 且 a1==7 → 0x22618e（cleanup）；
  a0==0 且 a1==0 → tail-jump `0x223abc`（0x22618a）。無 direct-jal
  呼叫者，經 function pointer 抵達。
- **Sibling appliers（mode-dependent updates，不屬 init defaults）：**
  `0x22b682`（args 0,0,0 時乾淨返回，74,663 steps）改 13 個 offset
  （BB+0x9a0–0x9f0 0x3c30→0x3c20、BB+0xa28 0x1011414→0x3011414）；
  `0x22cd4e`（FP 算術修復後乾淨返回，7,052 steps）改 2 個 offset
  （BB+0xa00/0xa10 0x168f→0x1507）。皆不納入 profile，符合 P1 方法論
  「只取 initial 704 writes，不取後續 mode-dependent updates」。
  `0x21d6d2`（args 0,0,0）卡在 64-bit 除法迴圈（decimal 轉換重複執行，
  似 periodic/status task），僅寫 block 8 的 2 筆；`0x224a78`/`0x224a86`
  需 context pointer（args 0 時在 0x70/0x74 寫入 fault）；
  `0x222dae` 無論何種 args 皆 36 steps 返回、0 寫入。皆非 blocks
  11–13 的寫入者（blocks 11–13 已由 `0x223abc` 寫入，見 §13.1.5）。
- **未解的 0x77 自訂指令：**opcode 0x77 的 word 不在 T-Head spec 複本中
  （spec 皆為 opcode 0x0b）。`0xc0e61777`（flash-magic 函數 0x24301a）
  以 cache-sync no-op 建模；`0xdf8506f7`/`0xdf8507f7`/`0xf0c51577`
  （定點除法 helper 0x229690）以 no-op 建模，**僅用於對應呼叫者觸及
  哪些 BB offset——經該路徑產生的值不可信**。`0x223abc` 的 704 筆
  不依賴這些指令（`0x22cd4e` 的 2 筆改動才經 0x229690，且已排除）。
- **0x21d6d2 的除法迴圈**與 704 筆無關（見上）。

### 13.4 模擬假設（「模擬得出」與「假設」的區分）

以下皆記錄於 `defaults.json` 的 `assumptions`：
1. MMIO 讀取未寫入時回 0（GPIO 0x0a090000、mux 0x0a10a000、
   clocks 0x0a104000、misc 0xeffff000/0xe0800000、未知視窗）。
   Clock-status bit 31 讀為 0，故 `0x20529a` 的 clock 寫入序列會執行。
2. Flash（0xe0000000）讀為 0xffffffff（erased），寫入會儲存；該視窗
   無 flash image 可用。
3. Timer（0x00140000）：寫入 load `[0x98]` 後，status `[0xa4]` 讀 `count`
   次為 0、其後為 bit 2（done）；未 load 時立即讀為 done，poll 不會
   無限自旋。無此模型時 `0x223abc` 會在 poll `[0x001400a4]` bit 0 處
   無限迴圈（診斷執行中 76,666 次讀取）。
4. CSR file 為 stub dict（無 PMP／中斷建模）。
5. 自訂 0x77 word `0xc0e61777`（flash-magic）視為 cache-sync no-op；
   `0xdf8506f7`/`0xdf8507f7`/`0xf0c51577`（定點 helper 0x229690）視為
   no-op，僅用於對應 `0x22cd4e` 觸及的 offset，其值不可信且未納入
   profile。
6. `0x223abc` 以 args (0,0,0) 執行（dispatcher tail-call 條件）；函數
   在首次 BB 寫入前已覆寫 a0–a3。
7. Config struct `0x2633ec` 維持映像值（+4=0x10000、+20=0x101、其餘 0）；
   Phase 1 不改變它。Band config word `0x263e00` 維持 0xffffffff
   （未套用 band）。
8. BB 暫存器 reset 值為 0；未被 init 寫入的 offset 保持 0（本執行中
   無此情形：704 個 profile offset 全數寫入）。
9. BB 讀取回傳模擬器的 `bb[]` 陣列值（僅由寫入建立），故 bb_write 的
   read-modify-write 鏈是自洽且 deterministic 的；實機上 BB 暫存器
   的 reset 值若非 0，則以 BB 讀值作分支決策的路徑可能不同——待實機
   驗證。

### 13.5 模擬器除錯記錄（供後續維護）

- C 格式單運算元形式（`c.addi`/`c.slli`/`c.srli`/`c.srai`/`c.andi`
  的 regs=(rd,)；`c.add`/`c.sub`/`c.and`/`c.or`/`c.xor` 的 regs=(rd,rs2)，
  rd 同時為 rs1）；C load/store 運算元形狀為 (reg, imm, reg)；
  `jal` 無 reg 運算元時 rd 預設為 ra；CSR 偽指令（`csrw`/`csrr`/
  `csrs`/`csrc`/`csrci`）不寫 rd（capstone 的 detail 中 CSR 不在
  operands，須由 `op_str` 解析）；`div` 為 trunc-toward-zero；
  `lb`/`lh` 需 sign-extend；T-Head memidx 家族（`th.lbuia/lbuib/
  lhuia/lhuib/lwia/lwib/sbia/sbib/shia/shib/swia/swib`：'a' =
  increment-after、'b' = increment-before，delta = sext(imm5)<<imm2，
  由 `thead-spec/xtheadmemidx/*.adoc` 驗證）；FP 暫存器（`ft0-ft7`、
  `fs0-fs11`、`fa0-fa7`、`f0-f31`）與整數暫存器分開對應；FP 運算
  （`fadd/fsub/fmul/fdiv/fsqrt/fsgnj/fsgnjn/fsgnjx/fmin/fmax/feq/flt/
  fle/fcvt.s.w/fcvt.s.wu/fcvt.w.s/fcvt.wu.s/fclass.s/fmv.s`）以 Python
  struct float32 實作；偽指令 `sltz`/`sgtz` 已加入。
- T-Head 語義（由 spec 確認）：`th.extu rd,rs1,imm1,imm2` →
  `rd = rs1[imm1:imm2]` zero-extended（ENC 順序為 rd, rs1, imm2,
  imm1——imm1 為 HIGH bit）；`th.ext` sign-extended；
  `th.lrw/srw/lrbu/srb/lrhu/srh` → addr = rs1 + (rs2<<imm2)；
  `th.mula rd,rs1,rs2` → `rd += rs1*rs2`；
  `th.addsl rd,rs1,rs2,imm2` → `rd = rs1 + (rs2<<imm2)`；
  `th.lwib` = increment-before load、`th.swia` = store-then-increment；
  `th.dcache`/`th.icache`/`th.sync` = no-op。
- Capstone 注意事項：`jal`/`c.jal`/branch 立即數為 PC-relative offset；
  `csrw`/`csrr` 的 CSR 不在 detail operands 中；capstone 印出偽助記符
  （`not`、`seqz`、`snez`、`neg`、`bgtz`、`c.unimp`、`sltz`、`sgtz`、
  `csrw`、`csrr`）；capstone 遇不可解碼的自訂 word 時拋 StopIteration
  （非部分結果）——須逐指令包裝並 fallback 到 `thead_decode`。
- `0x24301a`（flash-magic 函數，`0x216aba` 以 a0=0x9c40 呼叫）：讀
  `[0xe0004000]`/`[0xe0004004]`；若皆為 0 或皆為 0xffffffff（erased），
  讀 `[0xe000bff8]`/`[0xe000bffc]`，寫 a4（=a0）與 a5（=0）至 flash
  後返回。Flash stub 回 0xffffffff 走與 0 相同的路徑。
- `0x23a5bc`（refcount/init）：counter `[0x265170]` 由映像值 0x9999
  增至 0x999a ≠ 1，故不啟動 scheduler——與模擬一致。
- `0x23baa2`（lazy-init getter）：讀 flag `[0x26ba48+0x64]`；若為 0
  且 `[0x26ba48+0x2a4]` 為 0，呼叫 `0x20f77a(0x18)` 並存結果。
  Struct `0x2633ec` 的 +8 欄位在模擬中由其回傳 byte 填入。
- `0x217514`（delay/wait helper）：檢查 a0 對齊（andi 3）與 a0 ≤ 0xff，
  `a0 >>= 2`，寫 timer load `[0x00140098]`，poll status
  `[0x001400a4]`：bit2 → 成功（讀 `[0x0014009c]`、存至 [a1]、回 0）；
  bit1 → 回 0xfffdF2FF；bit0 → 回 0xfffdF2FB。
- `0x217730`（wait 函數）：讀 s0 = `[0x269f88]`；若為 0 走 early path；
  否則迴圈呼叫 `0x2175f8`（回 2 - (bit0 of [s0+0x30])，即 bit0 置位時
  繼續迴圈）。模擬中 `[0x269f88]` = 0，故非自旋來源。
- `0x21d6d2` 的 64-bit 除法 helper（0x24d3ea）呼叫：多為除以 10
  （decimal 轉換），dividend 循環重複同一數值——疑似 periodic/status
  task 的格式化迴圈，非一次性 config writer。

