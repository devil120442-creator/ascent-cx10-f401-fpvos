# lou-base r61：配對清單重載（候選版，未實機確認）

## 原因（r60 實機 log 判讀）

r60 圖傳連不上：`paired air units count=0`、`peer=0/0 ls=0` 持續掃頻。
安裝 log 顯示開機 `SD: no card; persistent storage unavailable`、
`Kestrel: no writable SD; settings are temporary`。配對清單與設定在
SD 的 `/mnt/sd/fpvos/kestrel`，SD 未掛載時狀態退回暫存目錄，
`peers_` 開機即空，搜尋沒有對象。

**BB_SET_CANDIDATES 沒有清空清單**：log 無任何 BB_SET_CANDIDATES 行，
`push_candidates()` 有 `peers_.size() < 2` 保護直接返回，清單在
connect 之前就已是空的。統一搜尋本身未被驗證到。

## 解法

1. runtime：`peers_` 空時每 5 秒重讀配對檔（`/var/lib/kestrel/peer`
   與 `/mnt/sd/fpvos/kestrel/peer`）及設定中的 sky_ 條目，出現即採用：
   BB_SET_AP_MAC 命名第一顆、`push_candidates("reload")` 送清單。
2. S46 遲掛載 watcher：SD 未掛載時背景 2 分鐘每 5 秒重試掛載，
   成功後 relink `/var/lib/kestrel` 到 SD 狀態。
3. r60 統一 peer search 與 8 秒 fallback 輪換保留不變；音頻/中文/
   時鐘/錄影保留。kernel/DTB/radio 不變。

## 檔案

- `cx10-install-lou-base-r61.exe`（中文，自用）SHA-256 `1378612808d4812a2eae0aa94983b7601f15f510f48346affc577d090447d08e`
- `cx10-install-lou-base-r61-en.exe`（English version）SHA-256 `330ae12514f8486bf2dde9837b2f0c1e4fd6c2cdd43cf6c30ae897f04b749bc3`
- `fpvos-cx10-lou-base-r61.fwu` 21,626,644 bytes SHA-256 `055fb8651c0ac23d18a949e4f7f92aac40b1f3f62bf768909cf150d256b2e4de`
- runtime SHA-256 `c2f372a71dfab92994c35c01efb528bb8cbcc2939195753119f151de813db7dd`

runtime aarch64 gcc 建置成功；go vet 中英 + test PASS。

## 判讀

1. 先確認 SD 卡有插好、接觸正常，刷 r61 重開：應連上，log
   `paired air units count>=1`。
2. 遲插測試：無 SD 開機，2 分鐘內插 SD，應出現
   `paired list reloaded` 後連上。
3. 多顆配對非上次那顆計時，驗 r60 統一搜尋（`BB_SET_CANDIDATES rc`）。
4. 若 SD 仍讀不到，log 會持續 count=0：換卡/清接觸點，或重新配對。
5. 異常退回 r59/r58/r23（r60 同樣受 SD 問題影響，勿退 r60 判連線）。
