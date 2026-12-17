# lou-base r98：USB 相簿端點修正 / USB gallery endpoint fix

候選版，尚未實機確認。異常退 r97／r96／r95／r94／r90／r67。
Candidate, not yet hardware-confirmed. Fall back to
r97/r96/r95/r94/r90/r67.

## 中文

### 實機證據（r97，test-v6 log 2026-12-17 19:22 台北）

- 切 ON 後 Windows 枚舉 `VID_1D6B&PID_0107`、status=OK、
  class=WPD（WUDFWpdMtp、ProblemCode 0），registry 的
  Device Parameters 已有 DeviceInterfaceGUIDs
  `{6AC27878-A6FA-4155-BA85-F98F491D4F33}`，檔案總管「本機」
  出現「MTP USB 裝置」節點——r97 的新身分確實讓 Windows
  重新查詢 MS OS 描述符，GUID 路徑已證明。
- 但點進去是空的；daemon log 仍是零個 bulk MTP op，只有
  ep0 的 GetDeviceStatus（0x67）控制請求與正確回覆。
  GetDeviceInfo 從未到達。問題不在 GUID/身分，而在 bulk
  通道或 session 建立前被放棄。
- 已讀 DOT-STATUS（`2c4d79e5`，Dot 19:10 核對至 `528c0269`）：
  Dot 指出 ON 驗證只以 PID 作硬門檻、OFF 身分回寫失敗可能
  不報還刪備份，r98 已照修（見下）。

### 改了什麼、為什麼改（r98，只換 daemon＋切換腳本）

runtime/kernel/DTB/MAC 同 r97。

1. **端點改回已證明可用的 MTP 佈局**：bulk IN 0x81、
   bulk OUT 0x02、interrupt IN 0x83（FS/HS 皆同，interrupt
   28/6）。為什麼：r92–r97 用 bulk OUT 0x01＋interrupt 0x82，
   當時宣稱「Android 對齊」其實是錯的——Android f_mtp.c 與
   uMTP-Responder 的 FunctionFS 描述符都是 0x81/0x02/0x83
   （端點號互不共用）。r97 已證明控制通道與 GUID 都通，
   只剩 bulk op 從未到達，端點佈局是下一個變因。
2. **命令容器單次讀取＋pushback**：原本先讀 12-byte header
   再讀參數；FunctionFS bulk-OUT 是封包導向，第二次讀可能
   丟掉同一封包剩下的參數（帶參數命令 16–32 bytes 一封包）。
   改成一次讀完整容器，多讀的 byte 留給下一個容器。
3. **session 前查詢放行（implicit session）**：PTP 允許
   GetStorageIDs/GetStorageInfo 在 OpenSession 前，WPD 也會
   先查裝置屬性；原本回 SessionNotOpen 可能讓總管有裝置
   節點卻沒 storage。相簿本來就唯讀公開，改成自動開
   implicit session 不拒絕。
4. **OpenSession 冪等**：已開 session 再開回 OK 並採用新
   session id，不再回 SessionAlreadyOpen（0x201E）——WPD
   driver 與 shell 都可能嘗試開，拒絕可能被當成開啟失敗。
5. **GetExtendedEventData（0x65）回覆**：原本 stall；改回
   與 GetDeviceStatus 相同的 4-byte length+code（無待處理
   事件）。
6. **列舉容錯**：GetObjectPropList root depth>=1 含檔案；
   GetObjectHandles parent=STORAGE_ID 視為 root；每個 op
   log 回傳 rc，下次 log 能分開判讀停在哪一步。
7. **新身分 PID 0x0108／序號 CX10-GALLERY-R98／
   bcdDevice 0x0108**：避免 Windows 重用已快取的 r97 空
   裝置實例。ON 驗證改為 PID＋序號＋bcdDevice 三值讀回
   都過才算成功；OFF 身分還原讀回驗證，失敗保留備份檔
   並 log WARN（OFF 仍永遠不回失敗給選單）——Dot 19:10。
8. 自動測試 v7：接受 PID_0108，registry 掃描含 0108。

### 檔案

- `cx10-install-lou-base-r98.exe`（中文）SHA-256
  `c0d4a03d9beb33981cf75beb9f4098da581e75426ed0e4f01453a8041a5ce1bc`
- `cx10-install-lou-base-r98-en.exe`（English version）SHA-256
  `f22c48c2ac5882c53629ec15fc9a2066e697abe6c8c4e6f24bb4017d08077f09`
- `cx10-usb-gallery-test-v7.exe` SHA-256
  `d86631fe6860cc42f3358fc9ca660c1eca16e828f36d258ab67d6eb704eb287e`
- `cx10-usb-gallery-test-v7-en.exe`（English version）SHA-256
  `5cfc3661253f85ee436cfbff0ec24b5216e818614d7111b600fd1f0d4537dd64`
- `.fwu` 21,572,645 bytes，SHA-256
  `793d0a0b11d728d1f0c58fbf3da93d02b0cf29c6a7bed12132966fb1978c3bc5`，
  headroom 185,307
- 交付：`cx10-r98-usb-gallery.zip` 放
  `C:\Users\user\Desktop\DUMP\FPVOS`，解壓雙擊。

### 驗證

- Host：daemon 協定測試 PASS（含 pre-session
  GetStorageIDs、第二次 OpenSession OK、root prop-list
  depth1 新案例）、aarch64 static 建置、安裝器/測試工具
  go vet/test 中英 PASS、打包 CRC/分區上限通過。
- 未實機：總管顯示內容、複製、拒刪、OFF 恢復、拔插。

### 測試步驟

1. 解壓 DUMP 裡的 zip，雙擊 `cx10-install-lou-base-r98.exe`
   刷機，確認開機/按鍵/連線（USB 相簿預設 OFF）。
2. 雙擊 `cx10-usb-gallery-test-v7.exe`：90 秒內切
   SYSTEM > USB 相簿 ON，預期 PID_0108、總管「本機」出現
   裝置且點進去只有 `Gallery`；複製一個 MP4 播放、試刪
   應被拒。
3. 工具監看切 OFF：切 OFF，預期 MTP 消失、USB 網路回來
   （序號還原 FPVOS-AR9311）；拔插重測，log 傳回。
   若點進去仍空，看 log daemon 有無 op 1001
   （GetDeviceInfo）與其 rc——有 op＝bulk 已通、問題在
   session/storage 列舉；沒有＝bulk 仍未到達。
   異常退 r97/r96/r95/r94/r90/r67；nolink-watch v3 桌測
   分開變因，log 仍待回收。

## English

### Hardware evidence (r97, test-v6 log 2026-12-17 19:22 Taipei)

ON enumerated `VID_1D6B&PID_0107` status=OK class=WPD
(WUDFWpdMtp, ProblemCode 0), DeviceInterfaceGUIDs
`{6AC27878-A6FA-4155-BA85-F98F491D4F33}` present in the
registry Device Parameters, and Explorer showed an "MTP USB
device" node — the r97 fresh identity did force a fresh MS OS
descriptor query; the GUID path is proven. But opening the
node was empty and the daemon still logged zero bulk MTP ops
(only GetDeviceStatus 0x67 control requests, correctly
answered). GetDeviceInfo never arrived: the failure is in the
bulk path or before session setup, not identity/GUID. Dot
19:10 (`2c4d79e5`, verified to `528c0269`) flagged ON verify
gating only on PID and OFF identity restore possibly failing
silently while deleting the backup; r98 fixes both.

### What changed and why (r98, daemon + switch script only)

Runtime/kernel/DTB/MAC unchanged from r97.

1. **Proven MTP endpoint layout**: bulk IN 0x81, bulk OUT
   0x02, interrupt IN 0x83 (FS+HS, interrupt 28/6). Why:
   r92–r97 used bulk OUT 0x01 + interrupt 0x82 under a
   mistaken "Android alignment" — Android f_mtp.c and
   uMTP-Responder FunctionFS descriptors are 0x81/0x02/0x83
   (distinct endpoint numbers). Control + GUID are proven;
   bulk ops never arriving makes the endpoint layout the next
   variable.
2. **One-read command containers with pushback**: reading a
   12-byte header then params in a second read can discard the
   rest of the host packet on packet-oriented FunctionFS
   bulk-OUT (parameterised commands are one 16–32 byte
   packet).
3. **Implicit session**: PTP allows GetStorageIDs/
   GetStorageInfo before OpenSession and WPD queries device
   properties early; SessionNotOpen there can leave an
   Explorer node with no storage. The gallery is read-only
   and already exposed, so open implicitly instead of
   refusing.
4. **Idempotent OpenSession**: answer OK and adopt the new
   session id instead of SessionAlreadyOpen (0x201E), which a
   host may treat as a failed open.
5. **GetExtendedEventData (0x65)** answered with the same
   4-byte length+code shape instead of stalling.
6. **Enumeration tolerance**: root GetObjectPropList depth>=1
   includes files; GetObjectHandles parent=STORAGE_ID means
   root; every op logs its rc so the next log separates where
   it stops.
7. **Fresh identity PID 0x0108 / CX10-GALLERY-R98 /
   bcdDevice 0x0108** so Windows does not reuse the cached
   empty r97 WPD instance. ON verify gates on all three
   readbacks; OFF restore verifies readback and keeps the
   backup with a WARN on mismatch (OFF still never fails the
   menu) — Dot 19:10.
8. Auto-test v7 accepts PID_0108 and scans its registry key.

Host verification: daemon protocol test PASS (incl.
pre-session GetStorageIDs, second OpenSession OK, root
prop-list depth1), aarch64 static build, installer/test
go vet/test zh+en PASS, package CRC/partition limit pass.
Not hardware-confirmed: Explorer contents, copy, delete
refusal, OFF restore, replug.

Test: unzip in DUMP, flash r98, run test-v7, switch ON
within 90 s (expect PID_0108, device opens to only `Gallery`,
copy MP4, delete refused), then OFF (network returns, serial
restored), send log. If still empty, check whether op 1001
(GetDeviceInfo) and its rc appear in the daemon log.
