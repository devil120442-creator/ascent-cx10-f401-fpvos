# UPDATE lou-base r1（2026-12-12）：改以 lou 版為基底的正式版

## 背景

使用者提議：之後以 lou 版本做更迭。bisect4（lou kernel + lou rootfs +
我們 dtb lou-identity shim）實機顏色正常、畫面上下顛倒（strap 無人
驅動）。r1 在 bisect4 基底上補齊：

1. **DTB 加回 strap hog**：lcd-updn GPIO105 output-low、lcd-shlr
   GPIO106 output-low、lcd-rom GPIO108 output-high（節點名/值與 lou
   DTB 完全相同）。lou rootfs S45goggles-l-panel 註解明載
   "Straps ... are gpio-hogged in DTB"，且腳本不 export 這三隻，
   hog 與 lou rootfs 相容，修上下顛倒。
2. **按鍵**：DTB 補回 lou 的 adc-keys 節點（8 鍵 threshold/code 與
   lou DTB 完全相同，adc 節點加 phandle 0x16 供 io-channels）。
   bisect4 的我們 DTB 無 adc-keys，lou 按鍵路徑在 bisect4 上是斷的；
   r1 恢復與 lou 全版一致的按鍵路徑。
   - dev runtime（gnd401 i2c 0x54 namespace）換入評估：runtime 是
     rootfs 內 squashfs，技術上可換，但顏色在 lou rootfs 上未驗證，
     且按鍵正確路徑與 lou adc-keys 何者實機可用尚待 r1 結果判讀。
     r1 先保持 lou runtime 不變（單一基底、最小變因），dev runtime
     列 r2 候選。
3. **Radio vqmmc**：我們 DTB 已含 regulator-radio-vqmmc（GPIO35），
   bisect4 保留，r1 不變。

## 組成與來源/授權

| 組件 | 來源 | SHA-256 |
|---|---|---|
| kernel.img 5,696,256 | lou fpvos-goggles-l.fwu | `769bbcd0…4325` |
| goggles-l.dtb 12,795 | 我們 board-401 DTB + lou identity shim + strap hog + adc-keys | `cfcd2621…8347` |
| rootfs.cpio.uboot 15,602,262 | lou fpvos-goggles-l.fwu | `d78a30b8…b505` |
| .fwu 21,311,825 | 本機打包（board_id 401） | `142af4cf…7826a` |

fpvOS 為 GPLv3（gehee/fpvOS）；lou（carabidulebabat）fork 同為 GPLv3
衍生。本版 kernel/rootfs 為 lou 交付 binary 原封不動，DTB 修改腳本
`analysis/lou-base/make-lou-base.py` 可重現。正式散布前應向 lou 索取
對應原始碼/commit，以符合 GPL 原始碼提供義務，並考慮 upstream PR。

## 交付

- `upstream-integration/cx10-install-lou-base.exe` SHA-256
  `12538030…1e40`（標題 lou-base r1、YES 閘門、雙 model 接受、
  lou-ab backend `ad0aa37c…c07c` self-verify、go vet/test PASS）
- `analysis/lou-base/fpvos-cx10-lou-base-r1.fwu`
- 打包驗證：header/CRC/entry 名/payload hash/limits 全通過；
  DTB round-trip 確認 hog、adc-keys、radio-vqmmc、model 各一處。

## 驗證清單（實機）

保持開機/USB/穩定供電，雙擊 exe → preflight
`stock=userapp0 fpvOS=userapp1` → `YES` → `y` reboot，等背光亮後
10–20 秒：

- [ ] 顏色正常（同 lou 全版）
- [ ] 方向正確（不再上下顛倒）
- [ ] 按鍵：上下左右/OK/ESC/REC/MATCH 逐一試
- [ ] radio：arlink0 ready
- [ ] 圖傳：天空端連線有影像
- 異常：`cx10-install-lou.exe` 刷回 lou 全版；按鍵若仍不可用，
  r2 換 dev runtime gnd401 路徑。
