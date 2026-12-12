# restore backend（回原廠）

2026-12-13：lou-ab backend 同源，profile 改 `counts [3,2]`、
`restore_sources [kernel.bin, dtb.bin]`、`bundle_limits[1]`
6685184，開啟 vendor-restore（kind=1）封包。install 只寫
dtb+kernel，不寫 userapp bank/control，保留 stock rootfs 與
fpvOS bank。

`images.c` 一處修正：原廠 kernel embedded image 非 256 對齊
（tail 22 bytes），kind=1 時放寬對齊檢查（uImage header/data
CRC、OTRA sum、load address 檢查不變）。

建置：`host-test/build.sh`（aarch64 static + x86 mock 版）。
- `fpvos-update-restore` SHA-256
  `4f234e94737e81d495e6abccb9931cef886c26d160eb426221c8aa4f88a3d000`

主機 mock NAND 驗證（合成 GPT stock=userapp0）：
1. preflight rc=0，`stock=userapp0 fpvOS=userapp1`。
2. restore 封包 verify 通過；install rc=0，kernel/dtb 分區
   逐 byte 等於原廠映像，fpvOS bank 未動（全 0xff）。
3. 竄改 1 byte 副本 verify 拒絕 rc=1。

回原廠封包：`analysis/restore-stock/make-restore-stock.py`
產 `fpvos-cx10-stock-restore.fwu`（6,685,184 bytes，SHA-256
`2d48af7b…add7`），payload 為原廠 18.21.17 kernel/dtb 分區
映像逐 byte 原封。

未實機驗證：寫入中斷電可能損壞 kernel/dtb；回原廠後配對/
設定可能需重新配對。
