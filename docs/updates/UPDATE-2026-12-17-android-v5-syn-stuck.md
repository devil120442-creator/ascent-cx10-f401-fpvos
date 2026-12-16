# Android 直播 app v5：修 v4 卡 SYN、畫面破圖（Pad 5）

2026-12-17 00:05 使用者實機截圖：Pad 5 app v4 狀態列
「NCM 連線中：SYN（ARP 已回應）」，畫面是破圖的殘幀，
`NTB in/out=16384/1073741824`。

## 原因（研判，未實機證實）

ARP 有回應證明 USB 枚舉、NCM 介面、L2/L3 都通；卡在 SYN
表示眼鏡沒有回 SYN-ACK。v4 新增「等 keyframe 超過 1.5 秒
自動重連」，但每次連線都用固定 local port 40000、同一
4-tuple（192.168.3.210:40000 → 192.168.3.1:8080）。上一條
連線在眼鏡端尚未消失（ESTABLISHED 殘留或 TIME_WAIT）時，
新 SYN 會被 Linux 以 challenge ACK 回應並丟棄；舊版
`TcpClient` 在 SYN 階段只認 SYN-ACK、忽略其他 ACK，於是
每秒重送同一個 SYN、10 次後斷開、外層重連再用同一 port
重演，永遠卡在 SYN。畫面破圖是上一 session 解碼器留下的
殘幀（surface 未清），不是新串流的畫面。

另外 `NTB out=1073741824` 是顯示 bug：`ntb_parameters`
的 `dwNtbOutMaxSize` 在 offset 16（前面有 reserved u16），
v4 讀 offset 14，把 reserved 與低半字拼成 0x40000000。

## 解法 v5（versionCode 5，覆蓋安裝 v4）

- 每條連線輪替 ephemeral local port（40000–59999），重連
  不再重用上一條 4-tuple。
- `TcpClient` SYN 階段收到非 SYN-ACK 的 ACK（challenge
  ACK）：依 RFC 793 回 RST（seq = 對方 ACK 欄位）清掉眼鏡
  端舊 socket，換新 ISN 立刻重送 SYN；收到舊 ISN 的 stale
  RST 不再誤判關閉。
- 每個 session 開始先清 surface 為黑，不再顯示上一
  session 的破圖殘幀。
- NTB 參數 offset 修正（outMax 讀 offset 16），狀態列
  顯示 port / synRetry / rx 幀數，再卡可截圖判讀。

## 檔案

- `cx10-usb-stream-android-v5.apk`（37,291 bytes，SHA-256
  `6f980ed9f704532f89d17baedb43425209014f68d6cf077b4f13f076160765d6`，
  debug 簽名，公開庫未附 APK，比照慣例）

## 驗證

- Host：`NcmTcpTest` 新增 challenge ACK 恢復（RST seq=ack、
  換 ISN 重送 SYN、新 ISN 建立連線）與 stale RST 忽略，
  全 PASS；AnnexB / TsAudio 測試 PASS；APK 簽名驗證與
  badging（versionCode 5）通過。
- 未實機確認：Pad 5 是否恢復出畫有聲、重連/重插恢復、
  長時間穩定性。若仍卡 SYN，截圖狀態列（port/synRetry/rx
  與 NTB in/out）回報；同時確認 SYSTEM > USB 直播 ON、
  單一 viewer（關 PC/iPhone 播放器）。

## 測試步驟

1. APK 傳 Pad 5 覆蓋安裝 v5（不必刪 v4）。
2. 眼鏡 r85/r84/r83、天空端連線有畫面（Lite+ 有麥克風）、
   SYSTEM > USB 直播 ON（預設 OFF）。
3. 關 PC/iPhone 播放器（單一 viewer）。
4. USB-C 資料線直連 Pad 5，開 app 允許 USB 權限，看
   至少 1 分鐘；再拔線等 5 秒重插，預期自動恢復畫面。
5. 預期狀態列「直播中」+ fps 持續 + 聲音正常；異常截圖
   狀態列回報，退回 v2（無聲但畫面正常）。

---

# Android viewer v5: fix v4 stuck in SYN with a mosaic frame (Pad 5)

User screenshot 2026-12-17 00:05: Pad 5 app v4 status
"NCM connecting: SYN (ARP answered)", picture a broken stale
frame, `NTB in/out=16384/1073741824`.

## Cause (assessed, not hardware-proven)

ARP answering proves USB enumeration, the NCM interfaces and
L2/L3 are fine; stuck in SYN means no SYN-ACK came back. v4
added reconnect-after-1.5s-keyframe-wait, but every connection
reused local port 40000, i.e. the same 4-tuple. While the
previous socket still exists on the goggles (lingering
ESTABLISHED or TIME_WAIT), Linux answers a new SYN for that
tuple with a challenge ACK and drops it; the old `TcpClient`
ignored any non-SYN-ACK in SYN state, so it retransmitted the
same SYN, gave up after 10 retries, and the outer loop
reconnected on the same port forever. The mosaic is the
previous session's leftover decoder frame (surface never
cleared), not new stream video. Separately,
`NTB out=1073741824` was a display bug: `dwNtbOutMaxSize`
sits at offset 16 in `ntb_parameters` (after a reserved u16);
v4 read offset 14.

## Fix v5 (versionCode 5, installs over v4)

- Rotate the ephemeral local port per connection
  (40000-59999); a reconnect never reuses the old 4-tuple.
- In SYN state, answer a challenge ACK with RST (seq = its
  ACK field, RFC 793) to clear the goggles' old socket, then
  retry SYN immediately with a fresh ISN; ignore stale RSTs
  for old ISNs instead of closing.
- Clear the surface to black at each session start.
- Fix the NTB parameter offset; status line now shows
  port / synRetry / rx frames for diagnosis.

## Verification

Host: new `NcmTcpTest` cases (challenge-ACK recovery, stale
RST ignored) pass, AnnexB / TsAudio tests pass, APK
signature and badging (versionCode 5) verified. Not yet
hardware-confirmed on the Pad 5.

Test: install v5 over v4, goggles r85/r84/r83 with USB live
ON, single viewer, USB-C direct to the Pad 5, allow USB
permission, watch at least a minute, then unplug/replug and
expect automatic recovery; screenshot the status line if it
still sticks in SYN. Fallback is v2 (video, no audio).
