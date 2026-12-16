# USB 直播 Android／iPhone 版可行性（2026-12-16）

## 結論

兩邊都做得到，但瓶頸不在解碼，在 **手機當 USB host 時認不認眼鏡的
CDC-NCM 網路**。先用現成 VLC 手機版實測認不認，再決定要不要寫 app，
不要先寫 app 才發現介面起不來。

主觀成功率（未實機）：

- Android app（使用者自己的 Xiaomi Pad 5）：**60–75%**，取決於該機
  kernel 是否含 CDC-NCM host 驅動且 Android Ethernet 服務接不接
  `usb0` 介面。泛 Android 機型更低，約 50–65%，廠商差異大。
- iPhone app（iPhone 15 Plus，USB-C）：技術面 **70–85%**（iOS 內建
  CDC-NCM 驅動給 USB 乙太網路卡用），但安裝分發是摩擦：無 Mac
  本機 Xcode、無開發者帳號時只能側載（AltStore／Sideloadly，免費
  Apple ID 簽名約 7 天過期）或走 TestFlight／App Store。
- 不寫 app、先用 VLC 手機版播：今天就能測，延遲預期比 PC 一鍵
  工具差（裸 H.265 無時間戳的老問題，VLC 手機版能調的緩衝有限）。

## 已查證的事實

- 眼鏡端現況（r80）：USB gadget 是 CDC-NCM＋CDC-ACM 複合裝置，
  VID:PID `1d6b:0104`，眼鏡 `192.168.3.1/24`，內建 DHCP 發
  `.200–.209`，串流 `http://192.168.3.1:8080/stream.h265`
  （裸 Annex-B H.265、單一 viewer、無 HUD 無聲音）。PC 端已實機
  出畫面，v3 後影片逐幀分析延遲約 0.5 秒。
- iOS／iPadOS 有原生 CDC-NCM host 驅動：市售 USB-C 乙太網路卡
  （ASIX AX88179 等）標示 iOS 免驅動即靠它，插上後設定出現
  「乙太網路」。未驗證的是 iOS 接不接受 Linux gadget 的複合
  描述（NCM＋ACM、IAD）與這組 VID:PID／MAC。
- Android 的 CDC-NCM host 支援「spotty、依廠商而異」：kernel 要有
  `USB_NET_CDC_NCM`，且 Android EthernetTracker 只認 `ethX` 命名的
  介面，CDC 驅動建的是 `usbX`，部分機型因此介面存在卻不被系統
  接管（無 root 改不了 regex）。另有實測：host MAC 若帶
  locally-administered bit（首 byte bit1=1），Pixel 上 Ethernet
  tethering 不啟用——而 CX10 的 `USB_HOST_MAC=02:93:11:00:00:02`
  正是 `02:` 開頭。若 Android 不認，第一個可試的韌體小改是把
  host_addr 換成非 locally-administered 的 MAC（候選，未驗證，
  要回歸 Windows／macOS／Linux 三邊）。
- 解碼不是問題：Android `MediaCodec` HEVC 硬解＋
  `KEY_LOW_LATENCY`（Android 11+，需 SoC 驅動支援）；iOS
  VideoToolbox／`AVSampleBufferDisplayLayer` 硬解 HEVC（A9 起）。
  兩邊都要自己切 Annex-B access unit、丟到 keyframe resync、
  用到達時間當 PTS（不能用播放器預設 fps 排程，PC 上 20 秒延遲
  就是這樣來的）。864p120 在 60Hz 面板（iPhone 15 Plus）上解碼
  後丟一半幀顯示即可。
- 線材／角色：眼鏡是 DWC2 peripheral-only，USB-C 口在內部小板。
  手機要當 host 供 VBUS 並走 OTG／data-role；PC 能通不保證手機
  的 CC／角色協商能通，這是第一個實測點。用 USB-C 資料線直連，
  Android 必要時加 OTG 轉接。

## 先實測（不寫程式，約 10 分鐘）

1. r80 眼鏡開機、天空端連線有畫面、SYSTEM > USB 直播 ON。
2. USB-C 資料線眼鏡接手機（先關 PC 端播放器，單一 viewer）。
3. 看手機是否出現乙太網路連線並拿到 `192.168.3.200–209`：
   iPhone「設定」應出現「乙太網路」；Android 看通知／設定網路。
4. 手機瀏覽器開 `http://192.168.3.1:8080/`，應看到說明頁
   （串流本身瀏覽器播不了，屬預期）。
5. 裝 VLC 手機版，開網路串流
   `http://192.168.3.1:8080/stream.h265`，看有無畫面與延遲，
   揮手／遮鏡頭對照眼鏡畫面。
6. 回報：手機型號、系統版本、第 3 步有無乙太網路與 IP、
   VLC 有無畫面、約幾秒延遲。

判讀：第 3 步不過 → 先修 gadget 描述／MAC（Android）或確認
線材角色，不寫 app。第 3、4 步過、VLC 能播 → 網路通，app 只是
把延遲從 VLC 水準壓到原生低延遲（預期約 0.1–0.3 秒級，未承諾）。

## 若要做 app 的形態

- Android：APK 直接側載。Kotlin＋MediaCodec 低延遲模式，HTTP 讀
  裸流、切 access unit、Surface 呈現、落後丟到 keyframe；
  網路要綁 Ethernet transport，避免流量走 WiFi 預設路由。
- iPhone：Swift＋AVSampleBufferDisplayLayer，Annex-B 轉 AVCC。
  本機無 Mac，原始碼可用 GitHub Actions macOS runner 建未簽名
  IPA，再用 Sideloadly／AltStore 以使用者 Apple ID 側載；
  長期分發要開發者帳號（TestFlight／App Store）。
- 兩邊共用眼鏡端既有串流，不用改韌體（除非 Android MAC 問題
  成立）。HUD 仍不在串流內，之後可加 telemetry sidecar 疊加。

## 未驗證

- iPhone 15 Plus／iOS 與 Xiaomi Pad 5 是否認 CX10 的 CDC-NCM
  複合 gadget、DHCP 與路由。
- 手機供電／角色協商與線材（眼鏡自供電、MaxPower 宣告低）。
- VLC 手機版實際延遲；原生 app 延遲與 120fps 解碼丟幀行為。
- host MAC 改非 locally-administered 對各 host 的影響。

來源：ASIX AX88279 產品頁（iOS 原生 CDC-NCM）、embassy-usb
cdc_ncm 文件（Android spotty＋locally-administered MAC 實測）、
Android MediaCodec 低延遲文件、jordemort.dev CDC Ethernet 分析
（EthernetTracker 只認 ethX）。
