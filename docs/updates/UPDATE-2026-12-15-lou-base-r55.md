# lou-base r55（2026-12-15，候選版，未實機確認）

## 問題
r54 實測五種 SoC RTC 寫法皆無效（`clock probe result method=none`），COUNT 恆 0，關機時間不前進；tod 還原正常。

## 原因
CX10 原廠根本不用 SoC RTC 走時。stock 主程式 `ar_ldy_gnd`（DWARF 未 strip）含 `rtc_pcf8563.c` 全套，`fpv_rtc_time_init` 無條件啟動 `Fxn_rtc_pcf8563_thread`；CX10（prj_type 1、board 401）開 `/dev/i2c-1`、slave 位址 0x51（與前面板按鍵 ADC 0x54 同 bus），標準 PCF8563 協議，板上有備援電池。SoC RTC 的 32.768kHz 域在 CX10 上沒在跑，LOAD 寫得進但不進 COUNT，r52–r54 敲錯顆。唯一未實機證實：PCF8563 是否真的焊在 F401 上（stock 程式碼共用），r55 探測 log 即可定案。

## 解法
基底 r54，只改 `S47cx10-clock`：
- 開機先以 tod 保存檔還原（備援，日期基準 2026-01-01），不擋 rcS。
- 背景等 `/dev/i2c-1` 出現（r51 後約 uptime 13.31 秒），以 `i2ctransfer` 唯讀探測 PCF8563 暫存器 0x00–0x08 並 log 原始值（`clock pcf probe ack=... raw=...`）。
- ACK 且 VL 位元（秒 bit7）=0 且 BCD 合理 → 還原完整日期時間（`clock restored src=pcf8563`）；VL=1（備援電池沒電/被拔）或不合理 → 保留 tod，log 判讀值。
- 同步迴圈每 5 秒存 tod，並寫入 PCF8563（Control1=0 清 STOP 啟動振盪、Control2=0、秒/分/時/日/星期/月/年 BCD），以 `flock -n` 非阻塞重試避免擋前面板按鍵讀取；保存 log 加 `pcf=ok/busy-or-fail`。
- BCD 轉換 host 單元測試通過；`sh -n` 通過。

## 判讀
1. 刷後等背光 10–20 秒，選單設好時間等至少 10 秒（同步寫入晶片）。
2. 關機等 1 分鐘重開，確認時間有前進且準確。
3. 跑 fetch 回傳 log：`clock pcf probe ack=yes` + `restored src=pcf8563` ＝ 成立；`ack=no` ＝ 晶片不存在/不在 i2c-1，退回 tod 備援再評估；`pcf invalid vl=1` ＝ 備援電池問題；`pcf=busy-or-fail` 恆定 ＝ flock 被 kestrel 長期持有，下一步改 runtime 內寫入。
4. 異常退回 r54/r51/r23。

## 檔案
- `analysis/lou-base/fpvos-cx10-lou-base-r55.fwu` 21,618,825 bytes SHA-256 `43271667bc8ade092ca5e0ce0e6a95282471f59dc6fe5add89304f0f41c420bb`
- `upstream-integration/cx10-install-lou-base-r55.exe` SHA-256 `68d798a6962a013af19d6cefe7a8b052061c04e5414d11b0005e0d5bfb158f65`
- `upstream-integration/cx10-install-lou-base-r55-en.exe`（English version）SHA-256 `3c1cf4903a1c6c09b57e69a309e79ca487cbf92090e84bbc41599a9f7cf913ae`
- 腳本 `analysis/lou-base/make-lou-base-r55.py`、`upstream-integration/cx10-install-lou-base-pc-src/build-r55.sh`
- go vet/test 中英 PASS、script `sh -n` 通過、安裝工具無 YES/y、preflight、單一 log 含 UART boot log。
