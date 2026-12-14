# lou-base r49 開機 deferred probe 測試版（2026-12-14）

候選版，未實機確認。

## 原因
r48 watcher log 定位開機卡點：/dev/i2c-1 與 /dev/i2c-4 同在
uptime 23.66 秒才出現，rcS 13.56 秒已結束，晚約 10.1 秒；
panel ADC 14.51 秒起 unavailable，按鍵在 i2c 出現前不可能有
反應（牆鐘約 27 秒）。判讀排除 module 晚載入（lsmod 無 i2c
模組、built-in，S11 僅 0.01 秒）；dmesg 無 adapter/deferred
行、debugfs 未 mount 抓不到 devices_deferred；時間點吻合
deferred probe timeout（共同依賴 clock/regulator/pinctrl/reset
phandle 未滿足，整批延遲約 10 秒後強制 probe）。mdev 節點
晚無法 100% 排除（watcher 只查 /dev 節點），但 rcS 後無
userspace 動作會在 23.66 秒觸發 coldplug，可能性低。

## 解法
- DTB chosen/bootargs 加 `deferred_probe_timeout=1`（單變數
  驗證；FDT 結構編輯，bootargs 其餘不變）。i2c 若提前約
  10 秒出現即證實 deferred probe，且此參數本身可用，待根治
  DTB 依賴後移除。
- S66 watcher 同查 sysfs（/sys/bus/i2c/devices/i2c-1、i2c-4，
  adapter probe 時刻）與 /dev 節點，分清 probe 晚 vs 節點晚；
  heartbeat 加 sys1/sys4。
- runtime 重編 `ac54934-zh-r49`（aarch64 gcc）：panel ADC
  retry open 1 秒→200ms（retry_tick 50→10，20ms poll；log
  節奏維持約 10 秒），節點出現後最多再省約 0.8 秒。
- 其餘 r48 基底不變：peer 輪換 1 秒＋上次連上優先、auto_band
  3/0/0、diag log、r42 錄音預設關、kernel 相同、network/
  crond/dropbear 後移 S70–S72。

## 檔案
- `fpvos-cx10-lou-base-r49.fwu` 21,616,574 bytes
  SHA-256 `090f39b4f952e788bfa51298b5c61609b29671e53912ad283571a2dc1588a4a5`
- `cx10-install-lou-base-r49.exe`
  SHA-256 `4014b9ad486e9ecd0a71e0cbacc0a1857a1f399d221dadad21ce9761f41a6cc4`
- `cx10-install-lou-base-r49-en.exe`（English version）
  SHA-256 `4dbdb7b4ad6940adb053d13d5365f706e37729d95d64f060e5ea5fb2202e10f4`
- runtime `ac54934-zh-r49` 8,437,760 bytes
  SHA-256 `6880afec19196ad98c67e5e04b159758301a6db39493377ab5f06fdf9ce3d4a7`
- DTB 12,932 bytes
  SHA-256 `4556f251a56a2bd5ce4cf2f0d7d26c27d6811bb36b01c513dcabed7693922f08`
- 腳本 `analysis/lou-base/make-lou-base-r49.py`、
  `upstream-integration/cx10-install-lou-base-pc-src/build-r49.sh`
- go vet/test 中英 PASS；watcher `sh -n` 通過；DTB FDT walk
  驗證 bootargs 正確；安裝工具無 YES/y、preflight、單一 log
  含 UART boot log。

## 判讀
刷後等背光 10–20 秒。冷開機計時到按鍵反應 3 次對比 27 秒；
測完不要關眼鏡，跑 `cx10-link-diag-fetch.exe` 回傳 log。
- 按鍵就緒降到牆鐘約 17 秒級、watch sysfs/dev i2c 約
  uptime 14–15 秒出現 = deferred probe 成立，保留參數，
  下一步根治 DTB 依賴；剩下大頭 pre-rcS 9.50 秒與 S44
  1.87 秒
- sysfs 早、/dev 晚 = mdev 節點問題，改查 coldplug
- 仍約 27 秒 = timeout 參數無效，回傳 log 另查
異常退回 r48/r46/r23。
