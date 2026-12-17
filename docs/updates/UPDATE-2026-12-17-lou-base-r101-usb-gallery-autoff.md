# lou-base r101：USB 相簿自動回 OFF 修正 / USB gallery auto-OFF fix

候選版，尚未實機確認。異常退 r100／r99／r98／r97／r96／r95／r94／r90／r67。
Candidate, not yet hardware-confirmed. Fall back to
r100/r99/r98/r97/r96/r95/r94/r90/r67.

## 中文

### 實機事實與原因

- 2026-12-17 19:58 台北，使用者回報 r100 切 ON 後會被自動切回去。
- 原因：r100 是第一個 PID/bcdDevice 含十六進位字母的身分
  （0x010A）。configfs 回讀 `idProduct`/`bcdDevice` 是小寫
  （`0x010a`），但切換腳本驗證用大小寫敏感的 `*010A*` 比對，
  永遠不符，verify 失敗觸發 rollback，選單自動回 OFF。
  r91–r99 的 PID 全是數字，所以沒踩到。
- 已讀 DOT-STATUS（`f16ff72b`，Dot 19:55 核對 Muse
  `02617b11`）：Dot 提醒複製驗收用大小穩定的檔、末包/ZLP
  邊界；本輪只修自動回 OFF，不動複製傳輸。

### 改了什麼、為什麼改（r101，只換 daemon 版本字串＋切換腳本）

runtime/kernel/DTB/MAC 同 r100，複製邏輯同 r100。

1. **驗證大小寫不敏感精確比對**：回讀先轉小寫，再與
   `0x010b` 精確比對（idProduct 與 bcdDevice 都改），失敗
   log 附實際回讀值。為什麼：舊的 `*010A*` 對小寫回讀永遠
   失敗；精確比對也比子字串嚴格。
2. **新身分 PID 0x010B／CX10-GALLERY-R101／bcdDevice 0x010B**。
   為什麼：避開 Windows 快取的 r100 實例，且故意同樣含字母，
   證明修復而不是繞過。
3. **自動測試 v10** 接受 PID_010B。為什麼：判讀要認得新身分。

### 檔案

- `cx10-install-lou-base-r101.exe`（中文）SHA-256 `ff86a730f8ad7edef97dde2124c3d2679bcbda28d0e2a948aa10e67b444197ef`
- `cx10-install-lou-base-r101-en.exe`（English version）SHA-256 `25a79660d507f18315d88da53cc0668aee9a7e0a29ec28f8f77c71c7150198e8`
- `cx10-usb-gallery-test-v10.exe` SHA-256 `24866f7c4f10887f2c41eaa78cd560316ffabcca9f6f620a55ac27542f616c3b`
- `cx10-usb-gallery-test-v10-en.exe`（English version）SHA-256 `52019d58c60f984ee0d3ff06d867a126caf07f208a35992c1a521f1709d41246`
- `.fwu` 21,574,104 bytes，SHA-256 `d447ef41583b7df710fda2145581244205b5c5f05adc100f8dd688d92702b9ec`，
  headroom 183,848
- 交付：`cx10-r101-usb-gallery.zip` 放
  `C:\Users\user\Desktop\DUMP\FPVOS`，解壓雙擊。

### 驗證

- Host：daemon 協定測試 PASS、aarch64 static 建置、安裝器/
  測試工具 go vet/test 中英 PASS、打包 CRC/分區上限通過；
  驗證閘邏輯單元檢查（0x010b/0x010B 通過、0x010a/空值拒絕）。
- 未實機：切 ON 不回退、總管顯示、小檔/MP4 複製、拒刪、
  OFF 恢復、拔插。

### 測試步驟

1. 解壓 DUMP 裡的 zip，雙擊 `cx10-install-lou-base-r101.exe`
   刷機，確認開機/按鍵/連線（USB 相簿預設 OFF）。
2. 雙擊 `cx10-usb-gallery-test-v10.exe`：90 秒內切 ON，預期
   PID_010B、選單停在 ON 不自動回退、總管只有 `Gallery`；
   先複製小檔（telemetry，已停止錄影、大小穩定），再複製
   MP4 播放並核對大小，試刪應被拒。
3. 切 OFF 確認 USB 網路回來；拔插重測，log 傳回。仍自動回
   OFF 的話看 FAIL_STEP 與 verify FAIL 行（附實際回讀值）。
   異常退 r100/r99/r98/r97/r96/r95/r94/r90/r67；nolink-watch
   v3 分開變因，log 仍待回收。

## English

### Hardware fact and cause

2026-12-17 19:58 Taipei: r100 switched ON then fell back OFF
by itself. Cause: r100 was the first identity whose
PID/bcdDevice contain a hex letter (0x010A); configfs reads
`idProduct`/`bcdDevice` back lowercase (`0x010a`), but the
switch script verified with a case-sensitive `*010A*` match,
so verify always failed and start() rolled back. r91-r99 PIDs
were all digits. DOT-STATUS `f16ff72b` (Dot 19:55, verified
Muse `02617b11`) was read first; this round only fixes the
auto-OFF, copy transport unchanged.

### What changed and why (r101, daemon version strings + script)

Runtime/kernel/DTB/MAC and copy logic unchanged from r100.

1. **Case-insensitive exact verify**: readbacks are
   lowercased and compared exactly to `0x010b` (idProduct and
   bcdDevice), failure log shows the actual readback. Why:
   the old `*010A*` could never match lowercase readback;
   exact compare is also stricter than substring.
2. **Fresh lettered identity PID 0x010B /
   CX10-GALLERY-R101 / bcdDevice 0x010B**. Why: avoids the
   cached r100 Windows instance and deliberately exercises
   the fix instead of bypassing it.
3. **Auto test v10** accepts PID_010B.

Host verification: daemon protocol test PASS, aarch64 static
build, installer/test go vet/test zh+en PASS, package
CRC/partition limit pass, verify-gate unit check
(0x010b/0x010B pass, 0x010a/empty refused). Not
hardware-confirmed: ON staying on, Explorer listing,
small-file/MP4 copy, delete refusal, OFF restore, replug.

Test: unzip in DUMP, flash r101, run test-v10, switch ON
within 90 s (expect PID_010B, menu stays ON, only `Gallery`;
copy a small stable telemetry file first, then an MP4, play
it and check size, delete refused), then OFF (network
returns), replug, send log.
