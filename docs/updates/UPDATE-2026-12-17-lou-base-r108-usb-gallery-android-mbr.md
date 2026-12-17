# lou-base r108：USB 相簿 Android 無磁碟＋重插無法識別修復（MBR 分割表＋watcher）/ Android-no-disk + replug fix

候選版，尚未實機確認。異常退 r107（iPhone/Windows 已確認）／
r102／r90／r67。
Candidate, not yet hardware-confirmed. Fall back to r107
(iPhone/Windows confirmed) / r102 / r90 / r67.

## 中文

### 原因（事實判讀）

- 使用者 2026-12-17 21:21 回報：r107 iPhone 跟電腦都正常，
  Xiaomi Pad 5（21051182G Android 13）沒有出現磁碟。
- 使用者 21:25/21:26 補充：r107 重插後電腦及 iPhone 無法
  識別，但切 OFF 再 ON 就可識別。判讀：ON 狀態拔插後
  gadget/daemon 未自行恢復枚舉/session，OFF→ON 重建
  bind+daemon 才恢復。查：DWC2 gadget 斷線後不自行重新
  枚舉是 r81–r84 已知問題，S41 replug watchdog 修 NCM
  但在 gallery ON（marker 存在）時明確跳過，ON 重插沒人
  rebind；daemon 方面 MTP ep0 DISABLE/UNBIND 只記 log
  不清 session/pushback/cancel、serve 還 poll ep0 且 bulk
  HUP 忙碌自旋，MSC 拔插後不回 UNIT ATTENTION。
- 查 r107 MSC 原始碼：虛擬磁碟是 superfloppy——FAT32 boot
  sector 直接在 LBA 0、BPB hidden sectors=0、沒有分割表。
  Windows 與 iOS 都掛載 superfloppy；Android vold 則是掃
  分割表（sgdisk）建 public volume，認 MBR type
  0x06/0x0B/0x0C/0x0E；無分割表的磁碟只剩 blkid 整碟
  fallback，廠商（Xiaomi）vold 可能不走或探測失敗，於是
  不建 volume、檔案 app 看不到磁碟。
- 其他方向已查：START STOP UNIT、PREVENT ALLOW MEDIUM
  REMOVAL、SYNCHRONIZE CACHE、VERIFY、MODE SENSE WP、
  READ FORMAT CAPACITIES、removable INQUIRY 都已實作；
  composite 介面順序 MTP 在前、MSC 在後（Windows/iPhone
  正常）。本輪只改分割表這一個變因（加身分與 log），
  若 Pad 仍無磁碟，log 的 READ LBA 能判讀停在哪一步。
- 已先讀 DOT-STATUS（`2f9b0072`，Dot 21:00 核對 Muse
  `29bc07da`）：內容為 r107 的 0x23 判讀，無 r108 相關
  新事項。

### 改了什麼、為什麼改（r108）

runtime/kernel/DTB/MAC 同 r107；只換 gallery daemon＋切換腳本。

1. **MSC 虛擬磁碟改標準隨身碟佈局**：LBA 0 是 MBR，
   partition 1 type 0x0C（W95 FAT32 LBA，Android vold 認的
   型別）、起始 sector 2048（1MiB 對齊，同 vold
   partitionPublic 慣例）、涵蓋整個 FAT32 volume；FAT32
   整體位移 2048 sectors，BPB hidden sectors=2048、total
   sectors 為 volume 大小；READ CAPACITY / READ FORMAT
   CAPACITIES 回報整顆磁碟（2048+volume）。為什麼：
   Android vold 要分割表才建 volume；Windows/iPhone 對
   MBR 一樣接受，不破壞已確認的兩端。
2. **READ CBW log 加 LBA/blocks，前 60 筆 READ 都記**
   （舊版只記前 20 筆且無 LBA）。為什麼：Pad 若仍無磁碟，
   log 能分開判讀是沒讀 MBR（lba=0）、讀了 MBR 沒讀分割
   boot sector（lba=2048）、還是讀到 FAT/目錄後放棄。
3. **新身分 PID 0x0112／CX10-GALLERY-R108／bcdDevice
   0x0108**（合法 BCD），避開主機快取的 r107 composite
   實例；DeviceInfo/INQUIRY 版本字串同步 r108。
4. **重插自動識別（gallery watcher）**：start() 成功後啟
   背景 watcher，ON 期間每秒看 UDC state；未 configured
   滿 4 秒就交替 soft_connect disconnect/connect 與完整
   UDC rebind（unbind→bind），間隔至少 8 秒讓主機枚舉；
   daemon 不重啟（FunctionFS 描述符保留）。OFF/clean 時
   先殺 watcher。為什麼：S41 在 gallery ON 跳過，ON 重插
   需要有人重觸發枚舉，目標不需手動 OFF→ON。
5. **daemon session reset**：MTP ep0 DISABLE/UNBIND/
   DeviceReset 排程 bulk loop 全清 session/pushback/
   cancel，serve 不再 poll ep0（ep0 thread 專屬）、bulk
   HUP 加 100ms 不忙碌自旋；MSC DISABLE/UNBIND 後下一個
   非 INQUIRY 命令回 UNIT ATTENTION（06/28/00）讓主機
   重新探測容量/媒體。為什麼：舊 session 殘留會讓重插
   後的主機探測對不上。
6. **自動測試 v17**：接受 PID_0112。

### 檔案

- `cx10-install-lou-base-r108.exe`（中文）SHA-256 `fb8c0d2c948780485d73bd77bb826be51063b5fb1ade5c4af0986786c10984c7`
- `cx10-install-lou-base-r108-en.exe`（English version）SHA-256 `8dfc871afe0e5275aab1085276e561f921a97e6e36b95a42848b449ac60b4a08`
- `cx10-usb-gallery-test-v17.exe` SHA-256 `9bdeda2f0f4fcc2318e36b46e176257dfd0fec2a5eb5ca067a52eb6e9d221a44`
- `cx10-usb-gallery-test-v17-en.exe`（English version）SHA-256 `b1ebb1f2dff69ff908bb666d1d0ba1ae5ef43a4a03f879f04c383d8802d92735`
- `.fwu` 21,606,217 bytes，SHA-256 `a729aeb04e4c26617cb0ee5c2f4932cb82320199bf259312c5c53381bf168331`，headroom 151,735
- 交付：`cx10-r108-usb-gallery.zip` 放
  `C:\Users\user\Desktop\DUMP\FPVOS`，解壓雙擊。

### 驗證

- Host：MTP＋MSC 協定測試 PASS（含新案例：MBR partition1
  type 0x0C 起始 2048、分割 boot sector hidden=2048、
  partition offset 讀 root/LFN/檔案 bytes、白名單隱藏、
  WRITE 拒絕含寫 MBR、容量回報整碟、replug UNIT
  ATTENTION 案例）、dump image 外部
  解析 MBR/BPB/root label PASS、aarch64 static 建置，
  安裝器／測試 go vet/test 中英 PASS，打包分區上限通過。
- 未實機：Pad 5 掛載/複製、ON 狀態拔插自動識別、
  Windows/iPhone 回歸、拒刪、OFF 恢復。

### 測試步驟

1. 解壓 DUMP zip，雙擊 `cx10-install-lou-base-r108.exe`
   刷機，確認開機/按鍵/連線（USB 相簿預設 OFF）。
2. Pad 5：SYSTEM > USB 相簿切 ON，USB-C 接 Pad 5，開
   「檔案」app / 設定 > 儲存空間看 CX10GALLERY；進
   Gallery 複製 MP4 到 Pad 播放核對，試刪應被拒。
3. 電腦回歸：雙擊 `cx10-usb-gallery-test-v17.exe`，90 秒內
   切 ON：預期 PID_0112、停在 ON、總管 MTP 與
   CX10GALLERY 磁碟都在、只有 Gallery；複製小檔再複製
   MP4，試刪應被拒。iPhone 回歸：「檔案」> 瀏覽 >
   CX10GALLERY > Gallery 複製 MP4。
4. 重插（重點）：保持 ON，拔 USB 等 5 秒再插回 Windows /
   iPhone / Pad 各一次，應約 15 秒內直接識別、不需
   OFF→ON；再試 OFF→ON 重切正常。
5. 切 OFF 確認 USB 網路回來，log 傳回。Pad 仍
   無磁碟看眼鏡 log MSC CBW 依序：op=28 lba=0（MBR）、
   lba=2048（分割 boot）、之後 FAT/目錄 LBA——停在哪一步
   就分開判讀；重插仍失敗看 gallery watcher 行（soft
   reconnect / UDC rebind 次數）與 ep0 DISABLE/ENABLE。
   異常退 r107/r102/r90/r67；nolink-watch v3 分開變因，
   不要同輪測。

## English

### Cause

User report 2026-12-17 21:21 Taipei: r107 works on iPhone
and Windows, but the Xiaomi Pad 5 (21051182G, Android 13)
shows no disk. 21:25/21:26: after replug, Windows/iPhone no
longer recognise it until OFF->ON rebuilds bind+daemons.
The DWC2 gadget does not re-enumerate alone after disconnect
(known since r81-r84) and the S41 watchdog skips gallery ON,
so nothing rebinds on ON-state replug; MTP ep0 DISABLE/UNBIND
only logged (stale session/pushback/cancel, ep0 polled by
serve, bulk-HUP busy-spin) and MSC sent no UNIT ATTENTION. The r107 MSC volume is a superfloppy: FAT32
boot sector at LBA 0, hidden sectors 0, no partition table.
Windows/iOS mount superfloppies; Android vold builds public
volumes from the partition table (sgdisk scan, MBR types
0x06/0x0B/0x0C/0x0E), and an unpartitioned disk only gets a
blkid whole-disk fallback that vendor vold may not take, so
no volume is created. Other directions checked: START STOP
UNIT, PREVENT ALLOW MEDIUM REMOVAL, SYNCHRONIZE CACHE,
VERIFY, MODE SENSE WP, READ FORMAT CAPACITIES and removable
INQUIRY are already implemented; interface order is MTP then
MSC (fine on Windows/iPhone). This round changes only the
partition layout (plus identity/log). DOT-STATUS `2f9b0072`
(Dot 21:00, checked Muse `29bc07da`) read first; it covers
r107 only.

### What changed and why (r108)

Runtime/kernel/DTB/MAC unchanged from r107; daemon + switch
script only.

1. **Standard USB-stick layout**: MBR at LBA 0, partition 1
   type 0x0C (W95 FAT32 LBA) starting at sector 2048 (1 MiB
   aligned, like vold partitionPublic), FAT32 volume shifted
   by that offset, BPB hidden sectors 2048, READ CAPACITY /
   READ FORMAT CAPACITIES report the whole disk. Android
   vold needs the partition table; Windows/iPhone accept
   MBR equally.
2. **READ CBW log carries LBA/blocks, first 60 READs
   logged**, so an Android log shows whether it read the
   MBR (lba=0), the partition boot sector (lba=2048), or
   stopped later.
3. **Fresh identity PID 0x0112 / CX10-GALLERY-R108 /
   bcdDevice 0x0108** (valid BCD); version strings r108.
4. **Replug auto-recognition (gallery watcher)**: while ON,
   poll UDC state each second; if not configured for >=4 s,
   alternate soft_connect disconnect/connect and full UDC
   rebind, at least 8 s apart; daemons stay alive. Killed
   first on OFF/clean. Goal: ON-state replug recognised
   without manual OFF->ON.
5. **Daemon session reset**: MTP DISABLE/UNBIND/DeviceReset
   queue a full session/pushback/cancel clear, serve no
   longer polls ep0, bulk HUP no longer busy-spins; MSC
   answers the first post-replug non-INQUIRY command with
   UNIT ATTENTION (06/28/00) so the host re-probes.
6. **Auto test v17** accepts PID_0112.

Host MTP+MSC protocol tests PASS (new MBR/partition-offset
cases, whitelist hiding, WRITE refusal including MBR,
whole-disk capacity, replug UNIT ATTENTION), external dump
parse of MBR/BPB/root
label PASS, aarch64 build, installer/test go vet/test zh+en
PASS, package limits pass. Not yet on hardware: Pad 5
mount/copy, ON-state replug auto-recognition, Windows/iPhone
regression, delete refusal, OFF restore.

Test: unzip in DUMP, flash r108, switch USB gallery ON and
connect the Pad 5 (Files app / Settings > Storage should
show CX10GALLERY; copy an MP4 and play it, delete refused),
then ON-state replug: unplug 5 s and replug Windows / iPhone /
Pad while staying ON, each should be recognised within ~15 s
without OFF->ON; then OFF->ON re-switch, Windows regression
with test-v17 (PID_0112, MTP + CX10GALLERY disk), iPhone
Files > Browse > CX10GALLERY, switch OFF and confirm the USB
network returns, send the log back. Fall back
r107/r102/r90/r67; nolink-watch v3 separate.
