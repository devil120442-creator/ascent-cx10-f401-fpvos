# lou-base r91：USB 相簿（僅讀相簿資料夾）/ USB gallery (gallery folder only, read-only)

候選版，尚未實機確認。異常退 r90／r89／r67。
Candidate, not yet hardware-confirmed. Fall back to r90/r89/r67 on any issue.

## 中文

### 做什麼

SYSTEM > USB 相簿（預設 OFF）開啟後，USB 線連 PC，Windows 檔案總管會出現
MTP 裝置「Ascent Goggles Gallery」，裡面只有一個 `Gallery` 資料夾，內容是
相簿錄影（`.mp4`／`.h265`）與遙測 sidecar（`.telemetry.jsonl`），可直接
複製到 PC，不用拔 SD 卡。

範圍由眼鏡端強制，不是靠 PC 自律：

- 只能讀相簿資料夾。SD 卡其他資料夾、縮圖（`.thumbs`）、log、設定都不出現；
  MTP 沒有路徑參數，沒有目錄穿越面；symlink 不列入。
- 唯讀：寫入、刪除、搬移、複製進來、格式化一律拒絕（AccessDenied），
  storage 宣告 read-only without deletion、物件 ProtectionStatus=1。
- 開啟期間 USB 網路（SSH／USB 直播／PC 螢幕）暫停：gadget 從 NCM+ACM
  切成 MTP-only，Windows 綁定最乾淨、不會跟快取的 NCM 複合裝置混淆。
  切 OFF 恢復 USB 網路；重開機也自動恢復（設定 session-only，啟動時
  強制 OFF），USB 網路永遠是救援路徑。
- 錄影中、相簿回放中、USB 直播 ON、PC 螢幕使用中時拒絕開啟，避免默默
  斷掉正在進行的功能。沒插 SD 卡或卡上沒有相簿資料夾時開啟失敗並自動
  恢復 USB 網路。
- replug watchdog 在相簿模式期間不重綁 gadget（usb0 carrier 消失是
  設計如此），OFF 時由切換腳本自己恢復 NCM+ACM、usb0 位址與 DHCP；
  切換任一步失敗自動 rollback。

### 為什麼不是 USB 隨身碟模式

lou kernel 有 FunctionFS（`CONFIG_USB_CONFIGFS_F_FS=y`），沒有 mass-storage
function；而且 mass storage 暴露的是整張卡的 block device，違反「只能讀
相簿資料夾」，PC 還可能寫壞檔案系統。MTP responder（`cx10-gallery-mtp`，
host 協定測試通過：只列 mp4+遙測、txt／縮圖／symlink 隱藏、刪除與寫入
拒絕且串流保持同步）自己決定每個物件能不能被看見與讀取。

### 檔案

- `cx10-install-lou-base-r91.exe`（中文）SHA-256
  `2d1f64503a49606222cd5ccee4cbc9ae77ba66c6585ca4c68dc32fa9af484808`
- `cx10-install-lou-base-r91-en.exe`（English version）SHA-256
  `5c21f69b5ebf323f84a065f1cc2d2cb112dbd1beccf0957537c0c354230f65c3`
- `.fwu` 21,565,833 bytes，SHA-256
  `5c06bf69e43f220a48e9a49661d544d03fe1004bbff4fde199a867ce2d321d3f`，
  分區可用上限 21,757,952，headroom 192,119
- runtime squashfs SHA-256
  `41b905addbe8128aaaab930ac1e6b321d6e6cd3a6972f89a45725dc2559bc7c8`
- daemon `cx10-gallery-mtp`（aarch64 static，663,504 bytes）SHA-256
  `559bd3a44f5275f2af597c5e30c93f4187d6ee28aca0f46315515960edcae6fd`
- 原始碼：`tools/cx10-usb-gallery-mtp/`（daemon、gadget 切換腳本、build.sh）、
  `tools/cx10-usb-watch-src/`（watchdog marker 版）、
  `patches-r91-usb-gallery.patch`（runtime 三檔完整 patch）、
  `make-lou-base-r91.py`、`build-r91.sh`。exe／.fwu／daemon binary 不附 repo。

### 測試步驟

1. 刷 r91，確認開機、按鍵、連線正常（USB 相簿預設 OFF，USB 網路照舊）。
2. SYSTEM > USB 相簿切 ON，USB 資料線連 PC。
3. Windows 檔案總管應出現「Ascent Goggles Gallery」，只有 `Gallery`
   資料夾與錄影檔；複製一個 MP4 到 PC 播放。
4. 試刪除或複製檔案進去，應被拒絕；確認看不到 SD 卡其他資料夾。
5. 切 OFF，確認 USB 乙太網路回來（SSH／USB 直播可用）。
6. 拔插 USB 線各一次重測 ON／OFF；錄影中嘗試開啟應被拒絕。
7. 若檔案總管顯示未知裝置、空資料夾、或 OFF 後網路不回來，拍照片並
   附 `/run/cx10-usb-gallery.log`（OFF 恢復網路後 SSH 讀取）。

## English

### What it does

SYSTEM > USB gallery (default OFF): with it ON and a USB data cable to a
PC, Windows Explorer shows an MTP device "Ascent Goggles Gallery" with a
single `Gallery` folder containing the recordings (`.mp4`/`.h265`) and
telemetry sidecars (`.telemetry.jsonl`), copyable straight to the PC
without removing the SD card.

The scope is enforced on the goggles, not by PC good behaviour:

- Gallery folder only. Other SD folders, thumbnails (`.thumbs`), logs and
  settings never appear; MTP has no path parameter, so there is no
  traversal surface; symlinks are not listed.
- Read-only: write/delete/move/copy-in/format are refused
  (AccessDenied); the storage declares read-only without deletion and
  objects carry ProtectionStatus=1.
- While ON, the USB network (SSH/USB stream/PC screen) pauses: the
  gadget switches from NCM+ACM to MTP-only so Windows binds cleanly
  without confusing it with the cached NCM composite. OFF restores the
  USB network; a reboot also restores it (the setting is session-only
  and forced OFF at start), so the USB network stays the rescue path.
- Enabling is refused while recording, during gallery playback, with
  the USB stream ON, or while the PC screen is active, instead of
  silently dropping them. With no card or no gallery folder, enabling
  fails and the USB network is restored automatically.
- The replug watchdog does not rebind the gadget during gallery mode
  (usb0 carrier is gone by design); the switch script restores
  NCM+ACM, the usb0 address and DHCP on OFF, and rolls back on any
  failure mid-switch.

### Why not USB mass storage

The lou kernel has FunctionFS (`CONFIG_USB_CONFIGFS_F_FS=y`) and no
mass-storage function; mass storage would also expose the whole card as
a block device, violating "gallery folder only", and a PC could corrupt
the filesystem. The MTP responder (`cx10-gallery-mtp`, host protocol
test passing: only mp4+telemetry listed, txt/thumbs/symlink hidden,
delete/write refused with the stream staying in sync) decides itself
what is visible and readable.

### Files

- `cx10-install-lou-base-r91.exe` (Chinese) SHA-256
  `2d1f64503a49606222cd5ccee4cbc9ae77ba66c6585ca4c68dc32fa9af484808`
- `cx10-install-lou-base-r91-en.exe` (English version) SHA-256
  `5c21f69b5ebf323f84a065f1cc2d2cb112dbd1beccf0957537c0c354230f65c3`
- `.fwu` 21,565,833 bytes, SHA-256
  `5c06bf69e43f220a48e9a49661d544d03fe1004bbff4fde199a867ce2d321d3f`,
  partition usable limit 21,757,952, headroom 192,119
- runtime squashfs SHA-256
  `41b905addbe8128aaaab930ac1e6b321d6e6cd3a6972f89a45725dc2559bc7c8`
- daemon `cx10-gallery-mtp` (aarch64 static, 663,504 bytes) SHA-256
  `559bd3a44f5275f2af597c5e30c93f4187d6ee28aca0f46315515960edcae6fd`
- Sources: `tools/cx10-usb-gallery-mtp/` (daemon, gadget switch script,
  build.sh), `tools/cx10-usb-watch-src/` (watchdog marker version),
  `patches-r91-usb-gallery.patch` (complete three-file runtime patch),
  `make-lou-base-r91.py`, `build-r91.sh`. No exe/.fwu/daemon binary in
  the repo.

### Test steps

1. Flash r91; confirm boot, keys and link (USB gallery defaults OFF,
   USB network as before).
2. SYSTEM > USB gallery ON, USB data cable to the PC.
3. Explorer should show "Ascent Goggles Gallery" with only the
   `Gallery` folder and recordings; copy an MP4 to the PC and play it.
4. Try deleting or copying a file in: both must be refused; confirm no
   other SD folders are visible.
5. Switch OFF and confirm the USB Ethernet is back (SSH/USB stream).
6. Replug once and repeat ON/OFF; enabling while recording must refuse.
7. If Explorer shows an unknown device, an empty folder, or the network
   does not return after OFF, send a photo plus
   `/run/cx10-usb-gallery.log` (read over SSH after OFF restores it).
