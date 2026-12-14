# lou-base r50 開機 i2c probe 觸發測試版（2026-12-14）

候選版，未實機確認。

## 原因
r49 實測 i2c 仍在 uptime 23.64 秒出現。fetch log 證實
`/proc/cmdline` 無 `deferred_probe_timeout=1`：U-Boot 覆寫
DTB chosen/bootargs，參數根本沒進 kernel，r49 等於沒改。
sysfs 與 /dev 同時出現，晚的是 adapter 本身，非 mdev。

## 路徑評估
- 改 U-Boot env：**否決**。rootfs 無 fw_printenv，手寫 NAND
  env（env0/env1）一旦 CRC/格式錯誤，U-Boot 落回預設 env
  可能無法開機，且無 UART shell 不可逆，變磚風險高。
- kernel 內建 cmdline：**不可行**。lou kernel 為二進位、
  無對應源碼重編，patch 壓縮 kernel 不安全。
- userspace 觸發 deferred probe：**採用**。安全、可逆
  （刷回 r49 即還原），不動 env/kernel/DTB。

## 解法
新增 `S44cx10-i2c-probe`（背景執行，不擋 rcS）：先試寫
`/sys/module/kernel/parameters/deferred_probe_timeout=1`
（存在才寫，log 記錄前後值），再每 0.5 秒把
`1202000.i2c`、`1208000.i2c` 寫入
`/sys/bus/platform/drivers_probe` 觸發 probe，直到 i2c-1/i2c-4
adapter 出現或 25 秒預算結束，全程 log 到
`/run/cx10-boot.log`。其餘 r49 基底不變。

## 檔案
- `fpvos-cx10-lou-base-r50.fwu` 21,617,101 bytes
  SHA-256 `f3c6a992ace38c4d0d6b349fc790716768b7270add05ae59d5562230cd71db7a`
- `cx10-install-lou-base-r50.exe`
  SHA-256 `04b99f8779e2be82090e85c95623fd14d31564e5faaca36adb59ee621a72f3f0`
- `cx10-install-lou-base-r50-en.exe`（English version）
  SHA-256 `385f2f5e9a8b954f7277de8a48a04f0010dce78ca73ef1f8f36803efd86a4c2e`
- 腳本 `analysis/lou-base/make-lou-base-r50.py`、
  `upstream-integration/cx10-install-lou-base-pc-src/build-r50.sh`
- go vet/test 中英 PASS；安裝工具無 YES/y、preflight、單一
  log 含 UART boot log。

## 風險
低：不寫 env/kernel，script 背景執行且有預算上限；最壞
情況只是觸發無效、開機維持 27 秒。異常退回 r49/r23。

## 判讀
刷後等背光 10–20 秒，冷開機計時到按鍵反應 3 次對比
27 秒，測完不關機跑 fetch 回傳 log。
- 按鍵就緒降到約 17 秒級、log `i2c-probe done` 在
  uptime 約 14–15 秒 = 觸發有效，保留
- 仍 23.6 秒級 = drivers_probe 無法強制（依賴真的未就緒），
  回傳 log 查 param 是否存在、try 次數，下一步查 DTB 依賴
  provider 或評估 env 路徑（需先備 UART shell 救援）
