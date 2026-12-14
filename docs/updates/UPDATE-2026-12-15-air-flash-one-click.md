# 天空端一鍵刷 fpvOS（2026-12-15，候選版未實機確認）

`cx10-air-flash.exe`（中文，自用）/ `cx10-air-flash-en.exe`（English version）

- 自動偵測 Lite/Lite+ USB serial（VID/PID 候選 + cmd60 身分驗證）
- 讀原廠版本自動判斷 18.21.10 / 18.21.17 / 18.21.18，內嵌 fpvOS beta1 映像只改 ASW 版本 byte（0x10）對應版本（17/18 映像 SHA-256 與先前實機刷過的降版映像逐 byte 相同）
- 已是 fpvOS（detail normal/bridge/clean RAM mode）直接拒寫；未知版本/身分不符拒寫
- 流程：cmd3 clean 重開進更新模式 → 身分/版本再驗證 → cmd114/115/116/117 傳檔（MD5、每 chunk ack 計數驗證、不重送 data chunk）→ cmd118 寫入進度 → 重開後 cmd60 驗證韌體名
- 刷機中勿斷電勿拔線；失敗 log 回傳判讀。退回原廠：fpvOS Flasher Switch to stock firmware 或重刷原廠映像。
- 參數：`-port COMx` 指定埠、`-wait 秒`、`-dry-run` 只偵測判斷不寫入。
