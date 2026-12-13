# lou-base r25（2026-12-13）

基底 r23 + r24 錄影修復。回復保留 `cx10-install-lou-base-r23.exe`。
使用者回報：r24 圖傳無法連線。

## 原因
r24 建置時 VM 重啟遺失 apt 交叉編譯器（aarch64-linux-gnu-gcc/g++），
改用 zig/clang musl 靜態重編 zh runtime，並在 buildroot host/bin 留下
zig shim（toolchain-wrapper、aarch64-buildroot-linux-musl-g++）。
zig 版 runtime 6,557,696 bytes（正常 8,331,264），圖傳/handshake 路徑
在該 build 下無法連線。kernel/DTB/radio 設定未改，問題在 runtime binary。

## 解法
- apt 重裝 gcc/g++/binutils-aarch64-linux-gnu（13.3.0）。
- 用正規 cross-build-zh.sh（aarch64-linux-gnu-gcc）重編 runtime：
  8,331,264 bytes，SHA-256 `ab4d5927…2631`，回到正常體積。
- 刪除 buildroot host/bin 內的 zig shim，避免之後誤用。
- r24 錄影修復（編號 max+1、阻擋原因分開、no-sd 禁錄）保留。

## 交付
- `analysis/lou-base/fpvos-cx10-lou-base-r25.fwu` 21,507,798 SHA-256 `3010bb55…6b34`
- `upstream-integration/cx10-install-lou-base-r25.exe` SHA-256 `bdf432da…1b60`
- `upstream-integration/cx10-install-lou-base-r25-en.exe` (English version) SHA-256 `79273fb5…802c`
- go vet 中/英 + go test PASS

## 驗證
刷後等背光 10–20 秒 → 圖傳連線（864p120）→ FPV/SCREEN 各錄 30 秒。
異常刷回 r23。
