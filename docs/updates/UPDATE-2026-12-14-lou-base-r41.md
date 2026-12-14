# lou-base r41（2026-12-14）候選版，未實機確認

基底 r40。回復保留 `cx10-install-lou-base-r23.exe` / r40。
使用者實測 r40 約 20 秒出畫面，仍慢，要求 handshake 加速版。

## 原因及解法（候選，非根因宣稱）

查 runtime 原始碼（`radio/ar8030_link_air.cpp` / `ar8030_link.cpp`）：
handshake 本身 10 幀、每幀間隔 250 ms（PA brownout 防護，
`usleep(250000)`），共約 2.5 秒，這段不縮。
若該次 handshake 遺失（例如緊接著 AUTO 頻道搬移、link 重組），
`video_silent_check` 原本要等 5 秒才判定 video gone，
再加 6 秒 re-handshake 冷卻才重送——單這一輪就可能多等約 8 秒，
與 20 秒體感相符，但未有 log 證明這就是主因。

解法（r41，單一變量，不改 auto_band）：
- 僅限首畫面前（`last_data_ms == 0`）：video gone 判定 5 s → 2.5 s，
  re-handshake 冷卻 6 s → 3 s。
- 影片流過之後恢復原節拍（2.5 s / 6 s / 15 s），飛行行為不變。
- PA 250 ms 幀間隔保留；kernel/DTB/radio 設定不變。
- 新增 log：`ar8030: first video bytes, Nms after last handshake
  (rehandshakes=K)`，供判讀時間花在哪。

若 r41 仍約 20 秒，代表瓶頸不在 re-handshake 冷卻，
下一步看 log 的 link state / handshake / first video 時間戳，
再決定單變數試 auto_band 原廠 10/3/10 或其他節拍。

## 交付

- `analysis/lou-base/fpvos-cx10-lou-base-r41.fwu` 21,534,193
  SHA-256 `f0e5a16ba3ea20b9e970faaeb384becdfc4dbd792266f274e838ff4bbd7b5de6`
- `upstream-integration/cx10-install-lou-base-r41.exe`
  SHA-256 `4ff232fa9ff1f77790e3494da6de81040294229597d31f29eae3ee699a60730a`
- `upstream-integration/cx10-install-lou-base-r41-en.exe` (English version)
  SHA-256 `d6c6ddad51b2f95cf181a21785da12356ed37410b827332eb3a7d97bbb88ec33`
- zh runtime 8,355,840（aarch64 gcc，KG_REV `ac54934-zh-r41`，
  SHA-256 `2b9e823fb8b20da1ded0139ec7c87915f1d73b50f385e1319e8d2e16557fa55a`）
- go vet/test 中英 PASS（build-r41.sh）；安裝工具無 YES/y、
  preflight、單一 log 含 UART boot log（沿用 r40 工具）

## 驗證（未實機確認）

1. 刷 r41，等背光 10–20 秒判讀顏色。
2. 同一位置天空端冷開機計時「上電→畫面出來」3 次，與 r40 約 20 秒比。
3. 飛一趟確認連上後無更頻繁搬頻道/重連、錄影正常。
判讀：明顯變快且穩定＝保留；沒變快＝瓶頸不在此，回傳 log 看
first video 時間戳；異常刷回 r40 或 r23。
