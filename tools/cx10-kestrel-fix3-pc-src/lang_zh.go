//go:build !en

package main

const (
	msgTitle       = " CX10 kestrel segfault 修復 v3（還原原 receiver.conf+切 stock radio+重開機）"
	msgReadOnly    = " 掛載 SD、還原原 receiver.conf、切 stock radio、重開機驗證 kestrel；不格式化、不刪除"
	msgPressEnter  = "按 Enter 關閉..."
	msgNoConnect   = "連不上：檢查 USB 線/供電、Windows USB 網路驅動"
	msgDone        = "完成，把 log 傳回判讀："
	msgStepFail    = "步驟失敗，中止："
	msgWrongDevice = "裝置型號不符，中止（未寫入）："
	msgSD          = "SD 掛載結果："
	msgRestored    = "已還原原 receiver.conf："
	msgNoBackup    = "找不到備份設定（peer 配對需重新配對）"
	msgStock       = "stock radio 設定："
	msgOK          = "✅ kestrel 已穩定運行（無 signal 11、HUD 存活）"
	msgStillCrash  = "❌ kestrel 仍在 crash，請把 log 傳回判讀"
)
