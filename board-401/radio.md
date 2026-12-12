# CX10 / F401 無線電對應

來源：`radio-comparison.json`（18.21.10 VRX vs 眼鏡），
原廠 18.21.17 `usr_data`（已解出，見
`../analysis/stock-usrdata/fpv/boot_ar8030/`），
以及上游 `br-external/board/ascent-vrx/radio.md`。
狀態：pin-mux、reset／電源腳位、`radio.json` 已完成；
Open8030 profile 尚未建立。

## 結論先講

- 不能直接沿用 VRX 的 Open8030 `ascent-vrx.c` profile。
  上游 VRX 筆記寫過：只抽 10 個 pin、漏掉 bank C/D，
  實測接收 SNR 掉了約 6 dB；補齊 29 個 pin 才恢復。
  CX10 的 pin 表和 VRX 有 10 處不同，抄 VRX 的 profile 一定錯。
- 也不能直接沿用 VRX 的 `radio.json`。`bb_config_gnd.json`
  在兩邊的 SHA-256 不同，40 多條設定路徑不同，
  包含全部 closeloop 功率表（9–36 dBm）與 sync 設定。
- SDIO 傳輸層可以沿用：`artosyn_sdio.ko`、`boot_ar8030_sdio.sh`、
  `sdio_cfg.sh` 在兩邊 byte-identical。

## 檔案差異（18.21.10）

| 檔案 | VRX（Ascent_G_Gnd） | 眼鏡（Ascent_L_Gnd） |
|---|---|---|
| `/fpv/boot_ar8030/bb_demo_gnd_3v3.img` | 431,104 bytes，`dc582479…` | 428,544 bytes，`91f4dbd0…` |
| `/fpv/boot_ar8030/bb_config_gnd.json` | 10,341 bytes，`5cf0cd31…` | 10,040 bytes，`c3c9ebf7…` |
| `/fpv/boot_ar8030/artosyn_sdio.ko` | 546,712 bytes，`9e952956…` | 相同 |
| `/fpv/boot_ar8030/boot_ar8030_sdio.sh` | 182 bytes，`e9da0b02…` | 相同 |
| `/fpv/boot_ar8030/sdio_cfg.sh` | 248 bytes，`1704b4f9…` | 相同 |
| `/fpv/boot_ar8030/loop_boot_ar8030_sdio.sh` | 2,876 bytes，`8316a3d4…` | 840 bytes，`c13d65de…` |
| `/fpv/gui_run.sh`、`/run.sh` | 各自不同 | 各自不同 |

18.21.17 與 18.21.10 眼鏡版的比對結果（原廠 18.21.17 映像已解出）：

| 檔案 | 18.21.10 眼鏡 | 18.21.17 眼鏡 | 結論 |
|---|---|---|---|
| `bb_config_gnd.json` | 10,040 bytes，`c3c9ebf7…` | 10,040 bytes，`c3c9ebf7…` | **完全相同** |
| `bb_demo_gnd_3v3.img` | 428,544 bytes，`91f4dbd0…` | 429,056 bytes，`fc8449cc…` | 不同，18.21.17 換了 baseband blob |
| `artosyn_sdio.ko` | 546,712 bytes，`9e952956…` | 相同 | 相同 |
| `boot_ar8030_sdio.sh` | 182 bytes | 相同 | 相同 |
| `loop_boot_ar8030_sdio.sh` | 840 bytes，`c13d65de…` | 相同 | 相同 |
| `sdio_cfg.sh` | 248 bytes | 相同 | 相同 |
| `gui_run.sh` | 775 bytes，`66dde600…` | 相同 | 相同 |
| `run.sh` | 8,653 bytes，`a2a71d85…` | 8,926 bytes，`a4b9baec…` | 不同（開機腳本改版） |

`bb_config` 在 18.21.17 完全沒變，所以正式 `radio.json`
就是用 18.21.17 的檔案衍生的（見下），不是拿 18.21.10 的數值頂替。
但 `bb_demo` 換了 blob：Open8030 profile 要配 18.21.17 的
`bb_demo_gnd_3v3.img`（429,056 bytes），不是 18.21.10 的。

## Pin-mux（29 筆，機器可讀版見 `radio-pinmux.json`）

不同的 10 筆：

| Pin | VRX | 眼鏡 |
|-----|-----|------|
| A1 | 154 | 25 |
| A2 | 153 | 26 |
| C0 | 34 | 75 |
| C3 | 37 | 158 |
| C4 | 38 | 157 |
| D11 | 51 | 156 |
| D12 | 52 | 155 |
| A0 | 156 | 缺失 |
| A3 | 155 | 缺失 |
| B2 | 13 | 缺失 |

相同的 19 筆：A4=28，B0=9，B1=12，B3=152，B4=151，C1=70，C2=74，
C5=71，D0=92，D1=94，D2=95，D3=93，D4=127，D5=128，D6=129，D7=130，
D8=131，D9=132，D10=50。

上游 VRX 的教訓：profile 必須包含全部 29 筆，缺 bank C/D
（射頻前端控制與 I/O domain 自動選擇）會掉接收靈敏度。
F401 的 profile（`ascent-f401.c`，見下）也要 29 筆全列。

## `bb_config_gnd.json` 不同的設定路徑

共 40 多條，重點如下（完整清單見 `radio-comparison.json`
的 `config_changed_paths`）：

- `/baseband/basic/power/*`：`pwr_range`、`pwr_init`、
  `auto_init` / `manu_init` / `auto_reset` / `manu_reset`、
  `pwr_auto`、`link_auto` 全部不同。
- `/baseband/power_calibration/default/closeloop/*`：
  9 dBm 到 36 dBm 每一檔都不同。
- `/baseband/basic/channel/auto_band/*`：`gain_thred`、
  `scan_count`、`scan_inr`、`round_inr`、`up`、`down`、
  `2g_to_5g`、`5g_to_2g` 不同。
- `/baseband/basic/dev/mcs/slot/init` 不同。
- `/baseband/basic/para/br/tx/tx_mode` 不同。
- `/sync_config/enable` 不同。
- `/uart1_config/*`：`baudrate`、`parity`、`stop_bit`、
  `bb_port_cfg` 不同；`/uart2_config/at_mode` 不同。

## 正式 `radio.json`（已產生）

沿用上游 VRX 的作法（`radio.md`）：以原廠 `bb_config_gnd.json`
為準，JSON 數值原樣保留、只做空白正規化，不手動調校。

`radio.json` 已用 `tools/derive_radio_json.py` 從原廠 18.21.17
的 `bb_config_gnd.json` 產生（11,119 bytes）。腳本校驗通過：
檔案 SHA-256 相符、與 VRX `radio.json` 的差異路徑共 52 條，
與 `radio-comparison.json` 記錄的清單完全一致。
重新產生即可驗證：`python3 tools/derive_radio_json.py
--stock-bb-config ../analysis/stock-usrdata/fpv/boot_ar8030/bb_config_gnd.json
--out radio.json`（測試裡有自動比對）。

## Radio reset 與電源腳位（已確認）

三份原廠腳本說法一致，不是從 VRX 抄來的：

- `sdio_cfg.sh`：GPIOA_12 `SIO_3V31V8_EN` = 1（radio 3V3 致能），
  然後 GPIO3 拉 0 再拉 1（reset）。
- `loop_boot_ar8030_sdio.sh`：載入失敗重試時同樣拉 GPIO3 0 → 1。
- `run.sh`：GPIOA_3 `ar8032_rst` 設為 output、值 1。
- DTS 已加入 `radio_pwrseq`（reset GPIO3）與
  `radio-3v3` regulator（GPIO12），mmc0 也接上 `mmc-pwrseq`。
- SD 卡電源同樣確認：GPIO14（SD1_WP_SDIO1_PWREN）與
  GPIO36（SDIO1_IOVCC_SW），DTS 的 mmc1 已接上。

## Radio SDIO vqmmc：GPIO35（r19 補上，先前漏了）

r13 實機 mmc0 SDIO 初始化失敗（`mmc0: error -84/-110 whilst
initialising SDIO card`、無 `/dev/arlink0`、chip reset 後仍失敗），
指向 SDIO 電氣層。根因：我們的 DTS mmc0 只有 `vmmc-supply`
（GPIO12）與 `mmc-pwrseq`（reset GPIO3），**沒有 `vqmmc-supply`**，
GPIO35 無人驅動。證據鏈（詳見
`../upstream-integration/radio-sdio-vqmmc.md`）：

- 原廠 DTB（`analysis/stock-cx10.dts`）有
  `regulator-vqmmc-sdmmc0`：regulator-gpio，
  `gpios = <0xE 0xC 0>`、states 3.3V→1 / 1.8V→0、
  `gpios-states = <1>`；原廠 `mmc0@01b00000` 的
  `vqmmc-supply` 指向它。腳位換算：phandle 0xE =
  gpio-controller@1（controller@0 佔 global 0–22），
  pin 12 = global **GPIO35**（GPIOB_12）。換算由 mmc1 驗證：
  `regulator-vqmmc-sdmmc1` pin 13 = global 36，正是 run.sh 的
  SDIO1_IOVCC_SW GPIO36，與我們 DTS 的 sd_vqmmc 一致。
- 上游 VRX（實機可用的 ascent-gnd485.dts）與 carabidulebabat
  fork 的 mmc0 都有 `vqmmc-supply` 指向 GPIO35 的
  regulator-gpio（3.3V、state 1、always-on）。三者中只有我們缺。
- run.sh 的 WL_REG_ON 標籤與 vqmmc 並存、不矛盾：run.sh 標
  GPIO35 為 GPIOB_12 WL_REG_ON，序列 0 →（sleep）→ 1，
  最終狀態 1；原廠 boot log 中 gpio35 被 kernel claim
  （run.sh export 失敗），與 regulator-gpio 已 claim 該腳一致
  ——run.sh 那段實際上沒生效，腳位由 regulator 框架依 mmc
  電壓需求驅動，最終值 1 正對應 3.3V state 1。先前
  「GPIO35 是 WiFi、fork 誤植」的結論已更正（見
  `../upstream-integration/goggles-l-fork-comparison.md`）。

r19 修正：DTS 加 `radio_vqmmc` regulator-gpio 節點
（GPIO35、3.3V、always-on、`gpios-states = <1>`、
`states = <3300000 1>`），`&mmc0` 加
`vqmmc-supply = <&radio_vqmmc>;`。mmc0 已有 `no-1-8-v`，
所以只需 3.3V 單一 state。判讀基準：實機 boot log 不再出現
mmc0 -84/-110、`/dev/arlink0` 出現、radio 韌體載入成功；
若仍失敗，下一嫌疑依序為 GPIO41 類主電源（需量測）、
pwrseq reset 時序、mmc0 clock。GPIO35 是否真的接 SDIO IO
電壓切換未量測，證據為原廠 DTB + VRX/fork 一致 + run.sh
最終狀態相容。

## Open8030 profile

- 上游 VRX：`profiles/ascent-vrx.c`，SDIO 傳輸，29 筆 pin 全列，
  由 `br-external/package/open8030` 釘選的 Open8030 來源提供，
  defconfig 用 `BR2_PACKAGE_OPEN8030_PROFILE="ascent-vrx.c"` 選用。
- F401 需要新的 `profiles/ascent-f401.c`，同樣 SDIO、同樣 29 筆，
  pin 值用上表眼鏡欄。這個檔案要加在 Open8030 專案裡，
  不屬於 fpvOS 倉庫，骨架裡只留 pin 表與 defconfig 的指向。
- 射頻校準值由 Open8030 從 radio 的 factory flash 讀取，
  不是寫進 JSON 的；初始化成功不等於校準正確，
  要看開機診斷確認校準來源與 offset。

## 尚未對應（不要猜）

- Radio 電源：GPIO12 已確認（3V3 致能）。VRX 還有一顆
  GPIO41 的 radio-power regulator，CX10 的腳本裡沒出現，
  不要抄。
- `bb_demo` blob：18.21.17 換了新版（429,056 bytes）。
  Open8030 profile 要用哪一版 blob、以及它與 `bb_config`
  的搭配關係，要看 Open8030 的 profile 怎麼引用 baseband 映像。
- 實機射頻驗證：同頻道、同頻寬、同 frame mode、同空口功率、
  同天線擺放，與原廠比接收靈敏度與丟包率。
  初始化成功、能收到畫面，都不等於射頻性能等同原廠。
