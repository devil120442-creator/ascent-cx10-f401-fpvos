import Foundation
import AVFoundation
import CoreMedia

/// AAC-LC 8 kHz mono（眼鏡 TS 的音訊軌）播放：ADTS frame 去頭後
/// 包成 CMSampleBuffer 餵 AVSampleBufferAudioRenderer，系統硬解。
/// PTS 以 frame 序號累進（每 frame 1024 samples / 8 kHz = 128 ms），
/// synchronizer 以 rate 1 播放；落後太多時 flush 重同步，避免
/// 聲音延遲累積（FPV 環境音，同步精度次於低延遲）。
/// 所有方法在 StreamClient 的 network queue 呼叫。
final class AACAudioRenderer {
    private let renderer = AVSampleBufferAudioRenderer()
    private let synchronizer = AVSampleBufferRenderSynchronizer()
    private var formatDescription: CMAudioFormatDescription?
    private var buffer: [UInt8] = []
    private var frameIndex: Int64 = 0
    private var started = false
    private(set) var framesEnqueued: Int = 0
    private(set) var lastErrorMessage: String?

    init() {
        synchronizer.addRenderer(renderer)
        var asbd = AudioStreamBasicDescription(
            mSampleRate: 8000,
            mFormatID: kAudioFormatMPEG4AAC,
            mFormatFlags: 0,
            mBytesPerPacket: 0,
            mFramesPerPacket: 1024,
            mBytesPerFrame: 0,
            mChannelsPerFrame: 1,
            mBitsPerChannel: 0,
            mReserved: 0)
        // AudioSpecificConfig: AAC-LC (2), 8 kHz (index 11), mono (1).
        let cookie: [UInt8] = [0x15, 0x88]
        var desc: CMAudioFormatDescription?
        let status = cookie.withUnsafeBytes { raw in
            CMAudioFormatDescriptionCreate(
                allocator: kCFAllocatorDefault,
                asbd: &asbd,
                layoutSize: 0,
                layout: nil,
                magicCookieSize: cookie.count,
                magicCookie: raw.baseAddress,
                extensions: nil,
                formatDescriptionOut: &desc)
        }
        if status == noErr {
            formatDescription = desc
        } else {
            lastErrorMessage = "AAC format description 建立失敗 (\(status))"
        }
    }

    /// 串流開始/重連時呼叫：清佇列、PTS 歸零、啟動 audio session。
    func reset() {
        buffer.removeAll()
        frameIndex = 0
        framesEnqueued = 0
        renderer.flush()
        synchronizer.setRate(0, time: .zero)
        started = false
        do {
            let session = AVAudioSession.sharedInstance()
            try session.setCategory(.playback, mode: .default)
            try session.setActive(true)
        } catch {
            lastErrorMessage = "Audio session 啟動失敗: \(error.localizedDescription)"
        }
    }

    func stop() {
        synchronizer.setRate(0, time: synchronizer.currentTime())
        renderer.flush()
        started = false
    }

    /// 餵 TS audio PES payload（ADTS frame，可能跨 packet 切分）。
    func feed(_ data: Data) {
        guard let desc = formatDescription else { return }
        buffer.append(contentsOf: data)
        while buffer.count >= 7 {
            if buffer[0] != 0xFF || (buffer[1] & 0xF6) != 0xF0 {
                buffer.removeFirst()
                continue
            }
            let frameLength = (Int(buffer[3] & 0x03) << 11) |
                              (Int(buffer[4]) << 3) |
                              Int(buffer[5] >> 5)
            let headerLength = (buffer[1] & 0x01) != 0 ? 7 : 9
            if frameLength <= headerLength {
                buffer.removeFirst()
                continue
            }
            if buffer.count < frameLength { return }
            let frame = Array(buffer[headerLength..<frameLength])
            buffer.removeFirst(frameLength)
            enqueue(frame, desc: desc)
        }
        if buffer.count > 64 * 1024 {
            buffer.removeAll()
        }
    }

    private func enqueue(_ frame: [UInt8], desc: CMAudioFormatDescription) {
        if !renderer.isReadyForMoreMediaData {
            // 落後：整段丟棄重同步，不讓聲音延遲累積。
            renderer.flush()
            synchronizer.setRate(0, time: .zero)
            frameIndex = 0
            started = false
        }
        var blockBuffer: CMBlockBuffer?
        let createStatus = CMBlockBufferCreateWithMemoryBlock(
            allocator: kCFAllocatorDefault,
            memoryBlock: nil,
            blockLength: frame.count,
            blockAllocator: kCFAllocatorDefault,
            customBlockSource: nil,
            offsetToData: 0,
            dataLength: frame.count,
            flags: 0,
            blockBufferOut: &blockBuffer)
        guard createStatus == kCMBlockBufferNoErr, let block = blockBuffer else {
            lastErrorMessage = "CMBlockBuffer 建立失敗 (\(createStatus))"
            return
        }
        let copyStatus = frame.withUnsafeBytes { raw in
            CMBlockBufferReplaceDataBytes(
                with: raw.baseAddress!,
                blockBuffer: block,
                offsetIntoDestination: 0,
                dataLength: frame.count)
        }
        guard copyStatus == kCMBlockBufferNoErr else {
            lastErrorMessage = "CMBlockBuffer 寫入失敗 (\(copyStatus))"
            return
        }
        var timing = CMSampleTimingInfo(
            duration: CMTime(value: 1024, timescale: 8000),
            presentationTimeStamp: CMTime(value: frameIndex * 1024, timescale: 8000),
            decodeTimeStamp: .invalid)
        var sampleSize = frame.count
        var sampleBuffer: CMSampleBuffer?
        let sampleStatus = CMSampleBufferCreateReady(
            allocator: kCFAllocatorDefault,
            dataBuffer: block,
            formatDescription: desc,
            sampleCount: 1,
            sampleTimingEntryCount: 1,
            sampleTimingArray: &timing,
            sampleSizeEntryCount: 1,
            sampleSizeArray: &sampleSize,
            sampleBufferOut: &sampleBuffer)
        guard sampleStatus == noErr, let sample = sampleBuffer else {
            lastErrorMessage = "CMSampleBuffer 建立失敗 (\(sampleStatus))"
            return
        }
        if !started {
            synchronizer.setRate(1, time: .zero)
            started = true
        }
        renderer.enqueue(sample)
        frameIndex += 1
        framesEnqueued += 1
    }
}
