# lou-base r97：USB 相簿新身分 / USB gallery fresh identity

候選版，尚未實機確認。異常退 r96／r95／r94／r90／r67。
Candidate, not yet hardware-confirmed. Fall back to r96/r95/r94/r90/r67.

## 中文

### 實機證據（r96，test-v5 log 2026-12-17 19:05 台北）

- 切 ON 後 10 秒 Windows 枚舉 `VID_1D6B&PID_0106`、status=OK、
  class=WPD（Service=WUDFWpdMtp、ProblemCode=0、wpdmtp.inf
  MTP section）；切 OFF 後 13 秒 USB 網路回來。
- GetDeviceStatus 回覆已正確寫出（`reply 4 bytes write=4
  errno=0`），但 daemon 仍零 MTP op、總管仍無裝置。
- Dot 19:04 核對 r96 的 0x67 修復正確，要求分開記錄
  0x67 寫入結果／首次 GetDeviceInfo／總管複製／唯讀拒刪／
  OFF 後 SSH；本次 log 已證明 0x67 寫入 OK、GetDeviceInfo
  仍未出現。

### 改了什麼、為什麼改（r97，只換 daemon 版本字串＋切換腳本身分）

- **MTP gadget 換全新 USB 身分**：PID 0x0106→0x0107、USB
  序號 FPVOS-AR9311→CX10-GALLERY-R97、bcdDevice→0x0107；
  原序號/bcdDevice 先存檔，切 OFF 時還原，網路 gadget
  身分不變。
- 為什麼：PID 0106 第一次枚舉是在 r95，當時
  DeviceInterfaceGUID ext-prop 是損壞的 UTF-16 編碼。
  Windows 會依 VID/PID/bcdDevice/序號快取 MS OS 描述符
  結果，已看過的裝置不再重查——r96 修好的 GUID 可能
  從未被 Windows 讀到，WPD 驅動綁了卻不註冊裝置介面，
  總管不顯示、也不送 GetDeviceInfo。換從未出現過的身分
  逼 Windows 重新查詢 MS OS 描述符（相容 ID + GUID）。
- 自動測試 v6：接受 PID_0107，ON 當下另抓 registry
  `Enum\USB\VID_1D6B&PID_0107\...\Device Parameters`，
  DeviceInterfaceGUIDs 出現即證明 GUID 真的送達 Windows。
- daemon DeviceInfo 版本/序號同步改 r97。

### 檔案

- `cx10-install-lou-base-r97.exe`（中文）SHA-256
  `de0b8f0f4b1b9fdb4b6c1023398db14262b216119aeee8125417a54aa8f586ac`
- `cx10-install-lou-base-r97-en.exe`（English version）SHA-256
  `c04bbe0e7fe400a14005886db221a32be5717c756f815435d8b23235320e0d3c`
- `cx10-usb-gallery-test-v6.exe` SHA-256
  `2c31b558485db1710a4152ba492a6322d9a824b1d32b99730a19b9cd401fece5`
- `cx10-usb-gallery-test-v6-en.exe`（English version）SHA-256
  `9df489d590a1d324483219b46716e27012940bd294fbce9f771797afffa64c34`
- `.fwu` 21,571,548 bytes，SHA-256
  `b59286d2061a9916864a2e28596fe5d769ae14910f4816cf82ef44e7748def6c`，headroom 186,404
- 交付：`cx10-r97-usb-gallery.zip` 放
  `C:\Users\user\Desktop\DUMP\FPVOS`，解壓雙擊。

### 測試步驟

1. 解壓 zip，刷 `cx10-install-lou-base-r97.exe`，確認開機/按鍵/
   連線（USB 相簿預設 OFF）。
2. 雙擊 `cx10-usb-gallery-test-v6.exe`：90 秒內切 ON，預期
   PID_0107、總管「本機」出現 Ascent Goggles Gallery、只有
   `Gallery`；複製 MP4 播放、試刪應被拒。
3. 工具監看切 OFF：切 OFF，預期 MTP 消失、USB 網路回來
   （序號還原 FPVOS-AR9311）。
4. log 傳回；若總管仍無，看 log 的 Device Parameters 有無
   DeviceInterfaceGUIDs、daemon 有無 op 1001（GetDeviceInfo）
   ——分開判讀 GUID 是否送達與 session 是否開始。
   異常退 r96/r95/r94/r90/r67。

## English

### Hardware evidence (r96, test-v5 log 2026-12-17 19:05 Taipei)

ON enumerated `VID_1D6B&PID_0106` status=OK class=WPD
(WUDFWpdMtp, ProblemCode 0) in 10 s; OFF restored the USB
network in 13 s. The GetDeviceStatus reply now writes
correctly (4 bytes, write=4), yet the daemon still logged
zero MTP ops and Explorer showed no device. Dot (19:04)
verified the r96 0x67 fix and asked for split acceptance
(0x67 write / first GetDeviceInfo / Explorer copy / read-only
/ OFF SSH); this log proves the 0x67 write, GetDeviceInfo
still absent.

### What changed and why (r97, daemon version strings + script identity only)

- **Fresh USB identity for the MTP gadget**: PID
  0x0106→0x0107, USB serial FPVOS-AR9311→CX10-GALLERY-R97,
  bcdDevice→0x0107; originals are saved and restored on OFF
  so the network gadget identity is unchanged.
- Why: PID 0106 first enumerated under r95, whose
  DeviceInterfaceGUID ext-prop was garbled UTF-16. Windows
  caches MS OS descriptor results per VID/PID/bcdDevice/
  serial and does not re-query a seen device, so the fixed
  r96 GUID may never have been read: the WPD driver binds
  but no device interface registers, Explorer shows nothing
  and no GetDeviceInfo is sent. A never-seen identity forces
  a fresh MS OS descriptor query.
- Auto-test v6 accepts PID_0107 and dumps the registry
  Device Parameters while ON; DeviceInterfaceGUIDs there
  proves the GUID reached Windows.
- Daemon DeviceInfo version/serial bumped to r97.

### Test steps

Unzip in DUMP, flash r97, run test-v6, switch ON within 90 s
(expect PID_0107 + Ascent Goggles Gallery with only `Gallery`,
copy MP4, delete refused), then OFF (network returns, serial
restored), send log. If Explorer is still empty, check
DeviceInterfaceGUIDs in the log and whether op 1001
(GetDeviceInfo) appears.
