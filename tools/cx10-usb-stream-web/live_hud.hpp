#pragma once
// CX10 r113/r115 source candidate: HUD state for the USB live stream.
//
// The tablet/phone should draw the HUD with its own GPU/Canvas instead
// of the goggles burning it into the video (which would need a decode,
// composite and re-encode on the goggles, or a second encoded stream).
// The goggles already encode the complete display-ready HUD as
// hud_v1 (kestrel_ui::hud_ipc::encode(HudData)) for recordings; this
// packet carries those bytes plus the Betaflight OSD grid and the
// clock text, in the existing MPEG-TS as a private-data PES
// (PID 0x102, stream_type 0x06, stream_id 0xBD) with PTS on the same
// timeline as the video, so the viewer can draw the HUD against the
// frame it belongs to. About 10 packets/s, a few KB each: negligible
// beside the video, and no extra connection (the stream is single
// viewer by design).
//
// r115 adds the Trick Score state (version 2) so the tablet can draw
// the score popup/combo/flight card itself; hud_v1 does not carry it.
// Event times go as ages at capture time, capped at 15000 ms, exactly
// like the recording sidecar trick.* fields: no goggles monotonic
// clock on the wire, and the receiver rebuilds event times on its own
// playback timeline (now - age), so the animation phase matches.
//
// Wire format (all little-endian):
//   0  char[8]  "CX10HUD1"
//   8  u8       version (1 = no trick section, 2 = trick section)
//   9  u8       flags: bit0 OSD grid fresh, bit1 Betaflight OSD
//               enabled on the goggles, bit2 grid present,
//               bit3 trick section present (version 2)
//  10  u16      reserved (0)
//  12  u32      sequence
//  16  u64      goggles monotonic capture time, microseconds
//  24  u32      hud_v1 length
//  28  u32      grid length (0 or 53*20*2)
//  32  u16      clock text length
//  34  u16      trick section length (0 in version 1; was reserved)
//  36  ...      hud_v1 bytes, grid (u16 glyph codes, row-major),
//               clock text (UTF-8, may be empty),
//               trick section (version 2 only)
//
// Trick section (little-endian, in this order):
//   u8 on, u8 flying, u8 summary, u8 new_best, u8 have_last,
//   u8 stats_page, u8 combo_mult, u8 banked_mult,
//   i32 score, i32 best, i32 tricks, i32 combo_n, i32 combo_points,
//   i32 combo_ms, i32 combo_left_ms, i32 last_points, i32 last_kind,
//   i32 last_turns, i32 last_dir, i32 last_age_ms (-1 = none),
//   i32 banked_points, i32 banked_n, i32 score_before,
//   i32 banked_age_ms (-1 = none), i32 summary_age_ms (-1 = none),
//   i32 summary_for_ms, i32 ended_score, i32 ended_tricks,
//   i32 ended_best_combo,
//   u16 last_name_len + last_name UTF-8,
//   u16 best_trick_len + best_trick UTF-8
// Fixed part is 8 + 21*4 + 2 + 2 = 96 bytes plus the two strings
// (each truncated to 128 bytes on a UTF-8 boundary).
// Ages are capped at 15000; combo_left_ms is clamped to 0..combo_ms.
//
// Compatibility, honestly: Android v13 checks
// 36 + hud + grid + clock == packet length, so it rejects every
// version 2 packet whole (video/audio keep playing, the HUD just
// does not draw). Trick drawing needs Android v14+; to keep using
// v13 stay on r114 or older firmware. A version 1 packet (no trick
// argument) is byte-identical to r113/r114.
#include <algorithm>
#include <array>
#include <cstdint>
#include <cstring>
#include <string>
#include <vector>

namespace dvr {

inline constexpr size_t kLiveHudHeaderBytes = 36;
inline constexpr size_t kLiveHudMaxHudBytes = 8192;
inline constexpr size_t kLiveHudGridCells = 53 * 20;
inline constexpr uint8_t kLiveHudFlagOsdFresh = 1 << 0;
inline constexpr uint8_t kLiveHudFlagBfEnabled = 1 << 1;
inline constexpr uint8_t kLiveHudFlagGridPresent = 1 << 2;
inline constexpr uint8_t kLiveHudFlagTrickPresent = 1 << 3;
inline constexpr size_t kLiveHudTrickFixedBytes = 96;
inline constexpr size_t kLiveHudTrickMaxNameBytes = 128;
inline constexpr int32_t kLiveHudTrickAgeCapMs = 15000;

// Mirror of kestrel_ui::TrickState (ui/backend_state.hpp), kept local
// so this header stays includable from the host test and the stream
// code without the UI headers. Times are goggles monotonic ms; the
// builder converts them to ages, they never go on the wire.
struct LiveHudTrick {
    bool on = false, flying = false, summary = false, new_best = false;
    bool have_last = false, stats_page = false;
    int combo_mult = 1, banked_mult = 1;
    int score = 0, best = 0, tricks = 0, combo_n = 0, combo_points = 0;
    int last_points = 0, last_kind = -1, last_turns = 1, last_dir = 1;
    int banked_points = 0, banked_n = 0, score_before = 0;
    int ended_score = 0, ended_tricks = 0, ended_best_combo = 0;
    int64_t now_ms = 0, combo_until_ms = 0, combo_ms = 2500;
    int64_t last_ms = 0, banked_ms = 0, summary_ms = 0;
    int64_t summary_for_ms = 10000;
    std::string last_name, best_trick;
};

namespace live_hud_detail {

inline int32_t clamp_i32(int64_t v, int64_t lo, int64_t hi) {
    return (int32_t)std::min(hi, std::max(lo, v));
}
// Age of an event at now_ms, capped like the sidecar; -1 = no event.
inline int32_t age_ms(int64_t now_ms, int64_t event_ms) {
    if (!event_ms) return -1;
    return clamp_i32(now_ms - event_ms, 0, kLiveHudTrickAgeCapMs);
}
// Truncate to at most max_bytes without splitting a UTF-8 sequence.
inline std::string trunc_utf8(const std::string& s, size_t max_bytes) {
    if (s.size() <= max_bytes) return s;
    size_t n = max_bytes;
    while (n > 0 && ((uint8_t)s[n] & 0xC0) == 0x80) --n;
    return s.substr(0, n);
}

}  // namespace live_hud_detail

// Returns an empty vector on invalid input (the caller then simply
// sends nothing this tick; HUD must never take the stream down).
// trick == nullptr builds a version 1 packet, byte-identical to
// r113/r114; otherwise version 2 with the trick section appended
// after the clock text.
inline std::vector<uint8_t> build_live_hud_packet(
    uint32_t sequence, uint64_t capture_us,
    const std::vector<uint8_t>& hud_v1,
    const std::array<uint16_t, kLiveHudGridCells>* grid,
    const std::string& clock, bool osd_fresh, bool bf_enabled,
    const LiveHudTrick* trick = nullptr) {
    if (hud_v1.empty() || hud_v1.size() > kLiveHudMaxHudBytes ||
        clock.size() > 64)
        return {};
    using namespace live_hud_detail;
    const size_t grid_bytes = grid ? kLiveHudGridCells * 2 : 0;
    std::string last_name, best_trick;
    size_t trick_bytes = 0;
    if (trick) {
        last_name = trunc_utf8(trick->last_name, kLiveHudTrickMaxNameBytes);
        best_trick =
            trunc_utf8(trick->best_trick, kLiveHudTrickMaxNameBytes);
        trick_bytes =
            kLiveHudTrickFixedBytes + last_name.size() + best_trick.size();
    }
    std::vector<uint8_t> out(kLiveHudHeaderBytes + hud_v1.size() +
                             grid_bytes + clock.size() + trick_bytes);
    uint8_t* p = out.data();
    std::memcpy(p, "CX10HUD1", 8);
    p[8] = trick ? 2 : 1;
    p[9] = (uint8_t)((osd_fresh ? kLiveHudFlagOsdFresh : 0) |
                     (bf_enabled ? kLiveHudFlagBfEnabled : 0) |
                     (grid ? kLiveHudFlagGridPresent : 0) |
                     (trick ? kLiveHudFlagTrickPresent : 0));
    auto put = [&](size_t at, uint64_t value, size_t bytes) {
        for (size_t i = 0; i < bytes; ++i)
            p[at + i] = (uint8_t)(value >> (8 * i));
    };
    put(12, sequence, 4);
    put(16, capture_us, 8);
    put(24, hud_v1.size(), 4);
    put(28, grid_bytes, 4);
    put(32, clock.size(), 2);
    put(34, trick_bytes, 2);
    size_t at = kLiveHudHeaderBytes;
    std::memcpy(p + at, hud_v1.data(), hud_v1.size());
    at += hud_v1.size();
    if (grid) {
        for (uint16_t glyph : *grid) {
            p[at++] = (uint8_t)glyph;
            p[at++] = (uint8_t)(glyph >> 8);
        }
    }
    if (!clock.empty()) {
        std::memcpy(p + at, clock.data(), clock.size());
        at += clock.size();
    }
    if (trick) {
        const LiveHudTrick& t = *trick;
        const int32_t combo_ms = clamp_i32(t.combo_ms, 0, INT32_MAX);
        const int32_t combo_left =
            t.combo_until_ms > t.now_ms
                ? clamp_i32(t.combo_until_ms - t.now_ms, 0, combo_ms)
                : 0;
        auto u8 = [&](int v) { p[at++] = (uint8_t)clamp_i32(v, 0, 255); };
        auto i32 = [&](int64_t v) {
            put(at, (uint32_t)clamp_i32(v, INT32_MIN, INT32_MAX), 4);
            at += 4;
        };
        u8(t.on); u8(t.flying); u8(t.summary); u8(t.new_best);
        u8(t.have_last); u8(t.stats_page);
        u8(t.combo_mult); u8(t.banked_mult);
        i32(t.score); i32(t.best); i32(t.tricks); i32(t.combo_n);
        i32(t.combo_points); i32(combo_ms); i32(combo_left);
        i32(t.last_points); i32(t.last_kind); i32(t.last_turns);
        i32(t.last_dir);
        i32(t.have_last ? age_ms(t.now_ms, t.last_ms) : -1);
        i32(t.banked_points); i32(t.banked_n); i32(t.score_before);
        i32(age_ms(t.now_ms, t.banked_ms));
        i32(t.summary ? age_ms(t.now_ms, t.summary_ms) : -1);
        i32(t.summary_for_ms);
        i32(t.ended_score); i32(t.ended_tricks); i32(t.ended_best_combo);
        put(at, last_name.size(), 2); at += 2;
        if (!last_name.empty()) {
            std::memcpy(p + at, last_name.data(), last_name.size());
            at += last_name.size();
        }
        put(at, best_trick.size(), 2); at += 2;
        if (!best_trick.empty()) {
            std::memcpy(p + at, best_trick.data(), best_trick.size());
            at += best_trick.size();
        }
    }
    return out;
}

}  // namespace dvr
