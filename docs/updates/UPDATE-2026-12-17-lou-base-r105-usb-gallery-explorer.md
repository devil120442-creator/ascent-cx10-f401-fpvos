# lou-base r105：USB 相簿總管無裝置修復（MSC ep0 餓死）/ Explorer-no-device fix

候選版，尚未實機確認。異常退 r104／r102（已實機可用）／r90／r67。
Candidate, not yet hardware-confirmed. Fall back to r104 /
r102 (hardware-confirmed) / r90 / r67.

## 中文

### 原因（log 判讀，test-v8 20:37，使用者 20:39「本機沒出現裝置」）

- Windows 有枚舉 r104 composite：`PID_010E&MI_00` WPD
  「Ascent Goggles Gallery」status=OK、`MI_01` USB Mass
  Storage（USBSTOR）status=OK。不是沒枚舉、不是驅動綁不上。
- MTP daemon 只收到 4 個 driver-probe op（OpenSession／
  GetDeviceInfo／9801／GetDevicePropDesc D402），沒有
  GetStorageIDs——Explorer shell 沒開 WPD 裝置。
- MSC daemon 整段 ON 沒有任何 ep0 event log；ENABLE 與
  GetMaxLUN SETUP 只在切 OFF 後才被讀到，GetMaxLUN 回覆
  `write=-1`（host 已離開）。daemon 卡在 blocking 的
  31-byte CBW `read_all`，ep0 沒人服務，GetMaxLUN 沒回，
  USBSTOR 沒開始 SCSI，磁碟沒出現。
- 已先讀 DOT-STATUS（`e935339a`，Dot 20:18 核對 Muse
  `2712d363`，r103 審查）；無更新條目。

### 改了什麼、為什麼改（r105）

runtime/kernel/DTB/MAC 同 r104；只換 gallery daemon＋切換腳本。

1. **MSC CBW 改 non-blocking 組裝**：bulk OUT 設
   O_NONBLOCK，CBW 跨 poll 迭代組裝，每輪先排空全部
   ep0 事件。為什麼：blocking read 饿死 ep0 是上面根因；
   GetMaxLUN/BOT reset 必須即時回。
2. **逐 CBW log**（READ 取樣：前 20＋每 1000）＋ep0
   回覆附 errno＋bulk OUT revents 變化 log。為什麼：
   r104 無 SCSI 證據可判讀；下次 log 直接分開
   GetMaxLUN／INQUIRY／掛載各停在哪。
3. **新身分 PID 0x010F／CX10-GALLERY-R105／bcdDevice
   0x0105**（合法 BCD），避開 Windows 快取的 r104
   composite 實例。
4. **自動測試 v14**：接受 PID_010F，registry 查當次
   PID（舊版只查 0105–0108 歷史），ON 當下加
   Get-Disk／Get-Volume dump，分開「沒磁碟」與
   「有磁碟沒磁碟區/磁碟機代號」。

### 檔案

- `cx10-install-lou-base-r105.exe`（中文）SHA-256 `ce101ce9e710472a91ffee1f8d871a8ee36d38709c5c8308e05755c7c2efb303`
- `cx10-install-lou-base-r105-en.exe`（English version）SHA-256 `9793de264e750750d912e6bdae2176a5c6ac85f605cf1ac0d695ed8f93ecc2a3`
- `cx10-usb-gallery-test-v14.exe` SHA-256 `32dd33585cfc22995ec15c50ba5cd2e88901867499c84f3aa4dcaedc04907546`
- `cx10-usb-gallery-test-v14-en.exe`（English version）SHA-256 `c40a19a8d2b5270a3dd4de151302899d2559546e43a9ebf9dbc4405aac816dc5`
- `.fwu` 21,581,080 bytes，SHA-256 `b79e3975ea5668a0559ba8c607f95750dfb05b8d060f30976edf08f8d5010f84`，headroom 176,872
- 交付：`cx10-r105-usb-gallery.zip` 放
  `C:\Users\user\Desktop\DUMP\FPVOS`，解壓雙擊。

### 驗證

- Host：MTP＋MSC 協定測試 PASS，aarch64 static 建置，
  安裝器／測試 go vet/test 中英 PASS，打包分區上限通過。
- 未實機：總管 MTP+磁碟顯示、複製、拒刪、iPhone 掛載、
  OFF 恢復、拔插。

### 測試步驟

1. 解壓 DUMP zip，雙擊 `cx10-install-lou-base-r105.exe`
   刷機（USB 相簿預設 OFF）。
2. 雙擊 `cx10-usb-gallery-test-v14.exe`，90 秒內切 ON：
   預期 PID_010F、停在 ON、總管同時有 MTP 與
   CX10GALLERY 磁碟，都只有 `Gallery`；先複製小檔
   （telemetry），再複製 MP4 播放核對，試刪應被拒。
3. iPhone：切 ON 後 USB-C 接 iPhone，「檔案」> 瀏覽 >
   CX10GALLERY > Gallery，複製 MP4 播放，試刪應失敗。
4. 切 OFF 確認 USB 網路回來；拔插重測，log 傳回。
   仍無裝置看 log：GetMaxLUN reply write=1＋CBW op=12
   有無出現、Disks/Volumes 有無 CX10GALLERY。
   異常退 r104/r102/r90/r67；nolink-watch v3 分開變因。

## English

### Cause (test-v8 log 20:37; user 20:39 "no device in This PC")

Windows enumerated the r104 composite fine: MI_00 WPD and
MI_01 USBSTOR both status=OK. But the MTP daemon saw only 4
driver-probe ops (no GetStorageIDs, Explorer shell never
opened it) and the MSC daemon logged no ep0 event during ON
-- ENABLE and the GetMaxLUN SETUP were only drained after
switch OFF, GetMaxLUN reply write=-1 (host already gone).
The blocking 31-byte CBW read_all starved ep0, GetMaxLUN
went unanswered, USBSTOR never issued SCSI, no disk.
DOT-STATUS `e935339a` (Dot 20:18) read first; nothing newer.

### What changed and why (r105)

Runtime/kernel/DTB/MAC unchanged from r104; daemon + switch
script only.

1. **Non-blocking CBW assembly** (bulk OUT O_NONBLOCK, CBW
   assembled across poll iterations, all queued ep0 events
   drained first every iteration) so GetMaxLUN/BOT reset are
   answered immediately.
2. **Per-CBW logging** (READ sampled) + ep0 reply errno +
   bulk OUT revents changes, so the next log separates
   GetMaxLUN / INQUIRY / mount stalls.
3. **Fresh identity PID 0x010F / CX10-GALLERY-R105 /
   bcdDevice 0x0105** (valid BCD), avoiding the cached r104
   composite instance.
4. **Auto test v14**: accepts PID_010F, registry query covers
   the current PID (was 0105-0108 history only), adds
   Get-Disk/Get-Volume dump while ON.

Host MTP+MSC protocol tests PASS, aarch64 build, installer/
test go vet/test zh+en PASS, package limits pass. Not yet on
hardware: Explorer MTP+disk, copy, delete refusal, iPhone
mount, OFF restore, replug.

Test: unzip in DUMP, flash r105, run test-v14 and switch ON
within 90 s (expect PID_010F, stays ON, MTP + CX10GALLERY
disk, Gallery only; copy small file then MP4, delete
refused), then iPhone Files > Browse > CX10GALLERY, switch
OFF and confirm the USB network returns, send the log back.
Fall back r104/r102/r90/r67; nolink-watch v3 separate.
