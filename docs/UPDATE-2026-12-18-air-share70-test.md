# CX10 天空端碼率占比 70% 測試版 / Air-unit bitrate-share 70% test build (2026-12-18)

## 中文

### 改了什麼、為什麼
- 使用者實測：Max Bitrate 40 / Max Bandwidth 40，顯示 cap 自動調整 12.x/20.x/30.x，實際碼率最高約 cap 六成，近距離、全模式皆然；全原廠碼率跑滿 25 Mbps。
- 原始碼證據：kestrel-air `radio_tgt_bitrate()` 目標 = throughput × 70%（MCS≥0）× 82%（strategy 0）≈ 57.4%。
- 本測試版只改一個編譯參數 `KA_VIDEO_SHARE=70`，其餘邏輯不動（基於音訊分支 144c4d0，含 Lite+ 麥克風 fmt3/cmd43）。目標從約 57.4% 拉到 throughput 的 70%。
- **警示（更激進之處）**：`KA_VIDEO_SHARE=70` 在所有 MCS 直接取 70%，取代比例表；負 MCS 時也從 35%/50% 拉到 70%。弱訊號行為是測試重點，可能崩落更劇烈、區塊更多、延遲抖動更大。
- gee_h 2026-12-18 Discord 建議：0.2 秒區塊可能源於 40MHz→20MHz 切換，先試 Max BW 20MHz 看問題是否還在；864p120 畫質低於 60fps 他確認感測器曝光時間因素。

### 檔案
- `cx10-air-share70-deploy.exe`（中文，一鍵部署+rollback）
- `cx10-air-share70-deploy-en.exe`（English）
- 內嵌天空端 binary 170,308 bytes，SHA-256 `27b92a1d978826a671ba0e19c3cc597792a131155b89eacd77f39180b0064ad8`，版本字串 `144c4d0-share70-test`，softfp（interpreter `/lib/ld-musl-arm.so.1`，無 VFP register arguments），NEEDED 與既有音訊版一致。
- host 測試：kestrel-air `make test` 556 checks / 0 failed；部署工具 go vet/test 中英文皆過。

### 部署 / 回復
1. 天空端 USB 連 PC，雙擊 `cx10-air-share70-deploy.exe`。工具自動切網路模式、Lite+ 身分閘門（board 472）、備份目前 binary 為 `kestrel-air.pre-share70`（不覆寫既有備份）、上傳 /tmp 試跑 --help 才替換、裝置端 size+md5 判定、重啟。
2. 回復：同一工具加 `-rollback` 參數，回復 `kestrel-air.pre-share70`（部署前的音訊版）。注意這不是音訊前的原版備份 `kestrel-air.orig-phase2`，兩者分開。
3. 部署失敗不要盲目重跑；把同目錄 log 傳回判讀。

### A/B 測試設計
同場景、同距離、同設定，只換天空端版本（原版 vs 70%）：
1. 720p60 與 864p120 各一組；每組再分 Max BW 40MHz 與 20MHz（gee_h 建議對照區塊頻率）。
2. 量：HUD video/link 碼率、MCS、延遲（碼錶同框拍照）、0.2 秒區塊未刷新次數/分鐘、弱訊號拉遠崩落行為。
3. 判讀：碼率上升且延遲/區塊沒惡化＝占比可調高；延遲暴增、頻繁崩落或區塊變多＝退回原版。
4. 停止條件：弱訊號頻繁斷圖、延遲明顯不可飛、區塊大幅增加，立即 rollback，不用日常飛行。
5. 盲點：Record on Arm/錄影、USB 直播會污染負荷變因，對照時狀態一致；SD 卡剩餘空間記下；飛行頻道合法性自行確認。

### 未驗證
- 未實機部署、未飛行。clang 交叉編譯（既有 32 位元 gcc 工具鏈被系統攔截），物件為 ARMv7-A/softfp，連結後屬性標示受 crt 影響為 v5T，程式碼指令集為 v7；部署工具試跑閘門會先驗證可執行才替換。
- 原廠是否同樣比例保留未驗證；作者設定原因已另行詢問（草稿待送）。

## English

Test build changing only `KA_VIDEO_SHARE=70` (based on audio branch 144c4d0): target bitrate from ~57.4% (70% × 82%) to 70% of link throughput at every MCS — including negative MCS (was 35%/50%), so weak-signal behavior is the key risk. One-click deploy with Lite+ identity gate, pre-share70 backup (never overwritten), trial run before replace, device-side size+md5 verification; rollback via `-rollback`. A/B: same scene/distance, 720p60 and 864p120, Max BW 40 vs 20 MHz (gee_h's block-artifact suggestion), measure HUD video/link bitrate, MCS, latency, block frequency, weak-signal falloff. Stop and roll back if latency or dropouts worsen. Not hardware-verified yet.
