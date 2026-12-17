# lou-base r93：USB 相簿自動回 OFF 修復 / USB gallery auto-OFF fix

候選版，尚未實機確認。異常退 r92／r90／r67。
Candidate, not yet hardware-confirmed. Fall back to r92/r90/r67.

## 中文

### 實機結果（r92）

r92 已刷（PC log 2026-12-17 18:07 台北，刷機成功、開機正常），
SYSTEM > USB 相簿切 ON 後自動切回 OFF（18:09 使用者回報），
Windows 仍無相簿裝置。自動回 OFF 表示切換腳本 `start()` 回非零
並已 rollback 回 USB 網路，不是 Windows 枚舉慢。PC 上只有刷機
log，失敗步驟未由 log 證實。之後自動測試 log
`cx10-usb-gallery-test-20261217-181303.log`（18:13 台北）顯示：
監看期間切 ON 後 10 秒偵測到 `VID_1D6B&PID_0105`，Windows
name=MTP 裝置、status=OK、class=WPD——r92 這次枚舉與 WPD
綁定成功。測試前 SSH 的相簿 log 為空（可能期間重開機清掉
/run）。檔案總管是否顯示、複製／拒刪、切 OFF 網路恢復仍未
確認；枚舉成功不等於功能全過（Dot）。

DOT-STATUS 18:06 另指出：GetObjectInfo 欄位錯位（檔名長度在
byte 56、應在 52；ParentObject 應在 38、AssociationType 在 42、
ThumbFormat 應為 16-bit），且 soft_connect／OS descriptor 寫入
失敗被忽略、UDC state 只記錄未判讀。

### 原因與解法（r93）

runtime/kernel/DTB/MAC 與 r92 相同，只換相簿 daemon 與切換腳本：

- 最可疑根因：daemon 在 gadget bind 前啟動，bind 與
  soft_connect 斷開／重連時 bulk endpoint 會報 HUP/ERR 或讀取
  失敗；r91/r92 daemon 在此直接退出，腳本 verify 看到 daemon
  已死就 rollback，選單自動回 OFF。r93 daemon 主機消失只重置
  session、繼續存活，只在 SIGTERM（切 OFF）退出。
- GetObjectInfo 改回 PTP 正確佈局（ParentObject @38、
  AssociationType @42、檔名 @52、ThumbFormat 16-bit），host
  測試新增資料夾 association=1、檔案 parent=1、檔名 offset 驗證。
- MS OS descriptor Reserved1 改為規格值 1；endpoint 改 O_RDWR
  開啟（同 Android MTP），逐一 log 開啟失敗的 errno。
- 腳本啟動前清 stale 狀態（舊 daemon／FunctionFS mount／
  function／link），重試不因 EEXIST 或半死 ep0 失敗；
  modprobe usb_f_fs（builtin 時無害）；SD 掛載改查 /proc/mounts。
- 失敗步驟寫入 `/run/cx10-usb-gallery.fail`；os_desc 與
  soft_connect 寫入結果逐一 log 不再忽略；bind 後等 UDC
  configured 最多 5 秒並 log state，分清「host 沒 configure」
  與「configure 了但 Windows 沒顯示」。

### 自動測試工具 v2

`cx10-usb-gallery-test-v2.exe`（中文）／`-v2-en.exe`
（English version）：同 v1（PnP 快照、SSH log、90 秒枚舉監看），
外加監看後再 SSH 一次——切 ON 自動回 OFF 時網路已恢復，
FAIL_STEP 直接指出失敗步驟。唯讀，不寫入眼鏡。

### 檔案

- `cx10-install-lou-base-r93.exe`（中文）SHA-256
  `e6c4e9190faa8636408d74198d4b7b8b4d1d8981c744ad8b4f2b1dfc15eb19ae`
- `cx10-install-lou-base-r93-en.exe`（English version）SHA-256
  `77fc6c3d311190a8c5d465606c7fa1697e3061c898576a9758d83b42695595ba`
- `cx10-usb-gallery-test-v2.exe` SHA-256
  `ffff90be18e9d9ccb3297cbe5f983f1caeedcbffcf196c131778d5b3669ed3c6`
- `cx10-usb-gallery-test-v2-en.exe`（English version）SHA-256
  `eb0e4cc32d51212e9e7786f606cbee4a5700031824ecbacc5ad27910713912b7`
- `.fwu` 21,569,037 bytes，SHA-256
  `c4bf3b528e564a21b49a9205fe127c62857447c7cbeecbb1615037b38550707f`，
  分區可用上限 21,757,952，headroom 188,915
- daemon `cx10-gallery-mtp`（aarch64 static，663,504 bytes）SHA-256
  `f7b120d6e1b50cfae6973bb1f7e705ac14ada190ec04fe468355f8b933877ce4`
- 原始碼：`tools/cx10-usb-gallery-mtp/`（daemon、切換腳本）、
  `tools/cx10-usb-gallery-test-pc-src/`（自動測試工具 v2）、
  `lou-base/make-lou-base-r93.py`、`build-r93.sh`。
  exe／.fwu／daemon binary 不附 repo。

### 測試步驟

1. 先看 r92 現在檔案總管「本機」是否已有 Ascent Goggles
   Gallery（log 已證 WPD 枚舉）：複製 MP4 播放、試刪應被拒、
   切 OFF 確認網路回來。若又自動回 OFF，跑 test-v2 抓 FAIL_STEP。
2. 刷 r93，確認開機／按鍵／連線正常（USB 相簿預設 OFF）。
3. 再跑自動測試 v2：OFF 開始，監看 90 秒內切 ON，預期偵測到
   PID_0105，檔案總管出現「Ascent Goggles Gallery」，只有
   `Gallery` 與錄影檔；複製 MP4 播放、試刪應被拒。
4. 切 OFF 確認 USB 乙太網路回來；拔插重測 ON／OFF。
5. 把自動測試 log 傳回；若仍自動回 OFF，FAIL_STEP 會指出步驟。

## English

### Hardware result (r92)

r92 was flashed (PC log 2026-12-17 18:07 Taipei, flash and boot
OK), but switching SYSTEM > USB gallery ON fell back to OFF by
itself (user report 18:09) and no gallery device appeared in
Windows. Falling back to OFF means the switch script's start()
returned nonzero and rolled back to the USB network; it is not
slow Windows enumeration; the failing step was not log-proven.
A later auto-test log
`cx10-usb-gallery-test-20261217-181303.log` (18:13 Taipei) then
showed PID_0105 appearing 10 s into the watch with status=OK,
class=WPD: that r92 attempt enumerated and bound the Windows
MTP driver. The pre-watch gallery log over SSH was empty
(possibly cleared by a reboot in between). Explorer visibility,
copy/delete-refusal and OFF network restore are still
unconfirmed; enumeration is not full function (Dot).

DOT-STATUS (18:06) also flagged: GetObjectInfo fields are shifted
(filename length at byte 56, should be 52; ParentObject at 38,
AssociationType at 42, ThumbFormat 16-bit), and soft_connect /
OS descriptor write failures were ignored with UDC state only
logged, not judged.

### Cause and fix (r93)

Same runtime/kernel/DTB/MAC as r92; only the gallery daemon and
switch script change:

- Prime suspect: the daemon starts before the gadget is bound;
  bind and the soft_connect disconnect/reconnect make the bulk
  endpoints report HUP/ERR or fail reads. The r91/r92 daemon
  exited on that, the script's verify saw it dead and rolled
  back, and the menu fell back to OFF. The r93 daemon only
  resets the session on host loss and stays alive until SIGTERM
  (switch OFF).
- GetObjectInfo uses the correct PTP layout (ParentObject @38,
  AssociationType @42, filename @52, ThumbFormat 16-bit); the
  host test now checks folder association=1, file parent=1 and
  the filename offset.
- MS OS descriptor Reserved1 is now the spec value 1; endpoints
  are opened O_RDWR (as Android MTP does) with per-endpoint
  errno logging.
- The script cleans stale state (old daemon / FunctionFS mount /
  function / link) before starting so a retry cannot fail on
  EEXIST or a half-dead ep0; modprobes usb_f_fs (harmless when
  builtin); checks the SD mount via /proc/mounts.
- The failing step is written to `/run/cx10-usb-gallery.fail`;
  os_desc and soft_connect write results are logged, not
  ignored; after bind it waits up to 5 s for UDC configured and
  logs the state, separating "host never configured" from
  "configured but Windows did not show it".

### Auto test tool v2

`cx10-usb-gallery-test-v2.exe` / `-v2-en.exe` (English version):
same as v1 (PnP snapshot, SSH log, 90 s enumeration watch) plus
a second SSH fetch after the watch — when ON falls back to OFF
the network is back and FAIL_STEP names the failing step.
Read-only on the goggles.

### Files

- `cx10-install-lou-base-r93.exe` SHA-256
  `e6c4e9190faa8636408d74198d4b7b8b4d1d8981c744ad8b4f2b1dfc15eb19ae`
- `cx10-install-lou-base-r93-en.exe` (English version) SHA-256
  `77fc6c3d311190a8c5d465606c7fa1697e3061c898576a9758d83b42695595ba`
- `cx10-usb-gallery-test-v2.exe` SHA-256
  `ffff90be18e9d9ccb3297cbe5f983f1caeedcbffcf196c131778d5b3669ed3c6`
- `cx10-usb-gallery-test-v2-en.exe` (English version) SHA-256
  `eb0e4cc32d51212e9e7786f606cbee4a5700031824ecbacc5ad27910713912b7`
- `.fwu` 21,569,037 bytes, SHA-256
  `c4bf3b528e564a21b49a9205fe127c62857447c7cbeecbb1615037b38550707f`,
  partition usable limit 21,757,952, headroom 188,915
- daemon `cx10-gallery-mtp` (aarch64 static, 663,504 bytes) SHA-256
  `f7b120d6e1b50cfae6973bb1f7e705ac14ada190ec04fe468355f8b933877ce4`
- Sources: `tools/cx10-usb-gallery-mtp/`,
  `tools/cx10-usb-gallery-test-pc-src/` (auto test v2),
  `lou-base/make-lou-base-r93.py`, `build-r93.sh`.
  No exe/.fwu/daemon binary in the repo.

### Test steps

1. First check Explorer > This PC on r92 for Ascent Goggles
   Gallery (WPD enumeration is log-proven): copy an MP4, delete
   must be refused, switch OFF and confirm the network returns.
   If it falls back to OFF again, run test-v2 for FAIL_STEP.
2. Flash r93; confirm boot/keys/link (gallery defaults OFF).
3. Run auto test v2 again: start OFF, switch ON within the 90 s
   watch; expect PID_0105 and "Ascent Goggles Gallery" in
   Explorer with only `Gallery` and recordings; copy an MP4 and
   play it, delete must be refused.
4. Switch OFF, confirm USB Ethernet returns; replug, repeat.
5. Send the auto-test log back; if it still falls back to OFF,
   FAIL_STEP names the step.
