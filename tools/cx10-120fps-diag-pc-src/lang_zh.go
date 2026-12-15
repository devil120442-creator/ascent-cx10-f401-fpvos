//go:build !en

package main

const (
	msgTitle    = " CX10 120fps 卡頓一鍵診斷 v2（候選，未實機確認，唯讀不寫入）"
	msgIntro    = " 前置：眼鏡 USB 連 PC、r72 以上、雙端連上 120fps 畫面（864p120 或 1080p120）；工具監控 30 秒，期間盯著畫面看卡頓，不要切解析度"
	msgWatchNow = "開始監控：請看 120fps 畫面 30 秒（可緩慢轉動鏡頭/移動飛機讓畫面動起來）..."
	msgPressEnter = "按 Enter 關閉..."
	msgNoConnect  = "連不上：檢查 USB 線/供電、Windows USB 網路驅動，眼鏡需開機。未寫入任何東西。"
	msgNotCX10    = "拒絕：裝置型號不是 CX10/F401/Goggles L，未寫入任何東西。"
	msgSummary    = "判讀"
	msgDone       = "完成，把這個 log 傳回判讀："
	msgNoPacing   = "判讀：監控期間沒有 cx10 pacing 行。可能不是 r72、刷新同步不是 OFF（LEAD/AUTO 時 pacing 退讓）、或不是 120fps 2:1。先確認 DISPLAY > 刷新同步=OFF、解析度 120，再重跑一次。"
	msgRFOrDecode = "判讀：lost/stalled/damaged 在增加，卡頓偏向鏈路/解碼掉幀，不是 pacing。看 SNR/MCS/頻道干擾，近距離強訊號重測對照。"
	msgLateFlip   = "判讀：pacing late 偏高，幀太晚翻轉。偏向相機/面板相位問題，下一步試刷新同步 LEAD 對照（同條件只切同步）。"
	msgReplaced   = "判讀：pacing replaced 偏高，held 幀被新幀取代。偏向解碼/呈現跟不上或時鐘漂移，下一步 LEAD 對照＋60fps 基準對照。"
	msgPacingNotInOrder = "判讀：pacing 有 held dropped 但 in-order 秒數為 0，依序呈現沒真正啟用。傳回 log 查 ratio/同步狀態。"
	msgPacingOKSpacing  = "判讀：pacing 計數乾淨、鏈路無掉幀，卡頓偏向 frame spacing/相位（120→60 取樣節奏）。下一步同條件切刷新同步 LEAD 對照，再與 60fps 基準比。"
)
