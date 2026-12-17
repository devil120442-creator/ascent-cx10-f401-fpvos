#pragma once
// Minimal MPEG-TS muxer for the CX10 USB live stream (r83): one H.265
// video stream (Annex-B access units, parameter sets in front of
// keyframes) plus one AAC-LC audio stream in ADTS, so VLC / ffplay /
// mpv and the phone apps get picture and sound on one connection with
// PTS instead of the bare /stream.h265 timing guesswork. Header-only
// and dependency-free so a host test can mux a file and ffprobe it.
//
// Layout: PAT (PID 0) -> PMT (PID 0x1000), video PID 0x100
// (stream_type 0x24 HEVC), audio PID 0x101 (0x0F AAC ADTS), HUD
// private data PID 0x102 (0x06, PES stream_id 0xBD; r113 source
// candidate, dvr/live_hud.hpp), PCR on the video PID. Players that
// do not know the HUD PID ignore it; the Android viewer draws the
// HUD itself. PCR rides the first packet of EVERY access unit (r112):
// keyframe-only PCR left VLC's clock recovery starved between GOPs
// (PC report 2026-12-17: ~3 s latency, no audio), and the TS spec
// wants PCR at least every 40 ms. PAT/PMT repeat before every keyframe and at least every
// ~500 ms of video. PTS/DTS are 90 kHz, supplied by the caller
// (arrival-based; no B-frame reordering is assumed, DTS == PTS).
#include <cstddef>
#include <cstdint>
#include <cstring>
#include <functional>
#include <vector>

namespace dvr {

class TsMuxer {
public:
    static constexpr uint16_t kPmtPid = 0x1000;
    static constexpr uint16_t kVideoPid = 0x100;
    static constexpr uint16_t kAudioPid = 0x101;
    static constexpr uint16_t kHudPid = 0x102;

    // Sink for finished 188-byte packets, in order.
    using Sink = std::function<bool(const uint8_t*, size_t)>;
    explicit TsMuxer(Sink sink) : sink_(std::move(sink)) {}

    // PAT + PMT. Call at stream start and periodically.
    bool tables() {
        return packet(0, pat(), true, false, 0) &&
               packet(kPmtPid, pmt(), true, false, 0);
    }

    // One H.265 access unit (Annex-B, start codes included). The
    // caller prepends parameter sets to keyframes. pts90k is both
    // PTS and DTS; PCR (= pts90k) rides the first packet of every AU,
    // keyframes also set random_access_indicator.
    bool video(const uint8_t* au, size_t len, uint64_t pts90k, bool keyframe) {
        std::vector<uint8_t> pes = pes_header(0xE0, pts90k, true, len);
        pes.insert(pes.end(), au, au + len);
        return packetize(kVideoPid, pes, keyframe, pts90k);
    }

    // One AAC frame already wrapped in ADTS (adts_wrap below).
    bool audio(const uint8_t* adts, size_t len, uint64_t pts90k) {
        std::vector<uint8_t> pes = pes_header(0xC0, pts90k, false, len);
        pes.insert(pes.end(), adts, adts + len);
        return packetize(kAudioPid, pes, false, 0);
    }

    // One HUD packet (dvr/live_hud.hpp) as a private-data PES with
    // PTS on the video timeline. The payload is small (a few KB);
    // PES length is explicit, unlike video.
    bool hud(const uint8_t* data, size_t len, uint64_t pts90k) {
        std::vector<uint8_t> pes = pes_header(0xBD, pts90k, false, len);
        pes.insert(pes.end(), data, data + len);
        return packetize(kHudPid, pes, false, 0);
    }

    // ADTS header for AAC-LC (profile 1 in ADTS terms), 8 kHz mono --
    // the DVR audio track format (aac_encoder.hpp). frame_len is the
    // raw AAC frame length; the header adds 7 bytes.
    static void adts_header(uint8_t out[7], size_t frame_len) {
        const size_t total = frame_len + 7;
        out[0] = 0xFF;
        out[1] = 0xF1;  // sync, MPEG-4, no CRC
        out[2] = (1 << 6) | (11 << 2) | (1 >> 2);  // AAC-LC, 8 kHz (idx 11), mono
        out[3] = ((1 & 3) << 6) | (uint8_t)(total >> 11);
        out[4] = (uint8_t)(total >> 3);
        out[5] = (uint8_t)(((total & 7) << 5) | 0x1F);
        out[6] = 0xFC;  // fullness VBR, one raw block
    }

private:
    static uint32_t crc32_mpeg(const uint8_t* p, size_t n) {
        uint32_t crc = 0xFFFFFFFFu;
        for (size_t i = 0; i < n; i++) {
            crc ^= uint32_t(p[i]) << 24;
            for (int b = 0; b < 8; b++)
                crc = (crc & 0x80000000u) ? (crc << 1) ^ 0x04C11DB7u : crc << 1;
        }
        return crc;
    }

    std::vector<uint8_t> pat() {
        std::vector<uint8_t> s = {0x00, 0x00, 0xB0, 0x0D, 0x00, 0x01, 0xC1, 0x00, 0x00,
                                  0x00, 0x01, 0xE0 | (kPmtPid >> 8), kPmtPid & 0xFF};
        append_crc(s);
        return s;
    }

    std::vector<uint8_t> pmt() {
        std::vector<uint8_t> s = {0x00, 0x02, 0xB0, 0x1C, 0x00, 0x01, 0xC1, 0x00, 0x00,
                                  0xE0 | (kVideoPid >> 8), kVideoPid & 0xFF,  // PCR PID
                                  0xF0, 0x00,                                  // program info
                                  0x24, 0xE0 | (kVideoPid >> 8), kVideoPid & 0xFF, 0xF0, 0x00,
                                  0x0F, 0xE0 | (kAudioPid >> 8), kAudioPid & 0xFF, 0xF0, 0x00,
                                  0x06, 0xE0 | (kHudPid >> 8), kHudPid & 0xFF, 0xF0, 0x00};
        append_crc(s);
        return s;
    }

    static void append_crc(std::vector<uint8_t>& s) {
        // s[0] is the TS pointer_field, not part of the section.
        const uint32_t crc = crc32_mpeg(s.data() + 1, s.size() - 1);
        s.push_back(crc >> 24); s.push_back(crc >> 16);
        s.push_back(crc >> 8);  s.push_back(crc);
    }

    static void put_pts(uint8_t* p, uint8_t prefix, uint64_t v) {
        p[0] = (prefix << 4) | (uint8_t)(((v >> 30) & 7) << 1) | 1;
        p[1] = (uint8_t)(v >> 22);
        p[2] = (uint8_t)(((v >> 15) & 0x7F) << 1) | 1;
        p[3] = (uint8_t)(v >> 7);
        p[4] = (uint8_t)(((v & 0x7F) << 1) | 1);
    }

    // PES header. Video PES length is 0 (unbounded, allowed for video);
    // audio carries its real length.
    static std::vector<uint8_t> pes_header(uint8_t stream_id, uint64_t pts90k,
                                           bool video, size_t payload_len) {
        const size_t hdr_data = video ? 10 : 5;  // PTS+DTS / PTS only
        std::vector<uint8_t> h = {0x00, 0x00, 0x01, stream_id, 0, 0,
                                  0x80, (uint8_t)(video ? 0xC0 : 0x80),
                                  (uint8_t)hdr_data};
        if (!video) {
            const size_t pes_len = 3 + hdr_data + payload_len;
            h[4] = (uint8_t)(pes_len >> 8);
            h[5] = (uint8_t)pes_len;
        }
        uint8_t pts[5];
        put_pts(pts, video ? 0x3 : 0x2, pts90k);
        h.insert(h.end(), pts, pts + 5);
        if (video) {
            put_pts(pts, 0x1, pts90k);
            h.insert(h.end(), pts, pts + 5);
        }
        return h;
    }

    // One TS packet carrying `payload` (<=184 bytes, stuffed with an
    // adaptation field when short). pcr90k != 0 or with_pcr adds PCR.
    bool packet(uint16_t pid, const std::vector<uint8_t>& payload, bool start,
                bool with_pcr, uint64_t pcr90k, bool rai = false) {
        return packet(pid, payload.data(), payload.size(), start, with_pcr, pcr90k, rai);
    }

    bool packet(uint16_t pid, const uint8_t* payload, size_t len, bool start,
                bool with_pcr, uint64_t pcr90k, bool rai = false) {
        uint8_t pkt[188];
        std::memset(pkt, 0xFF, sizeof(pkt));
        pkt[0] = 0x47;
        pkt[1] = (start ? 0x40 : 0) | (uint8_t)(pid >> 8);
        pkt[2] = (uint8_t)pid;
        uint8_t& cc = cc_[pid == 0 ? 0 : pid == kPmtPid ? 1
                          : pid == kVideoPid ? 2 : pid == kAudioPid ? 3 : 4];
        size_t pos = 4;
        const size_t room = 184 - (with_pcr ? 8 : 0);
        if (len < room || with_pcr) {
            // Adaptation field: length byte + flags (+ PCR) + stuffing.
            const size_t af_len = 184 - len - 1;  // bytes after length byte
            pkt[3] = (uint8_t)(0x30 | (cc & 0xF));
            pkt[4] = (uint8_t)af_len;
            if (af_len >= 1) {
                pkt[5] = (uint8_t)((with_pcr ? 0x10 : 0x00) | (rai ? 0x40 : 0x00));
                if (with_pcr && af_len >= 7) {
                    const uint64_t base = pcr90k;
                    pkt[6] = (uint8_t)(base >> 25);
                    pkt[7] = (uint8_t)(base >> 17);
                    pkt[8] = (uint8_t)(base >> 9);
                    pkt[9] = (uint8_t)(base >> 1);
                    pkt[10] = (uint8_t)(((base & 1) << 7) | 0x7E);
                    pkt[11] = 0;
                }
            }
            pos = 4 + 1 + af_len;
        } else {
            pkt[3] = (uint8_t)(0x10 | (cc & 0xF));
        }
        cc = (cc + 1) & 0xF;
        if (len) std::memcpy(pkt + pos, payload, len);
        return sink_(pkt, sizeof(pkt));
    }

    bool packetize(uint16_t pid, const std::vector<uint8_t>& pes,
                   bool keyframe, uint64_t pcr90k) {
        size_t off = 0;
        bool first = true;
        while (off < pes.size()) {
            // PCR on the first packet of every video AU (pcr90k != 0
            // is only passed for video); audio passes 0 and gets none.
            const bool with_pcr = first && pcr90k != 0;
            const size_t room = 184 - (with_pcr ? 8 : 0);
            const size_t n = pes.size() - off < room ? pes.size() - off : room;
            // A short final packet is stuffed by packet(); a full one
            // (n == room, no PCR) goes adaptation-free. With PCR the
            // first packet always carries the adaptation field.
            if (!packet(pid, pes.data() + off, n, first, with_pcr, pcr90k,
                        first && keyframe))
                return false;
            off += n;
            first = false;
        }
        return true;
    }

    Sink sink_;
    uint8_t cc_[5] = {0, 0, 0, 0, 0};
};

}  // namespace dvr
