# lou-base r75（2026-12-16）全形標點字形修正＋全字檢查，候選未實機

## 原因
r74 照片：`ENTER○○配對`、`OK○○開啟`、`ENTER○○格式化`，說明中
`來自飛控○○MSP 輪詢○○○○HUD`、`OSD○○請`。字串本身是全形標點
（`ENTER：配對`、`（MSP 輪詢），`、`OSD，請`），每個全形標點顯示成
兩個圓框、寬度兩倍。

根因在 `tools/ui_font_bake.py`：icon 字形是 U+E000–E002，但判斷寫
`code >= 0xE000`，全形標點 U+FF08/FF09/FF0C/FF1A/FF1B/FF1F
（（），：；？）全部被當 icon，烘成 E001 的雙圓框圖、advance 80
（正常 40）。r74 的缺字檢查只查「字在不在子集/atlas」，這 6 字都在，
所以沒抓到；bitmap 與 E001 逐 byte 相同。

## 全字檢查（所有字，含標點）
掃描 kestrel-gnd 全部原始碼字串字面值（排除 third_party/web/測試，
`\x` UTF-8 跳脫正確解碼）：692 個不同字元、非 ASCII 599 個。
對照烘焙後 canopy atlas 逐字驗證：存在、advance 合理、ink 非零、
bitmap 不等於 icon、非 ASCII 無重複 bitmap。

- 壞字形：只有上述 6 個全形標點。
- 缺字（實 UI）：地區名 `Å ô’ ç é`（Åland、Côte d’Ivoire、
Curaçao、Réunion），原烘焙 filter 只收 >=0x2E80 與全形區，
這 5 字被丟棄顯示 `?`；且 `has_cjk()` 舊 byte 判斷（lead >=0xE3）
不認 Latin-1/’/—/…/·，會送去沒有這些字的 native 小字體。
- 缺字（非 UI）：`hud/osd_video.cpp` 終端 printf 的方框/區塊字
─│└▂▃▄▅▆▇█，不經眼鏡字體，不補。
- ASCII 標點全在 atlas、ink 正常（空格除外）；° • 為內建；
U+E000–E002 icon 正常。
- zh_chars 未用字 7 個（佇倒勾排斷當起）保留。

## 解法
- `ui_font_bake.py`：icon 判斷改精確 `code in (0xE000,0xE001,0xE002)`
（advance、bitmap、kerning 三處）；CJK filter 改收 zh_chars 內
所有非 ASCII 字元。
- `zh_chars.txt` 587→607 字：補地區名 5 字＋常用標點
！「」『』《》〈〉・—…·～（兩份同步）。
- `perspective_text.cpp has_cjk()`：改逐 codepoint 判斷，
非 ASCII 且非 °/• 即走 canopy atlas；icon 行為不變。
- 基底 r67 fwu 只換 runtime，其餘原封；瘦身版無 ui/1280x720。
- diff：analysis/lou-base/r75-glyph-audit.patch（含 r68c–r75 累積
與 zh_chars.txt）；驗證腳本 analysis/lou-base/verify-glyphs.py；
範例渲染 analysis/lou-base/r75-glyph-sample.png。

## 驗證（host，未實機）
- 交叉編譯 450 目標通過；go vet/test 中英 PASS。
- 新 atlas 707 glyphs（686+21）；全字掃描 MISSING 僅終端方框字，
BAD glyphs []、重複 bitmap []。
- 全形標點 advance 40、ink/bbox 正常（：ink 64、（144、）146、
，69、？177、；104）；範例字串渲染目視正確：
`ENTER：配對 OK：開啟`、說明句、地區名與標點列。

## 已知缺口／待查
- 錄影沒聲音（雙模式音頻未接回）不含在此版。
- 使用者回報偶爾通電無 beep 聲且不開機（2026-12-16），記錄待查；
本版只改字形，不含此問題修正。待查時需：發生頻率、當時版本、
電池電壓/供電方式、無 beep 時背光/LED 狀態、重插電是否恢復、
若能抓 UART boot log 最佳。

## 檔案
- cx10-install-lou-base-r75.exe（中文）SHA-256 c26b10747fa42b05907feb3ccb82c582f974dc5cfd4760f392b603256e3f503f
- cx10-install-lou-base-r75-en.exe（English）SHA-256 de50936b233337befcd54d0a1dca5eaf72bfae0cfedc7fee48b1c18f48d1875f
- fpvos-cx10-lou-base-r75.fwu 21,138,863 bytes SHA-256 fd337e29e6dc6b40c54ea483c8b7e111b431f02973cb7d2b4d5c041d86967855（餘裕 619,089）
- runtime 瘦身 7,954,432 bytes SHA-256 3a6a2bcd61924333fc4384b048e8f91e21993ad31dc2ec689e07d59bab6d9219

判讀：刷 r75 後配對/格式化列顯示 `ENTER：配對` 單冒號、說明中
（），正常、各地區名無 `?`、各選單無 ○○；異常退 r67。
