//go:build !en

package main

const (
	msgTitle       = " CX10 kestrel segfault 修復 v2（掛 SD+還原設定）"
	msgReadOnly    = " 掛載 SD、還原備份設定（無備份種子預設）、重啟 kestrel 驗證；不格式化、不刪除"
	msgPressEnter  = "按 Enter 關閉..."
	msgNoConnect   = "連不上：檢查 USB 線/供電、Windows USB 網路驅動"
	msgDone        = "完成，把 log 傳回判讀："
	msgStepFail    = "步驟失敗，中止："
	msgWrongDevice = "裝置型號不符，中止（未寫入）："
	msgSD          = "SD 掛載結果："
	msgRestored    = "已還原備份設定："
	msgNoBackup    = "找不到備份設定（peer 配對需重新配對）"
	msgSeeded      = "已種子預設設定："
	msgOK          = "✅ kestrel 已穩定運行（無 signal 11、HUD 存活）"
	msgStillCrash  = "❌ kestrel 仍在 crash，請把 log 傳回判讀"
)
