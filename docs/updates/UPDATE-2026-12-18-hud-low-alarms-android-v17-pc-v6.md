# Android v17 + PC HUD v6：HUD 可選低值警報（2026-12-18）

使用者要求（2026-12-18 00:11 台北）：安卓與 PC 都新增 HUD
資訊可選警報功能，低於值警報。候選版，未實機確認。

## 改了什麼、為什麼改

兩端共用同一套項目/門檻/遲滯（Android `HudAlarm.java`、
PC `alarm.go`），觀眾螢幕警告一致；數值取自既有 HUD 封包
metrics（r113+），不動眼鏡韌體、不加串流負載。只評估
valid 的 metric，天空端未連線（值 `--`）不會誤報。

可選項目（每項可開/關、門檻可調、設定保存）：

| 項目 | 預設 | 門檻步進 |
|---|---|---|
| 電池電壓 | ON，低於 3.50 V | 0.05 V（3.0–26.0） |
| RC 訊號 | ON，低於 30% | 5%（0–100） |
| VIDEO MCS | OFF，低於 2 | 1（-2–10） |
| 眼鏡電壓 | OFF，低於 7.0 V | 0.1 V（5.0–13.0） |
| 高度 | OFF，低於 10 m | 1 m（0–100） |

- 電池門檻以單節電壓設定；眼鏡 HUD 顯示 PACK 時自動以
  學習到的串數換算（例 4S：3.50 V → 低於 14.00 V 警報），
  門檻設到整包電壓（>5.5 V）則直接比較。為什麼：眼鏡
  per-cell 設定不同，觀眾端不該猜串數或被迫改眼鏡設定。
- 遲滯：低於門檻觸發、高於門檻+遲滯（電池 0.05 V、
  RC 5%、MCS 1、眼鏡 0.1 V、高度 1 m）才解除。為什麼：
  數值在門檻附近抖動時警報不閃爍、嗶聲不連發。
- 警報動作：紅色橫幅置頂閃爍顯示項目/現在值/門檻，
  每 2 秒嗶一聲；聲音可關。HUD 封包停止 2.5 秒後警報
  自動清除，不殘留假警報。

### Android v17

- 控制列新增「警報」按鈕，開設定對話框：勾選項目、
  現在值、-/+ 調門檻、警報聲音開關；設定存
  SharedPreferences，覆蓋安裝保留。
- 橫幅在畫面上方中央（錄影狀態膠囊下方不重疊），
  ToneGenerator 嗶聲。

### PC HUD 直播 v6

- 按 A 開/關警報設定面板（畫面中央）：↑/↓ 選項目、
  ←/→ 調門檻、空白鍵開/關項目、S 聲音開/關、A/Esc
  關閉面板（不離開程式）。設定存工作目錄
  `cx10-hud-alarms.json`（與 log 同處）。
- 橫幅由 overlay 繪製（英文標籤，canopy 字型無警報
  中文字），嗶聲用 kernel32 Beep；M 靜音只靜串流聲音，
  不影響警報嗶聲（警報聲音在面板 S 控制）。
- v6 基底含 v5 的 nobuffer 修復（有 HUD 沒畫面），
  不是只加警報的舊版。

## 檔案與狀態

- Android v17 APK：`cx10-usb-stream-android-v17.apk`，
  299,711 bytes，versionCode 17，SHA-256
  `bd1beadb2fddf61ff48033e958d6a5b7b165039132cd268c60ec564db8a28247`。
  Android 檔直接交付，不放 DUMP。
- PC v6 zip：`cx10-pc-hud-live-v6.zip` 放
  `C:\Users\user\Desktop\DUMP\FPVOS`（中文 exe + readme，
  不含 Android 檔）；exe SHA-256
  `cd6549a164c2fa5006edebd89760dd95ab3e4500017a4495e9042cc81b6366ae`，
  英文版 `28196f25…6977`。
- 眼鏡韌體不用更新（需 r113+ 才有 HUD 封包可判讀；
  舊韌體影音照常、無警報）。

## 驗證

Host 測試全過：Android 新增 `HudAlarmTest`（20 項：
預設開關、觸發/遲滯、無效值不誤報、PACK 換算、
門檻步進夾限）＋既有全部測試，APK 簽名驗證；
PC 新增 `alarm_test.go`（同判讀）＋既有測試，
go vet/test 中英 + Windows 交叉 vet 全過。
未實機確認：Pad 5 橫幅/嗶聲/設定保存、PC 面板按鍵/
橫幅/Beep、真實低電壓/低 RC 觸發時機。

## 測試步驟

1. Pad 5 覆蓋安裝 v17；眼鏡 r113+、USB 直播 ON、天空端
   連線，點膠囊開控制列按「警報」，確認五項與現在值。
2. 把 RC 門檻調到高於現在值（或電池門檻調高）：
   應跳紅色橫幅閃爍 + 每 2 秒嗶聲；調回來或關項目
   應解除。重開 app 設定應保留。
3. PC 解壓 DUMP zip 雙擊 v6 exe，按 A 開面板，
   ↑/↓/←/→/空白鍵/S 各試一次，同法把門檻調到觸發，
   確認橫幅+嗶聲；A 關面板不離開程式。
4. 關天空端/拔線：2.5 秒後橫幅應消失不殘留。
5. 異常退 Android v16 / PC v5，截圖橫幅與設定畫面回報。

---

# Android v17 + PC HUD v6: selectable low-value HUD alarms (2026-12-18) [English version]

User request (2026-12-18 00:11 Taipei): add selectable
low-value HUD alarms to both Android and PC. Candidate,
not hardware-confirmed.

Both ends share the same items/thresholds/hysteresis
(Android `HudAlarm.java`, PC `alarm.go`) and read the
existing HUD packet metrics (r113+); no firmware change,
no extra stream load. Only valid metrics are evaluated,
so a disconnected air unit never false-alarms.

Selectable items (each on/off, adjustable threshold,
persisted): battery voltage (default ON, below 3.50 V,
step 0.05), RC signal (ON, below 30%, step 5), VIDEO MCS
(OFF, below 2), goggles voltage (OFF, below 7.0 V),
altitude (OFF, below 10 m). The battery threshold is
per-cell; when the goggles HUD shows PACK it is scaled by
the learned cell count (4S: 3.50 V -> alarm below
14.00 V), and a pack-scale threshold (>5.5 V) compares
directly. Hysteresis (battery 0.05 V, RC 5%, MCS 1,
goggles 0.1 V, altitude 1 m) prevents chatter. Active
alarms flash a red banner with item/value/threshold and
beep every 2 s (sound toggleable); alarms clear 2.5 s
after HUD packets stop.

Android v17: control-bar "警報" button opens a settings
dialog (checkboxes, current values, -/+ thresholds, sound
toggle; SharedPreferences). PC v6: A toggles the settings
panel (Up/Down select, Left/Right threshold, Space
on/off, S sound, A/Esc closes without quitting), settings
in `cx10-hud-alarms.json`; banner drawn in the overlay,
kernel32 Beep; M mute affects stream audio only. v6 also
includes the v5 nobuffer picture fix.

Files: Android v17 APK 299,711 bytes, versionCode 17,
SHA-256 `bd1beadb…8247` (delivered directly, not in DUMP);
PC v6 zip in `C:\Users\user\Desktop\DUMP\FPVOS`, exe
SHA-256 `cd6549a1…6ae`, English `28196f25…6977`.
Host tests pass on both ends (new HudAlarmTest 20 checks,
alarm_test.go, all existing tests, vet zh/en + Windows
cross-vet, APK signature). Not hardware-confirmed:
banner/beep/settings persistence on Pad 5 and PC, real
low-battery/low-RC triggering. Fall back Android v16 /
PC v5.
