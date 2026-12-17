# lou-base r117：USB 直播選項 rollback 修復候選（2026-12-17）

原因（使用者 2026-12-17 23:40 回報「Usb直播選項會
rollback」）：r116 對每一次開 USB 直播/PC 螢幕都跑
`net-ensure` 網路就緒閘門，任一檢查不過（DHCP pid、usb0
位址時機、S41 watchdog 重綁競態）就丟例外、選項 rollback
OFF——即使相簿從沒開過、該狀態下 r116 前直播本來就能開。
閘門本意只該擋「相簿 OFF 後網路還沒恢復」這一種情況。

改了什麼、為什麼改（r117，r116 基底；kernel/DTB/MAC 與
相簿 daemon/身分 PID 0115 不變）：

1. 互鎖 handler 只在相簿曾開、或相簿恢復未完成
   （netstate = restoring/failed/gallery）時才跑
   `net-ensure` 閘門；其他情況直播/PC 照 r116 前行為直接
   開，host 出現時再綁。Dot 23:08 的缺口（相簿 OFF 不等於
   網路恢復）仍被擋，正常路徑不再被無關檢查 rollback。
2. `net-ensure` 輕量修復：只缺 usb0 位址/DHCP 時原地修
   （位址+link+重啟 udhcpd，5 秒重查），不拆 gadget、不與
   S41 watchdog 競態；gadget 結構錯誤（ffs 連結/身分/連結
   缺失）才走完整 restore。restore 最終檢查若只剩位址/DHCP
   滑掉也先輕量修復一次再判失敗。
3. 判定收緊（Dot 23:22）：身分須讀回核准的恢復值
   `0x0104`，空值/其他值不再過；DHCP 須為活著的 udhcpd
   程序（pidfile 程序 cmdline 查核或 pidof），不只 pid 活著。
4. 拒開原因寫 `/run/cx10-usb-gallery.netreason`，選單提示
   附原因（如 dhcp-dead），不再只有 still restoring。

檔案：zip `cx10-r117-usb-live-rollback.zip`（23,655,555
bytes，SHA-256
`973d57ad7d88f312526a6acfb14e7c8f09f00e3e4c24589df563f53cac561b44`，
含 r117 中文安裝器 + readme，不含 Android 檔；寫入 DUMP
回報 quarantined:true、大小已驗證，請確認資料夾看得到）；
安裝器中 SHA-256
`b71b7862a14ae7f839606ab528ec76e7050a41ddf7c4e4c4bcf582c44467a9b8`，
English
`d856577b7c101d3fa388c68b763b7e11baa22f9af3bc17f6ff25197d7aeeaeb1`。
`.fwu` 21,620,878 bytes，SHA-256
`fe0999cee109691abecc1c60e36e2f53a46b95de2de2c56da8f71a26155651df`，
分區餘裕 137,074。runtime SHA-256
`cd7cd544728cd8aaeface0b5a14b2c3e08f5fd64e16d48ae761a93f2854b836d`。

驗證：gallery 腳本 sh -n 通過；net_ready_check 主機測試
（ready 通過、identity-0x0115/identity-empty/dhcp-dead/
acm-unlinked 正確拒絕）；runtime 交叉建置成功；打包斷言
（r116 基底 hash/MAC/相簿身分/CRC/分區上限）通過；安裝器
go vet/test 中英 PASS。未實機：rollback 是否消失、互鎖三向、
OFF 恢復。

測試步驟：

1. 解壓 zip，雙擊 `cx10-install-lou-base-r117.exe` 刷機，
   確認開機/按鍵/連線（三項預設 OFF）。
2. 直接開 USB 直播：應保持 ON 不 rollback，PC/Android
   連上看畫面聲音至少 2 分鐘。
3. 開 USB 相簿（總管/手機出現相簿）→ 直接開 USB 直播：
   相簿自動 OFF、網路就緒後直播 ON 且可連；若拒開，提示
   應附原因，幾秒後再開應成功。相簿 → PC 螢幕同上。
4. 快速連續切換三項，選單永遠只有一項 ON；各 OFF 恢復
   （viewer 斷線可重連、PC OFF 面板回 FPV、相簿 OFF 後
   SSH/直播可連）。異常退 r116/r115/r114/r113/r111，log
   傳回（`/run/cx10-usb-gallery.log` 的 netstate/
   net-ensure/netreason 行）。

交代 Dot 檢查：閘門條件（was_on 或 netstate
restoring/failed/gallery）是否漏掉相簿手動 OFF 後恢復失敗
再開直播的路徑、輕量修復不拆 gadget 是否足以涵蓋
watchdog 競態、身分只接受 0x0104 是否會誤擋合法恢復值、
DHCP cmdline/pidof 判定、拒開時三項設定狀態、未實機不
宣稱已修好。

---

# lou-base r117: USB live option rollback fix candidate (2026-12-17) [English version]

Why (user, 2026-12-17 23:40: "the USB live option rolls
back"): r116 ran the `net-ensure` readiness gate on every USB
live / PC screen turn-ON, so any single check failing (DHCP
pid, usb0 address timing, S41 watchdog rebind race) threw and
rolled the option back OFF, even when gallery had never been
on and live worked in that state before r116. The gate only
needs to cover "gallery OFF but network not yet restored".

What changed and why (r117, r116 base; kernel/DTB/MAC and
gallery daemon/identity PID 0115 unchanged):

1. The interlock handler only gates on `net-ensure` when
   gallery was on or its restore is pending (netstate
   restoring/failed/gallery); otherwise live/PC open as before
   r116 and bind when the host appears. Dot's 23:08 gap stays
   covered without unrelated checks rolling back the option.
2. Light repair in `net-ensure`: address/DHCP-only failures
   are fixed in place (address + link + udhcpd restart, 5 s
   re-check) with no gadget teardown and no watchdog race;
   the full restore runs only when the gadget structure is
   wrong. Restore's final check also light-repairs once
   before failing on address/DHCP alone.
3. Tighter checks (Dot 23:22): identity must read back the
   approved restore PID `0x0104` (empty/other values fail);
   DHCP must be a live udhcpd process (pidfile cmdline or
   pidof), not just a live pid.
4. Refusal reason written to
   `/run/cx10-usb-gallery.netreason` and shown in the menu
   toast (e.g. dhcp-dead), not just "still restoring".

Files: `cx10-r117-usb-live-rollback.zip` (23,655,555 bytes,
SHA-256
`973d57ad7d88f312526a6acfb14e7c8f09f00e3e4c24589df563f53cac561b44`,
r117 Chinese installer + readme, no Android file; DUMP write
reported quarantined:true with size verified, please confirm
the zip is visible); installer SHA-256
`b71b7862a14ae7f839606ab528ec76e7050a41ddf7c4e4c4bcf582c44467a9b8`,
English
`d856577b7c101d3fa388c68b763b7e11baa22f9af3bc17f6ff25197d7aeeaeb1`.
`.fwu` 21,620,878 bytes, SHA-256
`fe0999cee109691abecc1c60e36e2f53a46b95de2de2c56da8f71a26155651df`,
headroom 137,074. Runtime SHA-256
`cd7cd544728cd8aaeface0b5a14b2c3e08f5fd64e16d48ae761a93f2854b836d`.

Verification: script syntax and net_ready_check host tests
pass (ready passes; identity-0x0115/identity-empty/
dhcp-dead/acm-unlinked refused); runtime cross-build passed;
packaging assertions (r116 base hash/MAC/gallery
identity/CRC/partition limit) passed; installer go vet/test
zh+en PASS. Not on hardware yet.

Test: flash r117; turn USB live ON directly (must stay ON,
no rollback, PC/Android picture+sound 2 min); gallery ON
then live ON directly (gallery auto-OFF, live ON once
network ready, or refused with a named reason and retry
succeeds); same for PC screen; fast three-way switching;
each OFF restore. Fall back r116/r115/r114/r113/r111, return
the netstate/net-ensure/netreason log lines.

For Dot to check: whether the gate condition (was_on or
netstate restoring/failed/gallery) misses manual gallery OFF
with failed restore then live ON, whether light repair
covers the watchdog race, whether identity==0x0104 can
false-refuse a legitimate restore, the DHCP cmdline/pidof
check, refused turn-ON settings state, and no hardware claim
beyond what was tested.
[English version]
