# CX10 自行建置指南（lou-base r118）

中文版 | [English](BUILDING.en.md)

> 結論先講：**clone 本 repo 後，備齊兩個輸入檔就能直接打包 r118
> `.fwu`**，不需私人目錄、不需網路。兩個輸入（r117 base `.fwu`、
> r118 runtime squashfs）不收入 repo，原因與取得方式寫在下方；
> 這是刻意的邊界，不是漏放。原廠首裝 bootstrap 同樣不在公開
> repo（見最後一節），公開安裝器只適用已在跑 fpvOS 的眼鏡。

## 一鍵打包（輸入備齊後）

```sh
python3 lou-base/build-r118.py \
  --base-fwu fpvos-cx10-lou-base-r117.fwu \
  --runtime  runtime-rebase-r118.squashfs \
  --out      fpvos-cx10-lou-base-r118.fwu
```

- 只需 Python 3 標準函式庫。腳本先驗證再寫檔：base hash 必須等於
  pin 值、`.fwu` header/CRC/每段 SHA-256、rootfs 內
  open8030.json／USB MAC／gallery `CX10-GALLERY-R111` 標記、
  runtime 必須是 squashfs 且與 base 內舊版不同、分區上限
  21,757,952 bytes。任一項不過就停，不產生輸出。
- 可重現：gzip mtime=0、uImage 時間戳取 `SOURCE_DATE_EPOCH` 或
  `--timestamp`（預設 0）。相同輸入 → byte-identical 輸出。
  歷史 r118 用當下時間當 uImage 時間戳，所以預設輸出 hash 與
  歷史檔不同，內容段（kernel/dtb/rootfs cpio）相同；要對歷史
  hash 請傳 `--timestamp <原始時間戳>`。
- 輸入清單與 pin 全表：`lou-base/BUILD-INPUTS-r118.json`。
- 歷史腳本 `lou-base/make-lou-base-r118.py` 保留為工作紀錄，
  內含私人路徑（`analysis/lou-base/`、`.fpvos-build/`、
  `fpvOS-upstream/tools/`），新 clone 跑不了，不要用它建置。

## 輸入 1：r117 base `.fwu`

- 檔案：`fpvos-cx10-lou-base-r117.fwu`
- SHA-256 pin：`fe0999cee109691abecc1c60e36e2f53a46b95de2de2c56da8f71a26155651df`
- 內容：lou 的 kernel+rootfs（carabidulebabat / lou，功勞標註見
  FLASHING.md）+ 本專案 DTB。r118 只換 runtime，kernel/DTB/
  radio 設定/gallery daemon 全部繼承 r117 不變。
- 為何不在 repo：lou 已同意公開散布 `.fwu` 並標註功勞
  （2026-12-15），公開 release 是 `releases/lou-base-r55/` 與
  `r58/`；r117 是中間版、未作 release 發布。取得方式：用你自己
  的建置鏈（`lou-base/make-lou-base-r*.py` 逐版腳本 + 上游
  runtime）產出，或從你已刷機裝置備份。hash 對不上 pin 時
  腳本會拒絕；`--allow-different-base` 只供實驗，產出不再是 r118。
- 注意：lou 的 fork 原始碼與他實際 `.fwu` binary 已知不一致
  （radio keys 較弱、缺 GM8827C init），照 fork 建不出相同
  kernel/rootfs；以 binary 為準。

## 輸入 2：r118 runtime squashfs

- 檔案：`runtime-rebase-r118.squashfs`
- pin：kestrel-gnd `73a812c` rebase 線（pins 標記
  `73a812c-rebase-r80`）。
- 重建方式（部分）：clone `gehee/kestrel-gnd` 到該基底，依版號
  順序套用 `patches/` 內的 r 系列 patch（現有 23 支：r68c、
  r70–r80、r88–r91、r113×2、r114–r118，含
  `r118-usb-session-only.patch`），中文翻譯用
  `lou-base/zh-translate.py` + `lou-base/zh_chars.txt`，字形
  子集用 `lou-base/verify-glyphs.py` 檢查（新 UI 字串必須在
  子集內；control ID 與專有名詞不翻譯）。
- **誠實盲點：r69、r81–r87、r92–r112 沒有 patch 存檔**，字型
  atlas 產生步驟也不在 repo 內，所以只靠 `patches/` 無法從
  乾淨上游完整重播出 byte-identical 的 r118 runtime；缺口版號
  變更見 `docs/CX10-VERSIONS-NOTES.md`、`docs/updates/` 逐版
  紀錄。打包步驟本身（`build-r118.py`）是完整可重現的，
  runtime 取得是目前唯一的非自足環節。
- r118 本身的變更只有一項：USB 直播／PC 螢幕／USB 相簿三者
  每次開機預設 OFF（session-only），選單手動開啟與互鎖不變。

## 打包後：安裝器與刷入邊界

- 一鍵安裝 exe 原始碼：`tools/cx10-install-lou-base-pc-src/`
  （Go；把你建的 `.fwu` 依其 build 腳本內嵌，中英雙版）。
- **安裝器走 SSH（192.168.3.1），前提是眼鏡已在跑 fpvOS。**
  純原廠眼鏡 USB 是 192.168.3.102、沒有 SSH，安裝器連不上。
  「每版完整韌體、不需逐版升級」只對已在 fpvOS 的裝置成立。
- 原廠 → fpvOS 的首裝 bootstrap **不公開**：上游正式支援
  （fpvOS #63，2026-12-30 合併進 `next`）目前是 experimental
  build-only、updater 拒絕 NAND 寫入、只能 RAM boot；在它能
  安全寫入並證明回原廠 round trip 之前，公開首裝路徑不發布。
  私下單一測試者包不轉傳。不要用其他 build 的 updater 安裝
  #63 的 `.fwu`。
- 退回原廠：`tools/cx10-restore-stock-pc-src/` 原始碼（只寫
  原廠 kernel+dtb、保留 userapp0）；需自備原廠 kernel/dtb
  封包（原廠韌體不收入 repo），無公開 restore exe。

## 上游 pin（2026-12-30）

| 項目 | 狀態 |
|---|---|
| fpvOS #63 CX10 board target | 已合併 `next`，experimental build-only，NAND 寫入被拒，RAM boot only |
| Open8030 #1 ascent-f401.c | 已合併 `main`，RF 未驗證；r118 仍用繼承的 VRX-profile radio |
| kestrel-gnd runtime 基底 | `73a812c` |
| kestrel-gnd #51 / kestrel-air #8 | open 未合併（音訊 PR） |
| 天空端音頻 | `patches/kestrel-air-audio/`，softfp 必須，hard-float 會連不上 |

## 未驗證／盲點

- 本頁打包腳本以歷史 r118 腳本的邏輯參數化，輸入 hash/marker
  全驗證；但「你重建的 runtime」是否與歷史 runtime byte 相同，
  取決於你的 kestrel-gnd 建置環境，本 repo 無法替你保證。
- r120 候選（d2bae93）未實機驗證，不在本頁範圍；日常版 r118，
  fallback r67，日常鎖 BW20、720p60 最順。
