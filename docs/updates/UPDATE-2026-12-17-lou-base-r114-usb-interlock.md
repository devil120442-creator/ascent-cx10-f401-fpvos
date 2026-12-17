# lou-base r114：USB 直播 / PC 螢幕 / USB 相簿互鎖候選（2026-12-17）

需求：三項功能互鎖，開一個其他自動 OFF；並檢查 OFF 後是否恢復正常。
做完交代 Dot 全部檢查（見文末清單）。

原因：三項共用同一條 USB 連結。相簿 ON 時 gadget 從 USB 網路
（NCM+ACM）切成 MTP+MSC，直播與 PC 螢幕的 socket 沒了網路；
舊版相簿 ON 會拒絕（要先手動關直播/PC），而直播/PC 在相簿 ON
時開了只會靜靜等網路回來、相簿 OFF 後突然自己開始。直播與
PC 螢幕同時 ON 則搶頻寬與解碼路徑。

改了什麼、為什麼改（r114，r113 基底，只換 runtime；kernel/DTB/MAC
與相簿 daemon/身分 PID 0115 不變）：

1. 互鎖（`app/ascent_main.cpp` 選單 handler 合併三項）：任一項
   切 ON，先把其他兩項切 OFF（設定與執行狀態一起，選單即時
   反映），再開自己。相簿 ON 不再因直播/PC 拒絕，改自動關；
   錄影/播放中仍拒絕相簿（不中斷錄影）。直播/PC ON 時若相簿
   開著，先跑相簿 stop 恢復 USB 網路，stop 失敗就拒絕開啟
   （不假裝有網路）。
2. 開機互鎖：相簿維持 session-only（重開強制 OFF）；舊版留下的
   直播+PC 同時 ON，開機保留直播、關 PC 螢幕並 log。
3. OFF 恢復檢查（靜態審查，逐項）：
   - USB 直播 OFF：serve 迴圈退出（wake 50–200ms、send timeout
     2s 上限），viewer/ts_viewer 清除、ring 與音訊佇列清空、
     listener 關閉；主迴圈隨即送 sky cmd 43 en=0 停天空端麥克風
     （錄影中則由錄影維持）。不再 queue 圖片，radio 不受影響。
   - PC 螢幕 OFF：serve 迴圈 250ms poll 內退出，`select(false)`
     把面板還給 FPV、解碼路徑回 live，listener 關閉；拔線/idle
     10s 同路徑。解碼器啟動等待中（最長 5s）切 OFF 會等該次
     等待結束才還面板。
   - USB 相簿 OFF：stop 清 marker、殺 watcher 與雙 daemon、
     unbind、還原身分（serial/bcdDevice 讀回驗證、失敗保留
     備份）、重綁 NCM+ACM、soft reconnect、usb0 位址/DHCP
     重試 10s 驗證。未驗證成功仍回成功給選單（r94 防困死
     設計，Dot 已指出）：marker 已清，S41 watchdog 會繼續
     rebind 完成恢復，不會困在 MTP；log 有 WARN 可判讀。
   - 三項 OFF 後共同狀態：USB 網路 NCM+ACM、192.168.3.1、
     DHCP、SSH/串流埠可用，面板 FPV，無殘留 viewer/session。
4. 誠實註明：互鎖程式在平行建置時已編入 r113 runtime，r114
   runtime 與 r113 byte-identical（同 SHA-256）；r114 是把互鎖
   明確命名、文件化與打包，避免同名兩種內容。未實機確認。

檔案：zip `cx10-r114-usb-interlock.zip`（含 r114 中文安裝器 +
readme，不含 Android 檔）；安裝器中 SHA-256
`507d4ea6c47264da016d15529cc60a26e4759095f1b45e3ea7bac398e6dbc0be`，
English `097dbae03afd607b412a6c678bb5d90b45094e0370e6d6deba33a57127778a27`。
`.fwu` 21,617,445 bytes，SHA-256
`0a981375b153b2f6f80cc88e51d035f870b09e102a479a1b7e099b2eae04bd32`，
分區餘裕 140,507。runtime SHA-256
`ad560577be1d2dbe6e02681000607e9ce9182dbe5aa4c7461da3ab4b3ccd57e0`
（與 r113 相同）。

驗證：runtime 交叉建置成功（ninja 全過）、打包斷言（基底
hash/MAC/相簿身分/CRC/分區上限）通過、安裝器 go vet/test
中英 PASS。未實機：互鎖切換、OFF 恢復、三端回歸。

測試步驟：

1. 解壓 zip，雙擊 `cx10-install-lou-base-r114.exe` 刷機，
   確認開機/按鍵/連線（三項預設 OFF）。
2. 互鎖：開 USB 直播 → 開 PC 螢幕（直播應自動 OFF、選單
   顯示 OFF）→ 開 USB 相簿（PC 應自動 OFF、總管/手機出現
   相簿）→ 開 USB 直播（相簿應自動 OFF、USB 網路回來、
   直播可連）。每步看選單三項只有一項 ON。
3. OFF 恢復：直播 ON 連上 viewer 後切 OFF（viewer 斷線、
   再開可重連）；PC 螢幕 ON 有畫面切 OFF（面板回 FPV）；
   相簿 ON 切 OFF（USB 網路/SSH 回來）。錄影中開相簿應
   仍被拒絕。
4. 異常退 r113/r112/r111/r102/r90/r67，log 傳回
   （`/run/cx10-usb-gallery.log` 與眼鏡 log 的 interlock 行）。

交代 Dot 全部檢查清單：互鎖三向切換（直播→PC、PC→相簿、
相簿→直播，含設定持久化與選單反映）、相簿 stop 失敗時
直播/PC 拒絕開啟、錄影/播放中相簿仍拒絕、開機直播+PC
同 ON 只留直播、三項各自 OFF 恢復（listener/viewer/cmd43、
面板回 FPV、NCM+ACM/DHCP/watchdog）、r114 runtime 與 r113
同 hash 的說法、未實機項目不宣稱已修好。

---

# lou-base r114: USB live / PC screen / USB gallery interlock candidate (2026-12-17) [English version]

Request: the three features interlock (turning one ON turns the
others OFF), and check that OFF restores normal state. Dot to
check everything afterwards (checklist at the end).

Why: all three share the one USB link. Gallery ON switches the
gadget from USB network (NCM+ACM) to MTP+MSC, leaving live/PC
sockets with no network; the old build refused gallery over
live/PC, while live/PC turned ON during gallery would silently
wait and start by themselves when gallery went OFF. Live+PC
together contend for bandwidth and the decoder path.

What changed and why (r114, r113 base, runtime only; kernel/DTB/
MAC and gallery daemon/identity PID 0115 unchanged):

1. Interlock (merged menu handler in `app/ascent_main.cpp`):
   turning any one ON first turns the other two OFF (settings
   and runtime state together, menu reflects it at once).
   Gallery no longer refuses over live/PC; it switches them
   off. Recording/playback still refuses gallery. Live/PC ON
   while gallery is on runs gallery stop first to restore the
   USB network; if stop fails, the turn-ON is refused.
2. Boot interlock: gallery stays session-only; a persisted
   live+PC pair keeps live and drops PC screen, with a log line.
3. OFF restore audit (static, per feature): live OFF exits the
   serve loop (50-200 ms wake, 2 s send timeout cap), clears
   viewer/ts_viewer, drains ring/audio queue, closes the
   listener, and the main loop then sends sky cmd 43 en=0.
   PC screen OFF exits within its 250 ms poll, hands the panel
   back to FPV, closes the listener (cable pull / 10 s idle take
   the same path; OFF during the up-to-5 s decoder-start wait
   applies after that wait). Gallery OFF clears the marker,
   kills watcher and both daemons, unbinds, restores identity
   with readback, rebinds NCM+ACM, soft-reconnects and retries
   usb0/DHCP for 10 s; unverified restore still returns success
   to the menu (r94 anti-trap design, as Dot noted) with the
   marker cleared so the S41 watchdog finishes the restore and
   a WARN in the log. Common OFF state: USB network back,
   192.168.3.1, DHCP, SSH/stream ports usable, FPV panel, no
   leftover viewer/session.
4. Honest note: the interlock code was compiled into the r113
   runtime during the parallel build; the r114 runtime is
   byte-identical to r113 (same SHA-256). r114 names, documents
   and packages it explicitly. Not hardware-confirmed.

Files: `cx10-r114-usb-interlock.zip` (r114 Chinese installer +
readme, no Android file); installer SHA-256
`507d4ea6c47264da016d15529cc60a26e4759095f1b45e3ea7bac398e6dbc0be`,
English `097dbae03afd607b412a6c678bb5d90b45094e0370e6d6deba33a57127778a27`.
`.fwu` 21,617,445 bytes, SHA-256
`0a981375b153b2f6f80cc88e51d035f870b09e102a479a1b7e099b2eae04bd32`,
headroom 140,507. Runtime SHA-256
`ad560577be1d2dbe6e02681000607e9ce9182dbe5aa4c7461da3ab4b3ccd57e0`
(same as r113).

Verification: runtime cross-build (ninja) passed, packaging
assertions (base hash/MAC/gallery identity/CRC/partition limit)
passed, installer go vet/test zh+en PASS. Not on hardware:
interlock switching, OFF restore, three-host regression.

Test steps: flash r114; cycle live -> PC screen -> gallery ->
live, checking only one menu row is ON each time and the USB
network returns after gallery; then each OFF restore (viewer
disconnect/reconnect, panel back to FPV, network/SSH back);
gallery during recording must still refuse. Fall back
r113/r112/r111/r102/r90/r67 and return logs.

For Dot to check everything: three-way interlock switching
(incl. persisted settings and menu reflection), live/PC refused
when gallery stop fails, gallery still refused while recording/
playing, boot live+PC keeps live only, each OFF restore
(listener/viewer/cmd43, panel to FPV, NCM+ACM/DHCP/watchdog),
the r114==r113 runtime hash claim, and no hardware claim beyond
what was tested. [English version]
