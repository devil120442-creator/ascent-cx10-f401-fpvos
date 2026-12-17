# lou-base r113：技巧分數事件錄製與 HUD 合成還原候選（2026-12-17）

需求：HUD > 技巧分數飛行時跳出的得分/特效（技巧名、+分、combo、
結算卡），後期透過 HUD 合成還原到錄影。

原因：特效原本只有即時顯示。錄影的 telemetry sidecar
（`<影片>.mp4.telemetry.jsonl`）記錄 HUD 讀數、BF OSD grid、motion，
但沒有任何 trick 狀態，所以相簿播放、眼鏡 Export with HUD、PC HUD
合成工具三條後期路徑都遺失得分特效。

改了什麼、為什麼改（r113，r112 基底，只換 runtime；kernel/DTB/MAC
與相簿 daemon/身分 PID 0115 不變）：

1. 錄製：`record_hud` 把 trick 狀態寫入 sidecar `trick.*` values/text：
   on/flying/score/best/tricks、combo n/mult/points/剩餘 ms、最近技巧
   名稱/分數/kind/turns/dir、banked combo、結算卡（ended score/
   tricks/best combo/best trick/new best）。事件時間存「snapshot 當下
   的 age ms」（封頂 15 秒），不在檔案放 monotonic 時鐘；為什麼：
   還原時 age + 錄影位置即可重建事件在錄影時間軸的位置，動畫相位
   與即時一致，且 sidecar 仍是可攜格式。
2. 眼鏡還原：相簿播放與 Export with HUD 共用同一 View，新增
   `playback_tricks` 還原（合成時間軸 now=播放位置），`view_tricks`
   在 GalleryPlayback 改讀錄製狀態（跟隨 UP 的 HUD 開關）；即時
   Live 行為不變。為什麼：一次接線，播放與眼鏡匯出同時還原，
   不必各寫一套動畫。
3. PC HUD 合成工具 v5（`cx10-hud-compose-v5.exe`）：解析 `trick.*`，
   在 overlay 繪製 SCORE 分數帶、combo 倍率/剩餘時間條、技巧名
   popup（依分數 tier 上色、land/hold/fly 時間軸同眼鏡）、combo
   call-out（NICE!/SICK!/HUGE!/INSANE!）、結算卡（含 NEW BEST）；
   動畫進行中逐幀重繪 overlay。舊錄影無 `trick.*` 時不繪製、
   行為同 v4。

同版合併：Android v13 平板 HUD 的 TS private PID 0x102
source candidate 一併建入同一 r113 runtime（原 patch 檔 hunk
損壞，ascent_main 兩處手動套用），避免同名 r113 兩種內容。

注意：Lite+ 無相機 IMU，技巧讀飛控 gyro（MSP_RAW_IMU 50Hz），
偵測精度同即時顯示；錄製不改變偵測本身。技巧分數 OFF 時
`trick.on=0`，還原不顯示。錄影開始前已落地的技巧只以當下狀態
（score/combo/最近技巧 age）呈現，不會重播錄影外的 popup。

檔案：

- `cx10-install-lou-base-r113.exe` SHA-256
  `9fa35f762e32303d8d0b9c471e0c94fd45664a7d703573ef27bbb999fe8f2eeb`
- `cx10-install-lou-base-r113-en.exe`（English version）SHA-256
  `0ad22e5fcb49a1f4d1271a2f0778597aa8df90d924763d9d5eb8bb6f4dc8758b`
- `cx10-hud-compose-v5.exe` SHA-256
  `45d12d228e62f0f972476620029e500f49216ded09db8a5251682072944b2c99`；
  English version `cx10-hud-compose-en-v5.exe`
  `e59902060a9294aa129fa8fa98a5824d1a2c3cbff76775ce9b03263fcabf2acc`
- `.fwu` 21,617,445 bytes，SHA-256
  `78c3bfe1fcb47bbfcff68399b1f08aa30ae16d3cc8473f07bbfd0718bde235d2`，
  分區餘裕 140,507；runtime 8,073,216 bytes，SHA-256
  `ad560577be1d2dbe6e02681000607e9ce9182dbe5aa4c7461da3ab4b3ccd57e0`
- zip 內含 r113 中文安裝器 + PC HUD 合成 v5 + readme。

驗證（host）：runtime 交叉建置成功（kestrel-gnd + kestrel-export
都連結）；PC 工具 go vet/test 中英 PASS（含 trick 解析/動畫窗/
overlay 非空/舊錄影無 trick 測試）；打包斷言 r112 基底雜湊、
MAC 保留、CRC/分區上限通過；安裝器 go vet/test 中英 PASS。
未實機確認，不宣稱已修好。

測試步驟：

1. 解壓 DUMP 的 zip，雙擊 `cx10-install-lou-base-r113.exe` 刷機，
   確認開機/按鍵/連線。
2. HUD > 技巧分數 AUTO（或 ON 桌測），開始錄影，做幾個翻滾/roll
   連 combo，disarm 看結算卡，停錄。
3. 相簿播放該錄影：popup/combo/結算卡應在對應時間重現；UP 關 HUD
   時特效一併隱藏。
4. 相簿 Export with HUD 匯出，檢查成品含特效。
5. PC：USB 相簿複製影片+`.telemetry.jsonl`，雙擊
   `cx10-hud-compose-v5.exe` 合成，檢查特效時間與眼鏡一致。
6. 回歸：相簿三端、USB 直播各看一次。異常退
   r112/r111/r110/r102/r90/r67，log 傳回。

---

# lou-base r113: trick score recording + HUD compose replay candidate [English]

The Trick Score popup/combo/flight card were live-only: the telemetry
sidecar carried no trick state, so gallery playback, Export with HUD
and the PC HUD compose tool all lost the score effects.

What changed and why (r113, r112 base, runtime only; kernel/DTB/MAC
and gallery daemon/identity PID 0115 unchanged):

1. Recording: `record_hud` writes `trick.*` state into the sidecar
   (score/combo/last trick/banked/flight card), event times as ages
   at snapshot time (capped 15 s), no monotonic clock in the file.
2. Goggles replay: playback and Export with HUD share one View;
   `playback_tricks` restores the state on the recording timeline
   and `view_tricks` reads it in GalleryPlayback (follows the UP HUD
   toggle). Live behaviour unchanged.
3. PC HUD compose v5 parses `trick.*` and draws the score band,
   combo multiplier/time bar, trick popup (tier colours, same
   land/hold/fly timeline), combo call-out and flight card,
   redrawing per frame while animating. Old recordings without
   `trick.*` behave as v4. The Android v13 tablet-HUD TS private
   PID 0x102 source candidate is built into the same r113 runtime.

Verification (host): runtime cross-builds (kestrel-gnd +
kestrel-export link); PC tool go vet/test pass zh/en (trick parse,
animation window, non-empty overlay, legacy no-trick); packaging
assertions pass; installer go vet/test pass. Not hardware-confirmed.

Test: flash r113; Trick Score AUTO (or ON on the bench), record a
few flips/rolls into a combo, disarm for the card, stop. Replay in
the gallery (popup/combo/card at the right times; UP hides them
with the HUD), Export with HUD, and PC-compose with v5 from the
copied video + `.telemetry.jsonl`. Gallery/USB-live regression once.
Fall back to r112/r111/r110/r102/r90/r67 on trouble.
