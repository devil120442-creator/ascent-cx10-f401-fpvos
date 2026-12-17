//go:build !en

package main

const (
	msgTitle       = " CX10 PC 螢幕串流 v1（r89）"
	msgIntro       = " 前置：眼鏡 r89、USB 資料線接 PC、SYSTEM > PC 螢幕 ON（預設 OFF）。工具擷取 PC 桌面、編碼 H.265 推送到眼鏡，取代 FPV 畫面；按 Enter 停止，眼鏡自動回到 FPV 畫面。"
	msgExtract     = "解開內嵌 ffmpeg（只需一次）..."
	msgWaiting     = "等待眼鏡 192.168.3.1:8081（確認 USB 線、PC 螢幕 ON）..."
	msgConnected   = "已連上眼鏡，開始串流。眼鏡應出現 PC 畫面（約 1 秒內）。"
	msgNoGoggles   = "連不上眼鏡：確認眼鏡開機 r89、USB 資料線、SYSTEM > PC 螢幕 ON、PC 拿到 192.168.3.x 後重跑，把 log 傳回"
	msgEncoderQSV  = "編碼：hevc_qsv（硬體）"
	msgEncoderX265 = "編碼：libx265 ultrafast（軟體，hevc_qsv 不可用）"
	msgStopped     = "已停止，眼鏡應回到 FPV 畫面。"
	msgFFmpegDied  = "ffmpeg 結束，串流停止。把 log 傳回判讀。"
	msgDryRun      = "dry-run：只印參數，不連線不串流"
	msgPressEnter  = "串流中。按 Enter 停止..."
	msgLogSaved    = "log："
)
