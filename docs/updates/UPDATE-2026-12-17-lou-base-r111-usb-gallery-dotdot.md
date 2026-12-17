# lou-base r111：USB 相簿 Pad 5 仍無磁碟修復候選（Gallery/.. cluster 0）/ Pad 5 disk fix candidate

候選版，尚未實機確認。異常退 r110／r109／r108（重插已修）／
r107（iPhone/Windows 已確認）／r102／r90／r67。
Candidate, not yet hardware-confirmed. Fall back to r110 /
r109 / r108 (replug fixed) / r107 (iPhone/Windows confirmed) /
r102 / r90 / r67.

## 中文

### 原因（Dot 離線 FAT 對照）

- 已先讀 DOT-STATUS（`7f9d0578`，Dot 2026-12-17 22:02
  核對 Muse `328db354`）：r110 `Gallery/.` 指 3 正確，但
  `Gallery/..` 寫 2；父目錄是根目錄時 Microsoft FAT32
  規格要填 0。r109 也一樣。Dot 建議同一組檔案做原樣／
  只改此欄位的唯讀離線 FAT 檢查對照，先不改唯讀規則。
- 對照已做：同一組 223 個同前綴錄影檔產生虛擬磁碟映像，
  用新增的唯讀結構檢查器
  `tools/cx10-usb-gallery-msc/fat_offline_check.py`
  （MBR/BPB/FSInfo、雙 FAT 一致、FAT 鏈不迴圈不交叉、
  LFN 順序/校驗、8.3 短名唯一、`.`/`..`、檔案鏈長、
  free clusters、未認領 allocated clusters）檢查：
  - r110 原樣：FAIL，唯一錯誤
    `Gallery/.. cluster=2, want 0 (parent is root)`；
    files=223、dot=3、dotdot=2，其餘全過。
  - r111 修正：PASS，dot=3、dotdot=0。
  - 兩映像 `cmp -l` 只差 1 byte（offset 1597499，2→0）。
- 這證明欄位確實違規且修正單一變因；是否為 Pad 5
  不掛載根因仍未證實（檢查器不是 fsck_msdos/vold，
  PASS 不保證 Android 掛載）。Dot 其餘風險（LFN UTF-8
  當 UTF-16、總磁區/FAT 常駐上限、BOT 錯誤階段、OFF
  未恢復仍回成功、v19 log 截斷、打包先寫後驗）本輪
  未改，避免混變因。

### 改了什麼、為什麼改（r111）

runtime/kernel/DTB/MAC 同 r110；只換 gallery daemon＋
切換腳本。

1. **Gallery/.. cluster 2 → 0**。為什麼：父目錄是
   FAT32 根目錄，規格要填 0；離線對照原樣只錯此項。
2. **host 回歸檢查**：MSC host test 新增
   `Gallery/.`＝自身 cluster、`Gallery/..`＝0 檢查；
   新增 `CX10_MSC_GALLERY`/`CX10_MSC_DUMP` 離線映像
   產生（sparse dump，邏輯位元組相同）與唯讀檢查器。
   為什麼：下次格式變更可重跑同組檔案對照。
3. **新身分 PID 0x0115／CX10-GALLERY-R111／
   bcdDevice 0x0111**（合法 BCD），避開主機快取的
   r110 composite 實例；版本字串同步 r111。
4. **自動測試 v20**：接受 PID_0115。

### 檔案

- `cx10-install-lou-base-r111.exe`（中文）SHA-256 `a6d17a8b7381e0c995e44bc6112a7f1fecf2da81cb74e1f5d6e28376159dcceb`
- `cx10-install-lou-base-r111-en.exe`（English version）SHA-256 `bf7b160737207c360233be1d155dd7e0ae767d88b1fdb81e4b264589d5827e72`
- `cx10-usb-gallery-test-v20.exe` SHA-256 `3a4503866911776e5dd94ed158a902b7a6b035104107b773615eea05858b4f44`
- `cx10-usb-gallery-test-v20-en.exe`（English version）SHA-256 `504f414d5f858fc93c8faa3aef0a9dce6bd58e43df7c14fb96b4b4adc2f1a879`
- `.fwu` 21,607,071 bytes，SHA-256 `92bd9d6abfae9dc2c078a804cdf9e342658354059b55e72e9d7c19975ce4ad06`，headroom 150,881
- 交付：`cx10-r111-usb-gallery.zip` 放
  `C:\Users\user\Desktop\DUMP\FPVOS`，解壓雙擊。

### 驗證

- 離線對照：同 223 檔，r110 FAIL（唯一 dotdot 錯誤）、
  r111 PASS、映像只差 1 byte。
- Host：MTP＋MSC 協定測試 PASS（含新 dot/dotdot 檢查、
  512 同前綴 alias 唯一、MBR/分割 offset、白名單隱藏、
  WRITE 拒絕、UNIT ATTENTION）、aarch64 static 建置、
  安裝器／測試 go vet/test 中英 PASS、打包分區上限通過。
- 未實機：Pad 5 掛載/複製、Windows/iPhone 回歸、
  ON 拔插、拒刪、OFF 恢復。

### 測試步驟

1. 解壓 DUMP zip，雙擊 `cx10-install-lou-base-r111.exe`
   刷機，確認開機/按鍵/連線（USB 相簿預設 OFF）。
2. Pad 5（重點，先測 Pad）：SYSTEM > USB 相簿切 ON，
   USB-C 接 Pad 5，等 60 秒，「檔案」app / 設定 >
   儲存空間看 CX10GALLERY；進 Gallery 複製 MP4 播放
   核對，試刪應被拒。
3. 不論 Pad 有無磁碟：切 OFF（USB 網路回來）接電腦，
   雙擊 `cx10-usb-gallery-test-v20.exe` 先抓 log
   （MSC-OPS 含 Pad session 紀錄），90 秒內切 ON 做
   Windows 回歸（PID_0115、MTP＋CX10GALLERY、只有
   Gallery、複製小檔+MP4、試刪被拒），log 傳回。
4. iPhone 回歸＋保持 ON 拔插 Windows/iPhone/Pad
   各一次，應直接識別（確認 r108 重插修復沒退步）。
5. 切 OFF 確認 USB 網路回來。異常退
   r110/r109/r108/r107/r102/r90/r67；nolink-watch v3
   分開變因，不要同輪測。Pad 仍無磁碟時，再考慮
   出廠式樣 USB 磁碟在 Pad 對照（Dot 21:40 建議）。

## English

### Cause (Dot offline FAT contrast)

DOT-STATUS `7f9d0578` (Dot 2026-12-17 22:02 Taipei, checked
Muse `328db354`) read first: r110 `Gallery/.` correctly
points at cluster 3, but `Gallery/..` stores 2; when the
parent is the FAT32 root directory the Microsoft FAT spec
requires 0. r109 had the same defect. Dot suggested a
read-only offline FAT check of the same file set, original
vs only-this-field, without changing the read-only rules.

Done: virtual-disk images generated from the same 223
same-prefix recordings and checked with the new read-only
structural checker
`tools/cx10-usb-gallery-msc/fat_offline_check.py` (MBR/BPB/
FSInfo, both FATs identical, no FAT loops/cross-links, LFN
order/checksum, unique 8.3 aliases, `.`/`..`, file chain
lengths, free clusters, unclaimed allocated clusters):
r110 original FAILs with the single error
`Gallery/.. cluster=2, want 0 (parent is root)`
(files=223, dot=3, dotdot=2, everything else passes);
r111 PASSes (dot=3, dotdot=0); `cmp -l` shows exactly one
differing byte (offset 1597499, 2 -> 0). This proves the
field violated the spec and the fix is a single variable;
whether it causes the Pad 5 mount failure is still
unproven (the checker is not fsck_msdos/vold; PASS does
not guarantee Android mounts). Dot's other risks (LFN
UTF-8 treated as UTF-16, total-sector/FAT-resident limits,
BOT error phases, OFF success without network restore,
v19 log truncation, package write-before-verify) are
unchanged this round to keep one variable.

### What changed and why (r111)

Runtime/kernel/DTB/MAC unchanged from r110; daemon +
switch script only.

1. **Gallery/.. cluster 2 -> 0**: parent is the FAT32
   root; the spec requires 0; offline contrast failed
   only on this field.
2. **Host regression checks**: MSC host test now asserts
   `Gallery/.` = own cluster and `Gallery/..` = 0;
   `CX10_MSC_GALLERY`/`CX10_MSC_DUMP` offline image dump
   (sparse, same logical bytes) plus the read-only
   checker, so future format changes can rerun the
   same-file-set contrast.
3. **Fresh identity PID 0x0115 / CX10-GALLERY-R111 /
   bcdDevice 0x0111** (valid BCD); version strings r111.
4. **Auto test v20** accepts PID_0115.

Host MTP+MSC protocol tests PASS (new dot/dotdot checks,
512 same-prefix alias uniqueness, MBR/partition offset,
whitelist, WRITE refusal, UNIT ATTENTION), aarch64 build,
installer/test go vet/test zh+en PASS, package limits
pass. Not yet on hardware: Pad 5 mount/copy,
Windows/iPhone regression, ON-state replug, delete
refusal, OFF restore.

Test: unzip in DUMP, flash r111, switch USB gallery ON and
connect the Pad 5 first for 60 s (Files app / Settings >
Storage should show CX10GALLERY; copy an MP4, delete
refused); either way switch OFF, connect the PC and run
test-v20 to capture the Pad-session MSC-OPS log, then ON
within 90 s for the Windows regression (PID_0115, MTP +
CX10GALLERY, copy, delete refused); iPhone regression and
ON-state replug on each host; switch OFF and confirm the
USB network returns, send the log back. Fall back
r110/r109/r108/r107/r102/r90/r67; nolink-watch v3 separate.
If the Pad still shows no disk, next compare a factory-style
USB disk on the Pad (Dot 21:40).
