# kestrel-native runtime for CX10 (B2)

寫於 2026-12-11。**筆記、主機端、未驗證**：本文件只記錄 CX10
用哪一個 kestrel-native runtime、以及為什麼，不改上游樹。
上游參考：fpvOS commit `61f4aaa`（`~/workspace/fpvOS-upstream`，唯讀）。

## 結論：不用新增 runtime.hash 行，但 `ascent` runtime 要重建

- `br-external/package/kestrel-native/kestrel-native.mk`：
  `KESTREL_NATIVE_BOARD = $(if $(BR2_FPVOS_BOARD_P1_GOGGLE)$(BR2_FPVOS_BOARD_P1_GND),p1goggle,ascent)`。
  CX10 的 board symbol 是 `BR2_FPVOS_BOARD_ASCENT_F401`，不是 P1，
  所以自動對應到 `ascent`。`build.sh` 的 patch 呼叫
  `need_native_runtime ascent` 是正確的，不用改。
- `runtime.hash` 目前只有 `ascent` 與 `p1goggle` 兩行，兩行的
  kestrel-gnd pin 與 ar_libre pin 相同（`ac54934b…`／`aa94f453…`）。
  CX10 **不需要**第三行。
- `ascent` runtime 是 Ascent VRX 與 Skyzone SteadyDigital 共用的；
  `.mk` 註解明言 runtime 是「static target executables and host-baked
  assets, no machine settings」——板級設定（`radio.json` 等）來自
  board 目錄，不在 runtime 裡；面板程式碼在執行時按 DT compatible
  分派（`board_is()`），所以同一個 binary 可以服務多塊板子。

## 但 `ascent` runtime 必須重建一次

- 前面板 reader 在 kestrel-gnd 裡面（`bsp/ascent_panel.hpp` /
  `platform/ascent_panel.cpp`），而 runtime squashfs 就是把
  kestrel-gnd（在 `KESTREL_PIN` 的版本）烘進去。
- 目前的 pin `ac54934b` **沒有** CX10 的 `gnd401` block
  （見 `kestrel-gnd401-panel.patch`）。
- 所以在 `gnd401` block 進入上游 kestrel-gnd 之後，必須：
  1. 上游移動 `KESTREL_PIN` 到含 `gnd401` 的 kestrel-gnd commit；
  2. 在有 Docker 的機器上跑 `scripts/native-runtime.sh ascent`；
  3. 把輸出的 sha256 與兩個 pin 寫回 `runtime.hash` 的 `ascent` 行
     （hash 檔自己的註解就是這麼要求的：移動 pin 後 rebuild both
     並更新 sums）。
- 在那之前，CX10 開發可用 `KESTREL_NATIVE_IMAGE` 指向自己烘的
  runtime squashfs，`KESTREL_NATIVE_SHA256` 留空即不做 pin 檢查
  （`.mk` 註解：`KESTREL_NATIVE_SHA256 set ... replaces the pin,
  empty for none`）。這是開發期 override，不是正式做法。

## 待確認

- `gnd401` block 何時進入上游 kestrel-gnd（需上游維護者合併
  `kestrel-gnd401-panel.patch` 或等效修改）。
- 重建後的 `ascent` runtime sha256（只能在重建後才知道，
  現在寫不出來）。
- Beeper／面板以外的 runtime 內 board-specific 行為：目前沒有
  發現（VRX 與 SteadyDigital 共用同一個 `ascent` runtime 已是
  前例），但 CX10 首次上機時要確認 Kestrel 沒有其他寫死的
  board 假設（例如顯示尺寸、radio 設定來源）。
