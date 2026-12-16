# CX10 USB 輸出畫面可行性（2026-12-16）

## 結論

可行，而且最值得做的是 **USB 網路串流原始 FPV H.265**，不是 USB-C
DisplayPort，也不是先做 UVC webcam。

建議形態：眼鏡維持現有 CDC-NCM USB 網路（`192.168.3.1`），在 runtime
增加一個預設關閉、只綁 USB 位址的 live sink，把 radio 已收到的完整
H.265 picture 直接封裝成 fragmented MP4 over HTTP，或以 Annex-B over
TCP/WebSocket 給 PC companion 解碼。這條路不需解碼、不需重新編碼，
理論上可同時保留眼鏡畫面與 DVR 錄影；HUD 先以 telemetry sidecar 在
PC 端疊加，不要在眼鏡即時合成。

成功率估計（主觀，尚未實機原型）：

- 原始 FPV、無 HUD、PC/瀏覽器觀看：**80–90%**。
- 原始 FPV + PC 端 HUD 疊加：**70–85%**，主要工作在同步與播放器。
- 眼鏡端即時合成 HUD/menu 後輸出：**35–55%**，且有卡頓與延遲風險。
- UVC webcam（插上就被 OBS/相機程式認成攝影機）：**30–50%**，
  受 lou binary kernel 是否含 UVC gadget 與 host H.264 UVC 支援限制。
- USB-C 直接接螢幕（DP Alt Mode）：**接近 0%**，沒有硬體證據。

## 已查證的硬體與現況

- CX10 是 AR9311 + 單一 DWC2 USB controller，DTB `usb@8000000`、
  `dr_mode = "peripheral"`；實機 log 已見 `new device is high-speed`，
  即 USB 2.0 High-Speed，不是 USB 3.x。
- 現有 lou-base gadget 是 CDC-NCM + CDC-ACM，VID:PID `1d6b:0104`，
  眼鏡位址 `192.168.3.1/24` 並提供 DHCP。證據：
  `analysis/lou-fwu/lou-rootfs/etc/init.d/S40ar9311-usb`。
- USB-C 埠在眼鏡內部 USB 小板上，日常使用需拆機或改裝線；因此這是
  bench／旁觀者有線輸出，不是方便的飛行中輸出。repo 文件亦如此記載。
- DTB/board 文件沒有 Type-C DP Alt Mode、HDMI bridge 或 LT9611；
  CX10 顯示是 BT.1120 → GM8827C → 內建 LCD。把 USB-C 線直接插螢幕
  不會出畫面。
- AR9311 上游 kernel config 只列 `USB_CONFIGFS_NCM`、
  `USB_CONFIGFS_ACM`、`USB_CONFIGFS_F_FS`，未列 UVC；CX10
  `board-401/linux.fragment` 也沒有 UVC。日常版使用 lou kernel binary，
  若實機 configfs 沒有 `uvc` function，不能只改 rootfs/runtime 補上，
  必須換可重建 kernel，而 own-build 顏色 garble 尚未解決。

## 為什麼原始串流容易

- Ascent runtime 的 codec 固定 H.265；radio 以完整 picture 為單位把
  Annex-B 資料交給 `bus::VideoSink`，並提供 VPS/SPS/PPS、keyframe
  request 與 `needs_stream()`。現有 DVR 就是另一個 sink：
  `app/ascent_main.cpp` 將 `DvrSink` 以 `link.add_video_sink()` 掛上，
  `dvr/stream_recorder.cpp` 已用 fragmented MP4 muxer 寫入。
- 因此 live output 可再掛一個 sink：radio thread 只做有界 queue／
  picture reference，網路 thread 負責封裝與 socket；viewer 落後就丟到
  下一個 keyframe，絕不反壓 radio/decoder。這與 DVR sink 的既有模式
  相同。
- 上游非 Ascent 主程式已有 `web/webstream.cpp`：HTTP + fragmented MP4
  + Media Source Extensions，註解明說可在 USB link 或 WiFi 觀看。但它
  依賴 VRX Pro/PC 的 screen encoder 與 `DvrRecorder` singleton；
  Ascent build（`cmake/ascent.cmake`）沒有編入 webstream，不能整包
  直接搬。應借用 fMP4/MSE 做法，改接 CX10 原始 H.265 sink。
- 頻寬足夠：20 MHz 模式影片上限約 25–26 Mbps，40 MHz bench link
  34.51 Mbps、實際 video 更低；USB HS 理論 480 Mbps。即使 NCM 實測
  只有 50–100 Mbps 也夠，但必須實測 CPU、封包遺失與顯示卡頓，不能
  只用理論值。
- 延遲估計：原生 TCP/WebSocket + PC 硬體解碼約 100–300 ms；
  瀏覽器 fMP4/MSE 常因緩衝落在約 0.3–2 s。以上是架構估計，未實測。

## 各方案比較

### A. USB NCM + 原始 H.265（推薦）

優點：不改 kernel、不改 gadget、不重編碼、畫質等同接收串流、可保留
NCM/SSH/ACM、可與錄影並行。缺點：PC 端需要瀏覽器頁面或 companion；
H.265 瀏覽器支援依平台而異（Safari/iPhone 較好，Chrome/Windows 需
實測），原生播放器相容性較可控。無 HUD、無 menu；無 link 時沒有
FPV 畫面。

音訊可第二階段加入：現有雙模式錄音已能把 fmt3 G.726LE 轉 AAC，
但 live sink 目前只有 video；先做無聲版驗證頻寬與延遲，再加 AAC
track 與音畫同步。

### B. USB NCM + 眼鏡端合成 HUD/menu

上游 webstream 的畫面含 HUD，因為 VRX Pro 有 screen compositor +
screen encoder。CX10 沒有 composited readback；先前 SCREEN 直接錄影
已因 CPU compose lag 取消，r79 又證明 HUD 重繪會造成 120fps 卡頓。
即時抓 video plane + overlay、合成、Wave5 編碼會再加 CPU/記憶體
頻寬與 encoder 競爭，不建議作為第一版。HUD 應傳 telemetry 到 PC
端疊加；menu 畫面另做低幀率截圖即可。

### C. UVC webcam

需要 kernel `CONFIG_USB_CONFIGFS_F_UVC`、configfs UVC function、
userspace V4L2 gadget feeder，還要決定格式。原始 YUY2 1080p60 約
995 Mbps，超過 USB HS；MJPEG 需即時編碼；H.264 UVC 的 Windows/
OBS/瀏覽器支援不一致。複合 gadget 同時保留 NCM+ACM+UVC 還要驗證
DWC2 endpoint/FIFO。若實機沒有 UVC function，這條路被 lou kernel
擋住，優先級最低。

### D. Bridge mode 把 AR8030 交給 PC

fpvOS_usb bridge mode 是停止眼鏡 runtime、把 radio 交給 host，不是
眼鏡與 PC 同時看。CX10 board config 只是草稿，bridge 進出未實機
驗證；host 端也還沒有已確認支援 Lite+ 的正式播放程式。不適合當
USB 畫面輸出主線。

## 建議原型順序與停損

1. 先量測：864p120 link 下跑 NCM throughput（iperf3 或等效），同時看
   眼鏡卡頓、CPU、link stats。門檻：持續 >50 Mbps 且畫面不惡化；
   不過門檻就停，不先寫播放器。
2. 最小 live sink：預設 OFF、選單或設定開啟、只綁 `192.168.3.1`、
   單一 viewer、連線時 request keyframe、queue 有界、落後丟到
   keyframe、log 顯示 viewer/bytes/dropped。先支援 PC 原生播放，
   再評估瀏覽器 MSE。
3. 驗證矩陣：STOCK/Open8030、720p60/864p120/1080p60、錄影開/關、
   斷 link/重連、viewer 中途斷線、SSH 同時使用；確認不影響配對、
   錄影與 r79 HUD 節流。
4. 第二階段才加 AAC 音訊與 telemetry HUD sidecar；UVC 只在實機證明
   kernel 已有 UVC function 時再評估。

## 未驗證

- NCM 實際 throughput、CPU 佔用、延遲與對 120fps 顯示的影響。
- STOCK 模式 keyframe request 與 parameter sets 是否與 Open8030
  一樣適合 live sink。
- Windows/macOS/iPhone 瀏覽器對 H.265 fMP4/MSE 的實際支援。
- 實機 kernel 是否藏有 UVC function（需唯讀查
  `/sys/kernel/config/usb_gadget/fpvos/functions` 可建立類型或
  `/proc/config.gz`，若存在）。
