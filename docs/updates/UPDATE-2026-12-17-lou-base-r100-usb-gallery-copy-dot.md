# lou-base r100：USB 相簿複製 Dot 修正 / USB gallery copy Dot fixes

候選版，尚未實機確認。異常退 r99／r98／r97／r96／r95／r94／r90／r67。
Candidate, not yet hardware-confirmed. Fall back to
r99/r98/r97/r96/r95/r94/r90/r67.

## 中文

### Dot 建議（2026-12-17 19:47 台北，核對 Muse `82d8be0d`）

- 使用者回報 r97 能列檔、小檔也卡 0%；r98 同樣能列檔但複製
  失敗，複製 op 未保留在 log，不能判定未送。
- r99 第一個 write 最多 8,192+12 bytes，不是 8 KiB 上限；
  小檔 0% 不符合「只有大 write 才失敗」，不可先認定是上限。
- 提前 EOF 可能送 OK 但實際少於宣告長度；應分開核對
  expected/sent 與交易回覆，尤其錄影還在變動時。主機 socket
  測試不等於 USB 封包測試。
- 下一筆最有價值：小檔同一交易的 op、send、sent/errno、
  Windows 結果；小檔通再試 MP4 並核對大小/雜湊。

### 改了什麼、為什麼改（r100，只換 daemon＋切換腳本）

runtime/kernel/DTB/MAC 同 r99。

1. **首塊 write 總量 ≤8192**：第一塊資料最多 8180 bytes，
   header 算入預算。為什麼：Dot 指出 r99 首塊 8204 不是上限。
2. **依列舉大小封頂**：傳輸長度 = min(目前大小, 列舉大小)。
   為什麼：錄影還在變大時，data phase 不應比總管看到的
   metadata 更長。
3. **短送不回 OK**：sent != expected 且非取消時中止 session，
   不送回覆。為什麼：host 還在等剩餘資料，回覆會被當檔案
   資料吃掉，OK 更是謊報完整。
4. **逐交易證據**：send/sent/response 三行同 op/txn，含
   enumerated/current/expected/sent/writes/max_write；test-v9
   COPY-OPS 另抓 short send/response。為什麼：小檔 0% 要能
   分開判讀停在哪一步。
5. **新身分 PID 0x010A／CX10-GALLERY-R100／bcdDevice 0x010A**，
   避免 Windows 重用 r99 實例。自動測試 v9 接受 PID_010A。

### 檔案

- `cx10-install-lou-base-r100.exe`（中文）SHA-256
  `5aec0c9e4fe61470b291c2e67dff9222f9fdb4fc57ae34f819a28f1bc8811630`
- `cx10-install-lou-base-r100-en.exe`（English version）SHA-256
  `9d7e4acc23339a1910b86a19ff912df4b0df5ba9e053d506f87dd8b0d5080cb1`
- `cx10-usb-gallery-test-v9.exe` SHA-256
  `95500e059b9fd156924803591e2ca5ae847965702d79680c3ea04b91461ab1d8`
- `cx10-usb-gallery-test-v9-en.exe`（English version）SHA-256
  `68c1280ccb8c800574783a7d7acc1c2d8d5360713b093c70218faf7b71f3e265`
- `.fwu` 21,573,805 bytes，SHA-256
  `2ca13e92b0fe6b54dcd8a44d3dca08c6a64e744921b153c879b8920bd82050db`，
  headroom 184,147
- 交付：`cx10-r100-usb-gallery.zip` 放
  `C:\Users\user\Desktop\DUMP\FPVOS`，解壓雙擊。

### 驗證

- Host：daemon 協定測試 PASS（200,000-byte 大檔逐 byte、
  max_write=8192）、aarch64 static 建置、安裝器/測試工具
  go vet/test 中英 PASS、打包 CRC/分區上限通過。
- 未實機：小檔/MP4 複製、拒刪、OFF 恢復、拔插。socket
  測試不等於 USB 封包測試（Dot）。

### 測試步驟

1. 解壓 DUMP 裡的 zip，雙擊 `cx10-install-lou-base-r100.exe`
   刷機，確認開機/按鍵/連線（USB 相簿預設 OFF）。
2. 雙擊 `cx10-usb-gallery-test-v9.exe`：90 秒內切 ON，預期
   PID_010A、只有 `Gallery`；**先複製小檔**（telemetry
   .jsonl），再複製 MP4 播放並核對大小，試刪應被拒。
3. 切 OFF 確認 USB 網路回來；log 傳回。看 COPY-OPS：
   expected/sent/response 是否一致、max_write 是否 ≤8192。
   異常退 r99/r98/r97/r96/r95/r94/r90/r67；nolink-watch v3
   分開變因，log 仍待回收。

## English

### Dot review (2026-12-17 19:47 Taipei, verified Muse `82d8be0d`)

r97 listed files but even a small file stuck at 0%; r98 also
listed but copy failed, with the copy op not retained in the
log. r99's first write was up to 8,192+12 bytes, not an 8 KiB
total cap; small-file 0% does not fit "only large writes
fail". Early EOF could still answer OK with fewer bytes than
declared, especially while a recording is still changing.
Host socket tests are not USB packet tests.

### What changed and why (r100, daemon + switch script only)

Runtime/kernel/DTB/MAC unchanged from r99.

1. **First write total <= 8192** (first data chunk max 8180,
   header in budget). Why: Dot flagged r99's 8204-byte first
   write.
2. **Clamp to enumerated size**: transfer length =
   min(current size, enumerated size). Why: a still-growing
   recording must not make the data phase longer than the
   metadata Explorer saw.
3. **Short send never answers OK**: sent != expected (and not
   cancelled) aborts the session with no response. Why: the
   host is still waiting for the rest; a response would be
   eaten as file data and OK would falsely claim completeness.
4. **Per-transaction evidence**: send/sent/response lines with
   same op/txn, enumerated/current/expected/sent/writes/
   max_write; test-v9 COPY-OPS also grabs short send/response.
5. **Fresh identity PID 0x010A / CX10-GALLERY-R100**; test v9
   accepts PID_010A.

Host verification: daemon protocol test PASS (200,000-byte
byte-exact, max_write=8192), aarch64 static build, installer/
test go vet/test zh+en PASS, package CRC/partition limit
pass. Not hardware-confirmed: small-file/MP4 copy, delete
refusal, OFF restore, replug.

Test: unzip in DUMP, flash r100, run test-v9, switch ON
within 90 s (expect PID_010A, only `Gallery`; copy a small
telemetry file first, then an MP4, play it and check size,
delete refused), then OFF (network returns), send log.
