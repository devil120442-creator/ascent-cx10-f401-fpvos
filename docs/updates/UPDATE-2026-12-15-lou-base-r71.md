# lou-base r71（2026-12-15）選項與說明中文化，候選未實機

## 原因
使用者回報 r70 部分選項及其說明還是英文。r69 中文化只譯了
選單名稱與部分說明，help 長文、選項值與子頁面多數未譯。

## 檢查清單（r70 殘留英文）
- HUD：HUD 樣式 canopy 說明、Betaflight 資源缺失說明、面板電壓
  說明、時鐘選項 IDLE ONLY、動態 HUD 說明、技巧分數/技巧庫說明、
  VECTOR 選項
- 警示（原 ALERTS 分頁）：Battery 名稱與說明、電池類型/節數說明、
  電壓偏移說明、OTHER 標題、鏈路/錄影說明、Key Press、Pairing
  Tones、BEEP/SCREEN/BOTH 選項值
- 顯示：背景影像/畫面大小/介面縮放/無訊號說明、Calibrate Screen
  名稱與說明、螢幕模式/刷新同步/同步餘量/幀模式說明、無訊號選項
  IDLE SCREEN/LAST PICTURE 與說明、螢幕模式/幀模式 choice_help、
  FULL/FULL FRAME/FULL DECODE/SPLIT 選項值
- 系統：WiFi 熱點說明、Debug 名稱與說明、FPS 計數說明、業餘無線
  電執照/地區/時區說明、NOT SET/YES/NO 選項、時鐘小時/分鐘說明、
  建置/版本/解碼器說明、WiFi 警告、EDID 警告
- 影像：影像模式/最大位元率/分條/最大曝光/防閃爍說明、相機選項
  Race/Standard、Off/Low/Mid/High/Auto、Lock/Auto、白平衡說明、
  相機無此設定原因
- 無線電：類比接收/眼鏡無線電韌體/配對/頻道/Channel Hop/功率模
  式/發射功率/最大 MCS/最大頻寬/鏈路模式/自動待機說明、LOW
  LATENCY/BALANCED/QUALITY 選項與 choice_help、配對狀態、未連接
  等原因字串、頻道頁與頻道跳轉訊息
- DVR：來源/解鎖自動錄影/格式化說明、SCREEN 選項與說明、格式化
  流程提示、先停止錄影/先上鎖
- 資訊/串列：天空端型號/硬體/序號/軟體/fpvOS/kestrel-air/驅動/
  韌體/核心/相機/能力說明、飛控接收/幀/資料說明
- 其他：主畫面狀態字串、待套用提示、刷新同步各模式說明與不提供
  原因、控制器提示（未連接/已取消/匯出不可用等）
- 保留英文（慣例/專有名詞）：OFF/ON/AUTO/FIXED、HUD、DVR、MSP、
  MCS、Betaflight、Open8030、STOCK、LEAD/FOLLOW、Stats/HUD
  標籤、控制 ID（不譯，避免功能失效）

## 解法
- 上列全部翻譯接回（ui/menu_rows.cpp、ui/model.cpp、
  ui/receiver_rows.cpp、ui/receiver_controls.cpp、
  ui/region_controls.hpp、ui/channel_controls.hpp、
  ui/channel_page.hpp、ui/format_card_flow.hpp、ui/controller.cpp、
  hud/osd_menu_rows.cpp、screen/refresh_sync_menu.hpp、
  display/sync_verified.hpp、system/air/camera.hpp、
  base/frame_mode.hpp），控制 ID 不變。
- 字形檢查：新中文共 548 字使用、子集由 328 擴至 558 字
  （新增 229 字），missing 空；zh_chars.txt 兩份同步
  （kestrel-gnd/tools/ 與 analysis/lou-base/）。
- diff：analysis/lou-base/r71-zh-options.patch（含 r68c-r70 累積）
- 基底 r67 fwu 只換 runtime，kernel/DTB/persist/bw_auto/
  Open8030 v0.3.0 原封；runtime 瘦身版（無 ui/1280x720）。

## 檔案
- cx10-install-lou-base-r71.exe（中文）SHA-256 79010edd95fa919c14bd7c4b3fecdb58b7ba6b285e7aa6af4d9015b870dde7b8
- cx10-install-lou-base-r71-en.exe（English）SHA-256 b47ad8a288553eee5925535fa9d4f5f511497d5b7df70fa5915bcca783c790b3
- fpvos-cx10-lou-base-r71.fwu 21,129,046 bytes SHA-256 715f02775feddc35b6c21523d6722a0011ec9e80156eadf144f1c8c428871103（餘裕 628,906）
- runtime 瘦身 7,942,144 bytes SHA-256 8a57cc1c9f0ea533c026f6938d5f1137fac6d3ba36cb491bc48adb1acb0b18a7

交叉編譯 450 目標通過（僅 hwclock system() warning，與舊版
相同），go vet/test 中英 PASS。
判讀：各分頁選項與右側說明為中文、無 `?` 缺字；警示分頁名、
電池/按鍵音/配對音、頻道跳轉、螢幕校準等名稱中文。異常退 r67。
