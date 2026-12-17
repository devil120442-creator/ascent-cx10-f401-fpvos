# lou-base r107：USB 相簿總管無裝置修復（READ FORMAT CAPACITIES）/ Explorer-no-device fix

候選版，尚未實機確認。異常退 r106／r102（已實機可用）／r90／r67。
Candidate, not yet hardware-confirmed. Fall back to r106 /
r102 (hardware-confirmed) / r90 / r67.

## 中文

### 原因（log 判讀，test-v8 20:53，使用者「一樣」）

- r106 的 ep0 獨立 thread 有效：Windows 枚舉 PID_0110
  composite（MI_00 WPD、MI_01 USBSTOR 都 status=OK），MSC
  GetMaxLUN 回 write=1、INQUIRY 兩次 OK。
- 但 Windows 接著送 READ FORMAT CAPACITIES（0x23，
  xfer=252），daemon 未實作，回 unsupported／invalid opcode
  status=1 residue=252；之後 host 沒再送 REQUEST SENSE／
  READ CAPACITY／READ，Get-Disk/Get-Volume 無 CX10GALLERY，
  總管無裝置。MTP 只收到 4 個 driver probe op
  （1002/1001/9801/1014），shell 沒開 storage。
- 已先讀 DOT-STATUS（`5e7b48ab`，Dot 20:52 核對 Muse
  `5f45ab69`）：pthread_create 失敗只記 WARN 仍寫 ready 會
  假 ON；session/cancel/sense 只用 volatile 無同步。

### 改了什麼、為什麼改（r107）

runtime/kernel/DTB/MAC 同 r106；只換 gallery daemon＋切換腳本。

1. **MSC 實作 READ FORMAT CAPACITIES（0x23）**，照 Linux
   f_mass_storage `do_read_format_capacities` 格式：capacity
   list length 8、一個 Current/Maximum descriptor（總
   blocks、descriptor code 0x02 formatted media、block
   length 512），alloc/xfer 取小、residue 正確。為什麼：
   這是 r106 log 裡磁碟探測停住的那一步。
2. **兩 daemon ep0 thread 建立失敗就 exit、不寫 ready**
   （Dot 20:52）。為什麼：沒有 ep0 thread 就回不了
   GetDeviceStatus/GetMaxLUN，寫 ready 是假 ON。
3. **MSC sense 三欄加 mutex、MTP session/cancel 改 C11
   atomic**（Dot 20:52）。為什麼：ep0 thread 與 bulk loop
   跨執行緒共用狀態，volatile 不保證一致。
4. **新身分 PID 0x0111／CX10-GALLERY-R107／bcdDevice
   0x0107**（合法 BCD），避開 Windows 快取的 r106 composite
   實例；DeviceInfo/INQUIRY 版本字串同步 r107。
5. **自動測試 v16**：接受 PID_0111；registry Device
   Parameters 正則修到 PID_011x（舊版只查 0105–010F，
   r106 的 0110 沒被抓到）。

### 檔案

- `cx10-install-lou-base-r107.exe`（中文）SHA-256 `ef87fadf70d776628991860ed6b3debf59af9986bf7ab35c0a76f662c25dc519`
- `cx10-install-lou-base-r107-en.exe`（English version）SHA-256 `128413f66c89dc1f1bf3debf38048fc3b181248d4f2763e10176a2264ffc1e56`
- `cx10-usb-gallery-test-v16.exe` SHA-256 `0b8a9ea8fcf1e8796b37ab0e2ae67ab618abf784123430b8134dba321159fe0e`
- `cx10-usb-gallery-test-v16-en.exe`（English version）SHA-256 `c3a3e99561694c0a48ef01a3c214afbef08060eecddb79539d50d7c1638aef28`
- `.fwu` 21,604,824 bytes，SHA-256 `ea9dfd6b6a7309b5f06cd69ddf2f579440bb7bcfd115f6f7b3a011efdeca6865`，headroom 153,128
- 交付：`cx10-r107-usb-gallery.zip` 放
  `C:\Users\user\Desktop\DUMP\FPVOS`，解壓雙擊。

### 驗證

- Host：MTP＋MSC 協定測試 PASS（含新 0x23 案例：252
  請求回 12 bytes、CSW residue 240、formatted media
  descriptor）、aarch64 static 建置，安裝器／測試 go
  vet/test 中英 PASS，打包分區上限通過。
- 未實機：總管 MTP+磁碟顯示、複製、拒刪、iPhone 掛載、
  OFF 恢復、拔插。

### 測試步驟

1. 解壓 DUMP zip，雙擊 `cx10-install-lou-base-r107.exe`
   刷機，確認開機/按鍵/連線（USB 相簿預設 OFF）。
2. 雙擊 `cx10-usb-gallery-test-v16.exe`，90 秒內切 ON：
   預期 PID_0111、停在 ON、總管同時有 MTP 與
   CX10GALLERY 磁碟，都只有 `Gallery`；先複製小檔
   （telemetry），再複製 MP4 播放核對，試刪應被拒。
3. iPhone：切 ON 後 USB-C 接 iPhone，「檔案」> 瀏覽 >
   CX10GALLERY > Gallery，複製 MP4 播放，試刪應失敗。
4. 切 OFF 確認 USB 網路回來；拔插重測，log 傳回。
   仍無裝置看 log 依序：CBW op=23 status=0、op=25
   READ CAPACITY、op=28 READ、Disks/Volumes
   CX10GALLERY、MTP op 1004 GetStorageIDs——停在哪一步
   就分開判讀。異常退 r106/r102/r90/r67；nolink-watch v3
   分開變因，log 仍待回收。

## English

### Cause (test-v8 log 20:53; user: still the same)

The r106 ep0 thread worked: Windows enumerated the PID_0110
composite (MI_00 WPD + MI_01 USBSTOR status=OK), MSC
GetMaxLUN replied write=1 and INQUIRY succeeded twice. Then
Windows sent READ FORMAT CAPACITIES (0x23, xfer=252); the
daemon did not implement it and answered invalid opcode
status=1 residue=252. The host never sent REQUEST SENSE /
READ CAPACITY / READ, no CX10GALLERY disk/volume appeared,
Explorer showed no device, and MTP received only the four
WPD driver-probe ops (1002/1001/9801/1014) without the
shell opening storage. DOT-STATUS `5e7b48ab` (Dot 20:52)
read first: pthread_create failure still wrote ready (fake
ON) and session/cancel/sense were volatile-only.

### What changed and why (r107)

Runtime/kernel/DTB/MAC unchanged from r106; daemon + switch
script only.

1. **MSC implements READ FORMAT CAPACITIES (0x23)** exactly
   like Linux f_mass_storage `do_read_format_capacities`:
   capacity list length 8, one Current/Maximum descriptor
   (total blocks, descriptor code 0x02 formatted media,
   block length 512), alloc/xfer clamped, correct residue.
   This is where the r106 disk probe stopped.
2. **Both daemons exit before ready if the ep0 thread
   cannot be created** (Dot 20:52); without it
   GetDeviceStatus/GetMaxLUN go unanswered, so ready would
   be a fake ON.
3. **MSC sense triple under a mutex; MTP session/cancel are
   C11 atomics** (Dot 20:52) for defined cross-thread state.
4. **Fresh identity PID 0x0111 / CX10-GALLERY-R107 /
   bcdDevice 0x0107** (valid BCD); version strings r107.
5. **Auto test v16** accepts PID_0111 and fixes the registry
   Device Parameters pattern to cover PID_011x (0110 was
   missed in the r106 log).

Host MTP+MSC protocol tests PASS (including the new 0x23
case: 252 requested, 12 sent, CSW residue 240), aarch64
build, installer/test go vet/test zh+en PASS, package
limits pass. Not yet on hardware: Explorer MTP+disk, copy,
delete refusal, iPhone mount, OFF restore, replug.

Test: unzip in DUMP, flash r107, run test-v16 and switch ON
within 90 s (expect PID_0111, stays ON, MTP + CX10GALLERY
disk, Gallery only; copy small file then MP4, delete
refused), then iPhone Files > Browse > CX10GALLERY, switch
OFF and confirm the USB network returns, send the log back.
Fall back r106/r102/r90/r67; nolink-watch v3 separate.
