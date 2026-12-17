# lou-base r116：USB 網路就緒閘門候選（2026-12-17）

原因（Dot 2026-12-17 23:08 指出）：r114 互鎖只在相簿 stop
程序回非 0 時拒開直播/PC，但 shell `stop()` 在
`restore_network` 後明確 `return 0`，usb0/DHCP 十秒未確認仍
告警後成功、清 marker 靠 S41 watchdog 補救。選單顯示 OFF
不等於 USB 網路真的恢復，「stop 失敗就拒絕」不涵蓋實際
網路復原失敗。

改了什麼、為什麼改（r116，r115 基底；kernel/DTB/MAC 與
相簿 daemon/身分 PID 0115 不變）：

1. 相簿腳本分離「已關／正在恢復／網路已就緒」：
   `restore_network` 回傳驗證結果並寫
   `/run/cx10-usb-gallery.netstate`
   （restoring/ready/failed/gallery）；最終閘門是完整 live
   檢查（marker 無、ffs 連結無、NCM+ACM 連結在、UDC bound、
   身分非相簿 PID、usb0 192.168.3.1/24、DHCP 存活），
   不只 usb0+DHCP。`stop()` 仍永遠回 0（r94 防困死，
   相簿永遠可退出），就緒與否看 netstate。
2. 新增 `cx10-usb-gallery net-ready`（即時重查、回 exit
   code）與 `net-ensure`（已就緒即時回 0；相簿已關但未
   就緒先修復一次含 10 秒重試再重查；相簿還開著直接
   拒絕）。
3. 互鎖 handler：開 USB 直播/PC 螢幕前先 stop 相簿（若
   開著），再跑 `net-ensure`；未就緒就拒開（提示
   "USB network still restoring; try again in a few
   seconds"），直播/PC 保持 OFF、相簿保持 OFF 不困死，
   watchdog 繼續恢復。相簿直接 OFF 的提示也區分
   「USB 相簿 OFF」與「USB 相簿 OFF (net restoring)」。

檔案：zip `cx10-r116-usb-net-ready.zip`（含 r116 中文安裝器
+ readme，不含 Android 檔）；安裝器中 SHA-256
`0eccc86c110e18323f56e092031b357011a7c156cd9473d933eb28a1f7d3a685`，
English `fd8a87b901904a99a1b9d8371554081a5884d90bdaad5874da7f771264f41d44`。
`.fwu` 21,615,203 bytes，SHA-256
`1d73e4b1f4660cdf0e6bac16c6dc281e5bc0b50db0b53e9fa0ef34b923b62d3a`，
分區餘裕 142,749。runtime SHA-256
`5174ae34cfd614d26451c5ac530091c3a613b882fffc4df23c1ee12f42664924`。

驗證：gallery 腳本 sh -n 通過；net_ready_check 主機測試
（gallery-on/gallery-identity/ncm-unlinked/dhcp-dead 判讀
正確）；runtime 交叉建置成功；打包斷言（r115 基底 hash/
MAC/相簿身分/CRC/分區上限）通過；安裝器 go vet/test 中英
PASS。未實機：就緒閘門三向切換、快速切換、OFF 實際恢復。

測試步驟：

1. 解壓 zip，雙擊 `cx10-install-lou-base-r116.exe` 刷機，
   確認開機/按鍵/連線（三項預設 OFF）。
2. 開 USB 相簿（總管/手機出現相簿）→ 直接開 USB 直播：
   相簿應自動 OFF、網路就緒後直播才 ON 且可連；若提示
   still restoring，直播保持 OFF，幾秒後再開應成功。
3. 相簿 ON → PC 螢幕同上；相簿手動 OFF 看提示是否區分
   net restoring；快速連續切換三項，選單永遠只有一項 ON。
4. OFF 恢復：直播 viewer 斷線可重連、PC OFF 面板回 FPV、
   相簿 OFF 後 SSH/直播可連。異常退 r115/r114/r113/r111，
   log 傳回（`/run/cx10-usb-gallery.log` 的 netstate/
   net-ensure 行）。

交代 Dot 檢查：netstate 三態與 stop 回 0 的分離、
net-ensure 修復路徑不會在相簿 ON 時誤跑、拒開時三項
設定狀態（直播/PC OFF、相簿 OFF 已保存）、快速切換與
反向切換、未實機不宣稱已修好。

---

# lou-base r116: USB network readiness gate candidate (2026-12-17) [English version]

Why (Dot, 2026-12-17 23:08): the r114 interlock only refused
live/PC when the gallery stop process returned nonzero, but
shell `stop()` explicitly returns 0 after `restore_network`
even when usb0/DHCP were not verified within 10 s, leaving the
S41 watchdog to finish. Menu OFF is not network readiness.

What changed and why (r116, r115 base; kernel/DTB/MAC and
gallery daemon/identity PID 0115 unchanged):

1. The gallery script separates closed / restoring / ready:
   `restore_network` returns its verified result and writes
   `/run/cx10-usb-gallery.netstate`
   (restoring/ready/failed/gallery); the final gate is the
   full live check (no marker, no ffs links, NCM+ACM linked,
   UDC bound, non-gallery identity, usb0 192.168.3.1/24, DHCP
   alive), not only usb0+DHCP. `stop()` still always returns
   0 (r94 anti-trap); readiness lives in netstate.
2. New `net-ready` (live re-check, exit code) and
   `net-ensure` (instant 0 when ready; one repair pass with
   the 10 s retry when gallery is off but not ready; refuses
   while gallery is on).
3. Interlock: turning USB live / PC screen ON stops gallery
   first, then runs `net-ensure`; not-ready refuses the
   turn-ON with live/PC left OFF and gallery left OFF (not
   trapped), watchdog finishing the restore. Direct gallery
   OFF also distinguishes "USB gallery OFF" from
   "(net restoring)" in its toast.

Files: `cx10-r116-usb-net-ready.zip` (r116 Chinese installer +
readme, no Android file); installer SHA-256
`0eccc86c110e18323f56e092031b357011a7c156cd9473d933eb28a1f7d3a685`,
English `fd8a87b901904a99a1b9d8371554081a5884d90bdaad5874da7f771264f41d44`.
`.fwu` 21,615,203 bytes, SHA-256
`1d73e4b1f4660cdf0e6bac16c6dc281e5bc0b50db0b53e9fa0ef34b923b62d3a`,
headroom 142,749. Runtime SHA-256
`5174ae34cfd614d26451c5ac530091c3a613b882fffc4df23c1ee12f42664924`.

Verification: script syntax and net_ready_check host tests
pass; runtime cross-build passed; packaging assertions (r115
base hash/MAC/gallery identity/CRC/partition limit) passed;
installer go vet/test zh+en PASS. Not on hardware yet.

Test: flash r116; gallery ON then live ON directly (gallery
auto-OFF, live only ON once network ready, or refused with
still-restoring and retry succeeds); same for PC screen;
manual gallery OFF toast; fast three-way switching; each OFF
restore. Fall back r115/r114/r113/r111, return the
netstate/net-ensure log lines.

For Dot to check: netstate vs stop-returns-0 separation,
net-ensure never repairing while gallery is on, refused
turn-ON leaving all three settings OFF, fast/reverse
switching, and no hardware claim beyond what was tested.
[English version]
