# UPDATE lou-base r11（2026-12-13）：DVR 選單 Auto Record 開關

## 結論
- 選單不是設定檔驅動：kestrel-gnd（GPLv3）C++ 編譯期定義
  （`hud/osd_menu_rows.cpp` kTabDvr）。r11 直接改 runtime 原始碼重編。
- DVR 選單新增 **Auto Record** 列（Source 下一列）：左右鍵選
  ON/OFF、OK 套用，存 `dvr_auto_record`（receiver.conf，預設 ON）。
- 原生觸發：`frame_timers()` armed 轉換 0→1 且開關 ON 且未錄影
  → `DvrRecorder::toggle()` 開始；1→0 只停 auto-record 自己
  開始的錄影（手動 REC 開始的不會被上鎖停掉）。開機首個狀態不觸發。
- r10 的 S65 log 監看退役為 no-op，避免雙重 toggle 抵銷。
- Format DVR 列 index 3→4 相關三處同步修正。
- patch：`upstream-integration/patches/kestrel-dvr-auto-record.patch`
  （含 gnd401 panel 既有修改的完整 diff，基底 kestrel-gnd ac54934b）。

## 交付
- `fpvos-cx10-lou-base-r11.fwu` 21,320,314 bytes
  SHA-256 `410975ae906f5355832aa457ec9a019d376177cb798352b307eda9b4cc326470`
- runtime squashfs 8,146,944 bytes
  SHA-256 `a94c38f48fc976ea692709732607e099576eda905c2facb34ec0782d1cf24057`
- 打包腳本 `analysis/lou-base/make-lou-base-r11.py`
- install exe 未交付：與並行 r12 中文化任務共用 build.sh/exe，
  需合併（zh runtime 套 auto-record patch 重編）後一併出。

## 驗證步驟
1. DVR 選單見 Auto Record ON/OFF，左右鍵+OK 切換，log
   `menu: auto record ON/OFF`，重開機保留。
2. ON：Open8030 配 fpvOS 天空端解鎖 → 自動錄影
   （log `auto-record: armed, recording started`），上鎖停止。
3. OFF：解鎖不錄影。手動 REC 錄影中上鎖不停止。
