# lou-base r85：USB 重插乙太網路不回來 + 網頁直播約 10 秒卡住（候選，未實機確認）

## 實機回報（r84）

1. iPhone 重插後乙太網路一樣沒有回來（Pad 5 診斷亦同，眼鏡重開機後才有）。
2. 網頁版有畫面有聲音，但直播約 10 秒後卡住；截圖狀態列：6.8 Mbps、落後 live 約 4446 ms、1536x864、有聲、CATCHING UP，ManagedMediaSource。

## 原因研判

- 重插：兩平台共用眼鏡端，第一次插可枚舉、重插後裝置消失、重開眼鏡才恢復，指向 gadget 斷線後未重新枚舉（configfs 仍綁 UDC），不是 503 名額、不是 DHCP、不是 app 判準。
- 網頁卡住：r84 播放頁落後 >4.35 秒才 seek、追趕倍速 1.25，截圖落後 4.4 秒正卡在門檻邊；眼鏡端 fMP4 每張畫面一個 moof（864p120 即 120 fragment/秒）加每音訊幀一個，Safari MSE append/解析負擔高，緩衝保留 15 秒亦偏大。落後持續長大符合播放端跟不上/時間軸累積，非串流中斷（碼率仍 6.8 Mbps）。

## 解法 r85（r84 基底，kernel/DTB/MAC 不變）

- 新增 `S41cx10-usb-watch` watchdog：主機曾 configured 後 carrier 遺失 ≥4 秒，軟斷開並重綁 configfs gadget（`UDC` 清空再寫 `8000000.usb`）強制重新枚舉，carrier 未回每約 8 秒重試；carrier=1 永不觸碰，第一次插之前不動作；重綁後重設 usb0 位址/up，udhcpd 死了會重啟。log 在 `/run/cx10-usb-watch.log`。若仍不回來，故障在 configfs 之下（DWC2/VBUS），下一步是驅動層 reset，不是再加 rebind。
- 網頁播放頁：落後 >1.5 秒直接 seek live edge、追趕倍速上限 1.1、播放頭凍結 watchdog（2 秒 seek、4 秒重連）、緩衝修剪保留約 6 秒；狀態列新增 seek 次數、readyState、decoded/dropped 幀數供判讀。
- 眼鏡端 fMP4 fragment 改約 100 ms 批次 flush（延遲 +≤100 ms，MSE append 次數降約 12 倍）；`/stream.ts`、`/stream.h265` 不變。

## 檔案

- `cx10-install-lou-base-r85.exe` SHA-256 `aebdb724f198c46427b7dbc3048f26ca21b10c14502203f6201c0edfc5c8d750`
- `cx10-install-lou-base-r85-en.exe`（English version）SHA-256 `28b30c987c3b301811f40527e176de231e3536f7b235873720c97be6d4643397`
- `.fwu` 21,243,757 bytes，SHA-256 `8c84cd383b6ae06414054aa07ac93686f304aba264e705d83aebcc995e9360cf`（分區餘裕 514,195）
- 原始碼：`upstream-integration/cx10-usb-watch-src/S41cx10-usb-watch`、`upstream-integration/cx10-usb-stream-web-src/player.html`、`analysis/lou-base/make-lou-base-r85.py`

## 驗證（host）

runtime aarch64 交叉建置成功；JS `node --check` 通過；watchdog `sh -n` 通過；打包斷言 r84 基底雜湊、watchdog 入 rootfs（0755）、CRC/分區上限通過；安裝器 go vet/test 中英 PASS。未實機確認。

## 測試步驟

1. 雙擊 r85 安裝器刷機，先接 PC 確認 USB 網路/串流正常。
2. 重插測試：iPhone 直連確認乙太網路出現後拔線，等 5 秒再插回，預期約 10 秒內乙太網路自動回來（不用重開眼鏡）；重複拔插兩次。Pad 5 同樣測診斷 app 是否重新看到裝置。
3. 網頁測試：天空端連線有畫面、SYSTEM > USB 直播 ON（預設 OFF）、關其他播放器（單一 viewer），iPhone Safari 開 `http://192.168.3.1:8080/`，連續看至少 2 分鐘，落後應維持約 1 秒內、seek 次數偶爾增加可接受；卡住截圖狀態列（含 decoded/dropped）。
4. 同時錄影再測一次；異常退 r84/r83/r67。

---

# lou-base r85: USB Ethernet does not return after replug + web player freezes ~10 s in (candidate, not hardware-confirmed)

## Hardware report (r84)

1. After replugging, iPhone Ethernet still does not come back (same on the Pad 5 diagnostic; only a goggles reboot restores it).
2. The web player has picture and sound but freezes about 10 s in; screenshot status: 6.8 Mbps, ~4446 ms behind live, 1536x864, sound on, CATCHING UP, ManagedMediaSource.

## Cause assessment

- Replug: both platforms share the goggles side; first plug enumerates, replug loses the device, reboot restores it. That points at the gadget not re-enumerating after disconnect (configfs stays bound to the UDC), not the 503 viewer slot, DHCP, or app detection.
- Web freeze: the r84 page only sought at lag >4.35 s with 1.25x catch-up, and the screenshot sits right at that threshold (4.4 s); the goggles emitted one fMP4 moof per picture (120 fragments/s at 864p120) plus one per audio frame, a heavy MSE append/parse load for Safari, with 15 s of retained buffer. Growing lag with bitrate still 6.8 Mbps fits the player falling behind, not a stream outage.

## Fix r85 (r84 base, kernel/DTB/MAC unchanged)

- New `S41cx10-usb-watch` watchdog: after a host has configured once and carrier is lost for >=4 s, soft-disconnect and rebind the configfs gadget (clear `UDC`, write `8000000.usb` again) to force re-enumeration, retrying every ~8 s while carrier stays 0; never touches the gadget while carrier=1 and does nothing before the first host. Restores the usb0 address/link and restarts udhcpd if it died. Log at `/run/cx10-usb-watch.log`. If Ethernet still does not return, the fault is below configfs (DWC2/VBUS) and the next step is a driver-level reset, not more rebinds.
- Web player: seek to the live edge at lag >1.5 s, catch-up rate capped at 1.1, frozen-playhead watchdog (seek at 2 s, reconnect at 4 s), buffer trim keeps ~6 s; status line now shows seek count, readyState and decoded/dropped frames for diagnosis.
- Goggles fMP4 fragments batched to ~100 ms flushes (<=100 ms added latency, ~12x fewer MSE appends); `/stream.ts` and `/stream.h265` unchanged.

## Files

- `cx10-install-lou-base-r85.exe` SHA-256 `aebdb724f198c46427b7dbc3048f26ca21b10c14502203f6201c0edfc5c8d750`
- `cx10-install-lou-base-r85-en.exe` (English version) SHA-256 `28b30c987c3b301811f40527e176de231e3536f7b235873720c97be6d4643397`
- `.fwu` 21,243,757 bytes, SHA-256 `8c84cd383b6ae06414054aa07ac93686f304aba264e705d83aebcc995e9360cf` (partition headroom 514,195)
- Source: `upstream-integration/cx10-usb-watch-src/S41cx10-usb-watch`, `upstream-integration/cx10-usb-stream-web-src/player.html`, `analysis/lou-base/make-lou-base-r85.py`

## Verification (host)

Runtime cross-built for aarch64; JS `node --check` passes; watchdog `sh -n` passes; packaging asserts the r84 base hash, watchdog present in rootfs (0755), CRC/partition limit; installer go vet/test pass in Chinese and English. Not hardware-confirmed.

## Test steps

1. Flash with the r85 installer; first confirm USB network/stream on PC.
2. Replug test: connect iPhone, confirm Ethernet appears, unplug, wait 5 s, replug; Ethernet should return within ~10 s without rebooting the goggles. Repeat twice. Same on Pad 5 with the diagnostic app.
3. Web test: air unit linked with picture, SYSTEM > USB stream ON (default OFF), other players closed (single viewer), open `http://192.168.3.1:8080/` in iPhone Safari for at least 2 minutes; lag should stay around 1 s or less, occasional seek-count increments are acceptable. Screenshot the status line (including decoded/dropped) if it freezes.
4. Repeat with simultaneous recording; fall back to r84/r83/r67 on trouble.
