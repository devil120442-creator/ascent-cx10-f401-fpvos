# lou-base r103：iPhone USB 相簿（MSC 虛擬唯讀 FAT32）/ iPhone USB gallery

候選版，尚未實機確認。異常退 r102（已實機可用）／r90／r67。
Candidate, not yet hardware-confirmed. Fall back to r102
(hardware-confirmed) / r90 / r67.

## 中文

### 背景與原因

- 2026-12-17 20:11 台北，使用者確認 r102 Windows USB 相簿可以了；
  20:13 問 iPhone 能否支援，說「好 做」。
- iOS 沒有 MTP host，檔案 App 只掛載 USB mass storage 磁碟
  （FAT32/exFAT）。lou-base kernel 沒有 mass-storage gadget
  function（`modules.builtin` 只有 acm/ncm/fs），直接匯出 SD
  block device 又會暴露整張卡，違反「USB 只能讀相簿資料夾」。
- 已先讀 DOT-STATUS（`b66f01b7`，Dot 20:07 核對 Muse
  `d2206f76`）。

### 改了什麼、為什麼改（r103）

runtime/kernel/DTB/MAC 同 r102；只換 gallery daemon＋切換腳本。

1. **新增 MSC daemon 模式（`--msc`，與 MTP 同一支 static
   binary）**。為什麼：分區餘量 185,213 bytes 放不下第二支
   static daemon（gzip 後約 314KB）；合併後只多約 5KB。
   FunctionFS userspace 實作 Bulk-Only Transport＋SCSI
   （INQUIRY/READ CAPACITY/READ/MODE SENSE 等），服務一個
   即時生成的虛擬唯讀 FAT32 磁碟：根目錄只有 `Gallery`
   資料夾，裡面只有白名單錄影檔
   （.mp4/.h265/.telemetry.jsonl，非 symlink 一般檔）。
   檔案資料 sector 直接 pread 真實檔案，卡上其他內容不可定址。
2. **唯讀三重強制**：MODE SENSE 回 write-protect、WRITE 指令
   drain 後回 DATA PROTECT sense、daemon 不以寫入模式開檔。
3. **MTP+MSC composite**：Windows 同時看到 MTP（r102 已證）與
   磁碟；iPhone 忽略 MTP、掛載磁碟。MSC 端點 0x84/0x05，
   與 MTP 的 0x81/0x02/0x83 不衝突。任一 daemon 失敗都
   rollback 回 USB 網路，OFF 永不失敗（r94 規則不變）。
4. **新身分 PID 0x010D／CX10-GALLERY-R103／bcdDevice 0x0103**
   （合法 BCD）。為什麼：避開 Windows 快取的 r102 實例。
5. **自動測試 v12** 接受 PID_010D。

限制（誠實註明）：檔案清單與大小在切 ON 時凍結（錄影中檔案
以切 ON 當下大小為準，OFF/ON 刷新）；FAT32 上限使 ≥4GiB 檔案
不在磁碟出現（MTP 仍可見）；iPhone 需 USB-C 線直連（15 Plus
為 USB-C），檔案 App「瀏覽」出現 CX10GALLERY 磁碟。

### 檔案

- `cx10-install-lou-base-r103.exe`（中文）SHA-256 `126ca2081deb15f80caeb9f3b9cb27d04969cac6ec1a35978dc38bc566974c24`
- `cx10-install-lou-base-r103-en.exe`（English version）SHA-256 `d00ec7c502f9c0f67685c07c52ded9598d41c1e9f4202e93875eba939ec6b064`
- `cx10-usb-gallery-test-v12.exe` SHA-256 `6772432b37239d47709e1288184cdef96d6972bbdc5f822ef506884e96f7b16a`
- `cx10-usb-gallery-test-v12-en.exe`（English version）SHA-256 `30832802f3740113f2bc0c310b2fe1f3edad41ff677df089a598c9be710f0131`
- `.fwu` 21,579,888 bytes，SHA-256 `bbf4ca299e36d35e4c000d2baa153ec9e8022b2fa3301a311705a0a219d9353e`，headroom 178,064
- 交付：`cx10-r103-usb-gallery.zip` 放
  `C:\Users\user\Desktop\DUMP\FPVOS`，解壓雙擊。

### 驗證

- Host：MTP 協定測試 PASS；MSC BOT/SCSI host 測試 PASS
  （INQUIRY、capacity、boot sector、目錄 LFN、白名單隱藏、
  200,000-byte 檔案逐 byte、WRITE 拒絕＋sense、越界 READ
  拒絕）；虛擬 image 經 `file` 辨識為 FAT32（label
  CX10GALLERY）；aarch64 static 建置；安裝器／測試工具
  go vet/test 中英 PASS；打包 CRC/分區上限通過。
- 未實機：iPhone 檔案 App 掛載/複製、Windows composite
  雙裝置、拒刪、OFF 恢復、拔插。

### 測試步驟

1. 解壓 DUMP 裡的 zip，雙擊 `cx10-install-lou-base-r103.exe`
   刷機，確認開機/按鍵/連線（USB 相簿預設 OFF）。
2. iPhone：眼鏡 SYSTEM > USB 相簿切 ON，USB-C 線接 iPhone，
   開「檔案」App > 瀏覽，應出現 CX10GALLERY 磁碟 > Gallery
   只有錄影檔；複製一個 MP4 到 iPhone 播放核對，試刪應失敗。
3. Windows（可選）：雙擊 `cx10-usb-gallery-test-v12.exe`，
   90 秒內切 ON，預期 PID_010D、總管同時有 MTP 裝置與
   CX10GALLERY 磁碟；兩邊都只有 Gallery。
4. 切 OFF 確認 USB 網路回來；拔插重測，log 傳回。
   異常退 r102/r90/r67；nolink-watch v3 分開變因，log 仍待回收。

## English

### Background and cause

2026-12-17 20:11 Taipei: user confirmed r102 Windows USB
gallery works; 20:13 asked for iPhone support. iOS has no MTP
host; Files only mounts USB mass-storage volumes. The kernel
has no mass-storage gadget function (modules.builtin: acm/ncm/fs
only) and exporting the SD block device would expose the whole
card. DOT-STATUS `b66f01b7` (Dot 20:07) read first.

### What changed and why (r103)

Runtime/kernel/DTB/MAC unchanged from r102; gallery daemon +
switch script only.

1. **New MSC daemon mode (`--msc`, same static binary as MTP)**:
   partition headroom cannot hold a second static daemon.
   Userspace FunctionFS Bulk-Only Transport + SCSI serving a
   generated read-only virtual FAT32 volume: root has only
   `Gallery` with whitelisted recordings; file sectors are
   pread from the real files, nothing else is addressable.
2. **Read-only enforced**: MODE SENSE write-protect, WRITE
   drained then DATA PROTECT sense, files never opened writable.
3. **MTP+MSC composite**: Windows sees both, iPhone mounts the
   disk. MSC endpoints 0x84/0x05. Either daemon failing rolls
   back; OFF never fails.
4. **Fresh identity PID 0x010D / CX10-GALLERY-R103 / bcdDevice
   0x0103** (valid BCD).
5. **Auto test v12** accepts PID_010D.

Limits: file list/sizes frozen at switch-ON; files >=4 GiB are
omitted from the FAT32 disk (still on MTP); iPhone needs a
USB-C cable, Files > Browse shows the CX10GALLERY disk.

Host verification: MTP + MSC protocol tests PASS (incl. exact
200,000-byte file read, write refusal), virtual image
identified as FAT32 by `file`, aarch64 build, installer/test
go vet/test zh+en PASS, package limits pass. Not
hardware-confirmed: iPhone mount/copy, Windows composite,
delete refusal, OFF restore, replug.

Test: unzip in DUMP, flash r103; switch USB gallery ON,
connect iPhone by USB-C, Files > Browse > CX10GALLERY >
Gallery, copy an MP4 and play it, delete must fail; optional
Windows test-v12 (PID_010D, both devices, Gallery only);
OFF restores USB network; send log. Fall back r102/r90/r67.
