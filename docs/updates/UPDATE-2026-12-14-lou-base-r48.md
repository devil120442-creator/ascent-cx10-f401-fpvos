# lou-base r48 開機診斷版（2026-12-14）

候選版，未實機確認。

## 原因
r47 實測開機到按鍵反應約 27 秒。r47 rcS 分段 log 顯示：
rcS uptime 9.46 秒才開始（U-Boot+kernel 佔 9.46 秒），全部
init 13.26 秒結束，kestrel 13.16 秒啟動；S40/S50 合計僅約
0.1 秒，S44 radio 段 1.87 秒、S45 panel 0.64 秒。剩約 14 秒
在 kestrel 啟動到按鍵反應之間（panel ADC / i2c deferred
probe / settings / radio 前置），需時間戳定位。

## 解法
- 新增 `S66cx10-boot-watch` 背景 watcher：每 0.2 秒檢查並把
  轉換時刻 append 到 `/run/cx10-boot.log`（fetch 工具已抓）：
  /dev/i2c-1、/dev/i2c-4 出現、kestrel log 出現、`panel: ADC=`
  行、首條 ar8030 diag；未就緒時每 2 秒 heartbeat，60 秒逾時。
- 非畫面服務後移至 kestrel 之後：S40network→S70network、
  S50crond→S71crond、S50dropbear→S72dropbear（SSH 稍晚可用；
  合計僅約 0.1 秒，主要為排除干擾）。S40ar9311-usb 保留原位：
  S61 bridge 模式與 fetch 工具依賴 USB gadget，且僅約 0.05 秒。
- 其餘 r47 基底不變：peer 輪換 1 秒＋上次連上優先、auto_band
  3/0/0、diag log、r42 錄音預設關、runtime/kernel/DTB 相同。

## 檔案
- `fpvos-cx10-lou-base-r48.fwu` 21,616,535 bytes
  SHA-256 `34c884db14e36a14a0d8d42ac280860d1a773875ee0476fdcf16ffb315f6890e`
- `cx10-install-lou-base-r48.exe`
  SHA-256 `afc7cdd5b3247c818a2476ec01b402feb1e80ef97311e83d625929b8d73fb486`
- `cx10-install-lou-base-r48-en.exe`（English version）
  SHA-256 `8c8236df0b2b8694550615c57f71f13005562d6d93e7dfcd2e55860af1670898`
- runtime 沿用 r46 `ac54934-zh-r46` 8,437,760 bytes
  SHA-256 `5158f13397bbefb9c87f913de311f22d5177980ba0233dc72b039b341d107603`
- 腳本 `analysis/lou-base/make-lou-base-r48.py`、
  `upstream-integration/cx10-install-lou-base-pc-src/build-r48.sh`
- go vet/test 中英 PASS；watcher `sh -n` 通過；安裝工具無
  YES/y、preflight、單一 log 含 UART boot log。

## 判讀
刷後等背光 10–20 秒。冷開機計時到按鍵反應 3 次對比 27 秒；
測完不要關眼鏡，跑 `cx10-link-diag-fetch.exe` 回傳 log，看
watch 行：i2c-1 何時出現、panel ADC 何時 ready、heartbeat
卡在哪項，定位 14 秒後下一版對症修。
- watch 行齊全 = 依時刻判讀
- 按鍵仍約 27 秒但 panel 早 ready = 慢在 UI/輸入路徑，另查
- 異常（SSH 不起、連線變慢）= 退回 r47
異常退回 r47/r46/r23。
