# lou-base r64：上游單一副本配對保存（候選版，未實機確認）

使用者 2026-12-15 16:17 決定跳過 r63 實測，直接做 r64 上游模型。

## 原因

配對/設定原本存 SD（`/mnt/sd/fpvos/kestrel`），無 SD 退暫存 `/run`，
眼鏡重開即失、需再 bind（r59–r62 實機）。r62 鏡像到
`/persist/fpvos/peer` 再合併的雙副本模型有解除配對後舊副本復活
風險，且 lou-base 從未掛載 `/persist`，鏡像實際寫入 ramdisk。

## 解法（上游 fpvOS next 模型）

1. `/var/lib/kestrel` 直接 symlink 到 `/persist/fpvos/kestrel`
   （內部 fpv_data UBIFS），配對/設定單一權威副本，不依賴 SD；
   SD 只管錄影（`persistent` marker，遲插 watcher 只設 marker，
   不再 relink state、不合併 peer）。
2. `S42cx10-persist` 嚴格核對（上游 `S46kestrel-state-ubifs` 做法）：
   MTD 名稱 `fpv_data` 唯一＋大小 23068672（0x1600000，原廠
   inventory）、EC header `UBI#` 才 attach、volume 以 sysfs
   mtd 對應查找（不假定 `ubi0_0`）、volume 名稱 `fpv_data`
   （實機 log 證實）、`ro_mode=0`、mount 後 `/proc/mounts`
   驗證 rw ubifs。絕不 format/resize。設定檔
   `/etc/default/kestrel-state` 同上游 Ascent VRX 值。
3. runtime 拿掉鏡像合併：`load/save_native_peers` 只讀寫單一
   配對檔；log 印 `pairing load/save ... persist_mounted=`，
   螢幕配對列顯示 `PERSIST NOT MOUNTED` / `PEER SAVE FAILED`。
   r61 空清單 5 秒重讀保留，但只讀單一副本，不再合併 SD peer。
4. 一次性種子：內部 state 無 `receiver.conf`/`peer` 且 SD 有舊
   state 時，複製一次到內部；之後內部權威，舊 SD peer 永不再
   合併。內部不可用時 RAM fallback 並明示暫存（上游行為）。
5. kernel/DTB/radio 不變；音頻/中文/時鐘/錄影/統一 peer search
   保留。S43 radio-fw 旗標改落在已掛載的 `/persist`，跨重開保留。

## 檔案

- `cx10-install-lou-base-r64.exe`（中文，自用）SHA-256 `36df7b3fc6bcb8a90cdf83472df6e247d1bc5dfdddc2b79494e16124f5f687a7`
- `cx10-install-lou-base-r64-en.exe`（English version）SHA-256 `8baba6944ab95f4c6c7cdbec4880b1234c7968d62f3b008216462f6227c764d6`
- `fpvos-cx10-lou-base-r64.fwu` 21,629,378 bytes SHA-256 `4315b0f2a804b65847bed067a766685df59e86983a1df96034df330f33399953`
- runtime SHA-256 `9e273f28d5e853dba682af9c0c310db2279e0a05e65eebd0c9b536a34e9519e8`

runtime aarch64 gcc 建置成功；S42/S46 `sh -n` PASS；
go vet 中英 + test PASS。

## 判讀

1. 刷 r64（可無 SD），bind 一次確認連上。
2. 關機重開不 bind，應自動連上約 10 秒；log 應有
   `cx10-persist: PERSIST OK (fpv_data mtd… ubifs)`、
   `settings and pairing saved in internal storage`、
   `paired air units count>=1`。
3. 第二台同驗；解除配對後冷啟不應復活舊配對。
4. 若螢幕顯示 `PERSIST NOT MOUNTED`，fetch log 看 S42 阻擋原因
   （名稱/大小/EC/volume/ro 哪一項不符）。
5. 異常退回 r63/r59/r58/r23。

未實機確認前，「無 SD 可連、換卡不影響配對」為設計目標。
