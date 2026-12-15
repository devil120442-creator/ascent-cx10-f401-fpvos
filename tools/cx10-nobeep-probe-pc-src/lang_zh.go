//go:build !en

package main

const (
	msgTitle = " CX10 無 beep 不開機一鍵探測（候選，未實機確認，唯讀不寫入）"
	msgIntro = ` 用法：
 1. 眼鏡先斷電。USB 線連 PC（供電/網路用）；有 FT232RL 的話 UART 也接上（1152000，自動偵測 COM，優先 COM23）——沒接 UART 也能跑，只是分流較粗。
 2. 按 Enter 開始監看，然後立刻給眼鏡通電（插電池/開電源）。
 3. 工具監看 45 秒：UART 輸出、USB 網路 SSH（192.168.3.1:22）何時出現。
 4. 一輪結束後斷電，按 Enter 再來一輪；重複到抓到一次不開機為止。輸入 q 再 Enter 結束。
 5. 抓到不開機那輪，工具會問 beep/LED/背光狀況，照實打一行（例：無beep 無背光 LED亮）。
 全部記錄在單一 log，傳回判讀。工具不寫入眼鏡任何東西。`
	msgCycleStart  = "第 %d 輪：按 Enter 開始監看，然後立刻通電（q 結束）..."
	msgWatching    = "監看中（45 秒）... 現在通電"
	msgUARTOn      = "UART：%s（1152000）"
	msgUARTOff     = "UART：無可用 COM port（%v），本輪只看 SSH"
	msgFirstUART   = "  [%.1fs] UART 第一筆輸出"
	msgFirstTCP    = "  [%.1fs] SSH port 通了"
	msgBootOK      = "第 %d 輪結果：開機成功（SSH %.1fs）"
	msgBootFail    = "第 %d 輪結果：不開機（45 秒內 SSH 未通）"
	msgAskSymptoms = "這輪狀況？beep 聲/LED/背光/畫面，照實打一行再 Enter（不知道就直接 Enter）："
	msgSummary     = "彙總"
	msgDone        = "完成，把這個 log 傳回判讀："
	msgPressEnter  = "按 Enter 關閉..."
	msgVerdictNone = "判讀：本輪 UART 完全無輸出且 SSH 未通——電沒進到 SoC/U-Boot 之前（供電/電池接觸/電源鍵/PMIC），或 UART 線沒接好。先確認 UART 在成功輪有輸出，再判供電側。"
	msgVerdictUBoot = "判讀：UART 停在 U-Boot 階段——U-Boot 沒載入/沒跳 kernel（NAND 讀取、環境、電源在載入時掉壓）。看最後幾行停在哪。"
	msgVerdictKernel = "判讀：kernel 有起來但沒到 init/SSH——kernel 或 init 階段卡住（驅動 probe、rootfs、persist 掛載）。看最後幾行與 panic/error。"
	msgVerdictInit  = "判讀：已到 init/login 但 SSH 未通——系統有開，卡在網路/USB gadget/服務。可能其實有開機只是沒畫面沒 beep。"
	msgVerdictOK    = "判讀：本輪正常開機。"
	msgVerdictOKNoUART = "判讀：本輪正常開機（無 UART 輸出，檢查 UART 接線/baud；成功輪沒 UART 的話，不開機輪的無輸出不能判供電）。"
)
