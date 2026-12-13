//go:build !en

package main

const (
	msgTitle             = "CX10 PC HUD 合成工具（FPV 錄影 + telemetry → 含 HUD 影片）"
	msgUsage             = "用法：把 exe 放進錄影資料夾雙擊（批次處理整個資料夾），或把錄影檔/資料夾拖到 exe 上。\n錄影檔旁需有同名 .telemetry.jsonl（眼鏡錄影時自動產生，複製時要一起複製）。"
	msgPressEnter        = "按 Enter 關閉..."
	msgScanning          = "掃描錄影檔中..."
	msgFound             = "找到 %d 部有 telemetry 的錄影"
	msgNone              = "找不到可合成的錄影：確認 .mp4 旁有 .mp4.telemetry.jsonl，且不是 _screen/_hud 檔。"
	msgFFmpegDL          = "找不到 ffmpeg，自動下載 Windows 版（gyan.dev，約 119MB，只需一次；進度每 2 秒更新，可按取消）..."
	msgFFmpegProg        = "下載 ffmpeg：%.1f / %.1f MB（%d%%，%.1f MB/s）"
	msgFFmpegProgUnknown = "下載 ffmpeg：已下載 %.1f MB（%.1f MB/s）"
	msgFFmpegExtract     = "解壓內嵌 ffmpeg（只需一次）..."
	msgFFmpegEmbedFail   = "內嵌 ffmpeg 解壓失敗（%v），改嘗試下載。"
	msgFFmpegReady       = "ffmpeg 就緒，開始合成。"
	msgFFmpegTimeout     = "下載逾時或已取消（30 秒無資料會自動中止）"
	msgFFmpegFail        = "ffmpeg 下載失敗：請手動安裝 ffmpeg 並加入 PATH，或把 ffmpeg.exe 放在本工具旁邊再跑一次。下載錯誤：%v"
	msgComposing         = "[%d/%d] 合成 %s（%dx%d %.3g fps，全幀）→ %s"
	msgSkipExists        = "[%d/%d] 跳過 %s：輸出已存在（加 -overwrite 可重做）"
	msgDoneOne           = "  完成：%s"
	msgFailOne           = "  失敗：%v"
	msgSummary           = "全部結束：成功 %d、跳過 %d、失敗 %d。原檔未更動，成品為 *_hud.mp4。"
	msgNoHUD             = "telemetry 內無可用 HUD 快照"
)

const (
	uiHint       = "把錄影檔或資料夾拖進視窗，或用下方按鈕加入。錄影旁需有 .telemetry.jsonl。成品 *_hud.mp4，原檔不動。"
	uiAddFiles   = "加入檔案..."
	uiAddFolder  = "加入資料夾..."
	uiRemove     = "移除選取"
	uiClear      = "清空"
	uiStart      = "開始合成"
	uiCancel     = "取消"
	uiBFOSD      = "包含 Betaflight OSD（眼鏡上預設不顯示）"
	uiOverwrite  = "覆寫已存在的 *_hud.mp4"
	uiCodec      = "編碼器"
	uiReady      = "就緒"
	uiNoFiles    = "清單是空的：先加入錄影檔或資料夾。"
	uiAdded      = "已加入 %d 部（清單共 %d 部）"
	uiNoneAdded  = "沒有加入：找不到有 .telemetry.jsonl 的錄影（_screen/_hud 檔不處理）。"
	uiWorking    = "合成中... %d/%d  %d%%"
	uiCancelled  = "已取消。"
	uiOpenFilter = "錄影檔 (*.mp4)"
	uiScanning   = "掃描錄影檔中，請稍候..."
	uiWaitScan   = "還在掃描錄影檔，掃完再按開始合成。"
	uiPickFolder = "選擇錄影資料夾"
)
