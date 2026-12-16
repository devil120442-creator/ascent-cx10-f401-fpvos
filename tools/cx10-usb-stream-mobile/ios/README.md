# CX10 USB 直播 iOS app（CX10Stream）

把 CX10 眼鏡（r80，USB CDC-NCM）`http://192.168.3.1:8080/stream.h265`
的裸 Annex-B H.265 串流，在 iPhone 上全螢幕橫向即時顯示。
單一 viewer、無 HUD、無聲音，與 PC 端已實測的串流相同來源。

- 目標裝置：iPhone 15 Plus（USB-C），iOS 15+
- Bundle ID：`com.cx10.usbstream`
- 純 UIKit（不用 SwiftUI），無第三方套件
- **狀態：原始碼完成，但尚未編譯驗證、尚未實機驗證**（開發環境無 Mac / swiftc）。
  第一次建置若有編譯錯誤，請把完整錯誤 log 貼回來修，不要自行猜改 API。

## 檔案結構

```
ios/
├── README.md
├── CX10Stream.xcodeproj/          手寫最小 project（含 shared scheme）
│   ├── project.pbxproj
│   ├── project.xcworkspace/
│   └── xcshareddata/xcschemes/CX10Stream.xcscheme
└── CX10Stream/
    ├── AppDelegate.swift          建立 window、鎖橫向（無 SceneDelegate/storyboard 主畫面）
    ├── ViewController.swift       全螢幕顯示層、狀態列、中央判讀訊息、按鈕
    ├── StreamClient.swift         NWConnection、HTTP、重連、看門狗、chunked 解碼
    ├── AnnexBParser.swift        增量 Annex-B 切 NAL、組 access unit
    ├── HEVCDisplayRenderer.swift  format description、AVCC、CMSampleBuffer、丟幀策略
    ├── Info.plist                 本機網路權限、ATS 例外、橫向
    └── LaunchScreen.storyboard    黑底啟動畫面（確保全螢幕解析度）
```

## 設計重點

### 網路：為什麼不用 URLSession

用 Network framework 的 `NWConnection` + `NWParameters.tcp`，
並設定 `requiredInterfaceType = .wiredEthernet`，強制走 USB 乙太網路。
URLSession 無法指定介面，`192.168.3.1` 可能被路由到 Wi-Fi
（家裡區網剛好同網段時還會連到別的裝置），所以不用。
HTTP 是手寫的 `GET /stream.h265`，解析完 header 後直接讀裸流；
另外支援 `Transfer-Encoding: chunked` 解碼（防禦性，眼鏡端預期送裸流）。

若 `wiredEthernet` 一直等不到、但系統出現 `.other` 介面
（CDC-NCM 在 iOS 上被歸類成 other 的可能性），6 秒後會改用
`requiredInterface` 指定該介面重試一次，畫面會明示這是實驗性 fallback，
同時禁止 Wi-Fi / 行動網路 / loopback，避免連錯網段。
注意 `requiredInterfaceType` 的預設值就是 `.other`（代表不指定），
所以 fallback 必須用 `requiredInterface` 指定介面物件。

### Annex-B 解析與 access unit 組裝

- 增量解析：任意 chunk 大小、start code 跨 chunk 邊界都正確處理；
  payload 內的 emulation prevention `00 00 03` 不會被誤切。
- NAL type 由 header 取出：VPS 32 / SPS 33 / PPS 34 / AUD 35 /
  IDR 19,20 / non-IDR VCL（0–31）。
- AU 邊界：AUD、VCL 的 `first_slice_segment_in_pic_flag`、
  或「已有 VCL 時又來 VPS/SPS/PPS/prefix SEI」。
- Annex-B 無長度欄位，一個 AU 要等下一個 AU 邊界出現才確定組完，
  天然落後約一幀（60fps 約 16ms），這是正確性換來的固定延遲。

### 解碼與呈現

- `CMVideoFormatDescriptionCreateFromHEVCParameterSets` 以
  VPS/SPS/PPS 建立 format description。Parameter sets 傳
  **原始 NAL（含 emulation prevention bytes、不含 start code）**：
  Apple 文件明載資料可來自 raw NAL units 且需保留 emulation
  prevention bytes，支援 type 32/33/34 且三種至少各一。
  不要自己先做 emulation-prevention removal。
- Sample data 轉 AVCC：每個 NAL 前加 4-byte big-endian 長度，
  `nalUnitHeaderLength` 傳 4 與其一致。Parameter sets 改變
  （例如切解析度）時自動重建 format description 並等下一個 IDR。
- `CMSampleBuffer` + `AVSampleBufferDisplayLayer`，
  PTS 用到達時間（host clock 時間軸），controlTimebase 以
  host clock 為 source 並錨定到同一時間軸，畫面到達即顯示，
  不做平滑緩衝（低延遲優先）。
- 落後丟幀：layer 佇列滿（`isReadyForMoreMediaData == false`）
  或 AU 組裝耗時超過 0.4 秒時丟棄並等下一個 IDR；
  丟掉任何一張 VCL 後參考鏈已斷，必須等 IDR 恢復。
  狀態列的「丟」數字就是這樣來的，偶爾增加是正常低延遲策略，
  持續暴增代表解碼跟不上或串流不穩。
- iOS 17+ 對 display layer 的佇列 API（`enqueue` / `status` /
  `isReadyForMoreMediaData` 等）有 deprecation warning，
  建議改用 `sampleBufferRenderer`（iOS 17+ 才有）。
  本 app 目標 iOS 15+，warning 可忽略，不是 error。

### 自動重連與看門狗

斷線、EOF、接收錯誤、連上後 5 秒沒資料，都會自動重連
（退避 1→2→4→5 秒；503 固定 3 秒）。乙太網路出現時立即重連，
消失時顯示判讀訊息。右下「重新連線」可手動立即重連，
左下「資訊」可隱藏/顯示狀態列（無畫面時中央判讀訊息永遠顯示）。

## 建置

### 方法 A：有 Mac 時用 Xcode

1. 開 `CX10Stream.xcodeproj`。
2. Target > Signing & Capabilities：選自己的 Team
   （免費 Apple ID 即可，bundle ID 若衝突就改一個自己的）。
3. iPhone 接線，選裝置後 Run。
   注意：此時 iPhone 的 USB-C 被 Mac 占用，無法同時接眼鏡；
   先裝好 app，拔線後再接眼鏡測試。

### 方法 B：GitHub Actions 建未簽名 IPA（無 Mac 的預定路線）

在 repo 放一個 workflow（路徑依 repo 結構調整 `working-directory`），
用 macOS runner 建置、打包成未簽名 IPA，再側載重簽：

```yaml
name: build-ios-unsigned
on:
  workflow_dispatch:
jobs:
  build:
    runs-on: macos-14
    steps:
      - uses: actions/checkout@v4
      - name: Build unsigned app
        working-directory: ios
        run: |
          xcodebuild \
            -project CX10Stream.xcodeproj \
            -scheme CX10Stream \
            -configuration Release \
            -sdk iphoneos \
            -derivedDataPath build \
            CODE_SIGNING_ALLOWED=NO \
            CODE_SIGNING_REQUIRED=NO \
            CODE_SIGN_IDENTITY="" \
            build
      - name: Package unsigned IPA
        working-directory: ios
        run: |
          APP=$(find build -name "CX10Stream.app" -type d | head -n 1)
          echo "app: $APP"
          mkdir -p Payload
          cp -R "$APP" Payload/
          zip -r CX10Stream-unsigned.ipa Payload
      - uses: actions/upload-artifact@v4
        with:
          name: CX10Stream-unsigned
          path: ios/CX10Stream-unsigned.ipa
```

若 scheme 建置失敗，可改用 `-target CX10Stream` 取代 `-scheme CX10Stream`
（其餘參數相同）再回報 log。未簽名 IPA 不能直接安裝，必須經側載工具重簽。

### 側載

任選一種（免費 Apple ID 簽名效期 7 天，到期重簽即可；付費開發者帳號 1 年）：

- **AltStore / SideStore**：電腦裝 AltServer（或 SideStore 的配對方式），
  把 IPA 傳到 iPhone 用 AltStore 開啟安裝。
- **Sideloadly**：電腦接 iPhone，拖入 IPA、用 Apple ID 簽名安裝。

安裝後第一次開啟若被擋：設定 > 一般 > VPN 與裝置管理 >
信任自己的開發者憑證。第一次連眼鏡會跳「本機網路」權限詢問，必須允許；
若誤拒，到 設定 > 隱私權與安全性 > 本機網路 把 CX10直播 打開。

## 實測流程

1. 眼鏡開機，確認 SYSTEM > USB 直播已開啟；天空端已連線、眼鏡有畫面。
2. **先關閉 PC 端 viewer**（單一 viewer，PC 占著 iPhone 會拿到 503）。
3. 用支援資料傳輸的 USB-C 線連 iPhone 與眼鏡。
4. iPhone 設定中應出現「乙太網路」項目，點進去確認有取得 IP
   （預期 192.168.3.x）。沒有這個項目 = iOS 沒認到 CDC-NCM，
   先記錄 iOS 版本與線材，這是第一個要回報的判讀點。
5. 開 CX10直播（橫向），允許本機網路權限。
6. 預期依序看到：連線中 → 已連上眼鏡，請求串流 → 等待 keyframe →
   串流中，狀態列出現 fps / Mbps / 解析度。記錄這三個數字與解析度。
7. 延遲粗測：天空端鏡頭對著手機碼表/計時器，另一支手機同時拍
   實物與 iPhone 畫面，讀差值（PC 端約 0.5s，iPhone 預期同級或略高，
   多一幀 AU 組裝延遲）。
8. 拔線再插回：應先顯示「找不到 USB 乙太網路」，插回後自動恢復畫面。
9. 503 測試：PC 先開 viewer 占住，再開 iPhone app，
   應顯示「串流已被占用 (503)」；關閉 PC viewer 後 3 秒內自動出畫面。
10. 眼鏡關閉 USB 直播再開啟：app 應顯示中斷/無乙太網路並在開啟後恢復。
11. 切到背景 10 秒再回前景：應自動 flush 並等下一個 IDR 恢復畫面。
12. 連續看 10 分鐘：記錄「丟」幀數增長速度、fps/Mbps 是否穩定、
    iPhone 是否發熱、眼鏡是否異常。

每一步若與預期不符，拍下畫面（含狀態列兩行字）回報，
狀態列的 NAL/AU/IDR、VPS/SPS/PPS、介面清單就是判讀依據。

## 判讀分支（畫面訊息 → 原因 → 處理）

| 畫面訊息 | 判讀 | 處理 |
|---|---|---|
| 找不到 USB 乙太網路 | 介面清單無 wiredEthernet/.other 且本機無 192.168.3.x 位址（v1.0.1 起改此判準；v1.0 用 NWPath satisfied 判，眼鏡 DHCP 無 gateway 時設定有乙太網路也會誤報） | 換資料線；確認眼鏡 USB 直播 ON；看設定有無「乙太網路」 |
| 已偵測乙太網路，連線中…（策略 0-3） | 介面存在，連線策略輪替中：0 指定介面、1 禁 Wi-Fi/行動網路、2 不限制、3 wiredEthernet 型別，每種 4 秒未 ready 換下一種 | 觀察哪個策略出畫面並回報介面清單 |
| 有乙太網路但連不上眼鏡 | 介面在但到 192.168.3.1 無路徑或被擋 | 設定 > 乙太網路看 192.168.3.x；設定 > 隱私權與安全性 > 本機網路允許 CX10直播；眼鏡 USB 直播 ON；關 PC 播放器（單一 viewer） |
| 連線失敗 / 串流中斷 | TCP 被拒或中途斷開 | 確認眼鏡端 server 在跑（PC 能連代表 server 正常）；看是否同時有其他 viewer |
| 串流已被占用 (503) | 單一 viewer 已被 PC 或其他裝置占住 | 關閉其他 viewer，app 3 秒自動重試 |
| HTTP 錯誤（非 200/503） | server 回了預期外狀態，畫面會帶 status line 與 body 前段 | 拍下畫面回報，代表眼鏡端 HTTP 行為與假設不同 |
| 等待 keyframe…（NAL/AU 在增加、IDR=0） | 資料有進來但還沒有 IDR，或 parameter sets 不齊（看 VPS/SPS/PPS 是否都 Y） | 等 GOP 週期；若 IDR 長時間為 0，可能是天空端未連線或 encoder 未送 keyframe；PPS/SPS 缺一代表串流格式與假設不同，回報數字 |
| 等待 keyframe…（NAL=0） | HTTP 200 後沒收到串流資料 | 5 秒後會自動重連；反覆如此代表 server 接受連線但不送資料，確認天空端畫面 |
| 串流停滯 | 連上後 5 秒沒資料，自動重連中 | 確認天空端連線與眼鏡 USB 直播狀態 |
| 解碼錯誤，等下一個 keyframe | format description 建立失敗或 display layer 解碼失敗，畫面帶 OSStatus | 拍下畫面回報（含 VPS/SPS/PPS 大小）；可能是 HEVC profile/level 超出 iPhone 解碼能力或 parameter sets 格式問題 |
| 串流中但 fps 明顯低於來源、丟幀暴增 | 解碼跟不上（如 864p120/144、1080p100 高幀率）或佇列滿丟幀 | 先切 720p60/1080p60 驗證；面板 60Hz，超過 60fps 的來源本來就只顯示 60 |

## 未驗證清單

以下全部未驗證，第一次建置/實測就是在驗這些：

- [ ] **編譯**：無 Mac / swiftc，程式未經編譯。API 簽名已查文件
      （見下），但 Swift 型別推論、project.pbxproj 手寫內容、
      scheme 格式都可能有小錯，以第一次 xcodebuild log 為準。
- [ ] **CDC-NCM 列舉**：iPhone 15 Plus + 眼鏡 CDC-NCM 是否被 iOS
      認成乙太網路、介面 type 是 wiredEthernet 還是 other。
- [ ] **DHCP**：眼鏡端是否發 IP 給 iPhone（192.168.3.x），
      或 iPhone 需要手動設定 IP。
- [ ] **本機網路權限**：wired Ethernet 連 192.168.3.1 是否觸發
      本機網路權限詢問、拒絕後的行為。
- [ ] **眼鏡端 HTTP 細節**：回應 header 內容、是否 chunked、
      503 的確切格式、連線關閉行為。
- [ ] **串流格式細節**：是否有 AUD、parameter sets 重送頻率、
      IDR 間隔（GOP）、HEVC profile（Main/Main10）、
      各解析度/幀率（720p60、864p120、1080p100…）iPhone 解碼上限。
- [ ] **延遲與穩定度**：實際延遲、長時間丟幀率、發熱。
- [ ] **fallback 路徑**：.other 介面 + requiredInterface 是否真的能連。
- [ ] **側載**：未簽名 IPA 經 AltStore/SideStore/Sideloadly 重簽安裝。
- [ ] App icon 未提供（側載顯示預設圖示，不影響功能）。

## 已查證的 API（寫程式前查過文件）

- `NWParameters.requiredInterfaceType: NWInterface.InterfaceType`（iOS 12+），
  `.wiredEthernet` 為合法 case；`prohibitedInterfaceTypes`、
  `requiredInterface` 同在 NWParameters。
- `NWConnection(host:port:using:)`、`NWEndpoint.Host(_:)`、
  `NWEndpoint.Port(rawValue:)`（回傳 optional）、
  `send(content:contentContext:isComplete:completion:)`、
  `receive(minimumIncompleteLength:maximumLength:completion:)`、
  `stateUpdateHandler` 的 `.waiting(NWError)` / `.ready` / `.failed` 等狀態。
- `NWPathMonitor(requiredInterfaceType:)`、`path.status`、
  `path.availableInterfaces`、`NWInterface.name` / `.type`。
- `NWParameters.defaultProtocolStack.transportProtocol as? NWProtocolTCP.Options`，
  `noDelay`、`connectionTimeout`。
- `CMVideoFormatDescriptionCreateFromHEVCParameterSets(allocator:parameterSetCount:parameterSetPointers:parameterSetSizes:nalUnitHeaderLength:extensions:formatDescriptionOut:)`
  → OSStatus；parameter sets 保留 emulation prevention bytes，
  type 32/33/34 至少各一，`nalUnitHeaderLength` 傳 1/2/4。
- `CMBlockBufferCreateWithMemoryBlock(allocator:memoryBlock:blockLength:blockAllocator:customBlockSource:offsetToData:dataLength:flags:blockBufferOut:)`、
  `kCMBlockBufferAssureMemoryNowFlag`、`CMBlockBufferReplaceDataBytes(with:blockBuffer:offsetIntoDestination:dataLength:)`。
- `CMSampleBufferCreateReady(allocator:dataBuffer:formatDescription:sampleCount:sampleTimingEntryCount:sampleTimingArray:sampleSizeEntryCount:sampleSizeArray:sampleBufferOut:)`，
  `CMSampleTimingInfo(duration:presentationTimeStamp:decodeTimeStamp:)`。
- `CMTimebaseCreateWithSourceClock(allocator:sourceClock:timebaseOut:)`、
  `CMTimebaseSetTime(_:time:)`、`CMTimebaseSetRate(_:rate:)`、
  `CMClockGetHostTimeClock()`；無 controlTimebase 時 PTS 以 host clock 解讀。
- `AVSampleBufferDisplayLayer.enqueue(_:)`、`flush()`、
  `isReadyForMoreMediaData`、`requiresFlushToResumeDecoding`、
  `status`、`error`、`controlTimebase`、`videoGravity`。
- `CMVideoFormatDescriptionGetDimensions(_:)` 讀解析度。

## 已知限制

- 無 HUD、無聲音（串流本身就沒有）。
- 單一 viewer：iPhone 看的時候 PC 不能同時看，反之亦然。
- 顯示等比縮放（resizeAspect），非 16:9 來源會有黑邊。
- 來源幀率超過 60fps 時面板只顯示 60fps，多餘幀會被丟棄策略吸收。
- 免費 Apple ID 側載 7 天到期需重簽。
