# CX10 原廠更新機制分析（stock update route）

寫於 2026-12-11。使用者決定先走原廠更新機制，本文件靜態分析
CX10 原廠 18.21.17 的更新入口、驗證鏈與寫入行為，評估 fpvOS
能否經此路安裝。材料全部是已解出的本機檔案（原廠映像解包、
腳本、binary 字串、開機 log、使用者專案筆記），未碰實機。

**範圍聲明**：本文件只做機制分析與可行性判斷。不開發任何
繞過、解鎖或簽章失效技術；原廠 binary 內的廠商服務/除錯
符號不在分析範圍內。

## 結論先講

**原廠更新機制強制 RSA-2048 簽章驗證，私鑰在 Artosyn 手上。
非原廠映像（包括我們自製的 fpvOS 映像）無法通過這條路的
接受檢查。** 這條路對 fpvOS 的價值是：(1) 原廠韌體還原/
救援通道，(2) 裝置資訊與更新狀態的唯讀查詢面，
(3) 未來若上游或原廠提供正式簽章/安裝路徑時的對接面。
它本身不能把 fpvOS 裝進去。

## 1. 更新入口

### 架構：常駐 daemon + clean system 兩段式

- **正常開機就常駐更新 daemon**：`run.sh` 第 304 行
  `/tmp/ar_fpv_upgrade -c 1 -b $HW_VER -r $RF_BOARD &`
  （`analysis/stock-usrdata/run.sh:302-304`，先把
  `upgrade_picture/` 與 `ar_fpv_upgrade` 複製到 /tmp 再啟動）。
  `-c 1` 意義見 binary 內 usage 字串（`ar_fpv_upgrade`
  file offset `0xae8a0`）：`N=1 need enter clean mode upgrade`。
- **clean system 觸發**：`rcS` 檢查
  `/factory/sirius-clean-system-flag`，存在就跑
  `start_clean_system.sh` 並印 `STARTUP clean system COMPLETE`
  （`analysis/stock-userapp/rcS:6,27-35`，註解明說
  "QA auto-upgrade depends on it"）。
  daemon 內有 `echo usb > /factory/sirius-clean-system-flag`
  字串（offset `0xaf2f8`、`0xb5830`）與
  `reboot to enter clean system.`（`0xb5868`）：即 daemon
  收到更新請求後寫 flag、重開機進 clean system 執行寫入。
- **clean system 內容**：`start_clean_system.sh` 把
  `artosyn_upgrade`、`ar_fpv_upgrade`、函式庫、LCD 顯示
  資源複製到 /tmp 的 tmp rootfs，讀
  `/factory/fpv_upgrade_mode` 第一字元當 mode
  （`analysis/stock-userapp/start_clean_system.sh:42-85`），
  最後 source `start_clean_system_fpv_upgrade.sh $mode`
  （同檔 150-154 行）。後者點亮 LCD、起 USB gadget、
  啟動 `/tmp/usr/bin/ar_fpv_upgrade -c 0 -i 1 -m <mode> -v 1`
  （`start_clean_system_fpv_upgrade.sh:99-100,143-147`）；
  `-m` 是更新模式（見下），`-i 1` immediate upgrade。
- **模式定義**（binary usage 字串，offset `0xae904-0xae94f`）：
  `-m 0` = SD card，`-m 1` = PC REMOTE TOOL；
  註記 `SKY:-m [1], GND: -m [0/1]`，即眼鏡端兩種都支援。

### SD 卡入口

- daemon 有 `AR_FPV_UPGRADE_SDImgManage`、
  `AR_FPV_UPGRADE_MountSD`、`SD Search File failed`
  （offset `0xae018`）、`Detect SD failed!`（`0xae060`）等
  字串；SD 掛載點 `/usrdata/record/`（`0xae5a0`），
  裝置 `mmcblk2p1`/`mmcblk2`（`0xad8e0`、`0xad908`）。
- clean system 也會嘗試掛 `/dev/mmcblk2*` 到 `/tmp/mnt`
  （`start_clean_system.sh:114-127`）。
- 檔案搜尋：`AR_FPV_UPGRADE_SearchImgFile` +
  `AR_FPV_UPGRADE_IsUpgradeImgFile`（true/false 字串在
  offset `0xabdc0`/`0xabde8`）；檔名前綴依板型：
  `Ascent_L_Gnd`（CX10）、`Ascent_G_Gnd`、`Ascent_VRX`、
  `Ascent_L_Sky`（offset `0xaa1c8-0xaa200`、`0xaea58`），
  副檔名 `.img`（`0xabdb8`）。開機 log 亦印出
  `file_name Ascent_L_Gnd.`（OtaParserPara line 3627）。
  **推論**：SD 根目錄放 `Ascent_L_Gnd_<版本>.img` 即為
  官方 SD 更新方式；確切搜尋目錄層級（根目錄或子目錄）
  需實機以原廠映像確認（見檢查清單）。

### USB / PC 入口

- USB gadget：`rndis+serial`，VID:PID `0x1d6e:0x0101`，
  正常模式與 clean 模式都一樣
  （`run.sh:286`、`start_clean_system_fpv_upgrade.sh:99`）。
  字串描述符：manufacturer `Artosyn`、product `Sirius`、
  serialnumber 寫入 mapped board name（CX10 應為 `CX10`；
  無值時寫死 `ZBBM5DZFMP`）
  （`etc/usb_gadget_configfs.sh:173-186`，自
  userapp0 SquashFS 解出）。
  usb0 位址 `192.168.3.102`（`run.sh:290`、clean 腳本
  第 100 行；binary 內亦有此字串 offset `0xb5c98`）。
- PC remote tool 傳輸面：RNDIS 網路上的 UDP 服務
  （`request_handler_udp`、`evrpc_context_create_udp`、
  `udp_socket_listen` 等符號/字串）加上 serial gadget
  `/dev/ttyGS0`（offset `0xaf158`、`0xb63d0`）。
  封包帶 CRC32 檢查（`crc32 check success/err` 字串，
  offset `0xb6520-0xb68c8` 一帶）。本文件不記錄命令碼
  與封包格式細節。
- 接收到的映像存到 `/tmp/pc/`（`upgrade file dir is /tmp/pc/`，
  offset `0xae5b8`；另有 `mount -t vfat /tmp/msc.vfat.img
  /tmp/pc/`，`0xae0e0`，推論為 USB mass-storage 呈現用
  的 vfat 映像）。使用者專案實測：原廠 clean 服務在實機
  收齊 50,075,446 bytes 原廠映像
  （`ascent-cx10-f401-fpvos/downloads/extracted/f401-install/INSTALL.md:3`）；
  preflight ZIP 收齊 5,838,934 bytes 後回報 `0%` 與
  `-3`（找不到更新檔）
  （`CX10-F401-INDEX.md:19,28`）——與「收檔後依檔名/
  格式搜尋更新檔、找不到就 -3」的行為一致。

### 其他入口

- **網路（ethernet/web）**：`start_network_upgrade.sh`
  存在（web_service + lighttpd 上傳 + `upgrade_service`），
  但它引用 `/usrdata/local/web_service/`，在已解出的
  usr_data 內容中未見此目錄；且 CX10 無有線網路埠。
  **推論**：這是共用 SDK 模板腳本，CX10 實際未啟用。
- **GUI 選單**：daemon 有 `GndKeyReceiveThread`（按鍵接收）
  與開機 log 的 `GndKeyReceiveInit`；GUI（GlassesUI）如何
  觸發更新未追蹤，**未確認**。已知 daemon 常駐監聽，
  SD/USB 兩入口不需 GUI 介入即可成立（SD 為推論待實機）。

## 2. USB 更新協定面（唯讀資訊）

裝置在 clean/update 模式暴露的資訊面（證據：binary 字串 +
使用者專案實測筆記）：

| 欄位 | 值/格式 | 證據 |
|---|---|---|
| USB VID:PID | `1D6E:0101`（正常與 clean 模式相同） | `run.sh:286`、clean 腳本 99 行；實測 `CX10-F401-INDEX.md:18` |
| Gadget 功能 | RNDIS（usb0 = 192.168.3.102）+ ACM serial（ttyGS0） | `usb_gadget_configfs.sh`；`run.sh:286-290` |
| USB 字串 | manufacturer `Artosyn`、product `Sirius`、serial = board name | `usb_gadget_configfs.sh:180-186` |
| devicename | `Ascent_google` | binary offset `0xabd20`；實測 `ascent-cx10-flasher/README.md:5` |
| firmwareInfo | `Ascent_L_Gnd_18_21_17` 格式 | 實測同上；binary 前綴字串 `0xaa1c8` |
| hardwareVersion | `FPV-Ascent-Gnd-401-V0.0-0.0`（clean 模式實測） | binary `FPV-Ascent-Gnd-401-V`（`0xb65a0`）+ 格式 `%s%d.%d-%d.%d`（`0xb6610`）；實測同上 |
| serialNumber | clean 模式為空 | 實測同上；binary 有 `serialNumber` 欄位（`0xb6620`） |
| 其他欄位 | `status`、`detail`、`clean`、`percent`、`cputemp`、`productsn`、`chipid`、`sdkversion`、`serviceVersion` | binary offset `0xb5810-0xb5828`、`0xb5b68`、`0xb6620`、`0xb5c20-0xb5c50` |

device-info log 格式（offset `0xb6620`）：
`firmwareInfo:%s, serialNumber:%s, hardwareVersion %s,
devicename %s, cputemp %d.`——這正是 flasher 類工具會讀的
欄位組，與 `patches/flasher-ascent-f401-note.md` 的待確認
清單對應；其中 name/firmware/hardware/serial 已有使用者
實測值（見上表），status/detail 的實際值仍待實機讀數。

## 3. 映像接受檢查（順序）

依證據重建的檢查鏈（前段在 `ar_fpv_upgrade`，後段在
升級引擎；`ar_fpv_upgrade` 與 `artosyn_upgrade` 內嵌同一套
引擎程式碼，兩者都有相同的驗證字串與公鑰路徑）：

1. **檔名/前綴**：`IsUpgradeImgFile` 檢查前綴
   `Ascent_L_Gnd` + `.img`（offset `0xaa1c8`、`0xabdb8`）。
   不符 → 找不到更新檔（實測 status `-3`）。
2. **版本資訊**：`AR_FPV_UPGRADE_VerifyImgFileVersionInfo`、
   `AR_FPV_UPGARDE_ParseImgNameVersion`、
   `ReadImgVersionFile`（讀 `/etc/app.version` 比對；
   offset `0xabc60-0xabcc8`）。另有 RF 最低 SDK 版本規則
   `CheckRfMinSdkVersion`：「img sdk ver … skip version
   check」、「rf … min sdk version check err …, not allow
   upgrade!」（offset `0xacd98`、`0xad2f0`）。
   `artosyn_upgrade` CLI 有 `-p, --product` 旗標：
   「product phase, version rollback not allowed」
   （offset `0x6d8b7`）——**版本回退限制存在，但是否在
   CX10 的實際呼叫路徑上啟用 -p，未確認**；同版本重刷
   是否允許亦未確認，列入實機檢查清單。
3. **映像結構**：ASW header（magic、hdr_version、
   flashtype、partitions、segments、obj_version、
   dep_version 等欄位印出，offset `0x6a1b9-0x6a4b9` /
   `0xb07c1-0xb0ad9`）、GPT 分割表 CRC/簽章檢查
   （`GUID Partition Table Entry Array CRC is wrong` 等）、
   分割重疊/容量檢查、DDR 設定驗證
   （`Verify ddr setting fail`）。ASW board 欄位：
   CX10 映像 board = 1（已驗證，見 flasher 筆記）。
4. **SHA-256 + RSA 簽章**：引擎內建 SHA-256 與 RSA
   （`sha256_init/process/done`、`rsa_verify_hash_ex`、
   `rsa_import` 等符號），讀
   `/etc/artosyn_upgrade_public_rsa2048.pem`
   （`artosyn_upgrade` offset `0x6a120`；
   `ar_fpv_upgrade` offset `0xb0728`），失敗印
   `signature verify failed`（`0x6a148` / `0xb0750`）並
   列出 stored vs calculated hash。公鑰即先前抽出驗證的
   那把（DER SHA-256 `8a655791…`，與 VRX 相同；
   見 flasher 筆記）。
5. **寫入前驗證**：`Verify upgrade image...` →
   `Verify upgrade image success` / `Verify upgrade image
   fail %d!`（offset `0x6ca90-0x6cae0`、`0xb30c8-0xb3471`）。
   **推論**：驗證在實際寫入分割之前完成（字串順序與
   一般升級引擎流程一致），但未逐指令追蹤呼叫順序；
   「驗證失敗絕不寫入」需實機以損壞的原廠映像副本驗證
   （見檢查清單，僅限原廠映像的完整性測試）。

**誰驗證**：SD 模式下 daemon 呼叫
`/etc/init.d/ar9301-upgrade.sh /tmp/<file>`
（offset `0xae258`），該腳本卸載 /factory、/usrdata、
root remount ro 後 chroot 到 /tmp 執行 `artosyn_upgrade`
（`etc/ar9301-upgrade.sh:71-86`；注意 init.d 副本的
chroot 行被註解掉，兩副本不一致，實際使用哪份未確認）。
PC 模式由 clean system 的 `ar_fpv_upgrade -m 1` 處理，
內嵌同一引擎。

## 4. 寫入行為

- **分割表**（原廠映像 inventory，14 partitions /
  21 segments，與 flasher 筆記一致）：

  | 分割 | offset | 大小 | flags |
  |---|---|---|---|
  | vendor | 0x180000 | 0x80000 | 1 |
  | factory | 0x200000 | 0x600000 | 0 |
  | bl31 | 0x800000 | 0x80000 | 1 |
  | env0 / env1 | 0x880000 / 0x8e0000 | 0x60000 | 1 / 0 |
  | uboot0 / uboot1 | 0x940000 / 0xa40000 | 0x100000 | 1 / 0 |
  | kernel | 0xb40000 | 0x600000 | 1 |
  | dtb | 0x1140000 | 0x60000 | 1 |
  | userapp0 / userapp1 | 0x11a0000 / 0x26a0000 | 0x1500000 | 1 / 0 |
  | usr_data0 / usr_data1 | 0x3ba0000 / 0x51a0000 | 0x1600000 | 1 / 0 |
  | fpv_data | 0x67a0000 | 0x1600000 | 1 |

  （來源：`.stock/Ascent_L_Gnd_18_21_17/inventory.json`；
  kernel/dtb offset 與開機 log U-Boot 讀取位置一致。）
  flags 語意未解（1 的集合含 kernel/dtb/userapp0，
  0 的集合含 factory 與各 B 槽；**推論**與 dual-partition
  升級策略有關，引擎有 `dual part valid partition name`
  字串 offset `0x6a5a8`）。
- **A/B 處理**：env、uboot、userapp、usr_data 都有雙槽；
  kernel/dtb 單槽。引擎字串顯示它會比對映像與現有 GPT：
  「all partitions will be upgraded」、「upgrade partially,
  you should upgrade all partitions…」、「single partitions
  exsit and will be upgraded, you must not power off」
  （offset `0x6c780-0x6c968`）。**哪個槽被寫、槽位切換
  記錄在哪，未確認**——這正是 updater backend E1
  （實機 GPT 驗證）要回答的問題，原廠路徑本身不揭露。
- **NAND 寫入方式**：升級前 ubidetach 並刪除所有 NAND
  MTD 分割、依映像重建（`before nand upgrade, ubidetach
  and delete all nand mtd partitions`，offset `0x6bca0`；
  `upgrade erase partition %s, offset %llx, size %llx`，
  `0x6c170`）。即原廠升級是**整片重建分割表**，不是
  只寫非作用槽——中斷風險高，引擎自己警告
  「you must not power off while upgrade, otherwise at
  your own risk!!!」（`0x6c968`）。
- **失敗/中斷**：ota_bar_failed.bmp 顯示失敗畫面
  （offset `0xae3d8`）；`upgrade fail %d` 後自動重開機
  （`0xae6f0-0xae720`）。未見 rollback 機制證據；
  寫入中斷（尤其分割表重建階段）可能導致無法開機，
  救援只能靠再次進入 clean 模式重刷原廠映像——而
  clean 模式本身依賴能開機到 Linux userspace。
  **推論**：若 kernel/userapp 寫壞到開不了機，原廠
  更新路徑即失效，沒有更底層的原廠救援證據。

## 5. fpvOS 經此路的可行性

- **直接刷 fpvOS 映像：不可行。** 接受檢查第 4 步是
  RSA-2048 簽章驗證，公鑰固定在原廠 rootfs
  （`/etc/artosyn_upgrade_public_rsa2048.pem`），私鑰為
  Artosyn 所有。我們產出的任何映像（.fwu 或仿 ASW 格式）
  都無法產生有效簽章，會在 `signature verify failed`
  被拒。這是機制設計，不是待解的工程問題。
- **與 VRX 路徑的關係**（僅依 flasher 筆記已記錄的層級）：
  CX10 與 VRX 共用同一把簽章公鑰、同一套 ASW/OTRA 映像
  機制，差異在 ASW board（1 vs 5）、檔名前綴與 USB VID。
  VRX 的 flasher 流程含 unlock 步驟；CX10 是否有對等
  流程**無證據**，本文件不開發、不假設。即使 VRX 路徑
  成立，也不能推論 CX10 可用。
- **這條路仍有價值的部分**：
  1. 原廠還原：SD 或 PC 方式重刷原廠 18.21.17 是官方
     支援的救援/還原手段（前提是能開機進 clean 模式）。
  2. 裝置資訊唯讀查詢：name/firmware/hardware/serial/
     status 已有實測與字串證據，可供工具辨識裝置。
  3. 若未來上游 fpvOS 或原廠提供 CX10 正式安裝路徑
     （簽章映像、官方 unlock 或 backend 寫入），本文件
     的入口/欄位/分割資料可直接對接。
- **fpvOS 安裝的真正前置**仍是：顯示 D1/D2 量測完成
  韌體、updater backend 的實機 GPT 驗證（E1）、以及
  一條合法的首次寫入路徑（上游正式支援或原廠提供）。
  原廠更新機制不提供這條首次寫入路徑。

## 6. 任何寫入測試前的安全閘門

即使只是重刷原廠映像（官方操作），也應滿足：

1. **還原映像在手**：原廠 `Ascent_L_Gnd_18_21_17.img`
   本機副本 SHA-256 已驗證
   （`1407d442e454d62e67d4f24fd8e43b899bd046792dd819471af181308387c582`），
   且 SD 卡上備妥一份可開機觸發的副本。
2. **供電穩定**：眼鏡以 2–6S 電源直供（非僅 USB 供電），
   升級全程不斷電、不拔線；引擎明示中斷自負風險。
3. **先唯讀、後寫入**：先完成下方檢查清單的唯讀項目
   （device-info、status、SD 搜尋行為以原廠映像驗證
   觸發但不確認升級——若 UI 無取消選項，改以觀察
   daemon log/畫面為限，不實際執行寫入）。
4. **寫入後驗證**：若執行原廠重刷，寫入完成後冷開機
   確認版本字串、顯示、無線電連線正常，再視為成功；
   失敗畫面（ota_bar_failed）出現時不要斷電，先記錄
   status/detail 值。
5. **不寫入非原廠映像做「測試」**：簽章驗證的結果已由
   靜態證據確定，實機試刷非原廠映像無資訊價值且有
   分割表重建中斷的風險。

## 實機確認檢查清單（唯讀優先）

- [ ] 正常模式與 clean 模式的 USB VID:PID 與字串描述符
      （預期皆 `1D6E:0101`、Artosyn/Sirius/serial=CX10）
- [ ] device-info 全欄位讀數：name、firmware、hardware、
      serial、**status、detail**（後兩者尚無實測值）
- [ ] SD 更新觸發行為：原廠映像放 SD 根目錄
      `Ascent_L_Gnd_18_21_17.img`，開機後 daemon 是否
      自動偵測/提示；搜尋目錄層級；同版本是否允許重刷；
      有無取消選項（不實際執行寫入，除非決定做原廠還原）
- [ ] 版本規則：降版映像（如 18.21.10 原廠）是否被拒
      （僅觀察提示/狀態碼，不執行寫入）
- [ ] clean 模式進入方式的使用者面觸發（GUI 選單或按鍵
      組合是否存在）與退出方式
- [ ] 更新進度/狀態碼對照：正常原廠更新時的 percent 與
      status 變化（僅在決定執行原廠還原時記錄）
- [ ] 升級後槽位狀態：原廠重刷後 userapp0/1 哪槽作用
      （需登入或 GPT 讀取，屬 E1 範圍，此處僅記錄需求）

## 證據索引

- 腳本：`analysis/stock-userapp/rcS`、
  `start_clean_system.sh`、`start_clean_system_fpv_upgrade.sh`、
  `ota-prepare.sh`；`analysis/stock-usrdata/run.sh`、
  `start_network_upgrade.sh`；userapp0 SquashFS 內
  `etc/ar9301-upgrade.sh`、`etc/artosyn-upgrade.sh`、
  `etc/usb_gadget_configfs.sh`（本次解至 /tmp 分析，
  未寫入專案樹）。
- Binary：`usr/bin/ar_fpv_upgrade`（977,376 bytes）、
  `usr/bin/artosyn_upgrade`（630,264 bytes），字串 offset
  皆為 file offset。
- 開機 log：`analysis/cx10-bootlog-20261211-212719.log`
  （OtaParserPara 段）。
- 使用者專案：`CX10-F401-INDEX.md`、`f401-install/INSTALL.md`、
  `ascent-cx10-flasher/README.md`（實機 USB 實測）。
- 既有筆記：`upstream-integration/patches/flasher-ascent-f401-note.md`
  （公鑰同一性、ASW board=1、digest-tail 驗證）。
