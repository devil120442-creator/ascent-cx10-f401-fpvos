# lou-base r95：USB 相簿總管無裝置修復 / USB gallery Explorer fix

候選版，尚未實機確認。異常退 r94／r90／r67。
Candidate, not yet hardware-confirmed. Fall back to r94/r90/r67.

## 中文

### 實機證據（r94，test-v3 log 2026-12-17 18:49 台北）

- 切 ON 後 11 秒 Windows 枚舉 `VID_1D6B&PID_0105`、status=OK、
  class=WPD；切 OFF 後 18 秒 USB 網路回來、SSH 可達。r94 的
  OFF 恢復已實機證明。
- 但 /persist 持久 log 顯示 daemon 收到**零個 MTP op**：只有
  ep0 ENABLE 與一次 GetDeviceStatus（0x67），Windows 從未送
  GetDeviceInfo。所以總管無裝置不在 MTP 資料集，而在 WPD
  驅動/shell 根本沒開始 session。
- 相簿 224 個物件，daemon 正常 serving。

### 原因與解法（r95，只換 daemon＋切換腳本）

- 補 MS OS extended properties descriptor（wIndex 5）宣告
  DeviceInterfaceGUID `{6AC27878-A6FA-4155-BA85-F98F491D4F33}`
  （portable device interface，uMTP-Responder 同款）；r91–r94
  只送 extended-compatibility，WPD 綁了驅動卻不進 Explorer。
- 換新 PID 0x0106＋新序號 CX10-GALLERY-R95：r91–r94 共用
  VID/PID/序號，Windows 可能快取失敗的 WPD 裝置實例。
- Android 對齊：EventsSupported 補 4002/4003/4004/4005/4007/
  400C；裝置屬性補 D401 SynchronizationPartner，SetDevicePropValue
  （0x1016）接受 D401/D402 記憶體內設定（不持久、相簿仍唯讀），
  原本回 OpNotSupported 可能中斷 WPD 首次設定；裝置屬性錯誤碼
  改 A802。
- 物件屬性補 DC05/DC0D/DC0E；資料夾 mtime 用相簿目錄時間
  （原 1970）；storage 容量 f_frsize=0 時退 f_bsize 且不回 0。
- 自動測試 v4：接受 PID_0105/0106，另抓 PnP 詳細屬性
  （ProblemCode/Driver/Service/ContainerId）。

### 檔案

- `cx10-install-lou-base-r95.exe`（中文）SHA-256
  `89e79d66066a55d82b2485874d21013f0872e4cdfdbf6c29b51e38885a9d99a9`
- `cx10-install-lou-base-r95-en.exe`（English version）SHA-256
  `772a1300deff5d035f277817ec9b2f83383780c7172f205717658fd3758d1953`
- `cx10-usb-gallery-test-v4.exe` SHA-256
  `41398c8a7c5f1bd2398b28bfbaf8dca85807a7f729fea262b81326962cf66fb1`
- `cx10-usb-gallery-test-v4-en.exe`（English version）SHA-256
  `de6140b326bc5e09d2b00018265a38683cc4ed8fbdf3b071768448b3cc5da8b9`
- `.fwu` 21,570,920 bytes，SHA-256
  `b1df4507678b4713179583079dbbac5d74a4fc1c15fd0d6d96b28249cd2223`，headroom 187,032
- 交付：`cx10-r95-usb-gallery.zip` 放
  `C:\Users\user\Desktop\DUMP\FPVOS`，解壓雙擊。

### 測試步驟

1. 解壓 zip，刷 `cx10-install-lou-base-r95.exe`，確認開機/按鍵/
   連線（USB 相簿預設 OFF）。
2. 雙擊 `cx10-usb-gallery-test-v4.exe`：90 秒內切 ON，預期
   PID_0106、總管「本機」出現 Ascent Goggles Gallery、只有
   `Gallery`；複製 MP4 播放、試刪應被拒。
3. 工具監看切 OFF：切 OFF，預期 MTP 消失、USB 網路回來。
4. log 傳回；若總管仍無，persistent log 的 op 序列＋PnP
   詳細屬性會指出停在哪。異常退 r94/r90/r67。

## English

### Hardware evidence (r94, test-v3 log 2026-12-17 18:49 Taipei)

ON enumerated `VID_1D6B&PID_0105` status=OK class=WPD in 11 s;
OFF restored the USB network + SSH in 18 s (r94 OFF fix proven).
But the persistent log shows the daemon received ZERO MTP ops
(only ep0 ENABLE and one GetDeviceStatus 0x67); Windows never
sent GetDeviceInfo. Explorer absence is before any MTP dataset:
the WPD driver/shell never started a session. 224 objects served.

### Cause and fix (r95, daemon + switch script only)

- Add the MS OS extended-properties descriptor (wIndex 5)
  advertising DeviceInterfaceGUID
  `{6AC27878-A6FA-4155-BA85-F98F491D4F33}` (portable-device
  interface, as uMTP-Responder does); r91-r94 sent only
  extended-compatibility, so WPD bound but never entered Explorer.
- Fresh PID 0x0106 + serial CX10-GALLERY-R95: r91-r94 shared
  VID/PID/serial and Windows may cache the failed WPD instance.
- Android alignment: EventsSupported, D401 SyncPartner,
  SetDevicePropValue (0x1016) accepted in-memory for D401/D402
  (not persisted, gallery stays read-only), device-prop error
  A802, object props DC05/DC0D/DC0E, folder mtime, storage
  capacity fallback.
- Auto-test v4 accepts PID_0105/0106 and dumps PnP detail
  (ProblemCode/Driver/Service/ContainerId).

### Test steps

Unzip in DUMP, flash r95, run test-v4, switch ON within 90 s
(expect PID_0106 + Ascent Goggles Gallery with only `Gallery`,
copy MP4, delete refused), then OFF (network returns), send log.
