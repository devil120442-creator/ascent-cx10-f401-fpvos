# iOS app 乙太網路誤報修正 v1.0.1（2026-12-16）

實機回報：iPhone 設定看得到「乙太網路」，CX10直播 app 卻顯示找不到。

原因：舊版用 `NWPathMonitor(requiredInterfaceType: .wiredEthernet)`
的 path `status == .satisfied` 判乙太網路是否存在。眼鏡 DHCP 只給
192.168.3.x、沒有 gateway/DNS，iOS 對這條路徑判 unsatisfied
（無預設路由），即使介面存在且有 IP；`requiredInterfaceType`
的 NWConnection 也會卡在 waiting。設定看得到、app 說找不到，
正是這個判準錯誤，不是 CDC-NCM 沒被認到——iOS 已認到。

解法（StreamClient.swift）：
- 存在判準改看 general monitor 的 availableInterfaces
  （wiredEthernet/.other）與 getifaddrs 的本機 192.168.3.x 位址。
- 連線策略輪替，每種 4 秒未 ready 換下一種：0 指定乙太網路
  介面物件、1 禁 Wi-Fi/行動網路/loopback、2 不限制（靠直連
  路由）、3 requiredInterfaceType .wiredEthernet（舊行為）。
- 畫面明示介面清單、本機 IP 與目前策略；「有乙太網路但連不
  上」時提示本機網路權限（設定 > 隱私權與安全性 > 本機網路）、
  USB 直播 ON、單一 viewer。
- 版號 1.0.1 (2)，避免與舊 IPA 混淆。

測試：新 IPA 用 Sideloadly 重簽覆蓋安裝（同 Apple ID 不必刪舊版），
眼鏡 USB 直播 ON、天空端連線有畫面、關 PC 播放器，USB-C 直連
iPhone 開 app。預期先顯示「已偵測乙太網路，連線中…」再出畫面；
若停在「有乙太網路但連不上」，截圖狀態列（含介面清單/策略）回報，
並確認本機網路權限已允許。未實機確認。
