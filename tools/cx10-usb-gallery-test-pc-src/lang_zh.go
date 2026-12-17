//go:build !en

package main

const (
	msgTitle = " CX10 USB 相簿自動測試（唯讀）"
	msgIntro = ` 用法：
 1. 眼鏡開機、USB 資料線連 PC，先把 SYSTEM > USB 相簿切 OFF（USB 網路回來）。
 2. 雙擊本工具：先查 Windows 目前的 1d6b USB 裝置，再 SSH 讀眼鏡的相簿 log 與 gadget 狀態。
 3. 工具接著監看 90 秒：這段時間把眼鏡 SYSTEM > USB 相簿切 ON（若已 ON，先 OFF 再 ON；還沒出現就拔插一次 USB 線），並看檔案總管「本機」有沒有 Ascent Goggles Gallery。
 4. 之後工具再監看 90 秒：把 USB 相簿切 OFF，確認 USB 網路回來。
 5. 工具自動判讀並存一份 log 在本程式旁邊，把 log 傳回即可。工具不寫入眼鏡任何東西。`
	msgPhasePnP    = "== Windows USB 裝置（VID_1D6B）"
	msgPhasePnPOn  = "== ON 當下 PnP 詳細（PresentOnly）"
	msgPhaseSSH    = "== 眼鏡 SSH 狀態（USB 相簿 OFF 時才連得到）"
	msgSSHFail     = "SSH 連不上（相簿 ON 時 USB 網路本來就停，或眼鏡未開/線未接）：%v"
	msgPhaseSSH2   = "== 切 OFF 後眼鏡 SSH 狀態（含 /persist 持久 log；FAIL_STEP 是失敗步驟）"
	msgWatchOff    = "== 監看切 OFF 90 秒：現在把眼鏡 SYSTEM > USB 相簿切 OFF（預期 MTP 消失、USB 網路回來）"
	msgWatchOffFound = "USB 網路裝置已回來（PID_0104、MTP 已消失），用時 %s"
	msgWatchOffNone  = "90 秒內 USB 網路裝置沒回來（切不回 OFF）：附本 log，必要時重開眼鏡恢復網路"
	msgWatch       = "== 監看 90 秒：現在把眼鏡 SYSTEM > USB 相簿切 ON（已 ON 先 OFF 再 ON；沒出現拔插一次線）"
	msgWatchFound  = "偵測到 MTP 裝置出現（PID_0105/0106/0107/0108/0109/010A/010B/010C/010D/010E/010F/0110/0111/0112/0113/0114/0115），用時 %s"
	msgWatchNone   = "90 秒內沒偵測到 PID_0105/0106/0107/0108/0109/010A/010B/010C/010D/010E/010F/0110/0111/0112/0113/0114/0115 裝置"
	msgVerdict     = "判讀"
	msgDone        = "完成，把這個 log 傳回判讀："
	msgPressEnter  = "按 Enter 關閉..."
	msgVerdictOK   = "MTP 裝置有枚舉（1d6b:0105/0106/0107/0108/0109/010A/010B/010C/010D/010E/010F/0110/0111/0112/0113/0114/0115）：到檔案總管「本機」看 Ascent Goggles Gallery，複製一個 MP4 播放、試刪應被拒；再切 OFF 確認 USB 網路回來。"
	msgVerdictOnlyNet = "只看到 USB 網路裝置（1d6b:0104）、沒看到 MTP（0105/0106/0107/0108/0109/010A/010B/010C/010D/010E/010F/0110/0111/0112/0113/0114/0115）：切換失敗已 rollback（選單會自動回 OFF），看上方 FAIL_STEP 與眼鏡 log 的 FAIL 行；刷 r102 後重測。"
	msgVerdictNone = "Windows 完全沒看到 1d6b 裝置：gadget 沒綁上或沒重新枚舉。切 OFF 看網路回不回來；刷 r102 後重測，並附本 log。"
	msgVerdictUnknown = "看到 1d6b 裝置但 PID 不是 0104/0105/0106/0107/0108/0109/010A/010B/010C/010D/010E/010F/0110/0111/0112/0113/0114/0115 或狀態異常：附本 log 與裝置管理員截圖判讀。"
)
