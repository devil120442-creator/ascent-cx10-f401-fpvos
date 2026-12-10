# fpvOS bring-up for CADDX Ascent Goggles CX10

**狀態 / Status**　RAM 預檢映像已建置並通過電腦端校驗。眼鏡端 RAM 啟動、NAND 辨識和正式安裝仍待驗證。The RAM preflight image has passed host-side checks. Hardware RAM boot, NAND detection, and installation remain unverified.

目標裝置是 **CADDX Ascent Goggles CX10，F401 V2.0 主板**。實測使用原廠 `Ascent_L_Gnd_18_21_17`。開機紀錄中的平台識別為 `artosyn,proxima-9311`。 [fpvOS issue #22](https://github.com/gehee/fpvOS/issues/22)

## 中文

| 項目 | 已確認的結果 |
| --- | --- |
| UART | 以 1.8 V FTDI、1,152,000 baud、8N1 擷取 `U-Boot 2020.10` 和 Linux 開機訊息。COM23 可中斷自動開機停在 `=>`。執行 `version` 仍提示輸入密碼。 |
| 原廠 USB | `clean` 模式以 `1D6E:0101` 枚舉，在測試電腦上對應 COM24。尚未觀察到 U-Boot 的 `1D6B:0100` 下載介面。 |
| 原廠更新實測 | 原廠服務確認收齊 5,838,934 位元組、90 個區塊。`FILE_END` 回覆 `OK` 後，更新進度停在 0%，狀態碼為 `-3`（找不到更新檔）。原廠更新程式搜尋 `.img` 候選檔。未成功安裝自訂韌體。 |
| F401 RAM 預檢 | 使用 fpvOS Ascent VRX 發行版核心、F401 專用裝置樹和唯讀檢查程式。RAM 啟動後會核對 NAND 分割區、幾何與兩份 GPT，並辨識原廠槽位。已通過電腦端映像完整性、格式和 GPT 測試資料驗證。QSPI 晶片選擇及實機 NAND 探測仍待驗證。 |

目前需要經驗證可用的 CX10 RAM 啟動入口。正式安裝另需完成 F401 更新後端、顯示和無線整合，以及實機回復測試。原廠 `.img` 已核對檔案雜湊，可依 CADDX 文件使用。 [CADDX 接收端更新說明](https://wiki.caddxfpv.com/en/Ascent-HD-Series/Receiver-Unit/manual/How-upgrade)

## English

The target is the **CADDX Ascent Goggles CX10 with the F401 V2.0 mainboard**. Bench tests used stock `Ascent_L_Gnd_18_21_17`. The boot log identifies the software platform as `artosyn,proxima-9311`.

- **UART** worked through a 1.8 V FTDI adapter at 1,152,000 baud, 8N1. The bench PC used COM23. Autoboot can be interrupted, and `version` at the `=>` prompt still triggers the U-Boot password prompt.
- **Stock USB** `clean` mode enumerated as `1D6E:0101` on COM24. The stock service acknowledged all 5,838,934 bytes in 90 chunks. `FILE_END` was acknowledged, then update status stayed at 0% and returned `-3` (update file not found). The stock updater searches for `.img` files. No custom firmware was installed.
- **The RAM preflight image** combines the fpvOS Ascent VRX kernel with an F401-specific device tree and a read-only NAND/GPT checker. Integrity, image format, and GPT fixture tests passed on the host. The expected U-Boot download interface `1D6B:0100` has yet to enumerate on the CX10. QSPI flash selection and hardware boot remain unverified.

A deployable build still needs a working CX10 RAM boot path, an F401 update backend, display and radio integration, and an on-device recovery test. [Upstream AR9311 RAM boot notes](https://github.com/gehee/fpvOS/blob/next/docs/AR9311.md#usb-ram-boot-and-ssh)

## 檔案包 / Files

The preflight release contains the stock image, F401 RAM preflight and earlier diagnostic images, software and build files, selected bench logs, and a bilingual index. Extract the ZIP and start with `CX10-F401-INDEX.md`. The ZIP contains 64 files and an internal `SHA256SUMS.txt` manifest.

- Archive filename `Ascent-CX10-F401-files-2026-12-10-public.zip`
- Size 80,245,796 bytes
- SHA-256 `8543f7e71915415a661f9919ca31bed3e4a03e503d1e329c7219e4874e8c2c7f`
- [Release and full archive](https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/releases/tag/cx10-f401-preflight-2026-12-10)

公開版已遮蔽 UART 與內層開機紀錄中的裝置 MAC 位址。Device MAC addresses are masked in the UART and nested boot logs.
