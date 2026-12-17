# lou-base r94：USB 相簿總管無裝置／切不回 OFF 修復 / USB gallery Explorer + OFF-return fix

候選版，尚未實機確認。異常退 r93／r90／r67。
Candidate, not yet hardware-confirmed. Fall back to r93/r90/r67.

## 中文

### 實機結果（r93）

自動測試 v2 log `cx10-usb-gallery-test-v2-20261217-184045.log`
（2026-12-17 18:40 台北）：監看前 USB 網路 0104 正常、MARKER=off；
切 ON 後 15 秒偵測到 `VID_1D6B&PID_0105`、status=OK、class=WPD，
SSH 隨之不通（相簿 ON 時本來就停）。但使用者回報檔案總管仍無
裝置，且切不回 OFF。枚舉/WPD 綁定成功不等於 MTP session 成功
（Dot 18:14 已提醒）；daemon 是否收到 op、收到哪一步失敗，
log 無法證明——log 在 /run，重開眼鏡恢復網路時就被清掉。

### 原因與解法（r94）

runtime/kernel/DTB/MAC 與 r93 相同，只換 daemon 與切換腳本：

- 切不回 OFF（結構性缺陷，已確認）：r93 restore 在 bind 後立刻
  單次驗證 usb0/DHCP，usb0 晚出現就驗證失敗、marker 不清、
  S41 watchdog 因 marker 存在持續跳過、選單每次 OFF 都同樣
  失敗，使用者被困在 MTP。r94：restore 先清 marker（watchdog
  可救援）、先殺 daemon 再 unbind、usb0/位址/DHCP 等待重試
  10 秒、驗證結果只 log，OFF 永遠不回失敗給選單；stale
  marker 也不再擋 ON 重建。
- 總管無裝置（候選修法，未證實根因）：daemon 每個 MTP container
  改 header+payload 單次 bulk 寫入（原 12-byte header 獨立一包）；
  宣告並回答 FriendlyName 裝置屬性（0xD402，GetDevicePropDesc/
  Value）；GetObjectPropList 接受 root handle 0；storage 描述/
  卷標補齊；OpenSession 重複開啟回 SessionAlreadyOpen。
- 可判讀性：daemon 逐一 log 每個 op（code/txn/params），腳本與
  daemon log 同步寫入 `/persist/cx10-usb-gallery.log`（256KiB
  輪替），重開機不再遺失證據。自動測試 v3 監看切 OFF 回復
  （0105 消失、0104 回來、SSH 可達）並抓 persistent log。

### 檔案

- `cx10-install-lou-base-r94.exe`（中文）SHA-256
  `d9ef6357329689c96499e1722322310cdfd7e249978198bdaa4a6f90de2bf781`
- `cx10-install-lou-base-r94-en.exe`（English version）SHA-256
  `65e9bab3e49460484ac2e9423c74ddeed54bfa585c3d5b9e017d564a6ae06371`
- `cx10-usb-gallery-test-v3.exe` SHA-256
  `b40737e77ed5f44685e8abd44f2910958c4cfedbb7a813d52ce358c533502e8a`
- `cx10-usb-gallery-test-v3-en.exe`（English version）SHA-256
  `2c1f1ff78dcd2a9ef33f1e0fc0ad36ecb6b2931454a85979ec244d19dd97dba5`
- `.fwu` 21,570,276 bytes，SHA-256
  `531698bbf88379a428a13d737edb5031c90ecbbb7b0e28e2f6198c79ba7da761`，
  分區可用上限 21,757,952，headroom 187,676
- daemon `cx10-gallery-mtp`（aarch64 static，663,504 bytes）SHA-256
  `f8a6543954a1d61daf17294153a58ec29f5a32befafa27c4e8a2d5ded74ecfb1`
- 交付方式照之前：壓縮檔 `cx10-r94-usb-gallery.zip` 放
  `C:\Users\user\Desktop\DUMP\FPVOS`，解壓後雙擊。
- 原始碼：`tools/cx10-usb-gallery-mtp/`、
  `tools/cx10-usb-gallery-test-pc-src/`（v3）、
  `lou-base/make-lou-base-r94.py`、`build-r94.sh`。
  exe／.fwu／daemon binary 不附 repo。

### 測試步驟

1. 眼鏡若還困在 ON：重開眼鏡恢復 USB 網路（相簿 session-only，
   重開必回網路），再刷 r94。
2. 刷 r94，確認開機／按鍵／連線正常（USB 相簿預設 OFF）。
3. 解壓 zip，雙擊 `cx10-usb-gallery-test-v3.exe`：監看 90 秒內
   切 ON，看檔案總管「本機」是否出現 Ascent Goggles Gallery、
   只有 `Gallery`；複製 MP4 播放、試刪應被拒。
4. 工具接著監看切 OFF 90 秒：切 OFF，預期 MTP 消失、USB 網路
   回來、SSH 可達。拔插重測 ON／OFF。
5. 把自動測試 log 傳回；若總管仍無裝置，persistent log 裡的
   op 序列會指出 Windows 停在哪一步。

## English

### Hardware result (r93)

Auto-test v2 log `cx10-usb-gallery-test-v2-20261217-184045.log`
(2026-12-17 18:40 Taipei): USB network 0104 healthy before the
watch, MARKER=off; 15 s after switching ON, `VID_1D6B&PID_0105`
appeared with status=OK, class=WPD, and SSH went away (expected
while gallery is ON). But the user reports Explorer still shows
no device and the menu cannot switch back OFF. Enumeration/WPD
binding is not an MTP session (Dot, 18:14); whether the daemon
received any op, and where it stopped, is unproven — the log
lived in /run and died with the reboot that restored the network.

### Cause and fix (r94)

Same runtime/kernel/DTB/MAC as r93; only daemon + switch script:

- Cannot switch OFF (structural, confirmed): r93 verified
  usb0/DHCP once, immediately after bind; a late usb0 failed
  verify, the marker stayed, the S41 watchdog kept skipping
  (marker = gallery ON), and every OFF retry failed identically,
  trapping the user in MTP. r94 clears the marker first (watchdog
  can rescue), kills the daemon before unbind, waits/retries
  usb0/address/DHCP for 10 s, logs the verify result, and OFF
  never returns failure to the menu; a stale marker no longer
  blocks rebuilding ON either.
- No Explorer device (candidate fixes, root cause unproven):
  each MTP container is now one bulk write (header+payload; the
  12-byte header used to travel alone); FriendlyName device
  property (0xD402) is advertised and answered
  (GetDevicePropDesc/Value); GetObjectPropList accepts root
  handle 0; storage description/volume label filled in; a second
  OpenSession returns SessionAlreadyOpen.
- Diagnosability: the daemon logs every op (code/txn/params) and
  script + daemon logs also go to `/persist/cx10-usb-gallery.log`
  (256 KiB rotation), surviving the reboot. Auto-test v3 watches
  the OFF return (0105 gone, 0104 back, SSH reachable) and
  fetches the persistent log.

### Files

- `cx10-install-lou-base-r94.exe` SHA-256
  `d9ef6357329689c96499e1722322310cdfd7e249978198bdaa4a6f90de2bf781`
- `cx10-install-lou-base-r94-en.exe` (English version) SHA-256
  `65e9bab3e49460484ac2e9423c74ddeed54bfa585c3d5b9e017d564a6ae06371`
- `cx10-usb-gallery-test-v3.exe` SHA-256
  `b40737e77ed5f44685e8abd44f2910958c4cfedbb7a813d52ce358c533502e8a`
- `cx10-usb-gallery-test-v3-en.exe` (English version) SHA-256
  `2c1f1ff78dcd2a9ef33f1e0fc0ad36ecb6b2931454a85979ec244d19dd97dba5`
- `.fwu` 21,570,276 bytes, SHA-256
  `531698bbf88379a428a13d737edb5031c90ecbbb7b0e28e2f6198c79ba7da761`,
  partition usable limit 21,757,952, headroom 187,676
- daemon `cx10-gallery-mtp` (aarch64 static, 663,504 bytes) SHA-256
  `f8a6543954a1d61daf17294153a58ec29f5a32befafa27c4e8a2d5ded74ecfb1`
- Delivery as before: `cx10-r94-usb-gallery.zip` in
  `C:\Users\user\Desktop\DUMP\FPVOS`; unzip and double-click.
- Sources: `tools/cx10-usb-gallery-mtp/`,
  `tools/cx10-usb-gallery-test-pc-src/` (v3),
  `lou-base/make-lou-base-r94.py`, `build-r94.sh`.
  No exe/.fwu/daemon binary in the repo.

### Test steps

1. If still trapped ON: reboot the goggles to restore the USB
   network (gallery is session-only), then flash r94.
2. Flash r94; confirm boot/keys/link (gallery defaults OFF).
3. Unzip, double-click `cx10-usb-gallery-test-v3.exe`: switch ON
   within the 90 s watch; check Explorer > This PC for Ascent
   Goggles Gallery with only `Gallery`; copy an MP4, delete must
   be refused.
4. The tool then watches the OFF return for 90 s: switch OFF;
   expect MTP gone, USB network back, SSH reachable. Replug and
   repeat ON/OFF.
5. Send the auto-test log back; if Explorer still shows nothing,
   the op sequence in the persistent log names where Windows
   stopped.
