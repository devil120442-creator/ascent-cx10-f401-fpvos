# AnalogAscention 移植 CX10 可行性評估（2026-12-13）

來源：github.com/abdukir/AnalogAscention `fast20` 分支，`docs/PORTING.md`、`docs/HARDWARE.md`、`docs/INTEGRATION.md`（clone 於 `analysis/analog-ascention/`，僅讀文件）。

## 結論

**現況不可行（機率低）**，兩個硬限制同時卡住：host CPU 與 sample stream 傳輸。顯示與選單整合是次要工程問題。值得做的只有第一步低成本驗證（SDIO 能否取得 sample stream），驗證不過就停。

## AnalogAscention 硬需求（PORTING.md）

| 需求 | VRX Pro | CX10 |
|---|---|---|
| 約 3 顆快速 CPU core 空閒：3 demod worker 各 85–90% + tracking ~75%（Cortex-A55 2GHz） | RK3568 4×A55 | AR9311 Cortex-A53（與一般 Ascent VRX 同級）；PORTING 明言雙核 host「預期太慢」，無人試過 |
| radio sample stream 全速到 host：約 17 MB/s（standard path），DMA path 約 33 MB/s | 內部 USB HS（上限 ~44.6 MB/s） | SDIO 連 AR8030。SDIO 4-bit 理論上限約 25 MB/s（50MHz），實際 arlink SDIO 吞吐未量測；17 MB/s 已逼近上限，33 MB/s 不可能 |
| radio image 載入 RAM | fpvOS bb_only.sh BB_FW/BB_CFG | 有：lou-base 已能載 Open8030/stock 切換，analog image 同路徑可載 |
| arlink kernel driver + request/socket 介面 | fpvOS ar_libre | 有：CX10 radio 走 SDIO arlink（/dev/arlink0），但 analog patch 的 vendor request 是 USB 形狀，SDIO 側 request 對應需查 ar_libre |

## 顯示路徑

- AnalogAscention `app/drmout.c`：DRM/KMS，NV12 plane（硬體縮放）+ ARGB8888 menu plane，寫死 Rockchip VOP2 plane 屬性（zpos、COLOR_ENCODING 等）。
- CX10：BT.1120 平行 VO → GM8827C → LVDS 面板 1920×1080，kestrel 經 wave5/VO 出圖。是否有可用 DRM NV12 plane 未驗證；大概率要改寫輸出層（CPU 合成或走 kestrel 既有 framebuffer 路徑），延遲與 CPU 成本再增加。
- DVR 依賴 Rockchip MPP/RGA，CX10 無，DVR 直接捨棄（無 MPP 時 menu 自動隱藏）。

## 改動清單（若硬限制突破）

1. Board file `app/boards/cx10.c`：按鍵（I2C-1 0x54，非 ADC ladder）、顯示裝置、設定/錄影路徑、溫度檔、離開 analog 指令。
2. Radio image profile：Open8030 `profiles/` 需 CX10（SDIO 板）profile，現有 ascent-vrx-pro 是 USB 板；analog patch（firmware/open8030-analog.patch，against Open8030 61f4dc7）需 rebase 到 lou-base 用的 Open8030 版本並改 SDIO 傳輸。
3. Mode switch：analogascention-ctl 六處 fpvOS 假設（S70kestrel/S12splash/bb_only.sh/S60ar8030/韌體路徑/IRQ affinity）改 lou-base 對應（S43/S44/S59/S63 體系）。
4. Display：drmout 改寫或新寫 CX10 輸出層；Refresh Sync（frame_length hook）無對應，關閉。
5. 校準常數（I/Q imbalance、hue 表、gain 範圍、LO offset）為單台 VRX Pro 量測值，CX10 前端不同需重測。
6. 選單整合：kestrel-gnd analog row patch 需進 dev runtime（重編 runtime）或用按鍵組合啟動。

## 工作量與風險

- 工作量：即使順利，數週級（radio SDIO 傳輸 + CPU 最佳化 + 顯示層 + 校準）。
- 最大風險：CPU 不足是架構級——demod 需 ~3.4 顆 A55@2GHz，AR9311 A53 核數與時脈都低一截；降採樣/窄濾波（黑白）或許能跑低畫質，但專案無此模式，需改 engine。
- SDIO 吞吐與延遲抖動未量測，sample stream 對時序敏感（stamp 重建），SDIO block 傳輸的 jitter 可能直接破壞同步。
- 熱：眼鏡封閉機身，CPU 全核滿載，thermal shutdown ~100°C（stock 門檻），VRX Pro 是開放盒子。

## 第一步驗證（低成本，先做這個）

1. 量 SDIO arlink 實際吞吐：現有 Open8030 模式下傳大 payload 測 MB/s 與 jitter。門檻：穩定 ≥17 MB/s 才有 standard path 機會。
2. 查 ar_libre SDIO 側是否支援 analog patch 需要的 vendor request（stream on/off、gain、register write/read）；不支援則 radio 韌體與 driver 都要改。
3. 查 CX10 DRM plane 清單（drmprops 工具概念）：有無 NV12 plane 與硬體縮放。
4. CPU 基準：engine demod 在 A53 上的 per-field 時間估算（用 rxfile 錄製檔在 PC 模擬或交叉編譯跑 benchmark）。

四項任一不過，建議停損：類比需求改用 VRX Pro + AnalogAscention，或 CX10 HDMI/AV-in 外接類比接收模組（ADV7280 路徑曾在 stock 出現，GPIO65 衝突已 shelved）。
