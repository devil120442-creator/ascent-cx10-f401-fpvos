# CX10 天空端音頻部署工具 v7（候選版，未實機確認）

日期：2026-12-15

## 原因

v6 在一次部署中，裝置上的音頻版 `kestrel-air` 大小（124972 bytes）與 md5 都與預期完全吻合，代表部署本體已經正確落地；但備份檔大小的 SSH 讀取連續 10 次都回空白（USB gadget SSH 輸出截斷/空白的已知現象），v6 把「備份大小讀不到」也當成部署失敗條件，於是誤報「deploy not confirmed」。

該台已部署成功的裝置不需要重跑。

## 解法（v7，phase2-v7）

- 部署判定只看本體：`kestrel-air` 的 size **且** md5 都吻合才算成功；任一不符或重試後仍讀不到，維持失敗、不盲目重跑寫入。
- 備份大小讀不到（空白或 0）改為**警告**，不再擋下已驗證的部署，工具會繼續重開機；警告文案提醒退回（rollback）前先確認備份存在。
- 備份大小的 `wc -c` 讀法失敗時，先用 `ls -l` 解析備援讀一次（同樣有哨兵字串與空白重試），讀得到就以該值為準、不發警告。
- 中文版與英文版同步更新，版號 `phase2-v7`；不覆蓋 v6。

## 檔案

- `upstream-integration/cx10-air-audio-deploy-v7.exe`（中文，4851200 bytes，SHA-256 `d0256d68db48a813144b058d41190138c48e9aa8e9ef436ddddfa2c41d24b6c8`）
- `upstream-integration/cx10-air-audio-deploy-v7-en.exe`（英文，4851200 bytes，SHA-256 `0913a238bfdc1e61df27c44eac8c9fc8bf901587ede3fdc81244274b8843db5e`）
- 原始碼：`upstream-integration/cx10-air-audio-deploy-pc-src/`（`verifyDeploy` / `parseLsSize` / `readBackupSizeAlt`，含單元測試）

## 驗證狀態

- `go vet`（中/英）與 `go test`（中/英）通過；測試涵蓋：size+md5 吻合＋備份空白 → 成功＋警告、size/md5 不符或讀不到 → 失敗、備份存在 → 成功無警告、`ls -l` 解析（含備份不存在與誤認本體行）。
- 兩支 exe 均為 PE32+ x86-64 Windows 主控台程式，內含 `phase2-v7` 與各自語言的警告文案。
- **候選版，未實機確認**：尚未在天空端上實際跑過 v7；下次部署或退回時以 log 判讀。

---

## English summary

**cx10-air-audio-deploy v7 (candidate, not hardware-verified).** In v6, a deploy whose installed `kestrel-air` size (124972 bytes) and md5 both matched exactly was still reported as "deploy not confirmed" because the backup-size SSH read returned blank 10/10 times (known USB-gadget SSH truncation). That unit is already deployed and does not need re-running. v7 gates success only on the deployed binary's size **and** md5 (mismatch/unreadable still fails, no blind re-write); an unreadable/zero backup size is now a warning only, after an alternate `ls -l` parse attempt. Chinese and English builds (`phase2-v7`) are in `upstream-integration/`; `go vet`/`go test` pass for both languages. Not yet run on hardware.
