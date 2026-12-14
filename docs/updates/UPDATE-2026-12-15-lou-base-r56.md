# lou-base r56（2026-12-15，候選版，未實機確認）

## 問題
r55 實測 log（`cx10-link-diag-20261215-003126.log`）：`clock pcf probe ack=yes raw=0x08 0xc0 0xc9 0xd2 0xd5 0xe8 0xcb 0x50 0x00`，晶片存在；i2c-1 位址 0x51 確認是 PCF8563，暫存器留有舊日期時間（10/28 15:52:49）。但 `vl=1`，且每次同步皆 `pcf=busy-or-fail`，寫入從未成功、VL 未清，關機時間仍不前進（tod 還原正常）。

## 原因
r55 同步寫入以 `flock -n /dev/i2c-1 i2ctransfer ...` 執行，避免與前面板按鍵讀取搶 bus；但 kestrel panel 對 `/dev/i2c-1` 長期持有 flock，`flock -n` 永遠拿不到鎖，寫入從未真正送出。探測讀取在 kestrel 啟動前完成所以 ack=yes，同步迴圈（uptime 20 秒起）全數失敗，log 只寫 `busy-or-fail` 無法區分。

## 解法
基底 r55，只改 `S47cx10-clock`：
- 移除 flock，直接 `i2ctransfer`：kernel i2c core 對同一 adapter 的交易本來就序列化，PCF8563（0x51）與前面板按鍵 ADC（0x54）是不同 slave，按鍵讀取是單一交易，交錯只發生在交易邊界，安全；不再需要 userspace 鎖。
- 寫入後回讀驗證：等 1 秒讀回暫存器，確認 VL=0、BCD 合理、晶片時分秒與系統時間差 ≤3 秒，才算成功。
- log 明確區分：`pcf=ok-skip`（晶片已有效且同步，跳過寫入，減少 bus 流量且不每 5 秒重置秒分頻）、`pcf=ok-write vl=0 diff=N`、`pcf=fail-write rc=N err=...`（含 i2ctransfer 退出碼與 stderr）、`pcf=fail-verify vl=... diff=... raw=...`。不再有 `busy-or-fail`。
- VL=1 且 tod 已還原時，探測後立即早寫一次（`clock pcf early-write pcf=...`）清 VL、啟動振盪，不等同步迴圈。
- tod 保存檔備援不變；BCD/parse/tod_diff host 單元測試通過（以實測 raw 驗證 vl=1、49 秒等判讀），`sh -n` 通過。

## 判讀
1. 刷後等背光 10–20 秒，選單設好時間等至少 10 秒。
2. 關機等 1 分鐘重開，確認時間有前進且準確。
3. 跑 fetch 回傳 log：`clock pcf early-write pcf=ok-write vl=0` ＋下次開機 `clock restored src=pcf8563` ＝ 成立；`fail-write rc=` ＝ i2ctransfer 本身失敗（看 err）；`fail-verify vl=1` ＝ 寫入送出但 VL 未清（查備援電池/晶片）；按鍵若出現異常（理論上不應）回報。
4. 異常退回 r55/r51/r23。

## 檔案
- `analysis/lou-base/fpvos-cx10-lou-base-r56.fwu` 21,619,362 bytes SHA-256 `ceaa2715e48efeaddcf7bd4c296da3c41d0216c6c5b8e94e4242b87a0b1d0074`
- `upstream-integration/cx10-install-lou-base-r56.exe`（中文版，使用者自用）SHA-256 `b90df82745b36edb2d4da17f2e776e391878779cfdb1b93cbc5e1820e172381a`
- `upstream-integration/cx10-install-lou-base-r56-en.exe`（English version）SHA-256 `50c6ef899559a5ccafc6e57139640e125d4d1ad0567dbd31b0b33963145b5d40`
- 腳本 `analysis/lou-base/make-lou-base-r56.py`、`upstream-integration/cx10-install-lou-base-pc-src/build-r56.sh`
- go vet/test 中英 PASS、script `sh -n` 與 host 單元測試 PASS、安裝工具無 YES/y、preflight、單一 log 含 UART boot log。
- README 中英已更新到 r56（repo clone，待自動同步未 push；GitHub releases 仍為 r55）。
