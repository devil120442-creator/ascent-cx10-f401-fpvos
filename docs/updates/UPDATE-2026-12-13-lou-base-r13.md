# lou-base r13：中文化 + DVR 解鎖自動錄影 + 韌體顯示同步（2026-12-13）

## 內容
- 合併 r12 中文化與 r11 DVR Auto Record。查證發現 r11 patch 改的是
  legacy OSD（hud/osd_*），ascent binary 實際不編入該路徑（選單走
  lvgl model + ascent_main），故 r11/r12 的 Auto Record 列與觸發
  在實機上不存在。r13 在 lvgl/ascent 路徑實作：
  - `hud/lvgl/model.cpp` DVR 分頁新增「解鎖自動錄影」列
    （來源下一列，左右鍵選 ON/OFF、OK 套用）。
  - `app/ascent_main.cpp` 發布 backend control `dvr_auto_record`
    （存 receiver.conf，預設 ON），apply 時寫入設定。
  - armed 轉換觸發：`controller.arm_state()` 0→1 且開關 ON 且
    未錄影/有即時影像/儲存就緒 → 開始錄影；1→0 只停
    auto-record 自己開始的錄影。開機首個狀態不觸發。
    log：`auto-record: armed, recording started` /
    `auto-record: disarmed, recording stopped`。
- 韌體顯示同步修復：選單顯示讀 `g.radio_fw`，ascent 路徑原
  硬編碼 `o.link.radio_fw = 1`，故切 stock 後仍顯示 OPEN8030
  （與 receiver.conf 寫入無關）。改為開機讀 S43 寫入的
  `/etc/default/ar9311-radio` 實載 firmware 決定顯示，
  log：`radio-fw: loaded bb_demo_gnd_3v3.img -> STOCK`。
- 中文化、長按 REC 切換、設定組同步、S65 退役皆不變。
  kernel/DTB/rootfs 腳本與 r11 相同，只換 runtime。

## 交付
- `analysis/lou-base/fpvos-cx10-lou-base-r13.fwu`：21,422,700 bytes，
  SHA-256 `71b769a78742d8cf71de3eb919f865875d35e65e877fe0f26a6aaaf8312860de`
  （rootfs 15,713,063 ≤ 16MiB 上限）
- zh runtime：8,249,344 bytes，SHA-256
  `4d6f950cf453a55cb83174cd2eb767f2d7552f55efbca427eb8efa0fd44f92ec`
  （binary 字串驗證：解鎖自動錄影/auto-record/radio-fw: loaded 皆在）
- `upstream-integration/cx10-install-lou-base.exe`（r13，
  SHA-256 `585518f3…f29c`）與英文版
  `cx10-install-lou-base-en.exe`（`c5559e49…33e7`），
  go vet（中/英）/test PASS
- 打包腳本 `analysis/lou-base/make-lou-base-r13.py` 可重現

## 驗證步驟
1. 雙擊 install exe 直接刷（等背光亮後 10–20 秒）。
2. 選單繁體中文；DVR 分頁見「解鎖自動錄影」ON/OFF 可切換，
   重開機保留。
3. ON：Open8030 配 fpvOS 天空端解鎖 → 自動錄影，上鎖停止。
   OFF：解鎖不錄影。手動 REC 錄影中上鎖不停止。
4. 長按 REC 切 stock 重開機 → 選單眼鏡無線電韌體顯示 STOCK；
   切回顯示 OPEN8030。
5. 異常刷 `cx10-install-lou.exe` 回 lou 全版。
