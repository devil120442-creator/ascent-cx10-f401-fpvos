//go:build !en

package main

const (
	msgTitle         = " CX10 天空端碼率占比 70% 測試版部署（候選版，未實機確認）"
	msgReadOnly      = " 天空端接 PC USB 後雙擊即可；自動切網路模式、SSH 備份原版 kestrel-air、部署音頻版並重開機。原版備份保留，可退回。"
	msgPressEnter    = "按 Enter 關閉..."
	msgTarget        = "目標"
	msgAttempt       = "嘗試"
	msgRemain        = "剩餘"
	msgCheckNet      = "檢查本機網路介面（找 192.168.2.x USB 網卡）："
	msgNoIface       = "(沒有任何已啟用的 IPv4 介面)"
	msgGadgetFound   = "已找到 192.168.2.x 介面：USB 網卡已偵測到。"
	msgGadgetMissing = "尚未找到 192.168.2.x 介面：Lite/Lite+ 開機預設是 USB serial 刷機模式，不是網路模式，需先切換（見最後提示）。"
	msgDialing       = "連線"
	msgDialFail      = "TCP 連線失敗："
	msgTCPOK         = "TCP 已通，SSH 登入中..."
	msgSSHFail       = "SSH 登入失敗："
	msgSSHOK         = "SSH 登入成功。"
	msgRetryWait     = "3 秒後重試...（可在此時插線/開機）"
	msgErrRefused    = "連線被拒（裝置在線但 SSH 未啟動：可能還在開機，或非 fpvOS 模式）"
	msgErrTimeout    = "逾時無回應（裝置未開機、USB 未列舉、或 IP 不對）"
	msgErrNoRoute    = "無路由（PC 沒有 192.168.2.x 網卡：USB 網卡未偵測到）"
	msgNoConnect     = "連不上天空端。"
	msgHints         = "檢查：天空端供電開機且為 fpvOS 模式、刷機數據線接 PC、關閉佔用 COM 埠的 Flasher/串口工具。工具會自動找 USB serial、驗證天空端身分、送網路模式指令；若 log 顯示身分不符或指令被拒，把 log 傳回判讀。"
	msgDone          = "完成，把這個 log 傳回判讀："
	msgSummary       = "摘要"
)

const (
	msgAutoScan       = "自動偵測天空端 USB serial..."
	msgAutoNoSerial   = "尚未找到天空端 USB serial（VID/PID 不符或未列舉），繼續等..."
	msgAutoFound      = "找到候選 serial："
	msgAutoIdentity   = "天空端身分確認："
	msgAutoSend58     = "送出即時網路模式指令 cmd58..."
	msgAutoSend59     = "cmd58 未確認，改送 Flasher 網路模式指令 cmd59（會寫旗標並重開機）..."
	msgAutoSwitchOK   = "網路模式指令已接受，serial 即將消失。"
	msgAutoSwitchWait = "等待 192.168.2.x 網路介面與 SSH..."
	msgAutoSwitchFail = "自動切換未完成："
)

const (
	msgUpload       = "上傳音頻版 kestrel-air 到天空端..."
	msgBackupWarn   = "警告：部署本體 size+md5 已確認吻合，但備份檔大小讀不到（SSH 輸出空白/截斷，或備份不存在）；部署視為成功，繼續重開機。退回前請先確認備份存在。"
	msgRecord       = "開始錄音 %d 秒：請對天空端說話/敲擊！\n"
	msgVerdictOK    = "判讀：有明顯聲音訊號，麥克風擷取成立。請播放 wav 確認可辨識，並把 log+wav 傳回。"
	msgVerdictQuiet = "判讀：訊號太弱/無聲。請把 log 傳回判讀 ioctl 回傳與 frame 欄位。"
)
