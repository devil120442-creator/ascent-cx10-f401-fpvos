# UPDATE 2026-12-13 回原廠一鍵工具

`cx10-restore-stock.exe`（中文）/ `cx10-restore-stock-en.exe`
（English version）：寫回原廠 18.21.17 kernel+dtb，重開機進
原廠系統。stock rootfs（userapp0）與 fpvOS bank 皆不寫，
日後可再刷 fpvOS。

流程比照 install 工具：身份/掛載檢查 → quiesce 或 clean 進
recovery → backend preflight（GPT/bank）→ verify → 安全檢查
全通過直接寫入（無 YES/y）→ 寫後比對 → 自動 reboot 錄
UART boot log 進同一份 log。任一檢查失敗即停、不寫入；
寫入失敗 backend 以 RAM 備份還原受影響區域。

- exe SHA-256：中文 `b9b4f1e4…74f3`、英文 `2a0d9408…11d4a`
- 內嵌 restore 封包 SHA-256 `2d48af7b…add7`
- host mock NAND 測試通過（kernel/dtb 逐 byte、fpvOS bank
  未動、竄改拒絕）；go vet 中/英、go test PASS

風險：回原廠路徑未實機驗證。穩定外接供電，寫入中勿斷電；
回原廠後可能需重新配對，可再跑官方 SD 更新確認完整性。
異常保留 log 回報，勿反覆刷入。
