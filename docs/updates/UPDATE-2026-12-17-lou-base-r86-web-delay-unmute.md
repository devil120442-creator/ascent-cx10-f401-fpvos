# lou-base r86：iPhone 網頁不開聲音延遲巨大、開聲音卡死（候選，未實機確認）

## 實機回報（r85 網頁版）

iPhone Safari 網頁直播：靜音時延遲巨大；點開聲音直接卡死。

## 原因研判

- 影像時間軸跑快：fMP4 每張畫面的 duration 用「到達間隔」clamp 到 [375, 4500]（90 kHz）。畫面成串被 pop 出 ring 時（間隔 0 ms 後跟著空檔），clamp 下限把時間軸灌水快於真實時間。Host 模擬 120fps 以 4 張一串到達：舊算法 9.88 秒內容變 12.73 秒時間軸（快 29%），落後無上限累積，與靜音延遲巨大吻合。
- 音訊軌錯位：音訊軌時間軸從第一幀 AAC 開始算 0，但 cmd43 音訊在第一個 keyframe 之後才開始，音訊軌比影像軌落後那段偏移。靜音時看不出來；開聲音 Safari 要同步到已結束在播放頭之前的音訊軌，直接卡死。播放頁在落後數秒、追趕倍速 >1 時開聲也加重卡死。
- 播放頁 seek 進 GOP 中段：864p120 下 seek 後解碼器要啃相依幀，落後再生長、再 seek，延遲壓不下來。

## 解法 r86（r85 基底，kernel/DTB/MAC/watchdog 不變）

- 影像 duration 改錨定真實時間：累計時間軸 = 750 + 真實經過時間，burst 誤差自動抵銷；真空檔（>250 ms，斷 link）暫停時間軸，不插入多秒 sample。
- 音訊軌靜音補齊：第一幀與之後落後影像 >250 ms 時補靜音 AAC 幀對齊；音訊超前 >500 ms 直接丟，不拉同步。
- 播放頁：開聲音先跳 live edge、倍速回 1 再 unmute；落後 >2.5 秒持續 1 秒或 append 佇列 >2 MB 就重連（新 keyframe、空 buffer，延遲有界），不再 seek 進 GOP；追趕倍速上限靜音 1.05、有聲 1.0，不再降速；狀態列加佇列 KB。

## 檔案

- `cx10-install-lou-base-r86.exe` SHA-256 `af8d3568fe5c425be68696bae52b325093af1121bf29140f43be5591717b6d04`
- `cx10-install-lou-base-r86-en.exe`（English version）SHA-256 `368fa6d30633157d6ce42583bdb3f53d764972732d75c9230d442078a8eed762`
- `.fwu` 21,242,917 bytes，SHA-256 `9f4390dd7e48e6b4760bdae6b65f75669a886465123f233c077a3b3694fe1f4a`（分區餘裕 515,035）
- 原始碼：`tools/cx10-usb-stream-web/player.html`、`analysis/lou-base/make-lou-base-r86.py`、安裝器 `build-r86.sh`

## 驗證（host）

時間軸模擬舊 12.73 秒 vs 新 9.88 秒（真實 9.88 秒）；runtime aarch64 交叉建置成功且 squashfs 內含新播放頁；JS `node --check` 通過；打包斷言 r85 基底雜湊、watchdog 存在、CRC/分區上限通過；安裝器 go vet/test 中英 PASS。未實機確認。

## 測試步驟

1. 雙擊 r86 安裝器刷機，先接 PC 確認 USB 網路/串流正常。
2. 天空端連線有畫面、SYSTEM > USB 直播 ON（預設 OFF）、關其他播放器（單一 viewer）。
3. iPhone USB-C 直連，Safari 開 `http://192.168.3.1:8080/`，靜音看 1 分鐘：落後應維持約 1 秒內（偶爾 recovered 重連可接受）。
4. 點「點一下開聲音」：應跳到 live 並出聲不卡死；再看 1 分鐘。
5. 同時錄影再測一次；卡住截圖狀態列（含落後 ms、q KB、recovered 次數）；異常退 r85/r84/r67。

---

# lou-base r86: iPhone web player huge muted delay, freezes on unmute (candidate, not hardware-confirmed)

## Hardware report (r85 web player)

iPhone Safari web stream: huge delay while muted; tapping unmute freezes it outright.

## Cause assessment

- Video timeline ran fast: each fMP4 picture duration was the arrival interval clamped to [375, 4500] at 90 kHz. When pictures pop out of the ring in bursts (0 ms apart, then a gap), the clamp floor inflates the timeline beyond real time. Host simulation at 120 fps in bursts of 4: the old math turns 9.88 s of content into a 12.73 s timeline (+29%), so lag grows unbounded, matching the huge muted delay.
- Audio track offset: the audio timeline starts at 0 at the first AAC frame, but cmd43 audio starts after the first keyframe, so the audio track trails the video track by that offset. Muted playback hides it; unmuting makes Safari sync to an audio track that already ended before the playhead, and it freezes. Unmuting seconds behind live at catch-up rate >1 made it worse.
- Page seeking into a GOP: at 864p120 a seek makes the decoder churn dependent frames, lag regrows, seek again; delay never comes down.

## Fix r86 (r85 base, kernel/DTB/MAC/watchdog unchanged)

- Video durations anchored to real time: cumulative timeline = 750 + real elapsed, burst error cancels; a real gap (>250 ms, link loss) pauses the timeline instead of inserting a multi-second sample.
- Audio silence padding: pad silent AAC frames whenever audio trails video by >250 ms; drop audio running >500 ms ahead instead of letting it pull sync.
- Page: unmute jumps to the live edge at rate 1 first; lag >2.5 s sustained 1 s or append queue >2 MB reconnects (fresh keyframe, empty buffer, bounded delay) instead of seeking into a GOP; catch-up capped at 1.05 muted / 1.0 with sound, no slowdown; status line shows queue KB.

## Files

- `cx10-install-lou-base-r86.exe` SHA-256 `af8d3568fe5c425be68696bae52b325093af1121bf29140f43be5591717b6d04`
- `cx10-install-lou-base-r86-en.exe` (English version) SHA-256 `368fa6d30633157d6ce42583bdb3f53d764972732d75c9230d442078a8eed762`
- `.fwu` 21,242,917 bytes, SHA-256 `9f4390dd7e48e6b4760bdae6b65f75669a886465123f233c077a3b3694fe1f4a` (partition headroom 515,035)
- Source: `tools/cx10-usb-stream-web/player.html`, `analysis/lou-base/make-lou-base-r86.py`, installer `build-r86.sh`

## Verification (host)

Timeline simulation old 12.73 s vs new 9.88 s (real 9.88 s); runtime cross-built for aarch64 with the new page inside the squashfs; JS `node --check` passes; packaging asserts the r85 base hash, watchdog presence, CRC/partition limit; installer go vet/test pass in Chinese and English. Not hardware-confirmed.

## Test steps

1. Flash with the r86 installer; first confirm USB network/stream on PC.
2. Air unit linked with picture, SYSTEM > USB stream ON (default OFF), other players closed (single viewer).
3. iPhone direct USB-C, Safari to `http://192.168.3.1:8080/`, watch muted 1 minute: lag should stay around 1 s or less (occasional recovered reconnect is acceptable).
4. Tap unmute: should jump to live and play sound without freezing; watch another minute.
5. Repeat with simultaneous recording; screenshot the status line (lag ms, queue KB, recovered count) if it freezes; fall back to r85/r84/r67 on trouble.
