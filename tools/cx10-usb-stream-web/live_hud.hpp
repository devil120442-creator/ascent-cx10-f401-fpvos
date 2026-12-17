#pragma once
// CX10 r113 source candidate: HUD state for the USB live stream.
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
// Wire format (all little-endian):
//   0  char[8]  "CX10HUD1"
//   8  u8       version (1)
//   9  u8       flags: bit0 OSD grid fresh, bit1 Betaflight OSD
//               enabled on the goggles, bit2 grid present
//  10  u16      reserved (0)
//  12  u32      sequence
//  16  u64      goggles monotonic capture time, microseconds
//  24  u32      hud_v1 length
//  28  u32      grid length (0 or 53*20*2)
//  32  u16      clock text length
//  34  u16      reserved (0)
//  36  ...      hud_v1 bytes, grid (u16 glyph codes, row-major),
//               clock text (UTF-8, may be empty)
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

// Returns an empty vector on invalid input (the caller then simply
// sends nothing this tick; HUD must never take the stream down).
inline std::vector<uint8_t> build_live_hud_packet(
    uint32_t sequence, uint64_t capture_us,
    const std::vector<uint8_t>& hud_v1,
    const std::array<uint16_t, kLiveHudGridCells>* grid,
    const std::string& clock, bool osd_fresh, bool bf_enabled) {
    if (hud_v1.empty() || hud_v1.size() > kLiveHudMaxHudBytes ||
        clock.size() > 64)
        return {};
    const size_t grid_bytes = grid ? kLiveHudGridCells * 2 : 0;
    std::vector<uint8_t> out(kLiveHudHeaderBytes + hud_v1.size() +
                             grid_bytes + clock.size());
    uint8_t* p = out.data();
    std::memcpy(p, "CX10HUD1", 8);
    p[8] = 1;
    p[9] = (uint8_t)((osd_fresh ? kLiveHudFlagOsdFresh : 0) |
                     (bf_enabled ? kLiveHudFlagBfEnabled : 0) |
                     (grid ? kLiveHudFlagGridPresent : 0));
    auto put = [&](size_t at, uint64_t value, size_t bytes) {
        for (size_t i = 0; i < bytes; ++i)
            p[at + i] = (uint8_t)(value >> (8 * i));
    };
    put(12, sequence, 4);
    put(16, capture_us, 8);
    put(24, hud_v1.size(), 4);
    put(28, grid_bytes, 4);
    put(32, clock.size(), 2);
    size_t at = kLiveHudHeaderBytes;
    std::memcpy(p + at, hud_v1.data(), hud_v1.size());
    at += hud_v1.size();
    if (grid) {
        for (uint16_t glyph : *grid) {
            p[at++] = (uint8_t)glyph;
            p[at++] = (uint8_t)(glyph >> 8);
        }
    }
    if (!clock.empty()) std::memcpy(p + at, clock.data(), clock.size());
    return out;
}

}  // namespace dvr
