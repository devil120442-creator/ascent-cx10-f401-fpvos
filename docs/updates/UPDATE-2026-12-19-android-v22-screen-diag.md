# Android v22 螢幕→眼鏡診斷修復 / Screen-to-goggles diagnostic fix

## 中文
原因判讀：v21 影片狀態「NCM 連線中 SYN 等 ARP port=… rx=0」是觀戰路徑（8080）格式，不是螢幕路徑（8081）。螢幕失敗後 app 自動重啟觀戰，觀戰因 interlock（PC 螢幕 ON 時 USB 直播 OFF）SYN 無回應，覆蓋真正螢幕失敗原因。另觀戰執行緒只 join 2 秒，理論上可能與螢幕 link 同時 claim NCM 介面造成 ARP rx=0。

v22 改動：
- 切螢幕前等觀戰執行緒完全退出（最長 10 秒），未退出中止並明示介面被佔。
- 螢幕失敗停在診斷畫面，不自動回觀戰；手動停止才回觀戰。
- 螢幕狀態顯示 8081、ARP、rx/tx、synRetry；SYN 失敗訊息區分 arp=false/rx=0（網路未回應/介面被佔）與 arp=true（服務未 ON）。

測試：裝 v22，關 app 重開，眼鏡 USB 直播/相簿 OFF、PC 螢幕最後 ON，Pad 按螢幕→眼鏡允許擷取。成功看已連上/推流；失敗截圖完整診斷狀態（不要只截觀戰狀態）。

未實機確認，候選版。

## English
The v21 video status was the viewer path (8080), not screen (8081): screen failure auto-restarted the viewer, whose SYN then failed under interlock and overwrote the real cause. v22 waits for the viewer thread to fully exit before claiming NCM, keeps screen failures on a diagnostic screen, and reports ARP/rx/tx/synRetry for 8081. Candidate, not hardware-confirmed.
