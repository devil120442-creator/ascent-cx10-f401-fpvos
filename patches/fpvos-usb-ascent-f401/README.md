# fpvOS_usb board dir draft: `ascent-f401` (B11)

寫於 2026-12-11。**草稿、主機端、未驗證**：本目錄是要提進
`gehee/fpvOS_usb`（`boards/ascent-f401/`）的草稿，不改任何上游樹。
上游參考：fpvOS_usb pin `4474fdfd1b880c385be95e6d4bc385b74d0e0991`
（`br-external/package/fpvos-usb/fpvos-usb.mk` 的 `FPVOS_USB_VERSION`），
唯讀 checkout 在 `/tmp/fpvos_usb`（本次工作用完即棄）。

## 為什麼需要這個目錄

- `board-401/ascentf401_defconfig` 設
  `BR2_PACKAGE_FPVOS_USB_BOARD="ascent-f401"`；`fpvos-usb.mk` 會在
  build 時要求 `boards/ascent-f401/` 存在（`test -d`），內含
  `fpvos-usb.conf` 與三個 hook（`radio-stop`、`chip-load`、
  `radio-start`）。上游 fpvOS_usb 目前沒有這個目錄
  （只有 `ascent-lite`、`ascent-lite-plus`、`ascent-vrx`、
  `ascent-vrx-pro`、`p1-air`、`p1-gnd`、`skyzone-steadydigital`），
  所以 defconfig 的這一行在完整編譯時會失敗——這是 WRITE-PLAN.md
  原先沒列出的缺口（B11）。
- 上游 README 的既定模式：hooks 是按 SoC 共用的
  （VRX 的條目寫明是「the SteadyDigital's hooks (same SoC, kernel
  and radio sequencer)」），只有 `.conf` 是每塊板子自己的。

## 本目錄內容與依據

| 檔案 | 來源／依據 |
|---|---|
| `boards/ascent-f401/fpvos-usb.conf` | 仿 `ascent-vrx` 的 `.conf`，只改兩處：`BOARD=ascent-f401`、`PRODUCT=Ascent Goggles CX10 - fpvOS`（名稱為提案）。`UDC=8000000.usb` 有證據：原廠 CX10 DTB 的 `usb@08000000` reg 是 `0x8000000`，與 VRX 相同 SoC／相同節點（見 `analysis/stock-cx10.dts`）。`GADGET`／`KEEP`／`CHIP_DEV` 沿用 VRX（同一 SoC、同一 driver stack）。`SAVED_MODE` 留空的理由同 VRX，但 CX10 實機未證實，已註明。 |
| `boards/ascent-f401/chip-load` | 與 `ascent-vrx` 的同名檔逐 byte 相同（`cmp` 驗證）。內容是通用 AR9311 流程（unbind dwmmc／arlink／pwrseq、重新 bind、modprobe arlink），無板子專屬值；且上游已有前例：`p1-gnd` 的三個 hook 與 `ascent-vrx` 完全相同。 |
| `boards/ascent-f401/radio-start` | 同上，逐 byte 相同（`/lib/firmware` 的 `open8030.img`／`open8030.json`，再啟 `S60kestrel-gnd`）。 |
| `boards/ascent-f401/radio-stop` | 同上，逐 byte 相同（停 `S60kestrel-gnd`）。 |

## 待辦（這個草稿完成不了的事）

1. 實機驗證：bridge mode 進出、`chip-load` 的 reset 序列在 CX10
   上是否如 VRX 般運作（radio reset GPIO3、3V3 GPIO12 已由原廠
   腳本證實，但 pwrseq 驅動在 CX10 DTB 上的綁定要實機看）。
2. `SAVED_MODE` 留空是否正確（CX10 是否如 VRX 般不跨重開機保留
   模式）。
3. 提 PR 到 `gehee/fpvOS_usb`（不在本工作範圍內）。
