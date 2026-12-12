# UPDATE lou-base r10（2026-12-13）：解鎖自動錄影原型

## 原理
- kestrel 無 arm 自動錄影功能，但 MSP telemetry 寫入
  `/run/kestrel-gnd/current.log`：`msp: ... armed=0/1`（-1=未知）。
- runtime control socket 按鍵表含 `record`
  （up/down/left/right/enter/back/quit/record，指標表驗證；
  `--send-key` 說明未列 record）。
- 新增 `S65cx10-auto-record`：tail log 監看 armed 轉換，
  0→1 送 `--send-key record` 開始錄影，1→0 送 record 停止。
  首次狀態不觸發（避免開機誤錄），armed=-1 忽略。
- kernel/DTB 與 r9 相同，rootfs 只加 S65。

## 設定（/persist/fpvos/）
- `auto-record` = 0：停用自動錄影。
- `auto-record-stop` = 0：上鎖不停止，繼續錄。

## 交付
- `fpvos-cx10-lou-base-r10.fwu` 21,320,574 bytes
  SHA-256 `e4b1e88a55cda3166c5b79fb50ed599ca4f1a853bda3b66bde7a44eba652af72`
- `cx10-install-lou-base.exe`（r10）SHA-256 `088cb520…b27`，go vet/test PASS
- 打包腳本 `analysis/lou-base/make-lou-base-r10.py` 可重現

## 驗證步驟
1. 雙擊 install 刷 r10，boot log 見 `cx10-auto-record: watching`。
2. Open8030 模式配 fpvOS 天空端，解鎖 → 錄影自動開始
   （HUD 錄影指示 / log `cx10-auto-record: armed=1`）。
3. 上鎖 → 錄影停止，SD recordings 有新檔。
4. 若 send-key record 被拒（log 有 send-key 錯誤），回報 log，
   改走 control socket 直接協定或 evdev 注入。
