# lou-base r109：USB 相簿 Pad 5 仍無磁碟修復候選（FAT32 cluster 8KiB＋watcher suspended）/ Pad 5 disk fix candidate

候選版，尚未實機確認。異常退 r108（重插已修）／r107
（iPhone/Windows 已確認）／r102／r90／r67。
Candidate, not yet hardware-confirmed. Fall back to r108
(replug fixed) / r107 (iPhone/Windows confirmed) / r102 /
r90 / r67.

## 中文

### 原因（事實判讀）

- 使用者 2026-12-17 21:34 回報：r108 重插已修復，
  Xiaomi Pad 5 依然無法（沒有磁碟）。所以 r108 的 MBR
  分割表不是 Pad 無磁碟的（唯一）原因。
- 已先讀 DOT-STATUS（`be03038b`，Dot 21:28 核對 Muse
  `35c83cfe`）：Pad 若還不見磁碟，先區分未枚舉、未讀
  LBA 0／2048、已讀但未掛載，不必再盲換分割格式；
  watcher 把所有非 configured 當失聯，手機鎖屏
  suspended 時可能重置原本能恢復的連線；MTP reset
  旗標建議 atomic_exchange 一次取清。本輪照此做。
- 下一個 Android 專屬變因：FAT32 cluster 幾何。
  r103–r108 用 128 sectors/cluster（64 KiB，FAT32
  上限，為了 FAT 小）；Windows/iOS 容忍，但 Android
  vold 掛載 public volume 前先跑 `fsck_msdos -p -f`，
  再 kernel vfat + FUSE sdcardfs，路徑比兩者嚴。
  8 KiB（16 sectors/cluster）是此容量 mkfs.vfat 的
  常規幾何。

### 改了什麼、為什麼改（r109）

runtime/kernel/DTB/MAC 同 r108；只換 gallery daemon＋
切換腳本。

1. **FAT32 cluster 64 KiB → 8 KiB**（SPC 128→16）。
   為什麼：見上；其餘佈局不變（MBR partition 1
   type 0x0C 起始 2048、hidden=2048、唯讀白名單）。
2. **watcher 不重置 suspended**，並記錄 UDC state
   轉換。為什麼：suspended＝主機在線但睡著（鎖屏/
   autosuspend），重置可能打斷恢復或 Android 掛載
   進行中的連線（Dot 21:28）。重插修復路徑不變。
3. **MTP host-reset 旗標 atomic_exchange 取清**。
   為什麼：快速重插時讀後另寫 false 可能覆蓋新事件
   （Dot 21:28）。
4. **MSC 記錄前 200 筆 CBW**（全部 op，READ 含
   LBA；舊版只記前 60 筆 READ）。為什麼：Pad 仍
   無磁碟時，log 分開判讀停在 INQUIRY/容量/MBR
   (lba=0)/分割 boot(lba=2048)/FAT 目錄哪一步。
5. **新身分 PID 0x0113／CX10-GALLERY-R109／
   bcdDevice 0x0109**（合法 BCD），避開主機快取的
   r108 composite 實例；版本字串同步 r109。
6. **自動測試 v18**：接受 PID_0113，另抓 MSC-OPS
   段（MSC CBW＋watcher 行），log 檔名改 v18
   （舊版誤寫 v8）。

### 檔案

- `cx10-install-lou-base-r109.exe`（中文）SHA-256 `9bf16f4d533a2622d14879fffa4da665cfc1e46d95273e1044d77b6c01040894`
- `cx10-install-lou-base-r109-en.exe`（English version）SHA-256 `86aefd0ef5999aee5e343d596a698dd55a62cd999cc23fca5c5f5c3decbc2b27`
- `cx10-usb-gallery-test-v18.exe` SHA-256 `e4eaf948c055c2faffdead3de88760285a45110c226058a114e34419448202b4`
- `cx10-usb-gallery-test-v18-en.exe`（English version）SHA-256 `3acad953374e1964a7bba8d231602ca3e3827a63f81e1a770ef618887c0eb595`
- `.fwu` 21,606,561 bytes，SHA-256 `fa77b286b81e398378e6b90afc8b0a86b5aac62a81d3e494f2b625cb01d79b80`，headroom 151,391
- 交付：`cx10-r109-usb-gallery.zip` 放
  `C:\Users\user\Desktop\DUMP\FPVOS`，解壓雙擊。

### 驗證

- Host：MTP＋MSC 協定測試 PASS（含新 8 KiB cluster
  檢查、MBR/分割 offset、白名單隱藏、WRITE 拒絕、
  UNIT ATTENTION）、aarch64 static 建置、安裝器／
  測試 go vet/test 中英 PASS、打包分區上限通過。
- 未實機：Pad 5 掛載/複製、Windows/iPhone 回歸、
  ON 拔插、拒刪、OFF 恢復。

### 測試步驟

1. 解壓 DUMP zip，雙擊 `cx10-install-lou-base-r109.exe`
   刷機，確認開機/按鍵/連線（USB 相簿預設 OFF）。
2. Pad 5（重點）：SYSTEM > USB 相簿切 ON，USB-C 接
   Pad 5，等 60 秒，「檔案」app / 設定 > 儲存空間
   看 CX10GALLERY；進 Gallery 複製 MP4 播放核對，
   試刪應被拒。
3. 不論 Pad 有無磁碟：切 OFF 接電腦，雙擊
   `cx10-usb-gallery-test-v18.exe` 先抓 log（MSC-OPS
   段含 Pad 嘗試紀錄），90 秒內切 ON 做 Windows
   回歸（PID_0113、MTP＋CX10GALLERY、只有 Gallery、
   複製小檔+MP4、試刪被拒），log 傳回。
4. iPhone 回歸＋保持 ON 拔插 Windows/iPhone/Pad
   各一次，應直接識別（確認 r108 重插修復沒退步）。
5. 切 OFF 確認 USB 網路回來。Pad 仍無磁碟看 log
   MSC-OPS：無 CBW＝未枚舉；有 INQUIRY 無 lba=0＝
   未讀 MBR；lba=0 無 2048＝未讀分割；讀到 FAT/
   目錄仍無＝已讀未掛載（vold/fsck 層）。
   異常退 r108/r107/r102/r90/r67；nolink-watch v3
   分開變因，不要同輪測。

## English

### Cause

User report 2026-12-17 21:34 Taipei: r108 replug is
fixed, but the Xiaomi Pad 5 still shows no disk, so the
MBR partition table was not (the only) cause. DOT-STATUS
`be03038b` (Dot 21:28, checked Muse `35c83cfe`) read
first: distinguish not-enumerated / LBA 0-2048 not read /
read-but-not-mounted instead of blind-changing partition
format; the watcher treats every non-configured state as
lost, so a lock-screen suspended host may get reset;
take the MTP reset flag with atomic_exchange. Next
Android-specific variable: FAT32 cluster geometry.
r103-r108 used 128 sectors/cluster (64 KiB, the FAT32
maximum); Windows/iOS tolerate it, but Android vold runs
`fsck_msdos -p -f` before kernel vfat + FUSE, a stricter
path. 8 KiB (16 sectors/cluster) is conventional
mkfs.vfat geometry for this size.

### What changed and why (r109)

Runtime/kernel/DTB/MAC unchanged from r108; daemon +
switch script only.

1. **FAT32 cluster 64 KiB -> 8 KiB** (SPC 128 -> 16);
   layout otherwise unchanged (MBR type 0x0C at 2048,
   hidden=2048, read-only whitelist).
2. **Watcher no longer resets a suspended host** and
   logs UDC state transitions (Dot 21:28); replug path
   unchanged.
3. **MTP host-reset flag via atomic_exchange** so a
   reset queued during the clear is not overwritten.
4. **MSC logs the first 200 CBWs** (all ops, READ LBA)
   so a Pad log shows where the host stopped.
5. **Fresh identity PID 0x0113 / CX10-GALLERY-R109 /
   bcdDevice 0x0109** (valid BCD); version strings r109.
6. **Auto test v18** accepts PID_0113, fetches an
   MSC-OPS section, log filename fixed to v18.

Host MTP+MSC protocol tests PASS (new 8 KiB cluster
check, MBR/partition offset, whitelist, WRITE refusal,
UNIT ATTENTION), aarch64 build, installer/test go
vet/test zh+en PASS, package limits pass. Not yet on
hardware: Pad 5 mount/copy, Windows/iPhone regression,
ON-state replug, delete refusal, OFF restore.

Test: unzip in DUMP, flash r109, switch USB gallery ON
and connect the Pad 5 for 60 s (Files app / Settings >
Storage should show CX10GALLERY; copy an MP4, delete
refused); either way switch OFF, connect the PC and run
test-v18 to capture the MSC-OPS log of the Pad attempt,
then ON within 90 s for the Windows regression
(PID_0113, MTP + CX10GALLERY, copy, delete refused);
iPhone regression and ON-state replug on each host;
switch OFF and confirm the USB network returns, send
the log back. Fall back r108/r107/r102/r90/r67;
nolink-watch v3 separate.
