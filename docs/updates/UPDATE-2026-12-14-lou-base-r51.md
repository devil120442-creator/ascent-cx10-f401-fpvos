# lou-base r51 開機 i2c resets 移除測試版（2026-12-14）

候選版，未實機確認。

## 原因
r50 userspace 觸發 drivers_probe 23 次無效，i2c 仍在
uptime 23.4 秒出現、sysfs param 不存在，代表依賴真的
未就緒。查 DTB：lou 的 i2c@1202000/1208000 帶
`resets=<reset-controller 0x11/0x14>`，stock DTB 沒有
resets（只有 clocks）。reset 依賴是頭號嫌疑。

## 解法
單變數試驗 A：DTB 移除 i2c@1202000 與 i2c@1208000 的
resets 屬性對齊 stock，其餘 r50 基底不變（kernel/rootfs
逐 byte 相同，含 S44 i2c-probe 與 watcher log）。
fdtdump 驗證兩節點已無 resets、clocks 保留。

## 檔案
- `fpvos-cx10-lou-base-r51.fwu` 21,617,061 bytes
  SHA-256 `3c30202f3b9dccecf7509eb585e9ad9043e18d6a28aa758786aa993ace1352ad`
- DTB 12,892 bytes
  SHA-256 `908fb27c804e009001c749a3c28b783285525f77f4dd5acfd3146c9fbd1bdb35`
- `cx10-install-lou-base-r51.exe`
  SHA-256 `4e889ef6f27c04f24d215a48a40618d93cca2be99bf9dd1e7566d2c89eb60db5`
- `cx10-install-lou-base-r51-en.exe`（English version）
  SHA-256 `6a177540ab41ea1bbb55f7667cd382aebcc01a9ff2cf68257ae7cfb0c413c807`
- 腳本 `analysis/lou-base/make-lou-base-r51.py`、
  `upstream-integration/cx10-install-lou-base-pc-src/build-r51.sh`
- go vet/test 中英 PASS；安裝工具無 YES/y、preflight、單一
  log 含 UART boot log。

## 風險
低：stock 本來就無 resets，reset 脈衝由 U-Boot/預設狀態
承擔；可逆，異常退回 r50/r23。需驗證 panel bias（顏色
正常）與按鍵反應——i2c-4 bias、i2c-1 按鍵正是受影響 bus。

## 判讀
刷後等背光 10–20 秒，冷開機計時到按鍵反應 3 次對比
27 秒，確認顏色正常、按鍵有反應，測完不關機跑 fetch
回傳 log。
- 降到約 17 秒級、i2c 約 uptime 14–15 秒出現 = resets
  依賴就是卡點，正式解保留移除
- 仍 23.6 秒級 = resets 非卡點，回傳 log，下一步查
  fw_devlink 誤判或 reset-controller 本身 deferred
