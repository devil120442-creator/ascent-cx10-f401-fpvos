# lou-base r99：USB 相簿複製修正 / USB gallery copy fix

候選版，尚未實機確認。異常退 r98／r97／r96／r95／r94／r90／r67。
Candidate, not yet hardware-confirmed. Fall back to
r98/r97/r96/r95/r94/r90/r67.

## 中文

### 實機證據（r98，test-v7 log 2026-12-17 19:40 台北）

- 切 ON 後 Windows 枚舉 `VID_1D6B&PID_0108`、status=OK、
  class=WPD，檔案總管可讀到相簿檔案（224 個物件，列舉 op
  9805/1008/9810 全部 rc 2001）；切 OFF 後 USB 網路回來。
  r98 的端點佈局 81/02/83 已證明 bulk 通道通了。
- 但使用者回報複製檔案失敗。test 工具抓的 persist log 尾段
  （20 KB）被逐物件列舉記錄洗滿，複製 op（GetObject 1009 /
  GetPartialObject 101B）不在 log 裡，根因未證實。
- 已讀 DOT-STATUS（`e3a52f82`，Dot 19:28 核對至 `b0f9f2b1`）：
  pushback 暫存不應跨 session reset、主迴圈不應在已有暫存
  命令時等 POLLIN、第二次 ON 不應覆寫身分備份，r99 已照修。

### 改了什麼、為什麼改（r99，只換 daemon＋切換腳本）

runtime/kernel/DTB/MAC 同 r98。

1. **檔案資料 bulk write 64 KiB → 8 KiB**。為什麼：列舉
   資料集都小於 300 bytes，複製（GetObject data phase）是
   第一次大塊 write；uMTP-Responder 已證明的 max USB write
   buffer 是 8 KiB，DWC2 gadget 上 64 KiB FunctionFS write
   是首要嫌疑。
2. **container header 跟第一塊資料同一次 write**。為什麼：
   原本 12-byte header 單獨一個短封包，嚴格的 host 可能把
   短封包當 data phase 結束（r94 資料集已學過同一課）。
3. **宣告 GetPartialObject 0x101B（原本有實作沒宣告）＋
   新增 GetPartialObject64 0x95C1**。為什麼：host 可能用
   partial 讀複製/串流，沒宣告就不會用或直接失敗。
4. **複製證據留存**：send/sent/bytes/errno 逐次 log；列舉
   op（9805/1008/9810）只記失敗，不再洗掉 persist log
   尾段；自動測試 v8 另抓 COPY-OPS 段。為什麼：r98 log
   沒抓到複製 op，這次不論成敗都要能判讀停在哪一步。
5. **pushback 修正（Dot 19:28）**：session reset 清暫存；
   已有完整暫存命令時主迴圈不等 POLLIN。
6. **新身分 PID 0x0109／序號 CX10-GALLERY-R99／
   bcdDevice 0x0109**，避免 Windows 重用 r98 實例；身分
   備份已存在時 ON 不再覆寫（Dot 19:28）。
7. 自動測試 v8：接受 PID_0109，抓 COPY-OPS。

### 檔案

- `cx10-install-lou-base-r99.exe`（中文）SHA-256
  `c01e700866f453267a843f4e7d38181bf8246ce27292c5e2c30644aa9f4b143d`
- `cx10-install-lou-base-r99-en.exe`（English version）SHA-256
  `8cdb6626a47a2128fd19b0ff08a87df6f6dce2d3fde986410eb180326871044c`
- `cx10-usb-gallery-test-v8.exe` SHA-256
  `5755510917ca1806c8b383b5fba765ce3dc39d2ff0ae4ea9c19207bdd72e1645`
- `cx10-usb-gallery-test-v8-en.exe`（English version）SHA-256
  `257525a805aca7cbbab4edfbc84f62da0ca7368218c1c06f210cc58ae521ced5`
- `.fwu` 21,573,493 bytes，SHA-256
  `c86fd4e34a3a53023f7033c43a9031d2ed663f6f5682f37fa30f5038904d79aa`，
  headroom 184,459
- 交付：`cx10-r99-usb-gallery.zip`（25,569,134 bytes，SHA-256
  `4cd801f59313f438d2f404eca89c3b9b5bcdc335c8130c04c7a061b2412b5c1c`）
  放 `C:\Users\user\Desktop\DUMP\FPVOS`，解壓雙擊。

### 驗證

- Host：daemon 協定測試 PASS（含新增 200,000-byte 大檔
  GetObject 逐 byte 核對、GetPartialObject64 尾段）、
  aarch64 static 建置、安裝器/測試工具 go vet/test 中英
  PASS、打包 CRC/分區上限通過。
- 未實機：複製完整播放、拒刪、OFF 恢復、拔插。

### 測試步驟

1. 解壓 DUMP 裡的 zip，雙擊 `cx10-install-lou-base-r99.exe`
   刷機，確認開機/按鍵/連線（USB 相簿預設 OFF）。
2. 雙擊 `cx10-usb-gallery-test-v8.exe`：90 秒內切
   SYSTEM > USB 相簿 ON，預期 PID_0109、總管裝置點進去
   只有 `Gallery`；複製一個 MP4 到 PC 播放確認完整，
   試刪應被拒。
3. 切 OFF 確認 MTP 消失、USB 網路回來；拔插重測，log
   傳回。複製仍失敗時看 log 的 COPY-OPS 段：有 send 無
   sent＝bulk write 仍失敗（看 errno）；sent 完整但總管
   失敗＝host 端問題；完全沒有複製 op＝host 沒送。
   異常退 r98/r97/r96/r95/r94/r90/r67；nolink-watch v3
   桌測分開變因，log 仍待回收。

## English

### Hardware evidence (r98, test-v7 log 2026-12-17 19:40 Taipei)

ON enumerated `VID_1D6B&PID_0108` status=OK class=WPD and
Explorer listed the gallery files (224 objects; enumeration
ops 9805/1008/9810 all rc 2001); OFF restored the USB
network. The r98 endpoint layout 81/02/83 proved the bulk
path. But copying a file out failed (user report). The
20 KB persistent-log tail the test tool fetches was flooded
by per-object enumeration logging, so the copy op (GetObject
1009 / GetPartialObject 101B) is not in the log; root cause
is not proven. Dot 19:28 (`e3a52f82`, verified to
`b0f9f2b1`) flagged pushback surviving session reset, the
main loop waiting for POLLIN with a buffered command, and a
second ON overwriting the identity backup; r99 fixes all
three.

### What changed and why (r99, daemon + switch script only)

Runtime/kernel/DTB/MAC unchanged from r98.

1. **File-data bulk writes 64 KiB -> 8 KiB.** Why:
   enumeration datasets are under 300 bytes; copy (GetObject
   data phase) is the first large write. uMTP-Responder's
   proven max USB write buffer is 8 KiB; a 64 KiB FunctionFS
   write on the DWC2 gadget is the prime suspect.
2. **Container header rides with the first data chunk in
   one write.** Why: a lone 12-byte short packet can be
   taken by a strict host as the end of the data phase (the
   r94 dataset lesson).
3. **Advertise GetPartialObject 0x101B (implemented but not
   advertised) and add GetPartialObject64 0x95C1.** Why: a
   host may copy/stream via partial reads; unadvertised ops
   are not used or fail outright.
4. **Copy evidence kept**: send/sent/bytes/errno logged per
   transfer; enumeration ops (9805/1008/9810) log only
   failures so they no longer flood the persistent-log tail;
   auto-test v8 also extracts a COPY-OPS section. Why: the
   r98 log never captured the copy op; this time the log
   must show where it stops either way.
5. **Pushback fixes (Dot 19:28)**: clear on session reset;
   do not wait for POLLIN while a full command is buffered.
6. **Fresh identity PID 0x0109 / CX10-GALLERY-R99 /
   bcdDevice 0x0109** so Windows does not reuse the r98
   instance; an existing identity backup is never
   overwritten on ON (Dot 19:28).
7. Auto-test v8 accepts PID_0109 and extracts COPY-OPS.

Host verification: daemon protocol test PASS (incl. new
200,000-byte GetObject byte-exact and GetPartialObject64
tail cases), aarch64 static build, installer/test go
vet/test zh+en PASS, package CRC/partition limit pass.
Not hardware-confirmed: copy playback, delete refusal, OFF
restore, replug.

Test: unzip in DUMP, flash r99, run test-v8, switch ON
within 90 s (expect PID_0109, device opens to only
`Gallery`, copy an MP4 and play it complete, delete
refused), then OFF (network returns), send log. If copy
still fails, read the COPY-OPS section: send without sent =
bulk write still failing (check errno); sent complete but
Explorer fails = host side; no copy op at all = host never
sent it.
