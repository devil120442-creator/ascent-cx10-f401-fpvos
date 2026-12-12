# UPDATE lou-base r2（2026-12-12）：dev runtime 前板按鍵

## 判讀前提

- lou-base r1 實機：畫面正常、方向正確、radio arlink0 ready、
  圖傳可連，**按鍵無反應**（install log 含自動 boot log：
  `user/files/cx10-install-lou-base-r1-20261212-214925.log`）。
- 根因：lou 按鍵路徑是 adc-keys（SoC ADC ch0 梯），但原廠
  `ar_ldy_gnd` 反組譯已證 SoC ADC 按鍵路徑是死碼，活路徑是
  前板 ADC：I2C-1 slave 0x54、reg 0 讀 2 bytes BE、8 鍵電壓表
  （`board-401/keys.json`）。lou 版按鍵在 CX10 上本來就沒通，
  不是 r1 弄壞的；修 adc-keys 無意義（硬體沒接那條梯）。

## r2 變更（單一變因）

- lou rootfs 內 `usr/share/kestrel/runtime.squashfs` 換 dev runtime
  （SHA-256 `1dcac6e8…9d0d`，含 gnd401 namespace：compatible
  `caddx,ascent-f401`、/dev/i2c-1、0x54、8-entry 表），
  `runtime.sha256` 同步更新。DTB root compatible 第一項即
  `caddx,ascent-f401`，dispatch 會選 gnd401。
- kernel（lou）、DTB（r1 相同，含 strap hog/adc-keys/radio vqmmc）、
  rootfs 其餘檔案全不變。cpio 逐 entry 重打包、gzip、u-boot
  header 重算 CRC；打包腳本 `analysis/lou-base/make-lou-base-r2.py`
  可重現，header/entry/hash/limits 驗證通過。
- 顏色風險低：r28 在我們 build 換 lou runtime 顏色不變，runtime
  與顯示色彩無關；lou rootfs S60 通用 mount runtime.squashfs。

## 交付

- `upstream-integration/cx10-install-lou-base.exe`：27,139,072 bytes，
  SHA-256 `4f0ea36c…6019`（標題 lou-base r2、YES 閘門、雙 model、
  lou-ab backend self-verify、reboot 自動錄 boot log、go vet/test PASS）
- `analysis/lou-base/fpvos-cx10-lou-base-r2.fwu`：21,317,249 bytes，
  SHA-256 `1e87c2c0…c5c25a0b`，board_id 401
  （kernel 5,696,256、dtb 12,795、rootfs 15,607,686 ≤16MiB）

## 驗證清單

保持開機、USB 連接、穩定供電，雙擊 exe（標題 lou-base r2）→
preflight `stock=userapp0 fpvOS=userapp1` → `YES` → `y` reboot
（boot log 自動錄製），等背光亮後 10–20 秒確認：

1. 顏色正常、方向正確（不顛倒）
2. 按鍵逐一：上/下/左/右/OK/ESC/REC/MATCH（選單移動、確認、返回）
3. radio arlink0 ready、圖傳連線有影像

異常（無畫面/花屏/按鍵仍死）：刷 `cx10-install-lou.exe` 回 lou 全版，
boot log 傳回判讀。
