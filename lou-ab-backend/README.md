# lou A/B backend（相容版）

2026-12-12：lou 的 `fpvos-goggles-l.fwu` 被我們 backend verify 拒絕
（`invalid/incompatible package or I/O failure`，未寫入）。

根因兩項，皆為命名/身份字串，非安全檢查：
1. profile `names[1]` 要求 `ascent-f401.dtb`，lou entry 名為 `goggles-l.dtb`。
2. `images.c` DTB compatible 要求 `caddx,ascent-f401`，lou DTB 為
   `caddx,goggles-l\0artosyn,proxima-9311`。

修正：backend 相容版，lou payload 原封不動（A/B 純粹性）：
- `profile.json`：`names[1]` 改 `goggles-l.dtb`（其餘不變）。
- `images.c`：kind=0 時 compatible 接受 `caddx,ascent-f401` 或
  `caddx,goggles-l`。
- `nand.c`：三處 `ascent-f401.dtb` 檔名改 `goggles-l.dtb`。

其餘檢查（board_id 401、counts [3,0]、limits、header CRC、payload
SHA-256、OTRA/uImage、GPT/bank）全不變、不放寬。

建置：以 `.fpvos-build/output/ascent-f401/build/fpvos-update-1` 為基底
複製後改上述三檔，`generate-profile.py` 重生 profile.c，交叉編譯
nand.o 並 static link（receiver/verify/bootstrap 物件沿用），strip。

- `fpvos-update-lou-ab`：1,123,944 bytes，
  SHA-256 `b33720ce3321acbe27ab11fd550dc827478487f75c067934c74e01a0e6bd4330`
- 主機端同源 x86 版實測：lou .fwu verify 通過
  （`fpvOS package integrity verified`，三 payload 解出且 hash 符）；
  竄改一 byte 的副本仍被拒。
- 本目錄附修改後 `images.c`、`nand.c`、`profile.json` 供重現。

## 2026-12-12 install 失敗根因與修復（第二版 backend）

實機 log `cx10-install-lou-20261212-180940.log`：standalone verify 通過，
install 回 `invalid/incompatible package or I/O failure` +
`NAND operation failed` rc=1。

根因：`nand.c` 的 `verify()` 不是呼叫自己，而是
`execl("/usr/libexec/fpvos-update-verify", ...)`——裝置上 r24 rootfs 的
backend（profile `ascent-f401.dtb` / compatible `caddx,ascent-f401`）。
PC 工具的 standalone verify 跑的是上傳的相容版（`/tmp/fpvos-update-r13
verify`，通過）；install 內部再驗卻 exec 裝置版，拒絕 lou package。
第一版相容修正只改了 profile/images/nand 檔名，漏了這個 exec 路徑。

失敗階段：`install()` 第一步 snapshot + verify 即失敗，`changed[3]`
全 0；good_range、RAM 備份、寫入（bundle→dtb→kernel→control）全未執行。
裝置零寫入，kernel/dtb/userapp1 不可能部分寫入，r24 原狀。

修復：`VERIFY_PROGRAM` 預設改 `"/proc/self/exe"`（argv[0] 仍傳
`fpvos-update-verify`，main.c 以名稱分派）。寫入者與驗證者同一 binary、
同一 profile；安全檢查一項未放寬，lou payload 原封不動。boot() 的
verify 同步受惠。注意：此 backend 的 boot() 仍以 goggles-l 名稱比對，
只適用 lou bundle，勿在 r24 系統上用它跑 boot/clean 判讀。

建置：同源全重編（receiver/verify/nand/main/profile/bootstrap/images，
Buildroot musl aarch64 static，strip），非沿用舊 .o。
- `fpvos-update-lou-ab`：1,123,944 bytes，
  SHA-256 `aad26e4f1d766cca1ccbfa5680ec33e32dab5d6f7bd538633eff21277f4cb595`
  （舊版 `b33720ce…` 作廢，勿再用舊 exe）
- `cx10-install-lou.exe`（標題 lou-ab、YES 閘門不變）：
  SHA-256 `386ada6a96279d75ad61f3b0ae91af6dd15866dcfd55a57851fb002e1948a0d7`

主機端 mock NAND 驗證（x86 同源版，`host-test/`：LD_PRELOAD 攔
MTD ioctl + model，mount ns 假 /sys/class/mtd 與 /dev/mtdN，
合成 GPT stock=userapp0）：
1. 舊路徑（VERIFY_PROGRAM 指向原 profile binary）install lou .fwu：
   精確重現裝置 log 兩行錯誤、rc=1、mock NAND hash 不變（零寫入）。
2. 修復版 install lou .fwu：rc=0；bundle@DATA_START、kernel、dtb
   逐 byte 符 payload，尾端擦除，control FPVOCTL1 seq1 mode0；
   之後 `nand boot` rc=0。
3. 竄改 1 byte 副本：install 與 standalone verify 皆拒（rc=1），
   mock NAND 不變。
