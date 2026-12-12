# fpvOS Flasher 支援設計稿：`ascent-f401`（B5）

寫於 2026-12-11。**設計稿、主機端、未驗證上機**：本文件寫
`~/workspace/fpvOS_flasher/devices/ascent-f401.js` 要怎麼仿寫，
不改 flasher 樹。**本次新增的已驗證結論**：CX10 原廠映像的
簽章金鑰與 VRX 相同（見下），所以簽章驗證程式碼可以直接沿用；
其餘身份比對（USB、hardware 字串）仍需實機讀數。

## 本次驗證的新事實（2026-12-11 主機端驗證）

從原廠 18.21.17 `userapp0` 抽出 `etc/artosyn_upgrade_public_rsa2048.pem`
（294 bytes，DER SPKI；本次新抽出，存於
`analysis/stock-userapp/artosyn_upgrade_public_rsa2048.pem`）：

1. **DER SHA-256 = `8a6557918855a74d60d1ff60ca437859344700800a9155815e200aa9788363a6`**，
   與 `fpvOS_flasher/devices/ascent-vrx.js` 註解的 VRX 公鑰 DER
   SHA-256 **完全相同**；modulus 逐字比對也相同（程式比對，
   非目視）。
2. 用這把金鑰對原廠 `Ascent_L_Gnd_18_21_17.img` 跑 flasher 的
   digest-tail 驗證（`verifyDigestTail` 的演算法：RSA-2048、
   exponent 65537、取 recovered digest 末 64 hex 比對 body SHA-256）：
   **通過**。body SHA-256 `b9dc2e6f…137a4` 與映像內儲存值一致。
3. 映像結構與 VRX 相同機制：`ASW\0`、OTRA 0x0101、欄位
   （b6=2、b7=2、32、256）一致、14 partitions／21 segments。
   不同處只有：**ASW board = 1**（VRX 是 5）、版本 18.21.17、
   檔名前綴 `Ascent_L_Gnd`（VRX 是 `Ascent_G_Gnd`）。

結論：**簽章驗證不用新金鑰**，`VRX_PUBLIC_KEY` 與
`verifyDigestTail` 可以直接共用（或由兩個 device 檔 import
同一份 key）。CX10 的 stock updater 信任同一把金鑰，
這也表示 fpvOS 產出的 `.fwu`／stock 映像簽章流程與 VRX 相同。

## 仿寫對照（`ascent-vrx.js` → `ascent-f401.js`）

| 項目 | VRX（現成） | CX10（草稿值／待確認） |
|---|---|---|
| `aswImage` prefix | `Ascent_G_Gnd` | `Ascent_L_Gnd`（已驗證，見上） |
| ASW board | 5 | **1**（已驗證，見上） |
| `parse` 函式 | `parseVrx`（ASW+OTRA+SHA+RSA） | 仿寫 `parseCx10`：同一套檢查，只改 board=1、檔名前綴、`boardName='Ascent Goggles CX10 (Gnd401)'`、`remoteName` 用 `Ascent_L_Gnd_18_21_17.img` 格式 |
| RSA 公鑰 | `VRX_PUBLIC_KEY`（DER SHA `8a655791…`） | **同一把**（已驗證，不用新 key） |
| USB matcher | `[{ usbVendorId: 0x1d75, usbProductId: 0x0101 }]` | **待實機確認**：CX10 stock USB clean mode 是 `1D6E:0101`（VID 不同！`0x1d6e` vs `0x1d75`），flasher 抓到的裝置 VID:PID 要以實機為準，不要抄 VRX 的 |
| `matches`／`hardware` | `Ascent_VRX`、`Ascent_G_Gnd_*`、`FPV-Ascent-Gnd-485-V…` | **待實機確認**：CX10 的 `name`／`firmware`（應為 `Ascent_L_Gnd_18_21_17` 格式）／`hardware` 字串（推測 `FPV-Ascent-Gnd-401-…`，**未證實**，不要寫死）要從實機的 flasher device-info 讀數取得 |
| unlock 流程 | `VRX_PREPARE_UPDATE_MODE` + `VRX_UNLOCK_VERSION`（clean-mode script 蓋掉版本） | **待確認**：CX10 是否有對等的 unlock 版本／clean-mode script；沒有證據前不要假設 VRX 的 unlock 流程適用，也不要寫 unlock 支援 |
| stages | `preflash: [VRX_PREPARE_UPDATE_MODE, VERIFY_UPDATE_MODE]`、`flash: ASCENT_FLASH_STEPS` | flash 步驟可望沿用 `ASCENT_FLASH_STEPS`（同一套 ASW/OTRA 寫入），但 preflash 的 unlock 步驟要等 unlock 流程確認後再決定 |

## 待確認（需實機，寫 device 檔之前要先拿到）

1. 實機接上 flasher 時的 device-info：`name`、`firmware`、
   `hardware`、`serial`、`status`／`detail`（VRX 的 `canUnlockVrx`
   就是靠這組欄位判斷的，CX10 的比對條件要照實機值寫）。
2. 實機在正常模式與 clean/update 模式下的 USB VID:PID
   （clean mode 已知 `1D6E:0101`，正常模式待測）。
3. CX10 是否有 unlock 版本／流程；若無，flasher 的 CX10
   device 就不提供 unlock，只做 stock 映像驗證與 `.fwu` 寫入
   （等 updater backend 的 GPT 驗證完成後）。
4. `.fwu` 打包對照 `pack_f401.py`（`profile.json` 的
   `usb_identity ["1d6b","0104","fpvos-ascent-f401"]` 是 fpvOS
   bootstrap 模式的身份，與 stock clean mode 的 `1D6E:0101`
   不同——兩者不要混淆）。

## 不要做的事

- 不要把 VRX 的 `hardware` 正則（`Gnd-485`）、`canUnlockVrx`
  條件或 unlock 版本直接套在 CX10 上。
- 不要假設 CX10 的 USB VID 與 VRX 相同（已知 clean mode VID 不同）。
- 不要因為金鑰相同就宣稱「CX10 已可刷機」：金鑰相同只證明
  簽章驗證共用，寫入路徑還被 updater backend 的 GPT 驗證
  （E1）與 RAM boot（E2）擋住。
