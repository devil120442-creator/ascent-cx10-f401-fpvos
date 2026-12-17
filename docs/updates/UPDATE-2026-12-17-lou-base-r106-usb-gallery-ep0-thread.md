# lou-base r106：USB 相簿總管無裝置修復（ep0 獨立 thread）/ Explorer-no-device fix

候選版，尚未實機確認。異常退 r105／r102（已實機可用）／r90／r67。
Candidate, not yet hardware-confirmed. Fall back to r105 /
r102 (hardware-confirmed) / r90 / r67.

## 中文

### 原因（log 判讀，test-v8 20:46，使用者「還是沒有」）

- Windows 有枚舉 r105 composite：`PID_010F&MI_00` WPD、
  `MI_01` USBSTOR 都 status=OK，MI_00 registry 已有
  DeviceInterfaceGUID。不是沒枚舉、不是驅動綁不上。
- 但總管無裝置、Get-Disk/Get-Volume 無 CX10GALLERY。
  MTP daemon 整段 ON 零 op、連 ep0 BIND/ENABLE 都沒讀到
  （ENABLE 只在切 OFF 後出現）；MSC daemon 有讀到
  BIND/ENABLE，卻從未收到 GetMaxLUN SETUP 或 CBW。
- MSC log 有 `bulk OUT revents=1 have=0`（bind 前）：
  FunctionFS bulk OUT 在 enable 前就 poll 可讀。MTP daemon
  是 blocking bulk read，假 POLLIN 後卡住整段 ON，ep0
  （GetDeviceStatus）沒人服務，WPD 不送 bulk op。
- 已先讀 DOT-STATUS（`7b973d86`，Dot 20:45 核對 Muse
  `5b093f4b`）：O_NONBLOCK 不保證 FunctionFS 同步 read
  不在 kernel 等待，ep0 要獨立處理——r106 照此做，
  不再只換 PID 碰運氣。

### 改了什麼、為什麼改（r106）

runtime/kernel/DTB/MAC 同 r105；只換 gallery daemon＋切換腳本。

1. **兩 daemon 都加獨立 ep0 thread**：控制請求
   （GetDeviceStatus／GetMaxLUN／BOT reset／Cancel）由專屬
   thread 即時回，bulk 迴圈不再碰 ep0。為什麼：bulk read
   在 kernel 等待時不能餓死控制通道（Dot 20:45）。
2. **MTP bulk OUT 改 O_NONBLOCK**＋容器組裝遇 EAGAIN
   poll 等待、HUP/ERR 判 host gone。為什麼：r105 假
   POLLIN 後 blocking read 卡死整段 ON。
3. **fcntl 結果檢查＋WARN log**（Dot 指出 r105 未檢查
   fcntl 回傳值）。
4. **新身分 PID 0x0110／CX10-GALLERY-R106／bcdDevice
   0x0106**（合法 BCD），避開 Windows 快取的 r105
   composite 實例；DeviceInfo/INQUIRY 版本字串同步 r106
   （原 stale r104）。
5. **自動測試 v15**：接受 PID_0110。

### 檔案

- `cx10-install-lou-base-r106.exe`（中文）SHA-256 `6a2cfacc4288f75e36deba2b63da207248c4f287f24ff8efc899b00c6d7d5fde`
- `cx10-install-lou-base-r106-en.exe`（English version）SHA-256 `d9efc6b0a26d7ef20bca8abaa5a211822ab1fde3bdd030cd8c7d0e3e9fbde7bb`
- `cx10-usb-gallery-test-v15.exe` SHA-256 `f11acc37dcf693ea3fcd9c9c760ddf71b4600c49906a3feab69ada1d00cfd309`
- `cx10-usb-gallery-test-v15-en.exe`（English version）SHA-256 `18002c6391266f4119f39bd3c45cbbf61245eeb4ce231730dd2e2b8308f42e36`
- `.fwu` 21,604,348 bytes，SHA-256 `2784cc03e158945f5aaec41dd46999b57c2dd1204b142e08d3a82adc6dc4e489`，headroom 153,604
- 交付：`cx10-r106-usb-gallery.zip` 放
  `C:\Users\user\Desktop\DUMP\FPVOS`，解壓雙擊。

### 驗證

- Host：MTP＋MSC 協定測試 PASS，aarch64 static 建置，
  安裝器／測試 go vet/test 中英 PASS，打包分區上限通過。
- 未實機：總管 MTP+磁碟顯示、複製、拒刪、iPhone 掛載、
  OFF 恢復、拔插。

### 測試步驟

1. 解壓 DUMP zip，雙擊 `cx10-install-lou-base-r106.exe`
   刷機（USB 相簿預設 OFF）。
2. 雙擊 `cx10-usb-gallery-test-v15.exe`，90 秒內切 ON：
   預期 PID_0110、停在 ON、總管同時有 MTP 與
   CX10GALLERY 磁碟，都只有 `Gallery`；先複製小檔
   （telemetry），再複製 MP4 播放核對，試刪應被拒。
3. iPhone：切 ON 後 USB-C 接 iPhone，「檔案」> 瀏覽 >
   CX10GALLERY > Gallery，複製 MP4 播放，試刪應失敗。
4. 切 OFF 確認 USB 網路回來；拔插重測，log 傳回。
   仍無裝置看 log 依序：MTP ep0 ENABLE/GetDeviceStatus
   reply、op 1001、MSC GetMaxLUN write=1、CBW op=12、
   Disks/Volumes CX10GALLERY——停在哪一步就分開判讀。
   異常退 r105/r102/r90/r67；nolink-watch v3 分開變因。

## English

### Cause (test-v8 log 20:46; user: still no device)

Windows enumerated the r105 composite fine (MI_00 WPD and
MI_01 USBSTOR status=OK, DeviceInterfaceGUID registered),
yet Explorer showed no device and no CX10GALLERY disk/volume.
The MTP daemon logged zero ops and never even drained ep0
BIND/ENABLE during ON (ENABLE appeared only at switch OFF);
the MSC daemon drained BIND/ENABLE but never received a
GetMaxLUN SETUP or CBW. MSC logged bulk OUT revents=1 have=0
before bind: FunctionFS bulk OUT polls readable before
enable, so the MTP daemon's blocking bulk read hung for the
whole ON period and ep0 (GetDeviceStatus) went unserviced.
DOT-STATUS `7b973d86` (Dot 20:45) read first: O_NONBLOCK does
not guarantee FunctionFS synchronous reads never wait in the
kernel; ep0 needs independent handling.

### What changed and why (r106)

Runtime/kernel/DTB/MAC unchanged from r105; daemon + switch
script only.

1. **Dedicated ep0 thread in both daemons** so control
   requests (GetDeviceStatus/GetMaxLUN/BOT reset/Cancel) are
   answered even while a bulk read waits in the kernel.
2. **MTP bulk OUT O_NONBLOCK** with EAGAIN poll-wait and
   HUP/ERR host-gone detection (r105 hung on spurious POLLIN).
3. **fcntl result checked** with WARN log (Dot noted r105
   ignored it).
4. **Fresh identity PID 0x0110 / CX10-GALLERY-R106 /
   bcdDevice 0x0106** (valid BCD); DeviceInfo/INQUIRY version
   strings updated to r106 (were stale r104).
5. **Auto test v15** accepts PID_0110.

Host MTP+MSC protocol tests PASS, aarch64 build, installer/
test go vet/test zh+en PASS, package limits pass. Not yet on
hardware: Explorer MTP+disk, copy, delete refusal, iPhone
mount, OFF restore, replug.

Test: unzip in DUMP, flash r106, run test-v15 and switch ON
within 90 s (expect PID_0110, stays ON, MTP + CX10GALLERY
disk, Gallery only; copy small file then MP4, delete
refused), then iPhone Files > Browse > CX10GALLERY, switch
OFF and confirm the USB network returns, send the log back.
Fall back r105/r102/r90/r67; nolink-watch v3 separate.
