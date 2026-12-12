# UPDATE lou-base r3（2026-12-12）：DTB i2c aliases 修按鍵

## 根因（r2 實機 log）

- r2 install log（`user/files/cx10-install-lou-base-r2-20261212-215452.log`）：
  boot log 出現 `goggles-l-panel: WARN /dev/i2c-4 not present; check
  i2c4@1208000 in DTB`，按鍵仍無反應。
- 我們 DTB（lou-base r1/r2 共用）aliases 只有
  `serial0 = "/soc/serial@1500000"`。啟用的 i2c adapter 有三條
  （`i2c@1202000` 前板按鍵、`i2c@1206000`、`i2c@1208000` LCD bias；
  `i2c@1200000` disabled），無 alias 時 kernel 動態編號 0/1/2，
  `/dev/i2c-1` 實際是 1206000，不是按鍵 bus 1202000。
  dev runtime gnd401 讀 `/dev/i2c-1` slave 0x54 → 讀錯 bus，按鍵死；
  lou panel script 找 `/dev/i2c-4`（LCD bias）→ 不存在，WARN。
- lou DTB aliases 有 `i2c1 = "/soc/i2c@1202000"`、
  `i2c4 = "/soc/i2c@1208000"` 固定編號，所以 lou 全版沒這問題；
  我們 DTB 漏了這兩個 alias。

## r3 變更（單一變因）

- DTB：r1 DTB 以 fdtput 加 `i2c1="/soc/i2c@1202000"`、
  `i2c4="/soc/i2c@1208000"`（同 lou），其餘不動。反編譯 DTS diff
  驗證只有這兩行 alias（腳本內 assert）。產出
  `analysis/lou-base/lou-base-r3.dtb`（12,869 bytes，
  SHA-256 `5277ef5b…2aabe`；r1 為 12,795、`cfcd2621…8347`）與
  參考用 `lou-base-r3.dts`。
- kernel、rootfs：直接取 r2 `.fwu` payload，byte-identical
  （kernel `769bbcd0…4325`、rootfs `0051e2c6…4ec`，含 dev runtime
  gnd401 前板按鍵）。打包腳本 `analysis/lou-base/make-lou-base-r3.py`
  可重現，header/entry/hash/limits/CRC 驗證通過。
- 預期：`/dev/i2c-1` = 1202000（按鍵 0x54 通）、`/dev/i2c-4` =
  1208000（panel script 不再 WARN，LCD bias 走對 bus）。

## 交付

- `upstream-integration/cx10-install-lou-base.exe`：27,137,024 bytes，
  SHA-256 `7db06d6c…52ee`（標題 lou-base r3、內嵌 r3 韌體、
  go vet/test PASS）。註：去 YES/y 流程由另一子任務並行修改中，
  其重建後 exe hash 會再變；本版僅換內嵌韌體與版本標示。
- `analysis/lou-base/fpvos-cx10-lou-base-r3.fwu`：21,317,323 bytes，
  SHA-256 `6d508fb7…4ca89a`，board_id 401
  （kernel 5,696,256、dtb 12,869、rootfs 15,607,686 ≤16MiB）

## 附帶發現：自製 build 同樣缺 alias

我們自製 build 的 DTB 來源 `board-401/dts/ascent-f401.dts` aliases
也只有 serial0（r24 DTB 反編譯確認相同）。也就是自製 build 的
gnd401 `/dev/i2c-1` 同樣讀錯 bus（1206000），按鍵在自製 build
也會死、panel i2c-4 亦不存在——與顏色花屏是兩回事，但回頭修
自製 build 時必須一併加 i2c1/i2c4 aliases。已記錄至
`upstream-integration/display-bringup.md`。

## 驗證清單

保持開機、USB 連接、穩定供電，雙擊 exe（標題 lou-base r3）→
preflight `stock=userapp0 fpvOS=userapp1` → 依工具流程確認 →
reboot（boot log 自動錄製），等背光亮後 10–20 秒確認：

1. 顏色正常、方向正確（不顛倒）
2. boot log 無 `WARN /dev/i2c-4 not present`
3. 按鍵逐一：上/下/左/右/OK/ESC/REC/MATCH（選單移動、確認、返回）
4. radio arlink0 ready、圖傳連線有影像

異常（無畫面/花屏/按鍵仍死）：刷 `cx10-install-lou.exe` 回 lou 全版，
boot log 傳回判讀。
