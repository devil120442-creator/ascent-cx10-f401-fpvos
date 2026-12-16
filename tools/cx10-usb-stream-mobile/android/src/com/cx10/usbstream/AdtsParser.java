package com.cx10.usbstream;

import java.io.ByteArrayOutputStream;

/**
 * Incremental ADTS AAC parser for the audio track of the CX10
 * r83+ /stream.ts (AAC-LC 8 kHz mono from the air-unit
 * microphone; fmt2 passthrough or fmt3 decoded + re-encoded on
 * the goggles). Pure Java, host-testable.
 *
 * Frames may be split across TS packets at arbitrary boundaries.
 * Each complete frame is delivered without its ADTS header (raw
 * AAC access unit, as MediaCodec expects) together with the
 * sample rate, channel count and 2-byte AudioSpecificConfig
 * (csd-0) derived from the header, so a format change restarts
 * the decoder instead of feeding it mismatched frames.
 */
public final class AdtsParser {

    public interface Listener {
        /** One raw AAC frame (ADTS header stripped). */
        void onAudioFrame(byte[] data, int sampleRate, int channels,
                          byte[] csd0);
    }

    private static final int[] SAMPLE_RATES = {
            96000, 88200, 64000, 48000, 44100, 32000,
            24000, 22050, 16000, 12000, 11025, 8000, 7350
    };
    private static final int MAX_PENDING = 64 * 1024;

    private final Listener listener;
    private final ByteArrayOutputStream pending = new ByteArrayOutputStream();

    public volatile long frames;
    public long resyncDrops;

    public AdtsParser(Listener listener) {
        this.listener = listener;
    }

    /** Drop a partial frame after a queue overflow, keeping
     *  counters for the status line. */
    public synchronized void resetBuffers() {
        pending.reset();
    }

    public synchronized void reset() {
        pending.reset();
        frames = 0;
        resyncDrops = 0;
    }

    public synchronized void feed(byte[] data, int off, int len) {
        pending.write(data, off, len);
        byte[] buf = pending.toByteArray();
        int pos = 0;
        while (buf.length - pos >= 7) {
            if (buf[pos] != (byte) 0xff || (buf[pos + 1] & 0xf6) != 0xf0) {
                pos++;
                resyncDrops++;
                continue;
            }
            int profile = (buf[pos + 2] >> 6) & 0x3;        // 1 = AAC-LC
            int rateIndex = (buf[pos + 2] >> 2) & 0xf;
            int channels = ((buf[pos + 2] & 0x1) << 2)
                    | ((buf[pos + 3] >> 6) & 0x3);
            int frameLength = ((buf[pos + 3] & 0x3) << 11)
                    | ((buf[pos + 4] & 0xff) << 3)
                    | ((buf[pos + 5] >> 5) & 0x7);
            int headerLength = (buf[pos + 1] & 0x1) != 0 ? 7 : 9;
            if (rateIndex >= SAMPLE_RATES.length || channels == 0
                    || frameLength <= headerLength
                    || frameLength > MAX_PENDING) {
                pos++;
                resyncDrops++;
                continue;
            }
            if (buf.length - pos < frameLength) break; // wait for rest
            int sampleRate = SAMPLE_RATES[rateIndex];
            // AudioSpecificConfig: object type (profile+1), sampling
            // index, channel configuration. AAC-LC 8 kHz mono is
            // 0x15 0x88, matching the iOS renderer.
            int asc = ((profile + 1) << 11) | (rateIndex << 7)
                    | (channels << 3);
            byte[] csd0 = {(byte) (asc >> 8), (byte) asc};
            byte[] frame = new byte[frameLength - headerLength];
            System.arraycopy(buf, pos + headerLength, frame, 0, frame.length);
            pos += frameLength;
            frames++;
            listener.onAudioFrame(frame, sampleRate, channels, csd0);
        }
        pending.reset();
        if (pos < buf.length) {
            pending.write(buf, pos, buf.length - pos);
        }
        if (pending.size() > MAX_PENDING) {
            pending.reset();
            resyncDrops++;
        }
    }
}
