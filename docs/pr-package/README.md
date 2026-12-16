# CX10 PR 包（2026-12-16，未送出）

gee_h 2026-12-16 Discord 邀請送 PR 合併。本包整理可送 gehee/fpvOS、
gehee/kestrel-gnd、gehee/kestrel-air 的內容，**不實際送 PR**，送出前需使用者確認。

## 誠實前提

- 日常可用版是 lou .fwu binary 基底（kernel+rootfs）＋我方 DTB/runtime；
  我方 clean own-build 顏色 garble 未解，lou binary 與其 fork 不一致。
  Board PR 只能定位 experimental，不能宣稱上游樹編出映像顯示正常。
- 命名需先與 gee_h 確認：我方 `ascent-f401` vs lou PR #55 `goggles-l`。
  PR #55 僅 defconfig、缺 board 檔與 Kconfig 符號，as-is 無法 build。
- 本地 upstream clone 落後 next；runtime 基底 kestrel-gnd `73a812c`
  亦落後 next `2685b58`。所有 PR 前先 rebase 重驗。
- r68–r77 patch 多為累積快照且缺 untracked 新檔，不能依序 apply；
  須從工作樹（61 tracked + 87 untracked）重切 commit。

## 文件

- `01-fpvos-board-target.md` — gehee/fpvOS board target 盤點
- `02-kestrel-gnd-runtime.md` — kestrel-gnd runtime 逐 patch 盤點與切分
- `03-kestrel-air-audio.md` — kestrel-air 音頻與 fmt3 格式規格

## 建議切分順序

1. kestrel-gnd：gnd401 前面板按鍵（最小、已實機確認）
2. kestrel-gnd：字形/atlas bugfix（通用、不含中文翻譯）
3. kestrel-gnd：相簿 legacy HUD＋回放尺寸放寬
4. kestrel-gnd：無 EDID 固定 profile／Refresh Sync 持久化（不含 pacing）
5. kestrel-air：Lite+ 麥克風 fmt3 音頻（預設 OFF）＋格式文件
6. kestrel-gnd：錄影音頻（先談 vo-aacenc vendoring）
7. fpvOS：board target experimental（先確認命名/定位；PCF8563、清理殘留）
8. 電壓 BSP 化、手動時鐘、錄影編號（政策先談、r77 先實機確認）
9. 中文翻譯最後（先定 i18n 機制；控制 ID 守英文、送前機械審計）
暫緩：cx10_pacing（與上游 newest-first 方向相反，等戶外 A/B）

## 驗證狀態

- 已確認：按鍵、字符、螢幕校準、r58 雙模式音頻、r76 有聲音（模式未明）、
  配對 NAND、40MHz bench、LEAD 室內略好
- 未確認：r77 編號、LEAD 戶外、40MHz 飛行、偶爾無 beep 不開機（待查）
- 已刪除不做：多選匯出、錄影延遲/防誤觸（上游 Record on Arm 固定 3s 保留）

## 禁止內容

不含 stock firmware/blob、lou binary、真實 MAC/serial、憑證。
Vendor blob 用 extract profile，bb_demo 不進 repo。
