# lou-base r63：掛載內部 /persist（候選版，未實機確認）

## 實機回報（2026-12-15 15:42，r62、無記憶卡）

bind 後關機重開不重連，狀況依舊。log
`cx10-link-diag-20261215-154232.log`：`SD: no card`、
`paired air units count=0`、無任何 mirror/persist 行。

## 原因

lou-base 從未掛載 `/persist`：rootfs 內沒有 ubiattach/ubifs 掛載，
`/persist` 目錄甚至不存在。r62 鏡像 `mkdir("/persist/fpvos")` 因父目錄
不存在失敗、寫入失敗又靜默（只印成功），配對只存在 ramdisk/tmp，
重開即失。S43 的 `/persist/fpvos/radio-fw` 旗標同樣一直是暫存。

## 解法

1. 新增 `S42cx10-persist`：開機以 MTD 名稱找 `fpv_data`，
   `ubiattach` 後掛 UBIFS 到 `/persist`（S43/S46 之前）。
   絕不 format；失敗印阻擋原因並寫狀態檔。
2. runtime：鏡像失敗印 `paired list mirror FAILED ... errno mounted=`，
   載入印 `persist peer load: mounted= mirror_peers=`；
   狀態檔 `/run/kestrel-gnd/persist-status`。
3. 螢幕：配對選單列顯示 `PERSIST NOT MOUNTED` / `PEER MIRROR FAILED`。
4. S46 遲掛載 watcher relink 後驗證 readlink 才印成功（Dot 重現誤報）。

安裝工具 quiesce 已支援卸載 /persist＋分離 fpv_data UBI。

## 檔案

- `cx10-install-lou-base-r63.exe`（中文，自用）SHA-256 `2dca176fad812c834dca96b7187963e13ce7f2f1e69b619ee1114b01fbaa1437`
- `cx10-install-lou-base-r63-en.exe`（English version）SHA-256 `87a5f04e523ecffefe24539a0aed672e337463db1f9088687042fd50b894970d`
- `fpvos-cx10-lou-base-r63.fwu` 21,628,339 bytes SHA-256 `4e54477f1266049cc461df5668f46977a35c7c80a4f014724d9a4ca5863e4fca`
- runtime SHA-256 `45aea1c7f2f43f7f66454e18ea4cefdc282a45172e92025da9fae2c3be379f96`

runtime aarch64 gcc 建置成功；go vet 中英 + test PASS。

## 判讀

1. 刷 r63（可無 SD），bind 一次確認連上。
2. 關機重開、不 bind：應自動連上約 10 秒，log
   `cx10-persist: PERSIST OK`、`paired list mirrored ... mounted=1`、
   `persist peer load: mounted=1 mirror_peers>=1`、`count>=1`。
3. 若螢幕配對列顯示 `PERSIST NOT MOUNTED`：fetch log 看
   `cx10-persist:` 阻擋原因（mtd/attach/mount 哪一步）。
4. 異常退回 r62/r59/r58/r23。
