# lou-base r68c（2026-12-15）r68b 按鍵修復，候選未實機

## 原因
r68b 刷入成功、進主畫面顯示 HD Ready，但所有按鍵無反應。上游
73a812c runtime 沒有 gnd401（CX10）按鍵定義：`board_is` 只認
gnd485（`caddx,ascent-gnd485`）與 steadydigital，CX10 的
compatible `caddx,ascent-f401` 落入
`panel: no front panel known for this board`，前面板 ADC 從未
開啟，選單自然無輸入。畫面/連線本身正常，純粹是按鍵路徑缺失。

## 解法
從 work-zh 移植最小按鍵路徑到 work-rebase，保留上游 BoxBeeper
結構，不整檔覆蓋舊版（舊版自帶 Pwm 實作）：
- `bsp/ascent_panel.hpp` 新增 `gnd401` namespace：compatible
  `caddx,ascent-f401`、ADC `/dev/i2c-1`（非 VRX 的 i2c-3）、
  位址 0x54、register 0、原廠 8 鍵表（REC 400 / ESC=Back 600 /
  Up 800 / Left 1000 / Right 1200 / Ok 1400 / Down 1600 /
  MATCH=Link 1800 mV，±89 mV 窗）。不可用 VRX 表：其 1800 是
  Back 且無 600。
- `platform/ascent_panel.cpp`：`board_is` 分支加 gnd401 →
  `open_gnd401()`（開 ADC+flock、無 LINK GPIO——1800 mV MATCH
  本身就是 Link、GPIO2 是 VRX 專用、蜂鳴器走上游
  `BoxBeeper(bsp::board().beeper)`）；poll 改 per-board
  decode/address/register，並接回 work-zh 的 ADC retry-open
  （節點延遲註冊時每 200 ms 重試、約 10 秒印一次失敗原因，
  r28/r29/r49）。
- `tools/test/ascent_panel_test.cpp` 加 gnd401 decode 檢查
  （8 鍵中心值、600=Back、1800=Link、全 word 無 OkBack），
  host 編譯執行 PASS。
- 差異存 `analysis/lou-base/r68c-gnd401-panel.patch`
  （3 檔，+118/−9）。

瘦身基底同 r68b：runtime 移除未用 `ui/1280x720/`，基底 r67
.fwu 只換 runtime（persist/bw_auto/Open8030 v0.3.0 保留）。
交叉編譯 450 目標通過；runtime 與 r68b 逐檔比對僅
`bin/kestrel-gnd` 不同，其餘 52 檔相同；二進位含
`caddx,ascent-f401`、`/dev/i2c-1`、`LINK=n/a`、
`ADC recovered` 字串（r68b 皆無）。

整包大小：打包腳本 `make-lou-base-r68c.py` 斷言
≤21,757,952 且 ≤21,600,000；安裝器 preflight
`checkEmbedded`→`checkFirmwareSize` 上限 21,757,952（r68b 已加，
中英同步，含單元測試），build-r68c.sh 建置時也擋超限包。

## 檔案
- `cx10-install-lou-base-r68c.exe`（中文）SHA-256 `e3272f3b5436b50d07806f3733f355c06ff6f49428c20c01cfc08df8cf75a802`
- `cx10-install-lou-base-r68c-en.exe`（English）SHA-256 `d610a97d65f86586e4de69835bd250026fbd04a168968b7054093643cbfc3306`
- `fpvos-cx10-lou-base-r68c.fwu` 20,920,194 bytes SHA-256 `d584b1172b6d4a821f915f7b9f4ecdf8d392001d08feef2d89ccde932483ffa4`（分區餘裕 837,758 bytes）
- runtime（瘦身）7,733,248 bytes SHA-256 `128f4ffa729098f494c65388d926166c818e61014026fe2ffe032372da1e58d2`
- runtime（完整）9,080,832 bytes SHA-256 `11957ba835d033348e36524a4a8dcf50a638d904c034f077ee15a46345428b68`

go vet/test 中英 PASS。判讀：刷 r68c 等背光後 10–20 秒，
英文新選單出現、方向/OK/ESC 可操作、REC 可切、MATCH 短按
配對（長按 8 秒 Upgrade）、基本連線有畫面、完整 Stats 可開；
log 應見 `panel: ADC=ready LINK=n/a beeper=...`。異常退 r67
（不要退 r68b，按鍵同樣無反應）。中文與其他 CX10 功能未接回，
屬階段 3/4。
