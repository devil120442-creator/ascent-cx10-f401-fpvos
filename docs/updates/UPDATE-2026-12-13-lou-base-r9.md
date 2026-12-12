# lou-base r9（2026-12-13）

選單 VRX Radio Firmware 項在 native SDIO 板被禁用（使用者確認按 OK
無選項列表），r8 watch 因此永遠等不到寫入。改按鍵組合切換：

- 新增 `S64cx10-radio-key`：輪詢前板 ADC（i2c-1 0x54，REC=400mV），
  **長按 REC 3 秒** → 寫 receiver.conf `ar8030_firmware` + persist
  旗標 → sync → reboot，S43+S59 開機套用 radio 與設定組。
- mV 計算 host mock 驗證（REC 399mV 命中，OK/ESC/無鍵不誤觸）。
- kernel/DTB 與 r8 相同；S43/S59/S62/S63 保留。
- 注意：長按 REC 同時會觸發錄影開關，屬已知副作用。

交付：`cx10-install-lou-base.exe` r9 SHA-256 `badb4e76…acde`；
`fpvos-cx10-lou-base-r9.fwu` 21,319,965 bytes SHA-256 `4468cad4…bb10d`；
打包 `analysis/lou-base/make-lou-base-r9.py`。

驗證：刷 r9 → 長按 REC 3 秒自動重開機 → boot log
`cx10-radio-key: REC long-press, switching …` 與 `cx10-radio-fw:`
對應 → 對應天空端影像。再長按一次切回。
