# CX10 錄影強制診斷 log 判讀（2026-12-13 20:49，lou-base r28）

Log：`cx10-record-force-20261213-204946.log`（使用者上傳）

## 結論先講

這次 log **不是儲存故障、也不是實體 REC 按鍵故障**，而是**當時無影像，錄影被防誤按正確擋下**；同時工具本身有兩個判讀缺陷，已修成 v2（見下）。r28 的 socket 死鍵（FORCE-DEAD-KEY）是已知問題、r29 已修但**尚未實機刷**，本次不做 r30。

## 證據（log 實際內容）

- SD：exfat rw 掛載正常，`recordings` 目錄正確（`/mnt/sd/fpvos/recordings`）。
- 前面板 ADC 已 recovered，實體 REC 有到：`panel: key=rec`。
- record toggle：`storage_ready=1`、free 約 63GB，但 `video_fresh=0`、`arm=-1`，被 `No video link` 擋下。
- 當時 uptime 僅約 20 秒、`video_fps=0`、link not linked、no video yet —— 天空端尚未連上/畫面未出來。

→ 無影像時不給錄，是正確的防誤按行為；不能由此宣稱錄影路徑故障。

## 原因（工具缺陷）

1. **強制觸發前未等影像**：舊工具不檢查 `video_fps` 就送 record，無影像時觸發必被擋，判讀卻給 `[FORCE-DEAD-KEY]`，把「無影像」誤導成「死鍵/錄影故障」，掩蓋了真正原因（天空端未連上）。
2. **WRITE-SKIP 摘要原因寫錯**：舊 `.cx10-write-test` 殘留檔使實際結果是 `WRITE_TEST=SKIP test-file-already-exists`，摘要卻寫「SD 未 rw 掛載或 recordings 目錄不存在」，與實際不一致，會誤導去查掛載。

## 解法（v2 工具，已改）

改 `upstream-integration/cx10-record-force-pc-src/`（`main.go`/`lang_zh.go`/`lang_en.go`/`main_test.go`/`build.sh`），中英同步：

- 強制觸發前輪詢 status 等 `video_fps>0`（30 次 × 2 秒，約 60 秒），畫面提示開天空端等畫面出來；逾時仍 0 則主判讀 **`[NO-VIDEO]`**（無影像防誤按擋下，先確認天空端開機/畫面/等連線），不送觸發、不宣稱錄影路徑故障。
- `[FORCE-DEAD-KEY]` 僅在**有影像**、keys 計數增加、且觸發後 log 無 `record: toggle` 時才給；觸發後判讀只看觸發後新增的 log 行（log 行數 mark），舊行不干擾。區分 r28 死鍵與無影像。
- 寫入測試改唯一檔名 `.cx10-write-test-$$`；殘留 `.cx10-write-test` 僅在**確切路徑且為一般檔案（非 symlink/目錄）**時安全刪除（`[WRITE-STALE-CLEANED]`），非一般檔案保留並回報（`[WRITE-STALE-KEPT]`）。
- `[WRITE-SKIP]` 摘要依實際原因分開寫：`not-rw-mounted` / `recordings-dir-missing` / `test-file-already-exists` / 其他，摘要與實際一致。
- log 檔名改 `cx10-record-force-v2-*.log`，避免與舊版混淆。

交付（`upstream-integration/`）：

| 檔案 | SHA-256 |
|---|---|
| `cx10-record-force-v2.exe`（中文） | `848a5abacdfc4fca3350434b9532c491545bbd94189af24fca963244d4a2a89a` |
| `cx10-record-force-v2-en.exe`（English version） | `09f8de103d250309e0c160787f3017e8f34deb70d7e238f7e23f5da176e773ab` |

## 下一步（使用者實機）

1. **刷 r29**（修 r28 socket 死鍵；尚未刷，本次未做 r30、未改韌體）。
2. **天空端開機、畫面出來後等 10–20 秒**（連線穩定、`video_fps>0`）再操作，不要開機 20 秒內就按。
3. 先按**實體 REC 錄 30 秒**再停，確認 recordings 有新檔、能播放。
4. 再跑 **v2 工具**（`cx10-record-force-v2.exe`，天空端保持開機有畫面）：預期 `[FORCE-OK]` + `[FORCE-STOP-OK]`、`[WRITE-OK]`（殘留檔會被自動清並顯示 `[WRITE-STALE-CLEANED]`）。若仍 `[NO-VIDEO]`，先查天空端供電/配對/頻道，不要判錄影故障；把 v2 log 傳回。

## 驗證狀態

- **host-verified**：`gofmt` 無差異、`go vet` 中英 PASS、`go test` 中英 PASS（15 項，含新增：skip 原因區分、stale 清理判讀、唯一檔名/刪除守衛、無影像永不判死鍵、有影像才判死鍵、等影像輪詢/逾時）；寫入測試 shell 以本機模擬驗證三種情況（殘留一般檔→清掉且測試成功、殘留 symlink→保留且測試成功、無殘留→測試成功，皆無檔案殘留）；兩支 exe 為 Windows x64 PE32+，SHA-256 如上。
- **未實機確認**：v2 尚未在 CX10 上跑；r29 尚未刷，`[FORCE-OK]` 為預期結果、非已驗證。實機結果以使用者刷 r29 後的 v2 log 為準。
