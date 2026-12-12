# lou-base r12：選單中文化（2026-12-13）

## 內容
- 以 r11 為基底（DVR 選單 Auto Record 開關、長按 REC 切換 radio 韌體、
  解鎖自動錄影、顯示同步皆不變），只換重編的 dev runtime。
- 選單繁體中文：翻譯 kestrel-gnd `hud/lvgl/model.cpp`、`hud/lvgl/view.cpp`、
  `hud/osd_menu_rows.cpp`、`hud/hud_menu.cpp` 的選單標題/項目/值/提示
  與主要說明（約 280 處字串）；HUD 數字、單位與長篇說明保留英文。
- 字型：Noto Sans CJK TC 子集 287 字烘入 40px canopy atlas
  （`tools/ui_font_bake.py --cjk-font/--cjk-chars`，字表 `tools/zh_chars.txt`）；
  `FontAtlas` glyph 上限 256→1024；`canvas()` 對含 CJK 文字改用
  canopy atlas 縮放繪製，英文維持原生選單字級。
- 版面：中文標籤寬度皆短於英文原文（如「眼鏡無線電韌體」7em < 9.9em），
  不溢出選單列寬（host 估算，未實機驗證）。

## 交付
- `analysis/lou-base/fpvos-cx10-lou-base-r12.fwu`：21,421,074 bytes，
  SHA-256 `6d97292fe748721c149e22b1d90a91776fa818b4ca1a8cf098522b1ed1d90c9a`
  （rootfs 15,711,437 ≤ 16MiB 上限）
- zh runtime：8,249,344 bytes，SHA-256
  `720171668ee85448de21142b74a0e64a355cdb0a0a29ccee5bc0ba23db3d337c`
- `upstream-integration/cx10-install-lou-base.exe`（r12，SHA-256 `d37ccc0a…4515`）
  與英文版 `cx10-install-lou-base-en.exe`（`e05159f0…187a`），go vet/test PASS
- 打包腳本 `analysis/lou-base/make-lou-base-r12.py` 可重現

## 驗證步驟
1. 雙擊 install exe 直接刷（等背光亮後 10–20 秒）。
2. 開選單確認繁體中文（地面端/天空端分頁、DVR 解鎖自動錄影等），
   無 `?` 缺字、無溢出截斷。
3. HUD 數字/單位維持英文；長按 REC 切換、解鎖自動錄影行為不變。
4. 異常刷 `cx10-install-lou.exe` 回 lou 全版。
