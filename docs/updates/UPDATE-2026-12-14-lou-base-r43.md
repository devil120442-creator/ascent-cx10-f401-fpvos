# lou-base r43（2026-12-14）候選版，未實機確認

基底 r40（節拍回到 r40）。回復保留 `cx10-install-lou-base-r23.exe` / r40。
r42 為錄音版，未覆蓋。

## 實測背景

同條件計時（眼鏡冷開機到按鍵有反應，再飛機上電同時開始計時）：
- r40：14 / 24 / 41 / 40 秒，波動大，40 秒級代表多輪重試。
- r41（首畫面前 re-handshake 冷卻 6s→3s、gone 5s→2.5s）：35 / 37 / 36 秒，
  比 r40 更差且穩定慢——重送加速沒治到，撤除。

## 原因及解法（候選，非根因宣稱）

Open8030 的 `bb_config` auto_band 為 scan_count/scan_inr/round_inr
= 3/0/0，原廠 stock 為 10/3/10。auto_band 是 radio 載入時參數
（load-time，連上後改要重載 radio 會斷鏈），所以只能整包換值 A/B。

解法（r43，單一變量）：直接以 r40 fwu 為基底，只改 rootfs
`lib/firmware/open8030.json` 的 auto_band 三值 3/0/0 → 10/3/10；
stock `bb_config_gnd.json` 本來就是 10/3/10 不動；
kernel/DTB/runtime 與 r40 完全相同（r41 加速不在內）。
打包腳本以 JSON 語意 diff 驗證只有這三值不同。

若 r43 仍慢或更慢，代表瓶頸不在 auto_band 掃描參數，
下一步回傳 log 看 link state / handshake 時間戳再決定；
不要同時疊加其他節拍修改。

## 交付

- `analysis/lou-base/fpvos-cx10-lou-base-r43.fwu` 21,535,990
  SHA-256 `8a44357fa17099883c9a5f274b539177a13e5e5a4782b7f9a5c8f113745c1bbf`
  （基底 r40 fwu SHA-256 `e954e686…5a3`）
- `upstream-integration/cx10-install-lou-base-r43.exe`
  SHA-256 `b3c30d331d6c34291985efe2384c27a79ed1e85fa36adf2363bf348ad992a2da`
- `upstream-integration/cx10-install-lou-base-r43-en.exe` (English version)
  SHA-256 `73d1956b95a54ccf8cc1bbaf6fc6c2dd92807b22c5b9ba1526398b58aa595556`
- 腳本：`analysis/lou-base/make-lou-base-r43.py`、
  `upstream-integration/cx10-install-lou-base-pc-src/build-r43.sh`
- go vet/test 中英 PASS；安裝工具無 YES/y、preflight、
  單一 log 含 UART boot log（沿用 r40 工具）

## 驗證（未實機確認）

1. 刷 r43，等背光 10–20 秒判讀顏色。
2. 同條件計時 3 次（眼鏡冷開機到按鍵有反應，飛機上電同時計時），
   與 r40 的 14/24/41/40、r41 的 35/37/36 比。
3. 飛一趟確認連上後無更頻繁搬頻道/重連、錄影正常。
判讀：40 秒級消失且穩定＝保留；沒改善＝瓶頸不在 auto_band，
回傳 log；異常刷回 r40 或 r23。
