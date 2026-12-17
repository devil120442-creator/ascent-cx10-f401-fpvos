//go:build !en

package main

const (
	msgTitle = " CX10 連不上圖傳/反覆重開監看（唯讀不寫入）"
	msgIntro = ` 用法：
 1. 眼鏡開機、USB 資料線連 PC；天空端照常開機（電池、天線裝好、靠近眼鏡），重現連不上/反覆重開的狀態。
 2. 雙擊本工具，監看 3 分鐘：每 5 秒讀眼鏡 uptime/boot_id/kestrel pid/配對數/設定/鏈路 log。
 3. 期間不要拔線、不要按鍵切換模式；看眼鏡畫面是重開機（logo 重現）、畫面閃斷、還是一直 Ready 連不上，記下來。
 4. 結束把 log 傳回，並註明你看到的現象（眼鏡重開/天空端重開/只是連不上）。
 工具不寫入眼鏡任何東西。`
	msgSummary              = "判讀"
	msgDone                 = "完成，把這個 log 傳回判讀："
	msgPressEnter           = "按 Enter 關閉..."
	msgVerdictNoSSH         = "全程 SSH 不通：眼鏡沒開到系統、USB 網路沒起來，或反覆重開在開機早期。先看背光/beep/畫面，用無 beep 探測分流供電與開機階段。"
	msgVerdictReboot        = "眼鏡整機重開 %d 次（boot_id/uptime 歸零）：查供電（電池/線/接觸）、過熱、PC 螢幕或 USB 直播是否開著；先關 SYSTEM > PC 螢幕與 USB 直播再測，仍重開退 r88 對照。"
	msgVerdictKestrelRestart = "眼鏡沒重開，但 kestrel 程序重啟 %d 次（pid 變）：runtime 崩潰/被 watchdog 拉起，看 log 尾段與設定；退 r88 對照是否同樣。"
	msgVerdictSSHLoss       = "眼鏡與 kestrel 都沒重開，但 SSH/USB 中斷 %d 次：USB gadget/線材/PC 端問題，與圖傳連不上分開看；換線、換 PC 孔再測。"
	msgVerdictStableNoLink  = "眼鏡穩定沒重開、SSH 正常，就是連不上天空端：查配對（長按 REC 切換 stock/Open8030 是否與天空端一致）、天空端供電/天線、影像模式；必要時兩端重新配對。"

	msgVerdictRecGrowingNoLink = "錄影檔還在變大、但 log 沒看到 link up：仍有影像幀進來（天空端其實還在送、或連到另一台），不是斷電後空錄；對照天空端電源與配對對象。"
	msgVerdictRecOpenNoLink    = "錄影開著但檔案沒變大、也沒 link up：符合設計——飛控安靜（arm 不明）不停錄影，斷電沒送 disarm 就會一直顯示錄影。這本身不證明錄影擋住連線；看 dvr log 是 armed 觸發還是手動 REC。"
	msgVerdictRecOpenLinkUp    = "錄影開著且期間有 link up：錄影與重新連線可並存，連不上更像天空端重開時序/配對搜尋，錄影不是主因。"
)
