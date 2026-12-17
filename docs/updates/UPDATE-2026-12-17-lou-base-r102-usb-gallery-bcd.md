# lou-base r102：USB 相簿自動回 OFF 真因修正 / USB gallery auto-OFF root fix

候選版，尚未實機確認。異常退 r101／r100／r99／r98／r97／r96／r95／r94／r90／r67。
Candidate, not yet hardware-confirmed. Fall back to
r101/r100/r99/r98/r97/r96/r95/r94/r90/r67.

## 中文

### 實機事實與原因

- 2026-12-17 20:03 台北，使用者回報 r101 切 ON 後仍自動切回 OFF。
- 真因在 r100 的 test-v8 log（19:58）：`FAIL: bcdDevice write`，
  verify 回讀 `bcdDevice=0x0618`（原值沒被改）。`bcdDevice` 必須是
  合法 BCD（每個 nibble 0–9），`0x010A`／`0x010B` 的 A／B 被
  kernel 拒寫。r101 只修了 idProduct 大小寫比對，bcdDevice 仍
  寫不進去，verify 失敗 rollback，所以照樣自動回 OFF。
- 已先讀 DOT-STATUS（`f16ff72b`，Dot 19:55 核對 Muse
  `02617b11`）；本輪只修自動回 OFF，複製傳輸不動。

### 改了什麼、為什麼改（r102，只換 daemon 版本字串＋切換腳本）

runtime/kernel/DTB/MAC 與複製邏輯同 r101。

1. **bcdDevice 改合法 BCD `0x0102`**。為什麼：`0x010B` 寫不進
   configfs，verify 永遠失敗。
2. **新身分 PID 0x010C／CX10-GALLERY-R102**。為什麼：避開
   Windows 快取的 r101 實例；PID 保留字母，繼續驗證 r101 的
   小寫正規化比對。
3. **自動測試 v11** 接受 PID_010C。為什麼：判讀要認得新身分。

### 檔案

- `cx10-install-lou-base-r102.exe`（中文）SHA-256 `bc2ca39625fb6ebf4d1d3b987af431d569e2f0e84a310f8abe3350f7534b8acc`
- `cx10-install-lou-base-r102-en.exe`（English version）SHA-256 `4c06034e543b5ee06fba04992f96befbdcebcf67a8eea270cd9c64aea4184026`
- `cx10-usb-gallery-test-v11.exe` SHA-256 `2488cd013398328706f5a5992314e0c6c03201e6da7e887f857d065b10d59eb9`
- `cx10-usb-gallery-test-v11-en.exe`（English version）SHA-256 `8310815cf51a85cbcba443a6b75be860d10e390f2d704af221992bb42bc9d953`
- `.fwu` 21,572,739 bytes，SHA-256 `b9ba2169c5e8f7772539b4e1054ca7757c8e5298134f67315aa7003699d1d927`，
  headroom 185,213
- 交付：`cx10-r102-usb-gallery.zip` 放
  `C:\Users\user\Desktop\DUMP\FPVOS`，解壓雙擊。

### 驗證

- Host：daemon 協定測試 PASS、aarch64 static 建置、安裝器／
  測試工具 go vet/test 中英 PASS、打包 CRC/分區上限通過。
- 未實機：切 ON 不回退、總管顯示、小檔/MP4 複製、拒刪、
  OFF 恢復、拔插。

### 測試步驟

1. 解壓 DUMP 裡的 zip，雙擊 `cx10-install-lou-base-r102.exe`
   刷機，確認開機/按鍵/連線（USB 相簿預設 OFF）。
2. 雙擊 `cx10-usb-gallery-test-v11.exe`：90 秒內切 ON，預期
   PID_010C、選單停在 ON 不自動回退、總管只有 `Gallery`；
   先複製小檔（telemetry，已停止錄影、大小穩定），再複製
   MP4 播放並核對大小，試刪應被拒。
3. 切 OFF 確認 USB 網路回來；拔插重測，log 傳回。仍自動回
   OFF 的話看 FAIL_STEP 與 verify FAIL 行（附實際回讀值）。
   異常退 r101/r100/r99/r98/r97/r96/r95/r94/r90/r67；
   nolink-watch v3 分開變因，log 仍待回收。

## English

### Hardware fact and cause

2026-12-17 20:03 Taipei: r101 still fell back OFF by itself.
The r100 test-v8 log (19:58) shows the root cause:
`FAIL: bcdDevice write`, verify readback `bcdDevice=0x0618`
(original untouched). `bcdDevice` must be valid BCD (every
nibble 0-9); the kernel refuses 0x010A/0x010B. r101 fixed only
the idProduct case compare, so verify still failed and start()
rolled back. DOT-STATUS `f16ff72b` (Dot 19:55, verified Muse
`02617b11`) was read first; copy transport unchanged.

### What changed and why (r102, daemon version strings + script)

Runtime/kernel/DTB/MAC and copy logic unchanged from r101.

1. **bcdDevice is now valid BCD `0x0102`**. Why: 0x010B cannot
   be written to configfs, so verify always failed.
2. **Fresh identity PID 0x010C / CX10-GALLERY-R102**. Why:
   avoids the cached r101 Windows instance; the lettered PID
   keeps exercising the lowercase-normalised compare.
3. **Auto test v11** accepts PID_010C.

Host verification: daemon protocol test PASS, aarch64 static
build, installer/test go vet/test zh+en PASS, package
CRC/partition limit pass. Not hardware-confirmed: ON staying
on, Explorer listing, small-file/MP4 copy, delete refusal,
OFF restore, replug.

Test: unzip in DUMP, flash r102, run test-v11, switch ON
within 90 s (expect PID_010C, menu stays ON, only `Gallery`;
copy a small stable telemetry file first, then an MP4, play
it and check size, delete refused), then OFF (network
returns), replug, send log.
