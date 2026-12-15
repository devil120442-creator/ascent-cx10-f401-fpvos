# lou-base r67（2026-12-15）Open8030 v0.3.0，候選未實機

## 原因
項目 5 先交付。現行 open8030 pin 6efc12c 在 gehee 分支側，mh1412 v0.3.0（spectator 接收模式）在另一側，main 合併點 82d8018。兩者 diff 僅 spectator（rf_device/main/ar_frame + 文件）與 P1 profile 改名，config schema 不變。

## 解法
先辨識 lou blob：ascent-vrx.c profile + `-DAR_FACTORY_OPTIONAL` @6efc12c byte-for-byte 命中（2322ebc5…）。同 profile/flag @82d8018 重建 open8030.img（147456 bytes，sha256 23a41ade…），只換 img+version，open8030.json（PA power_calibration、bw_auto=true、MCS 表）原封保留，kernel/DTB/runtime 不變。天空端 AP 不需同步（spectator 是 DEV 接收側，AP 上下文拒絕）。選單無 spectator UI，功能 inert。

## 檔案
- `cx10-install-lou-base-r67.exe`（中文）SHA-256 `20dd5c13f91bce36073804eaf98380a49e94786e2b45585324f47420a125b3dd`
- `cx10-install-lou-base-r67-en.exe`（English）SHA-256 `996dd79912b4a33e4c2e31a36afa84ffa9121196b83a453e1f500e0d217d4ed4`
- `fpvos-cx10-lou-base-r67.fwu` 21,638,166 bytes SHA-256 `9f0b96587f7adf262f5564dde69bb52b01c91bc9cc9b14808f466f9cf3e7994a`

go vet/test 中英 PASS。判讀：bench 雙端 Open8030 連線、配對保留、bw_auto 升 40、原廠模式不受影響。異常退 r66/r65b。

## Rebase 風險（並行分析）
zh rebase 到 bd1f6e4 高風險：上游 ui/ui_lvgl 搬家+介面重定義，zh 選單需重新落點；完整 Stats 需 ascent_main 新增 latency/flip/resend 餵料。建議凍結 r66/r67 fallback，先搬家編譯走查，再接 Stats。量化 diff 待 fetch 批准。
