import Foundation
import Network
import QuartzCore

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
/// - HTTP 用手寫 GET /stream.h265，解析完 header 後直接讀裸
///   Annex-B H.265。另支援 Transfer-Encoding: chunked 的解碼
///   （以防眼鏡端 server 之後改用 chunked；目前預期是裸流）。
/// - 若 wiredEthernet 一直等不到、但系統有 .other 介面
///   （CDC-NCM 在 iOS 上被歸類成 other 的可能性），6 秒後會
///   改用 requiredInterface 指定該介面重試一次，並在畫面明示。
///   注意 requiredInterfaceType 的預設值就是 .other（代表不指定），
///   所以 fallback 必須用 requiredInterface 指定介面物件，
///   不能只把 requiredInterfaceType 設成 .other。
/// - 執行緒：所有內部狀態都在 networkQueue（serial）上，
///   delegate 回呼也從該 queue 發出，UI 端自行切回 main。
final class StreamClient {

    weak var delegate: StreamClientDelegate?

    private let host = "192.168.3.1"
    private let port: UInt16 = 8080
    private let path = "/stream.h265"

    private let queue = DispatchQueue(label: "cx10.usbstream.network")
    private let parser = AnnexBParser()
    private let renderer: HEVCDisplayRenderer

    private var connection: NWConnection?
    private var generation: Int = 0
    private var reconnectWorkItem: DispatchWorkItem?
    private var reconnectToken: Int = 0
    private var attempt: Int = 0
    private var triedFallbackInterface: Bool = false
    private var usingFallbackInterface: Bool = false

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
    }

    // MARK: - 公開控制（可從任意執行緒呼叫）

    func start() {
        queue.async { [weak self] in
            guard let self = self, !self.started else { return }
            self.started = true
            self.startPathMonitorsLocked()
            self.startWatchdogLocked()
            self.connectLocked(fallbackInterface: nil)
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

    /// 使用者按「重新連線」：立即取消現有連線、重置退避，從 wiredEthernet 重新開始。
    func reconnectNow() {
        queue.async { [weak self] in
            guard let self = self, self.started else { return }
            self.reconnectWorkItem?.cancel()
            self.reconnectWorkItem = nil
            self.attempt = 0
            self.triedFallbackInterface = false
            self.connectLocked(fallbackInterface: nil)
        }
    }

    // MARK: - 路徑監控（判讀「有沒有乙太網路」）

    private func startPathMonitorsLocked() {
        let wired = NWPathMonitor(requiredInterfaceType: .wiredEthernet)
        wired.pathUpdateHandler = { [weak self] path in
            guard let self = self else { return }
            // pathUpdateHandler 在我們指定的 queue 上執行（network queue）。
            let satisfied = (path.status == .satisfied)
            let wasSatisfied = self.wiredPathSatisfied
            self.wiredPathSatisfied = satisfied
            if satisfied && wasSatisfied == false {
                // 乙太網路剛出現（false -> true；首次回報 nil -> true 不算，
                // 避免 app 啟動時把剛建立的連線立刻拆掉重連，
                // 撞上眼鏡單一 viewer 的釋放延遲）：
                // 若還沒在串流，立即重連，不必等 waiting 狀態自己恢復。
                if !self.isStreaming && self.httpHeaderParsed == false {
                    self.reconnectWorkItem?.cancel()
                    self.reconnectWorkItem = nil
                    self.attempt = 0
                    self.triedFallbackInterface = false
                    self.connectLocked(fallbackInterface: nil)
                }
            } else if !satisfied && wasSatisfied != false {
                // 乙太網路消失（拔線 / 眼鏡關閉 USB 直播），
                // 或首次回報就沒有乙太網路（wasSatisfied == nil）。
                if wasSatisfied == true && (self.isStreaming || self.httpHeaderParsed) {
                    self.teardownConnectionLocked()
                    self.emitWaitingForEthernet(detail: "USB 乙太網路已中斷")
                    self.scheduleReconnectLocked(delay: 1.0)
                } else if !self.isStreaming && !self.httpHeaderParsed && !self.usingFallbackInterface {
                    self.emitWaitingForEthernet(detail: "找不到 USB 乙太網路介面")
                }
            }
        }
        wired.start(queue: queue)
        wiredMonitor = wired

        let general = NWPathMonitor()
        general.pathUpdateHandler = { [weak self] path in
            guard let self = self else { return }
            self.availableInterfaces = path.availableInterfaces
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

    private func interfacesDescription() -> String {
        if availableInterfaces.isEmpty {
            return "-"
        }
        let parts = availableInterfaces.map { interface -> String in
            return "\(interface.name)(\(typeName(interface.type)))"
        }
        return parts.joined(separator: ", ")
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

    private func connectLocked(fallbackInterface: NWInterface?) {
        guard started else { return }
        reconnectWorkItem?.cancel()
        reconnectWorkItem = nil
        teardownConnectionLocked()

        generation += 1
        let gen = generation
        usingFallbackInterface = (fallbackInterface != nil)
        if fallbackInterface != nil {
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
        if let fallback = fallbackInterface {
            parameters.requiredInterface = fallback
            parameters.prohibitedInterfaceTypes = [.wifi, .cellular, .loopback]
        } else {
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

        if fallbackInterface != nil {
            emitStatus(headlineZh: "改用 Other 介面嘗試連線…",
                       detailZh: "wiredEthernet 等不到，改指定 \(fallbackInterface?.name ?? "other") 介面連 \(host):\(port)（實驗性 fallback）",
                       detailEn: "Trying fallback interface (CDC-NCM may be classified as Other)",
                       isError: false, isStreaming: false)
        } else if wiredPathSatisfied == false {
            emitWaitingForEthernet(detail: "找不到 USB 乙太網路介面")
        } else {
            emitStatus(headlineZh: "連線中…",
                       detailZh: "經 USB 乙太網路連 \(host):\(port)",
                       detailEn: "Connecting via wired Ethernet",
                       isError: false, isStreaming: false)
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
    }

    private func handleConnectionState(_ state: NWConnection.State,
                                       connection conn: NWConnection,
                                       generation gen: Int) {
        switch state {
        case .setup, .preparing:
            if wiredPathSatisfied == false && !usingFallbackInterface {
                emitWaitingForEthernet(detail: "找不到 USB 乙太網路介面")
            } else {
                emitStatus(headlineZh: "連線中…",
                           detailZh: "經 USB 乙太網路連 \(host):\(port)",
                           detailEn: "Connecting via wired Ethernet",
                           isError: false, isStreaming: false)
            }

        case .waiting(let error):
            // waiting = 目前沒有可用路徑，系統會在路徑出現時自動繼續。
            // 這是最重要的判讀分支：分清「無乙太網路」與「有介面但連不上」。
            if wiredPathSatisfied == false && !usingFallbackInterface {
                emitWaitingForEthernet(detail: "找不到 USB 乙太網路介面（\(error)）")
            } else {
                emitStatus(headlineZh: "有介面但連不上眼鏡",
                           detailZh: "連 \(host):\(port) 等待路徑中（\(error)）。請確認眼鏡 USB 直播已開啟、iPhone 已取得 IP（設定 > 乙太網路）",
                           detailEn: "Interface present but no route to goggles; check DHCP/IP and goggles USB stream setting",
                           isError: true, isStreaming: false)
            }

        case .ready:
            sendHTTPRequestLocked(connection: conn, generation: gen)
            receiveLoopLocked(connection: conn, generation: gen)

        case .failed(let error):
            emitStatus(headlineZh: "連線失敗",
                       detailZh: "連 \(host):\(port) 失敗（\(error)），將自動重連。請確認眼鏡 USB 直播已開啟、線材支援資料傳輸",
                       detailEn: "Connection failed; will retry",
                       isError: true, isStreaming: false)
            scheduleReconnectLocked(delay: nextBackoffDelay())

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
            "User-Agent: CX10Stream/1.0 (iOS)\r\n" +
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
                self.scheduleReconnectLocked(delay: self.nextBackoffDelay())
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
                self.scheduleReconnectLocked(delay: self.nextBackoffDelay())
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
                self.scheduleReconnectLocked(delay: self.nextBackoffDelay())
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
                scheduleReconnectLocked(delay: nextBackoffDelay())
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
                emitStatus(headlineZh: "串流已被占用 (503)",
                           detailZh: "眼鏡只允許單一 viewer，請先關閉 PC 或其他裝置的觀看，3 秒後自動重試。\(bodySnippet)",
                           detailEn: "Single viewer only; close the other viewer first",
                           isError: true, isStreaming: false)
                scheduleReconnectLocked(delay: 3.0)
            } else {
                emitStatus(headlineZh: "HTTP 錯誤 \(statusCode)",
                           detailZh: "\(statusLine) \(bodySnippet)，將自動重連",
                           detailEn: "Unexpected HTTP status; will retry",
                           isError: true, isStreaming: false)
                scheduleReconnectLocked(delay: nextBackoffDelay())
            }
            return
        }

        // HTTP 200：之後是裸 Annex-B H.265（或 chunked 包裝）。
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
                parser.feed(piece)
            }
            if decoder.isComplete {
                emitStatus(headlineZh: "眼鏡已結束串流",
                           detailZh: "chunked 串流結束，將自動重連",
                           detailEn: "Chunked stream ended; will retry",
                           isError: true, isStreaming: false)
                scheduleReconnectLocked(delay: 1.0)
            } else if decoder.hasError {
                emitStatus(headlineZh: "串流格式錯誤",
                           detailZh: "chunked 解碼失敗，將自動重連",
                           detailEn: "Chunked decoding failed; will retry",
                           isError: true, isStreaming: false)
                scheduleReconnectLocked(delay: nextBackoffDelay())
            }
        } else {
            parser.feed(data)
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

    private func scheduleReconnectLocked(delay: Double) {
        guard started else { return }
        teardownConnectionLocked()
        reconnectWorkItem?.cancel()
        reconnectToken += 1
        let token = reconnectToken
        let item = DispatchWorkItem { [weak self] in
            guard let self = self, self.started, token == self.reconnectToken else { return }
            self.triedFallbackInterface = false
            self.connectLocked(fallbackInterface: nil)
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

        // wiredEthernet 等太久且有 .other 介面：試一次 fallback。
        if !usingFallbackInterface,
           !triedFallbackInterface,
           !httpHeaderParsed,
           wiredPathSatisfied != true,
           now - connectionStartedAt > 6.0,
           let candidate = fallbackCandidateInterface() {
            connectLocked(fallbackInterface: candidate)
            return
        }

        if httpHeaderParsed {
            let lastActivity = max(lastByteAt, httpOKAt)
            if now - lastActivity > 5.0 {
                // 已連上但 5 秒沒資料：server 停送 / 天空端斷線等。
                emitStatus(headlineZh: "串流停滯",
                           detailZh: "已連線但 5 秒沒有收到資料，將自動重連。請確認天空端已連線、眼鏡 USB 直播開啟中",
                           detailEn: "No data for 5s; reconnecting",
                           isError: true, isStreaming: false)
                scheduleReconnectLocked(delay: 1.0)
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
