//go:build !en

package main

const (
	msgTitle             = " CX10 864p60 probe v2 一鍵工具（候選，未實機確認）"
	msgIntro             = " 前置：眼鏡 USB 接 PC、雙端 Open8030、已連上 864p120 有畫面、bench 不飛行。工具備份 receiver.conf，只改已連天空端的 ch0_fps 120→60 並重啟眼鏡 runtime（約 45 秒監看），判 ack／天空端回報／實際解碼幀率"
	msgRestore           = " 自動還原：無論結果如何都還原備份、重啟並驗 864p120 回來；若還原未驗證，選單手選 864p120 或重開眼鏡，不要飛行"
	msgPressEnter        = "按 Enter 關閉..."
	msgNoConnect         = "連不上：檢查 USB 線/供電、Windows USB 網路驅動，眼鏡需開機。未寫入任何東西。"
	msgNotCX10           = "拒絕：裝置型號不是 CX10/F401/Goggles L，未寫入任何東西。"
	msgNot864p120        = "拒絕：log 未顯示已連天空端為 1536x864@120，先在選單選 864p120 連上畫面再跑。未寫入任何東西。"
	msgNotLinked         = "拒絕：log 沒有近期連線統計，先連上畫面再跑。未寫入任何東西。"
	msgConfMismatch      = "拒絕：receiver.conf 中已連天空端的 ch0 不是 1536x864@120，與 log 不一致，不猜測。未寫入任何東西。"
	msgDryRunDone        = "dry-run 完成：preflight 通過，未寫入任何東西。"
	msgEditFailed        = "改設定後驗證不是 1536x864@60，已走還原流程（結果看下方 restore checks）。把 log 傳回，不要連續重跑。"
	msgRestoreUnverified = "還原未驗證（上方 failed 列出哪項檢查沒過：md5／設定讀回／重啟後新回報 864p120）。選單手選 864p120 或重開眼鏡確認畫面，不要飛行，把 log 傳回。"
	msgBackupFailed      = "中止：備份驗證失敗（cp 失敗、md5 不一致或回覆截斷）。receiver.conf 未被修改、kestrel 未停；把 log 傳回，不要連續重跑。"
	msgStopFailed        = "中止 probe：kestrel 停不下來（程序仍在），不改設定，已走還原流程。把 log 傳回，不要飛行前先確認畫面 864p120。"
	msgStartFailed       = "kestrel 重啟後程序未出現；下方檢查會判定還原是否驗證。選單手選 864p120 或重開眼鏡確認畫面，不要飛行，把 log 傳回。"
	msgSummary           = "判讀"
	msgDone              = "完成，把這個 log 傳回判讀："
	msgAccepted60        = "成功：天空端直接接受 864p60（回報 1536x864@60 且解碼約 60fps）。下一步才是眼鏡加模式表＋能力閘門；本工具接著還原 864p120 並驗證（看下方 restore checks）"
	msgAckOnly           = "只有 ack/回報 60、解碼幀率未證約 60：不能算直接接受，傳回 log 看 frames 增量與畫面"
	msgRejected          = "被拒：SET_CHN_RES 未被 ack。現天空端不直接接受 864p60，需改 kestrel-air（抽幀或真 60）"
	msgStay120           = "仍停 864p120：指令送出但天空端維持 120，需改 kestrel-air"
	msgOtherMode         = "天空端改跑其他模式："
	msgInconclusive      = "未定：沒看到足夠證據（ack/回報/幀率），傳回 log，不要連續重跑"
	msgNoSetChn          = "未看到 SET_CHN_RES 1536x864@60：runtime 未照設定送出或 log 截斷，傳回 log，不要連續重跑"
)
