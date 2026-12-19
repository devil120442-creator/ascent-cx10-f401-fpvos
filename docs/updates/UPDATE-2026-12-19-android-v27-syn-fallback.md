# Android v27 — SYN 相容降級 + 顯示路徑診斷 / SYN compatibility fallback + display-path diag

候選版，未實機確認。Candidate, not hardware-confirmed.

## 原因 / Why
- v25（MSS only）曾連上 8081 並送 91KB，但眼鏡完全沒畫面；v26 加 Window Scale 選項後 SYN 永遠無回應（rx=1 只有 ARP），三次握手皆失敗，session 清理後仍失敗，SYN 選項相容嫌疑上升。
- 眼鏡 pc_screen 是標準 Linux socket（listen backlog 1、單 sender、idle 10 秒）；顯示條件：收到 keyframe AU 且 VPS/SPS/PPS 齊全才切解碼器，ready 等待期間不 recv（window 會關閉，已送停在約 91KB 與此吻合），5 秒未 ready 判 dead 結束 session。

## v27 改了什麼 / Changes
- SYN 三段降級：mss+wscale（約 3 秒）→ mss-only（v25 已證可連）→ no-options；每段換 local port + ISN，逃離舊 TIME_WAIT/半開 incarnation。
- 診斷：狀態行顯示 synMode/localPort/lastPeerTcp（flags/seq/ack/ackDelta/win/opts hex）；推流行顯示 key 幀數、firstKey 大小、編碼器輸出格式全文。
- versionCode 27。

## 測試 / Test
1. 裝 v27，眼鏡 PC 螢幕 ON（USB 直播/相簿 OFF），按大按鈕允許擷取。
2. 看 synMode 在哪段連上；推流後眼鏡是否有畫面。
3. 失敗複製 log：lastPeerTcp=none 且三段皆失敗＝服務未 ON/上一 session 未結束，PC 螢幕 OFF/ON 再試；有 lastPeerTcp 看 flags/ackDelta。
4. 連上但沒畫面：看 key/firstKey/fmt 行，判讀解碼器是否拒絕參數。
