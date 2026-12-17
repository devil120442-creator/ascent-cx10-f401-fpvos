# Android v14 HUD 對齊眼鏡 + 技巧分數 + 隱藏除錯（2026-12-17）

實機回報：Android v13 + r113 平板 HUD 可用，但大小、字體、
圖樣（陰影）與眼鏡不同，且沒有繪製技巧分數。使用者另要求
新增隱藏除錯按鍵、UI 設計好看一點。

## 判讀

v13 `HudOverlayView` 畫的是平面底角面板 + Android 系統
sans-serif 粗體 + 單向 offset halo，所以大小/字體/陰影必然
與眼鏡不同。眼鏡/PC 合成工具的 canopy HUD 是透視投影
（1200x620 mockup、0.26 rad yaw、3.4° slant）、wedge alpha
0.66/0.34/0.11/0、canopy 字型 atlas，面板字**沒有** halo；
技巧字是 4 對角深色描邊 + 階級 glow。技巧狀態不在 v1 直播
封包內，所以平板無從繪製，需眼鏡端封包擴充。

## 改了什麼、為什麼改

1. **Android 改用眼鏡 canopy 字型與投影。** 新增
   `CanopyFont.java` 解析與 PC HUD 合成工具同一資產
   `assets/canopy-font.kuf.gz`（KUFI atlas，含 kerning），
   字形/advance 與眼鏡一致；載入失敗才退回系統 sans。
   `HudOverlayView` 重寫為 canopy 投影移植（screenFrame/
   project、wedge 漸層、rails 含 state-word gap、投影
   segmented tracks），面板字以字型 strip 經
   `Matrix.setPolyToPoly` 變形到投影四邊形，無 halo。
   為什麼：大小/字體/陰影要一致，必須用同一套幾何與字型，
   調平面面板參數做不到。
2. **技巧分數繪製。** 照眼鏡 `view_tricks.cpp` 版面/時間軸
   （land 440ms、hold 1150、fly 300、callout 2200、結算卡
   10s）：分數牌 count-up/glow/sparks、combo 環 arc/閃爍/
   ON FIRE、callout、popup 階級色與字級 64/64/72/84、
   金色 stamp 框 + tier≥3 shake、+分、sparks、結算卡
   （NEW BEST/BEST/TRICKS/BEST COMBO/BEST TRICK）。技巧字
   4 對角描邊（r=max(1,px*0.05)，alpha*0.75）+ glow
   （g=max(2,px*0.10)，alpha*glow*0.22）。動畫期間 overlay
   自行 33ms invalidate，age 以封包繪製時刻推進。
   結算卡標籤維持英文：canopy 字型子集缺「佳/招」，
   用中文會變 `?`；眼鏡端 r113 已中文化，此為已知差異。
3. **封包 v2。** version=2、flags bit3=trick present、
   header bytes 34–35 u16 trick_len、trick section 在
   clock 之後（on/flying/summary/new_best/have_last/
   stats_page/combo_mult/banked_mult + 21 個 i32 分數/
   combo/age 欄位 + last_name/best_trick UTF-8，age 上限
   15000ms）。Android `HudData` 同時接受 v1/v2，v1 時
   trick=null 只畫 HUD。注意 v13 app 嚴格長度檢查會拒絕
   v2 封包，技巧 HUD 需 v14 app + r115 眼鏡。
4. **UI 改版 + 隱藏除錯。** 預設只剩左上半透明狀態膠囊
   （顯示狀態第一行），不再常駐多行除錯文字與預設按鈕遮
   畫面。點膠囊開底部圓角控制列（HUD/BF/除錯/重新連線
   膠囊鈕，6 秒自動隱藏）；除錯面板預設隱藏，長按膠囊或
   控制列「除錯」鈕開啟，內容與舊狀態列相同（等寬字、
   深色圓角底）。

## 檔案與狀態

- Android v14 APK：`cx10-usb-stream-android-v14.apk`，
  283,327 bytes，versionCode 14，SHA-256
  `e07719d744c6f2da6be7df6aff7a6ccaf5e9cef8fa5bc92dc8658dc4e928b404`。
  Android 檔直接交付，不放 DUMP。
- 眼鏡端 r115：zip `cx10-r115-live-hud-trick.zip` 放 DUMP
  （SHA-256 `09bb6b2f23f1974c867569874c8add0fb9221c3e3b5975bc3a11982cc73eecac`，
  不含 Android 檔），詳見
  `UPDATE-2026-12-17-lou-base-r115-live-hud-trick.md`。

## 驗證

Host 測試全過：`HudPacketTest` 新增 v1 trick=null、v2 trick
解析、壞 trick_len 拒絕；其餘 TS/音訊/佇列測試照常全過；
APK 建置簽名完成。未實機確認：Pad 5 v14 HUD 大小/字體/
陰影與眼鏡對照、技巧 popup/combo/結算卡、隱藏除錯手勢、
控制列、影音/錄影/重插回歸。

## 測試步驟

1. Pad 5 安裝 v14（覆蓋 v13），眼鏡先維持現版：影音照常、
   HUD 應已對齊眼鏡大小/字體/陰影（無技巧，屬預期），
   預設只有左上膠囊；點膠囊出控制列、長按膠囊出除錯面板。
2. 刷 r115 後 SYSTEM > USB 直播 ON（預設 OFF），天空端
   連線，做技巧：popup/+分/combo 環/結算卡應與眼鏡同步。
3. 回歸：錄影同時直播、重插、2 分鐘穩定；異常退 v13 +
   r114/r113。

---

# Android v14 goggles-matched HUD + Trick Score + hidden debug (2026-12-17)

Hardware report: Android v13 + r113 tablet HUD works, but
size, font and shading differ from the goggles, and Trick
Score is not drawn. The user also asked for a hidden debug
button and a nicer UI.

Diagnosis: v13 drew flat bottom-corner panels in Android
system sans-bold with a single-offset halo. The goggles/PC
canopy HUD is a perspective projection (1200x620 mockup,
0.26 rad yaw, 3.4 degree slant), wedge alpha
0.66/0.34/0.11/0, canopy font atlas, and **no** halo on
panel text; trick text uses a 4-diagonal dark outline plus
tier glow. Trick state was not in the v1 live packet at all.

What changed and why:

1. **Canopy font + projection on Android.** New
   `CanopyFont.java` parses the same
   `assets/canopy-font.kuf.gz` asset the PC HUD compose tool
   embeds (KUFI atlas with kerning); system sans only on load
   failure. `HudOverlayView` is rewritten as a canopy
   projection port (wedge gradient, rails with state-word
   gap, projected segmented tracks); panel text is a font
   strip warped via `Matrix.setPolyToPoly` onto the projected
   quad, no halo.
2. **Trick Score drawing** following the goggles
   `view_tricks.cpp` layout/timeline (land 440 ms, hold
   1150, fly 300, callout 2200, flight card 10 s): score
   plate count-up/glow/sparks, combo ring, callout, popup
   tier colours/sizes, gold stamp box + shake, flight card.
   Labels stay English NEW BEST/BEST COMBO/BEST TRICK
   because the canopy glyph subset lacks the Chinese
   characters; known difference from the goggles.
3. **Packet v2**: version=2, flags bit3 = trick present,
   header bytes 34-35 u16 trick_len, trick section after
   the clock. Android accepts v1 and v2; v1 draws HUD only.
   The v13 app rejects v2 packets (strict length check), so
   trick HUD needs the v14 app + r115 goggles.
4. **UI + hidden debug**: only a translucent status pill
   top-left by default. Tap it for the auto-hiding pill
   control bar (HUD/BF/debug/reconnect); the debug panel is
   hidden by default, toggled by long-pressing the pill or
   the debug button.

Files: Android v14 APK `cx10-usb-stream-android-v14.apk`,
283,327 bytes, versionCode 14, SHA-256
`e07719d744c6f2da6be7df6aff7a6ccaf5e9cef8fa5bc92dc8658dc4e928b404`,
delivered directly, not in DUMP. Goggles side is r115,
zip `cx10-r115-live-hud-trick.zip` in DUMP (SHA-256
`09bb6b2f23f1974c867569874c8add0fb9221c3e3b5975bc3a11982cc73eecac`),
see `UPDATE-2026-12-17-lou-base-r115-live-hud-trick.md`.

Host tests all pass, including new HudPacketTest v1/v2 trick
cases. Not hardware-confirmed: HUD match vs goggles, trick
popup/combo/card, hidden-debug gestures, controls, and
video/audio/recording/replug regression. Fall back to
v13 + r114/r113 on trouble.
