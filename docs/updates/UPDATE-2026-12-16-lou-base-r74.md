# lou-base r74（2026-12-16）全說明中文化＋字形補齊，候選未實機

## 原因
r73 仍有說明英文：螢幕校準全流程（screen/calibration_panel.hpp、
hud/osd_calibrate.cpp）、保留模式提示、待機/配對、相簿/統計說明、
技巧庫、頻道頁頁尾等。使用者另回報很多地方字形錯誤出現不正確符號：
缺字在 font_atlas 回退 '?'。掃描 UI 原始碼中文字符串，r73 字形子集
558 字缺 29 字（含新譯用字），未烘焙即顯示 ?。

## 解法
- 翻譯 196 處：校準介紹/每步/FOLLOW/結果/停止/無法進行、保留螢幕
  模式與刷新同步提示、待機/配對狀態、相簿與統計標籤說明、技巧庫、
  頻道頁、電量警告、格式化/地區/技巧分數狀態。控制 ID 與專有名詞
  （MCS/SNR/VTX/VRX/HUD/DVR/OFF/ON/AUTO/LEAD/FOLLOW）保持英文。
- 字形：從全部 UI 原始碼收集中文，zh_chars 558→587（兩份同步），
  全形標點（、。？：；（））在子集內。烘焙後解開 runtime 驗證
  font-40.kuf 686 glyphs，zh 缺字 []。
- 基底 r67 fwu 只換 runtime，其餘原封；瘦身版無 ui/1280x720。
- diff：analysis/lou-base/r74-zh-glyph.patch（含 r68c–r74 累積）

## 已知缺口
錄影沒聲音（雙模式音頻未接回）不含在此版。HUD 專有標籤與 log/CLI
維持英文。

## 檔案
- cx10-install-lou-base-r74.exe（中文）SHA-256 39460f1f17c0f39dece6a9948efcb61882ae7f77ac5cb97c1cd5240b6fb23204
- cx10-install-lou-base-r74-en.exe（English）SHA-256 6d87ea58d2df895b66f70b88c57ffed6373659aa8a07cd2f787c7ac035e7f6fb
- fpvos-cx10-lou-base-r74.fwu 21,140,777 bytes SHA-256 d4439e3917fcf8fa7976d6408c3bb85c59f265269e93a0a9a66e83d339498a31（餘裕 617,175）
- runtime 瘦身 7,954,432 bytes SHA-256 00b331ff355be6ecadccfd9bfce604464bf6edd236f85db26a5cc0edfc55850c

交叉編譯通過，go vet/test 中英 PASS。
判讀：刷 r74 後校準流程全中文、各選單說明無 ? 缺字；異常退 r67。
