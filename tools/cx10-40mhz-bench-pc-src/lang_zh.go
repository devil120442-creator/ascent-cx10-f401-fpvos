//go:build !en

package main

const (
	msgTitle       = " CX10 40MHz bench 一鍵工具（候選，未實機確認）"
	msgIntro       = " 前置：r64 配對先確認；雙端 Open8030；Max Bandwidth=40（不能 AUTO）；Max Bitrate 手動 25-40；FIXED 合法頻道、低功率、近距離 bench 不飛行"
	msgRevert      = " 自動退回：切換約 0.7 秒無畫面正常；3 秒沒新畫面 runtime 自動退回舊 gear（初始記錄 gear 2=5MHz，不一定 20MHz），等升回 20 再判讀，必要時重開眼鏡；重開機即失效不保存"
	msgPressEnter  = "按 Enter 關閉..."
	msgNoConnect   = "連不上：檢查 USB 線/供電、Windows USB 網路驅動，眼鏡需開機。未寫入任何東西。"
	msgNotCX10     = "拒絕：裝置型號不是 CX10/F401/Goggles L，未寫入任何東西。"
	msgNotLinked   = "拒絕：log 沒有近期連線統計（bw/link/video），先雙端 Open8030 連上畫面再跑。未寫入任何東西。"
	msgSummary     = "判讀"
	msgDone        = "完成，把這個 log 傳回判讀："
	msgSuccess     = "成功：40MHz 保持且 link/video 超過 26Mbps（錄 60 秒不掉鏈再算穩定；40Mbps 可能到不了滿）"
	msgKeptLow     = "升寬保持但碼率未過 26Mbps：查 Max Bitrate 是否手動 25-40、MCS/SNR、場景碼率需求"
	msgReverted    = "已自動退回：3 秒沒新畫面。可能天空端不跟隨（原廠天空端無 40 路徑）、PA/頻道問題；退回後等升回 20MHz，不要飛行測試"
	msgNoGearLine  = "未看到 bandwidth gear 行：bw.req 可能未被 runtime 處理或 log 截斷，傳回 log 判讀，不要連續重跑"
	msgStay20      = "仍停 20MHz：卡天空端/config，或 Max Bandwidth 選了 AUTO"
)
