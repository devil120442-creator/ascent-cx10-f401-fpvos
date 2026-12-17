#include "dvr/live_stream.hpp"

#include "dvr/aac_encoder.hpp"
#include "dvr/g726.hpp"
#include "dvr/live_stream_page.hpp"
#include "dvr/ts_mux.hpp"
#include "third_party/minimp4.h"  // declarations; implementation in dvr/mp4.cpp

#include <arpa/inet.h>
#include <netinet/in.h>
#include <netinet/tcp.h>
#include <poll.h>
#include <pthread.h>
#include <sys/socket.h>
#include <unistd.h>

#include <cerrno>
#include <fcntl.h>
#include <cstdlib>
#include <cstdio>
#include <cstring>
#include <ctime>
#include <string>
#include <algorithm>
#include <memory>

namespace {
constexpr int kPort = 8080;
constexpr const char* kBindAddr = "192.168.3.1";  // the USB CDC-NCM address
constexpr int kPoolReserve = 8;                   // as the DVR sink keeps
constexpr size_t kCopyBudget = 2 * 1024 * 1024;   // live copies in flight

uint64_t now_ms() {
    timespec ts;
    clock_gettime(CLOCK_MONOTONIC, &ts);
    return (uint64_t)ts.tv_sec * 1000ULL + ts.tv_nsec / 1000000ULL;
}

// USB gadget link state: /sys/class/net/usb0/carrier is 0 while no host
// is plugged in. A viewer that unplugs (phone replug, 2026-12-16) sends
// no FIN, so without this the dead connection held the single viewer
// slot until a send timed out -- or forever when no pictures flowed.
// Returns 1 = carrier, 0 = no carrier, -1 = unknown (never kill on -1).
int usb_carrier() {
    const int fd = ::open("/sys/class/net/usb0/carrier", O_RDONLY);
    if (fd < 0) return -1;
    char c = 0;
    const ssize_t r = ::read(fd, &c, 1);
    ::close(fd);
    if (r != 1) return -1;
    if (c == '1') return 1;
    if (c == '0') return 0;
    return -1;
}

// Annex-B to an MP4 sample (4-byte length per NAL), dropping the HEVC
// parameter sets and AUD: they live in hvcC, and Safari refuses a sample
// that repeats them (as upstream webstream does for H.264).
void annexb_to_sample(const uint8_t* in, size_t n, std::vector<uint8_t>& out) {
    out.clear();
    size_t start = SIZE_MAX;
    auto emit = [&](size_t a, size_t b) {
        while (b > a && in[b - 1] == 0) b--;
        if (b <= a) return;
        const int t = (in[a] >> 1) & 0x3F;
        if (t >= 32 && t <= 35) return;  // VPS/SPS/PPS/AUD
        const uint32_t len = (uint32_t)(b - a);
        const uint8_t be[4] = {(uint8_t)(len >> 24), (uint8_t)(len >> 16),
                               (uint8_t)(len >> 8), (uint8_t)len};
        out.insert(out.end(), be, be + 4);
        out.insert(out.end(), in + a, in + b);
    };
    for (size_t i = 0; i + 3 <= n; i++) {
        if (in[i] == 0 && in[i + 1] == 0 && in[i + 2] == 1) {
            if (start != SIZE_MAX) emit(start, i);
            start = i + 3;
            i += 2;
        }
    }
    if (start != SIZE_MAX) emit(start, n);
}

// One parameter set without its start code, or empty.
std::vector<uint8_t> nal_body(const std::vector<uint8_t>& set) {
    size_t at = 0;
    while (at < set.size() && set[at] == 0) at++;
    if (at < 2 || at + 1 >= set.size() || set[at] != 1) return {};
    return std::vector<uint8_t>(set.begin() + (long)at + 1, set.end());
}
}  // namespace

LiveStreamSink::LiveStreamSink(bool enabled) : enabled_(enabled) {
    ring_.set_waker(&wake_);
    thread_ = std::thread(&LiveStreamSink::run, this);
}

LiveStreamSink::~LiveStreamSink() {
    stop_.store(true);
    wake_.poke();
    thread_.join();
}

// ---- the radio thread -------------------------------------------------------

void LiveStreamSink::on_parameter_sets(const std::vector<std::vector<uint8_t>>& ps) {
    auto copy = std::make_shared<const std::vector<std::vector<uint8_t>>>(ps);
    std::lock_guard<bus::PiMutex> lk(ps_mu_);
    ps_ = std::move(copy);
}

void LiveStreamSink::on_picture(const bus::PictureRef& pic) {
    if (!enabled_.load() || !viewer_.load()) return;
    // Incomplete picture: drop and resync on a keyframe.
    if (pic->whole == 0) {
        resync_.store(true);
        keyframe_wanted_.store(true);
        return;
    }
    Item it;
    it.keyframe = pic->keyframe;
    if (pic->pool->free_count() < kPoolReserve) {
        // Pool running low (recording holds buffers): copy the
        // picture out, as the DVR sink does, instead of dropping
        // to the next keyframe (r87; that drop was the
        // recording-makes-live-stutter path). Bounded: if copies
        // already hold the budget the viewer is truly behind.
        const size_t len = pic->len;
        if (copy_bytes_.load() + len > kCopyBudget) {
            resync_.store(true);
            keyframe_wanted_.store(true);
            return;
        }
        static uint64_t copied = 0;
        if (++copied <= 3 || copied % 1000 == 0)
            printf("usb-stream: pool low - picture copied out (%llu so far)\n",
                   (unsigned long long)copied);
        copy_bytes_.fetch_add(len);
        it.copy = std::shared_ptr<const std::vector<uint8_t>>(
            new std::vector<uint8_t>(pic->data(), pic->data() + len),
            [this, len](const std::vector<uint8_t>* v) {
                copy_bytes_.fetch_sub(len);
                delete v;
            });
    } else {
        it.pic = pic;
    }
    if (!ring_.push(std::move(it))) {  // full: viewer behind
        resync_.store(true);
        keyframe_wanted_.store(true);
    }
}

void LiveStreamSink::feed_audio(const uint8_t* data, size_t len, int /*port*/) {
    if (!enabled_.load() || !ts_viewer_.load()) return;
    // Stock audio packet: [0]type [1]=0x10 [2]fmt [3]chn/seq
    // [4..7]pts_ms LE [8..]payload (as StreamRecorder::feed_audio).
    if (len < 8 || data[1] != 0x10 || (data[2] != 2 && data[2] != 3)) return;
    AudioPacket pkt;
    pkt.fmt = data[2];
    pkt.pts_ms = uint32_t(data[4]) | uint32_t(data[5]) << 8 |
                 uint32_t(data[6]) << 16 | uint32_t(data[7]) << 24;
    pkt.arrival_ms = now_ms();
    pkt.payload.assign(data + 8, data + len);
    std::lock_guard<bus::PiMutex> lk(audio_mu_);
    if (audio_queue_.size() >= 64) audio_queue_.pop_front();  // ~4 s, drop oldest
    audio_queue_.push_back(std::move(pkt));
    wake_.poke();
}

void LiveStreamSink::feed_hud(std::vector<uint8_t>&& packet,
                              uint64_t capture_us) {
    if (!enabled_.load() || !hud_viewer_.load() || packet.empty()) return;
    std::lock_guard<bus::PiMutex> lk(hud_mu_);
    hud_latest_.bytes = std::move(packet);
    hud_latest_.capture_us = capture_us;
    hud_latest_.feed_seq = ++hud_feed_seq_;
    wake_.poke();
}

// ---- the server thread ------------------------------------------------------

bool LiveStreamSink::send_all(int fd, const uint8_t* p, size_t n) {
    while (n) {
        const ssize_t w = ::send(fd, p, n, MSG_NOSIGNAL);
        if (w > 0) { p += w; n -= (size_t)w; continue; }
        if (w < 0 && errno == EINTR) continue;
        return false;  // timeout (SO_SNDTIMEO), reset, or gone
    }
    return true;
}

int LiveStreamSink::serve(int client, int listen_fd) {
    // One request line is all we read.
    // Read the whole request header (not just the first line), so the
    // stream loop can poll the client socket for disconnect: leftover
    // header bytes would look like client activity forever.
    char req[1024];
    size_t got = 0;
    const uint64_t req_deadline = now_ms() + 3000;
    while (got + 1 < sizeof(req)) {
        const int64_t left = (int64_t)req_deadline - (int64_t)now_ms();
        if (left <= 0) return -1;
        pollfd pfd{client, POLLIN, 0};
        if (poll(&pfd, 1, (int)left) <= 0) return -1;
        const ssize_t r = ::recv(client, req + got, sizeof(req) - 1 - got, 0);
        if (r <= 0) return -1;
        got += (size_t)r;
        req[got] = 0;
        if (strstr(req, "\r\n\r\n") || strstr(req, "\n\n")) break;
    }
    req[got] = 0;
    char path[256] = "";
    if (sscanf(req, "GET %255s", path) != 1) return -1;

    const bool ts = strcmp(path, "/stream.ts") == 0;
    const bool mp4 = strcmp(path, "/stream.mp4") == 0;
    if (!ts && !mp4 && strcmp(path, "/stream.h265") != 0) {
        // The web player (r84): plays /stream.mp4 through MSE /
        // ManagedMediaSource, no app or developer mode on iPhone.
        const char* body = cx10_web_player::kPage;
        char hdr[256];
        const int hn = snprintf(hdr, sizeof(hdr),
            "HTTP/1.1 200 OK\r\nContent-Type: text/html\r\nContent-Length: %zu\r\n"
            "Connection: close\r\n\r\n", strlen(body));
        send_all(client, (const uint8_t*)hdr, (size_t)hn);
        send_all(client, (const uint8_t*)body, strlen(body));
        return -1;
    }

    const char* hdr = ts
        ? "HTTP/1.1 200 OK\r\nContent-Type: video/mp2t\r\n"
          "Cache-Control: no-store\r\nConnection: close\r\n\r\n"
        : mp4
        ? "HTTP/1.1 200 OK\r\nContent-Type: video/mp4\r\n"
          "Cache-Control: no-store\r\nConnection: close\r\n\r\n"
        : "HTTP/1.1 200 OK\r\nContent-Type: video/h265\r\n"
          "Cache-Control: no-store\r\nConnection: close\r\n\r\n";
    if (!send_all(client, (const uint8_t*)hdr, strlen(hdr))) return -1;

    // Drain whatever queued before this viewer, then start on a keyframe
    // with the parameter sets in front of it.
    Item it;
    while (ring_.pop(it)) it = Item();
    resync_.store(false);
    viewer_.store(true);
    ts_viewer_.store(ts || mp4);  // both carry audio: cmd43 follows
    hud_viewer_.store(ts);        // HUD rides /stream.ts only
    { std::lock_guard<bus::PiMutex> lk(audio_mu_); audio_queue_.clear(); }
    { std::lock_guard<bus::PiMutex> lk(hud_mu_); hud_latest_ = HudPacket(); }
    keyframe_wanted_.store(true);
    printf("usb-stream: viewer connected, waiting for keyframe\n");
    fflush(stdout);

    bool keyed = false;
    uint64_t bytes = 0, pics = 0, skipped = 0;
    uint64_t drops_seen = ring_.drops();
    uint64_t last_log = now_ms(), last_ask = 0;
    // Last successful send to this viewer. A replugged phone opens a
    // new connection while the old one is half-open; if nothing has
    // been sent successfully for 3 s the old viewer is stale and the
    // new connection preempts it instead of getting 503 forever.
    uint64_t last_send_ok = now_ms();
    uint64_t last_carrier_check = 0;
    int carrier_zero_count = 0;
    // TS muxing (r83): packets accumulate and flush per picture, so a
    // picture is one send, not hundreds of 188-byte ones. PTS is
    // arrival-based from the first keyframe (epoch), 90 kHz, +1 s.
    std::vector<uint8_t> ts_buf;
    dvr::TsMuxer mux([&](const uint8_t* p, size_t n) {
        ts_buf.insert(ts_buf.end(), p, p + n);
        return true;
    });
    auto ts_flush = [&]() {
        if (ts_buf.empty()) return true;
        const bool ok = send_all(client, ts_buf.data(), ts_buf.size());
        ts_buf.clear();
        if (ok) last_send_ok = now_ms();
        return ok;
    };
    // fMP4 muxing (r84, web player): minimp4 fragmented, one fragment
    // per picture as upstream webstream; the page appends in MSE
    // 'sequence' mode, so sample durations are the timeline. Video
    // duration is the measured picture interval (90 kHz); audio is
    // 1024 samples at 8 kHz. Both pause together on a resync (audio
    // is dropped while unkeyed), keeping A/V roughly aligned.
    std::vector<uint8_t> mp4_buf;
    MP4E_mux_t* mp4_mux = nullptr;
    mp4_h26x_writer_t mp4_wr{};
    int mp4_audio_track = -1;
    uint64_t mp4_last_pic_ms = 0;
    uint64_t mp4_last_flush_ms = 0;
    // r86 timeline anchoring: sample durations must sum to real
    // elapsed time. r84/r85 clamped each arrival interval to
    // [375,4500] (90 kHz); pictures popped in bursts (0 ms apart,
    // then a gap) inflated the timeline faster than real time, so
    // Safari's lag grew without bound (huge muted delay). Anchor
    // the cumulative timeline to elapsed time and carry the error.
    uint64_t mp4_epoch_ms = 0;
    uint64_t mp4_timeline90 = 0;
    uint64_t mp4_audio_frames = 0;  // incl. silence padding
    std::vector<uint8_t> mp4_silence;  // one silent AAC frame, lazy
    auto mp4_flush = [&]() {
        if (mp4_buf.empty()) return true;
        const bool ok = send_all(client, mp4_buf.data(), mp4_buf.size());
        mp4_buf.clear();
        if (ok) last_send_ok = now_ms();
        return ok;
    };
    // r85: batch fMP4 fragments. r84 flushed one moof per picture
    // (120/s at 864p120) plus one per audio frame; iPhone Safari
    // froze ~10 s in with lag 4.4 s. Accumulate ~100 ms of samples
    // per fragment instead (adds <=100 ms latency, far fewer MSE
    // appends). Force-flush on the first fragment so the init
    // segment reaches the page at once.
    auto mp4_maybe_flush = [&]() {
        const uint64_t t = now_ms();
        if (mp4_last_flush_ms && t - mp4_last_flush_ms < 100) return true;
        mp4_last_flush_ms = t;
        if (mp4_mux) MP4E_flush(mp4_mux);
        return mp4_flush();
    };
    auto mp4_init = [&](const std::shared_ptr<const std::vector<std::vector<uint8_t>>>& ps) {
        if (mp4_mux || !ps || ps->empty()) return mp4_mux != nullptr;
        int w = 1536, h = 864;
        for (const auto& set : *ps) {
            const std::vector<uint8_t> body = nal_body(set);
            if (body.size() > 2 && ((body[0] >> 1) & 0x3F) == 33) {
                int sw = 0, sh = 0;
                if (MP4E_hevc_sps_size(body.data(), (int)body.size(), &sw, &sh) && sw > 0) {
                    w = sw; h = sh;
                }
            }
        }
        struct Ctx { std::vector<uint8_t>* buf; };
        static thread_local Ctx ctx;
        ctx.buf = &mp4_buf;
        mp4_mux = MP4E_open(0, 1 /*fragmented*/, &ctx,
            [](int64_t, const void* buffer, size_t size, void* token) -> int {
                auto* c = (Ctx*)token;
                const auto* b = (const uint8_t*)buffer;
                c->buf->insert(c->buf->end(), b, b + size);
                return 0;
            });
        if (!mp4_mux) return false;
        if (MP4E_STATUS_OK != mp4_h26x_write_init(&mp4_wr, mp4_mux, w, h, 1 /*HEVC*/)) {
            MP4E_close(mp4_mux); mp4_mux = nullptr; return false;
        }
        // AAC-LC 8 kHz mono track, always present (Lite has no mic and
        // simply sends no samples); dsi = AudioSpecificConfig 0x1588.
        MP4E_track_t at{};
        at.object_type_indication = 0x40;
        std::memcpy(at.language, "und", 4);
        at.track_media_kind = e_audio;
        at.time_scale = 8000;
        at.default_duration = 1024;
        at.u.a.channelcount = 1;
        mp4_audio_track = MP4E_add_track(mp4_mux, &at);
        if (mp4_audio_track >= 0) {
            const uint8_t dsi[2] = {0x15, 0x88};
            MP4E_set_dsi(mp4_mux, mp4_audio_track, dsi, 2);
        }
        for (const auto& set : *ps)
            mp4_h26x_write_nal(&mp4_wr, set.data(), (int)set.size(), 750);
        printf("usb-stream: fMP4 init %dx%d, audio track %d\n", w, h, mp4_audio_track);
        fflush(stdout);
        return true;
    };
    uint64_t epoch_ms = 0, last_tables_ms = 0;
    auto pts90 = [&](uint64_t at_ms) {
        return 90000ULL + (at_ms > epoch_ms ? (at_ms - epoch_ms) * 90ULL : 0);
    };
    // Audio decode state for this viewer: fmt3 G.726LE -> PCM -> AAC,
    // fmt2 AAC passed through (ADTS stripped if present, re-wrapped).
    dvr::G726Decoder24k g726;
    std::unique_ptr<dvr::AacEncoder> aac_enc;
    std::vector<int16_t> pcm;
    int audio_fmt = 0;
    uint64_t audio_frames = 0, audio_next_pts = 0;
    auto mux_aac = [&](const uint8_t* frame, size_t len, uint64_t arrival_ms) {
        if (mp4) {
            if (!keyed || !mp4_mux || mp4_audio_track < 0) return true;
            // r86 A/V alignment: the audio track timeline starts at 0
            // whenever the first AAC frame is muxed, but cmd43 audio
            // starts after the first keyframe, so the audio track ran
            // behind the video track by that offset. Muted playback
            // hid it; unmuting made Safari sync to an audio track
            // that ended before the playhead and froze. Pad silence
            // so audio time tracks video time; drop audio that runs
            // >500 ms ahead instead of letting it pull sync forward.
            const uint64_t video_ms = mp4_timeline90 / 90;
            while (mp4_audio_frames * 128 + 128 < video_ms &&
                   video_ms - mp4_audio_frames * 128 > 250) {
                if (mp4_silence.empty()) {
                    dvr::AacEncoder enc;
                    int16_t zeros[dvr::AacEncoder::kFrameSamples] = {};
                    if (!enc.ok() || !enc.encode(zeros, mp4_silence) ||
                        mp4_silence.empty())
                        break;
                }
                MP4E_put_sample(mp4_mux, mp4_audio_track,
                                mp4_silence.data(), (int)mp4_silence.size(),
                                1024, MP4E_SAMPLE_DEFAULT);
                mp4_audio_frames++;
            }
            if (mp4_audio_frames * 128 > video_ms + 500) return true;
            audio_frames++;
            mp4_audio_frames++;
            MP4E_put_sample(mp4_mux, mp4_audio_track, frame, (int)len, 1024,
                            MP4E_SAMPLE_DEFAULT);
            return mp4_maybe_flush();
        }
        if (!keyed || !epoch_ms) return true;  // start audio with video
        uint8_t adts[7];
        dvr::TsMuxer::adts_header(adts, len);
        std::vector<uint8_t> wrapped(adts, adts + 7);
        wrapped.insert(wrapped.end(), frame, frame + len);
        // The frame covers the 128 ms before it completed. Keep PTS
        // strictly increasing; jump forward only on a real gap.
        const uint64_t want = pts90(arrival_ms > 128 ? arrival_ms - 128 : arrival_ms);
        uint64_t pts = audio_next_pts ? audio_next_pts : want;
        if (want > pts + 2 * 11520) pts = want;
        // r112: bound the other direction too. Sample-count PTS can
        // run ahead of the wall clock (air-unit sample clock, burst
        // delivery); players then buffer video to sync (VLC ~3 s,
        // Safari stall) or hold audio. Drop frames until the audio
        // timeline is back within ~256 ms of wall time; PTS stays
        // monotonic because audio_next_pts does not advance.
        if (audio_next_pts && audio_next_pts > want + 2 * 11520)
            return true;
        audio_next_pts = pts + 11520;
        audio_frames++;
        return mux.audio(wrapped.data(), wrapped.size(), pts);
    };
    // HUD (r113 source candidate): newest packet only, PTS from its
    // capture time on the video timeline. Packets captured before
    // the epoch (pre-keyframe) or already stale are dropped, never
    // queued: the viewer draws HUD against the frame it belongs to,
    // and a late HUD is worse than a skipped one.
    uint64_t hud_sent_seq = 0, hud_packets = 0;
    auto drain_hud = [&]() {
        if (!ts || !keyed || !epoch_ms) return true;
        HudPacket pkt;
        {
            std::lock_guard<bus::PiMutex> lk(hud_mu_);
            if (hud_latest_.feed_seq == hud_sent_seq ||
                hud_latest_.bytes.empty())
                return true;
            pkt = hud_latest_;
        }
        hud_sent_seq = pkt.feed_seq;
        const uint64_t capture_ms = pkt.capture_us / 1000;
        if (capture_ms < epoch_ms || now_ms() - capture_ms > 500)
            return true;  // stale: skip, the next tick is 100 ms away
        if (!mux.hud(pkt.bytes.data(), pkt.bytes.size(), pts90(capture_ms)))
            return false;
        hud_packets++;
        return ts_flush();
    };
    std::function<bool()> drain_audio = [&]() {
        if (!ts && !mp4) return true;
        for (;;) {
            AudioPacket pkt;
            {
                std::lock_guard<bus::PiMutex> lk(audio_mu_);
                if (audio_queue_.empty()) break;
                pkt = std::move(audio_queue_.front());
                audio_queue_.pop_front();
            }
            if (!audio_fmt) {
                audio_fmt = pkt.fmt;
                printf("usb-stream: audio fmt%d, first packet payload=%zu\n",
                       pkt.fmt, pkt.payload.size());
                fflush(stdout);
            }
            if (pkt.fmt != audio_fmt) continue;
            if (pkt.fmt == 2) {
                const auto& pl = pkt.payload;
                if (pl.size() >= 7 && pl[0] == 0xFF && (pl[1] & 0xF6) == 0xF0) {
                    size_t off = 0;
                    while (off + 7 <= pl.size() && pl[off] == 0xFF &&
                           (pl[off + 1] & 0xF6) == 0xF0) {
                        const size_t flen = (size_t(pl[off + 3] & 3) << 11) |
                                            (size_t(pl[off + 4]) << 3) | (pl[off + 5] >> 5);
                        const size_t hdr_len = (pl[off + 1] & 1) ? 7 : 9;
                        if (flen <= hdr_len || off + flen > pl.size()) break;
                        if (!mux_aac(pl.data() + off + hdr_len, flen - hdr_len,
                                     pkt.arrival_ms))
                            return false;
                        off += flen;
                    }
                } else if (!pl.empty()) {
                    if (!mux_aac(pl.data(), pl.size(), pkt.arrival_ms)) return false;
                }
                continue;
            }
            // fmt3: <=512 samples a packet, two packets per AAC frame.
            int16_t samples[512];
            const size_t got = g726.decode(
                pkt.payload.data(),
                std::min(pkt.payload.size(), size_t(192)), samples);
            pcm.insert(pcm.end(), samples, samples + got);
            while (pcm.size() >= size_t(dvr::AacEncoder::kFrameSamples)) {
                if (!aac_enc) {
                    aac_enc = std::make_unique<dvr::AacEncoder>();
                    if (!aac_enc->ok()) {
                        printf("usb-stream: AAC encoder unavailable, audio off\n");
                        fflush(stdout);
                        aac_enc.reset();
                        pcm.clear();
                        break;
                    }
                }
                std::vector<uint8_t> frame;
                const bool ok = aac_enc->encode(pcm.data(), frame);
                pcm.erase(pcm.begin(),
                          pcm.begin() + dvr::AacEncoder::kFrameSamples);
                if (ok && !frame.empty() &&
                    !mux_aac(frame.data(), frame.size(), pkt.arrival_ms))
                    return false;
            }
        }
        return mp4 ? mp4_maybe_flush() : ts_flush();
    };
    int pending = -1;  // preempting connection for run() to serve next
    while (!stop_.load() && enabled_.load()) {
        // Dead viewer, case 1: USB unplugged (no FIN ever arrives).
        // Two consecutive carrier=0 reads 250 ms apart end the session
        // and free the single viewer slot for the replug.
        if (now_ms() - last_carrier_check >= 250) {
            last_carrier_check = now_ms();
            if (usb_carrier() == 0) {
                if (++carrier_zero_count >= 2) {
                    printf("usb-stream: USB carrier lost, viewer gone\n");
                    fflush(stdout);
                    break;
                }
            } else {
                carrier_zero_count = 0;
            }
        }
        if (!drain_audio()) break;
        if (!drain_hud()) break;
        // Dead viewer, case 2: client closed/reset (poll HUP/ERR, or
        // recv 0). Checked every loop, including while no pictures
        // flow -- the old code only noticed on a failed send.
        {
            pollfd cpfd{client, POLLIN, 0};
            if (poll(&cpfd, 1, 0) > 0) {
                if (cpfd.revents & (POLLHUP | POLLERR)) break;
                if (cpfd.revents & POLLIN) {
                    char sink[256];
                    const ssize_t r = ::recv(client, sink, sizeof(sink), 0);
                    if (r <= 0) break;  // EOF or error: viewer gone
                    // Unexpected client bytes: discard, keep streaming.
                }
            }
        }
        // A second viewer gets a plain 503, not a silent backlog wait --
        // unless this viewer is stale (no successful send for 3 s, e.g.
        // half-open after a replug), in which case the new connection
        // preempts and is served next.
        pollfd lpfd{listen_fd, POLLIN, 0};
        if (poll(&lpfd, 1, 0) > 0) {
            const int extra = ::accept(listen_fd, nullptr, nullptr);
            if (extra >= 0) {
                if (now_ms() - last_send_ok > 3000) {
                    printf("usb-stream: stale viewer preempted by new connection\n");
                    fflush(stdout);
                    pending = extra;
                    break;
                }
                const char* busy = "HTTP/1.1 503 Busy\r\nConnection: close\r\n\r\n";
                send_all(extra, (const uint8_t*)busy, strlen(busy));
                ::close(extra);
            }
        }
        if (resync_.exchange(false) && keyed) {
            keyed = false;
            printf("usb-stream: dropped pictures, resync on keyframe\n");
            fflush(stdout);
        }
        if (!ring_.pop(it)) {
            wake_.wait((ts || mp4) ? 50000 : 200000);  // re-check enabled/stop; TS also audio
            if (!keyed && now_ms() - last_ask > 1000) {
                last_ask = now_ms();
                keyframe_wanted_.store(true);
            }
            continue;
        }
        const uint64_t drops = ring_.drops();
        if (drops != drops_seen) {  // fell behind: resync on a keyframe
            skipped += drops - drops_seen;
            drops_seen = drops;
            if (keyed) {
                keyed = false;
                keyframe_wanted_.store(true);
                printf("usb-stream: viewer behind, dropping to next keyframe\n");
                fflush(stdout);
            }
        }
        if (!keyed && !it.keyframe) { skipped++; it = Item(); continue; }
        std::shared_ptr<const std::vector<std::vector<uint8_t>>> ps;
        if (!keyed) {
            { std::lock_guard<bus::PiMutex> lk(ps_mu_); ps = ps_; }
            keyed = true;
            printf("usb-stream: keyframe, streaming (%zu parameter sets)\n",
                   ps ? ps->size() : 0);
            fflush(stdout);
        }
        const uint8_t* p = it.copy ? it.copy->data() : it.pic->data();
        const size_t n = it.copy ? it.copy->size() : it.pic->len;
        if (ts) {
            const uint64_t t = now_ms();
            if (!epoch_ms) epoch_ms = t;
            if (it.keyframe || t - last_tables_ms >= 500) {
                mux.tables();
                last_tables_ms = t;
            }
            std::vector<uint8_t> au;
            if (ps) for (const auto& set : *ps)
                au.insert(au.end(), set.begin(), set.end());
            au.insert(au.end(), p, p + n);
            mux.video(au.data(), au.size(), pts90(t), it.keyframe);
            if (!ts_flush()) break;
        } else if (mp4) {
            if (!mp4_mux && !ps) {  // parameter sets arrived after keying
                std::lock_guard<bus::PiMutex> lk(ps_mu_); ps = ps_;
            }
            if (!mp4_init(ps)) { skipped++; it = Item(); continue; }
            const uint64_t t = now_ms();
            // r86: anchored duration (see mp4_timeline90 above). The
            // cumulative timeline after this picture equals 750 plus
            // real elapsed time, so bursts cannot inflate it. A real
            // gap (>250 ms, link loss) pauses the timeline instead of
            // inserting a multi-second sample Safari must play through.
            int dur = 750;
            if (!mp4_epoch_ms) {
                mp4_epoch_ms = t;
                mp4_timeline90 = 750;
            } else {
                const uint64_t want = 750 + (t - mp4_epoch_ms) * 90;
                if (want > mp4_timeline90 + 22500) {
                    dur = 2250;
                    mp4_timeline90 += 2250;
                    mp4_epoch_ms = t - (mp4_timeline90 - 750) / 90;
                } else if (want > mp4_timeline90 + 75) {
                    dur = (int)(want - mp4_timeline90);
                    mp4_timeline90 = want;
                } else {
                    dur = 75;
                    mp4_timeline90 += 75;
                }
            }
            mp4_last_pic_ms = t;
            std::vector<uint8_t> smp;
            annexb_to_sample(p, n, smp);
            if (!smp.empty()) {
                MP4E_put_sample(mp4_mux, mp4_wr.mux_track_id, smp.data(),
                                (int)smp.size(), dur,
                                it.keyframe ? MP4E_SAMPLE_RANDOM_ACCESS
                                            : MP4E_SAMPLE_DEFAULT);
                if (!mp4_maybe_flush()) break;
            }
        } else {
            bool ok = true;
            if (ps) for (const auto& set : *ps)
                ok = ok && send_all(client, set.data(), set.size());
            if (!ok || !send_all(client, p, n)) break;
            last_send_ok = now_ms();
        }
        bytes += n;
        pics++;
        it = Item();  // pool buffer back at once
        const uint64_t t = now_ms();
        if (t - last_log >= 5000) {
            printf("usb-stream: %llu pictures, %.2f MB, %llu skipped (5 s)\n",
                   (unsigned long long)pics, bytes / 1e6,
                   (unsigned long long)skipped);
            fflush(stdout);
            last_log = t; bytes = pics = skipped = 0;
        }
    }
    viewer_.store(false);
    ts_viewer_.store(false);
    hud_viewer_.store(false);
    { std::lock_guard<bus::PiMutex> lk(audio_mu_); audio_queue_.clear(); }
    { std::lock_guard<bus::PiMutex> lk(hud_mu_); hud_latest_ = HudPacket(); }
    if (mp4_mux) { MP4E_close(mp4_mux); mp4_h26x_write_close(&mp4_wr); }
    if (ts || mp4) printf("usb-stream: %s audio frames %llu (fmt%d) hud packets %llu\n",
                   mp4 ? "fMP4" : "TS",
                   (unsigned long long)audio_frames, audio_fmt,
                   (unsigned long long)hud_packets);
    while (ring_.pop(it)) it = Item();
    printf("usb-stream: viewer gone\n");
    fflush(stdout);
    return pending;
}

void LiveStreamSink::run() {
    pthread_setname_np(pthread_self(), "usb_stream");
    int listen_fd = -1;
    while (!stop_.load()) {
        if (!enabled_.load()) {
            if (listen_fd >= 0) { ::close(listen_fd); listen_fd = -1; }
            wake_.wait(500000);
            continue;
        }
        if (listen_fd < 0) {
            listen_fd = ::socket(AF_INET, SOCK_STREAM, 0);
            if (listen_fd < 0) { wake_.wait(1000000); continue; }
            int one = 1;
            setsockopt(listen_fd, SOL_SOCKET, SO_REUSEADDR, &one, sizeof(one));
            sockaddr_in addr{};
            addr.sin_family = AF_INET;
            addr.sin_port = htons(kPort);
            const char* bind_addr = getenv("CX10_USB_STREAM_ADDR");
            addr.sin_addr.s_addr = inet_addr(bind_addr ? bind_addr : kBindAddr);
            // The USB address may not exist yet (no cable): retry, quietly.
            if (::bind(listen_fd, (sockaddr*)&addr, sizeof(addr)) != 0 ||
                ::listen(listen_fd, 2) != 0) {
                ::close(listen_fd);
                listen_fd = -1;
                wake_.wait(2000000);
                continue;
            }
            printf("usb-stream: listening on %s:%d/stream.h265\n",
                   bind_addr ? bind_addr : kBindAddr, kPort);
            fflush(stdout);
        }
        pollfd pfd{listen_fd, POLLIN, 0};
        if (poll(&pfd, 1, 500) <= 0) continue;
        sockaddr_in peer{};
        socklen_t plen = sizeof(peer);
        int client = ::accept(listen_fd, (sockaddr*)&peer, &plen);
        if (client < 0) continue;
        // Serve, following preemption: a stale viewer's replacement
        // connection is handed back and served immediately.
        while (client >= 0) {
            int one = 1;
            setsockopt(client, IPPROTO_TCP, TCP_NODELAY, &one, sizeof(one));
            timeval tv{2, 0};  // a stuck viewer disconnects, never stalls us
            setsockopt(client, SOL_SOCKET, SO_SNDTIMEO, &tv, sizeof(tv));
            // Keepalive so a half-open viewer (unplug, no FIN) is
            // eventually reset even when no pictures are flowing.
            setsockopt(client, SOL_SOCKET, SO_KEEPALIVE, &one, sizeof(one));
            int idle = 5, intvl = 2, cnt = 3;
            setsockopt(client, IPPROTO_TCP, TCP_KEEPIDLE, &idle, sizeof(idle));
            setsockopt(client, IPPROTO_TCP, TCP_KEEPINTVL, &intvl, sizeof(intvl));
            setsockopt(client, IPPROTO_TCP, TCP_KEEPCNT, &cnt, sizeof(cnt));
            const int next = serve(client, listen_fd);
            ::close(client);
            client = next;
        }
    }
    if (listen_fd >= 0) ::close(listen_fd);
}
