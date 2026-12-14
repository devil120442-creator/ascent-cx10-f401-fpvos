# lou-base r47 開機時間版（2026-12-14）

候選版，未實機確認。

## 原因
r46 連線速度使用者實測快了很多、連線問題解決；接著處理開機
時間。眼鏡開機到按鍵有反應實測 26 秒，遠高於先前依 script
固定等待推估的 9–15 秒，需實測分段才知道時間吃在哪段。
同時 r44 的 rcS 分段 log 沒被抓 log 工具抓到（0 行）：rcS 只
echo 到 console、未寫入任何檔案，且 `cut -d -f1` 分隔符遺失，
uptime 值本身也不可靠。

## 解法
- S44 radio `wait_ready` 輪詢 1s → 0.1s（迴圈 20 → 200 次，
  總逾時維持 20 秒）：平均省約 0.45 秒，零風險。
- rcS 分段 log 改寫入 `/run/cx10-boot.log`（tmpfs，rcS 前已
  mount；同時 tee 到 console），修正 `cut -d' ' -f1`，並加
  rcS start/end 行。每個 init script 都有 start/end uptime。
- 抓 log 工具 `cx10-link-diag-fetch.exe` 同步更新：先
  `cat /run/cx10-boot.log`，舊版 grep 作 fallback。
- 其餘 r46 基底不變：peer 輪換 1 秒＋上次連上優先、auto_band
  3/0/0、diag log、r42 錄音預設關、runtime/kernel/DTB 相同。

## 檔案
- `fpvos-cx10-lou-base-r47.fwu` 21,615,985 bytes
  SHA-256 `2bb64360c344d83212d2582f4e52bb7acf1daee2bf78baac2ca4c4af97be6f4a`
- `cx10-install-lou-base-r47.exe`
  SHA-256 `f2531fb434f034f44060a9393ed519b10901186cbc422a5a8a4779a98789ae20`
- `cx10-install-lou-base-r47-en.exe`（English version）
  SHA-256 `11d2fb264ebb2b940e4f4069068fbbc17a76d1e4a4bf05fd2d749e86ca1b35fd`
- `cx10-link-diag-fetch.exe`（更新版，抓 boot log）
  SHA-256 `43fe731eb08c0de99b39df0bd3c06daf052603625479c92dd4d1d442b29b6db9`
- `cx10-link-diag-fetch-en.exe`（English version）
  SHA-256 `34558d6ac547b6d5f361a5f2248a493551e701b37ce2548cd4d81e93755032d3`
- runtime 沿用 r46 `ac54934-zh-r46` 8,437,760 bytes
  SHA-256 `5158f13397bbefb9c87f913de311f22d5177980ba0233dc72b039b341d107603`
- 腳本 `analysis/lou-base/make-lou-base-r47.py`、
  `upstream-integration/cx10-install-lou-base-pc-src/build-r47.sh`
- go vet/test 中英 PASS（安裝工具＋fetch 工具）；rcS/S44
  `sh -n` 語法檢查與 rcS 模擬執行驗證 log 寫入正確；
  安裝工具無 YES/y、preflight、單一 log 含 UART boot log。

## 判讀
刷後等背光 10–20 秒。冷開機計時到按鍵有反應，測 3 次對比
26 秒；測完不要關眼鏡，接 PC 跑更新版
`cx10-link-diag-fetch.exe` 回傳 log，看 rcS 各段 uptime 差
（哪個 Sxx 吃最多），再決定下一步（S40/S50 後移等）。
- 開機略快且 log 有分段 = 成立，依分段做下一版
- log 仍無 boot 分段 = 回傳 log 查 /run 寫入
- 異常（radio 未起、連線變慢）= 退回 r46
異常退回 r46/r45/r23。
