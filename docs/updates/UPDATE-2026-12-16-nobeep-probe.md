# CX10 無 beep 不開機一鍵探測工具（2026-12-16，候選未實機）

## 問題
偶爾通電時沒有 beep 聲且不開機（使用者 2026-12-16 01:04 回報）。
不開機當下無 SSH 可查，須在通電前就開始監看、抓到失敗那一輪。

## 工具
- cx10-nobeep-probe.exe（中文）SHA-256 4a6f6a9c6b7d87cd596387831ee1ff9565e64b1f6ec9f3a4bff3f86b63966f69
- cx10-nobeep-probe-en.exe（English）SHA-256 d39c7c883cc8f8fc2e62466b957d7e9b23e64bc404c2681f7ac8bc7116c06d53
- 原始碼 upstream-integration/cx10-nobeep-probe-pc-src/（build.sh 重建）
- 唯讀：UART 被動錄製不送字元，SSH 只讀指令，不寫入眼鏡。

## 用法
1. 眼鏡斷電，USB 連 PC；有 FT232RL 一併接 UART（1152000，
   自動偵測 COM、優先 COM23，`-uart-port COMx` 可指定）。
   沒接 UART 也能跑，分流較粗。
2. 雙擊工具，按 Enter 開始監看，立刻給眼鏡通電。
3. 監看 45 秒：UART 第一筆輸出、SSH port（192.168.3.1:22）
   何時通（須經歷斷→通，避免上一輪還沒斷電誤判）。
4. 一輪結束斷電，按 Enter 再一輪，重複到抓到不開機；q 結束。
5. 不開機輪工具會問 beep/LED/背光/畫面，照實打一行。
6. 成功輪自動抓開機證據（uptime/dmesg 首尾/kestrel log 首段/
   SD log 清單/i2c/persist，皆限範圍＋sentinel 重讀）。
7. 單一 log `cx10-nobeep-probe-*.log` 傳回判讀。

## 分流判讀（工具自動給）
- UART 全無輸出＋SSH 未通：電沒進到 SoC/U-Boot 之前
  （供電/電池接觸/電源鍵/PMIC），或 UART 接線問題——
  先確認成功輪 UART 有輸出，才判供電側。
- UART 停在 U-Boot：沒載入/沒跳 kernel（NAND、環境、
  載入時掉壓），看最後幾行停在哪。
- kernel 起來沒到 init/SSH：驅動 probe/rootfs/persist 卡住。
- 到 init/login 但 SSH 未通：系統有開，卡網路/USB gadget；
  可能其實有開機只是沒畫面沒 beep。
- 成功但無 UART：檢查接線/baud；成功輪沒 UART 時，
  失敗輪的沉默不能判供電。

## 驗證（host，未實機）
- go vet/test 中英 PASS（stage 分類、COM 選擇、判讀分支）。
- 未實機：UART 實際輸出格式、SSH 通的時間、失敗輪捕捉。
