# lou-base r39（2026-12-14）

基底 r38。回復保留 `cx10-install-lou-base-r23.exe`。
使用者實機回報：匯出失敗，畫面「匯出失敗OO原檔未變更OOInvalid
Betaflight glyph atlas」；選單「匯出含 HUDOO取代原檔OO」有不明符號。

## 原因及解法

### 1. 匯出失敗 Invalid Betaflight glyph atlas

原因：r19 新增 1536x864 UI profile 烘焙，Betaflight glyph atlas
尺寸為 28x43；但載入端 `BetaflightAtlas` 白名單只接受 1080p 的
36x54 與 720p 的 24x36，從沒跟上 864p。匯出 864p 錄影時
kestrel-export 用 1536x864 profile 建 View，載入
`betaflight.kui` 直接 throw，匯出在開始前就失敗（原檔未變更，
符合 r38 保護設計）。實時 HUD 用 1920 profile 所以平常沒事。

解法：載入端接受所有已烘焙 profile 尺寸（寬 8–72、高 12–108
合理範圍檢查，512 glyph 不變）；draw 縮放本來就是通用公式。

### 2. 不明符號 OO

原因：全形標點（），：；？在 zh_chars.txt 裡有，但字型烘焙
`ui_font_bake.py` 只收 `ord >= 0x2E80` 的字元，全形標點
（U+FF08 等）被過濾掉，canopy atlas 缺 glyph，畫面以 OO 呈現。
r38 補的是漢字，沒補到這一層過濾。

解法：烘焙條件加收 U+FF00–FFEF；重編後 canopy-font.kuf 425
glyph，含 0xff08/09/0c/1a/1b/1f 已驗證。

kernel/DTB/radio 不變。

## 交付

- `analysis/lou-base/fpvos-cx10-lou-base-r39.fwu` 21,533,426
  SHA-256 `7d80ffb6011ab11ef48d312b94da0897bf8da525f0bd17f440d4ad6eb0f8ce7a`
- `upstream-integration/cx10-install-lou-base-r39.exe`
  SHA-256 `1eb08150df1243f51ab8f4dc8675b94a2fba8b13cac4a4d64cdb621cbba086e5`
- `upstream-integration/cx10-install-lou-base-r39-en.exe`
  (English version)
  SHA-256 `336b6215504597cd6617851eccda084d9c3807c66a2458db2eb4ba9c694e2221`
- zh runtime 8,355,840（aarch64 gcc 13.3，KG_REV `ac54934-zh-r39`，
  SHA-256 `b46dcc3a17136988e1dd805741e5a8e29c4c143ef70dd5755fec0918d465c4e8`）
- go vet/test 中英 PASS（build-r39.sh）

## 驗證（未實機確認）

刷 r39 等背光 10–20 秒；相簿選單應顯示「匯出含 HUD（取代原檔）」
無 OO；匯出一部 864p 錄影應完成並取代原檔、播放含 HUD。
失敗傳 log 看 `export:` 行；異常刷回 r23。
