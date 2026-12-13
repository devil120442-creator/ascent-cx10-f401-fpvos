# 黑畫面判讀：刷 r13 已知正常版（2026-12-13）

## 背景
- r18 校準版黑畫面後，r18b、刷回 r16 皆黑畫面。
- diag 證實面板硬體正常（i2c-4 存在、LCD bias 0x14、背光有），
  黑畫面是 kestrel-gnd segfault crash loop（signal 11）。
- fix（設定重置）、fix2（還原備份設定）皆未解。
- fix3（log `cx10-kestrel-fix3-20261213-115247.log`）：還原原
  `receiver.conf`、`ar8030_firmware=0`、`/persist` radio-fw=stock，
  重開機確認載入 stock `bb_demo_gnd_3v3.img`，kestrel 仍在
  source starting 後 signal 11（SIG11 累積至 8）。
  → 排除 radio（stock/Open8030 皆 crash）與 receiver.conf 設定。

## 下一步：刷 r13 已知正常版
r13 為使用者曾回報正常（中文選單、自動錄影，僅 DVR 回放待修）的版本。
刷 r13 覆寫 kernel/DTB/rootfs，判讀：
- r13 畫面正常 → r16 rootfs/binary 在裝置上損壞（或 r14–r16 runtime
  與目前殘留狀態不相容），之後再逐步回 r16。
- r13 仍黑/crash → 問題不在 rootfs binary，指向 SD/persist 殘留狀態
  或硬體，下一步清 SD 設定（保留備份）/拔 SD 開機判讀。

## 交付
- `upstream-integration/cx10-install-lou-base-r13.exe`
  SHA-256 `95b43f806aa9d9757f24fe203088184d67605dc21b25df8a2b8f8f088abc18fe`
- `upstream-integration/cx10-install-lou-base-r13-en.exe`（English version）
  SHA-256 `2c08829ccb9f7578c3b3631808e4687efeff34c00eb88c14a46d2c0e3e589664`
- 內嵌 `fpvos-cx10-lou-base-r13.fwu` SHA-256
  `71b769a78742d8cf71de3eb919f865875d35e65e877fe0f26a6aaaf8312860de`
  （與 r13 原始紀錄相符）；go vet 中/英、go test PASS。
- 建置腳本 `cx10-install-lou-base-pc-src/build-r13-recovery.sh`
  （暫存副本建置，不動 r16 目前版狀態）。

## 用法
黑畫面狀態、USB 連電腦，雙擊 r13 exe 直接刷（無 YES/y 流程，
preflight/verify/hash/寫後比對保留，boot log 併入同一份 install log）。
重開機等背光亮後 10–20 秒判讀，把 install log（檔名含 r13）傳回。
