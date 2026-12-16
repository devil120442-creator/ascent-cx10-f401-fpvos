//go:build !en

package main

const (
	msgTitle       = " CX10 USB 直播診斷一鍵工具（唯讀，未實機確認）"
	msgIntro       = " 前置：r80、眼鏡 USB 接 PC、SYSTEM > USB 直播 ON、天空端已連線有畫面。工具從 PC 實測 192.168.3.1:22/:8080 與 /stream.h265 位元組，再 SSH 查眼鏡端 socket/設定/log；不寫入眼鏡。抓串流會短暫佔用單一 viewer 名額後斷開"
	msgPressEnter  = "按 Enter 關閉..."
	msgSummary     = "判讀"
	msgDone        = "完成，把這個 log 傳回判讀："
	msgWorksUsePlayer = "串流正常：/stream.h265 有位元組且含 IDR keyframe。瀏覽器播不了原始 Annex-B H.265，網頁空白是預期行為；用 ffplay 或 VLC 開 http://192.168.3.1:8080/stream.h265"
	msgNoKeyframe  = "說明頁正常但串流只有 header 無位元組：沒有 keyframe。先確認天空端已連線、眼鏡有畫面；並關掉先前開著的 ffplay/VLC/瀏覽器分頁（單一 viewer 名額被佔），再重試"
	msgStreamNoHeader = "說明頁正常但 /stream.h265 連 header 都沒有：server 卡住或 viewer 名額被佔。關掉所有播放器/分頁，USB 直播 OFF 再 ON 後重跑本工具，log 傳回"
	msgNotListening = "眼鏡 SSH 通但 :8080 不通：直播 server 沒在聽。確認 SYSTEM > USB 直播真的 ON；若已 ON，可能是 server 綁 192.168.3.1 失敗靜默重試（r80 不 log bind 錯誤），看 log 的 netstat 與 kestrel log 段，傳回判讀"
	msgPCNotOnUSBNet = "PC 沒有 192.168.3.x 位址、眼鏡也連不上：PC 不在 USB 網路上。換 USB 線/孔（要資料線）、看 Windows 裝置管理員 USB 網路介面卡是否出現並拿到 192.168.3.x、關 VPN 再試"
	msgGogglesUnreachable = "PC 有 192.168.3.x 但眼鏡 :22/:8080 都不通：眼鏡未開機、USB gadget 未起來，或 192.168.3.0/24 被其他網路佔用。重插 USB、重開眼鏡後再跑"
	msgInconclusive = "未定：證據不足以歸類，把 log 傳回，不要連續重跑"
)
