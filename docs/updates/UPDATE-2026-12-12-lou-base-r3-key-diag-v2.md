# UPDATE lou-base r3 按鍵診斷 v2（2026-12-12）

## 靜態分析定論（lou rootfs）

- 掛載：`etc/init.d/S60kestrel-gnd` 無條件
  `mount -t squashfs -o loop,ro /usr/share/kestrel/runtime.squashfs /opt/kestrel`
  （已是 mountpoint 才跳過；initramfs RAM root 開機時 /opt 為空，
  不可能預掛）。**不驗 `runtime.sha256`**（全 rootfs 無任何腳本讀它）、
  無 SD override/fallback。`usr/bin/kestrel-gnd-run` 直接
  `exec /opt/kestrel/bin/kestrel-gnd`。
- r2/r3 `.fwu` rootfs 逐 entry 驗證：`usr/share/kestrel/runtime.squashfs`
  SHA-256 `1dcac6e8…9d0d` = dev runtime（含 gnd401），
  `runtime.sha256` 同步。lou 原版為 `e161f387…2d2d`。
  → 裝置只要跑 r3 rootfs，跑的就是 dev runtime；假設 (a) 只剩
  「裝置實際未跑 r3 rootfs」一種可能，v2 在裝置上驗 hash 定案。
- `etc/default/kestrel-native` 的 `KESTREL_PANEL_BOARD="caddx,goggles-l"`、
  `KESTREL_PANEL_ADC_MODE="dual_auto"` 未 export（kestrel-gnd-run 只
  source 不 export），dev runtime 也不讀 env，panel 只認
  `/proc/device-tree/compatible`。無影響。
- dev runtime panel 行為（work-ascent/kestrel-gnd 原始碼）：
  `AscentPanel` 無條件建構，命中 `caddx,ascent-f401` 走 `open_gnd401()`：
  open `/dev/i2c-1` O_RDWR + `flock(LOCK_EX|LOCK_NB)`，成敗都印
  `panel: ADC=ready|unavailable LINK=n/a beeper=…`（stdout line-buffered，
  進 `/run/kestrel-gnd/current.log`）。開啟只做一次、失敗不重試，
  session 內永久無按鍵。poll 每 20ms I2C_RDWR 0x54 reg0（程式碼誤用
  gnd485 常數，但 address/register 同為 0x54/0，無害），decode 表正確，
  debouncer 正常。
- v1 diag 盲點：grep `key|button|input|i2c` 抓不到
  `panel: ADC=… LINK=n/a`（不含那些字），所以 r3 log 只有 INPUT 行、
  panel 狀態未知。`panel: key=` 本會被抓到 → 確定無按鍵事件產生。
- 時序嫌疑（假設 c 的具體形態）：r3 boot log S45 仍
  `WARN /dev/i2c-4 not present`，但開機後 /dev/i2c-4 存在 →
  i2c /dev 節點在 init 早期尚未出現。若 S60 kestrel 啟動時
  /dev/i2c-1 同樣未出現，open 失敗 → ADC=unavailable 且不重試。
  flock 被占（假設 b）無明顯占用者（S45 只碰 i2c-4 且短暫；
  supervise lock 防第二個 supervisor）。

## diag v2 交付

- `upstream-integration/cx10-key-diag.exe`：4,237,824 bytes，
  SHA-256 `b39fcf4c…6424f`，go vet/test PASS（含 verdict 分類測試）。
- 唯讀 SSH，單一 log，依序：基本（uptime/cmdline/compatible）→
  runtime 來源與 hash（mount、/proc/mounts、runtime.sha256 內容、
  squashfs 與 exe 實際 sha256、exe strings 標記）→ kestrel 程序
  （pid exe/environ/fd、fuser、lsof、/proc fd 掃描誰占 i2c-1）→
  current.log 全文（>400KB 取尾 2000 行）+ previous.log panel 行 →
  dmesg → aliases/i2c 節點 → i2cdetect → 0x54 放開/按住 OK 採樣 →
  採樣後 current.log 尾段與 panel 行 → 本地判讀摘要（工具自己分類）。

## 判讀樹（v2 log 回來後）

1. runtime hash = lou 原版 `e161f387…` → 裝置未跑 r3 rootfs，
   查 install bank/boot 選擇，與按鍵程式無關。
2. `panel: ADC=unavailable LINK=n/a` → open/flock 失敗：
   fuser/fd 有占用者 = 假設 (b)；無占用者 = 開機時序
   （/dev/i2c-1 未出現）→ r4 修法：S60 啟動前等 /dev/i2c-1
   出現（或 panel open 重試，需重編 runtime；S60 等待較小）。
3. `panel: ADC=ready LINK=n/a` 且無 `panel: key=` →
   開啟與 flock 都成功，問題在 poll I2C_RDWR/decode/事件過期
   （take() 丟棄 >250ms 事件）；看有無 `panel: ADC read failed`。
4. `panel: no front panel known` → compatible 未命中（與 v1 log
   矛盾，可能性低）。
5. 無 panel 行但有 INPUT → 跑的不是 dev runtime（回 1）。

r4 暫不做：修法取決於 2/3 分支，先跑 diag v2 定案再單一變因修。
