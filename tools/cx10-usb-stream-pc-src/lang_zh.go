//go:build !en

package main

const (
	msgTitle      = " CX10 USB 直播一鍵開啟 v5 有聲版（r83，VLC 快取 300ms 修無聲）"
	msgIntro      = " 前置：r83（有聲需 r83）、眼鏡 USB 資料線接 PC、SYSTEM > USB 直播 ON（預設 OFF）、天空端已連線且眼鏡有畫面。工具自動檢查 192.168.3.1:8080 並用 ffplay/VLC 開正確網址，不用手打、不寫入眼鏡"
	msgChecking   = "檢查眼鏡直播 server"
	msgWaiting    = "尚未連上，等待中（確認 USB 線、USB 直播 ON）"
	msgServerOK   = "直播 server 正常"
	msgNoServer   = "連不上 192.168.3.1:8080：確認眼鏡開機、USB 資料線、SYSTEM > USB 直播 ON、PC 拿到 192.168.3.x；仍不行跑 cx10-usb-stream-diag.exe 把 log 傳回"
	msgNoPlayer   = "找不到 ffplay 或 VLC：先安裝 VLC（videolan.org）再雙擊本工具"
	msgLaunching  = "開啟播放器"
	msgLaunched   = "播放器已開啟，應出現畫面。若黑畫面：確認天空端已連線有畫面，並關掉其他播放器/分頁（單一 viewer）後重跑"
	msgPlayerDied = "播放器很快結束：多半是天空端未連線無 keyframe，或 viewer 名額被其他播放器/分頁佔住。關掉其他播放器，確認眼鏡有畫面後重跑；仍不行跑診斷工具傳 log"
	msgDryRun     = "dry-run：只檢查，不開啟播放器"
	msgPressEnter = "按 Enter 關閉..."
	msgLogSaved   = "log："
)
