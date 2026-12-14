//go:build !en

package main

const (
	msgTitle      = " CX10 r44 連線診斷 log 一鍵抓取（唯讀）"
	msgReadOnly   = " 眼鏡接 PC USB 後雙擊即可；SSH 抓 diag log，不寫入裝置"
	msgPressEnter = "按 Enter 關閉..."
	msgNoConnect  = "連不上：檢查 USB 線/供電、Windows USB 網路驅動，眼鏡需開機"
	msgDone       = "完成，把這個 log 傳回判讀："
	msgSummary    = "摘要"
	msgNoDiag     = "警告：沒抓到 ar8030: diag 行，確認已刷 r44 且測過連線（log 重開機後會清空，測完不要關機直接接 PC 抓）"
)
