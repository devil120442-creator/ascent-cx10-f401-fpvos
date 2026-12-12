# CX10 實機驗證清單 — 三個只能量測的衝突

寫於 2026-12-11。靜態分析已到極限（2026-12-10，56 項主機端檢查全通過），
以下三項在檔案裡沒有答案，只能在**原廠系統正常開機的狀態下**量測。
全部步驟都是唯讀：不寫 NAND、不改 GPIO 方向或值、不刷機。
量完把結果填進底下的表格回報，就能解開 DTS / bridge 驅動 / updater
的最後三個未知數。

前置：眼鏡用原廠 18.21.17 正常開機，畫面正常顯示，能進 shell
（UART 或 adb，視你現有的方式）。以下提到的原廠檔案位置是已解出的
18.21.17 映像內的路徑：`usr_data0/bin/camera`、`usr/bin/chagall.bin`。

**自動探測程式**：同目錄的 `cx10-probe.sh` 把下面三項量測＋附帶抓取
（cmdline/mtd/meminfo/ps）全自動化，唯讀，跑完輸出摘要並存 log
（預設 `/tmp/cx10-probe.log`，可給參數改存 SD 卡）。把腳本放上眼鏡後
`sh cx10-probe.sh` 即可，輸出整段貼回。手動步驟保留在下面供核對，
以及腳本找不到工具時的人工路徑。

**電腦端自動化（一鍵版）**：同目錄的 `cx10-probe.exe`
（Windows x64 單檔、免安裝）雙擊後選模式（直接 Enter =
開機 log 擷取）：
- **開機 log 擷取（免登入）**：被動錄製斷電重開的完整開機
  輸出，全程不送任何字元（避免打斷 U-Boot 倒數），錄到
  login 提示且輸出安靜後自動結束，log 存 .exe 同目錄
  （`cx10-bootlog-*.log`）並挑出關鍵行摘要。原廠 root
  密碼未知時先跑這個：kernel 訊息含 DRAM、NAND 分割、
  驅動 probe 結果。
- **完整探測（需登入）**：自動找 COM port（優先 COM23、
  1,152,000 baud）、連 UART、等 shell（需登入時詢問帳密）、
  把內嵌的 `cx10-probe.sh` 經 UART 傳到眼鏡（base64 分段
  ＋大小/MD5 核對）、執行探測、即時顯示、log 存 .exe
  同目錄、印摘要後停住等 Enter。

先關閉佔用 COM port 的終端機軟體；未簽章，Windows
SmartScreen 跳警告時選「更多資訊→仍要執行」。原始碼在
`cx10-probe-pc-src/`（Go，`build.sh` 重建，模擬裝置測試
通過，含擷取模式不送字元的驗證）。

**電腦端自動化（Python 版）**：同目錄的 `cx10-probe-pc.py`
功能相同（`pip install pyserial` 後 `python cx10-probe-pc.py`，
預設 COM23、1,152,000 baud），供非 Windows 或想看原始碼時用。
兩版都內嵌探測程式，同目錄有 `cx10-probe.sh` 時優先用檔案版。

## 1. GM8827C 的 I2C bus 與位址

背景：GM8827C 初始化是 I2C 暫存器寫入（見 `board-401/gm8827c-init.md`）。
偵測方法是讀暫存器 `0x0000`，必須回 `0x4401`。HAL 用 device 名稱
`cam_ser.camhw.i2c` 開裝置，bus/位址不在任何檔案裡；open 設定第一個
word 是 1（像 `/dev/i2c-1`，未證實）。

步驟：

1. 先試 bus 1：用原廠內建工具 `usr_data0/bin/camera`，
   用法 `camera -r [i2c_index] [slave_addr_7bit] [addr] ...`，
   對候選位址逐一讀暫存器 `0x0000`。
2. 找到回 `0x4401` 的（bus，位址）組合就停下來，記下來。
   若 bus 1 全無，再試其他 bus（i2c-0 / i2c-2 / i2c-3 / i2c-4）。
3. 不要被這兩個已知的鄰居搞混：
   - i2c-1 上 0x54 是前面板按鍵 ADC（reg 0 讀 2 bytes 才是按鍵電壓），
     不是 GM8827C。
   - i2c4 上 0x3e 是 LCD 偏壓 IC（VPOS 6.0V / VNEG -6.0V），
     不是 GM8827C。

預期：恰好一組（bus，位址）讀到 `0x4401`。

## 2. GM8827C PDWN：GPIO20 還是 GPIO68

背景：兩份原廠腳本說法衝突。正常開機 `run.sh` 說 GPIOA_20
（GPIO20）是 `GM8827C_PDWN`，設 1；clean 模式腳本說 GPIOC_23
（GPIO68）是 `GM8827C_PDWN`，設 1。原廠 DTB 沒有 GM8827C 節點，
無法裁決。DTS 目前只 hog GPIO68（clean 腳本的說法）。

步驟（顯示正常亮著的時候量，唯讀）：

1. `cat /sys/class/gpio/gpio20/value` 與
   `cat /sys/class/gpio/gpio68/value`（若未 export，先
   `echo 20 > /sys/class/gpio/export` 再讀——export 只是建立
   sysfs 節點，不改方向或值）。
2. 有 `debugfs` 的話另看 `/sys/kernel/debug/gpio` 的方向與值，
   互相核對。
3. 記下：顯示亮著時，哪一隻腳是 1、哪一隻是 0（或未 export）。

判斷：顯示亮著時為 1 的那隻腳，較可能就是正在用的 PDWN；
若兩隻都是 1，記下兩者的值，連同 `run.sh` 與 clean 腳本的
執行情境一起回報，不要自行二選一。**不要**手動拉動任一腳位
來「試試看」，那會直接影響顯示。

## 3. GPIO65：MPU6509 CS 還是 ADV7280_INT

背景：DTB + 驅動說 GPIO65 是 MPU6509 的 SPI CS
（SPI1、1 MHz、mode 3、CS GPIO65、IRQ GPIO70、驅動是 cx401 build）；
`run.sh` 同時把 GPIO65 標為 `ADV7280_INT`（AV-in 晶片 ADV7280
的中斷，`libsns_adv7280.so` 也是 cx401 build，確實存在）。
兩者不能同時成立。

步驟（唯讀）：

1. `dmesg | grep -i -E "mpu|invensense|6509|adv7280"`，
   看哪一個驅動實際 probe 成功、哪一個報錯或不存在。
2. `ls /sys/bus/spi/devices/`、`cat /proc/interrupts | grep -i -E "mpu|adv7280|65"`，
   看 SPI 裝置與中斷的實際掛載情形。
3. 功能面：頭追在原廠 UI 裡是否正常（轉動眼鏡畫面是否跟隨），
   以及 AV-in 是否有作用；兩個現象各記一句。

判斷：MPU 驅動成功綁定 + 頭追正常 → GPIO65 是 MPU CS；
ADV7280 中斷有掛載且 MPU probe 失敗 → 反之。
若兩邊都有跡象，照實記下 dmesg 原文回報。

## 附：已解出、不需再量的對照值（量測時順便核對即可）

| 項目 | 已解出的值 |
|---|---|
| 按鍵 | I2C-1、0x54，reg 0 讀 2 bytes，`mV = ((raw>>4)&0xff)×12.9`；right 1200、left 1000、up 800、down 1600、ok 1400、match 1800、rec 400、esc 600 mV（±89 mV） |
| 電池 | SoC ADC ch 1，直接讀 mV，無擬合表 |
| CPU 溫度 | `/dev/mem` protemp `0xA108000`，`temp = raw×0.532 − 136.76`；約 100°C 關機重開 |
| Radio reset / 3V3 / SD / USB | GPIO3、GPIO12、GPIO14/36、GPIO9/10（三份腳本一致） |
| LCD 上電 | VCC → VS → RST → STBYB；i2c4 0x3e 偏壓 IC；PWM5 20000/19000 |
| GM8827C 偵測值 | reg `0x0000` = `0x4401`；15 筆暫存器表見 `board-401/gm8827c-init.json` |

## 回報表格（填好貼回來即可）

```
GM8827C I2C：bus = __ ，位址 = 0x__ （讀 reg 0x0000 = 0x4401）
  掃過的 bus / 位址（若 bus 1 無）：________________
PDWN：顯示亮時 gpio20 = __ ，gpio68 = __ ；debugfs 備註：________
GPIO65：dmesg（mpu）：________________
        dmesg（adv7280）：________________
        /proc/interrupts：________________
        頭追功能：正常 / 異常；AV-in：有作用 / 無作用
```

## 開機 log 已確認事項（2026-12-11 擷取，`analysis/cx10-bootlog-20261211-212719.log`）

免登入擷取的原廠 18.21.17 開機輸出，確認/新增：

- **DRAM 512 MiB**（U-Boot，DDR 3200）；userspace sysinfo
  total 240,287,744 bytes，與 256 MiB Linux 視窗一致（D5 結案）。
- **kernel/dtb 位置與大小和我們假設完全一致**：U-Boot
  `mtd read spi-nand0 ... 0xb40000 0x600000`（kernel）、
  `0x1140000 0x60000`（dtb）；kernel 載入 0x200a0000、
  DTB 0x22080000（原廠 DTB 實際 0x76dd = 30,429 bytes）。
- **i2c4 上有兩個裝置**：`run.sh` 的 `i2cdetect -y -r 4`
  輸出 `0x39` 與 `0x3e`。0x3e 是 LCD bias（已知）；
  **0x39 未知，是 GM8827C 的首要候選**（D1 新線索）。
  驗證法：邏輯分析儀掛 i2c4 SDA/SCL，抓開機時
  libmpp_service 的橋接初始化——15 筆暫存器表寫入
  （`board-401/gm8827c-init.json`）若送往 0x39，即確定。
- **GPIO65 已被 kernel 占用**：`run.sh` line 152 寫
  gpio65/direction 失敗（busy），與 DTB MPU6509 CS 一致
  （D3 已擱置，僅作旁證）。同樣被占用的還有 gpio35
  （WL_REG_ON）、gpio36（SDIO1_IOVCC_SW）。
- GPIO20（run.sh 的 PDWN）在正常開機無錯誤訊息，表示
  export/寫入成功、未被 kernel 占用；但這不證明它接在
  PDWN 上，D2 仍需量測。
- board_type=401、board_ver=16、rf_board=16、hw_ver=0x20；
  `bb_power_offset=-2,0`（factory 功率偏移存在）；
  ar8030 SDIO 載入成功；溫度印出 313360，與 protemp 公式
  （raw≈316 → 31.3°C）一致。
- kernel loglevel 很低（無 Linux version/Memory/MTD 列表），
  MTD 分割表不在開機 log 裡；UBI 掛載：factory=nand:8、
  usrdata=ubi7_0、fpvdata=ubi8_0。SD 卡槽是 mmcblk2
  （本次未插卡，掛載失敗）。

## 安全提醒

- 只做上面寫的讀取。不要寫 NAND、不要改 GPIO 方向或值、
  不要在量測時插拔排線或重刷任何東西。
- 若 `camera` 工具在某個 bus/位址上沒有回應（NACK），那是正常
  的「此位址無裝置」，記下來繼續試下一個，不要重複送寫入。
