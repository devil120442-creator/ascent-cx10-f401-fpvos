import Foundation
import QuartzCore // CACurrentMediaTime()

/// 一個 H.265 NAL unit（不含 start code，含 2-byte NAL header，
/// emulation prevention bytes 原樣保留）。
struct NALUnit {
    let type: Int
    let data: Data
    /// 這個 NAL 被完整切出來（看到下一個 start code）的時間，host clock 秒。
    let arrival: Double

    var isVCL: Bool { return type <= 31 }          // 0...31 = VCL（含 reserved）
    var isIDR: Bool { return type == 19 || type == 20 }
    var isParameterSet: Bool { return type == 32 || type == 33 || type == 34 }

    /// slice_segment_header 的 first_slice_segment_in_pic_flag：
    /// 2-byte NAL header 之後的第一個 bit。
    /// 注意：這裡直接讀原始 byte，沒有先做 emulation-prevention removal。
    /// NAL header 第 2 byte 通常是 0x01（layer_id 低位 + temporal_id_plus1），
    /// 前面不會出現 00 00，所以第 3 byte 不會是被插入的 0x03，實務上安全；
    /// 若 layer_id 很大導致 header 出現 00 00，這個判斷可能失準（CX10 單層串流不會）。
    var firstSliceSegmentInPic: Bool {
        guard isVCL, data.count >= 3 else { return false }
        let third = data[data.startIndex + 2]
        return (third & 0x80) != 0
    }
}

/// 一個 access unit（一張畫面）的 NAL 集合。AUD 已被剔除，
/// VPS/SPS/PPS 與 SEI 若屬於這張畫面會包含在內。
struct AccessUnit {
    let nals: [NALUnit]
    let isIDR: Bool
    /// 第一張 VCL NAL 到達時間（host clock 秒），給 PTS / 延遲判讀用。
    let firstVCLArrival: Double
    /// 這個 AU 被組完（看到下一個 AU 邊界）的時間。
    let completedAt: Double
    var byteCount: Int {
        var total = 0
        for nal in nals { total += nal.data.count }
        return total
    }
}

/// 增量 Annex-B 解析器 + access unit 組裝。
///
/// 設計重點：
/// - 串流增量：`feed(_:)` 可餵任意大小 chunk，start code 跨 chunk 邊界
///   （例如 chunk 結尾只有 00 00）會留在 buffer 裡等下一塊，不會誤切。
/// - 一個 NAL 只有在看到「下一個」start code 時才確定結束，所以輸出
///   天然落後約一個 NAL；AU 則在看到下一個 AU 邊界時輸出，落後約一幀。
///   這是 Annex-B 無長度欄位的必然結果（約 16ms @60fps），換取正確性。
/// - emulation prevention：payload 內的 00 00 03 不會被誤認成 start code，
///   因為我們只找 00 00 01 / 00 00 00 01；合法串流中 payload 不會出現
///   未跳脫的 00 00 01。
/// - AU 邊界判定：AUD(35)、VCL 且 first_slice_segment_in_pic_flag=1、
///   以及「已有 VCL 時又來 VPS/SPS/PPS/prefix SEI」（屬於下一張畫面）。
/// - 執行緒：非 thread-safe，必須在單一 serial queue 上呼叫（StreamClient 的 network queue）。
final class AnnexBParser {

    /// 組完一個 AU 時呼叫。
    var onAccessUnit: ((AccessUnit) -> Void)?
    /// 每切出一個 NAL 時呼叫（統計 / 診斷用，可為 nil）。
    var onNALUnit: ((NALUnit) -> Void)?

    // 統計（診斷顯示用）
    private(set) var nalCount: Int = 0
    private(set) var accessUnitCount: Int = 0
    private(set) var idrCount: Int = 0
    private(set) var seenVPS: Bool = false
    private(set) var seenSPS: Bool = false
    private(set) var seenPPS: Bool = false
    private(set) var seenAUD: Bool = false
    /// buffer 異常膨脹被重置的次數（串流損壞 / 不是 H.265 時會增加）。
    private(set) var resyncCount: Int = 0

    /// buffer 上限：超過代表一直找不到 start code（資料不是 Annex-B
    /// 或已損壞），丟棄重同步，避免記憶體無限成長。
    /// 40Mbps 下一張 IDR 也遠小於 8MB。
    private let maxBufferBytes = 8 * 1024 * 1024

    private var buffer: [UInt8] = []
    /// 下次掃描 start code 的起點，避免每餵一塊就從頭重掃大 IDR。
    private var scanOffset: Int = 0

    // 目前正在組裝的 AU
    private var currentNALs: [NALUnit] = []
    private var currentHasVCL: Bool = false
    private var currentIsIDR: Bool = false
    private var currentFirstVCLArrival: Double = 0

    func reset() {
        buffer.removeAll(keepingCapacity: true)
        scanOffset = 0
        currentNALs.removeAll()
        currentHasVCL = false
        currentIsIDR = false
        currentFirstVCLArrival = 0
        nalCount = 0
        accessUnitCount = 0
        idrCount = 0
        seenVPS = false
        seenSPS = false
        seenPPS = false
        seenAUD = false
        // resyncCount 不清零：跨重連保留，方便判讀是否反覆損壞。
    }

    /// 餵入一段串流 bytes。可能同步觸發 0 到多個 onAccessUnit。
    func feed(_ data: Data) {
        if data.isEmpty { return }
        buffer.append(contentsOf: data)

        if buffer.count > maxBufferBytes {
            // 一直切不出 NAL：資料多半不是 Annex-B H.265。
            // 只保留尾端 3 bytes（可能是跨界 start code 的前半），其餘丟棄。
            resyncCount += 1
            let keep = min(3, buffer.count)
            buffer = Array(buffer.suffix(keep))
            scanOffset = 0
            currentNALs.removeAll()
            currentHasVCL = false
            currentIsIDR = false
            return
        }

        extractNALUnits()
    }

    // MARK: - Start code 掃描

    /// 在 buffer 中從 `start` 起找下一個 start code。
    /// 回傳 (startCode 起始位置, startCode 長度 3 或 4)，找不到回傳 nil。
    /// 00 00 00 01 會被認成 4-byte（zero_byte + start code prefix），
    /// 這樣前一個 NAL 的 payload 不會多帶一個 0x00。
    private func findStartCode(from start: Int) -> (index: Int, length: Int)? {
        let count = buffer.count
        if count < 3 { return nil }
        var i = max(0, start)
        let last = count - 3
        while i <= last {
            if buffer[i] == 0 && buffer[i + 1] == 0 {
                if buffer[i + 2] == 1 {
                    return (i, 3)
                }
                if buffer[i + 2] == 0 && i + 3 < count && buffer[i + 3] == 1 {
                    return (i, 4)
                }
            }
            i += 1
        }
        return nil
    }

    private func extractNALUnits() {
        while true {
            // 1. 找第一個 start code；它之前的 bytes 是垃圾 / 上一段殘留，丟棄。
            guard let first = findStartCode(from: 0) else {
                // 完全找不到：只保留尾端最多 3 bytes，
                // 因為跨 chunk 的 start code 前半最多就是 00 00 00。
                if buffer.count > 3 {
                    buffer.removeFirst(buffer.count - 3)
                }
                scanOffset = 0
                return
            }
            if first.index > 0 {
                buffer.removeFirst(first.index)
                scanOffset = 0
            }
            let payloadStart = first.length

            // 2. 找下一個 start code，藉此確定目前 NAL 的結束位置。
            //    從 payloadStart+2 起找：NAL header 至少 2 bytes，
            //    且避免把 payload 開頭誤認。scanOffset 讓大 NAL 不必重掃。
            let searchFrom = max(payloadStart + 2, scanOffset)
            guard let next = findStartCode(from: searchFrom) else {
                // 目前 NAL 還沒結束，等更多資料。
                // 記下已掃描到的位置（退回 3 bytes，涵蓋跨界 start code）。
                scanOffset = max(payloadStart + 2, buffer.count - 3)
                return
            }

            // 3. 切出 NAL payload [payloadStart, next.index）。
            //    去掉尾端 trailing zero bytes（trailing_zero_8bits /
            //    cabac_zero_bytes）；合法 RBSP 最後一個 byte 含
            //    rbsp_stop_one_bit，不會是 0x00，所以這樣剝是安全的。
            var end = next.index
            while end > payloadStart + 2 && buffer[end - 1] == 0 {
                end -= 1
            }
            let payload = Array(buffer[payloadStart..<end])

            // 4. buffer 前進到下一個 start code 處。
            buffer.removeFirst(next.index)
            scanOffset = 0

            if payload.count >= 2 {
                let type = Int((payload[0] & 0x7E) >> 1)
                let nal = NALUnit(type: type,
                                  data: Data(payload),
                                  arrival: CACurrentMediaTime())
                handle(nal)
            }
            // payload < 2 bytes 的碎片直接丟棄（損壞資料）。
        }
    }

    // MARK: - Access unit 組裝

    private func handle(_ nal: NALUnit) {
        nalCount += 1
        switch nal.type {
        case 32: seenVPS = true
        case 33: seenSPS = true
        case 34: seenPPS = true
        case 35: seenAUD = true
        default: break
        }
        if let callback = onNALUnit {
            callback(nal)
        }

        switch nal.type {
        case 35:
            // AUD：新 AU 的明確邊界。AUD 本身不進 sample buffer。
            if currentHasVCL {
                flushAccessUnit()
            }

        case 32, 33, 34, 39:
            // VPS / SPS / PPS / prefix SEI：屬於「下一張」畫面。
            // 若目前 AU 已有 VCL，先把目前 AU 送出。
            if currentHasVCL {
                flushAccessUnit()
            }
            currentNALs.append(nal)

        case 36, 37, 38:
            // EOS / EOB / filler data：結束目前 AU，本身不保留。
            if currentHasVCL {
                flushAccessUnit()
            }

        default:
            if nal.isVCL {
                if nal.firstSliceSegmentInPic && currentHasVCL {
                    flushAccessUnit()
                }
                if !currentHasVCL {
                    currentFirstVCLArrival = nal.arrival
                }
                currentHasVCL = true
                if nal.isIDR {
                    currentIsIDR = true
                }
                currentNALs.append(nal)
            } else {
                // suffix SEI(40) 與其他 non-VCL：歸入目前 AU
                // （若還沒有 VCL，就先掛著等這張畫面的 VCL）。
                currentNALs.append(nal)
            }
        }
    }

    private func flushAccessUnit() {
        guard currentHasVCL, !currentNALs.isEmpty else {
            currentNALs.removeAll()
            currentHasVCL = false
            currentIsIDR = false
            return
        }
        let au = AccessUnit(nals: currentNALs,
                            isIDR: currentIsIDR,
                            firstVCLArrival: currentFirstVCLArrival,
                            completedAt: CACurrentMediaTime())
        currentNALs.removeAll()
        currentHasVCL = false
        currentIsIDR = false
        currentFirstVCLArrival = 0
        accessUnitCount += 1
        if au.isIDR { idrCount += 1 }
        if let callback = onAccessUnit {
            callback(au)
        }
    }
}
