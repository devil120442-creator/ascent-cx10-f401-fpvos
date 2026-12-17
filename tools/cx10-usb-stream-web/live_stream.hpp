#pragma once
// CX10 r80 prototype: raw FPV H.265 over the USB network (CDC-NCM).
//
// A VideoSink like the DVR's: on the radio thread it only queues a picture
// reference (a copy while the radio pool runs low) and returns at once.
// Its own thread serves one HTTP viewer on 192.168.3.1:8080:
//   GET /            a small page saying how to watch
//   GET /stream.h265 the received stream itself, Annex-B, parameter sets
//                    first, starting on a keyframe (ffplay / VLC / curl)
//   GET /stream.ts   the same pictures in MPEG-TS with the air unit's
//                    microphone as AAC-LC 8 kHz mono (r83; fmt3 G.726LE
//                    decoded and encoded, fmt2 AAC passed through),
//                    PTS on both tracks (VLC / ffplay / phone apps),
//                    plus HUD state as a private-data PES (PID 0x102,
//                    r113 source candidate; the viewer draws it)
// No video decode or re-encode. Default OFF (SYSTEM > USB
// stream); while OFF or unwatched it queues nothing and holds no socket.
// A viewer that falls behind drops pictures up to the next keyframe; the
// radio and decoder are never backpressured.
#include <atomic>
#include <deque>
#include <cstdint>
#include <memory>
#include <mutex>
#include <thread>
#include <vector>

#include "base/bus.hpp"

class LiveStreamSink : public bus::VideoSink {
public:
    explicit LiveStreamSink(bool enabled);
    ~LiveStreamSink() override;
    LiveStreamSink(const LiveStreamSink&) = delete;
    LiveStreamSink& operator=(const LiveStreamSink&) = delete;

    void set_enabled(bool on) { enabled_.store(on); }
    bool enabled() const { return enabled_.load(); }

    // The radio thread.
    void on_picture(const bus::PictureRef& pic) override;
    void on_parameter_sets(const std::vector<std::vector<uint8_t>>& ps) override;
    bool take_keyframe_request() override { return keyframe_wanted_.exchange(false); }
    // Whole pictures while a viewer watches (not strips).
    bool needs_stream() const override { return enabled_.load() && viewer_.load(); }

    // One air-unit microphone packet (stock format, as the recorder
    // takes). The radio thread: only queued, and only while a TS
    // viewer watches; decoding/encoding happens on the server thread.
    void feed_audio(const uint8_t* data, size_t len, int port);
    // A TS viewer is connected: the caller asks the air unit for
    // microphone audio (sky cmd 43) while this holds.
    bool ts_viewer_connected() const { return ts_viewer_.load(); }

    // HUD state for a /stream.ts viewer (r113 source candidate).
    // The UI thread builds one packet (dvr/live_hud.hpp) about every
    // 100 ms while hud_viewer_connected() holds and hands it over;
    // only the newest is kept, so a slow viewer drops stale HUD
    // instead of queueing latency. The server thread muxes it with
    // PTS on the video timeline. Never backpressures the UI/radio.
    bool hud_viewer_connected() const { return hud_viewer_.load(); }
    void feed_hud(std::vector<uint8_t>&& packet, uint64_t capture_us);

private:
    struct Item {
        bus::PictureRef pic;  // in the radio pool...
        // ...or a copy of it, taken while the pool runs low (r87,
        // as the DVR sink does). Before r87 a low pool dropped the
        // picture and resynced to the next keyframe; recording
        // holds pool buffers, so starting DVR made the live viewer
        // stutter until a keyframe. Copying ~one picture on the
        // radio thread is what recording already pays.
        std::shared_ptr<const std::vector<uint8_t>> copy;
        bool keyframe = false;
    };
    void run();                 // the server thread
    // One connection: page or stream. Returns a preempting connection
    // fd to serve next (stale viewer replaced after a replug), or -1.
    int serve(int client, int listen_fd);
    bool send_all(int fd, const uint8_t* p, size_t n);

    struct AudioPacket {
        int fmt = 0;
        uint32_t pts_ms = 0;
        uint64_t arrival_ms = 0;
        std::vector<uint8_t> payload;
    };
    std::atomic<bool> enabled_{false};
    std::atomic<bool> viewer_{false};
    std::atomic<bool> ts_viewer_{false};
    std::atomic<bool> hud_viewer_{false};  // /stream.ts only (not fMP4)
    bus::PiMutex audio_mu_;  // the radio thread takes it (feed_audio)
    std::deque<AudioPacket> audio_queue_;
    struct HudPacket {
        std::vector<uint8_t> bytes;
        uint64_t capture_us = 0;
        uint64_t feed_seq = 0;
    };
    bus::PiMutex hud_mu_;  // the UI thread takes it (feed_hud)
    HudPacket hud_latest_;
    uint64_t hud_feed_seq_ = 0;
    std::atomic<bool> keyframe_wanted_{false};
    std::atomic<bool> resync_{false};  // drop to the next keyframe
    std::atomic<bool> stop_{false};
    // Bytes held in Item copies; declared before ring_ so the ring
    // (and its copies' deleters) dies first at destruction.
    std::atomic<size_t> copy_bytes_{0};
    bus::Ring<Item, 64> ring_;  // ~0.5 s at 120 pictures a second
    bus::Waker wake_;
    bus::PiMutex ps_mu_;  // the radio thread takes it (on_parameter_sets)
    std::shared_ptr<const std::vector<std::vector<uint8_t>>> ps_;
    std::thread thread_;
};
