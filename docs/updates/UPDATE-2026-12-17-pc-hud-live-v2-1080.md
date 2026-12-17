# PC HUD 直播 v2：支援 1080p（2026-12-17）

使用者問 PC HUD 直播程式對 N3450 的負荷是整體畫面還是 HUD
（答：整體，HUD 本身輕），接著問能否提高支援到 1080。本版
即該提高，候選版，未實機確認。已先讀 DOT-STATUS（Dot
2026-12-17 23:08 核對 r114 互鎖；與本版無直接關係，本版不
動韌體）。

## 改了什麼、為什麼改

1. **預設 1920x1080@60，R 鍵切換 1080 <-> 720。** 為什麼不
   直接固定 1080：raw BGRA 管線量 720p60 約 221 MB/s、
   1080p60 約 498 MB/s，N3450 筆電面板只有 1366x768，
   1080 幀在該面板上只是被 GDI 下縮放，沒有畫質收益卻吃
   滿 CPU；保留一鍵退回 720，強一點的 PC／外接 1080 螢幕
   用 1080。狀態列顯示目前解析度；`-res 720` 可指定以
   720 啟動。切換時關閉目前連線自動重連（約 0.2 秒），
   ffmpeg 重新 scale，HUD overlay 清除後以新尺寸重繪
   （sparse pixel 索引與尺寸綁定，混用會錯位）。
2. **HUD 以 1080 設計尺寸 1:1 繪製。** 版面原本就以
   1920x1080 為設計基準縮放，1080 時大小/字體/陰影與
   眼鏡完全一致（720 時是等比縮小）。為什麼：這正是
   Android v13 被指大小/字體/陰影不同後要對齊的基準。
3. **frame buffer 回收。** 1080p 一幀 BGRA 8.3 MB，60fps
   每秒配置約 498 MB 會造成 GC 壓力；視窗換幀、佇列
   丟棄的舊幀 buffer 回收重用（只重用同尺寸）。為什麼：
   降低 1080 模式的 CPU 抖動，720 模式也受益。
4. **初始視窗不超過螢幕。** 1080 幀在 1366x768 面板上
   視窗依螢幕尺寸等比縮小開啟，paint 本來就 letterbox
   下縮放。為什麼：避免視窗開出螢幕外。
5. **誠實限制**：天空端 864p120/144、720p 模式在 1080
   顯示是放大，不會多出細節；真正的 1080 細節只來自
   天空端 1080p60/100 模式。fps 上限維持 60（120fps
   raw 管線量再翻倍，N3450 與一般 PC 都不划算）。技巧
   分數仍不在即時 HUD 封包內，本程式不繪。（平行進行的
   r115 把封包升 v2 加技巧 section；本版解析器接受
   v1/v2，r115 上 HUD 照常繪製、技巧特效先不繪，避免
   刷 r115 後 PC HUD 整個消失。）

## 檔案

- `cx10-pc-hud-live-v2.exe`（中文）SHA-256
  `7b9583e28466a045d589d3e54bafbbdf3a9f53e641d43e558e4c47613035dda5`
- `cx10-pc-hud-live-v2-en.exe`（English version）SHA-256
  `7bbaec57c436d17826f31c12ae442007098d15920c5b5337e34e4c39cf2fbae5`
- zip `cx10-pc-hud-live-v2.zip` 放 DUMP（含中文 exe +
  readme，不含 Android 檔）；原始碼
  `tools/cx10-pc-hud-live-pc-src/`。

## 驗證（host）

- go vet/test 中英 + Windows 交叉 vet PASS，含新增
  解析度切換測試（預設 1080、R 切 720、overlay 清除、
  重連訊號、狀態列解析度、buffer 回收同尺寸才重用、v2 技巧 section 封包解析）；
  overlay 測試改在 1920x1080 繪製合成。
- 合成 1536x864@120 HEVC TS 經本版 ffmpeg 參數
  （fps=60,scale=1920:1080,bgra）：2 秒得恰好 120 幀
  1920x1080 BGRA（995,328,000 bytes）。
- 未實機確認：1080 實際流暢度/延遲/聲音同步、R 切換
  重連、N3450 負載與風扇、全螢幕下縮放畫質。

## 測試步驟

1. 眼鏡 r113+、天空端連線（Lite+ 麥克風）、SYSTEM >
   USB 直播 ON，關 VLC/其他播放器（單一 viewer），
   USB 接 PC。天空端切 1080p60 模式看真 1080 細節。
2. 解壓 DUMP zip，雙擊 `cx10-pc-hud-live-v2.exe`：
   狀態列應顯示 1920x1080、fps 接近 60、HUD 面板/
   時鐘同眼鏡、有聲大致同步，看至少 2 分鐘。
3. 按 R 切 720：應在約 1 秒內恢復畫面，狀態列變
   1280x720；再按 R 回 1080。比較兩者在該螢幕上的
   流暢度與畫質（N3450 面板預期 720 較順、畫質無差）。
4. H/B/M/F 各看一次；同時錄影 2 分鐘；拔插重連。
   異常退 v1 或 PC 直播 v5（VLC 版），log
   `cx10-pc-hud-live-*.log` 傳回。

---

# PC HUD live viewer v2: 1080p support [English]

The user asked whether the PC HUD viewer's load on the N3450
is the whole picture or the HUD (answer: the whole picture;
the HUD itself is light), then whether support can be raised
to 1080. This is that raise. Candidate, not
hardware-confirmed. DOT-STATUS read first (Dot checked r114
interlock 2026-12-17 23:08; unrelated, no firmware change).

What changed and why:

1. Defaults to 1920x1080@60, R toggles 1080 <-> 720. Not
   fixed at 1080 because the raw BGRA pipe is ~221 MB/s at
   720p60 vs ~498 MB/s at 1080p60, and the N3450 laptop
   panel is 1366x768, where a 1080 frame is only downscaled
   by GDI for no picture gain at full CPU cost; one key
   drops back to 720, stronger PCs / 1080+ monitors use
   1080. The status line shows the resolution; `-res 720`
   starts at 720. Toggling closes the session and
   reconnects in ~0.2 s so ffmpeg rescales, and the HUD
   overlay is cleared and re-rendered at the new size
   (sparse pixel indices are size-specific).
2. HUD drawn 1:1 at the 1920x1080 design size, so size,
   font and shadow match the goggles exactly at 1080 (720
   is a proportional shrink) -- the same baseline Android
   v13 was asked to match.
3. Frame buffer recycling: a 1080p BGRA frame is 8.3 MB,
   allocating ~498 MB/s at 60 fps pressures the GC; buffers
   from replaced/dropped frames are reused (exact size
   only), reducing CPU jitter at 1080 and helping 720 too.
4. Initial window fits the screen: on a 1366x768 panel the
   window opens scaled to fit instead of larger than the
   display; paint already letterboxes/downscales.
5. Honest limits: 864p120/144 and 720p air modes are
   upscaled at 1080 with no extra detail; real 1080 detail
   only comes from the air unit's 1080p60/100 modes. The
   60 fps cap stays (120 fps raw would double the pipe
   again). Trick-score effects are still not in the live
   HUD packet and are not drawn. (The parallel r115 raises
   the packet to v2 with a trick section; this viewer's
   parser accepts v1/v2 so the HUD keeps drawing on r115,
   trick effects not drawn yet, instead of losing the HUD
   entirely after flashing r115.)

Files: `cx10-pc-hud-live-v2.exe` (Chinese) SHA-256
`7b9583e28466a045d589d3e54bafbbdf3a9f53e641d43e558e4c47613035dda5`;
`cx10-pc-hud-live-v2-en.exe` (English version) SHA-256
`7bbaec57c436d17826f31c12ae442007098d15920c5b5337e34e4c39cf2fbae5`;
zip in DUMP (Chinese exe + readme, no Android files);
source in `tools/cx10-pc-hud-live-pc-src/`.

Host verification: go vet/test (zh/en, Windows cross-vet)
pass, including new resolution-toggle tests (1080 default,
R to 720, overlay cleared, restart signal, status-line
resolution, exact-size buffer recycling, v2 trick-section packet parse); overlay test now
renders/composites at 1920x1080. Synthetic 1536x864@120
HEVC TS through this version's ffmpeg arguments
(fps=60,scale=1920:1080,bgra) yields exactly 120 frames of
1920x1080 BGRA in 2 s (995,328,000 bytes). Not
hardware-confirmed: 1080 smoothness/latency/audio sync, R
toggle reconnect, N3450 load, fullscreen downscale quality.

Test: goggles r113+, air unit linked (Lite+ microphone),
SYSTEM > USB Live ON, close VLC/other players (single
viewer), USB to PC, air unit in 1080p60 for real 1080
detail; unzip and run `cx10-pc-hud-live-v2.exe`; status
line should show 1920x1080 near 60 fps, HUD matching the
goggles, audio in sync, watch 2 minutes; press R to 720
(picture back in ~1 s, status 1280x720), R again to 1080,
compare smoothness/quality on that screen (on the N3450
panel 720 should be smoother with no quality difference);
try H/B/M/F, record simultaneously, replug; fall back to
v1 or PC stream v5 (VLC) on trouble and send the
`cx10-pc-hud-live-*.log`.
