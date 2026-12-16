# CX10 USB 直播 Android 版 / Android viewer

r80/r81 眼鏡 USB 直播的 Android 觀看 app v2：USB-C 資料線直連，
眼鏡以 CDC-NCM（192.168.3.1）送裸 Annex-B H.265，MediaCodec
低延遲硬解呈現。兩條路徑：系統乙太網路有 192.168.3.x 位址時
綁 Ethernet transport 走 socket；否則 app 用 USB host API
claim NCM 介面自己講 NTB16 + ARP/IPv4/TCP（Pad 5 等 kernel
不建可用網路介面的機型，診斷實證 ENUM_OK_NCM_NO_NET_IFACE）。
無 HUD、無聲音、單一 viewer（與 PC 版相同限制）。

Android viewer v2 for the CX10 r80/r81 USB live stream: raw
Annex-B H.265 over the goggles' CDC-NCM, MediaCodec low-latency
decode. Socket bound to the Ethernet transport when Android
provides a 192.168.3.x Ethernet network; otherwise the app claims
the NCM interfaces over the USB host API and speaks NTB16 +
ARP/IPv4/TCP itself (Pad 5-class kernels that enumerate CDC-NCM
but create no usable interface). No HUD, no audio, single viewer.

## 安裝與測試（候選，未實機確認）

1. 把 `cx10-usb-stream-android-v2.apk` 傳到手機/平板
   （Xiaomi Pad 5），允許安裝未知來源 app 後安裝（覆蓋舊版）。
2. 眼鏡 r81/r80：天空端連線有畫面，SYSTEM > USB 直播切 ON
   （預設 OFF，不開沒有串流）。
3. 關掉 PC/iPhone 端播放器（單一 viewer，佔住會回 503）。
4. USB-C 資料線眼鏡直連，開啟 app，USB 權限對話框點允許。
5. 看狀態列判讀並回報：
   - 「直播中」+ 解析度/Mbps/fps：成功，揮手對照延遲約幾秒。
   - 「找不到 CX10」：線材/角色/眼鏡未開機，狀態列會列目前
     USB 裝置 VID:PID。
   - 「NCM 連線中 ARP/SYN」卡住：截圖狀態列（含 NTB in/out）。
   - HTTP 503：viewer 被佔，關其他播放器後按重新連線。
   - TCP 已連但等 keyframe：天空端未連線或眼鏡無畫面。

## 設計

- 純 Java、無 androidx、無 Gradle：`build-apk.sh` 用 javac + d8 +
  aapt2 + apksigner 建置（JDK 17、SDK platform/build-tools 34），
  建置前先跑 Annex-B 解析器 host 測試。
- `AnnexBParser`：增量切 NAL、以 AUD/first-slice 組 access unit、
  參數集變更通知；host 測試涵蓋跨 chunk 邊界、雙 slice AU、
  垃圾前綴 resync、3-byte start code。
- 低延遲：到達時間當 PTS（不用猜的 fps 排程）、
  `KEY_LOW_LATENCY`（Android 11+）、解碼忙就丟 AU 不排隊、
  輸出只呈現最新幀；丟 AU 後等下一個 keyframe 才再餵，
  不餵相依幀破圖。
- `Ncm` + `TcpClient`：NTB16 framing 與最小 ARP/IPv4/TCP
  client，純 Java、host 測試（`NcmTcpTest`）涵蓋 NTB
  往返/padding/多 datagram/畸形拒絕與 TCP 重傳/gap/RST/FIN。
  靜態 192.168.3.210 避開眼鏡 DHCP 池；結束切 alt 0 重置，
  插拔自動重連。
- 網路 socket 只在乙太網路有 192.168.3.x 位址時使用並綁
  `TRANSPORT_ETHERNET`，避免流量走 WiFi 或誤抓其他網段。

## 未驗證

- Pad 5 已實證枚舉正常但 kernel 不建網路介面
  （ENUM_OK_NCM_NO_NET_IFACE）；v2 app 講 NCM 的權限/claim、
  bulk 吞吐、實機延遲與丟幀、重插恢復、長時間穩定性未驗證。
- 其他 Android 機型（廠商 kernel 差異大）。
