//go:build !en

package main

const (
	msgTitle        = "CX10 PC HUD 直播"
	msgConnecting   = "連線中…（眼鏡 SYSTEM > USB 直播 ON）"
	msgLive         = "直播中"
	msgReconnecting = "重新連線中…"
	msgHudWaiting   = "等待 HUD（眼鏡需 r113+）"
	msgHudOff       = "HUD OFF"
	msgBFFollow     = "BF 跟隨眼鏡"
	msgBFOff        = "BF OFF"
	msgBFOn         = "BF ON"
	msgMuted        = "靜音"
	msgKeys         = "H HUD / B BF / R 視窗大小 / A 警報 / M 靜音 / F 全螢幕 / Q 離開"
	msgAlarmTitle   = "HUD LOW ALARMS (A close)"
	msgAlarmKeys    = "Up/Down select  Left/Right threshold  Space on/off  S sound"
	msgNoData       = "無資料：確認眼鏡 USB 直播 ON、關閉其他播放器"
	msgNoPlayer     = "找不到 VLC/mpv/ffplay：先安裝 VLC（videolan.org）再執行本工具"
	msgPlayerExit   = "播放器結束：切換解碼方式"
	msgNoFrame      = "有資料無畫面：自動切換解碼方式"
)
