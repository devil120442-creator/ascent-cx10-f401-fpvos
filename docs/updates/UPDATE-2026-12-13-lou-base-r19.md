# lou-base r19（2026-12-13）

基底 r18d-hud（r15 fwu kernel/DTB 不變 + 新 zh runtime + GE2D ko 進 rootfs）。
回復保留：`cx10-install-lou-base-r18d-hud.exe`。

## 交付檔案與 SHA-256

| 檔案 | 大小 | SHA-256 |
|---|---|---|
| `analysis/lou-base/fpvos-cx10-lou-base-r19.fwu` | 21,509,718 | `f8c80efef4ce82b15522c0d4c4899c1f18b0abe82e7a07cbe4d1887bc617338e` |
| `upstream-integration/cx10-install-lou-base-r19.exe` | 27,328,512 | `e53f67f12aa54a3fd96571adaf11887555bd962a8fc12f7a19ff7fa86381b319` |
| `upstream-integration/cx10-install-lou-base-r19-en.exe` (English version) | 27,329,024 | `a9cafa2792cdcf69aad656b31e3911139ad50b49b8f2fc39406b976b50f54e98` |
| zh runtime.squashfs | 8,331,264 | `941b78f1000df4242871baaa1a0686cc54cac85c8be5ac69692a652c5f5e4b48` |
| rootfs.cpio.uboot | 15,800,081（上限 16,777,216） | `e499868384f517d94348f8e1cd68a0e545c669bd0c3c1ff0d31bc88e8a14e1da` |
| ar9311_ge2d.ko | 17,472 | `1fe4ed0f3143135ed0f8ba50b6530680c46383ec6dab2181be050568f22fc790` |

打包：`analysis/lou-base/make-lou-base-r19.py`；exe：`upstream-integration/cx10-install-lou-base-pc-src/build-r19.sh`（go vet 中/英 + go test PASS）。
runtime 乾淨重編 `cross-build-zh.sh`（含 1536x864 profile 烘焙）；最後僅以同一 build 目錄重跑 `package_ascent.py` 做下方尺寸瘦身，未改二進位。

## 1. GE2D ko 進 rootfs（匯出/SCREEN 前提）

- lou rootfs 的 `ar9311-media-start` 本來就 `modprobe ar9311_ge2d`，只缺 ko；DTB ge2d node 已存在；ko vermagic 與 lou kernel 相同（6.18.36-fpvos-ar9311）。
- r19 把 ko 放進 `lib/modules/6.18.36-fpvos-ar9311/updates/`，以 host depmod 對抽出的模組樹重生 `modules.dep/.dep.bin`、`modules.alias/.bin`、`modules.symbols/.bin`（打包時以 `modprobe --show-depends ar9311_ge2d` 驗證可解析）；`ar9311-media-start` 另加 insmod fallback。
- **顏色風險（必須實機驗證）**：所有顏色正常的 lou-base 版本都沒有載入 GE2D。刷後等背光 10–20 秒先判讀顏色是否正常，再確認 `/dev/ar9311-ge2d` 存在、匯出可用。若顏色異常，刷 r18d-hud exe 回復並回報。

## 2. HUD 匯出全解析度

- `ascent_export.cpp` 白名單改為通用：偶數尺寸、320x240～1920x1080 皆可（720p/864p/1080p 全支援）。
- UI assets 新增烘焙 1536x864 profile（`ui_profiles_bake.py`、`ui_idle_assets.cmake`、`package_ascent.py`；`ui_bf_bake` 高度限制放寬為任意 profile 高度）。錄影實際尺寸只有 1280x720 / 1536x864 / 1920x1080 三種，皆有精確 profile。
- 無精確 profile 的尺寸：以最近 profile 渲染 HUD，GE2D 左上對齊裁切/補邊（硬體無縮放），log 會註明。
- 尺寸瘦身：1536x864 profile 省略 idle-scenes.kui（壓縮後約 1.4 MB，rootfs 分區上限所迫；IdleScene 缺檔自動退回文字 wordmark，匯出不畫 idle，不受影響）；各 profile 的 canopy-font.kuf 改 hardlink 只存一份。

## 3. DVR 來源 FPV / SCREEN 可切換 + 即時螢幕錄影後端

- DVR 分頁「來源」由唯讀改為可選 FPV / SCREEN（ascent_main 發布 `dvr_source` control，選擇持久化於 `cx10_dvr_screen`，預設 FPV 不變；錄影中不可切換）。
- SCREEN 後端（ascent_main `ScreenRecorder`）：PreviewSink 攔截解碼幀（shared_ptr 釘住 decoder buffer），UI loop 的 LVGL damage 複製為 HUD overlay，GE2D compose 解碼幀+overlay 後送 Wave5 encoder（複用 `AscentExportWriter`），fps cap 60，檔名 `fpvOS_YYYYMMDD_HHMMSS_screen.mp4`。REC 鍵/選單/解鎖自動錄影/錄影延時/未連接禁錄/斷訊續錄皆走同一 toggle 路徑。
- 誠實限制：overlay 與影像尺寸不同時以 CPU 最近鄰縮放 HUD；錄影中解析度改變會結束檔案；不寫 telemetry track（HUD 已燒入畫面）；GE2D/encoder 不可用時開始錄影直接報錯，不會偷偷改錄 FPV；encoder 固定 8 Mbps（沿用匯出 writer）。**尚未實機驗證**，請實測：SCREEN 錄 30 秒→相簿播放、864p120 下錄影是否掉幀/影響即時畫面。

## 4. 播放快進長按加速

- 相簿播放左右鍵：單按 ±5s；同方向長按（repeat，700ms 內）步距 5→15→30s 並停在 30s；換方向或停頓重置 5s（controller.cpp）。
- 前進 seek 超過最後 keyframe 時落在最後 keyframe（片尾附近），不再無反應（stream_player.cpp）。

## 5. 電壓偏移（原有內建，未重造）

- 已查證可用：HUD 分頁「電壓偏移」（`voltage_offset`，-1.00～+1.50V、50mV 步距，選項即時顯示校正後電壓，持久化於 preferences）。r19 未改動。

## 6. 即時畫面卡頓 / 跑不滿 60fps（查證 + r19 處置）

查證（即時路徑，非相簿）：
- 右上 FPS 計數原本只顯示 **UI loop** 速率，不是影像 presented fps，判讀會誤導。r19 改顯示 `VID <presented> UI <loop> FPS MAX <ms>`，先分清瓶頸在解碼/顯示還是 HUD。
- 顯示路徑：screen lock 只支援 1:1（60→60）與 2:1（120→60）比例鎖相（pixel clock ppm trim）；90/100/144fps 來源對 60Hz 面板必然有節奏不均（judder），屬比例問題非掉幀，建議用 60 或 120 的模式（720p60、864p120、1080p60）。
- 解碼執行緒原本一般優先權，與 60Hz LVGL UI loop 搶 CPU；90–144fps 時解碼幀可能晚於 commit deadline（vblank 前 2ms）被重複/取代。r19 將解碼執行緒設為 RT 12（低於 radio RX 20、screen commit 15，高於 UI）。
- 尚未排除：Wave5 解碼 1080p120 本身吞吐、capture buffer 數（min+3）被 showing/latest/held 租借佔滿、radio 鏈路掉幀。實機請回報新 FPS 計數的 VID/UI 兩值與模式：VID<60 且 UI≈60 → 解碼/鏈路；UI<60 → HUD/UI 負載；log 的 `screen lock [...] late flips/replaced` 行也可判讀。

## 7. 自動待機 / 自動功率（先查原有功能再修）

- 原有功能：無線電分頁「自動待機」= 啟用天空端自行低功率待機（cmd 0x23，解鎖/上鎖由天空端 `fpv_sky_standby_mode_thread` 決定，眼鏡端不直接命令）；「功率模式」AUTO = 以所選功率為上限自動調整（stock 編碼 N+1）。
- 查到 bug：自動待機選單切換只送一次、**不持久化、重連 handshake 後不重推**（handshake 的 SET_CONFIG replay 會重置天空端設定），所以重連/重開後自動待機 silently 失效、天空端停在固定選擇功率。r19 修：選擇持久化（`cx10_auto_standby`，未選過維持舊行為不干預）、開機帶入 link、link 記住選擇並在每次 handshake 後重推。
- 功率模式 AUTO 路徑查證無誤（apply_tx_power 先送 AUTO range 再送 uplink 固定上限、handshake 後重套、選擇有持久化）；若實機仍不啟動，請回報 log 的 `ar8030: TX power ... auto=1` 行與天空端型號/韌體（stock 或 fpvOS）。

## 實機驗證清單（依序）

1. 刷 r19，等背光 10–20 秒：顏色正常？（GE2D 首次載入）
2. 864p 錄影匯出 HUD（相簿→REC 鍵→Export）成功？
3. DVR 來源切 SCREEN 錄影→播放；切回 FPV 錄影正常？
4. 播放長按右鍵快進步距變大、可達片尾？
5. 非 60 模式看右上 VID/UI FPS 並回報數值與模式。
6. 自動待機 ON→重連/重開眼鏡→上鎖靜置，天空端是否降功率（HUD STANDBY 標示）？
