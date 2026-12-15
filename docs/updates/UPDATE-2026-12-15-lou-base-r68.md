# lou-base r68（2026-12-15）Rebase 階段 2 搬家編譯走查，候選未實機

## 原因
r66 Stats 子集介面與上游完整版完全不同。使用者確認 r67 正常（2026-12-15 19:27）後啟動 Rebase 階段 2：runtime 基底 ac54934 → 上游 73a812c（ui/ui_lvgl 新選單模型、完整 Stats），英文原版，確認新選單在 CX10 面板/按鍵上活著。r67 凍結為 fallback。

## 解法
73a812c 以 aarch64 gcc 交叉編譯（board=ascent、KESTREL_HAL=ar9311，同 zh 建置參數），450 目標編譯通過，runtime squashfs 9,080,832 bytes。基底 r67 fwu 只換 `usr/share/kestrel/runtime.squashfs` + sha256；kernel/DTB/rootfs 其餘（persist 配對、bw_auto、Open8030 v0.3.0、S42/S46/S62 等）原封。中文選單與 CX10 專屬 runtime 功能（雙模式音頻、時鐘、錄影延遲、相簿匯出、REC 切 radio 等）未接回，屬階段 3/4。

## 檔案
- `cx10-install-lou-base-r68.exe`（中文）SHA-256 `b8b95a080cd639bd915015e97478f7dd9edcb8d26c14a1a15431cb6784a5e76f`
- `cx10-install-lou-base-r68-en.exe`（English）SHA-256 `5ef4b1f385d457d6a8fa7c6f551542e40b956c1a933ed3484319201b3f194a0b`
- `fpvos-cx10-lou-base-r68.fwu` 22,265,591 bytes SHA-256 `065a94d0b18a33720efb90bc179649d391e9cf6c3ce4a86d8670e971452dde04`
- runtime SHA-256 `52d12f2262b67a02edd4140aef1cf6fb80cd9d70ac6dc86656d33581825d6998`

go vet/test 中英 PASS。判讀：刷 r68 等背光後 10–20 秒，英文新選單出現、按鍵可操作、基本連線有畫面、HUD > Stats 完整畫面可開。異常退 r67。
