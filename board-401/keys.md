# 按鍵（已解出）

來源：原廠 18.21.17 `usr_data0` 內 `fpv/ar_ldy_gnd`（4.2 MB，
未 strip、含 DWARF，`fpv_key_input.c`），函式
`fpv_key_input_init` / `Fxn_key_i2c_detect` / `Fxn_key_detect` /
`check_bb_match_gpio_key` / `get_i2c_key_voltage_average_mv`。
機器可讀版：`keys.json`（測試會比對 `.rodata` 原始位元組）。

## 實際走的路：I2C 前面板 ADC

- `fpv_key_input_init` 只啟動 `Fxn_key_i2c_detect` 這個 thread。
- Bus 選擇看 `fpv_sys_get_prj_type()`：`get_app_param` 從
  board_type 決定，401 → prj_type 1 → **`/dev/i2c-1`**，
  485（VRX）→ prj_type 2 → `/dev/i2c-3`。**不要抄 VRX 的 i2c3**。
- 從設備位址 **0x54**，協議：I2C_RDWR，先寫 1 byte 暫存器 0，
  再讀 2 bytes（大端）。
- 電壓換算：`mV = ((raw >> 4) & 0xff) * 12.9`
  （12-bit ADC 結果取高 8 bits，滿量程約 3.3 V），
  讀 10 次去頭去尾取平均。
- 按鍵表（24-byte entries，容差 **±89 mV**）：

| code | mV | 名稱 | code | mV | 名稱 |
|------|-----|------|------|-----|------|
| 3 | 1200 | right | 4 | 1400 | ok |
| 2 | 1000 | left | 5 | 1800 | match |
| 0 | 800 | up | 6 | 400 | rec |
| 1 | 1600 | down | 7 | 600 | esc |

- code 5（match / 對頻鍵）不走 `key_send`，而是設 flag
  讓 `Fxn_bb_match_thread` 去跑 `do_bb_match`。

## 沒在用的路（不要抄）

- **SoC ADC 按鍵梯** `Fxn_key_detect`（ADC channel 0，
  表 1120/915/705/1525/1320/1725/290/500 mV，容差 ±79 mV）：
  這個 build 裡是死碼，沒有任何 caller 或位址引用。
- **GPIO2 match 鍵**（`check_bb_match_gpio_key`，active-low）：
  只在 prj_type == 2（VRX）時用。CX10 不用它，
  CX10 的 match 鍵就是 ADC 梯上的 1800 mV。

## fpvOS 要做的

上游還沒有這個前面板 ADC 的驅動。port 需要新增一條輸入路徑：
i2c-1 上 0x54 的 client（或 userspace reader），實作 reg 0 的
2-byte 讀取、12.9 mV/LSB 換算、上面 8 筆表與 89 mV 視窗。
不要沿用 VRX 的 i2c3 前面板 ADC binding，也不要抄 P1 的 ADC
按鍵梯。
