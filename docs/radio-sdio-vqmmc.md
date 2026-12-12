# Radio SDIO 失敗：mmc0 缺 vqmmc（GPIO35）— 證據與 r15 修正草案

日期：2026-12-12（r14 安裝進行中，主機端先行分析；未改 r14 產物與原始碼）

## 現象

r13 實機開機（`cx10-bootlog-20261212-130648.log`）：

```
Radio: no /dev/arlink0: resetting the chip and loading it again
mmc0: error -84 whilst initialising SDIO card
mmc0: error -110 whilst initialising SDIO card
mmc0: error -84 whilst initialising SDIO card
mmc0: error -84 whilst initialising SDIO card
Radio: SDIO firmware startup failed after a chip reset
```

-84 = EILSEQ（CRC/訊號完整性）、-110 = ETIMEDOUT。chip reset 後仍失敗，
指向 SDIO 電氣層（IO 電壓軌）而非韌體載入或 radio.json。

## 根因候選：DTS 的 mmc0 沒有 vqmmc-supply，GPIO35 無人驅動

現行 `board-401/dts/ascent-f401.dts` 的 mmc0 只有
`vmmc-supply = <&radio_power>`（GPIO12）與 `mmc-pwrseq`（reset GPIO3），
**沒有 vqmmc-supply**，全檔也沒有任何節點驅動 GPIO35。

原廠 DTB（`analysis/stock-cx10.dts`）則有：

- `regulator-vqmmc-sdmmc0`：regulator-gpio，`gpios = <0xE 0xC 0>`，
  states = 3.3V→1、1.8V→0，`gpios-states = <1>`；
- `mmc0@01b00000`：`vqmmc-supply` 指向它。

腳位換算：phandle 0xE = gpio-controller@1（`arto,nr-gpios = 0x17` 的
controller@0 佔 global 0–22），所以 controller@1 pin 12 = global
**GPIO35**（GPIOB_12）。換算方法由 mmc1 驗證：`regulator-vqmmc-sdmmc1`
的 pin 13 = global 36，正是 run.sh 標的 SDIO1_IOVCC_SW GPIO36，
與我們 DTS 的 sd_vqmmc GPIO36 一致。

上游 VRX（實機可用的 ascent-gnd485.dts）與 carabidulebabat fork 的
mmc0 都有 `vqmmc-supply` 指向 GPIO35 的 regulator-gpio（3.3V、state 1、
always-on）。我們是三者中唯一缺這段的。

## 與先前結論的衝突（需更正）

`goggles-l-fork-comparison.md` 先前寫「GPIO35 是 WL_REG_ON（WiFi），
fork 當 radio vqmmc 是誤植」。新證據顯示兩個標籤並存：

- run.sh 標 GPIO35 為 GPIOB_12 WL_REG_ON，序列是 0 →（sleep）→ 1，
  最終狀態 1；
- 原廠 DTB 同一腳位是 mmc0 vqmmc 切換（3.3V 時為 1）；
- 原廠 boot log 中 gpio35 被 kernel claim（run.sh export 失敗），
  與 regulator-gpio 已 claim 該腳一致——run.sh 那段實際上沒生效，
  腳位由 regulator 框架依 mmc 電壓需求驅動。

所以 fork 的 GPIO35 vqmmc 不是抄錯；是我們漏了。GPIO41 radio-power
則仍無 CX10 證據（原廠 DTB/腳本都沒出現），維持不加。

## r15 修正草案（r14 結果確認後再套用、重編、重出 install exe）

DTS 加節點並接上 mmc0（與 VRX/fork 同形狀，證據來自原廠 DTB）：

```dts
radio_vqmmc: regulator-radio-vqmmc {
	compatible = "regulator-gpio";
	regulator-name = "radio-vqmmc";
	regulator-min-microvolt = <3300000>;
	regulator-max-microvolt = <3300000>;
	regulator-always-on;
	gpios = <&gpio 35 GPIO_ACTIVE_HIGH>;
	gpios-states = <1>;
	states = <3300000 1>;
};
```

`&mmc0` 加 `vqmmc-supply = <&radio_vqmmc>;`。
注意 mmc0 已有 `no-1-8-v`，所以只需 3.3V 單一 state。

同步更新：

- `board-401/tests/test_board401.py` 加檢查：radio vqmmc GPIO35 +
  mmc0 vqmmc-supply 存在；
- `board-401/radio.md` 補 vqmmc 證據鏈；
- `goggles-l-fork-comparison.md` 更正 GPIO35 那行結論。

## 驗證方式

1. 主機：已驗證（2026-12-12）——把草案套到 DTS 副本後全檔
   cpp+dtc 編譯通過，DTB 11,726 bytes，反編譯確認
   regulator-radio-vqmmc 的 gpios pin = 0x23（35）；唯一警告是
   既有的 dsi/syscon duplicate unit-address，與本修正無關。
   正式套用後仍需 host tests 全過、.fwu 重編與尺寸/hash 檢查
   （同 r14 流程）。
2. 實機：刷 r15 後看 boot log——預期不再出現 mmc0 -84/-110，
   `/dev/arlink0` 出現、radio 韌體載入成功；再驗 association/video。
3. 若仍失敗：下一嫌疑依序為 GPIO41 類主電源（需量測）、pwrseq
   reset 時序、mmc0 clock（stock clock-freq-min-max 上限 50 MHz，
   我們 max-frequency 已是 50 MHz）。

## 未驗證

- GPIO35 在 CX10 板上是否真的接 SDIO IO 電壓切換（DTB 與 VRX/fork
  一致、run.sh 最終狀態相容，但未量測）。刷 r15 前若想先唯讀確認：
  在現行 r13/r14 系統 SSH 讀 GPIO35 現值（預期 0 或未 export），
  與原廠 boot log 的 kernel-claimed 狀態對照。
