//go:build !en

package main

const (
	msgTitle       = " CX10 天空端一鍵刷 fpvOS（候選版，未實機確認）"
	msgIntro       = " Lite+ 供電、天線裝好、刷機線接 PC、關閉 Flasher 後雙擊即可。自動判斷原廠 18.21.17/18.21.18 並刷對應映像；刷機中勿斷電勿拔線。"
	msgPressEnter  = "按 Enter 關閉..."
	msgScan        = "自動偵測天空端 USB serial..."
	msgNoSerial    = "尚未找到天空端 USB serial，繼續等...（確認供電、數據線、關閉 Flasher）"
	msgFound       = "找到候選 serial："
	msgIdentity    = "天空端身分："
	msgAlready     = "此天空端已是 fpvOS，不寫入。若要音頻請跑 cx10-air-audio-deploy-v3。"
	msgVersion     = "原廠版本判斷："
	msgImage       = "使用映像："
	msgEnterUpdate = "重開進入更新模式..."
	msgWaitUpdate  = "等待更新模式 serial 回來..."
	msgUpdateOK    = "更新模式身分驗證通過。"
	msgUpload      = "傳送韌體"
	msgInstall     = "天空端寫入中"
	msgWaitReboot  = "等待天空端重開並驗證..."
	msgSuccess     = "刷機完成：天空端已回報 fpvOS。下一步：眼鏡切 Open8030 配對/連線，再部署音頻 v3。"
	msgFail        = "失敗（未完成刷機）："
	msgDone        = "log 檔案："
	msgDryRun      = "dry-run：只偵測與判斷版本，不寫入。"
)
