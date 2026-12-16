# Pad 5 直播改走 app 講 NCM（Android v2，2026-12-16）

## 結論

使用者選定方案 C：Android app 自己講 CDC-NCM，繞過 Pad 5 系統
乙太網路，不改眼鏡韌體。Android 直播 app v2 候選完成
（`cx10-usb-stream-android-v2.apk`，29,099 bytes，SHA-256
`bdc93208f24e96ca069554e6c84db51e767d4e8f771bcfb9423b9b35b7a5ac58`，
debug 簽名，versionCode 2 覆蓋安裝舊版），host 測試全過、
簽名驗證通過，**未實機確認**。

## 原因（為什麼走這條）

- Pad 5 診斷 APK 實機報告（2026-12-16 22:52）：枚舉正常，
  CX10 `1d6b:0104`、NCM control/data（alt 1 bulk 81/01）介面齊全，
  但 kernel 沒建任何 usb/eth 網路介面，
  判讀 `ENUM_OK_NCM_NO_NET_IFACE`。r81 改 MAC 已實證無效
  （cdc_ncm 的 FLAG_ETHER 是 kernel 5.14 才有，Pad 5 是
  4.14 世代）。枚舉層沒問題，缺的是 host 驅動/系統接管，
  所以 app 用 USB host API 直接 claim 介面自己講協定，
  完全不需要 kernel 驅動與 EthernetTracker。
- ECM kernel 方案（A）仍保留為日後選項；app 方案不碰韌體、
  無顯示色偏與救援路徑風險，先看到 Pad 畫面再說。

## 解法（v2 做了什麼）

- 路徑選擇：系統乙太網路若有 192.168.3.x 位址就走原本 socket
  路徑（其他 Android 機型低 CPU）；否則走 USB NCM 直連。
  其他網段的乙太網路不會誤抓串流。
- USB：找 `1d6b:0104`、請求權限（對話框點允許）、force claim
  NCM control 與 data alt 1 介面、切 alt setting 1；
  class request 做 GET_NTB_PARAMETERS（結果顯示在狀態列）、
  SET_NTB_FORMAT=NTB16、SET_CRC_MODE=無 CRC、
  SET_ETHERNET_PACKET_FILTER、SET_NTB_INPUT_SIZE=16384，
  各自 best-effort 並記錄，f_ncm 預設值本來就相符。
  結束時切回 alt 0 重置 NCM sequence、release、close，
  重插/重連從乾淨狀態開始；插拔事件自動重連。
- NTB16（`Ncm.java`）：TX 一 datagram 一 NTB；RX 解析完整
  NDP chain、多 datagram、padding（只認 wBlockLength）、
  CRC 簽名容忍；畸形 NTB 整包丟棄、下一包自行 resync，
  錯誤計數顯示在狀態列。
- 最小 TCP client（`TcpClient.java`）：ARP（靜態
  192.168.3.210，避開眼鏡 DHCP 池 .200-.209 不撞 lease；
  ARP 無回應 3 秒後用 rootfs 已知 gadget MAC 試 SYN，
  同時持續回答眼鏡的 ARP 請求）、IPv4、TCP
  （SYN/GET 重傳、delayed ACK、gap dup ACK 等對端重傳、
  RST/FIN 判讀、閒置 keepalive 探測、64KiB window）。
  payload 同步交付解碼器，window 永遠誠實不積延遲。
- 解碼共用：HTTP header 增量解析、Annex-B、MediaCodec
  低延遲、只呈現最新幀；丟掉 AU 後等下一個 keyframe
  才再餵（修 Dot 指出的相依幀破圖），不再餵相依幀。
- 狀態列分段判讀：找不到 CX10（列目前 USB 裝置 VID:PID）／
  等權限／NCM 連線中 ARP/SYN／TCP 已連等 keyframe／
  直播中解析度 Mbps AU fps 顯示 fps 丟棄；503 明說
  單一 viewer 被佔。

## 驗證

- Host：Annex-B 解析器測試全過；新增 `NcmTcpTest` 全過
  （NTB 往返、padding、多 datagram、畸形拒絕；
  ARP→SYN→GET→資料→ACK、gap dup ACK 與重傳填補、
  純重傳不重複交付、FIN/RST、ARP/SYN/GET 重傳、
  IP checksum）。建置腳本先跑兩組 host 測試才打包。
- APK 簽名驗證與 badging（com.cx10.usbstream v2.0）通過。
- 未驗證：Pad 5 實機權限對話框與 claim 行為、bulk 吞吐
  （同步 bulkTransfer 每 NTB 一次，26 Mbps 約 2,200 次/秒，
  若不夠再改 UsbRequest queue）、實機延遲與丟幀、
  重插重連、長時間穩定性。無 HUD、無聲音、單一 viewer。

## 測試步驟

1. `cx10-usb-stream-android-v2.apk` 傳到 Pad 5 覆蓋安裝
   （同簽名，不必刪舊版）。
2. 眼鏡 r81（r80 亦可）：天空端連線有畫面、
   SYSTEM > USB 直播 ON（預設 OFF）。
3. 關掉 PC/iPhone 播放器（單一 viewer，佔住回 503）。
4. USB-C 資料線直連 Pad 5，開 app，USB 權限對話框點允許。
5. 看狀態列：預期「NCM 連線中」→「TCP 已連上」→
   「直播中」+ 解析度/Mbps/fps；揮手對照延遲。
6. 回報狀態列文字（卡住時整段截圖，含 NTB in/out 與
   錯誤計數）；再測拔線重插是否自動恢復。

---

# Pad 5 stream via app-spoken NCM (Android v2, 2026-12-16)

The user picked option C: the Android app speaks CDC-NCM itself
over the USB host API, bypassing the Pad 5 system Ethernet path,
with no goggles firmware change. Android viewer v2 candidate
(`cx10-usb-stream-android-v2.apk`, 29,099 bytes, SHA-256
`bdc93208f24e96ca069554e6c84db51e767d4e8f771bcfb9423b9b35b7a5ac58`,
debug-signed, versionCode 2 installs over v1); host tests and
signature verification pass, not device-verified.

Why: the Pad 5 diagnostic report (2026-12-16 22:52) proved
enumeration is fine (CX10 `1d6b:0104`, NCM control/data alt-1 bulk
81/01 present) but the kernel creates no usb/eth interface
(`ENUM_OK_NCM_NO_NET_IFACE`); the r81 MAC change was already
proven ineffective on this 4.14-generation kernel (cdc_ncm gained
FLAG_ETHER in 5.14). The ECM-kernel option remains available
later; the app path touches no firmware and risks no display
garble or rescue-path loss.

What v2 does: system-Ethernet socket path only when an Ethernet
network actually has a 192.168.3.x address, otherwise USB NCM
direct. It finds `1d6b:0104`, requests USB permission, force-claims
the NCM control and data alt-1 interfaces, selects alt setting 1,
and issues best-effort CDC-NCM class requests (GET_NTB_PARAMETERS
shown in the status line, SET_NTB_FORMAT=NTB16, SET_CRC_MODE=none,
packet filter, SET_NTB_INPUT_SIZE=16384); on exit it resets to
alt 0, releases and closes, and replug auto-reconnects. NTB16
framing (`Ncm.java`): one datagram per TX NTB; RX parses the full
NDP chain, multiple datagrams, padding and CRC signatures, drops
malformed NTBs whole with an on-screen error count. Minimal TCP
client (`TcpClient.java`): ARP with static 192.168.3.210 (outside
the goggles DHCP pool .200-.209), known-MAC SYN fallback after 3 s
without an ARP reply while still answering the goggles' ARP,
IPv4/TCP with SYN/GET retransmission, delayed ACK, gap duplicate
ACK, RST/FIN verdicts, idle keepalive and a 64 KiB window;
payload is delivered synchronously so the window never hides
latency. Shared decode: incremental HTTP header parsing, Annex-B,
MediaCodec low latency, newest frame only, and after a dropped
access unit it waits for the next keyframe instead of feeding
dependent frames.

Verified on host: Annex-B parser tests and the new `NcmTcpTest`
(NTB round trip/padding/multi-datagram/malformed rejection;
ARP→SYN→GET→data→ACK, gap dup-ACK and retransmit fill, no
redelivery, FIN/RST, retransmission timers, IP checksum) all
pass; the build script runs both before packaging. APK signature
and badging verified. Not verified: Pad 5 permission/claim
behaviour, bulk throughput (synchronous bulkTransfer, ~2,200/s at
26 Mbps; UsbRequest queue is the follow-up if short), on-device
latency/drops, replug recovery, long-run stability. No HUD, no
audio, single viewer.

Test: install v2 over v1 on the Pad 5; goggles r81/r80 with the
air unit linked and SYSTEM > USB live ON; close PC/iPhone players
(single viewer, else 503); USB-C data cable direct to the Pad 5;
open the app and allow the USB permission dialog; expect
"NCM connecting" → "TCP connected" → "streaming" with
resolution/Mbps/fps, wave to compare latency, report the status
line (full screenshot if stuck, including NTB in/out and error
count), then test unplug/replug recovery.
