# 電池、溫度、頭追（已解出）

來源：原廠 18.21.17 `usr_data0` 內 `fpv/ar_ldy_gnd`、
原廠 DTB（`../analysis/stock-cx10.dts`）、`run.sh`、
`usr/lib/inv-mpu6509*.ko`。

## 電池

- 電池電壓 = **SoC ADC channel 1**，
  `uav_ar_misc_get_battery_voltage_mv` →
  `ar_hal_adc_get_millivolt(1)`，單位 mV，直接回傳，
  `Fxn_period_msg_to_gui` 定期讀取後送 GUI，
  並對 raw 值做移動平均。
- ar_ldy_gnd 裡**沒有電池電壓→百分比的擬合表**；
  換算在 HAL / ADC 驅動層（分壓比在硬體上）。
  之前待辦寫的「電池擬合」其實是誤會——真正有擬合的是
  下面的 SoC 溫度感測器，不是電池。
- `uav_ar_misc_get_battery_raw_voltage_mv`（raw 版）是死碼，
  沒有 caller。

## CPU 溫度

- 原廠 DTB **沒有** soc_temp / temperature 節點。
  原廠 userspace 是直接 `mmap /dev/mem` 讀 protemp 暫存器
  （`fpv_sys_get_cpu_temp`）：
  - base `0xA108000`，mmap 0x1000。
  - 寫 1 到 offset 0x00（啟動）；讀 offset 0x38，
    OR 上 0x70 後寫回；睡 3 ms。
  - 讀 offset 0xcc（低位）與 offset 0xd0 的 bit 0（第 8 位）：
    `raw = reg[0xcc] + ((reg[0xd0] & 1) << 8)`（9-bit）。
  - 換算：`temp_x100 = (raw * 5320 - 1367648) / 100`，
    即 `temp_°C = raw * 0.532 - 136.76`
    （raw=320 → 約 33.5°C，raw=370 → 約 60.1°C）。
- 過熱保護（`fpv_sys_detect_cpu_temp_thread`）：
  CX10（prj_type 1）temp_x100 > 9999（約 100°C）就印
  `temp_protect_flag` 並跑 `/etc/sys_reboot.sh` 後 exit。
  VRX（prj_type 2）門檻是 11999（約 120°C）。
- 上游 fpvOS 的做法：kernel 驅動是 `ar9311_temp`
 （`br-external/package/ar9311-temp/src/ar9311_temp.c`，
  compatible `artosyn,protemp`，hwmon `temp1_input`），
  溫度換算寫死在驅動裡：
  `T = (code * 5320 - 1373400) / 10000`。
  注意：這個 offset（1373400）與 CX10 原廠 userspace 的
  擬合（1367648）差 5752，約 **0.58°C**——驅動讀到的溫度
  會比原廠低約 0.6°C。這個 offset 在驅動程式裡，不在 DTS；
  要嘛接受，要嘛以後給驅動加 per-board offset。
  DTS 的 `vin-fit` 是**電源（in0）**的換算，不是溫度的；
  VRX 的三段 vin-fit 是 board-485 專用，不能抄，
  而 CX10 原廠根本沒有電池擬合表，所以目前填不出來。
- DTS 決定（2026-12-11，對照上游後修正）：`&soc_temp`
  不帶 supply channel（P1 眼鏡的做法；有 supply channel
  又同時開 `&adc` 的話，temp 驅動會在 ADC 驅動背後取樣，
  兩邊的暫存器視窗在 0xa108000 重疊），`&adc` 照開，
  等以後電池的 divider／fit 量出來再接
  （P1 的 divider 是 5100／105100，board-specific，不可抄）。
  電池目前沒有 kernel 消費者，是待辦（見上）。

## 頭追（MPU6509）

- **實際在用的**：MPU6509，kernel 驅動
  `inv-mpu6509.ko` + `inv-mpu6509-spi.ko`，`run.sh` 會 insmod，
  驅動原始碼路徑帶 `cx401`，確認是 CX10 專用 build。
- 接線（原廠 DTB，`spi@08140000` = 上游 `spi1`，reg 0x1102000）：
  - SPI1，`spi-max-frequency` 1 MHz，`spi-cpha` + `spi-cpol`
    （mode 3）。
  - CS：`cs-gpios = <bank C pin 20>` = **GPIO65**。
  - IRQ：`interrupt-parent = bank C`，`interrupts = <25 4>`
    = **GPIO70**。
  - 上游 fpvOS 目前沒有任何 board 用 mpu6509，需要新增。
- **GPIO65 衝突**：`run.sh` 同時把 GPIO65 標為 `ADV7280_INT`
  （AV-in 晶片 ADV7280 的中斷，`libsns_adv7280.so` 也是
  cx401 build，確實存在）。DTB + 驅動說 GPIO65 是 MPU CS，
  run.sh 說它是 ADV7280 INT，兩者不能同時成立。
  目前以 DTB + 驅動為準（kernel 實際用它當 CS），
  但實機要驗證（看 MPU 能否 probe、量 CS 線）。
- **沒在用的**：ar_ldy_gnd 裡的 ICM40609 / QMC6308
  userspace gyro 程式碼（`thread_read_gyro`、
  `icm40609_init`、`icmgyro_init`）在這個 build 是死碼：
  沒有 caller、沒有位址引用，也找不到 `/dev/spidev*` 字串
  與 `/factory/headtracker` 設定檔。頭追資料是走
  `Fxn_headtrack_data_send`，從內部 event FIFO 讀出後經
  `fpv_bb_set_uart_bypass_data` 送給飛控端。
