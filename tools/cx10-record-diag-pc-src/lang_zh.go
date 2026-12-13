//go:build !en

package main

const (
	msgTitle      = " CX10 錄影診斷（唯讀，僅寫入測試檔後刪除）"
	msgReadOnly   = " SSH 收集 SD 掛載/分割/kestrel --recordings/DVR 設定/log"
	msgPressEnter = "按 Enter 關閉..."
	msgNoConnect  = "連不上：檢查 USB 線/供電、Windows USB 網路驅動，眼鏡需開機進 fpvOS"
	msgDone       = "完成，把 log 傳回判讀："
	msgVerdict    = "判讀摘要（詳細證據看上方各節）"

	vNoMount      = "[SD-NOT-MOUNTED] /mnt/sd 未掛載 → recordings 落到 /run/kestrel-gnd/no-sd，storage_ready=false，畫面應顯示 Recording storage unavailable，不能錄影"
	vMultiFS      = "[SD-MULTI-FS] 偵測到 %d 個支援檔案系統（vfat/exfat/ext4）：S45ar9311-sd 只在恰好 1 個時掛載 → 備份後把卡做成單一 exFAT 分割"
	vNoFS         = "[SD-NO-FS] 有 mmcblk 裝置但 0 個支援檔案系統：卡未格式化或格式不支援（NTFS 等）→ 備份後格式化為單一 exFAT 分割"
	vNoCard       = "[SD-NO-CARD] 沒有 mmcblk 裝置：卡未偵測到 → 重新插拔/換卡/清接點，看 dmesg mmc 行"
	vMountRO      = "[SD-READONLY] /mnt/sd 掛成 ro（errors=remount-ro 已觸發，檔案系統有錯誤）→ 備份資料後在 PC 檢查修復或重新格式化 exFAT"
	vMountRW      = "[SD-OK] /mnt/sd 已 rw 掛載"
	vArgNoSD      = "[REC-DIR-NOSD] kestrel --recordings 指向 no-sd：kestrel 啟動時 /mnt/sd/fpvos/recordings 建不了或 symlink 指向卡外（on_card 檢查擋下）→ 看 ls -la /mnt/sd/fpvos 是否為 symlink/唯讀/損壞，修好後重開機（目錄只在 kestrel 啟動時決定）"
	vArgSD        = "[REC-DIR-OK] kestrel --recordings = /mnt/sd/fpvos/recordings（正確）"
	vArgMissing   = "[KESTREL-NOT-RUNNING] 找不到 kestrel 程序/cmdline：接收程式沒在跑，先看 kestrel log 節"
	vWriteOK      = "[WRITE-OK] 1MB 測試寫入+sync+刪除成功：SD 寫入層正常"
	vWriteFail    = "[WRITE-FAIL] 測試寫入失敗，看上方 errno：No space left=卡滿；Read-only=唯讀；Input/output error=卡/接點硬體問題，換卡"
	vWriteSkip    = "[WRITE-SKIP] 未做寫入測試（SD 未 rw 掛載或 recordings 目錄不存在），避免寫進 RAM rootfs 誤判"
	vAllStorageOK = "[STORAGE-OK] 掛載/目錄/寫入都正常 → 問題不在儲存層，看 DVR 設定節與 kestrel log 錄影行（設定關閉、arm 自動錄影條件、編碼器錯誤）"
	vFull         = "[SD-FULL?] df 顯示 /mnt/sd 使用率接近 100%，清舊錄影或換大卡"
)
