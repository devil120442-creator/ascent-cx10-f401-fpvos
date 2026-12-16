package com.cx10.usbstream;

import java.io.ByteArrayOutputStream;

/**
 * Incremental MPEG-TS demuxer for the CX10 r83+ /stream.ts
 * (H.265 video PID 0x100 + AAC ADTS audio PID 0x101; PAT/PMT
 * ignored). Pure Java, host-testable, mirroring the iOS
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
    }

    public static final int VIDEO_PID = 0x100;
    public static final int AUDIO_PID = 0x101;
    private static final int PACKET = 188;

    private final Listener listener;
    private final ByteArrayOutputStream pending = new ByteArrayOutputStream();
    private final ByteArrayOutputStream videoBatch = new ByteArrayOutputStream();
    private final ByteArrayOutputStream audioBatch = new ByteArrayOutputStream();

    public volatile long videoPackets;
    public volatile long audioPackets;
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
    }

    public synchronized void reset() {
        pending.reset();
        videoBatch.reset();
        audioBatch.reset();
        videoPackets = 0;
        audioPackets = 0;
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

    private void process(byte[] pkt, int base) {
        boolean pusi = (pkt[base + 1] & 0x40) != 0;
        int pid = ((pkt[base + 1] & 0x1f) << 8) | (pkt[base + 2] & 0xff);
        if (pid != VIDEO_PID && pid != AUDIO_PID) return; // PAT/PMT/other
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
        if (pusi) {
            // PES header: 00 00 01, stream_id, length(2), flags(2),
            // header_data_length, then header data (PTS etc.).
            if (end - pos < 9 || pkt[pos] != 0 || pkt[pos + 1] != 0
                    || pkt[pos + 2] != 1) {
                return;
            }
            int headerDataLength = pkt[pos + 8] & 0xff;
            pos += 9 + headerDataLength;
            if (pos > end) return;
        }
        if (pos >= end) return;
        if (pid == VIDEO_PID) {
            videoPackets++;
            if (audioBatch.size() > 0) {
                byte[] d = audioBatch.toByteArray();
                audioBatch.reset();
                listener.onAudioData(d, 0, d.length);
            }
            videoBatch.write(pkt, pos, end - pos);
        } else {
            audioPackets++;
            if (videoBatch.size() > 0) {
                byte[] d = videoBatch.toByteArray();
                videoBatch.reset();
                listener.onVideoData(d, 0, d.length);
            }
            audioBatch.write(pkt, pos, end - pos);
        }
    }
}
