# lou-base r54（2026-12-15，候選版，未實機確認）

## 問題
r53 實測時間保留但關機不繼續走，fetch log 每 5 秒保存皆 `rtc_now=0`（tod 還原正常，`clock restored src=tod`）。LOAD 寫入未進 COUNT。

## 原因（已排除項）
- devmem/printf 轉換無誤：出貨 busybox 1.37 devmem 輸出 `0x%0*llX`，busybox printf `%d` 以 base 0 解析（原始碼查證），r53 讀值 0 是 COUNT 真為 0。
- 暫存器圖/寫入順序與原廠驅動一致：上游 patch 0046（依原廠 arto-rtc）COUNT+0 / ALARM+4 / LOAD+8 / CTRL+c，INIT=bit2 開機寫一次，set_time 寫 LOAD 後回讀。r53 做法相同。
- lou kernel 6.18.36 未開 RTC_CLASS（無 /dev/rtc0）；DTB `rtc@a10c000` status okay、clocks 為 fixed-clock 32.768kHz，無 regulator/pinctrl 依賴。
- 未定：LOAD 寫入為何不生效（CTRL 時序、COUNT 直寫、always-on 域狀態皆有可能），需實機原始暫存器證據。

## 解法
基底 r53，只改 `S47cx10-clock`：
- 開機 log 原始暫存器（COUNT/ALARM/LOAD/CTRL/STAT/+0x14/IRQ_CLEAR/+0x1c）與 /dev/rtc0 是否存在。
- 背景依序探測五種寫法，每種寫後等 2 秒檢查 COUNT：LOAD、INIT+LOAD、直寫 COUNT、CTRL=0+LOAD、MASK+LOAD；log 每步 target/count_raw/load_raw/ctrl_raw/diff。
- 同步迴圈改用探測成功的寫法（method=load/count/none），保存 log 加 method 與 rtc_raw。
- 時分秒保存/還原備援不變；時間未知時不探測，避免寫錯 epoch。

## 判讀
1. 刷後等背光 10–20 秒，開機後等至少 15 秒（探測完成）。
2. 關機等 1 分鐘重開，確認時間有前進（src=rtc 且準確＝修復成立）。
3. 跑 fetch 回傳 log，看 `clock probe result method=` 與各 probe 行；method=none 代表五種寫法皆無效，下一步查 always-on 供電/32k 振盪。
4. 異常退回 r53/r51/r23。

## 檔案
- `analysis/lou-base/fpvos-cx10-lou-base-r54.fwu` 21,618,986 bytes SHA-256 `f38c222c12607a1c614fe8b8e0629abf2e4b7d8e418db2c63108fceb846f4e97`
- `upstream-integration/cx10-install-lou-base-r54.exe` SHA-256 `47b4179ca9662b9872348ad7ef7734e5b098b22b5ca182b78e74a91604b02780`
- `upstream-integration/cx10-install-lou-base-r54-en.exe`（English version）SHA-256 `93c1dfc9f66b8cc1697790cc375bd72babd1b9839d8e88df5068c462ab5ea3a0`
- 腳本 `analysis/lou-base/make-lou-base-r54.py`、`upstream-integration/cx10-install-lou-base-pc-src/build-r54.sh`
- go vet/test 中英 PASS、script `sh -n` 通過、安裝工具無 YES/y、preflight、單一 log 含 UART boot log。
