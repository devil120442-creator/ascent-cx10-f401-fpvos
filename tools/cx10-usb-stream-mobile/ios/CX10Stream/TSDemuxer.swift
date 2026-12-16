import Foundation

/// MPEG-TS 解封裝（r83 /stream.ts）：只認眼鏡的固定 PID
/// （video 0x100 H.265、audio 0x101 AAC ADTS），PAT/PMT 略過。
/// Video PES payload 直接餵 AnnexBParser；audio PES payload 是
/// ADTS frame，交給 AACAudioRenderer。純邏輯、無平台相依，
/// host 端可用同一份邏輯鏡像測試。
final class TSDemuxer {
    var onVideoData: ((Data) -> Void)?
    var onAudioData: ((Data) -> Void)?
    private(set) var videoPackets: Int = 0
    private(set) var audioPackets: Int = 0

    private var buffer: [UInt8] = []

    func reset() {
        buffer.removeAll()
        videoPackets = 0
        audioPackets = 0
    }

    func feed(_ data: Data) {
        buffer.append(contentsOf: data)
        while buffer.count >= 188 {
            if buffer[0] != 0x47 {
                // 失同步：找下一個可能的 sync byte（其後 188 處
                // 也要是 sync，或緩衝還不夠長先保留）。
                var found: Int? = nil
                var i = 1
                while i < buffer.count {
                    if buffer[i] == 0x47 &&
                        (i + 188 >= buffer.count || buffer[i + 188] == 0x47) {
                        found = i
                        break
                    }
                    i += 1
                }
                guard let offset = found else {
                    // 保留尾端，避免 sync 恰在邊界被丟掉。
                    if buffer.count > 376 {
                        buffer.removeFirst(buffer.count - 376)
                    }
                    return
                }
                buffer.removeFirst(offset)
                continue
            }
            let packet = Array(buffer[0..<188])
            buffer.removeFirst(188)
            process(packet)
        }
    }

    private func process(_ pkt: [UInt8]) {
        let pusi = (pkt[1] & 0x40) != 0
        let pid = (Int(pkt[1] & 0x1F) << 8) | Int(pkt[2])
        if pid != 0x100 && pid != 0x101 { return }  // PAT/PMT/其他
        let adaptationControl = (pkt[3] >> 4) & 0x3
        if adaptationControl == 0 || adaptationControl == 2 {
            return  // 無 payload
        }
        var pos = 4
        if adaptationControl == 3 {
            pos += 1 + Int(pkt[4])
        }
        guard pos < 188 else { return }
        var payload = Array(pkt[pos..<188])
        if pusi {
            // PES header: 00 00 01, stream_id, length(2), flags(2),
            // header_data_length, then header data.
            guard payload.count >= 9,
                  payload[0] == 0, payload[1] == 0, payload[2] == 1 else {
                return
            }
            let headerDataLength = Int(payload[8])
            let start = 9 + headerDataLength
            guard start <= payload.count else { return }
            payload = Array(payload[start...])
        }
        if payload.isEmpty { return }
        if pid == 0x100 {
            videoPackets += 1
            onVideoData?(Data(payload))
        } else if pid == 0x101 {
            audioPackets += 1
            onAudioData?(Data(payload))
        }
    }
}
