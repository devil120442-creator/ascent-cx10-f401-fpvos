# lou-base r72（2026-12-15）刷新同步 OFF 保存＋cx10 pacing，候選未實機

## 原因
使用者回報 r71 除 720p60/1080p60 外其他解析度卡，120fps 也卡；
想把 DISPLAY > 刷新同步改 OFF 驗證，選完跳回 AUTO。

1. OFF 跳回 AUTO：CX10 內建 BT.1120 面板無 EDID ID，上游
   `saved_sync()` 在 screen 為空時固定回 AUTO，選單 apply 也只在
   screen 非空時保存，所以 OFF 永遠存不進去。
2. 120 卡：Rebase 上游 73a812c 的 ar9311_screen 在 ratio 2:1
   （120→60）直接 newest-first，相機/面板時鐘漂移就重複＋丟幀
   交替。pre-rebase r21/r22 的 cx10_pacing 未移植。90/100/144
   非整數倍 judder 是物理限制，不在此修。

## 解法
- 設定持久化（app/ascent_main.cpp）：CX10 無 EDID 時 Refresh Sync
  改用固定設定鍵 `display_lock_cx10-f401` 保存；CX10 未保存過時
  預設 OFF（LEAD/FOLLOW 在 CX10 未驗證），選過的值保留。螢幕校準
  仍拒絕（screen 保持空，FOLLOW trim 不在 CX10 啟用）。
- cx10_pacing 移植（display/ar9311_screen.cpp，pre-rebase r21/r22）：
  model 含 Goggles L/CX10/F401 時 trim 固定寫 0、clock lock 不啟動；
  ratio 2:1 且 Refresh Sync OFF 時 held in-order queue（最多 2 張）
  均勻呈現隔幀；LEAD/AUTO 時 pacing 退讓，不疊第二套機制；
  ready 時間記錄與 5 秒 `cx10 pacing [2:1]:` log 接回。
- 基底 r67 fwu 只換 runtime，kernel/DTB/persist/bw_auto/
  Open8030 v0.3.0 原封；runtime 瘦身版（無 ui/1280x720）。
- diff：analysis/lou-base/r72-refresh-sync-pacing.patch
  （app/ascent_main.cpp＋display/ar9311_screen.cpp，含 r68c–r71 累積）

## 檔案
- cx10-install-lou-base-r72.exe（中文）SHA-256 ee4c0d18e7d721f2f2f8cefa295580220d7ef2c0cacc0cee8078db614e4cf11c
- cx10-install-lou-base-r72-en.exe（English）SHA-256 f8defd7463398a7d4fe70bd6e841d2b3f9520dca2f73ee8ab2018b5d18ed99df
- fpvos-cx10-lou-base-r72.fwu 21,127,986 bytes SHA-256 4e49b9fe1b2f78ed696305efd3f52ab1852aa9571121e777f2200b117d0346db（餘裕 629,966）
- runtime 瘦身 7,942,144 bytes SHA-256 188c43143739a94c67872cf2408f53345d6005d894ee446552d1c49b8e5d75d9

交叉編譯 450 目標通過（僅 hwclock system() warning，與舊版
相同），go vet/test 中英 PASS。
判讀：刷 r72 後刷新同步預設 OFF，選 AUTO/LEAD 再選回 OFF 不跳回、
重開機保留；864p120/1080p120 看卡頓是否改善，log 有
`cx10 pacing [2:1]:` 與 trim held at 0。異常退 r67。
