# CX10 USB 直播 Android 版 / Android viewer

r80 眼鏡 USB 直播的 Android 觀看 app：USB-C 資料線直連手機，
眼鏡以 CDC-NCM 乙太網路（192.168.3.1）送裸 Annex-B H.265，
app 綁乙太網路 transport 直連串流、MediaCodec 低延遲硬解呈現。
無 HUD、無聲音、單一 viewer（與 PC 版相同限制）。

Android viewer for the CX10 r80 USB live stream: raw Annex-B H.265
over the goggles' CDC-NCM USB network, socket bound to the Ethernet
transport, MediaCodec low-latency decode. No HUD, no audio, single
viewer.

## 安裝與測試（候選，未實機確認）

1. 把 `cx10-usb-stream-android.apk` 傳到手機/平板（Xiaomi Pad 5），
   允許安裝未知來源 app 後安裝。
2. 眼鏡 r80：天空端連線有畫面，SYSTEM > USB 直播切 ON
   （預設 OFF，不開沒有串流）。
3. 關掉 PC 端播放器（單一 viewer，佔住會回 503）。
4. USB-C 資料線眼鏡直連手機，開啟 app（自動連線）。
5. 看狀態列判讀並回報：
   - 「直播中」+ 解析度/Mbps/fps：成功，揮手對照延遲約幾秒。
   - 「未偵測到乙太網路介面」：手機不認 CDC-NCM，先看系統設定
     有無乙太網路與 192.168.3.x IP；這是 gadget/MAC 相容問題，
     不是 app 解碼問題。
   - HTTP 503：viewer 被佔，關其他播放器後按重新連線。
   - 連得上但等 keyframe：天空端未連線或眼鏡無畫面。

## 設計

- 純 Java、無 androidx、無 Gradle：`build-apk.sh` 用 javac + d8 +
  aapt2 + apksigner 建置（JDK 17、SDK platform/build-tools 34），
  建置前先跑 Annex-B 解析器 host 測試。
- `AnnexBParser`：增量切 NAL、以 AUD/first-slice 組 access unit、
  參數集變更通知；host 測試涵蓋跨 chunk 邊界、雙 slice AU、
  垃圾前綴 resync、3-byte start code。
- 低延遲：到達時間當 PTS（不用猜的 fps 排程）、
  `KEY_LOW_LATENCY`（Android 11+）、解碼忙就丟 AU 不排隊、
  輸出只呈現最新幀。丟幀後畫面可能破圖到下一 IDR，
  這是低延遲取捨，與眼鏡端 sink 相同。
- 網路 socket 綁 `TRANSPORT_ETHERNET` network，避免流量走 WiFi；
  偵測不到乙太網路時仍嘗試直連並在畫面明說。

## 未驗證

- Xiaomi Pad 5 是否認 CX10 的 CDC-NCM 複合 gadget、DHCP 與路由
  （可行性評估的最大未知數）。
- 實機延遲、120fps 解碼丟幀行為、長時間穩定性。
- 其他 Android 機型（廠商 kernel 差異大）。
