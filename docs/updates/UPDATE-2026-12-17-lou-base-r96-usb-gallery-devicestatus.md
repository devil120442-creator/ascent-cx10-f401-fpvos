# lou-base r96：USB 相簿 GetDeviceStatus 修復 / USB gallery GetDeviceStatus fix

候選版，尚未實機確認。異常退 r95／r94／r90／r67。
Candidate, not yet hardware-confirmed. Fall back to r95/r94/r90/r67.

## 中文

### 實機證據（r95，test-v4 log 2026-12-17 18:56 台北）

- 切 ON 後 10 秒 Windows 枚舉 `VID_1D6B&PID_0106`、status=OK、
  class=WPD；切 OFF 後 9 秒 USB 網路回來。總管仍無裝置。
- daemon 仍零 MTP op（只有 ep0 ENABLE）；Windows 從未送
  GetDeviceInfo。USB 序號仍是 FPVOS-AR9311（r95 換的只是
  DeviceInfo 內序號，Dot 指出那不是 USB 描述符序號）。

### 改了什麼、為什麼改（r96，只換 daemon＋腳本標頭）

- **GetDeviceStatus（0x67）回覆格式修正**：r91–r95 把
  0x2001 放在前兩個 byte、缺 16-bit 長度欄，還補零到
  wLength（36）。正確回覆是 4 bytes `04 00 01 20`
  （Android f_mtp.c，Dot 18:53 指出）。Windows 送 0x67 後
  就停在這裡、沒送 GetDeviceInfo，格式錯誤是最優先嫌疑。
  r96 回正確 4 bytes 並 log ep0 write 結果。
- **MS OS extended-properties 改 ASCII**：FunctionFS 只收
  ASCII、kernel 自行轉 UTF-16（Android adbd 實作）；r95 送
  UTF-16LE＋雙倍長度，DeviceInterfaceGUID 到 Windows 已
  損壞。r96 送 ASCII（名稱長 20、值長 39、dwSize 73），
  GUID 才真的送達。
- 自動測試 v5：PnP 詳細改 PresentOnly，且在相簿 ON 當下
  再抓一次（v4 只在 ON 監看前抓，0106 列是歷史資料，Dot）。
- host 新增測試：GetDeviceStatus bytes、ext-prop ASCII
  長度/內容，daemon 協定測試全過。

### 檔案

- `cx10-install-lou-base-r96.exe`（中文）SHA-256
  `3629cfdecc56f705a76b309d74db072fbb0e5f21b7ce74a805d6a7953ee15e2d`
- `cx10-install-lou-base-r96-en.exe`（English version）SHA-256
  `6327b6c90ad2ce0290cecc281eaf01380bc4eae012c5d85e511474c582c2746a`
- `cx10-usb-gallery-test-v5.exe` SHA-256
  `8f44fbd2d90732d180aa6bfd793a1c0905224b05dd88e40c98224580b5b5a0f2`
- `cx10-usb-gallery-test-v5-en.exe`（English version）SHA-256
  `26023ccf261ce0c13bc4aca272a586bcf0ecd2de9114540694b8cd88d043e18d`
- `.fwu` 21,570,869 bytes，SHA-256
  `4c750cd809a59eed6ca692a1ab18da10726a7e9b41ab2da32eba7f14866b6150`，headroom 187,083
- 交付：`cx10-r96-usb-gallery.zip` 放
  `C:\Users\user\Desktop\DUMP\FPVOS`，解壓雙擊。

### 測試步驟

1. 解壓 zip，刷 `cx10-install-lou-base-r96.exe`，確認開機/按鍵/
   連線（USB 相簿預設 OFF）。
2. 雙擊 `cx10-usb-gallery-test-v5.exe`：90 秒內切 ON，預期
   PID_0106、總管「本機」出現 Ascent Goggles Gallery、只有
   `Gallery`；複製 MP4 播放、試刪應被拒。
3. 工具監看切 OFF：切 OFF，預期 MTP 消失、USB 網路回來。
4. log 傳回；若總管仍無，看 log 裡 GetDeviceStatus reply
   之後有沒有 op 1001（GetDeviceInfo）——有代表已進 session，
   問題在後面；沒有代表 Windows 仍停在 session 前。
   異常退 r95/r94/r90/r67。

## English

### Hardware evidence (r95, test-v4 log 2026-12-17 18:56 Taipei)

ON enumerated `VID_1D6B&PID_0106` status=OK class=WPD in 10 s;
OFF restored the USB network in 9 s; Explorer still showed no
device and the daemon still logged zero MTP ops (only ep0
ENABLE). The USB serial is still FPVOS-AR9311 (r95 changed only
the DeviceInfo serial, as Dot noted).

### What changed and why (r96, daemon + script header only)

- **GetDeviceStatus (0x67) reply fixed**: r91-r95 put 0x2001
  first, omitted the 16-bit length, and zero-padded to wLength
  (36). The correct reply is 4 bytes `04 00 01 20` (Android
  f_mtp.c; Dot 18:53). Windows stopped after 0x67 and never
  sent GetDeviceInfo, so this is the prime suspect. r96 replies
  correctly and logs the ep0 write result.
- **MS OS extended-properties now ASCII**: FunctionFS accepts
  ASCII only and the kernel converts to UTF-16 (Android adbd);
  r95 sent UTF-16LE with doubled lengths, garbling the
  DeviceInterfaceGUID. r96 sends ASCII (name 20, value 39,
  dwSize 73).
- Auto-test v5: PnP detail is PresentOnly and re-captured while
  the gallery is ON (v4 captured only before the ON watch).
- Host tests added for the status bytes and ext-prop encoding.

### Test steps

Unzip in DUMP, flash r96, run test-v5, switch ON within 90 s
(expect PID_0106 + Ascent Goggles Gallery with only `Gallery`,
copy MP4, delete refused), then OFF (network returns), send
log. If Explorer is still empty, check whether op 1001
(GetDeviceInfo) follows the GetDeviceStatus reply in the log.
