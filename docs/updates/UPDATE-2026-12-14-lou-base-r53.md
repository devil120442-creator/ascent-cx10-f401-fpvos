# lou-base r53（2026-12-14，候選版，未實機確認）

## 問題
r52 實測重開仍重置回 00:00，fetch log：`clock rtc=0 saved=none sys=13`。

## 原因
- 系統日期開機為 1970（sys epoch 約 13），選單只設小時/分鐘，epoch 仍極小；r52 `valid()` 要求 epoch > 2020，保存檔與 RTC 寫入全被擋下，所以 saved=none、rtc=0。保存路徑本身（S46 `/var/lib/kestrel` → SD `/mnt/sd/fpvos/kestrel`）無誤，是從未寫入。
- 背景同步每 60 秒才跑一次，設時後很快重開也會錯過。
- RTC CTRL INIT（bit2，上游 patch 0046 廠商驅動 probe 時寫入）從未寫入，COUNT 可能未啟動走時。

## 解法
基底 r52，只改 `S47cx10-clock`：
- 改存本地時分秒 `clock-tod`（epoch 有效時一併存 `clock-epoch`），開機依序以 RTC epoch／保存 epoch／保存時分秒還原。
- 同步改每 5 秒，偵測選單設時造成的時間跳變後才保存，避免開機 00:00 覆寫已保存時間；每次保存 log 結果、路徑與 RTC 回讀。
- 開機寫 RTC CTRL INIT（0xa10c00c = 4），log CTRL 前後值；時分秒模式下 RTC LOAD 寫入基準日期（2026-01-01）epoch，若 RTC 有備援走時，關機期間時間會繼續前進。

## 判讀
1. 刷後等背光 10–20 秒，選單設好時間，等至少 10 秒。
2. 關機重開，確認時間保留（src=tod 時停在保存時刻；src=rtc 且準確代表 RTC 走時）。
3. 跑 fetch 回傳 log，看 `clock saved tod=... ok=1` 與 `clock restored src=`。
4. 異常退回 r52/r51/r23。

## 檔案
- `analysis/lou-base/fpvos-cx10-lou-base-r53.fwu` 21,618,295 bytes SHA-256 `a2dfbcc3ad451f6ef9afaf2adf71c91cc8fc32964fb6ff31c677e8bbd03868cd`
- `upstream-integration/cx10-install-lou-base-r53.exe` SHA-256 `1f50c4e17445d5d714526ecaeeefc377065b75eaa966f03b38f7a1464cb48666`
- `upstream-integration/cx10-install-lou-base-r53-en.exe`（English version）SHA-256 `0f74c99d91b6e3a045cb5aaa6d09e7aeff4eafa7addd378083e7b92ef781b89e`
- 腳本 `analysis/lou-base/make-lou-base-r53.py`、`upstream-integration/cx10-install-lou-base-pc-src/build-r53.sh`
- go vet/test 中英 PASS、script `sh -n` 通過、安裝工具無 YES/y、preflight、單一 log 含 UART boot log。
