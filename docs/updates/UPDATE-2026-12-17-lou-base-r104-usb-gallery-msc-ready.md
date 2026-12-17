# lou-base r104：USB 相簿自動 OFF 修復（MSC descriptors）/ auto-OFF fix

候選版，尚未實機確認。異常退 r102（已實機可用）／r90／r67。
Candidate, not yet hardware-confirmed. Fall back to r102
(hardware-confirmed) / r90 / r67.

## 中文

### 原因

- r103 已刷（安裝 log 20:29 成功），切 ON 自動回 OFF；使用者
  照片＋test log（20:32）證實 `FAIL_STEP=msc-daemon-ready`，
  DWC2 `EPs: 11` 排除端點數不足。
- MSC daemon 的 `write_descriptors` 把 header／FS／HS 描述符
  分三次 `write()` 寫 ep0；FunctionFS 從**單次** ep0 寫入
  解析描述符（MTP daemon 就是單一 buffer），MSC daemon 在
  ready 前退出，`start()` rollback，選單自動回 OFF。
- 已先讀 DOT-STATUS（`e935339a`，Dot 20:18 核對 Muse
  `2712d363`）：`read_sector` 短讀靜默補零的完整性風險一併修。

### 改了什麼、為什麼改（r104）

runtime/kernel/DTB/MAC 同 r103；只換 gallery daemon＋切換腳本。

1. **MSC descriptors 改單一 buffer 單次寫入**。為什麼：上面
   的根因，照 MTP 已證寫法。
2. **短讀／讀錯回 SCSI MEDIUM ERROR**，不再靜默補零；
   scan 開檔後 `fstat` 核對類型與大小（Dot 20:18）。
   為什麼：檔案被剪刪／覆寫時不能把零當資料回成功。
3. **MSC ready 等待 5s→15s，FAIL 行附 daemon 是否存活**。
   為什麼：scan 要開全部錄影檔（224 個），5 秒太緊；
   下次 log 能分開「死了」與「太慢」。
4. **新身分 PID 0x010E／CX10-GALLERY-R104／bcdDevice 0x0104**
   （合法 BCD），自動測試 v13 接受 PID_010E。

### 檔案

- `cx10-install-lou-base-r104.exe`（中文）SHA-256 `8999efe9e5fd81f4e24d96d2fe0463712d09e0e38dbcefd4cc4e0d6b0ba18d68`
- `cx10-install-lou-base-r104-en.exe`（English version）SHA-256 `b1dce47ee7a86a71a143773a3c8a3698c34f0ef7d2665aa573d890c901ba1ec5`
- `cx10-usb-gallery-test-v13.exe` SHA-256 `4de4b32aa7100a6c65e98238f88c94d7f064c8c5b851b1aaa3999b36c09a99a4`
- `cx10-usb-gallery-test-v13-en.exe`（English version）SHA-256 `0d0f4e904878d677f0ff8845a69198648a80c13ca146d49b2d3837ac3b34c975`
- `.fwu` 21,580,348 bytes，SHA-256 `0606a76334a3fdfc75eeaaae62f0bff5681dd25b975a4c0c8d09d5e923902371`，headroom 177,604
- 交付：`cx10-r104-usb-gallery.zip` 放
  `C:\Users\user\Desktop\DUMP\FPVOS`，解壓雙擊。

### 驗證

- Host：MTP＋MSC 協定測試 PASS，aarch64 static 建置，
  安裝器／測試 go vet/test 中英 PASS，打包分區上限通過。
- 未實機：切 ON 不回退、iPhone 掛載/複製、Windows composite
  雙裝置、拒刪、OFF 恢復、拔插。

### 測試步驟

1. 解壓 DUMP zip，雙擊 `cx10-install-lou-base-r104.exe`
   刷機（USB 相簿預設 OFF）。
2. 雙擊 `cx10-usb-gallery-test-v13.exe`，90 秒內切 ON：
   預期 PID_010E、選單停在 ON 不自動回退、總管同時有 MTP
   與 CX10GALLERY 磁碟，都只有 `Gallery`；先複製小檔
   （telemetry），再複製 MP4 播放核對大小，試刪應被拒。
3. iPhone：切 ON 後 USB-C 接 iPhone，「檔案」> 瀏覽 >
   CX10GALLERY > Gallery，複製 MP4 播放，試刪應失敗。
4. 切 OFF 確認 USB 網路回來；拔插重測，log 傳回。
   異常退 r102/r90/r67；nolink-watch v3 分開變因。

## English

### Cause

r103 flashed fine (install log 20:29) but switching ON fell
back OFF; user photo + test log (20:32) prove
`FAIL_STEP=msc-daemon-ready` (DWC2 `EPs: 11` rules out endpoint
count). The MSC daemon wrote its FunctionFS descriptors in
three ep0 writes; FunctionFS parses descriptors from ONE write
(the MTP daemon uses a single buffer), so the MSC daemon exited
before ready and `start()` rolled back. DOT-STATUS `e935339a`
(Dot 20:18) read first; its silent-zero short-read risk is
fixed too.

### What changed and why (r104)

Runtime/kernel/DTB/MAC unchanged from r103; daemon + switch
script only.

1. **MSC descriptors in one buffer, one write** (root cause).
2. **Short/error pread fails the READ with MEDIUM ERROR**
   instead of zero-filling; scan fstats the opened fd (Dot).
3. **MSC ready wait 5 s -> 15 s; FAIL line reports daemon
   alive/dead** (scan opens all 224 recordings).
4. **Fresh identity PID 0x010E / CX10-GALLERY-R104 /
   bcdDevice 0x0104** (valid BCD); auto test v13 accepts it.

Host MTP+MSC protocol tests PASS, aarch64 build, installer/test
go vet/test zh+en PASS, package limits pass. Not yet on
hardware: stays ON, iPhone mount/copy, Windows composite,
delete refusal, OFF restore, replug.

Test: unzip in DUMP, flash r104, run test-v13 and switch ON
within 90 s (expect PID_010E, stays ON, MTP + CX10GALLERY disk,
Gallery only; copy small file then MP4, delete refused), then
iPhone Files > Browse > CX10GALLERY, switch OFF and confirm
the USB network returns, send the log back. Fall back
r102/r90/r67; nolink-watch v3 stays a separate variable.
