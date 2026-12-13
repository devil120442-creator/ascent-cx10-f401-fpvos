# lou-base r18 校準版（2026-12-13）HUD RX SUPPLY 分壓比校準

> 校準版，非正式版。目的：量出 CX10 供電分壓比，做正式 r18
> 讓 HUD RX SUPPLY 顯示真實供電電壓。目前版仍為 r16 行為，
> r18 校準版只多啟用 vin，其餘完全相同。

## 改動（僅 DTB 兩屬性）
基底 r16 .fwu，kernel/rootfs byte-identical，DTB
`/soc/temperature@a108000`（artosyn,protemp、status okay）新增：

- `artosyn,vin-channel = <1>`（電池 ADC ch1，原廠
  `ar_hal_adc_get_millivolt(1)`）
- `artosyn,vin-ratio-permille = <1000>`（校準版 ratio=1.0）

lou kernel `ar9311_temp.ko` 支援 vin-channel / vin-ratio-permille /
vin-fit，kestrel 讀 hwmon `ar9311_temp` 的 `in0_input` 顯示
RX SUPPLY。CX10 分壓比未知、原廠無擬合表，不可抄 VRX/P1 值，
必須實機量測。校準版 in0_input / HUD 顯示的是 ADC pin mV，
讀值比供電低很多，屬正常。

DTB 以 fdtput 加兩屬性（比照 r3 aliases 做法，不動其餘內容），
dtc 反編譯 diff 驗證僅新增兩行 vin 屬性。

## 校準流程
1. 刷 r18 校準版：`cx10-install-lou-base.exe`（標題註明校準版，
   內嵌 r18-calib .fwu）。重開機等背光亮後 10-20 秒再判斷畫面；
   HUD 應出現 RX SUPPLY，讀值偏低（pin 電壓）為正常，其餘功能
   與 r16 相同。
2. 眼鏡保持供電、USB 連接 PC，供電來源/電壓不要變動。
3. 電表量測眼鏡供電輸入端實際電壓，記下讀值 V。
4. 跑 `cx10-vin-calib.exe`：SSH 讀 in0_input 10 次取平均
   （截斷自動重讀），輸入電表讀值 V，工具計算
   `vin-ratio-permille = 供電mV / pin平均mV * 1000`（四捨五入），
   顯示結果並在 exe 旁存 `cx10-vin-calib-*.log`。唯讀，不寫裝置。
   量測與取樣期間勿變動供電，兩者須對應同一供電狀態。
5. 回報工具輸出的 `[回報]` 一行（pin平均、供電 V、ratio）
   與 log 檔。
6. 依 ratio 做正式 r18：`python3 make-lou-base-r18.py <ratio>`
   產出 `fpvos-cx10-lou-base-r18.fwu`，install exe 換正式版重交付；
   刷後 HUD RX SUPPLY 應與電表讀值一致（建議換另一供電電壓
   再對一次電表，確認線性）。

注意：單點校準假設分壓線性且過零點（無 vin-fit 擬合表）；
若正式版在不同電壓下與電表偏差明顯，再考慮兩點量測加 vin-fit。

## 交付
- `analysis/lou-base/fpvos-cx10-lou-base-r18-calib.fwu`
  21,427,067 bytes
  SHA-256 `791679184ea38200de00958badadb8180016997b9241df83a0b158da94a1dfc3`
  - kernel.img 與 r16 相同 `769bbcd0…e44325`
  - goggles-l.dtb 12,948 bytes `f7e1110c…a2fcea20`（r16 12,869）
  - rootfs.cpio.uboot 與 r16 相同 `de4bacfc…88b68eb`
- `upstream-integration/cx10-install-lou-base.exe`
  SHA-256 `0d036fc913a0f0ec3d33f222f44688a1b418904dd93a7277022147b2d7187cbd`
- `upstream-integration/cx10-install-lou-base-en.exe`（English version）
  SHA-256 `ff1264b585ef58218a0fba653e16db0ffa6e31f35b6a9fb751305c820cea85a7`
- `upstream-integration/cx10-vin-calib.exe`
  SHA-256 `53a59caeafb813f66a0f72863f1910c09cfe90f7555a10f22da4d2446248056f`
- `upstream-integration/cx10-vin-calib-en.exe`（English version）
  SHA-256 `6724f67cf721e71f866a03b7cf72dd30ffc341ab266ae193f0a81e1a88d06bb2`
- 打包腳本 `analysis/lou-base/make-lou-base-r18.py`
  （無參數=校準版 ratio 1000；帶 ratio 參數=正式 r18）
- 校準工具源碼 `upstream-integration/cx10-vin-calib-pc-src/`
  （main_zh.go / main_en.go / main_test.go / build.sh）
- go vet 中/英、go test 中/英 PASS（install 與 calib 皆然）

## 驗證（待實機）
刷校準版 → HUD RX SUPPLY 出現且讀值偏低、其餘同 r16 →
電表量供電 → 跑 calib 工具得 ratio → 回報 ratio + log →
做正式 r18 後 HUD 與電表一致。

## r18b 修復（2026-12-13 02:41 黑畫面）

- 判讀：DTB 未損壞——aliases i2c1/i2c4、i2c@1208000 status okay 皆在，與 r16 diff 只有兩行 vin。S45 的 `/dev/i2c-4 not present` 警告在正常 r15/r17 log 也有（deferred probe 時序），靠 S62 panel-fix 後續補 bias。r18 校準版該回復未完成導致黑畫面。
- 修法：S62 強化（等 i2c 節點上限 60s→120s、記錄 adapter 清單、bias 晚設或 ADC unavailable 都重啟 kestrel），kernel/DTB 與 r18 校準版 byte-identical（vin ch1 ratio1000 保留）。
- 打包腳本 `analysis/lou-base/make-lou-base-r18b.py`；fwu SHA-256 `502ba4c4…961a4d`；install exe SHA-256 `082d4657…3799c`（英文版 `4b6027f8…5909`），go vet 中/英、go test PASS。
- 裝置 SSH 仍可連（192.168.3.1），直接雙擊新 exe 刷修復版；開機等背光後 10–20 秒、panel-fix 最多再等約 1 分鐘判讀。

## r18b 仍黑畫面（2026-12-13 10:55）→ 回 r16 + 方案 B

- install 成功（fwu `502ba4c4…961a4d` 與交付一致），boot log 無
  `cx10-panel-fix` 行。注意：所有正常版（r15/r17）log 也無
  panel-fix 行——S62 背景執行、UART 錄製在 console prompt/60s
  截斷前未及輸出，不能以此判 S62 未執行。
- S45 `/dev/i2c-4 not present` 警告正常版亦有（deferred probe），
  非 r18 獨有。DTB diff vs r16 僅 vin 兩屬性（aliases/i2c4 okay
  皆在）；kernel/rootfs 除 S62 外與 r16 相同。兩次黑畫面
  （r18、r18b）共同變因只剩 DTB vin 屬性啟用
  `ar9311_temp` vin 路徑。
- 反組譯 `ar9311_temp.ko`：probe vin 分支寫 ADC 暫存器
  （window `0xa108000`：`+0x200=0`、`+0x2c` 清 bit3、
  `+0x18=1`、`+0x00` set bit7），`ar9311_adc_code`：
  `+0x24`=通道、`+0x18` 0/1 啟停、`+0x210 & 0x3ff` 資料
  （10-bit，64 取樣去頭尾平均）。vin 啟用是否干擾 i2c4 probe
  或 kestrel HUD 路徑，未證實，需黑畫面狀態 diag log。
- 處置：install exe 換回內嵌 r16 .fwu
  （`72883b12…cf9a7`）回復畫面；DTB vin 方案取消。
- 診斷工具 `cx10-vin-diag.exe`（中/英，唯讀 SSH）：黑畫面狀態
  先跑，收集 i2c 節點、bias 0x3e、panel ADC、hwmon、DT vin、
  kestrel panel log、dmesg、ADC 暫存器 devmem 唯讀值。
- 方案 B（userspace 讀 ADC，不改 DTB）：devmem 已在 rootfs；
  以同一暫存器序列讀 ch1 raw code，校準分壓後由 kestrel
  runtime 或 daemon 顯示 RX SUPPLY。注意與 kernel temp 讀取
  共用 ADC 無鎖，偶發讀值干擾需評估；且 ADC 序列本身是否
  造成黑畫面，須在 r16 畫面正常時先小步驗證再整合。
- 補充：`ar9311_temp.c` 原始碼在
  `.fpvos-build/br-external/package/ar9311-temp/src/`，與 .ko
  反組譯一致（ADC_RESET 0x200、ADC_SAMPLE 0x18、ADC_CHAN 0x24、
  ADC_CALIB 0x2c bit3 reference、ADC_DATA 0x210；pin mV =
  887 + (code-ref)*1.98，ref 為 probe 時 reference code）。
  kestrel `ascent_main.cpp` 以 hwmon `in0_input` 是否存在決定
  RX SUPPLY。方案 B 優先改 kestrel runtime：in0 不存在時
  userspace `/dev/mem` 同序列讀 ch1（含 reference 校準），
  ratio 由設定檔提供，不改 DTB、不需 daemon/bind-mount。
