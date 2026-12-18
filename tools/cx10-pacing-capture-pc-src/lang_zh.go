//go:build !en

package main

const (
	msgTitle = " CX10 120→60 上屏節奏一鍵擷取（候選，未實機確認）"
	msgIntro = ` 用途：依 Dot 選項 3 做 120→60 pacing 基線桌測，免手動 SSH。
 工具依序引導 4 段（720p60、864p60、864p120、864p120 重複），每段寫入
 ltrace 請求、等 20 秒、下載 trace 並當場分析，結果存時間戳資料夾。
 唯讀原則：只寫 DIR/ltrace.req（失敗時移除自己寫的 req），不重啟 app、
 不刷機、不改設定。若現行版未以 --trace-dir 啟動，工具會停下並存證據
 log——那是預期停止條件，不是工具故障；下一步是否做啟用 trace 的候選
 版由你決定，工具不會自行處理。

 開始前：
 1. 眼鏡開機、天空端已連線有畫面，USB 線連 PC。
 2. SYSTEM 內 USB 直播 / USB 相簿 / PC 螢幕全部 OFF（互鎖會停 USB 網路，
    SSH 192.168.3.1 會連不上）。
 3. 拆槳。固定條件全程不變：Max BW 20MHz、HUD 重繪 10Hz、錄影狀態一致、
    同一個橫掃場景；記下起始電壓，結束後連同資料夾一起回報。
 4. 每段照畫面提示切模式，確認條件後按 Enter，倒數 3 秒後開始 20 秒
    擷取，期間保持同樣橫掃動作。輸入 q 再 Enter 可隨時結束。`
	msgConnecting     = "連線 SSH %s ..."
	msgSSHFail        = "SSH 連不上（%v）。檢查：眼鏡已開機並等約 18 秒以上、USB 線接好、SYSTEM 內 USB 直播/USB 相簿/PC 螢幕全 OFF（互鎖會停 USB 網路）。處理後重新執行本工具。本次證據已存入資料夾。"
	msgSSHOK          = "SSH 已連上。擷取證據（model / 程序 / cmdline）..."
	msgTraceFound     = "找到 --trace-dir：%s（用這個目錄，不寫死 /tmp）"
	msgTraceAbsent    = "停止：kestrel 程序有在跑，但 cmdline 沒有 --trace-dir，代表現行版未啟用 ltrace。工具沒有寫入 req、沒有重啟任何東西、沒有刷機。證據（model/ps/cmdline）已存 log。下一步：是否做一個啟用 --trace-dir 的候選版，由你決定後再處理；不要為了量測直接刷未確認版本。"
	msgTraceUnknown   = "警告：cmdline 掃描無法確認（%s）。改用 /tmp 做 req 探測：第一段若 req 沒被吃掉，工具會移除 req 並停下，判讀為 trace 未啟用。"
	msgTraceBadDir    = "停止：--trace-dir 值不安全或非絕對路徑（%q），不寫入任何東西。證據已存 log，請回報。"
	msgSegmentHead    = "\n===== 第 %d/4 段：%s（第 %d 次）====="
	msgSegmentPrompt  = "請切到 %s，確認：Max BW 20MHz、HUD 重繪 10Hz、USB 直播/相簿/PC 螢幕 OFF、拆槳、天空端有畫面、同一橫掃場景。準備好按 Enter 開始（q 結束）..."
	msgCountdown      = "倒數 %d..."
	msgCapturing      = "擷取中 20 秒：保持同樣橫掃動作，不要切模式/開選單..."
	msgWaitingBin     = "等 ltrace.bin 寫出（最多再等 15 秒）..."
	msgReqWriteFail   = "寫入 ltrace.req 失敗（%v）。本段中止；檢查 SSH/USB 後可重跑工具。"
	msgReqNotConsumed = "停止：ltrace.req 沒被吃掉、ltrace.bin 未更新——trace 未啟用（現行版未以 --trace-dir 啟動，或目錄不對）。工具已移除自己寫的 req，沒有重啟/刷機。證據已存 log/report；下一步是否做啟用 trace 的候選版由你決定。"
	msgBinStale       = "req 被吃掉了但 ltrace.bin 沒更新（寫入失敗或目錄唯讀？）。本段無資料。按 Enter 繼續下一段，q 結束..."
	msgDownloadRetry  = "下載不完整（拿到 %d bytes，遠端 %d bytes），重試 %d/3..."
	msgDownloadBad    = "下載 3 次仍不完整（SSH 截斷是這台已知問題）。已保留部分檔 %s 並標記 partial，分析結果不可信。按 Enter 繼續下一段，q 結束..."
	msgEmptyTrace     = "這段 trace 是空的或沒有畫面事件（pictures=%d flips=%d）：天空端可能未連線/無畫面。先確認眼鏡有即時畫面。輸入 r 重做本段、Enter 繼續下一段、q 結束..."
	msgSegmentSaved   = "已存 %s（%d bytes，完整性驗證通過）"
	msgAskNote        = "這段區塊次數+主觀感受？打一行再 Enter（例：3 稍卡）；直接 Enter 跳過："
	msgSummaryHead    = "\n===== 彙總 ====="
	msgSummaryLine    = "%s：%s"
	msgDone           = "完成。把整個資料夾壓縮傳回判讀（report.txt + log.txt + pacing-*.bin）："
	msgStoppedEarly   = "已提前結束。把整個資料夾壓縮傳回判讀（已擷取的部分也有用）："
	msgPressEnter     = "按 Enter 關閉..."
	msgAnalyzeUsage   = "用法：cx10-pacing-capture.exe [-analyze TRACE.bin]（不帶參數=一鍵擷取）"
)
