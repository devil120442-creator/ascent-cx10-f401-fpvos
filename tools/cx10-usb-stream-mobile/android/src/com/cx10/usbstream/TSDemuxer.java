package com.cx10.usbstream;

import java.io.ByteArrayOutputStream;

/**
 * Incremental MPEG-TS demuxer for the CX10 r83+ /stream.ts
 * (H.265 video PID 0x100 + AAC ADTS audio PID 0x101 + HUD
 * private data PID 0x102 since the r113 source candidate;
 * PAT/PMT ignored). Pure Java, host-testable, mirroring the iOS
 * TSDemuxer.swift logic.
 *
 * PES headers are stripped; payload bytes are delivered as they
 * arrive (video payload is Annex-B, audio payload is ADTS; both
 * may be split across TS packets at arbitrary boundaries, which
 * the downstream parsers already handle incrementally).
 *
 * Consecutive payload of one PID inside a single feed() call is
 * coalesced into one listener call (flushed when the PID switches
 * or the feed ends, so stream order is preserved). Delivering
 * every ~184-byte TS payload separately made the Annex-B parser
 * rescan and recopy the whole pending access unit per packet,
 * which at 120 fps can stall the receive thread long enough for
 * the decoder input queue to overflow.
 */
public final class TSDemuxer {

    public interface Listener {
        void onVideoData(byte[] data, int off, int len);
        void onAudioData(byte[] data, int off, int len);
        /** Video PES PTS (90 kHz, 33-bit), in stream order, before
         *  that PES payload. Lets the viewer stamp decoder input
         *  with the stream timeline and draw HUD against the frame
         *  it belongs to. */
        default void onVideoPts(long pts90) { }
        /** Audio PES PTS (90 kHz, 33-bit), before that PES
         *  payload. Lets the v15 recorder stamp AAC frames on
         *  the same timeline as video instead of guessing. */
        default void onAudioPts(long pts90) { }
        /** One complete HUD packet (PES payload) with its PTS. */
        default void onHudData(byte[] data, long pts90) { }
    }

    public static final int VIDEO_PID = 0x100;
    public static final int AUDIO_PID = 0x101;
    public static final int HUD_PID = 0x102;
    private static final int PACKET = 188;

    private final Listener listener;
    private final ByteArrayOutputStream pending = new ByteArrayOutputStream();
    private final ByteArrayOutputStream videoBatch = new ByteArrayOutputStream();
    private final ByteArrayOutputStream audioBatch = new ByteArrayOutputStream();
    // HUD PES assembly: the muxer sends each HUD PES contiguously
    // with an explicit PES length, so a complete packet is known
    // exactly; an interleaved other PID means a lost packet and the
    // partial HUD is discarded rather than parsed.
    private final ByteArrayOutputStream hudBatch = new ByteArrayOutputStream();
    private int hudExpected = -1;
    private long hudPts90 = -1;

    public volatile long videoPackets;
    public volatile long audioPackets;
    public volatile long hudPackets;
    public long resyncDrops;

    public TSDemuxer(Listener listener) {
        this.listener = listener;
    }

    /** Drop partial packets/batches after a queue overflow,
     *  keeping counters (audioPackets drives the microphone
     *  watchdog; zeroing it would false-trigger a reconnect). */
    public synchronized void resetBuffers() {
        pending.reset();
        videoBatch.reset();
        audioBatch.reset();
        hudBatch.reset();
        hudExpected = -1;
        hudPts90 = -1;
    }

    public synchronized void reset() {
        resetBuffers();
        videoPackets = 0;
        audioPackets = 0;
        hudPackets = 0;
        resyncDrops = 0;
    }

    public synchronized void feed(byte[] data, int off, int len) {
        pending.write(data, off, len);
        byte[] buf = pending.toByteArray();
        int pos = 0;
        while (buf.length - pos >= PACKET) {
            if (buf[pos] != 0x47) {
                int found = -1;
                for (int i = pos + 1; i < buf.length; i++) {
                    if (buf[i] == 0x47
                            && (i + PACKET >= buf.length
                                || buf[i + PACKET] == 0x47)) {
                        found = i;
                        break;
                    }
                }
                if (found < 0) {
                    // Keep the tail so a sync byte on the boundary
                    // is not thrown away.
                    pos = Math.max(pos, buf.length - 2 * PACKET);
                    break;
                }
                resyncDrops += found - pos;
                pos = found;
                continue;
            }
            process(buf, pos);
            pos += PACKET;
        }
        pending.reset();
        if (pos < buf.length) {
            pending.write(buf, pos, buf.length - pos);
        }
        flushBatches();
    }

    private void flushBatches() {
        if (videoBatch.size() > 0) {
            byte[] d = videoBatch.toByteArray();
            videoBatch.reset();
            listener.onVideoData(d, 0, d.length);
        }
        if (audioBatch.size() > 0) {
            byte[] d = audioBatch.toByteArray();
            audioBatch.reset();
            listener.onAudioData(d, 0, d.length);
        }
    }

    private static long parsePts(byte[] pkt, int pos) {
        // PES PTS field: prefix(4) PTS[32..30] marker PTS[29..15]
        // marker PTS[14..0] marker.
        return ((long) ((pkt[pos] >> 1) & 0x7) << 30)
                | ((long) (pkt[pos + 1] & 0xff) << 22)
                | ((long) ((pkt[pos + 2] >> 1) & 0x7f) << 15)
                | ((long) (pkt[pos + 3] & 0xff) << 7)
                | ((pkt[pos + 4] >> 1) & 0x7f);
    }

    private void process(byte[] pkt, int base) {
        boolean pusi = (pkt[base + 1] & 0x40) != 0;
        int pid = ((pkt[base + 1] & 0x1f) << 8) | (pkt[base + 2] & 0xff);
        if (pid != VIDEO_PID && pid != AUDIO_PID && pid != HUD_PID) {
            return; // PAT/PMT/other
        }
        int adaptationControl = (pkt[base + 3] >> 4) & 0x3;
        if (adaptationControl == 0 || adaptationControl == 2) {
            return; // no payload
        }
        int pos = base + 4;
        if (adaptationControl == 3) {
            pos += 1 + (pkt[base + 4] & 0xff);
        }
        int end = base + PACKET;
        if (pos >= end) return;
        long pts90 = -1;
        int pesPayloadLength = -1;
        if (pusi) {
            // PES header: 00 00 01, stream_id, length(2), flags(2),
            // header_data_length, then header data (PTS etc.).
            if (end - pos < 9 || pkt[pos] != 0 || pkt[pos + 1] != 0
                    || pkt[pos + 2] != 1) {
                return;
            }
            int pesLength = ((pkt[pos + 4] & 0xff) << 8)
                    | (pkt[pos + 5] & 0xff);
            int headerDataLength = pkt[pos + 8] & 0xff;
            if ((pkt[pos + 7] & 0x80) != 0 && headerDataLength >= 5
                    && pos + 14 <= end) {
                pts90 = parsePts(pkt, pos + 9);
            }
            if (pesLength > 0) {
                pesPayloadLength = pesLength - 3 - headerDataLength;
            }
            pos += 9 + headerDataLength;
            if (pos > end) return;
        }
        if (pos >= end) return;
        if (pid == HUD_PID) {
            hudPackets++;
            if (pusi) {
                flushBatches(); // keep stream order for PTS/HUD
                hudBatch.reset();
                hudExpected = pesPayloadLength;
                hudPts90 = pts90;
                if (hudExpected <= 0 || hudExpected > 16384) {
                    hudExpected = -1;
                    return;
                }
            } else if (hudExpected < 0) {
                return; // continuation without a start: lost packet
            }
            int take = Math.min(end - pos, hudExpected - hudBatch.size());
            if (take > 0) hudBatch.write(pkt, pos, take);
            if (hudBatch.size() >= hudExpected) {
                byte[] d = hudBatch.toByteArray();
                long pts = hudPts90;
                hudBatch.reset();
                hudExpected = -1;
                hudPts90 = -1;
                flushBatches();
                listener.onHudData(d, pts);
            }
            return;
        }
        // A video/audio packet inside a HUD PES means HUD packets
        // were lost; discard the partial HUD instead of parsing it.
        if (hudExpected >= 0) {
            hudBatch.reset();
            hudExpected = -1;
            hudPts90 = -1;
        }
        if (pid == VIDEO_PID) {
            videoPackets++;
            if (pusi && pts90 >= 0) {
                flushBatches(); // previous AU payload first
                listener.onVideoPts(pts90);
            }
            if (audioBatch.size() > 0) {
                byte[] d = audioBatch.toByteArray();
                audioBatch.reset();
                listener.onAudioData(d, 0, d.length);
            }
            videoBatch.write(pkt, pos, end - pos);
        } else {
            audioPackets++;
            if (pusi && pts90 >= 0) {
                flushBatches(); // previous audio payload first
                listener.onAudioPts(pts90);
            }
            if (videoBatch.size() > 0) {
                byte[] d = videoBatch.toByteArray();
                videoBatch.reset();
                listener.onVideoData(d, 0, d.length);
            }
            audioBatch.write(pkt, pos, end - pos);
        }
    }
}
