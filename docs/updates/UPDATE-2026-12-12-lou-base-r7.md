# UPDATE lou-base r7（2026-12-12）：stored 設定跟隨 radio 切換

## 症狀
r6 用 PC 工具切 STOCK 成功（boot log `cx10-radio-fw: stock`），但原廠
天空端連不上；fpvOS 天空端 Open8030 有影像。r4（bb_demo）原廠天空端
原本可連。

## 根因
r5 的 S59cx10-settings-migrate 每次開機無條件把 stored camera cfg
改成 1536x864@120、air power 150mW（fpvOS 天空端值）。切 STOCK 後
S59 照改，原廠天空端收到不支援的 camera cfg（r4 已知可連值為
1920x1080@60 / 25mW）。r6 boot log 亦見 S59 在 stock 模式下仍執行
`camera cfg -> 1536x864@120`。

## 修法
S59 改雙向、依 S43 寫入的 /etc/default/ar9311-radio 判斷：
- open8030 → 1536x864@120 / 150mW
- stock → 1920x1080@60 / 25mW
備份 .bak-r7。kernel/DTB 與 r6 byte-identical。選單或 PC 工具切換
皆自動同步設定組，不需改切換工具。

## 驗證
- S59 mock 雙向測試通過（stock: 864p120/150→1080p60/25；
  open8030: 反向）
- .fwu 21,318,914 bytes SHA-256 461506d1…c46，header/CRC/hash/
  limits 驗證通過（make-lou-base-r7.py）
- install exe go vet/test PASS，SHA-256 7f0eeec2…6d1

## 使用者步驟
雙擊 cx10-install-lou-base.exe（標題 r7）直接刷 → 目前 stock 模式
開機即還原 1080p60/25 → 開原廠天空端確認影像（若仍連不上，
重新配對一次：peer 記錄可能已被 fpvOS 天空端覆寫）。
切回 fpvOS 天空端用 cx10-radio-switch.exe 選 2，設定自動切回
864p120/150。
