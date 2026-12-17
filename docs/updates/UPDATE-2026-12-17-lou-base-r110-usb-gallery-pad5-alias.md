# lou-base r110：USB 相簿 Pad 5 仍無磁碟修復候選（FAT 8.3 短名唯一化）/ Pad 5 disk fix candidate

候選版，尚未實機確認。異常退 r109／r108（重插已修）／
r107（iPhone/Windows 已確認）／r102／r90／r67。
Candidate, not yet hardware-confirmed. Fall back to r109 /
r108 (replug fixed) / r107 (iPhone/Windows confirmed) /
r102 / r90 / r67.

## 中文

### 原因（事實判讀）

- 使用者 2026-12-17 21:47 回報：r109 Pad 5 一樣（無磁碟）。
- 更正（Dot 21:53，依使用者補充順序：r109 電腦 OK →
  iPhone OK → Pad 5 失敗）：test-v18 log 中 CBW
  #1144–2140（含取樣 READ lba=5600）是第一段重插，
  對應 iPhone，不能當 Pad 5 證據。Pad 5 是第二段重插
  （#2846 起）：已 configured，容量與 MODE SENSE 回
  成功，後續 READ 抽樣有缺號；不能證明讀完分割表、
  fsck 判錯或曾因 DATA PROTECT 被拒。之後重開相簿的
  Windows MODE SENSE(6) fail 也不是 Pad 首個失敗點。
- 已先讀 DOT-STATUS（`faf40ea8`，Dot 21:40 核對 Muse
  `ca7b5756`）：診斷會漏資料（MSC-OPS 只取末 120 行、
  前 200 CBW 後取樣、混歷史/主機、daemon 持有 FD 時
  輪替會遺失），本輪照修診斷。
- 根因候選（程式碼證據）：FAT 8.3 短名 alias 大量重複。
  舊 `make_alias` 取檔名前 6 字（`FPVOS_`）加 `~<idx>`
  但截斷到剩 2 字，223 個錄影只剩 9 個 alias
  （`FPVOS_~1` 重複 111 次）。Windows/iOS 用 LFN 瀏覽、
  容忍重複短名；Android vold 掛載前先跑 fsck，
  重複短名是目錄一致性缺陷，是否正是 Pad 不掛載原因、
  在哪一步判錯仍待 Android 日誌或 r110 實測，
  未觀察到修復寫入被拒。不要改為可寫以規避拒絕。
  r110 同時改多項，即使 Pad 成功也只能確認整體解決；
  唯一歸因需 alias-only 對照或唯讀離線檢查。

### 改了什麼、為什麼改（r110）

runtime/kernel/DTB/MAC 同 r109；只換 gallery daemon＋
切換腳本。

1. **8.3 短名唯一化**：2 字前綴 + `~` + 5 位補零索引
   （如 `FP~00001`），4096 檔內唯一。為什麼：見上，
   這是已確認的短名缺陷，Pad 因果仍待實測。
2. **保留區簽名 sector 2/8** 補常規 FAT32 簽名
   （mkfs.fat 有寫，原本是零），**free clusters
   16 → 1024**（原卷近乎全滿）。為什麼：讓虛擬卷更接近
   常規格式化結果，減少 fsck 挑剔點。
3. **per-session CBW log**：每次 ENABLE 重置前 200 筆
   記錄額度，行內加 `sess=` 與 monotonic 時間；
   MODE SENSE 不支援 page 時 log page/subpage/alloc。
   為什麼：Dot 21:40，Pad 嘗試在 Windows session 之後
   不再被取樣漏掉，主機可分開判讀。
4. **persistent log 只在相簿完全 OFF 時輪替**。
   為什麼：Dot 21:40，daemon 持有 FD 時 mv 輪替會讓
   後續 log 寫入已無路徑的 inode 而遺失。
5. **新身分 PID 0x0114／CX10-GALLERY-R110／
   bcdDevice 0x0110**（合法 BCD），避開主機快取的
   r109 composite 實例；版本字串同步 r110。
6. **自動測試 v19**：接受 PID_0114，MSC-OPS 抓取
   120 → 400 行。

### 檔案

- `cx10-install-lou-base-r110.exe`（中文）SHA-256 `34a6df7e251e737feafb75f9f88100d9850629a3c2120cc83a640b04d2a38107`
- `cx10-install-lou-base-r110-en.exe`（English version）SHA-256 `b7bb78d2e96fa86ceff29eea4571c12371bcc379254ce451a990e377b0a99192`
- `cx10-usb-gallery-test-v19.exe` SHA-256 `22ccc9272512fb782304e759546f9b185b93f68cc05ad3cb69589153ff29dbf6`
- `cx10-usb-gallery-test-v19-en.exe`（English version）SHA-256 `070fd8bcf4f3f7374413baaedbf26e69ac2549dcb436414c2d02ed3e03d70519`
- `.fwu` 21,606,948 bytes，SHA-256 `a012f9b51d1db808794ff36954497aaa186f31fc25144446d82ab8cfaedc9166`，headroom 151,004
- 交付：`cx10-r110-usb-gallery.zip` 放
  `C:\Users\user\Desktop\DUMP\FPVOS`，解壓雙擊。

### 驗證

- Host：MTP＋MSC 協定測試 PASS（含新 512 同前綴檔
  8.3 alias 唯一檢查、MBR/分割 offset、白名單隱藏、
  WRITE 拒絕、UNIT ATTENTION）、aarch64 static 建置、
  安裝器／測試 go vet/test 中英 PASS、打包分區上限通過。
- 未實機：Pad 5 掛載/複製、Windows/iPhone 回歸、
  ON 拔插、拒刪、OFF 恢復。

### 測試步驟

1. 解壓 DUMP zip，雙擊 `cx10-install-lou-base-r110.exe`
   刷機，確認開機/按鍵/連線（USB 相簿預設 OFF）。
2. Pad 5（重點，先測 Pad）：SYSTEM > USB 相簿切 ON，
   USB-C 接 Pad 5，等 60 秒，「檔案」app / 設定 >
   儲存空間看 CX10GALLERY；進 Gallery 複製 MP4 播放
   核對，試刪應被拒。
3. 不論 Pad 有無磁碟：切 OFF（USB 網路回來）接電腦，
   雙擊 `cx10-usb-gallery-test-v19.exe` 先抓 log
   （MSC-OPS 含 Pad session 紀錄），90 秒內切 ON 做
   Windows 回歸（PID_0114、MTP＋CX10GALLERY、只有
   Gallery、複製小檔+MP4、試刪被拒），log 傳回。
4. iPhone 回歸＋保持 ON 拔插 Windows/iPhone/Pad
   各一次，應直接識別（確認 r108 重插修復沒退步）。
5. 切 OFF 確認 USB 網路回來。異常退
   r109/r108/r107/r102/r90/r67；nolink-watch v3
   分開變因，不要同輪測。

## English

### Cause

User report 2026-12-17 21:47 Taipei: r109 Pad 5 still shows
no disk. Correction (Dot 21:53, user-supplied order: r109
PC OK, then iPhone OK, then Pad 5 failed): CBWs #1144-2140
in the test-v18 log, including sampled READ lba=5600, are
the first replug (iPhone), not Pad evidence. The Pad is the
second replug (from #2846): configured, capacity and MODE
SENSE succeeded, later READ sampling has gaps; this does
not prove a full partition read, an fsck verdict, or a
DATA PROTECT refusal.
DOT-STATUS `faf40ea8` (Dot 21:40, checked Muse `ca7b5756`)
read first: diagnostics can lose this data (MSC-OPS tail
120, sampling after 200 CBWs, mixed hosts/history, rotation
while daemons hold the FD). Root-cause candidate from code:
duplicate FAT 8.3 short names. The old alias scheme took 6
chars ("FPVOS_") plus "~<idx>" truncated to 2 chars, so 223
recordings collapsed to 9 aliases (FPVOS_~1 x111).
Windows/iOS browse by LFN and tolerate duplicates; Android
vold fscks first, so duplicate short names are a real
directory defect, but whether they cause the Pad failure
is unproven pending Android logs or the r110 hardware test.
Do not make the volume writable to evade refusals. r110
changes several things at once, so Pad success would only
prove the whole build; unique attribution needs an
alias-only control or a read-only offline check.

### What changed and why (r110)

Runtime/kernel/DTB/MAC unchanged from r109; daemon +
switch script only.

1. **Unique 8.3 aliases**: 2-char prefix + '~' + 5-digit
   zero-padded index, unique within 4096 files.
2. **Reserved signature sectors 2/8** (conventional FAT32,
   was zeros) and **1024 free clusters** (was 16, near-full).
3. **Per-session CBW logging**: first-200 budget resets on
   ENABLE, lines carry session + monotonic time; unsupported
   MODE SENSE pages log page/subpage/alloc (Dot 21:40).
4. **Persistent-log rotation only while gallery fully off**
   so daemon FDs are never stranded on an unlinked inode
   (Dot 21:40).
5. **Fresh identity PID 0x0114 / CX10-GALLERY-R110 /
   bcdDevice 0x0110** (valid BCD); version strings r110.
6. **Auto test v19** accepts PID_0114, MSC-OPS fetch
   120 -> 400 lines.

Host MTP+MSC protocol tests PASS (new 512 same-prefix alias
uniqueness check, MBR/partition offset, whitelist, WRITE
refusal, UNIT ATTENTION), aarch64 build, installer/test go
vet/test zh+en PASS, package limits pass. Not yet on
hardware: Pad 5 mount/copy, Windows/iPhone regression,
ON-state replug, delete refusal, OFF restore.

Test: unzip in DUMP, flash r110, switch USB gallery ON and
connect the Pad 5 first for 60 s (Files app / Settings >
Storage should show CX10GALLERY; copy an MP4, delete
refused); either way switch OFF, connect the PC and run
test-v19 to capture the Pad-session MSC-OPS log, then ON
within 90 s for the Windows regression (PID_0114, MTP +
CX10GALLERY, copy, delete refused); iPhone regression and
ON-state replug on each host; switch OFF and confirm the
USB network returns, send the log back. Fall back
r109/r108/r107/r102/r90/r67; nolink-watch v3 separate.
