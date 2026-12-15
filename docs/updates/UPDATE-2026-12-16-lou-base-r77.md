# lou-base r77（2026-12-16）錄影編號檔名接回，候選未實機

## 原因
Rebase 後錄影檔名回到上游時間戳 `fpvOS_YYYYMMDD_HHMMSS.mp4`。
使用者指示先做錄影編號（多選匯出、錄影延遲/防誤觸已刪除不做）；
r76 音頻使用者已實機確認有聲音。

## 解法
- 新檔 `dvr/recording_name.hpp`（r21 實作移植＋RAW 擴充）：
  `fpvOS_NNNN.mp4`（FPV）、`fpvOS_NNNN_screen.mp4`（SCREEN）、
  RAW 為 `fpvOS_NNNN.h265`；下一號＝卡上最高號＋1，telemetry
  sidecar 也計入，刪掉的編號不重用（避免對上殘留 sidecar）。
- 只有完全符合編號形狀的檔名才計數：舊時間戳檔
  `fpvOS_20261213_120000.mp4`/`.log` 不會被讀成編號 20261213
  （r21–r25 的 sscanf bug，舊卡會讓錄影開不了檔）。
- 兩條錄影路徑都改：Ascent 實際路徑 StreamRecorder
  （O_EXCL 建立不變，撞名取下一號）與 DVR/DvrRecorder
  （含參數集改變 split 的下一檔、--dvr 路徑）。
- 相簿排序：編號檔無時間戳，依 mtime 新到舊（同秒以檔名
  大號在前）；loop 刪除仍認 `fpvOS_` 前綴；SD log 維持時間戳
  檔名（記錄開機時刻，編號表達不了）。
- diff：analysis/lou-base/r77-numbered-names.patch（tracked
  累積，含先前音頻等同檔變更）；新增檔 recording_name.hpp、
  tools/test/recording_name_test.cpp。

## 驗證（host，未實機）
- 交叉編譯 481 目標通過（僅 hwclock warning）。
- 主機 recording_name_test 通過：編號解析、時間戳不誤讀、
  sidecar 佔號、刪除不重用、screen/RAW 命名。
- go vet/test 中英 PASS（安裝工具）。

## 已知缺口
- 偶爾通電無 beep 不開機待查，不含此版；另有一鍵探測工具
  cx10-nobeep-probe.exe（見 UPDATE-2026-12-16-nobeep-probe.md）。
- radio_fw 顯示、persist 診斷仍未接回。
- 多選匯出、錄影延遲/防誤觸：使用者刪除，不做。

## 檔案
- cx10-install-lou-base-r77.exe（中文）SHA-256 c9b17010da6a266585c39d85d19b02a545de8d167bc03b4e2d7520dd280e04bb
- cx10-install-lou-base-r77-en.exe（English）SHA-256 b2dc7f30f76f90a046ff23324634d240158562f17d1b2f55b6cbc02cdc6d537a
- fpvos-cx10-lou-base-r77.fwu 21,227,369 bytes SHA-256 b209cbf2666303ca1c3228acfc5371b05eb471a2f05b1da6f1c77f5604373270（餘裕 530,583）
- runtime 瘦身 8,040,448 bytes SHA-256 3df285fdf850c4a359f92ceb7ff492fe53b760c3597e8bbe7b3d44faf06f85b6

判讀：刷 r77 後錄兩段，檔名應為連續編號 fpvOS_NNNN.mp4
（接續卡上既有最高號，舊時間戳檔不影響）；相簿最新在前；
錄音 ON 仍有聲音。異常退 r76（音頻已確認）或 r67。
