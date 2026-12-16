import UIKit
import AVFoundation

/// 全螢幕橫向顯示 CX10 USB 直播畫面。
/// 上方狀態列顯示連線狀態 / fps / Mbps / 解析度（中文 + 英文小字），
/// 中央訊息在尚無畫面時顯示判讀分支（無乙太網路 / 503 / 等 keyframe…）。
final class ViewController: UIViewController, StreamClientDelegate {

    private let displayLayer = AVSampleBufferDisplayLayer()
    private var renderer: HEVCDisplayRenderer?
    private var client: StreamClient?

    private let statusBarView = UIView()
    private let headlineLabel = UILabel()
    private let statsLabel = UILabel()
    private let centerMessageLabel = UILabel()
    private let centerDetailLabel = UILabel()
    private let reconnectButton = UIButton(type: .system)
    private let infoButton = UIButton(type: .system)

    private var overlayVisible: Bool = true
    private var isStreamingNow: Bool = false

    override var prefersStatusBarHidden: Bool {
        return true
    }

    override var prefersHomeIndicatorAutoHidden: Bool {
        return true
    }

    override var supportedInterfaceOrientations: UIInterfaceOrientationMask {
        return .landscape
    }

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = .black

        // 保持螢幕亮（飛行中不能息屏）。
        UIApplication.shared.isIdleTimerDisabled = true

        setupDisplayLayer()
        setupOverlay()
        setupButtons()

        let renderer = HEVCDisplayRenderer(displayLayer: displayLayer)
        self.renderer = renderer
        let client = StreamClient(renderer: renderer)
        client.delegate = self
        self.client = client
        client.start()
        // 回到前景時若不在串流中立刻重連（重插後切回 app 的情境）。
        NotificationCenter.default.addObserver(
            self, selector: #selector(appBecameActive),
            name: UIApplication.didBecomeActiveNotification, object: nil)
    }

    override func viewDidLayoutSubviews() {
        super.viewDidLayoutSubviews()
        displayLayer.frame = view.bounds
    }

    override func viewWillAppear(_ animated: Bool) {
        super.viewWillAppear(animated)
        UIApplication.shared.isIdleTimerDisabled = true
    }

    // MARK: - UI 建立

    private func setupDisplayLayer() {
        displayLayer.videoGravity = .resizeAspect
        displayLayer.backgroundColor = UIColor.black.cgColor
        displayLayer.isOpaque = true
        displayLayer.frame = view.bounds
        view.layer.addSublayer(displayLayer)
    }

    private func setupOverlay() {
        statusBarView.backgroundColor = UIColor.black.withAlphaComponent(0.55)
        statusBarView.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(statusBarView)

        headlineLabel.textColor = .white
        headlineLabel.font = UIFont.boldSystemFont(ofSize: 17)
        headlineLabel.numberOfLines = 1
        headlineLabel.adjustsFontSizeToFitWidth = true
        headlineLabel.minimumScaleFactor = 0.7
        headlineLabel.text = "CX10 USB 直播"
        headlineLabel.translatesAutoresizingMaskIntoConstraints = false
        statusBarView.addSubview(headlineLabel)

        statsLabel.textColor = UIColor.white.withAlphaComponent(0.9)
        statsLabel.font = UIFont.monospacedDigitSystemFont(ofSize: 13, weight: .regular)
        statsLabel.numberOfLines = 2
        statsLabel.adjustsFontSizeToFitWidth = true
        statsLabel.minimumScaleFactor = 0.7
        statsLabel.text = "fps -  Mbps -  解析度 -"
        statsLabel.translatesAutoresizingMaskIntoConstraints = false
        statusBarView.addSubview(statsLabel)

        centerMessageLabel.textColor = .white
        centerMessageLabel.font = UIFont.boldSystemFont(ofSize: 26)
        centerMessageLabel.textAlignment = .center
        centerMessageLabel.numberOfLines = 0
        centerMessageLabel.text = "連線中…"
        centerMessageLabel.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(centerMessageLabel)

        centerDetailLabel.textColor = UIColor.white.withAlphaComponent(0.85)
        centerDetailLabel.font = UIFont.systemFont(ofSize: 15)
        centerDetailLabel.textAlignment = .center
        centerDetailLabel.numberOfLines = 0
        centerDetailLabel.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(centerDetailLabel)

        let safe = view.safeAreaLayoutGuide
        NSLayoutConstraint.activate([
            statusBarView.topAnchor.constraint(equalTo: safe.topAnchor, constant: 8),
            statusBarView.leadingAnchor.constraint(equalTo: safe.leadingAnchor, constant: 12),
            statusBarView.trailingAnchor.constraint(equalTo: safe.trailingAnchor, constant: -12),

            headlineLabel.topAnchor.constraint(equalTo: statusBarView.topAnchor, constant: 6),
            headlineLabel.leadingAnchor.constraint(equalTo: statusBarView.leadingAnchor, constant: 10),
            headlineLabel.trailingAnchor.constraint(equalTo: statusBarView.trailingAnchor, constant: -10),

            statsLabel.topAnchor.constraint(equalTo: headlineLabel.bottomAnchor, constant: 2),
            statsLabel.leadingAnchor.constraint(equalTo: statusBarView.leadingAnchor, constant: 10),
            statsLabel.trailingAnchor.constraint(equalTo: statusBarView.trailingAnchor, constant: -10),
            statsLabel.bottomAnchor.constraint(equalTo: statusBarView.bottomAnchor, constant: -6),

            centerMessageLabel.centerXAnchor.constraint(equalTo: view.centerXAnchor),
            centerMessageLabel.centerYAnchor.constraint(equalTo: view.centerYAnchor, constant: -30),
            centerMessageLabel.leadingAnchor.constraint(equalTo: safe.leadingAnchor, constant: 24),
            centerMessageLabel.trailingAnchor.constraint(equalTo: safe.trailingAnchor, constant: -24),

            centerDetailLabel.topAnchor.constraint(equalTo: centerMessageLabel.bottomAnchor, constant: 10),
            centerDetailLabel.centerXAnchor.constraint(equalTo: view.centerXAnchor),
            centerDetailLabel.leadingAnchor.constraint(equalTo: safe.leadingAnchor, constant: 24),
            centerDetailLabel.trailingAnchor.constraint(equalTo: safe.trailingAnchor, constant: -24)
        ])
        statusBarView.layer.cornerRadius = 8
    }

    private func setupButtons() {
        reconnectButton.setTitle("重新連線 Reconnect", for: .normal)
        reconnectButton.setTitleColor(.white, for: .normal)
        reconnectButton.titleLabel?.font = UIFont.systemFont(ofSize: 15, weight: .semibold)
        reconnectButton.backgroundColor = UIColor.black.withAlphaComponent(0.55)
        reconnectButton.layer.cornerRadius = 8
        reconnectButton.contentEdgeInsets = UIEdgeInsets(top: 8, left: 14, bottom: 8, right: 14)
        reconnectButton.translatesAutoresizingMaskIntoConstraints = false
        reconnectButton.addTarget(self, action: #selector(reconnectTapped), for: .touchUpInside)
        view.addSubview(reconnectButton)

        infoButton.setTitle("資訊 Info", for: .normal)
        infoButton.setTitleColor(.white, for: .normal)
        infoButton.titleLabel?.font = UIFont.systemFont(ofSize: 15, weight: .semibold)
        infoButton.backgroundColor = UIColor.black.withAlphaComponent(0.55)
        infoButton.layer.cornerRadius = 8
        infoButton.contentEdgeInsets = UIEdgeInsets(top: 8, left: 14, bottom: 8, right: 14)
        infoButton.translatesAutoresizingMaskIntoConstraints = false
        infoButton.addTarget(self, action: #selector(infoTapped), for: .touchUpInside)
        view.addSubview(infoButton)

        let safe = view.safeAreaLayoutGuide
        NSLayoutConstraint.activate([
            reconnectButton.trailingAnchor.constraint(equalTo: safe.trailingAnchor, constant: -12),
            reconnectButton.bottomAnchor.constraint(equalTo: safe.bottomAnchor, constant: -12),
            infoButton.leadingAnchor.constraint(equalTo: safe.leadingAnchor, constant: 12),
            infoButton.bottomAnchor.constraint(equalTo: safe.bottomAnchor, constant: -12)
        ])
    }

    @objc private func appBecameActive() {
        client?.appBecameActive()
    }

    @objc private func reconnectTapped() {
        client?.reconnectNow()
    }

    @objc private func infoTapped() {
        overlayVisible = !overlayVisible
        statusBarView.isHidden = !overlayVisible
        // 中央訊息在串流中本來就隱藏；切換資訊時不強制顯示，
        // 避免飛行中遮擋畫面。無畫面時中央訊息永遠顯示（判讀用）。
        if isStreamingNow {
            centerMessageLabel.isHidden = true
            centerDetailLabel.isHidden = true
        }
    }

    // MARK: - StreamClientDelegate（回呼在 network queue，需切回 main）

    func streamClient(_ client: StreamClient, didUpdateStatus status: StreamStatus) {
        DispatchQueue.main.async { [weak self] in
            guard let self = self else { return }
            self.isStreamingNow = status.isStreaming
            self.headlineLabel.text = status.headlineZh
            self.headlineLabel.textColor = status.isError
                ? UIColor(red: 1.0, green: 0.45, blue: 0.4, alpha: 1.0)
                : .white
            if status.isStreaming {
                self.centerMessageLabel.isHidden = true
                self.centerDetailLabel.isHidden = true
            } else {
                self.centerMessageLabel.isHidden = false
                self.centerDetailLabel.isHidden = false
                self.centerMessageLabel.text = status.headlineZh
                self.centerDetailLabel.text = status.detailZh + "\n" + status.detailEn
            }
        }
    }

    func streamClient(_ client: StreamClient, didUpdateStats stats: StreamStats) {
        DispatchQueue.main.async { [weak self] in
            guard let self = self else { return }
            let resolution = stats.width > 0 ? "\(stats.width)x\(stats.height)" : "-"
            let fpsText = String(format: "%.1f", stats.fps)
            let mbpsText = String(format: "%.2f", stats.mbps)
            self.statsLabel.text =
                "fps \(fpsText)   \(mbpsText) Mbps   解析度 \(resolution)   " +
                "幀 \(stats.enqueuedFrames) 丟 \(stats.droppedFrames)\n" +
                "NAL \(stats.nalCount) AU \(stats.accessUnitCount) IDR \(stats.idrCount) 音訊幀 \(stats.audioFrames)  " +
                "\(stats.parameterSetsDescription)  介面 \(stats.interfacesDescription)"
        }
    }
}
