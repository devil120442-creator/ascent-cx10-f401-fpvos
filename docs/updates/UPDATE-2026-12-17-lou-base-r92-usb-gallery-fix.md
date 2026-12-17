# lou-base r92：USB 相簿枚舉修復 / USB gallery enumeration fix

候選版，尚未實機確認。異常退 r91／r90／r67。
Candidate, not yet hardware-confirmed. Fall back to r91/r90/r67.

## 中文

### 實機結果（r91）

r91 已刷、SYSTEM > USB 相簿已切 ON，但 Windows 檔案總管「本機」
沒有出現相簿裝置（2026-12-17 17:55 台北，使用者截圖確認；刷機
log 16:08 成功）。DOT-STATUS 16:06 已先指出切換成功判定缺口：
`cx10-usb-gallery` 的 start() 把所有步驟放在一個 `{ }` 群組，
只有最後 bind 的狀態決定成敗，FunctionFS mount、daemon ready、
symlink 或描述符寫入失敗都可能被回報為 ON；restore 也未確認
NCM+ACM/usb0/DHCP 就清 marker 報 restored。

### 原因與解法（r92）

runtime/kernel/DTB/MAC 與 r91 相同，只換相簿 daemon 與切換腳本：

- 腳本逐步檢查：mkdir ffs.mtp、mount functionfs、daemon ready
  （含 pid 存活）、link、bind 任一步失敗立即 rollback 回 USB
  網路並回非零，不再假 ON；每步結果寫入
  `/run/cx10-usb-gallery.log`。
- 切換後讀回驗證 gadget 狀態：UDC 已綁、ffs.mtp link 存在、
  ncm 已移除、idProduct=0x0105、daemon 存活，並 log UDC
  state/speed；驗證失敗 rollback。
- bind 後切換 UDC `soft_connect`（disconnect 1 秒再 connect），
  強制已插著線的 PC 重新枚舉，對付 CX10 已知的拔插不回來問題；
  開啟前也重新斷言 os_desc use/qw_sign/vendor_code 與 config
  symlink，確保 MTP CompatibleID 真的被送出。
- restore 驗證 usb0 位址、ncm/acm link、udhcpd 存活、UDC 綁定
  後才清 marker 報 restored；失敗回非零。
- daemon 端點佈局對齊 Android MTP FunctionFS（bulk OUT 0x01、
  interrupt 0x82/28/6；r91 是 0x02/0x83/64/1）；掃描陣列改
  static，不再用約 2.4 MB stack；ep0 事件以名稱 log
  （BIND/ENABLE/SETUP…），失敗點可從 log 直接判讀。

### 自動測試工具

`cx10-usb-gallery-test.exe`（中文）／`-en.exe`（English version）：
雙擊後先查 Windows 目前 VID_1D6B 裝置（0104=USB 網路、
0105=MTP 相簿），SSH 讀眼鏡相簿 log 與 gadget 狀態（相簿 OFF
時），再監看 90 秒等使用者切 ON，自動判讀並存一份 log 在程式
旁邊。唯讀，不寫入眼鏡。

### 檔案

- `cx10-install-lou-base-r92.exe`（中文）SHA-256
  `cf1a7ff9cc6b4df971998a15d1d0d264b274a03def5def53fccf1fe655cb0001`
- `cx10-install-lou-base-r92-en.exe`（English version）SHA-256
  `ba0f761560812c0b5cae6d1761265538dc6555bb002222db51bd4bb4f99f4d6d`
- `cx10-usb-gallery-test.exe` SHA-256
  `11f4413f365c2c886d7775b59fb5e7596a7eecbfced20c0e9699923651e6088d`
- `cx10-usb-gallery-test-en.exe`（English version）SHA-256
  `e8990d5123f62b32134a597f0fe9e00e449ca6a46125b67e20392d3274625404`
- `.fwu` 21,567,978 bytes，SHA-256
  `f591f463da7271a77ca18ef6b0faad398f4b76d81aef8b60fc2983e6e828e12c`，
  分區可用上限 21,757,952，headroom 189,974
- daemon `cx10-gallery-mtp`（aarch64 static，663,504 bytes）SHA-256
  `dd6e47ed8c68c01a9087c2205aa64d1c713ecdca52c3f3cf9c0b322f3b5491b0`
- 原始碼：`tools/cx10-usb-gallery-mtp/`（daemon、切換腳本）、
  `tools/cx10-usb-gallery-test-pc-src/`（自動測試工具）、
  `lou-base/make-lou-base-r92.py`、`build-r92.sh`。
  exe／.fwu／daemon binary 不附 repo。

### 測試步驟

1. 眼鏡 USB 相簿切 OFF，雙擊 `cx10-usb-gallery-test.exe` 先抓
   r91 的 log 與裝置狀態（監看期間切 ON 一次）。
2. 刷 r92，確認開機／按鍵／連線正常（USB 相簿預設 OFF）。
3. 再跑自動測試：OFF 開始，監看 90 秒內切 ON，預期偵測到
   PID_0105，檔案總管出現「Ascent Goggles Gallery」，只有
   `Gallery` 與錄影檔；複製 MP4 播放、試刪應被拒。
4. 切 OFF 確認 USB 乙太網路回來；拔插重測 ON／OFF。
5. 把自動測試 log 傳回；若仍無裝置，log 會指出卡在哪一步。

## English

### Hardware result (r91)

r91 was flashed and SYSTEM > USB gallery switched ON, but no
gallery device appeared in Windows Explorer > This PC
(2026-12-17 17:55 Taipei, user screenshot; flash log 16:08 OK).
DOT-STATUS had already flagged the success-judgement gap at
16:06: start() ran every step in one `{ }` group and only the
final bind decided success, so a failed FunctionFS mount /
daemon ready / symlink / descriptor write could still report
ON; restore also cleared the marker without verifying
NCM+ACM/usb0/DHCP.

### Cause and fix (r92)

Same runtime/kernel/DTB/MAC as r91; only the gallery daemon and
switch script change:

- Every step is checked (mkdir ffs.mtp, functionfs mount,
  daemon ready incl. pid alive, link, bind); any failure rolls
  back to the USB network and returns nonzero instead of a
  false ON. Each step is logged to `/run/cx10-usb-gallery.log`.
- After switching, gadget state is read back and verified
  (UDC bound, ffs.mtp link present, ncm removed,
  idProduct=0x0105, daemon alive, UDC state/speed logged);
  verification failure rolls back.
- After bind, the UDC `soft_connect` is cycled (disconnect 1 s,
  reconnect) so a host that stayed plugged in re-enumerates,
  against the known CX10 replug weakness; os_desc
  use/qw_sign/vendor_code and the config symlink are also
  re-asserted so the MTP CompatibleID is really served.
- Restore verifies usb0 address, ncm/acm links, udhcpd alive
  and UDC bound before clearing the marker; failure is nonzero.
- Daemon endpoint layout matches Android MTP FunctionFS (bulk
  OUT 0x01, interrupt 0x82/28/6; r91 used 0x02/0x83/64/1);
  scan arrays are static instead of ~2.4 MB of stack; ep0
  events are logged by name (BIND/ENABLE/SETUP...) so the
  failure point is readable from the log.

### Auto test tool

`cx10-usb-gallery-test.exe` / `-en.exe` (English version):
lists Windows VID_1D6B devices (0104 = USB network, 0105 =
MTP gallery), reads the goggles gallery log and gadget state
over SSH (gallery OFF), then watches 90 s while the user
switches ON, judges automatically and saves one log beside
the exe. Read-only on the goggles.

### Files

- `cx10-install-lou-base-r92.exe` SHA-256
  `cf1a7ff9cc6b4df971998a15d1d0d264b274a03def5def53fccf1fe655cb0001`
- `cx10-install-lou-base-r92-en.exe` (English version) SHA-256
  `ba0f761560812c0b5cae6d1761265538dc6555bb002222db51bd4bb4f99f4d6d`
- `cx10-usb-gallery-test.exe` SHA-256
  `11f4413f365c2c886d7775b59fb5e7596a7eecbfced20c0e9699923651e6088d`
- `cx10-usb-gallery-test-en.exe` (English version) SHA-256
  `e8990d5123f62b32134a597f0fe9e00e449ca6a46125b67e20392d3274625404`
- `.fwu` 21,567,978 bytes, SHA-256
  `f591f463da7271a77ca18ef6b0faad398f4b76d81aef8b60fc2983e6e828e12c`,
  partition usable limit 21,757,952, headroom 189,974
- daemon `cx10-gallery-mtp` (aarch64 static, 663,504 bytes) SHA-256
  `dd6e47ed8c68c01a9087c2205aa64d1c713ecdca52c3f3cf9c0b322f3b5491b0`
- Sources: `tools/cx10-usb-gallery-mtp/`,
  `tools/cx10-usb-gallery-test-pc-src/`,
  `lou-base/make-lou-base-r92.py`, `build-r92.sh`.
  No exe/.fwu/daemon binary in the repo.

### Test steps

1. Switch USB gallery OFF, run `cx10-usb-gallery-test.exe` to
   capture the r91 log/device state (toggle ON during watch).
2. Flash r92; confirm boot/keys/link (gallery defaults OFF).
3. Run the auto test again: start OFF, switch ON within the
   90 s watch; expect PID_0105 detected and "Ascent Goggles
   Gallery" in Explorer with only `Gallery` and recordings;
   copy an MP4 and play it, delete must be refused.
4. Switch OFF, confirm USB Ethernet returns; replug, repeat.
5. Send the auto-test log back; if still no device, the log
   names the failing step.
