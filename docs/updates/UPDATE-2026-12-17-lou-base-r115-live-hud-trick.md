# lou-base r115：平板 HUD 技巧分數候選（2026-12-17）

需求：Android 平板直播 HUD 可用，但技巧分數（得分 popup、combo、
結算卡）沒繪製；眼鏡端把 trick 狀態送進 live HUD 封包，平板自己畫。

原因：`hud_v1` 不含 Trick Score 狀態。r113 已把 trick 狀態寫入
錄影 sidecar `trick.*`（事件時間存 age、封頂 15 秒）；live 封包
照同一模型擴充，平板用 age 在自己的播放時間軸重建事件時刻，
動畫相位與眼鏡一致，不必傳眼鏡 monotonic 時鐘。

改了什麼、為什麼改（r115，r114 基底，只換 runtime；kernel/DTB/MAC
與相簿 daemon/身分 PID 0115 不變）：

1. 封包 `CX10HUD1` version 2：header 維持 36 bytes，bytes 34–35
   （原 reserved）放 trick section 長度（u16 LE），flags bit3 =
   trick present，section 附在 clock 之後。為什麼不另開 PID/連線：
   同一 PTS 時間軸、同一單一 viewer 設計，約 10 Hz 多 ~100 bytes
   可忽略。
2. Trick section 欄位依序（little-endian）：u8 on、u8 flying、
   u8 summary、u8 new_best、u8 have_last、u8 stats_page、
   u8 combo_mult、u8 banked_mult、i32 score、i32 best、i32 tricks、
   i32 combo_n、i32 combo_points、i32 combo_ms、i32 combo_left_ms、
   i32 last_points、i32 last_kind、i32 last_turns、i32 last_dir、
   i32 last_age_ms（-1 無）、i32 banked_points、i32 banked_n、
   i32 score_before、i32 banked_age_ms（-1 無）、
   i32 summary_age_ms（-1 無）、i32 summary_for_ms、
   i32 ended_score、i32 ended_tricks、i32 ended_best_combo、
   u16 last_name_len + UTF-8、u16 best_trick_len + UTF-8。
   固定部 96 bytes + 兩字串（各截 128 bytes、UTF-8 邊界）。
   ages 封頂 15000，combo_left 夾在 0..combo_ms，mult 夾 u8。
   欄位全集仿 sidecar `trick.*`，多 stats_page（BF STATS 頁避讓）。
3. `live_hud.hpp` 新增 `dvr::LiveHudTrick`（鏡像 TrickState，
   header 不依賴 UI header、host test 可測）與 builder 可選參數；
   不傳 trick 時輸出 version 1、與 r113/r114 byte-identical。
   `ascent_main` 每 tick 傳 `model.backend.tricks` 全欄位，
   age 換算在 builder 內（可測），不在呼叫端。
4. 誠實註明相容性：Android v13 檢查
   `36+hud+grid+clock == 長度`，version 2 封包會被整包拒絕——
   影音照播、HUD 不繪製。技巧繪製需 Android v14 起；要用 v13
   就留在 r114 或更舊韌體。r115 每包都帶 trick section（含
   OFF 狀態），平板才能清掉舊分數、不會誤判舊韌體。

檔案：zip `cx10-r115-live-hud-trick.zip`（r115 中文安裝器 +
readme，不含 Android 檔）SHA-256
`09bb6b2f23f1974c867569874c8add0fb9221c3e3b5975bc3a11982cc73eecac`，
English installer 另放同資料夾；安裝器中 SHA-256
`80efe8fed4abf4ac189995008df77c26328331c21e690ef9d29d0c3a0a1d2f5d`，
English `01f10363f2ac8580ff180afb5cc8fbd16743c1fff49dd1b5a7b415733402f5d0`。
`.fwu` 21,618,052 bytes，SHA-256
`ceea8622076d94e22701f14095d9e0c6522228de58508e51dc3181d2dc0efd8a`，
分區餘裕 139,900（上限 21,757,952）。runtime 8,073,216 bytes，
SHA-256
`d58d6e11d97ac378fe78a5b4f144e43b2e9cb7e96e9dec6d22e3113367501154`。

驗證：host test（`ts_mux_host_test`）v1 不變 + v2 逐欄位
round-trip、ages 封頂/-1、combo_left/mult 夾值、中文名、
超長名 UTF-8 截斷、TS PID 0x102 封裝 PASS，ffprobe 認得
0x102 data stream；runtime 交叉建置成功（ninja 全過）；
打包斷言（r114 基底 hash/MAC/相簿身分/CRC/分區上限）通過；
安裝器 go vet/test 中英 PASS。未實機：平板技巧繪製、動畫相位、
v13 拒收行為、直播/相簿/PC 螢幕回歸。

測試步驟：

1. 解壓 zip，雙擊 `cx10-install-lou-base-r115.exe` 刷機，
   確認開機/按鍵/連線。
2. 平板開 Android v14，USB 直播連上，確認 HUD 繪製；
   HUD > 技巧分數 AUTO（或 ON 桌測），做翻滾/roll 連 combo，
   平板應出現得分 popup、combo 倍率/剩餘條，disarm 看結算卡
   （含 NEW BEST / 最佳技巧），與眼鏡畫面對照相位。
3. 技巧分數 OFF 時平板不應殘留舊分數；BF STATS 頁時結算卡避讓。
4. 回歸：USB 相簿、PC 螢幕、錄影各看一次；v13 平板預期
   影音可播但 HUD 不繪製（已知不相容，不是故障）。
5. 異常退 r114/r113/r112/r111/r102/r90/r67，log 傳回。

---

# lou-base r115: tablet HUD trick score candidate (2026-12-17) [English version]

Request: the Android tablet live HUD works but does not draw the
Trick Score popup/combo/flight card; send the trick state in the
live HUD packet so the tablet draws it.

Why: hud_v1 carries no Trick Score state. r113 already records it
in the sidecar trick.* fields (event ages, capped 15 s); the live
packet follows the same model, and the tablet rebuilds event times
on its playback timeline, so animation phase matches the goggles
without sending the goggles monotonic clock.

What changed and why (r115, r114 base, runtime only; kernel/DTB/MAC
and gallery daemon/identity PID 0115 unchanged):

1. CX10HUD1 version 2: header stays 36 bytes, bytes 34-35 (was
   reserved) carry the trick section length (u16 LE), flags bit3
   marks it present, section follows the clock text. Same PTS
   timeline and single-viewer design; ~100 extra bytes at ~10 Hz.
2. Trick section, in order (little-endian): u8 on, u8 flying,
   u8 summary, u8 new_best, u8 have_last, u8 stats_page,
   u8 combo_mult, u8 banked_mult, i32 score, i32 best, i32 tricks,
   i32 combo_n, i32 combo_points, i32 combo_ms, i32 combo_left_ms,
   i32 last_points, i32 last_kind, i32 last_turns, i32 last_dir,
   i32 last_age_ms (-1 none), i32 banked_points, i32 banked_n,
   i32 score_before, i32 banked_age_ms (-1), i32 summary_age_ms
   (-1), i32 summary_for_ms, i32 ended_score, i32 ended_tricks,
   i32 ended_best_combo, u16 last_name_len + UTF-8,
   u16 best_trick_len + UTF-8. Fixed part 96 bytes plus strings
   (each truncated to 128 bytes on a UTF-8 boundary). Ages capped
   at 15000, combo_left clamped to 0..combo_ms, mult clamped to u8.
   Field set mirrors sidecar trick.*, plus stats_page.
3. live_hud.hpp gains dvr::LiveHudTrick (a TrickState mirror, no UI
   header dependency, host-testable) and an optional builder
   argument; without it the packet is version 1, byte-identical to
   r113/r114. ascent_main passes model.backend.tricks each tick;
   age conversion lives in the builder where it is tested.
4. Compatibility, honestly: Android v13 checks
   36+hud+grid+clock == length, so it rejects every version 2
   packet whole; video/audio keep playing, the HUD does not draw.
   Trick drawing needs Android v14+; stay on r114 or older for v13.
   r115 always sends the section (including OFF) so the tablet can
   clear stale scores instead of guessing old firmware.

Files: cx10-r115-live-hud-trick.zip (r115 Chinese installer +
readme, no Android file) SHA-256
09bb6b2f23f1974c867569874c8add0fb9221c3e3b5975bc3a11982cc73eecac,
English installer beside it; installer SHA-256
80efe8fed4abf4ac189995008df77c26328331c21e690ef9d29d0c3a0a1d2f5d,
English 01f10363f2ac8580ff180afb5cc8fbd16743c1fff49dd1b5a7b415733402f5d0.
.fwu 21,618,052 bytes, SHA-256
ceea8622076d94e22701f14095d9e0c6522228de58508e51dc3181d2dc0efd8a,
headroom 139,900 (limit 21,757,952). Runtime 8,073,216 bytes,
SHA-256 d58d6e11d97ac378fe78a5b4f144e43b2e9cb7e96e9dec6d22e3113367501154.

Verification: host test round-trips every v2 field (age cap/-1,
combo_left/mult clamps, Chinese names, UTF-8 truncation, PID
0x102 muxing) and v1 unchanged; ffprobe sees the 0x102 data
stream; runtime cross-build passed; packaging assertions (r114
base hash/MAC/gallery identity/CRC/partition limit) passed;
installer go vet/test zh+en PASS. Not on hardware: tablet trick
drawing, animation phase, v13 rejection, live/gallery/PC
regression.

Test: flash r115; Android v14 tablet on USB live, Trick Score
AUTO (or ON on the bench), flips/rolls into a combo, check popup,
combo bar and the disarm flight card against the goggles; OFF
clears stale scores; gallery/PC screen/recording regression once.
v13 is expected to play video/audio with no HUD (known
incompatibility). Fall back r114/r113/r112/r111/r102/r90/r67.
[English version]
