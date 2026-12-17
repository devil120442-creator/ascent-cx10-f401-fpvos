//go:build !en

package main

const (
	msgTitle = " CX10 連不上圖傳/反覆重開監看（唯讀不寫入）"
	msgIntro = ` 用法：
 1. 眼鏡開機、USB 資料線連 PC；天空端照常開機（電池、天線裝好、靠近眼鏡），重現連不上/反覆重開的狀態。
 2. 雙擊本工具，監看 3 分鐘：每 5 秒讀眼鏡 uptime/boot_id/kestrel pid/配對數/設定/鏈路 log。
 3. 期間不要拔線、不要按鍵切換模式；看眼鏡畫面是重開機（logo 重現）、畫面閃斷、還是一直 Ready 連不上，記下來。
 4. 結束把 log 傳回，並註明：看到的現象（眼鏡重開/天空端重開/只是連不上）、實際拔電/斷電的時刻、錄影是手動 REC 還是自動、斷電前是否已 disarm。判讀只算監看開始後新出現的 log 事件，開始前的舊事件不算。
 工具不寫入眼鏡任何東西。`
	msgSummary               = "判讀"
	msgDone                  = "完成，把這個 log 傳回判讀："
	msgPressEnter            = "按 Enter 關閉..."
	msgVerdictNoSSH          = "全程 SSH 不通：眼鏡沒開到系統、USB 網路沒起來，或反覆重開在開機早期。先看背光/beep/畫面，用無 beep 探測分流供電與開機階段。"
	msgVerdictReboot         = "眼鏡整機重開 %d 次（boot_id/uptime 歸零）：查供電（電池/線/接觸）、過熱、PC 螢幕或 USB 直播是否開著；先關 SYSTEM > PC 螢幕與 USB 直播再測，仍重開退 r88 對照。"
	msgVerdictKestrelRestart = "眼鏡沒重開，但 kestrel 程序重啟 %d 次（pid 變）：runtime 崩潰/被 watchdog 拉起，看 log 尾段與設定；退 r88 對照是否同樣。"
	msgVerdictSSHLoss        = "眼鏡與 kestrel 都沒重開，但 SSH/USB 中斷 %d 次：USB gadget/線材/PC 端問題，與圖傳連不上分開看；換線、換 PC 孔再測。"
	msgVerdictStableNoLink   = "眼鏡穩定沒重開、SSH 正常（排除法判讀，未直接量到圖傳全程未連）：連不上天空端先查配對（長按 REC 切換 stock/Open8030 是否與天空端一致）、天空端供電/天線、影像模式；必要時兩端重新配對。"

	msgVerdictRecGrowingNoLink = "同一個錄影檔還在變大、但監看期間沒有新 link up 事件：有資料寫入落盤（不證明當下有新影格，寫入緩衝也會讓檔案變大）；對照天空端電源、拔電時刻與配對對象。"
	msgVerdictRecOpenNoLink    = "錄影開著但同檔沒變大、監看期間也沒有新 link up 事件：符合設計——飛控安靜（arm 不明）不停錄影，斷電沒送 disarm 就會一直顯示錄影。這本身不證明錄影擋住連線；看 dvr log 是 armed 觸發還是手動 REC。"
	msgVerdictRecOpenLinkUp    = "錄影開著的時段內出現新的 link up 事件：這次錄影與重新連線確實同時發生，連不上更像天空端重開時序/配對搜尋，錄影不是主因。"
	msgVerdictRecSwitched      = "期間最新錄影檔換了檔名：換檔本身不算檔案變大，已分開判讀；對照時間軸看新檔何時開始。"
	msgVerdictNewArmed         = "監看期間出現新的 armed 錄影觸發訊息：只能確認錄影被觸發，不能單靠這行確定是欠壓/brownout 假觸發；對照拔電時刻與斷電前是否已 disarm。"
	msgTimeline                = "事件時間軸（只列監看開始後新事件；對照你記的拔電時刻）："
	msgEvSSHDown               = "SSH 中斷開始"
	msgEvSSHBack               = "SSH 恢復"
	msgEvBoot                  = "整機重開 boot %s -> %s"
	msgEvPid                   = "kestrel 重啟 pid %s -> %s"
	msgEvRecOpen               = "錄影開啟（fd 出現）"
	msgEvRecClose              = "錄影關閉（fd 消失）"
	msgEvRecSwitch             = "最新錄影檔換成 %s"
)
