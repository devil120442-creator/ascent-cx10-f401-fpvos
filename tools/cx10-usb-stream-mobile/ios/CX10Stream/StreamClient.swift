import Foundation
import Network
import QuartzCore
import Darwin

/// 畫面狀態列要顯示的狀態（中文主文 + 英文小字）。
struct StreamStatus {
    let headlineZh: String
    let detailZh: String
    let detailEn: String
    let isError: Bool
    let isStreaming: Bool
}

/// 狀態列統計數字。
struct StreamStats {
    var fps: Double = 0
    var mbps: Double = 0
    var width: Int = 0
    var height: Int = 0
    var enqueuedFrames: Int = 0
    var droppedFrames: Int = 0
    var nalCount: Int = 0
    var accessUnitCount: Int = 0
    var idrCount: Int = 0
    var bytesReceived: Int = 0
    var interfacesDescription: String = "-"
    var parameterSetsDescription: String = "-"
    var resyncCount: Int = 0
    var audioFrames: Int = 0
}

protocol StreamClientDelegate: AnyObject {
    func streamClient(_ client: StreamClient, didUpdateStatus status: StreamStatus)
    func streamClient(_ client: StreamClient, didUpdateStats stats: StreamStats)
}

/// CX10 USB 直播串流客戶端。
///
/// 網路設計（本 app 最關鍵的選擇）：
/// - 用 Network framework 的 NWConnection + NWParameters.tcp，
///   並設定 requiredInterfaceType = .wiredEthernet，強制走 USB
///   CDC-NCM 乙太網路介面。不用 URLSession：URLSession 無法指定
///   介面，192.168.3.1 可能被路由到 Wi-Fi（家裡區網同網段時
///   更會連到別的裝置），而且 ATS / 快取等行為都不適合裸串流。
/// - HTTP 用手寫 GET /stream.ts（r83 MPEG-TS，H.265 + AAC
///   聲音），解析完 header 後 TS 解封裝再餵 Annex-B parser。另支援 Transfer-Encoding: chunked 的解碼
///   （以防眼鏡端 server 之後改用 chunked；目前預期是裸流）。
/// - 2026-12-16 實機：iPhone 設定看得到「乙太網路」，app 卻報
///   找不到。原因：眼鏡 DHCP 只給 192.168.3.x、沒有 gateway/DNS，
///   NWPathMonitor(requiredInterfaceType:.wiredEthernet) 的 path
///   status 因此是 unsatisfied（無預設路由），舊版拿它判「有沒有
///   乙太網路」必然誤報；requiredInterfaceType 的 NWConnection
///   也會卡在 waiting 等 path satisfied。
///   修法：存在與否改看 general monitor 的 availableInterfaces
///   （wiredEthernet/.other）與 getifaddrs 的 192.168.3.x 位址，
///   不看 path satisfied；連線策略輪替：指定介面物件 ->
///   禁 Wi-Fi/行動網路 -> wiredEthernet 型別。
/// - 2026-12-16 實機：iPhone 直播與同時錄影正常，但重新插拔後
///   連不上。重插後舊 NWInterface 物件失效、已 ready 的連線轉
///   .waiting 後舊版只顯示狀態不主動重連、策略輪替還包含
///   「不限制」可能連到 Wi-Fi 同網段的別台裝置。v1.0.2 修法：
///   介面簽名（名稱+型別+本機位址）一變就立刻用新介面物件
///   重連；ready 後轉 waiting 視為斷線立即重連；拿掉不限制
///   策略；503（眼鏡單一 viewer 名額未釋放）1.5 秒重試並計數。
/// - 執行緒：所有內部狀態都在 networkQueue（serial）上，
///   delegate 回呼也從該 queue 發出，UI 端自行切回 main。
final class StreamClient {

    weak var delegate: StreamClientDelegate?

    private let host = "192.168.3.1"
    private let port: UInt16 = 8080
    private let path = "/stream.ts"

    private let queue = DispatchQueue(label: "cx10.usbstream.network")
    private let parser = AnnexBParser()
    private let demuxer = TSDemuxer()
    private let audioRenderer = AACAudioRenderer()
    private let renderer: HEVCDisplayRenderer

    private var connection: NWConnection?
    private var generation: Int = 0
    private var reconnectWorkItem: DispatchWorkItem?
    private var reconnectToken: Int = 0
    private var attempt: Int = 0
    private var triedFallbackInterface: Bool = false
    private var usingFallbackInterface: Bool = false
    /// 連線策略輪替索引（見 connectLocked 的 strategy 參數）。
    private var strategyIndex: Int = 0
    private var connectionReady: Bool = false
    /// 乙太網路介面簽名（名稱+型別+本機 192.168.3.x）：重插後
    /// 介面物件失效，簽名一變就必須換新物件重連，不能沿用舊的。
    private var ethernetSignature: String = ""
    private var waitingSince: Double = 0
    private var consecutive503: Int = 0

    private var wiredMonitor: NWPathMonitor?
    private var generalMonitor: NWPathMonitor?
    private var wiredPathSatisfied: Bool?
    private var availableInterfaces: [NWInterface] = []

    private var watchdog: DispatchSourceTimer?
    private var started: Bool = false

    // HTTP 狀態
    private var httpHeaderParsed: Bool = false
    private var headerBuffer: [UInt8] = []
    private var chunkedDecoder: HTTPChunkedDecoder?
    private var httpOKAt: Double = 0
    private var connectionStartedAt: Double = 0
    private var lastByteAt: Double = 0
    private var isStreaming: Bool = false
    private var lastWaitingDetailAt: Double = 0

    // 統計
    private var totalBytesReceived: Int = 0
    private var bytesAtLastStats: Int = 0
    private var enqueuedAtLastStats: Int = 0
    private var lastStatsAt: Double = 0

    init(renderer: HEVCDisplayRenderer) {
        self.renderer = renderer
        parser.onAccessUnit = { [weak self] au in
            guard let self = self else { return }
            self.handleAccessUnit(au)
        }
        demuxer.onVideoData = { [weak self] data in
            self?.parser.feed(data)
        }
        demuxer.onAudioData = { [weak self] data in
            self?.audioRenderer.feed(data)
        }
    }

    // MARK: - 公開控制（可從任意執行緒呼叫）

    func start() {
        queue.async { [weak self] in
            guard let self = self, !self.started else { return }
            self.started = true
            self.startPathMonitorsLocked()
            self.startWatchdogLocked()
            self.connectLocked(strategy: 0)
        }
    }

    func stop() {
        queue.async { [weak self] in
            guard let self = self else { return }
            self.started = false
            self.generation += 1
            self.reconnectWorkItem?.cancel()
            self.reconnectWorkItem = nil
            self.connection?.cancel()
            self.connection = nil
            self.wiredMonitor?.cancel()
            self.wiredMonitor = nil
            self.generalMonitor?.cancel()
            self.generalMonitor = nil
            self.watchdog?.cancel()
            self.watchdog = nil
            self.isStreaming = false
            self.emitStatus(headlineZh: "已停止",
                            detailZh: "串流已停止",
                            detailEn: "Stopped",
                            isError: false, isStreaming: false)
        }
    }

    /// 使用者按「重新連線」：立即取消現有連線、重置退避，從策略 0 重新開始。
    func reconnectNow() {
        queue.async { [weak self] in
            guard let self = self, self.started else { return }
            self.reconnectWorkItem?.cancel()
            self.reconnectWorkItem = nil
            self.attempt = 0
            self.consecutive503 = 0
            self.triedFallbackInterface = false
            self.connectLocked(strategy: 0)
        }
    }

    /// App 回到前景：若不在串流中，立刻用目前介面重連（重插後
    /// 使用者常切回 app 查看，不能等看門狗慢慢輪替）。
    func appBecameActive() {
        queue.async { [weak self] in
            guard let self = self, self.started, !self.isStreaming else { return }
            self.reconnectWorkItem?.cancel()
            self.reconnectWorkItem = nil
            self.attempt = 0
            self.connectLocked(strategy: 0)
        }
    }

    // MARK: - 路徑監控（判讀「有沒有乙太網路」）

    private func startPathMonitorsLocked() {
        let wired = NWPathMonitor(requiredInterfaceType: .wiredEthernet)
        wired.pathUpdateHandler = { [weak self] path in
            guard let self = self else { return }
            // 注意：眼鏡 DHCP 無 gateway 時 path.status 會是
            // unsatisfied，即使設定裡有乙太網路、介面有 IP。
            // satisfied 只當「剛出現可用路徑」的加速訊號，
            // 絕不能反過來判「找不到乙太網路」。
            let satisfied = (path.status == .satisfied)
            let wasSatisfied = self.wiredPathSatisfied
            self.wiredPathSatisfied = satisfied
            if satisfied && wasSatisfied == false {
                if !self.isStreaming && self.httpHeaderParsed == false {
                    self.reconnectWorkItem?.cancel()
                    self.reconnectWorkItem = nil
                    self.attempt = 0
                    self.connectLocked(strategy: 0)
                }
            }
        }
        wired.start(queue: queue)
        wiredMonitor = wired

        let general = NWPathMonitor()
        general.pathUpdateHandler = { [weak self] path in
            guard let self = self else { return }
            self.availableInterfaces = path.availableInterfaces
            // 介面簽名變化 = 插拔/換介面/DHCP 位址變化。舊連線綁的
            // NWInterface 物件此時已失效（重插連不上的主因之一），
            // 立刻用新介面物件重連；簽名沒變的一般 path 更新不打擾串流。
            let signature = self.currentEthernetSignature()
            if signature != self.ethernetSignature {
                let hadEthernet = !self.ethernetSignature.isEmpty
                self.ethernetSignature = signature
                if self.ethernetPresent() {
                    self.reconnectWorkItem?.cancel()
                    self.reconnectWorkItem = nil
                    self.attempt = 0
                    self.consecutive503 = 0
                    self.connectLocked(strategy: 0)
                } else if hadEthernet {
                    // 乙太網路剛消失（拔線）：立刻拆舊連線並進入
                    // 重連等待，不要等資料停滯看門狗。
                    self.emitWaitingForEthernet(detail: "USB 乙太網路已移除，等待重新插入")
                    self.scheduleReconnectLocked(delay: 1.0, nextStrategy: 0)
                }
            }
        }
        general.start(queue: queue)
        generalMonitor = general
    }

    private func fallbackCandidateInterface() -> NWInterface? {
        // CDC-NCM 若被 iOS 歸類為 .other，用它當 fallback；
        // 明確排除 Wi-Fi / 行動網路 / loopback，避免連錯網段。
        for interface in availableInterfaces {
            if interface.type == .other {
                return interface
            }
        }
        return nil
    }

    /// 乙太網路是否存在：看介面清單與本機 192.168.3.x 位址，
    /// 不看 NWPath satisfied（無 gateway 時必然 unsatisfied）。
    private func ethernetPresent() -> Bool {
        if availableInterfaces.contains(where: { $0.type == .wiredEthernet }) {
            return true
        }
        // .other 可能是 VPN/隧道，不能單獨算乙太網路（會讓拔線後
        // 仍誤判存在、重插時不觸發重連）；要有眼鏡網段本機位址
        // （且不在 Wi-Fi en0 上）才算。
        return localGogglesSubnetAddress() != nil
    }

    /// 目前乙太網路簽名：wired/other 介面名稱+型別與本機位址。
    private func currentEthernetSignature() -> String {
        let ifaces = availableInterfaces
            .filter { $0.type == .wiredEthernet || $0.type == .other }
            .map { "\($0.name):\(typeName($0.type))" }
            .sorted()
            .joined(separator: ",")
        let local = localGogglesSubnetAddress() ?? ""
        if ifaces.isEmpty && local.isEmpty { return "" }
        return ifaces + "|" + local
    }

    /// getifaddrs 掃本機 IPv4，找 192.168.3.x（眼鏡 DHCP 網段）。
    /// 回傳 "en3=192.168.3.200" 形式；沒有回 nil。
    private func localGogglesSubnetAddress() -> String? {
        var ifaddr: UnsafeMutablePointer<ifaddrs>?
        guard getifaddrs(&ifaddr) == 0, let first = ifaddr else { return nil }
        defer { freeifaddrs(ifaddr) }
        var cursor: UnsafeMutablePointer<ifaddrs>? = first
        while let current = cursor {
            defer { cursor = current.pointee.ifa_next }
            guard let addr = current.pointee.ifa_addr,
                  addr.pointee.sa_family == UInt8(AF_INET) else { continue }
            let name = String(cString: current.pointee.ifa_name)
            // en0 是 Wi-Fi：家裡區網若同為 192.168.3.x，en0 的位址
            // 不是眼鏡，算進來會誤判乙太網路存在、拔線不觸發重連。
            // utun/pdp_ip 是 VPN/行動網路，同樣排除。
            if name == "lo0" || name == "en0"
                || name.hasPrefix("utun") || name.hasPrefix("pdp_ip") { continue }
            var host = [CChar](repeating: 0, count: Int(NI_MAXHOST))
            if getnameinfo(addr, socklen_t(addr.pointee.sa_len),
                           &host, socklen_t(host.count),
                           nil, 0, NI_NUMERICHOST) == 0 {
                let ip = String(cString: host)
                if ip.hasPrefix("192.168.3.") {
                    return "\(name)=\(ip)"
                }
            }
        }
        return nil
    }

    private func interfacesDescription() -> String {
        var parts = availableInterfaces.map { interface -> String in
            return "\(interface.name)(\(typeName(interface.type)))"
        }
        if let local = localGogglesSubnetAddress() {
            parts.append(local)
        }
        return parts.isEmpty ? "-" : parts.joined(separator: ", ")
    }

    private func typeName(_ type: NWInterface.InterfaceType) -> String {
        switch type {
        case .wifi: return "Wi-Fi"
        case .wiredEthernet: return "Ethernet"
        case .cellular: return "Cellular"
        case .loopback: return "Loopback"
        case .other: return "Other"
        @unknown default: return "Unknown"
        }
    }

    // MARK: - 連線

    /// strategy: 0=指定乙太網路介面物件（無則禁 Wi-Fi/行動網路）
    /// 1=禁 Wi-Fi/行動網路/loopback
    /// 2=requiredInterfaceType .wiredEthernet（最後手段）
    /// 不用「不限制」策略：Wi-Fi 同為 192.168.3.x 時會連到別台裝置。
    private func connectLocked(strategy: Int) {
        guard started else { return }
        reconnectWorkItem?.cancel()
        reconnectWorkItem = nil
        teardownConnectionLocked()

        generation += 1
        let gen = generation
        strategyIndex = strategy
        connectionReady = false
        waitingSince = 0
        // 優先選帶眼鏡網段本機位址的那張介面（重插後名稱可能變），
        // 其次 wiredEthernet，最後 .other。
        let localName = localGogglesSubnetAddress()?
            .split(separator: "=").first.map(String.init)
        let specificInterface = (strategy == 0)
            ? (availableInterfaces.first(where: { $0.name == localName })
               ?? availableInterfaces.first(where: { $0.type == .wiredEthernet })
               ?? fallbackCandidateInterface())
            : nil
        usingFallbackInterface = (specificInterface != nil)
        if specificInterface != nil {
            triedFallbackInterface = true
        }

        parser.reset()
        renderer.resetForReconnect()
        httpHeaderParsed = false
        headerBuffer.removeAll()
        chunkedDecoder = nil
        httpOKAt = 0
        lastByteAt = 0
        isStreaming = false
        connectionStartedAt = CACurrentMediaTime()
        lastWaitingDetailAt = 0

        guard let endpointPort = NWEndpoint.Port(rawValue: port) else {
            emitStatus(headlineZh: "連線設定錯誤",
                       detailZh: "port \(port) 無效",
                       detailEn: "Invalid port",
                       isError: true, isStreaming: false)
            return
        }

        let parameters = NWParameters.tcp
        switch strategy {
        case 0:
            if let iface = specificInterface {
                parameters.requiredInterface = iface
            } else {
                parameters.prohibitedInterfaceTypes = [.wifi, .cellular, .loopback]
            }
        case 1:
            parameters.prohibitedInterfaceTypes = [.wifi, .cellular, .loopback]
        default:
            parameters.requiredInterfaceType = .wiredEthernet
        }
        if let tcpOptions = parameters.defaultProtocolStack.transportProtocol as? NWProtocolTCP.Options {
            tcpOptions.noDelay = true
            tcpOptions.connectionTimeout = 10
        }

        let conn = NWConnection(host: NWEndpoint.Host(host),
                                port: endpointPort,
                                using: parameters)
        connection = conn

        conn.stateUpdateHandler = { [weak self] state in
            guard let self = self else { return }
            // stateUpdateHandler 在 connection 啟動的 queue 上執行。
            guard gen == self.generation, self.connection === conn else { return }
            self.handleConnectionState(state, connection: conn, generation: gen)
        }
        conn.start(queue: queue)

        if ethernetPresent() {
            emitStatus(headlineZh: "已偵測乙太網路，連線中…",
                       detailZh: "介面 \(interfacesDescription())，策略 \(strategy) 連 \(host):\(port)",
                       detailEn: "Ethernet present, connecting (strategy \(strategy))",
                       isError: false, isStreaming: false)
        } else {
            emitWaitingForEthernet(detail: "介面清單 \(interfacesDescription())，無乙太網路、無 192.168.3.x 位址")
        }
    }

    private func teardownConnectionLocked() {
        if let conn = connection {
            conn.stateUpdateHandler = nil
            conn.cancel()
            connection = nil
        }
        isStreaming = false
        httpHeaderParsed = false
        audioRenderer.stop()
        connectionReady = false
        waitingSince = 0
    }

    private func handleConnectionState(_ state: NWConnection.State,
                                       connection conn: NWConnection,
                                       generation gen: Int) {
        switch state {
        case .setup, .preparing:
            if ethernetPresent() {
                emitStatus(headlineZh: "已偵測乙太網路，連線中…",
                           detailZh: "介面 \(interfacesDescription())，策略 \(strategyIndex) 連 \(host):\(port)",
                           detailEn: "Ethernet present, connecting",
                           isError: false, isStreaming: false)
            } else {
                emitWaitingForEthernet(detail: "介面清單 \(interfacesDescription())")
            }

        case .waiting(let error):
            // 已 ready/串流中轉 waiting = 路徑消失（拔線）。舊版只
            // 顯示狀態、等系統自動繼續，但綁的介面物件已失效，
            // 重插後永遠等不到；視為斷線立刻拆掉重連。
            if connectionReady || httpHeaderParsed || isStreaming {
                emitStatus(headlineZh: "USB 已斷線，等待重插…",
                           detailZh: "連線路徑消失（\(error)），重新插入後將自動重連",
                           detailEn: "USB path lost; will reconnect after replug",
                           isError: true, isStreaming: false)
                scheduleReconnectLocked(delay: 0.5, nextStrategy: 0)
                return
            }
            if waitingSince == 0 { waitingSince = CACurrentMediaTime() }
            // waiting = 目前沒有可用路徑。這是最重要的判讀分支：
            // 分清「無乙太網路」與「有介面但連不上」。
            if ethernetPresent() {
                emitStatus(headlineZh: "有乙太網路但連不上眼鏡",
                           detailZh: "介面 \(interfacesDescription())，策略 \(strategyIndex) 等待路徑（\(error)），將自動換策略。請確認：眼鏡 USB 直播 ON、設定 > 乙太網路有 192.168.3.x、設定 > 隱私權與安全性 > 本機網路已允許 CX10直播、PC 播放器已關（單一 viewer）",
                           detailEn: "Ethernet present but no route; rotating strategy. Check USB stream ON, 192.168.3.x IP, Local Network permission, single viewer",
                           isError: true, isStreaming: false)
            } else {
                emitWaitingForEthernet(detail: "介面清單 \(interfacesDescription())（\(error)）")
            }

        case .ready:
            connectionReady = true
            waitingSince = 0
            sendHTTPRequestLocked(connection: conn, generation: gen)
            receiveLoopLocked(connection: conn, generation: gen)

        case .failed(let error):
            emitStatus(headlineZh: "連線失敗",
                       detailZh: "連 \(host):\(port) 失敗（\(error)），將自動重連。請確認眼鏡 USB 直播已開啟、線材支援資料傳輸",
                       detailEn: "Connection failed; will retry",
                       isError: true, isStreaming: false)
            scheduleReconnectLocked(delay: nextBackoffDelay(), nextStrategy: (strategyIndex + 1) % 3)

        case .cancelled:
            break

        @unknown default:
            break
        }
    }

    private func sendHTTPRequestLocked(connection conn: NWConnection, generation gen: Int) {
        emitStatus(headlineZh: "已連上眼鏡，請求串流…",
                   detailZh: "GET \(path)（HTTP/1.1）",
                   detailEn: "Connected, requesting stream",
                   isError: false, isStreaming: false)
        let request = "GET \(path) HTTP/1.1\r\n" +
            "Host: \(host):\(port)\r\n" +
            "Accept: */*\r\n" +
            "Connection: close\r\n" +
            "User-Agent: CX10Stream/1.0.3 (iOS)\r\n" +
            "\r\n"
        let data = Data(request.utf8)
        conn.send(content: data,
                  contentContext: .defaultMessage,
                  isComplete: true,
                  completion: .contentProcessed { [weak self] error in
            guard let self = self else { return }
            guard gen == self.generation, self.connection === conn else { return }
            if let error = error {
                self.emitStatus(headlineZh: "送出請求失敗",
                                detailZh: "HTTP GET 送出失敗（\(error)），將自動重連",
                                detailEn: "Failed to send HTTP request; will retry",
                                isError: true, isStreaming: false)
                self.scheduleReconnectLocked(delay: self.nextBackoffDelay(), nextStrategy: (self.strategyIndex + 1) % 3)
            }
        })
    }

    private func receiveLoopLocked(connection conn: NWConnection, generation gen: Int) {
        conn.receive(minimumIncompleteLength: 1, maximumLength: 256 * 1024) { [weak self] data, _, isComplete, error in
            guard let self = self else { return }
            guard gen == self.generation, self.connection === conn else { return }

            if let data = data, !data.isEmpty {
                self.lastByteAt = CACurrentMediaTime()
                self.totalBytesReceived += data.count
                self.processReceivedDataLocked(data, generation: gen)
                // processReceivedDataLocked 可能已觸發重連（generation 改變），
                // 此時不要再對舊連線掛 receive。
                guard gen == self.generation, self.connection === conn else { return }
            }

            if let error = error {
                self.emitStatus(headlineZh: "串流中斷",
                                detailZh: "接收錯誤（\(error)），將自動重連",
                                detailEn: "Receive error; will retry",
                                isError: true, isStreaming: false)
                self.scheduleReconnectLocked(delay: self.nextBackoffDelay(), nextStrategy: (self.strategyIndex + 1) % 3)
                return
            }
            if isComplete {
                // server 關閉連線（EOF）。
                if self.httpHeaderParsed {
                    self.emitStatus(headlineZh: "眼鏡已結束串流",
                                    detailZh: "server 關閉連線，將自動重連",
                                    detailEn: "Server closed connection; will retry",
                                    isError: true, isStreaming: false)
                } else {
                    self.emitStatus(headlineZh: "連線被關閉",
                                    detailZh: "尚未收到 HTTP 回應就被關閉，將自動重連",
                                    detailEn: "Connection closed before HTTP response; will retry",
                                    isError: true, isStreaming: false)
                }
                self.scheduleReconnectLocked(delay: self.nextBackoffDelay(), nextStrategy: (self.strategyIndex + 1) % 3)
                return
            }
            self.receiveLoopLocked(connection: conn, generation: gen)
        }
    }

    // MARK: - HTTP 解析 + 串流餵入

    private func processReceivedDataLocked(_ data: Data, generation gen: Int) {
        if httpHeaderParsed {
            feedStreamDataLocked(data)
            return
        }

        headerBuffer.append(contentsOf: data)
        guard let headerEnd = findHeaderEnd(in: headerBuffer) else {
            if headerBuffer.count > 64 * 1024 {
                emitStatus(headlineZh: "HTTP 回應異常",
                           detailZh: "收到 \(headerBuffer.count) bytes 仍找不到 header 結尾，可能不是 HTTP server",
                           detailEn: "No HTTP header terminator found",
                           isError: true, isStreaming: false)
                scheduleReconnectLocked(delay: nextBackoffDelay(), nextStrategy: (strategyIndex + 1) % 3)
            }
            return
        }

        let headerBytes = Array(headerBuffer[0..<headerEnd.headerLength])
        let restBytes = Array(headerBuffer[headerEnd.totalLength...])
        headerBuffer.removeAll()

        let headerText = String(decoding: headerBytes, as: UTF8.self)
        let lines = headerText.components(separatedBy: "\n")
        let statusLine = (lines.first ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        let statusParts = statusLine.split(separator: " ")
        let statusCode = statusParts.count >= 2 ? (Int(statusParts[1]) ?? -1) : -1

        var headers: [String: String] = [:]
        for line in lines.dropFirst() {
            let trimmed = line.trimmingCharacters(in: .whitespacesAndNewlines)
            if let colon = trimmed.firstIndex(of: ":") {
                let key = String(trimmed[trimmed.startIndex..<colon])
                    .trimmingCharacters(in: .whitespaces).lowercased()
                let value = String(trimmed[trimmed.index(after: colon)...])
                    .trimmingCharacters(in: .whitespaces)
                headers[key] = value
            }
        }

        if statusCode != 200 {
            let bodySnippet = String(decoding: restBytes.prefix(200), as: UTF8.self)
                .replacingOccurrences(of: "\r", with: " ")
                .replacingOccurrences(of: "\n", with: " ")
                .trimmingCharacters(in: .whitespaces)
            if statusCode == 503 {
                // 重插後常見：眼鏡端舊 viewer 名額還沒釋放（死連線
                // 未被偵測）。1.5 秒重試並計數；持續占用才提示
                // 手動切換 USB 直播開關釋放名額。
                consecutive503 += 1
                let hint = consecutive503 >= 10
                    ? "已持續占用約 15 秒：請確認 PC 播放器已關，或將眼鏡 SYSTEM > USB 直播切 OFF 再 ON 釋放名額。"
                    : "眼鏡只允許單一 viewer，請先關閉 PC 或其他裝置的觀看；重插後名額釋放需數秒。"
                emitStatus(headlineZh: "串流已被占用 (503) 第 \(consecutive503) 次",
                           detailZh: "\(hint)1.5 秒後自動重試。\(bodySnippet)",
                           detailEn: "Single viewer only (attempt \(consecutive503)); retrying",
                           isError: true, isStreaming: false)
                scheduleReconnectLocked(delay: 1.5, nextStrategy: 0)
            } else {
                emitStatus(headlineZh: "HTTP 錯誤 \(statusCode)",
                           detailZh: "\(statusLine) \(bodySnippet)，將自動重連",
                           detailEn: "Unexpected HTTP status; will retry",
                           isError: true, isStreaming: false)
                scheduleReconnectLocked(delay: nextBackoffDelay(), nextStrategy: (strategyIndex + 1) % 3)
            }
            return
        }

        // HTTP 200：之後是 MPEG-TS（或 chunked 包裝）。
        consecutive503 = 0
        demuxer.reset()
        audioRenderer.reset()
        httpHeaderParsed = true
        httpOKAt = CACurrentMediaTime()
        attempt = 0
        let transferEncoding = (headers["transfer-encoding"] ?? "").lowercased()
        if transferEncoding.contains("chunked") {
            chunkedDecoder = HTTPChunkedDecoder()
        } else {
            chunkedDecoder = nil
        }
        emitWaitingForKeyframeLocked(force: true)

        if !restBytes.isEmpty {
            feedStreamDataLocked(Data(restBytes))
        }
    }

    /// 找 HTTP header 結尾（\r\n\r\n 或 \n\n）。
    /// 回傳 header 本體長度與含分隔符的總長度。
    private func findHeaderEnd(in bytes: [UInt8]) -> (headerLength: Int, totalLength: Int)? {
        let count = bytes.count
        if count >= 4 {
            var i = 0
            while i + 3 < count {
                if bytes[i] == 13 && bytes[i + 1] == 10 && bytes[i + 2] == 13 && bytes[i + 3] == 10 {
                    return (i, i + 4)
                }
                i += 1
            }
        }
        if count >= 2 {
            var i = 0
            while i + 1 < count {
                if bytes[i] == 10 && bytes[i + 1] == 10 {
                    return (i, i + 2)
                }
                i += 1
            }
        }
        return nil
    }

    private func feedStreamDataLocked(_ data: Data) {
        if let decoder = chunkedDecoder {
            let pieces = decoder.feed(data)
            for piece in pieces {
                demuxer.feed(piece)
            }
            if decoder.isComplete {
                emitStatus(headlineZh: "眼鏡已結束串流",
                           detailZh: "chunked 串流結束，將自動重連",
                           detailEn: "Chunked stream ended; will retry",
                           isError: true, isStreaming: false)
                scheduleReconnectLocked(delay: 0.5, nextStrategy: 0)
            } else if decoder.hasError {
                emitStatus(headlineZh: "串流格式錯誤",
                           detailZh: "chunked 解碼失敗，將自動重連",
                           detailEn: "Chunked decoding failed; will retry",
                           isError: true, isStreaming: false)
                scheduleReconnectLocked(delay: nextBackoffDelay(), nextStrategy: (strategyIndex + 1) % 3)
            }
        } else {
            demuxer.feed(data)
        }
    }

    private func handleAccessUnit(_ au: AccessUnit) {
        let result = renderer.submit(au)
        switch result {
        case .enqueued:
            if !isStreaming {
                isStreaming = true
                emitStatus(headlineZh: "串流中",
                           detailZh: "已收到畫面（\(renderer.videoWidth)x\(renderer.videoHeight)）",
                           detailEn: "Streaming",
                           isError: false, isStreaming: true)
            }
        case .droppedNoParameterSets, .droppedWaitingForKeyframe:
            if !isStreaming {
                emitWaitingForKeyframeLocked(force: false)
            }
        case .failed(let message):
            isStreaming = false
            emitStatus(headlineZh: "解碼錯誤，等下一個 keyframe",
                       detailZh: message,
                       detailEn: "Decode error; waiting for next keyframe",
                       isError: true, isStreaming: false)
        case .droppedLayerNotReady, .droppedStale:
            // 落後丟幀是正常低延遲策略，靠統計列的 dropped 數字判讀，
            // 不切換主狀態以免畫面閃爍。
            break
        }
    }

    // MARK: - 重連 / 看門狗

    private func nextBackoffDelay() -> Double {
        attempt += 1
        // 1, 2, 4, 5, 5, ... 秒
        let delay = min(pow(2.0, Double(attempt - 1)), 5.0)
        return max(1.0, delay)
    }

    private func scheduleReconnectLocked(delay: Double, nextStrategy: Int = 0) {
        guard started else { return }
        teardownConnectionLocked()
        reconnectWorkItem?.cancel()
        reconnectToken += 1
        let token = reconnectToken
        let item = DispatchWorkItem { [weak self] in
            guard let self = self, self.started, token == self.reconnectToken else { return }
            self.triedFallbackInterface = false
            self.connectLocked(strategy: nextStrategy % 3)
        }
        reconnectWorkItem = item
        queue.asyncAfter(deadline: .now() + delay, execute: item)
    }

    private func startWatchdogLocked() {
        let timer = DispatchSource.makeTimerSource(queue: queue)
        timer.schedule(deadline: .now() + 0.5, repeating: .milliseconds(500))
        timer.setEventHandler { [weak self] in
            guard let self = self else { return }
            self.watchdogTickLocked()
        }
        timer.resume()
        watchdog = timer
        lastStatsAt = CACurrentMediaTime()
        bytesAtLastStats = totalBytesReceived
        enqueuedAtLastStats = renderer.enqueuedCount
    }

    private func watchdogTickLocked() {
        guard started else { return }
        let now = CACurrentMediaTime()
        emitStatsLocked(now: now)

        // 連線 3 秒還沒 ready（卡 waiting 等 path satisfied 是
        // 無 gateway 乙太網路的典型症狀）：換下一個策略。
        // waiting 已持續 2.5 秒同樣換策略，不等滿 3 秒。
        if !connectionReady, !httpHeaderParsed,
           (now - connectionStartedAt > 3.0
            || (waitingSince > 0 && now - waitingSince > 2.5)) {
            connectLocked(strategy: (strategyIndex + 1) % 3)
            return
        }
        // 已 ready 但 4 秒沒收到 HTTP header：半開連線或連錯裝置，
        // 拆掉換策略（舊版只看資料停滯，header 未到時不會觸發）。
        if connectionReady, !httpHeaderParsed,
           now - connectionStartedAt > 4.0 {
            scheduleReconnectLocked(delay: 0.5,
                                    nextStrategy: (strategyIndex + 1) % 3)
            return
        }

        if httpHeaderParsed {
            let lastActivity = max(lastByteAt, httpOKAt)
            if now - lastActivity > 3.0 {
                // 已連上但 3 秒沒資料：拔線/server 停送/天空端斷線。
                // 用策略 0（目前介面物件）重連，不要盲目輪替。
                emitStatus(headlineZh: "串流停滯",
                           detailZh: "已連線但 3 秒沒有收到資料，將自動重連。請確認天空端已連線、眼鏡 USB 直播開啟中",
                           detailEn: "No data for 3s; reconnecting",
                           isError: true, isStreaming: false)
                scheduleReconnectLocked(delay: 0.5, nextStrategy: 0)
                return
            }
            if !isStreaming && now - httpOKAt > 5.0 {
                // 有資料但一直沒有可顯示畫面：更新判讀細節。
                emitWaitingForKeyframeLocked(force: false)
            }
        }
    }

    private func emitStatsLocked(now: Double) {
        let elapsed = now - lastStatsAt
        var stats = StreamStats()
        if elapsed > 0.1 {
            stats.fps = Double(renderer.enqueuedCount - enqueuedAtLastStats) / elapsed
            stats.mbps = Double(totalBytesReceived - bytesAtLastStats) * 8.0 / elapsed / 1000000.0
            lastStatsAt = now
            bytesAtLastStats = totalBytesReceived
            enqueuedAtLastStats = renderer.enqueuedCount
        }
        stats.width = renderer.videoWidth
        stats.height = renderer.videoHeight
        stats.enqueuedFrames = renderer.enqueuedCount
        stats.droppedFrames = renderer.droppedCount
        stats.nalCount = parser.nalCount
        stats.accessUnitCount = parser.accessUnitCount
        stats.idrCount = parser.idrCount
        stats.bytesReceived = totalBytesReceived
        stats.interfacesDescription = interfacesDescription()
        stats.parameterSetsDescription =
            "VPS \(parser.seenVPS ? "Y" : "-") SPS \(parser.seenSPS ? "Y" : "-") PPS \(parser.seenPPS ? "Y" : "-") AUD \(parser.seenAUD ? "Y" : "-")"
        stats.resyncCount = parser.resyncCount
        stats.audioFrames = audioRenderer.framesEnqueued
        delegate?.streamClient(self, didUpdateStats: stats)
    }

    // MARK: - 狀態訊息

    private func emitStatus(headlineZh: String, detailZh: String, detailEn: String,
                            isError: Bool, isStreaming: Bool) {
        let status = StreamStatus(headlineZh: headlineZh,
                                  detailZh: detailZh,
                                  detailEn: detailEn,
                                  isError: isError,
                                  isStreaming: isStreaming)
        delegate?.streamClient(self, didUpdateStatus: status)
    }

    private func emitWaitingForEthernet(detail: String) {
        emitStatus(headlineZh: "找不到 USB 乙太網路",
                   detailZh: "\(detail)。請確認：1) 眼鏡 SYSTEM > USB 直播已開啟 2) USB-C 線支援資料傳輸且已插好 3) iPhone 設定中出現「乙太網路」",
                   detailEn: "No wired Ethernet. Check goggles USB stream setting, data cable, and iOS Settings > Ethernet",
                   isError: true, isStreaming: false)
    }

    private func emitWaitingForKeyframeLocked(force: Bool) {
        let now = CACurrentMediaTime()
        if !force && now - lastWaitingDetailAt < 2.0 {
            return
        }
        lastWaitingDetailAt = now
        let detail = "已連線，等待 keyframe (IDR)… NAL \(parser.nalCount) / AU \(parser.accessUnitCount) / IDR \(parser.idrCount)；" +
            "VPS \(parser.seenVPS ? "Y" : "-") SPS \(parser.seenSPS ? "Y" : "-") PPS \(parser.seenPPS ? "Y" : "-")。" +
            "若長時間停在這裡，請確認天空端已連線並有畫面"
        emitStatus(headlineZh: "等待 keyframe…",
                   detailZh: detail,
                   detailEn: "Connected, waiting for IDR keyframe",
                   isError: false, isStreaming: false)
    }
}

// MARK: - HTTP chunked 解碼（增量）

/// Transfer-Encoding: chunked 的增量解碼器。
/// 目前眼鏡端預期送裸流，這是防禦性支援：若 server 改用 chunked，
/// 不解碼會把 chunk size 行餵進 Annex-B parser 造成損壞。
final class HTTPChunkedDecoder {
    private(set) var isComplete: Bool = false
    private(set) var hasError: Bool = false

    private enum State {
        case sizeLine
        case data(Int)          // 還剩多少 bytes
        case dataTerminator     // chunk 資料後的 CRLF
        case trailers           // 0-size chunk 後的 trailer 行
    }

    private var state: State = .sizeLine
    private var buffer: [UInt8] = []

    /// 餵入 bytes，回傳解出的 payload 片段（可能為空）。
    func feed(_ data: Data) -> [Data] {
        if isComplete || hasError { return [] }
        buffer.append(contentsOf: data)
        var output: [Data] = []

        while true {
            switch state {
            case .sizeLine:
                guard let lineEnd = findLineEnd(in: buffer) else {
                    if buffer.count > 8192 { hasError = true }
                    return output
                }
                let line = String(decoding: buffer[0..<lineEnd.lineLength], as: UTF8.self)
                buffer.removeFirst(lineEnd.totalLength)
                // chunk-size 後可能有 ;extension，只取分號前段。
                let sizeText = line.split(separator: ";").first
                    .map { String($0).trimmingCharacters(in: .whitespaces) } ?? ""
                guard let size = Int(sizeText, radix: 16), size >= 0 else {
                    hasError = true
                    return output
                }
                if size == 0 {
                    state = .trailers
                } else {
                    state = .data(size)
                }

            case .data(let remaining):
                if buffer.isEmpty {
                    return output
                }
                let take = min(remaining, buffer.count)
                output.append(Data(buffer[0..<take]))
                buffer.removeFirst(take)
                let left = remaining - take
                if left == 0 {
                    state = .dataTerminator
                } else {
                    state = .data(left)
                    return output
                }

            case .dataTerminator:
                // 期望 \r\n（容忍只有 \n），可能跨 chunk 只到一半。
                if buffer.isEmpty {
                    return output
                }
                if buffer[0] == 13 { // \r
                    if buffer.count < 2 {
                        return output // 等 \n 到齊再判斷
                    }
                    if buffer[1] == 10 {
                        buffer.removeFirst(2)
                    } else {
                        hasError = true
                        return output
                    }
                } else if buffer[0] == 10 { // \n
                    buffer.removeFirst(1)
                } else {
                    hasError = true
                    return output
                }
                state = .sizeLine

            case .trailers:
                guard let lineEnd = findLineEnd(in: buffer) else {
                    if buffer.count > 8192 {
                        // trailer 異常長：視為結束即可，不必報錯。
                        isComplete = true
                    }
                    return output
                }
                let isEmptyLine = (lineEnd.lineLength == 0)
                buffer.removeFirst(lineEnd.totalLength)
                if isEmptyLine {
                    isComplete = true
                    return output
                }
            }
        }
    }

    /// 找一行結尾（\n，容忍前面的 \r）。回傳行內容長度與含換行的總長度。
    private func findLineEnd(in bytes: [UInt8]) -> (lineLength: Int, totalLength: Int)? {
        var i = 0
        while i < bytes.count {
            if bytes[i] == 10 {
                var lineLength = i
                if lineLength > 0 && bytes[lineLength - 1] == 13 {
                    lineLength -= 1
                }
                return (lineLength, i + 1)
            }
            i += 1
        }
        return nil
    }
}
