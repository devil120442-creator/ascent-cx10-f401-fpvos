//go:build !en

package main

const (
	msgTitle         = " CX10 864p60 probe 斷電修復一鍵工具（候選，未實機確認）"
	msgIntro         = " 前置：眼鏡開機、USB 接 PC（天空端可開可不開，開著能多驗一步）。probe 中斷斷電會把 1536x864@60 留在 receiver.conf，該模式不在選單模式表所以影像模式空白；本工具只把這種殘留改回 864p120，其他設定不動"
	msgPressEnter    = "按 Enter 關閉..."
	msgNoConnect     = "連不上：檢查 USB 線/供電、Windows USB 網路驅動，眼鏡需開機。未寫入任何東西。"
	msgNotCX10       = "拒絕：裝置型號不是 CX10/F401/Goggles L，未寫入任何東西。"
	msgConfEmpty     = "拒絕：receiver.conf 不存在、為空或沒有 ch0 設定（可能斷電時檔案損壞），不猜測重建。未寫入任何東西，把 log 傳回。"
	msgUnknownMode   = "沒有 probe 殘留（1536x864@60），但有其他不在模式表的儲存模式（上方 unknown 列出），本工具不猜測修改。未寫入任何東西，把 log 傳回。"
	msgAlreadyOK     = "設定正常：receiver.conf 沒有 1536x864@60 殘留，所有儲存模式都在模式表內。未寫入任何東西；影像模式仍空白的話把 log 傳回（原因不在 probe 殘留）。"
	msgDryRunDone    = "dry-run 完成：已找到 probe 殘留，未寫入任何東西。正式跑會改回 864p120。"
	msgBackupFailed  = "中止：備份驗證失敗（cp 失敗、md5 不一致或回覆截斷）。receiver.conf 未被修改、kestrel 未停；把 log 傳回，不要連續重跑。"
	msgStopFailed    = "中止：kestrel 停不下來（程序仍在），不覆寫設定。receiver.conf 未被修改（只寫了備份副本）；把 log 傳回。"
	msgEditFailed    = "改設定後驗證不符（殘留未變 120 或動到其他天空端），已用備份還原並重啟 kestrel。把 log 傳回，不要連續重跑。"
	msgStartFailed   = "設定已改回 864p120，但 kestrel 重啟後程序未出現；重開眼鏡確認選單，不要飛行，把 log 傳回。"
	msgFixedVerified = "修復完成並已驗證：設定改回 1536x864@120，重啟後 log 出現 864p120。確認選單影像模式顯示 864p120、畫面正常即可。"
	msgFixedNoAir    = "修復完成：設定已改回 1536x864@120 且 kestrel 正常運行，但監看期間沒有天空端 864p120 回報（天空端未開/未連屬正常）。開天空端連上後確認選單影像模式顯示 864p120；仍空白把 log 傳回。"
	msgFixUnverified = "修復未驗證（上方 repair checks 列出哪項沒過）。不要飛行，把 log 傳回；備份在眼鏡 receiver.conf.pre-864repair。"
	msgDone          = "完成，把這個 log 傳回判讀："
)
