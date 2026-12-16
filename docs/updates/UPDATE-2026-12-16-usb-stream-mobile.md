# USB 直播手機版（Android APK + iOS 原始碼）2026-12-16

使用者指示先做手機版。兩邊都已做出候選，**皆未實機確認**：
最大未知數仍是手機當 USB host 認不認眼鏡的 CDC-NCM 乙太網路
（見 UPDATE-2026-12-16-usb-stream-mobile-feasibility.md）。
app 內建判讀分支，實測時看畫面狀態即可分辨卡在哪一步。

## Android（可直接側載）

- `cx10-usb-stream-android.apk`（20,907 bytes，
  SHA-256 `1dba79d3be431420ac591d55ad681b19e2bf720bf0b1f9d8074c1de3f4065671`，
  debug 簽名、minSdk 26、targetSdk 34）。原始碼在
  `tools/cx10-usb-stream-mobile/android/`（公開庫），
  `build-apk.sh` 無 Gradle 建置，建置前跑解析器 host 測試。
- 純 Java：socket 綁 Ethernet transport 直連
  `192.168.3.1:8080/stream.h265`，Annex-B 解析組 access unit，
  MediaCodec 低延遲硬解（`KEY_LOW_LATENCY` Android 11+），
  到達時間當 PTS、解碼忙丟 AU、輸出只呈現最新幀，
  不用猜的 fps 排程（PC 上 20 秒延遲就是那樣來的）。
- 狀態列顯示解析度/Mbps/AU fps/顯示 fps/丟棄數與判讀：
  未偵測到乙太網路、503 viewer 被佔、等 keyframe 等。
- host 驗證：Annex-B 解析器測試全過（跨 chunk、雙 slice AU、
  垃圾前綴 resync、3-byte start code）；APK 已簽名並通過
  apksigner verify、aapt2 badging 檢查。未上機。

測試：APK 傳到 Xiaomi Pad 5 安裝 → 眼鏡 r80 天空端連線有畫面、
SYSTEM > USB 直播 ON → 關 PC 播放器 → USB-C 資料線直連 →
開 app 看狀態列，揮手對照延遲，回報狀態文字與約幾秒延遲。

## iOS（原始碼 + CI 未簽名 IPA）

- Swift UIKit 原始碼在 `tools/cx10-usb-stream-mobile/ios/`
  （公開庫）：NWConnection 強制 wiredEthernet（不用 URLSession，
  避免走 Wi-Fi）、手寫 HTTP、Annex-B 解析、
  AVSampleBufferDisplayLayer 硬解、到達時間 PTS、落後丟到 IDR，
  判讀分支全上畫面（含 CDC-NCM 可能被 iOS 歸類為 .other 的
  實驗性 fallback）。
- 本機無 Mac：GitHub Actions workflow 檔在
  `tools/cx10-usb-stream-mobile/ios/ci/cx10-ios-unsigned-ipa.yml`，
  需複製到 `.github/workflows/` 後手動觸發（目前 token 缺
  `workflow` scope，API 推 workflow 檔回 404，尚未啟用），
  在 macOS runner 建未簽名 IPA artifact，再用
  AltStore/Sideloadly 以使用者 Apple ID 側載
  （免費簽名約 7 天過期）。
- 未驗證：編譯以第一次 CI log 為準；iPhone 15 Plus 是否認
  CDC-NCM、介面分類、DHCP、實際延遲皆未實機。

## 未驗證（兩邊）

- 手機認不認 CDC-NCM 複合 gadget、DHCP IP、路由。
- 實機延遲與 120fps 解碼丟幀、長時間穩定性、發熱。
- 無 HUD、無聲音、單一 viewer（與 PC 版相同）。
- v3 PC 工具 ffplay `-hwaccel` 缺值問題（Dot 指正）本段未處理。

---

# USB live stream mobile apps (Android APK + iOS source) 2026-12-16

Candidate builds, **neither hardware-confirmed**. The open question
is still whether the phone as USB host accepts the goggles' CDC-NCM
Ethernet gadget; both apps surface on-screen diagnostics so a test
shows exactly which step fails.

- Android: sideloadable APK (debug-signed, minSdk 26), pure Java,
  socket bound to the Ethernet transport, Annex-B parsing,
  MediaCodec low-latency decode with arrival timestamps, drop-to-
  latest rendering. Parser host tests pass; APK signature verified.
  Source in `tools/cx10-usb-stream-mobile/android/`.
- iOS: Swift UIKit source in `tools/cx10-usb-stream-mobile/ios/`,
  NWConnection forced to wired Ethernet, AVSampleBufferDisplayLayer
  decode. No local Mac: a manual GitHub Actions workflow builds an unsigned
  IPA on a macOS runner for AltStore/Sideloadly sideloading
  (free signing expires in ~7 days); the workflow file ships in
  `tools/cx10-usb-stream-mobile/ios/ci/` and must be copied to
  `.github/workflows/` first (current token lacks the `workflow`
  scope, API returns 404). First CI log is the compile
  verdict; iPhone CDC-NCM acceptance is unverified.
- Both: no HUD, no audio, single viewer, same as the PC launcher.

## iOS CI 已跑通（2026-12-16 晚，台灣）

- 使用者給 classic token 加上 `workflow` scope 後，workflow 已放入 `.github/workflows/cx10-ios-unsigned-ipa.yml`（手動觸發）。
- 首次觸發（run 49818477485）1 秒內被取消、無 runner：原因 `macos-14` runner image 已於 2026-11-02 退役。改 `macos-15`（workflow 與 `ios/ci/` 範本同步）後重跑成功。
- 成功 run：https://github.com/devil120442-creator/ascent-cx10-f401-fpvos/actions/runs/49818649141 （head `a6621614`，build/package/upload 全 success）。
- Artifact `cx10-usb-stream-ios-unsigned`（85,628 bytes zip）內含 `cx10-usb-stream-ios-unsigned.ipa` 87,036 bytes，SHA-256 `b818fc213fb9c81ad0e49e7dc89a624ee80ed7e23f12ebc0216be99e91ffb472`，Payload/CX10Stream.app 結構正常。IPA 本體不附公開庫（比照 exe/apk 慣例），由使用者側取得。
- 未簽名 IPA 不能直接安裝：用 AltStore/Sideloadly 以使用者 Apple ID 重簽側載到 iPhone 15 Plus，免費簽名約 7 天過期。iPhone 認不認眼鏡 CDC-NCM、實機延遲仍未驗證；測試時眼鏡 USB 直播 ON、關 PC 播放器（單一 viewer）、USB-C 資料線直連，看 app 狀態列判讀。
