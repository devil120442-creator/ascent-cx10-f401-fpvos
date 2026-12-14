# lou-base r52（2026-12-14，候選版，未實機確認）

## 問題
時鐘每次開機重置（使用者 2026-12-14 回報，待修插隊於音頻之前）。
基底 r51 已實機確認：i2c uptime 13.31 秒出現，冷開機到按鍵反應約 18 秒（原 27 秒），resets 移除成立。

## 原因
- lou kernel 未開 `CONFIG_RTC_CLASS`（lou-vmlinux.bin IKCONFIG 證實），`/dev/rtc0` 不存在。
- r21 選單調時間做 `clock_settime` + `hwclock -w 2>/dev/null`，寫 RTC 靜默失敗、回傳值未檢查。
- 開機無任何 init 腳本讀 RTC（rootfs grep hwclock 無命中），kernel 也無 HCTOSYS。
- DTB `rtc@a10c000`（artosyn,ar9301-rtc）節點存在且 status okay，只是驅動缺席。
- 暫存器圖（上游 patch 0046-rtc-artosyn）：COUNT +0x00 為 epoch 秒、LOAD +0x08 寫入設定、CTRL +0x0c。

## 解法
新增 rootfs `etc/init.d/S47cx10-clock`（S46 state 之後、kestrel 之前）：
- `devmem 0xa10c000` 直讀 RTC COUNT（kernel CONFIG_DEVMEM=y、無 STRICT_DEVMEM、busybox devmem 存在），合理範圍（2020–2100）則 `date -s @epoch` 還原。
- RTC 無效、或保存值比 RTC 新超過 120 秒（RTC 未走時）時，退用 SD persist 保存的 `/var/lib/kestrel/clock-epoch`。
- 背景每 60 秒把系統時間同步回 RTC LOAD 與保存檔，涵蓋選單調時間（其 hwclock -w 仍靜默失敗）。
- 全程 log 到 `/run/cx10-boot.log`（`clock rtc= saved= sys=`、`clock restored src=`），fetch 工具可抓。
- 其餘 r51 基底不變（kernel/DTB 逐 byte 相同）。

## 判讀
1. 刷後等背光 10–20 秒，選單設好時間，等至少 1 分鐘（讓同步寫入）。
2. 關機重開，確認時間保留（誤差應為關機時長內；若 RTC 有電池備援且走時，誤差僅數秒）。
3. 測完不關機跑 fetch 回傳 log，看 `clock restored src=rtc` 或 `src=saved`：
   - src=rtc 且時間準 = RTC 硬體走時，完整修復。
   - src=saved = RTC 未走時/無備援，時間停在上次同步點，仍優於重置；下一步查 RTC 供電/CTRL INIT。
4. 異常退回 r51/r23。

## 檔案
- `analysis/lou-base/fpvos-cx10-lou-base-r52.fwu` 21,617,708 bytes SHA-256 `2cb6425a431dc9b483bca759f53d350b83535aab1d1ead360f206e05796ef8a6`
- `upstream-integration/cx10-install-lou-base-r52.exe` SHA-256 `a91f7fdeccfd4f1ad8d76d0c18b6446224027530e2f88895e1b4bc76db1f081c`
- `upstream-integration/cx10-install-lou-base-r52-en.exe`（English version）SHA-256 `2949340db12ecc0af70b24f4f8b953694f5828ce7a90e9c9d6123f36c5ae1ecd`
- 腳本 `analysis/lou-base/make-lou-base-r52.py`、`upstream-integration/cx10-install-lou-base-pc-src/build-r52.sh`
- go vet/test 中英 PASS、script `sh -n` 通過、安裝工具無 YES/y、preflight、單一 log 含 UART boot log。
