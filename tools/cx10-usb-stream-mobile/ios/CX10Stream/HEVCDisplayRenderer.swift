import Foundation
import AVFoundation
import CoreMedia
import QuartzCore

/// 把 AccessUnit 轉成 CMSampleBuffer 並餵給 AVSampleBufferDisplayLayer。
///
/// 要點：
/// - Format description 由 VPS/SPS/PPS 用
///   CMVideoFormatDescriptionCreateFromHEVCParameterSets 建立，
///   parameter sets 傳「原始 NAL（含 emulation prevention bytes、
///   不含 start code）」。Apple 文件明載 parameter set 資料可來自
///   raw NAL units 且「needs to include emulation prevention bytes
///   as necessary」，支援 type 32/33/34（及 39/40），且三種至少各一。
///   所以不要自己先做 emulation-prevention removal。
/// - Sample data 是 AVCC 格式：每個 NAL 前加 4-byte big-endian 長度。
///   nalUnitHeaderLength 傳 4，與這個長度欄位大小一致。
/// - PTS 用到達時間（host clock / CACurrentMediaTime 時間軸），
///   controlTimebase 以 host clock 為 source 並錨定到同一時間軸，
///   所以畫面到達即顯示，不做平滑緩衝（FPV 低延遲優先）。
/// - 落後控制：layer 佇列滿（isReadyForMoreMediaData == false）或
///   AU 組裝耗時過久時，丟棄並等下一個 IDR，避免延遲累積；
///   丟掉任何一張 VCL 後參考鏈已斷，必須等 IDR 才能恢復。
/// - 執行緒：所有方法必須在同一個 serial queue 呼叫
///   （StreamClient 的 network queue）。displayLayer 本身的
///   frame 設定在 main thread，由 ViewController 負責。
final class HEVCDisplayRenderer {

    enum SubmitResult {
        case enqueued
        case droppedWaitingForKeyframe
        case droppedNoParameterSets
        case droppedLayerNotReady
        case droppedStale
        case failed(String)
    }

    let displayLayer: AVSampleBufferDisplayLayer

    /// 解析度（由 format description 讀出），尚未建立時為 nil。
    private(set) var videoWidth: Int = 0
    private(set) var videoHeight: Int = 0

    private(set) var enqueuedCount: Int = 0
    private(set) var droppedCount: Int = 0
    private(set) var flushCount: Int = 0
    private(set) var lastErrorMessage: String?

    private var vps: Data?
    private var sps: Data?
    private var pps: Data?
    private var formatDescription: CMVideoFormatDescription?
    /// 目前 formatDescription 是由哪組 parameter sets 建的（比對變化用）。
    private var activeVPS: Data?
    private var activeSPS: Data?
    private var activePPS: Data?

    private var waitingForKeyframe: Bool = true
    private var consecutiveLayerNotReady: Int = 0
    private var lastPTSSeconds: Double = 0
    private var lastEnqueueAt: Double = 0
    private var estimatedFrameDuration: Double = 1.0 / 60.0

    /// AU 從第一張 VCL 到組完若超過這個秒數，視為已過時（網路停頓後
    /// 突發補送等），丟棄並等 IDR。正常 60fps 下組裝約一幀時間，
    /// 大 IDR 在低碼率下也遠低於此值。
    private let staleThresholdSeconds: Double = 0.40

    init(displayLayer: AVSampleBufferDisplayLayer) {
        self.displayLayer = displayLayer
        setupTimebase()
    }

    // MARK: - Timebase

    private func setupTimebase() {
        var timebase: CMTimebase?
        let status = CMTimebaseCreateWithSourceClock(
            allocator: kCFAllocatorDefault,
            sourceClock: CMClockGetHostTimeClock(),
            timebaseOut: &timebase)
        if status == noErr, let tb = timebase {
            // 把 timebase 的「現在」錨定到 host clock 的現在，
            // 之後 timebase 時間 == host 時間，PTS 直接用到達時間即可。
            let now = CACurrentMediaTime()
            CMTimebaseSetTime(tb, time: CMTime(seconds: now, preferredTimescale: 1000000))
            CMTimebaseSetRate(tb, rate: 1.0)
            displayLayer.controlTimebase = tb
        } else {
            // 建立失敗時不設 controlTimebase：Apple 文件載明此時
            // PTS 以 host time clock（mach_absolute_time）解讀，
            // 與我們的 PTS 時間軸相同，仍可正常顯示。
            lastErrorMessage = "CMTimebase 建立失敗 (OSStatus \(status))，改用 host clock 解讀 PTS"
        }
    }

    /// 重連 / flush 後重新錨定 timebase，避免舊時間軸造成畫面被判過期。
    private func reanchorTimebase() {
        if let tb = displayLayer.controlTimebase {
            let now = CACurrentMediaTime()
            CMTimebaseSetTime(tb, time: CMTime(seconds: now, preferredTimescale: 1000000))
            CMTimebaseSetRate(tb, rate: 1.0)
        }
        lastPTSSeconds = 0
    }

    // MARK: - 重置

    /// 斷線重連時呼叫：清掉 layer 佇列、等下一個 IDR。
    /// 保留已知的 parameter sets 與 format description：
    /// 若重連後 IDR 先到而 parameter sets 還沒重送，仍能解碼；
    /// 若新 parameter sets 不同，submit 時會偵測並重建。
    func resetForReconnect() {
        displayLayer.flush()
        flushCount += 1
        waitingForKeyframe = true
        consecutiveLayerNotReady = 0
        reanchorTimebase()
    }

    // MARK: - 提交 AU

    func submit(_ au: AccessUnit) -> SubmitResult {
        // 1. 先吸收這個 AU 帶的 parameter sets（通常在 IDR 前）。
        var parameterSetsChanged = false
        for nal in au.nals {
            switch nal.type {
            case 32:
                if vps != nal.data { vps = nal.data; parameterSetsChanged = true }
            case 33:
                if sps != nal.data { sps = nal.data; parameterSetsChanged = true }
            case 34:
                if pps != nal.data { pps = nal.data; parameterSetsChanged = true }
            default:
                break
            }
        }

        // 2. Parameter sets 變了（或還沒有 format description）就重建。
        let needsFormatDescription =
            formatDescription == nil ||
            activeVPS != vps || activeSPS != sps || activePPS != pps
        if needsFormatDescription {
            guard let v = vps, let s = sps, let p = pps else {
                droppedCount += 1
                return .droppedNoParameterSets
            }
            if let error = rebuildFormatDescription(vps: v, sps: s, pps: p) {
                droppedCount += 1
                return .failed(error)
            }
            if parameterSetsChanged && au.isIDR == false {
                // 解析度 / 參數中途改變但這張不是 IDR：參考鏈不可靠，
                // flush 後等下一個 IDR。
                displayLayer.flush()
                flushCount += 1
                waitingForKeyframe = true
                reanchorTimebase()
            }
        }

        // 3. Layer 要求 flush 才能繼續解碼（例如進背景後資源被收回）。
        if displayLayer.requiresFlushToResumeDecoding {
            displayLayer.flush()
            flushCount += 1
            waitingForKeyframe = true
            reanchorTimebase()
        }
        if displayLayer.status == .failed {
            let detail = displayLayer.error.map { "\($0)" } ?? "unknown"
            displayLayer.flush()
            flushCount += 1
            waitingForKeyframe = true
            reanchorTimebase()
            lastErrorMessage = "Display layer 解碼失敗，已 flush 等 IDR：\(detail)"
            droppedCount += 1
            return .failed(lastErrorMessage ?? "display layer failed")
        }

        // 4. 等 keyframe 期間，非 IDR 一律丟棄。
        if waitingForKeyframe && !au.isIDR {
            droppedCount += 1
            return .droppedWaitingForKeyframe
        }

        // 5. 過時 AU（組裝太久）丟棄並等 IDR，避免顯示舊畫面累積延遲。
        //    IDR 本身若過時也丟：下一個 IDR 會是更新的畫面。
        let now = CACurrentMediaTime()
        if au.completedAt - au.firstVCLArrival > staleThresholdSeconds {
            waitingForKeyframe = true
            droppedCount += 1
            return .droppedStale
        }

        // 6. Layer 佇列滿：解碼跟不上。丟棄這張並等 IDR；
        //    連續多次不 ready 就 flush 清佇列，加速回到即時畫面。
        if !displayLayer.isReadyForMoreMediaData {
            consecutiveLayerNotReady += 1
            waitingForKeyframe = true
            droppedCount += 1
            if consecutiveLayerNotReady >= 30 {
                displayLayer.flush()
                flushCount += 1
                consecutiveLayerNotReady = 0
                reanchorTimebase()
            }
            return .droppedLayerNotReady
        }
        consecutiveLayerNotReady = 0

        // 7. 組 AVCC sample 並 enqueue。
        guard let format = formatDescription else {
            droppedCount += 1
            return .droppedNoParameterSets
        }
        let avcc = makeAVCCData(from: au)
        if avcc.isEmpty {
            droppedCount += 1
            return .failed("AU 內沒有可送的 NAL")
        }

        // PTS：到達時間，但不早於現在（AU 組完已落後約一幀，
        // 用過去 PTS 可能被 layer 當過期幀丟掉），且嚴格遞增。
        var ptsSeconds = max(au.completedAt, now)
        if ptsSeconds <= lastPTSSeconds {
            ptsSeconds = lastPTSSeconds + 0.001
        }

        // duration 用實測幀間隔估計（夾在 1/240 ~ 1/10 秒）。
        if lastEnqueueAt > 0 {
            let interval = now - lastEnqueueAt
            if interval > 0.001 && interval < 0.5 {
                estimatedFrameDuration = min(max(interval, 1.0 / 240.0), 0.1)
            }
        }

        guard let sample = makeSampleBuffer(avcc: avcc,
                                            format: format,
                                            ptsSeconds: ptsSeconds,
                                            durationSeconds: estimatedFrameDuration,
                                            isIDR: au.isIDR) else {
            droppedCount += 1
            return .failed(lastErrorMessage ?? "CMSampleBuffer 建立失敗")
        }

        displayLayer.enqueue(sample)
        lastPTSSeconds = ptsSeconds
        lastEnqueueAt = now
        enqueuedCount += 1
        if au.isIDR {
            waitingForKeyframe = false
        }
        return .enqueued
    }

    // MARK: - Format description

    /// 成功回傳 nil，失敗回傳錯誤訊息。
    private func rebuildFormatDescription(vps: Data, sps: Data, pps: Data) -> String? {
        let sets = [vps, sps, pps]

        // 把 parameter sets 複製到 C 緩衝區，取得穩定的指標陣列。
        // （Data 的內部指標只在 withUnsafeBytes 閉包內有效，
        //   三組巢狀閉包可讀性差，手動 allocate 較保守清楚。）
        var buffers: [UnsafeMutablePointer<UInt8>] = []
        buffers.reserveCapacity(sets.count)
        for data in sets {
            let pointer = UnsafeMutablePointer<UInt8>.allocate(capacity: max(1, data.count))
            if data.count > 0 {
                data.copyBytes(to: pointer, count: data.count)
            }
            buffers.append(pointer)
        }
        defer {
            for pointer in buffers {
                pointer.deallocate()
            }
        }

        var pointers: [UnsafePointer<UInt8>] = buffers.map { UnsafePointer<UInt8>($0) }
        var sizes: [Int] = sets.map { $0.count }
        var newFormat: CMFormatDescription?

        // parameter sets 傳 raw NAL（含 emulation prevention bytes、
        // 不含 start code）；nalUnitHeaderLength=4 對應 AVCC 長度欄位。
        let status = CMVideoFormatDescriptionCreateFromHEVCParameterSets(
            allocator: kCFAllocatorDefault,
            parameterSetCount: sets.count,
            parameterSetPointers: &pointers,
            parameterSetSizes: &sizes,
            nalUnitHeaderLength: 4,
            extensions: nil,
            formatDescriptionOut: &newFormat)

        guard status == noErr, let format = newFormat else {
            let message = "建立 HEVC format description 失敗 (OSStatus \(status))；" +
                "VPS \(vps.count)B / SPS \(sps.count)B / PPS \(pps.count)B"
            lastErrorMessage = message
            return message
        }

        formatDescription = format
        activeVPS = vps
        activeSPS = sps
        activePPS = pps
        let dimensions = CMVideoFormatDescriptionGetDimensions(format)
        videoWidth = Int(dimensions.width)
        videoHeight = Int(dimensions.height)
        return nil
    }

    // MARK: - AVCC / Sample buffer

    private func makeAVCCData(from au: AccessUnit) -> Data {
        var total = 0
        for nal in au.nals {
            total += 4 + nal.data.count
        }
        var avcc = Data()
        avcc.reserveCapacity(total)
        for nal in au.nals {
            // AUD 已在 parser 剔除；這裡再擋一次以防萬一。
            if nal.type == 35 { continue }
            let length = UInt32(nal.data.count)
            let header: [UInt8] = [
                UInt8((length >> 24) & 0xFF),
                UInt8((length >> 16) & 0xFF),
                UInt8((length >> 8) & 0xFF),
                UInt8(length & 0xFF)
            ]
            avcc.append(contentsOf: header)
            avcc.append(nal.data)
        }
        return avcc
    }

    private func makeSampleBuffer(avcc: Data,
                                  format: CMVideoFormatDescription,
                                  ptsSeconds: Double,
                                  durationSeconds: Double,
                                  isIDR: Bool) -> CMSampleBuffer? {
        var blockBuffer: CMBlockBuffer?
        var status = CMBlockBufferCreateWithMemoryBlock(
            allocator: nil,
            memoryBlock: nil,
            blockLength: avcc.count,
            blockAllocator: nil,
            customBlockSource: nil,
            offsetToData: 0,
            dataLength: avcc.count,
            flags: kCMBlockBufferAssureMemoryNowFlag,
            blockBufferOut: &blockBuffer)
        guard status == noErr, let block = blockBuffer else {
            lastErrorMessage = "CMBlockBufferCreateWithMemoryBlock 失敗 (OSStatus \(status))"
            return nil
        }

        status = avcc.withUnsafeBytes { raw -> OSStatus in
            guard let baseAddress = raw.baseAddress else {
                return OSStatus(-1)
            }
            return CMBlockBufferReplaceDataBytes(
                with: baseAddress,
                blockBuffer: block,
                offsetIntoDestination: 0,
                dataLength: avcc.count)
        }
        guard status == noErr else {
            lastErrorMessage = "CMBlockBufferReplaceDataBytes 失敗 (OSStatus \(status))"
            return nil
        }

        var timing = CMSampleTimingInfo(
            duration: CMTime(seconds: durationSeconds, preferredTimescale: 1000000),
            presentationTimeStamp: CMTime(seconds: ptsSeconds, preferredTimescale: 1000000),
            decodeTimeStamp: CMTime.invalid)

        var sampleSize = avcc.count
        var sampleBuffer: CMSampleBuffer?
        status = CMSampleBufferCreateReady(
            allocator: nil,
            dataBuffer: block,
            formatDescription: format,
            sampleCount: 1,
            sampleTimingEntryCount: 1,
            sampleTimingArray: &timing,
            sampleSizeEntryCount: 1,
            sampleSizeArray: &sampleSize,
            sampleBufferOut: &sampleBuffer)
        guard status == noErr, let sample = sampleBuffer else {
            lastErrorMessage = "CMSampleBufferCreateReady 失敗 (OSStatus \(status))"
            return nil
        }

        if !isIDR {
            // 標記非 sync sample，幫助解碼器在丟幀時做正確取捨。
            // kCMSampleAttachmentKey_* 必須經 sample attachments array 設定。
            if let attachments = CMSampleBufferGetSampleAttachmentsArray(sample, createIfNecessary: true),
               CFArrayGetCount(attachments) > 0 {
                let dict = unsafeBitCast(CFArrayGetValueAtIndex(attachments, 0),
                                         to: CFMutableDictionary.self)
                CFDictionarySetValue(
                    dict,
                    Unmanaged.passUnretained(kCMSampleAttachmentKey_NotSync).toOpaque(),
                    Unmanaged.passUnretained(kCFBooleanTrue).toOpaque())
            }
        }
        return sample
    }
}
