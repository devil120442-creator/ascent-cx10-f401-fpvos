# 色彩組件二分（2026-12-12）

lou 版 .fwu 刷入使用者 CX10 顯示完全正常且圖傳可連；我們 r24 花屏。
先前 diff 無色彩關鍵差異，實機 A/B 證明差異在 binary 細節。
一次換一個組件定位：

| 組 | 組合 | .fwu SHA-256 | 工具 | backend |
|---|---|---|---|---|
| 1 | lou kernel + 我們 dtb/rootfs | e385cc82…cf9b0 | cx10-bisect1.exe 2cfdb1b0…11dc1 | 我們 a8b20520… |
| 2 | 我們 kernel + lou dtb + 我們 rootfs | 6b7ee5b2…eed7ddf | cx10-bisect2.exe 57a80573…c6be | lou 相容 aad26e4f…（entry 名 goggles-l.dtb） |
| 3 | 我們 kernel/dtb + lou rootfs | 259c3818…daff | cx10-bisect3.exe 6fee8b8a…611c | 我們 a8b20520… |

組件 hash：
- lou kernel 5,696,256 769bbcd0…；我們 kernel 5,459,968 6bce0113…
- lou dtb 12,192 6ce32aab…；我們 dtb 11,629 e23f9a76…
- lou rootfs 15,602,262 d78a30b8…；我們 rootfs 14,515,482 ef9d342b…

判讀：某組顏色正常 → 差異在該組件，深挖該組件。
三組皆花 → 交互作用（兩組件以上組合才正常），下一步兩兩組合。
三組皆正常 → 任一 lou 組件皆可修（多處差異），逐組回退定位最小集。

注意：
- 工具接受兩種 model（我們 DTB / lou DTB），GPT/bank/board_id 檢查不變。
- kernel module vermagic 相同（6.18.36-fpvos-ar9311 SMP mod_unload
  modversions），但 modversions 符號 CRC 可能不符，部分模組可能載入
  失敗；僅判讀色彩。刷回 r24（cx10-install.exe）或 lou 版
  （cx10-install-lou.exe）恢復。
- 第 2 組刷後 model 為 Goggles L；後續工具已接受。
- 原始碼 upstream-integration/cx10-bisect-pc-src/，build.sh <1|2|3>。

## 2026-12-12 bisect1 preflight 失敗修復
根因：backend board() 只接受 model "Caddx Ascent Goggles F401 V2.0 (CX10)"，lou 系統 DTB model 為 "Caddx Goggles L (AR9311)"，preflight 回 "Gnd401 root-only" rc=2，零寫入。quiesce 在 lou 系統正常（/persist 卸載、fpv_data UBI 分離皆成功）。
修復：兩版 backend board() 同時接受 lou model；我們 backend VERIFY_PROGRAM 改 /proc/self/exe（self-verify，避免 install exec lou 系統 verifier 拒包）；bisect 工具 SSH handshake EOF 重試 5 次。
新 backend：ours 96e7fc78…95c1b、lou-ab ad0aa37c…c07c；bisect1 exe 8dee4bd7…91f4、bisect2 3a3ae6f9…ac230、bisect3 9c3cc953…a65e67。go vet/test PASS。

## 2026-12-12 bisect1 進 recovery：identity shim 修正（b 版）

實機：舊 bisect1 install 成功，但開機黑畫面進 USB recovery。boot log
`cx10-bootlog-20261212-191428.log`：lou kernel 後立刻印
`Goggles L root-only NAND backend` 與
`Clean request or invalid NAND root; entering USB recovery`，SSH
192.168.3.1 可用。install log 確認寫入成功，stock bank 未動。

根因：kernel 內含 recovery initramfs 與 NAND backend。lou backend
`board()` 只接受 DTB model `Caddx Goggles L (AR9311)`，舊 bisect1 用
我們 DTB model `Caddx Ascent Goggles F401 V2.0 (CX10)`，`ar9311-nandctl
boot` 在讀 root bundle 前就 rc=2，recovery init 因此進 USB recovery。
只改 model 也不夠：lou backend `boot()` 還要求 package entry 名
`goggles-l.dtb`、DTB root compatible 含 `caddx,goggles-l`，並逐 byte
比對 NAND kernel/dtb 與 bundle；lou 顯示 driver/profile 名稱分別是
`caddx,goggles-l-bt1120` / `goggles-l-bt1120`。舊 bisect2 有對稱問題。

修正（`make-bisect.py` 可重現）：DTB 硬體節點不動，只改四個 identity
欄位——model、root compatible（rootfs identity 第一、另一 identity
第二）、display-profile、panel compatible（kernel identity 第一、另一
identity 第二）——package entry 名與 backend profile 對齊 kernel。
安全檢查不放寬：board_id 401、counts、limits、header CRC、payload
SHA-256、GPT/bank、壞塊與寫後比對全不變。

| 組 | 組合 | .fwu | backend |
|---|---|---|---|
| 1b | lou kernel + 我們 dtb（lou identity shim）+ 我們 rootfs | `bisect1b-lou-kernel.fwu` 20,223,903 bytes，SHA-256 `68beae26994ce59b809441256e781a6b8b3e851f0f6588c2ec73598824d12649` | lou-ab `ad0aa37c…c07c`（entry `goggles-l.dtb`） |
| 2b | 我們 kernel + lou dtb（我們 identity shim）+ 我們 rootfs | `bisect2b-lou-dtb.fwu` 19,988,206 bytes，SHA-256 `c3ffd23b9452af3fdab6dfc954c137deb53eb9116383d3c3ff0c54d50fc4da66` | 我們 `96e7fc78…95c1b`（entry `ascent-f401.dtb`） |
| 3 | 我們 kernel/dtb + lou rootfs | 不變 `259c3818…daff` | 我們 `96e7fc78…95c1b` |

shim DTB：1b 11,653 bytes `73b08726…c314`；2b 12,244 bytes
`36528c3d…e290c8`。反編譯 diff 對原 DTB 只有上述四欄。主機端同源
x86 backend verify：1b/2b 皆通過，竄改 1 byte 副本仍拒。

舊 bisect1/bisect2 package 與工具作廢，勿再刷。判讀不變：1b 正常=
差異在 kernel；1b 花、2b 正常=差異在 dtb；前兩組花、3 正常=差異在
rootfs。注意 1b 的 model 顯示 Goggles L；我們 rootfs 的 on-device
update-helper 仍只認我們 model，不要用它跑 clean，後續刷機用 PC
bisect 工具的 quiesce + 上傳 backend 路徑。

b 版工具（同檔名覆寫，標題顯示 bisect1b/bisect2b，go vet/test PASS）：
- `cx10-bisect1.exe` 25,923,072 bytes，SHA-256
  `b1825b04ea2edd7baa0ddac07d4592befa748371b47363c63bf9d788dfe77c93`
- `cx10-bisect2.exe` 25,687,040 bytes，SHA-256
  `f76d48985ed362300fecfe1a43981d438ac62b2d20dbb13189208efe1ceec251`
- `cx10-bisect3.exe` 不變，SHA-256
  `9c3cc953ee0599882f6ca1de9c7ff33a2cab0d0b38b39ab2e43c61abba65e67a`

## 2026-12-12 r28 後重新設計：bisect4 決定性實驗

r25 kernel VO 值、r26 GE2D、r27 modeset 時機、r28 lou runtime 逐一
採納仍花屏。單組件換入（2b lou dtb）花、單項採納皆花，改做反向
決定性實驗：lou 全版只換一個組件成我們的。

| 組 | 組合 | .fwu | backend |
|---|---|---|---|
| 4 | lou kernel + 我們 dtb（lou identity shim，同 1b DTB）+ lou rootfs | `bisect4-lou-kernel-rootfs.fwu` 21,310,683 bytes，SHA-256 `4ecd35f9f183a656dd168390c20bfad74f3226b0912bc514948e835e53dcc2d5` | lou-ab `ad0aa37c…c07c` |

kernel/rootfs 為 lou 同源配對，模組不會重演 bisect1b 的
invalid module format；與 lou 正常版唯一變因是我們 DTB 硬體內容
（shim 只改四個 identity 欄位，DTB 與 r24/r28 相同 `e23f9a76…`）。

判讀樹：
- 顏色正常 → 我們 DTB 無辜，差異在 kernel 或 rootfs（或其交互）；
  下一步 lou kernel + 我們 rootfs 模組相容性處理，或依 kernel/rootfs
  diff 清單逐項採納。
- 仍花屏 → 我們 DTB 硬體內容即根因（2b 花是因 kernel/rootfs 另有
  交互或 lou dtb 需 lou kernel 才生效）；下一步 DTB 逐節點回退 lou 值。
- 黑畫面/無畫面 → 錄 boot log，刷回 lou 版（cx10-install-lou.exe）。

工具：`cx10-bisect4.exe` 27,009,536 bytes，SHA-256
`c6cb38d752685b64fbadd057d35ae3a50e8b91f2768386623ad15c43b0179ab9`
（標題 bisect4、YES 閘門、雙 model 接受、go vet/test PASS；
build.sh 4 可重現）。未實機驗證。
