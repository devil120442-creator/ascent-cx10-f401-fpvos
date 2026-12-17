# PC HUD 直播 v3：修沒畫面（2026-12-17）

使用者 23:52 回報 PC HUD 沒畫面（v1/v2 皆未實機確認過畫面；
此前 23:40 使用者回報 USB 直播選項 rollback，r117 已修該項，
未確認使用者當下韌體版本）。已先讀 DOT-STATUS（Dot 23:22 核對
r116/v2、其後核對 r117）：Dot 早已指出本程式 HTTP 無逾時/取消、
Body.Read 卡住不回重連迴圈、硬解 fallback 只在 session 結束且
無幀時才啟動，建議首幀/閒置 watchdog。本版即照此修，候選版，
未實機確認，不宣稱已修好。

## 判讀：為什麼會沒畫面又沒任何提示

v2 的 session 是無逾時 HTTP + 阻塞 Body.Read。眼鏡接受連線但
不送資料時（USB 直播被 rollback 成 OFF、或單一 viewer 名額被
VLC/Android/iPhone 佔住），Read 永遠卡住：不重連、不觸發硬解
fallback、視窗只在有新幀時才重繪，所以畫面是靜止灰屏、狀態
列也不更新，使用者無從判讀卡在哪一層。另一條路徑是資料有進
來但硬解（hwaccel auto 的 GPU surface + scale 鏈）在該 PC 上
不出幀：同樣卡在 session 裡不結束，ffmpeg stderr 又被丟棄，
log 裡什麼都沒有。

## 改了什麼、為什麼改

1. **每條 session 有逾時與取消。** Dial 2 秒、回應 header 3
   秒、context cancel（R 鍵切解析度也改用 cancel，連線未取得
   header 時也能取消，修 Dot 23:22 指出的 R 無法取消請求）。
   為什麼：卡住的連線必須能結束，程式才有機會重連/降級。
2. **首幀/閒置 watchdog。** 4 秒無任何位元組 = nodata（眼鏡
   沒送：直播 OFF 或 viewer 被佔），狀態列明示「無資料：確認
   眼鏡 USB 直播 ON、關閉其他播放器」；位元組有流但 6 秒無
   解碼幀 = noframe；出幀後 5 秒無新幀 = stalled。三者都結束
   session 進重連，不再無限卡灰屏。
3. **有資料無畫面自動降級。** session 收到 >256KB 卻零幀時，
   下一輪自動 HW 解碼 -> 軟體解碼 -> 1280x720；無資料時不
   亂切解碼（切了也沒用），只重連並提示。為什麼：硬解鏈是
   PC 相依的，失敗時要自己退，不要等使用者按 R 猜。
4. **狀態列可判讀 + 無幀也重繪。** 狀態列新增 RX MB、HW/SW
   解碼、最後錯誤原因；視窗在無幀/幀過期（>2 秒）時每 0.5
   秒重繪 placeholder + 狀態，不再靜止灰屏。RX 0 = 眼鏡沒
   送、RX 增加 fps 0 = 解碼問題，一眼分層。
5. **ffmpeg stderr 入 log。** 影音兩個 ffmpeg 的 stderr 以
   warning 等級寫入 log（每 session 上限 50 行），啟動時 log
   ffmpeg 路徑與版本、首位元組/首幀時刻。為什麼：v2 解碼器
   啟動失敗不留痕跡，這次沒畫面也無 log 可判。

不動韌體、不動 HUD 封包解析（v1/v2 皆可）、預設仍
1920x1080@60、R 切 720。技巧分數仍不繪（同 v2）。

## 檔案

- `cx10-pc-hud-live-v3.exe`（中文）SHA-256
  `a8aefbddf12c0c3c1d4e240c99e4d3e990caba91cc54667dada2259539534ca5`
- `cx10-pc-hud-live-v3-en.exe`（English version）SHA-256
  `93c2d79b7ee8e778760a52e7561c55d60a3d5e65540fda6146fffb1cdc289277`
- zip `cx10-pc-hud-live-v3.zip`（42,862,196 bytes，SHA-256
  `2acc9be4d54fea3a0c1833c65ca59eb8dccc1e7be59fb5a6a2a1c625225c0dbe`）
  放 DUMP\FPVOS（含中文 exe + readme，不含 Android 檔）；
  原始碼 `tools/cx10-pc-hud-live-pc-src/`。

## 驗證（host）

- go vet/test 中英 + Windows 交叉 vet PASS（build.sh 全程）。
- 新增 watchdog 判讀與降級決策單元測試 PASS。
- 新增 session 整合測試 PASS：本機假伺服器接受連線不送資料，
  session 約 4 秒以 nodata 結束（v2 會永遠卡住）；持續送 null
  TS 封包無可解幀，約 6 秒以 noframe 結束。
- 未實機確認：真眼鏡畫面/HUD/聲音、HW 解碼在 N3450 是否出
  幀、自動降級實際觸發、拔插重連。

## 測試步驟

1. 眼鏡建議 r117（USB 直播 rollback 已修）、天空端連線、
   SYSTEM > USB 直播 ON 且選項保持 ON，關閉 VLC/Android/
   iPhone 等其他播放器（單一 viewer），USB 接 PC。
2. 解壓 DUMP zip，雙擊 `cx10-pc-hud-live-v3.exe`：應出畫面 +
   HUD + 聲音，狀態列 fps>0、RX 持續增加。
3. 若仍沒畫面看狀態列：RX 0.0MB +「無資料」= 回步驟 1 查
   直播選項/viewer；RX 增加 fps 0 = 等自動降級（約 6 秒一
   輪，HW->SW->720），狀態列會顯示目前解碼方式。
4. H/B/R/M/F 各看一次；同時錄影 2 分鐘；拔插應自動重連。
   異常退 v2 或 PC 直播 v5（VLC 版），log
   `cx10-pc-hud-live-*.log` 傳回（v3 log 含 watchdog 原因與
   ffmpeg 錯誤）。

---

# PC HUD live viewer v3: no-picture fix [English]

The user reported no picture at 23:52 (neither v1 nor v2 had
ever been hardware-confirmed; at 23:40 they had reported the
USB Live menu option rolling back, fixed in r117, firmware
version at the time unknown). DOT-STATUS read first (Dot
checked r116/v2 at 23:22, then r117): Dot had already flagged
that this viewer's HTTP had no timeout/cancel, a stuck
Body.Read never returned to the reconnect loop, and the
hardware-decode fallback only ran when a session ended with no
frames, recommending a first-frame/idle watchdog. This version
implements that. Candidate, not hardware-confirmed.

Why a blank window with no hint: v2's session was a
timeout-less HTTP request plus a blocking Body.Read. When the
goggles accept the connection but send nothing (USB Live
rolled back OFF, or the single viewer slot held by
VLC/Android/iPhone), Read blocked forever: no reconnect, no
decode fallback, and the window only repainted on new frames,
so the user got a static grey screen with a frozen status
line. The other path is bytes flowing but the hwaccel-auto
GPU-surface + scale chain producing no frames on that PC:
the session likewise never ended, and ffmpeg stderr was
discarded, leaving nothing in the log.

What changed and why:

1. Every session has timeouts and a cancel: dial 2 s, response
   header 3 s, context cancel (R resolution toggle now cancels
   too, including before headers arrive -- Dot's 23:22 point).
   A stuck connection must be able to end so the program can
   reconnect or degrade.
2. First-frame/idle watchdog: no bytes for 4 s = nodata
   (goggles not sending; status line says check USB Live ON /
   close other players), bytes but no decoded frame for 6 s =
   noframe, frames then none for 5 s = stalled. All end the
   session into reconnect instead of hanging on grey.
3. Automatic decoder escalation: a session that received
   >256 KB with zero frames retries HW -> software -> 1280x720;
   nodata does not churn decoder modes, it just reconnects and
   says why. Hardware decode chains are PC-dependent; failure
   should degrade itself, not wait for the user to guess R.
4. Readable status + repaint without frames: the status line
   adds RX MB, HW/SW decode and the last error; the window
   repaints the placeholder + status every 0.5 s when there is
   no frame or the frame is stale (>2 s). RX 0 = goggles not
   sending, RX growing with fps 0 = decoder stage.
5. ffmpeg stderr goes to the log (warning level, capped at 50
   lines per session per process), plus ffmpeg path/version at
   startup and first-byte/first-frame timestamps. In v2 a
   decoder that failed at startup left no trace.

No firmware change, HUD packet parsing unchanged (v1/v2),
still 1920x1080@60 default with R for 720, trick effects
still not drawn (as v2).

Files: `cx10-pc-hud-live-v3.exe` (Chinese) SHA-256
`a8aefbddf12c0c3c1d4e240c99e4d3e990caba91cc54667dada2259539534ca5`;
`cx10-pc-hud-live-v3-en.exe` (English version) SHA-256
`93c2d79b7ee8e778760a52e7561c55d60a3d5e65540fda6146fffb1cdc289277`;
zip `cx10-pc-hud-live-v3.zip` (42,862,196 bytes, SHA-256
`2acc9be4d54fea3a0c1833c65ca59eb8dccc1e7be59fb5a6a2a1c625225c0dbe`)
in DUMP\FPVOS (Chinese exe + readme, no Android files);
source in `tools/cx10-pc-hud-live-pc-src/`.

Host verification: go vet/test (zh/en, Windows cross-vet)
pass via build.sh; new watchdog/escalation unit tests pass;
new session integration test passes -- a local fake server
that accepts and sends nothing ends the session as nodata in
~4 s (v2 hung forever), and a stream of null TS packets ends
as noframe in ~6 s. Not hardware-confirmed: real goggles
picture/HUD/audio, whether HW decode produces frames on the
N3450, escalation actually triggering, replug reconnect.

Test: goggles preferably r117 (USB Live rollback fixed), air
unit linked, SYSTEM > USB Live ON and staying ON, close
VLC/Android/iPhone players (single viewer), USB to PC; unzip
and run `cx10-pc-hud-live-v3.exe`; picture + HUD + audio,
status fps>0 and RX growing. If still no picture, read the
status line: RX 0.0MB + "No data" = recheck step 1; RX
growing with fps 0 = wait for automatic escalation (~6 s per
step, HW->SW->720, current mode shown). Try H/B/R/M/F, record
simultaneously, replug should reconnect; fall back to v2 or
PC stream v5 (VLC) on trouble and send the
`cx10-pc-hud-live-*.log` (v3 logs watchdog reasons and ffmpeg
errors).
