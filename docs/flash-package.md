# CX10 刷入套件：BT.1120 韌體 + flasher + SSH 安裝工具（2026-12-12，r13）

狀態：**根因已證實並修正，r13 待實機安裝驗證。** 裝置現處 fpvOS
recovery（USB 網路 192.168.3.1、SSH root/root 為 fpvOS 公開預設、
kernel 已是 fpvOS recovery kernel、黑畫面正常）。推薦路徑：直接雙擊
`cx10-install.exe`（SSH 一鍵安裝），不必重跑 flasher bootstrap。
**首次寫入仍有風險，見「風險」節；不要用作者 gl2 原版強制刷。**

## 根因（實機 diag log 證實，2026-12-12）

證據：`cx10-diag-20261212-122514.log`（recovery 內唯讀診斷）。

- GPT 本身完全有效：GPT0 @0x100000 header/entries CRC 皆符、
  generation 1、entries 與 cmdline mtdparts 一致、userapp0/usr_data0
  enabled → **active bank 0（stock=userapp0），fpvOS 應寫
  userapp1 @0x26a0000**；GPT1 @0x140000 全 0xff（erased，layout
  邏輯接受）。合成測試已證 `ar9311_stock_bank(records)=0`，損壞
  CRC 仍拒絕。先前「GPT 幾何/內容不符」的歸因錯誤。
- 真正拒絕原因：recovery kernel 只有 mtd0 `spi0.0` 整顆 flash
  （0x8000000、erasesize 0x20000、writesize 2048、oob 128），
  **無任何分割裝置**。f401 defconfig 的 `BR2_LINUX_KERNEL_PATCH`
  只含 `board/common/ar9311/linux-patches`，漏了
  `board/ascent-vrx/linux-patches/0009-mtd-ar9311-bank-aware-partitions.patch`
  （`fpvos,ar9311-partitions` parser；F401 DTS 早已宣告該
  compatible 與 8 個分割），`external.mk` 的 layout header hook 也
  只對 `BR2_FPVOS_BOARD_ASCENT_VRX`。backend `open_part` 找不到
  `boot-protected` 而拒絕，錯誤訊息誤導為 GPT 問題。
- 注意：bootstrap 階段已把 NAND kernel 換成 fpvOS recovery kernel，
  「拒絕」不代表什麼都沒寫；stock userapp0 未被寫入。

## r13 修正

1. **Kernel partition parser**：`board-401/ascentf401_defconfig` 的
   `BR2_LINUX_KERNEL_PATCH` 加上 `board/ascent-vrx/linux-patches`
   （該目錄只有 0009 一支；引用而非複製到 board/ascent-f401，
   避免分叉）。`external.mk` 加 F401 hook，安裝 ascent-f401 版
   `layout.h` + `fpvos-bytes.h` + `ar9311-gpt.h` 到 kernel
   `drivers/mtd/parsers/`（與 VRX 同法）。Patch 草稿：
   `patches/kernel-partitions-f401.patch`（`git apply --check`
   對上游通過）。
2. **Backend whole-flash fallback**（舊 recovery 相容；新 kernel
   有分割裝置時走正常路徑）：無分割裝置且全系統只有唯一 MTD
   裝置、名稱為 `spi0.0`/`spi32766.1`、offset 屬性為 0（若存在）
   時，接受整顆 flash，part 以 base offset 定址；幾何仍嚴格檢查
   （0x8000000/0x20000/2048/128、寫入需 MTD_WRITEABLE），所有
   IO/erase/bad-block 加 base，`write_image` 另檢查 size 對齊與
   base+size 不超出 flash。stock runtime 路徑不走 fallback；
   vendor stock-root 以 base 定址。**GPT/bank 檢查不放寬。**
   r13 另加固：fallback 要求 MTD 總數為 1（不混合分割與整顆
   定址）、`layout()` GPT 讀取明示 base。
3. **SSH 一鍵安裝工具** `cx10-install.exe`（見下）。

## 韌體（r13）

- 檔案：`build-output/fpvos-ascent-f401-bt1120-2026.11.beta1+g61f4aaa9-dirty.fwu`
- 大小 19,657,861 bytes，SHA-256
  `5fb37d28e73e9975c61e93c34817d2eb5fc5031f3b10e932f6042454b491d302`
- header `FPVOSUP1`、board_id 401、kind 0；kernel.img 5,449,984
  （≤6 MiB）、ascent-f401.dtb 11,966（≤384 KiB）、
  rootfs.cpio.uboot 14,195,399（≤16 MiB），payload hash 與 header
  相符、header CRC 相符、payload 與 images/ 產物逐 byte 相同。
- Kernel 含 partition parser：Image strings 有
  `AR9311: preserving stock userapp%u read-only; fpvOS in userapp%u`
  與 `fpvos,ar9311-partitions`；System.map 有 `ar9311_gpt_valid`；
  parsers 目錄三個 header 已安裝。開機後預期出現 8 個分割裝置，
  vendor-rootfs 指向 userapp0（唯讀）、fpvos 指向 userapp1。
- backend：`build-output/fpvos-update-ascent-f401`（flasher assets、
  rootfs、recovery root 內同一支，hash 相同），1,123,944 bytes，
  SHA-256
  `a8b205209b3781dd5de737441501cdd161c23307c8e8ea095159ed5a1ab53b94`；
  含 whole-flash fallback 特徵字串 `spi0.0`。manifest SHA-256
  `616ecd2ce217b33fa6ea611aa2f6f3b1266a0d6db45b59ba5436a182582a4eeb`。
- 顯示/按鍵/radio 同 r12（BT.1120、PDWN GPIO20、GM8827C i2c4/0x39
  ID-gated、kestrel gnd401、Open8030），實機未驗證項目不變。
- 測試：board-401 69 項、GPT 診斷合成 19 項、flasher node
  162 項（159 pass/3 skipped）、完整 Buildroot 重編 exit 0
  （linux-dirclean + fpvos-update/recovery rebuild + 全量 make，
  dev runtime override 同前）。

## 兩條安裝路徑比較

| | SSH 一鍵安裝（推薦） | Web flasher |
|---|---|---|
| 工具 | `cx10-install.exe`（25,325,568 bytes，SHA-256 `3eac82b5c3ebe3a432de98416b269d041e00080373c7ced00100244818775a71`） | `cx10-flasher.exe`（40,563,712 bytes，SHA-256 `880030ed86ee9bf2539b945a67c2d3ef2551c2d65aa7895db64cb44918e72505`） |
| 前提 | 裝置已在 fpvOS recovery（現況） | 裝置在 stock clean mode，需重走 bootstrap |
| 流程 | SSH 上傳新 backend+.fwu → preflight → verify → 輸入 YES → install | Web Serial 辨識 → bootstrap RAM updater → clean → install |
| 優點 | 不重跑 bootstrap；preflight/verify 結果先看再決定；log 完整存檔 | stock 起點的完整流程 |
| 風險 | 直接呼叫 backend `nand install`（不經 update-helper clean 閘門；工具自行做 model/掛載檢查，backend 自身 GPT/幾何/壞塊/UBI 檢查不變） | bootstrap 會再換 kernel；步驟多、選埠易錯 |

兩條路徑寫入的都是同一份 .fwu、同一個 backend、同一套檢查；
差別只在進入 install 的方式。裝置已在 recovery，SSH 路徑最短。

## SSH 一鍵安裝（推薦，使用者下一步）

前置：穩定外接供電、原廠復原映像 `Ascent_L_Gnd_18_21_17.img`
在手（SHA-256 `1407d442…`）、USB 連接、拔除其他 Ascent 裝置。
未簽章 exe，SmartScreen 警告選「其他資訊 → 仍要執行」。

1. 保持裝置開機（黑畫面正常），雙擊 `cx10-install.exe`。
2. 工具等 192.168.3.1:22 → SSH 登入 → 身份/掛載檢查 → 上傳
   backend 到 `/tmp` 並核對 SHA-256 → **preflight（唯讀）**，
   預期輸出含 `stock=userapp0 fpvOS=userapp1`。若 preflight
   失敗或 bank 不是這個組合，工具會停下（未寫入），把 log
   （exe 旁 `cx10-install-*.log`）回報，不要重跑。
3. 上傳 .fwu、核對 SHA-256、verify 通過後，工具顯示寫入計畫
   （fpvOS→userapp1 @0x26a0000、dtb @0x1140000、kernel
   @0xb40000；stock userapp0/GPT/boot 不寫）與風險。
   確認供電穩定後輸入大寫 `YES` 才寫入；其他輸入取消。
   （想先只檢查不寫入：命令列加 `-preflight-only`。）
4. install 串流輸出，**寫入中勿斷電、勿拔線、勿關視窗**。
   任一步失敗工具即停、不重試；失敗時保持供電、保留 log 回報。
5. 成功後工具詢問是否下 reboot（輸入 `y`）。重開機後預期進
   fpvOS；若無畫面，先以 UART 擷取 boot log（cx10-probe.exe
   開機 log 模式）或 SSH 192.168.3.1 診斷（cx10-diag.exe），
   再回報，不要反覆刷入。

工具原始碼：`upstream-integration/cx10-install-pc-src/`
（build.sh 同步內嵌檔與 hash pin、go vet/test 後交叉編譯；
單元測試涵蓋指令順序、YES 閘門、mock SSH 失敗即停）。

## Flasher（備援路徑）

- `cx10-flasher.exe` 已更新內嵌 r13 .fwu/catalog 與新 backend
  assets；用法同 r12（雙擊 → Chrome/Edge → Connect 選
  `1d6e:0101`）。僅在裝置回到 stock clean mode 時使用；
  裝置在 recovery 時不要用它重跑 bootstrap。

## 風險與未驗證清單

- **首次實機 NAND 寫入**：install 的 erase/write/比對/還原邏輯
  未實機驗證；寫入中斷電可能損壞 kernel/dtb/fpvOS 區。
  stock userapp0 與 GPT 不在寫入範圍，但回原廠路徑未驗證
  （kind-1 已拒絕），變磚風險不能排除。
- 新 kernel 分割裝置實機未驗證（parser 邏輯與 VRX 相同、DTS
  分割表與 parser 期望一致，但 CX10 實機開機未跑過）；若 parser
  判定 GPT 不安全，kernel 會把整顆 NAND 設唯讀並印
  `AR9311: unsafe GPT/layout`，backend 也會拒絕——安全但裝不了，
  屆時回報 boot log。
- 顯示點亮/方向/60 Hz、D1（0x39 是否 GM8827C；diag dmesg 顯示
  i2c4 0x39 ID 回 0x0000 ≠ 0x4401，未送初始化表）、D2（PDWN
  GPIO20 vs 68）、DPI/DVP/PLL 編碼、按鍵實測、radio link：
  未驗證，刷後可能無畫面。
- 作者單位身份/刷後狀態未獨立驗證；其回原廠路徑已知損壞，
  不要用作者原版強制刷。

## 失敗處置

- preflight/verify 失敗：未寫入，安全；保留 log 回報。
- install 失敗：保持供電、不要重跑、不要斷電；backend 會嘗試
  以 RAM 備份還原受影響區域，保留 log 回報。
- 刷後無畫面/異常：勿中途拔線；UART boot log + cx10-diag.exe
  SSH 診斷記錄後回報，再評估原廠 SD 更新復原（未驗證路徑）。

## r14（2026-12-12）：黑畫面根因修正，SSH 安裝路徑不變

r13 已安裝開機但黑畫面無背光。根因：inittab 從未呼叫
S45ascent-f401-panel、DTS gpio-hog 擋 sysfs export、kernel 缺
pwm-backlight driver（無 /sys/class/backlight）、i2c-tools 未
打包。r14 全修（詳見 `../UPDATE-2026-12-12-r14.md`）：移除
sequenced hog、S45 呼叫與全程 `/tmp/cx10-panel.log`、backlight
driver+預設亮度 10+PWM fallback、i2c-tools、PDWN 68 實驗路徑、
gm8827c rebind。

- .fwu 19,977,986 bytes，SHA-256
  `8dbf5d44bc88e23c752f468a29c0878be2f17f06e5ab06c1d5a3a67d9203a9eb`
  （board_id 401、payload/header CRC 相符、大小限制內）。
- `cx10-install.exe` 25,646,080 bytes，SHA-256
  `348d3a93ccfa3d6b6ee85df3fac213f81d504d4792e364208612924be408c190`
  （內嵌 r14 .fwu；preflight stock=userapp0 fpvOS=userapp1、
  YES 閘門不變）。backend 未改（同 r13 hash）。
- `cx10-display-diag.exe` 4,238,848 bytes，SHA-256
  `2e58af8b53e03d006f53224a5b9313ac21dc2314ca901956a961e0c92ad5ffdd`
  （加讀 panel log）。
- `cx10-flasher.exe` 未更新（內嵌 r13），r14 不要用。
- 使用者步驟同上「SSH 一鍵安裝」：雙擊 install exe → preflight
  確認 → 輸入 YES → reboot 看畫面/背光；仍黑跑 display-diag
  傳 log，不要重跑 install。

### r14.1 修正（2026-12-12 13:57 實機回報）

- 舊版 install exe 在 r13 正常運行狀態被掛載檢查誤擋
  （`/dev/ubi0_0 on /persist (ubifs)`），未寫入。寫入範圍
  （userapp1/kernel/dtb）不含 fpv_data，但 backend
  `writable_ubi_detached` 要求 fpv_data UBI 分離才肯
  preflight/install，放寬檢查無效。
- 修法：工具偵測到預期掛載（/persist、/opt/kestrel、/mnt/sd）
  時先 quiesce——鏡像 update-helper clean 順序停
  S60kestrel-gnd、卸 /opt/kestrel、停 S46kestrel-state
  （sync+umount /persist+分離 UBI）、sync、停 S45ar9311-sd；
  /persist 已卸但 fpv_data UBI 仍附著時補 ubidetach。
  未知持久掛載仍直接拒絕；quiesce 後嚴格掛載檢查不變；
  YES 閘門與 backend 未改。取消安裝後重開機恢復運行。
- 新 `cx10-install.exe` 25,649,664 bytes，SHA-256
  `5d68a8b63180db247416d6dfe029525e3e814a66d706207de56ce505980dc73f`
  （內嵌 r14 .fwu 與 backend hash 不變）；Go test 新增
  quiesce 成功/失敗/卸不掉/未知掛載案例，全 PASS。

### r14.2 修正（2026-12-12 14:20 實機回報）

- r14.1 exe 在 r13 正常運行狀態被根檔案系統檢查誤擋（root 為
  overlay、/rom squashfs），未寫入。原地寫入運行中 root bank
  不安全，backend `writable_ubi_detached` 也會拒絕，不放寬檢查。
- 改走 fpvOS 既有更新路徑：偵測 running 環境（overlay/squashfs
  root + `/etc/fpvos-nand-boot` 標記）→ 輸入 YES →
  `update-helper clean`（停服務、sync、寫 clean 控制旗標，exit 10）
  → reboot 進 recovery RAM 環境 → 工具自動重連 SSH 走原安裝流程，
  寫入前再輸入一次 YES。最多兩輪，第二輪仍非 RAM 即停。
  取消/失敗重開機恢復正常運行。
- 新 `cx10-install.exe` 25,654,784 bytes，SHA-256
  `2bffac6d8339c9a60ac8763e011f2220c17f69f28a28c202a65a9a66921e8877`
  （內嵌 r14 .fwu 與 backend hash 不變）；Go test 全 PASS。

## r14.4（2026-12-12）：SSH 截斷全面韌性

實機 log 145139（quiesce exit 0 但 QUIESCE_OK 截斷誤判失敗）與 145220（model 空白誤判不符），皆未寫入。cx10-install 全面改 sentinel+exit code 完整性驗證＋唯讀重讀（5 次/600ms）；quiesce 逐步狀態驗證（掛載消失、UBI 分離），失敗 log 印指令/rc/原始輸出；install/clean 結果寫裝置端結果檔查證、寫入不重跑。內嵌 r14 .fwu（8dbf5d44…a9eb）/backend（a8b20520…3b94）不變。cx10-install.exe 25,676,288 bytes，SHA-256 31dc0b993e1af59682e8aabfe188a685ffaaff963f0a51968d763373f4de5c6c。截斷模擬測試全 PASS。

## r15（2026-12-12）：花屏——GPIO_SYSFS 啟用

r14 實機畫面亮但顏色全錯（照片：logo 清晰、幾何正確、黃/紫
色階化）。boot log 證實 S45 的 GPIO export 全 FAIL
（`/sys/class/gpio/export` 不存在，`CONFIG_GPIO_SYSFS` 未啟），
PDWN 從未拉高、GM8827C init 表未送。r15 加
`CONFIG_GPIO_SYSFS=y`、S45 把 gm8827c dmesg 寫入 panel log；
不盲改 CSC/LVDS。.fwu 19,983,979 bytes SHA-256
`f9a3c89d…5c`；cx10-install.exe 25,682,432 bytes SHA-256
`db6a6750…87`。詳見 `UPDATE-2026-12-12-r15.md`。

## r16（2026-12-12）：bias 時序修正

r15 背光亮無畫面：S45 先拉低 rails 再設 bias，bias IC 無電 ERR。
原廠 run.sh 先設 bias 後拉低 rails。r16 S45 改原廠順序、i2c -f、
rails 上電後重試、log 印 GPIO68 狀態（不驅動，PDWN 仍 GPIO20）。
.fwu SHA-256 `311f9efe…e1ff6`；cx10-install.exe SHA-256
`2f444171…d192`。詳見 UPDATE-2026-12-12-r16.md。

## r19（2026-12-12）
PDWN GPIO20 直接釋放 + radio vqmmc GPIO35；.fwu
b277774b…7c67c，cx10-install.exe 2c5bf35d…666d9，
YES 閘門不變。詳 UPDATE-2026-12-12-r19.md。

## r20（2026-12-12）

cx10-install.exe 內嵌 r20 .fwu（SHA-256 b4af09c6…7bb1）：
移除 bridge@39 節點（顯示單一變因），radio GPIO35 vqmmc
不變（r19 已通）。YES 閘門不變。詳 UPDATE-2026-12-12-r20.md。

## r21（2026-12-12）

cx10-install.exe 內嵌 r21 .fwu（SHA-256 accafd26…27b4，
exe edfebfc7…421b）：S45 改 fork 形狀（PDWN 先拉低、bias
在 VS_EN 後、無初始 0.2 s），顯示單一變因；radio GPIO35
vqmmc 不變（r19 已通）。YES 閘門不變。詳
UPDATE-2026-12-12-r21.md。

## r22（2026-12-12）

GPIO41 always-on regulator A/B（單一顯示變因）。install exe
SHA-256 `dc07b013…46c5`，內嵌 .fwu `32f9f396…ccfb`。
步驟與判讀見 UPDATE-2026-12-12-r22.md；YES 閘門不變。

## r23（2026-12-12）

官方 runtime 對照版（單一顯示變因，暫失 gnd401 按鍵）。
install exe SHA-256 `65274dd9…95a`，內嵌 .fwu
`d561d204…5da`。步驟與判讀見 UPDATE-2026-12-12-r23.md；
YES 閘門不變。

## r24 套件

- .fwu SHA-256 `27ed2b2c…140f`（dev runtime，按鍵恢復）；
  cx10-install.exe `1500f12e…f64`（標題顯示 r24）；
  cx10-strap.exe `47997255…316`（strap 翻轉工具）。
  詳 UPDATE-2026-12-12-r24.md。
