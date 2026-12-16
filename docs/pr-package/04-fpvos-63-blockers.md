# fpvOS #63 四 blocker 原因與拆分納入（2026-12-16）

查核基準：#63 head `91e89d78`（含電壓 DT commit）、base `2685b584`；
gee_h review 2026-12-16 06:12 UTC。先讀 DOT-STATUS（核對至
`fbccbf48`）。本文件是拆分改動的納入清單；平行拆分工作進行中，
未直接推 #63 分支以免競寫，blocker 1/2 的最小 patch 另存
`patches/0003-f401-backend-dtb-restore.patch` 供套用。

## 1. Updater 拒絕自己的 DTB

- 原因：backend 整份 fork 自 ascent-vrx，`images.c` 的
  `dtb_valid()` kind=0 期望 root compatible 仍是
  `caddx,ascent-gnd485`，DTS 宣告 `caddx,ascent-f401`。
  產品字串改名時漏了這一處；host test 只禁 DTS/profile 出現
  gnd485，沒掃 backend 原始碼，所以沒抓到。
- kind=1（restore）期望 `artosyn,proxima-9311` 是對的：stock
  DTB root compatible 就是它（`analysis/stock-cx10.dts:8`）。
- 納入：短期 patch 改期望值並擴 test 掃 backend 全檔禁
  gnd485/Gnd485、斷言期望值等於 DTS root compatible；
  長期照 gee_h 做共用 ascent backend＋per-board header
  （model、root compatible、BOARD_TYPE、profile），此類漏改
  結構上消失。共用化應獨立 PR 且 VRX 行為不變先行。

## 2. 無法回原廠

- 原因：`profile.json` 刻意關閉 restore：`counts [3,0]`、
  `restore_sources []`、`bundle_limits[1]=512`（VRX 為
  `[3,2]`、`kernel.before.bin`/`dtb.before.bin`、6685184）。
  kernel/DTB 非 banked，fpvOS 覆寫後 stock userapp 還在但
  無 updater 路徑還原。本機 `cx10-restore-stock.exe` 是另一條
  PC 工具路徑（host mock 通過、未實機），不算 updater 還原。
- 可行證據：stock kernel.bin 恰 6291456 bytes、OTRA/uImage
  load `0x200a0000`，與 images.c kind=1 驗證值吻合；stock
  dtb.bin 恰 393216 bytes、root compatible proxima，與
  kind=1 期望吻合。restore bundle 驗證邏輯本身已適用 CX10。
- 納入：profile 改 `[3,2]`＋restore_sources＋
  bundle_limits[1]=6685184（6MiB+384KiB），test 斷言之；
  實機驗收須含 stock→fpvOS→restore→stock 全程與中斷恢復，
  未驗前不得宣稱可回原廠。Flasher 端需能擷取/提供
  kernel.before.bin、dtb.before.bin（或由 Caddx image 依
  stock-root hash 選取，stock-root.h 已備）。

## 3. Stock 檢查過不了 / 身分太弱

- 原因：`board()` 要求 model 為共用模板
  `Artosyn, Proxima Development Board`、kernel 4.9.38、
  cmdline 含 exact `stock_mtd_prefix`、`BOARD_TYPE=Gnd`。
  PR 文案稱 stock DTB bootargs 無 mtdparts 且 live cmdline
  未驗證，gee_h 據此判 stock→fpvOS 永遠被拒。
- 更正證據：本機 log（2026-12-12 display/key diag）顯示此
  CX10 的 `/proc/cmdline` 含與 stock_mtd_prefix 逐字相同的
  mtdparts 字串。該次是 fpvOS kernel，但 cmdline 由 U-Boot
  供應（U-Boot 覆寫 DTB chosen/bootargs 已實證），stock
  boot 走同一 U-Boot env 時應同樣帶入。仍缺 stock runtime
  本身的 live read，不能寫成已實機驗證。
- `BOARD_TYPE=Gnd` 確實弱（stock app.version 只有
  APP_VERSION=18.21.17、BOARD_TYPE=Gnd、BUILD_TIME）。
  現行閘門是組合判定（model+kernel+exact map+BOARD_TYPE，
  之後還有 GPT layout 檢查），單看一項弱、組合不弱。
- 納入：更新 nand.c header/README 文案（mtdparts 已在
  U-Boot cmdline 實見、stock live read 待補）；拆分 PR 附
  cmdline 證據；寫入前再加 stock-root hash / GPT 一致性
  作為身分強化；stock 實機唯讀 probe（cmdline、app.version、
  /proc/mtd、GPT）列為 board target 合併前置，不放寬閘門。

## 4. Target 不能 build

- 原因二件：(a) defconfig 指向 Open8030 `profiles/ascent-f401.c`，
  該檔只存在本機草稿（704 defaults 還原、host 驗證、RF 未實機），
  未進 gehee/Open8030，fpvOS pin `82d80182` 內沒有；
  (b) gnd401 按鍵已合併進 kestrel-gnd next `2bc3f356`
  （#43），但 fpvOS `KESTREL_PIN`/runtime.hash 仍 pin
  `8df31678`，runtime 內還沒有按鍵。
- 納入順序：Open8030 profile 先送 PR（標 RF 未實機）→
  fpvOS bump Open8030 pin；kestrel pin bump 至含 #43 的
  commit＋重建 ascent/p1goggle 兩 runtime＋更新
  runtime.hash；兩者落地後 board target 才宣稱可 build，
  並以 `./build.sh ascent-f401 all` 完整輸出為證，不只 config。

## 拆分順序（合併 #45 與 #63 review）

1. kestrel-gnd：DVR fmt3 音頻、BSP board fact、Refresh Sync
   無 EDID（gee_h #45 順序）；中文/編號/時鐘先 issue。
2. fpvOS：共用 ascent backend refactor（VRX 不變）→
   F401 header/profile（含 blocker 1/2 patch）→ 電壓 DT
   （已推 91e89d78）→ stock 閘門證據與文案。
3. Open8030 profile PR → pin bump；kestrel pin bump＋runtime 重建。
4. Board target 最後：0050 GM8827C 移除（I2C bus 未明）、
   backlight default 0、find_gpio_base fail 不 fallback、
   README/HARDWARE 矛盾、dev_info→dev_dbg、binding 補齊、
   fpvos-usb board id host 端對齊。
5. 顏色 garble：照 gee_h 建議 modeset 後 dump VO block
   0x08810000 約 0x2000 bytes＋MIPI TX PLL＋pixel-clock
   register，lou kernel vs 自建 kernel diff。

未驗證：stock live cmdline、restore 全程、Open8030 profile RF、
完整 in-tree build、garble 根因。r77 編號、r79 HUD、LEAD
室外、無 beep 仍待測，與本項無關。
