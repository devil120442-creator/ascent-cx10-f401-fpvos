# lou-base r62：配對清單內部持久化（候選版，未實機確認）

## 實機回報（2026-12-15 13:10）

依然連不上，但兩邊 bind 後就可以；飛機斷電再重連約 10 秒，兩台都一樣；
眼鏡重開機後又是一樣狀況（需再 bind）。

## 判讀（原因）

配對未跨眼鏡重開機保留。配對清單寫入位置是
`/var/lib/kestrel/peer`，而 `/var/lib/kestrel` 是 S46 開機時決定的
symlink：SD 有掛載才指向 `/mnt/sd/fpvos/kestrel`，否則指向暫存
`/run/kestrel-state`。r60 log 已證明開機 `SD: no card; persistent
storage unavailable`、`Kestrel: no writable SD; settings are temporary`，
所以 bind 把 peer 寫進 tmp：同一次開機內飛機斷電重連正常（清單在
記憶體＋tmp），眼鏡一重開 tmp 清空、清單消失，只能再 bind。
r61 的重載只能採用「已存在於 SD 的清單」，清單從未寫進 SD 就救不回。
radio/頻道/天空端正常（bind 後立刻連、重連 10 秒、兩台一致）。

附帶提醒：SD 未掛載同時代表錄影不可用、設定暫存；請確認 SD 有插好、
接觸與檔案系統正常。但配對不應依賴 SD，故 r62 改內部持久化。

## 解法

runtime（`radio/native_pairing.hpp`）：

1. 每次儲存配對清單時，除了原路徑，鏡像一份到內部 NAND
   `/persist/fpvos/peer`（UBI，與 S43 radio-fw 同一持久區）。
2. 載入配對清單時合併 `/persist/fpvos/peer`（開機建構與 r61 每 5 秒
   重載都走同一載入函式），無 SD 也能採用。
3. 開機若清單非空，同步回寫兩處，任一來源恢復的清單都跨重開保留。
4. log 新增 `paired list mirrored to /persist/fpvos/peer (N peers)`。

r61 SD 遲掛載 watcher、r60 統一搜尋＋8 秒 fallback、音頻/中文/時鐘/
錄影保留。kernel/DTB/radio 不變，只換 runtime。

## 檔案

- `cx10-install-lou-base-r62.exe`（中文，自用）SHA-256 `f1efcb8c4932915cd92c594db2eb3c95975cf82d49f82ea84a3989d5cd8353a9`
- `cx10-install-lou-base-r62-en.exe`（English version）SHA-256 `2d73d0370822e29fc8ff61bf1a1ccfa2dc031dcb6b2a2ddc0913fef5d45d6fe9`
- `fpvos-cx10-lou-base-r62.fwu` 21,625,904 bytes SHA-256 `ec57a1b8930d66b0fcde80efd2bfae9a5caa2d6ae50a81cff9aef93b294333ed`
- runtime SHA-256 `f31839f88f16ea9c6c9b105ad357a9f675603ab87f24cccaba3cdd2fca61b3bb`

runtime aarch64 gcc 建置成功；go vet 中英 + test PASS。

## 判讀

1. 刷 r62 後 bind 一次（把清單寫入 /persist），確認連上。
2. 眼鏡重開機、不 bind：應自動連上約 10 秒，log
   `paired air units count>=1` 與 `paired list mirrored`。
3. 第二台同樣 bind 後重開機驗證；多顆配對非上次那顆計時驗統一搜尋。
4. 若重開仍 count=0：fetch log 看 SD 狀態與 mirrored 行，
   代表 /persist 未掛載/不可寫，再查 persist 掛載。
5. 異常退回 r61/r59/r58/r23。
