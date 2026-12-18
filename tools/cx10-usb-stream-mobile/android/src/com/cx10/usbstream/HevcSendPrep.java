package com.cx10.usbstream;

import java.io.ByteArrayOutputStream;

/**
 * Prepare MediaCodec HEVC encoder output for the goggles' PC
 * screen receiver (192.168.3.1:8081), which expects a raw
 * Annex-B stream like the PC tool sends (ffmpeg -f hevc):
 * VPS/SPS/PPS before keyframes, no container, no timestamps.
 *
 * Android encoders usually emit Annex-B already and repeat the
 * parameter sets in-band on keyframes, but that is vendor
 * behaviour, not a guarantee: some emit csd-0 only via
 * MediaFormat and start the stream at the first IDR. This
 * helper normalises both cases: it strips any in-band
 * VPS/SPS/PPS/AUD from a keyframe access unit and prepends the
 * known-good csd-0 parameter sets, so every keyframe the
 * goggles receive is self-contained. Non-keyframe units pass
 * through untouched.
 *
 * Pure Java, host-tested (ScreenSendTest).
 */
public final class HevcSendPrep {

    // HEVC NAL unit types (nal_unit_type, 6 bits after the
    // forbidden_zero_bit).
    public static final int NAL_VPS = 32;
    public static final int NAL_SPS = 33;
    public static final int NAL_PPS = 34;
    public static final int NAL_AUD = 35;
    public static final int NAL_IDR_W_RADL = 19;
    public static final int NAL_IDR_N_LP = 20;
    public static final int NAL_CRA = 21;

    private HevcSendPrep() { }

    /** NAL type of the unit starting at {@code off} (after its
     *  start code), or -1 if the bytes do not parse. */
    public static int nalType(byte[] b, int off, int len) {
        int sc = startCodeLen(b, off, len);
        if (sc < 0 || off + sc >= off + len) return -1;
        return (b[off + sc] >> 1) & 0x3f;
    }

    /** Length of the Annex-B start code at {@code off}
     *  (3 or 4), or -1 if there is none. */
    public static int startCodeLen(byte[] b, int off, int len) {
        if (len >= 4 && b[off] == 0 && b[off + 1] == 0
                && b[off + 2] == 0 && b[off + 3] == 1) {
            return 4;
        }
        if (len >= 3 && b[off] == 0 && b[off + 1] == 0
                && b[off + 2] == 1) {
            return 3;
        }
        return -1;
    }

    public static boolean isKeyframe(byte[] b, int off, int len) {
        int[] starts = nalStarts(b, off, len);
        for (int s : starts) {
            int t = nalType(b, s, off + len - s);
            if (t == NAL_IDR_W_RADL || t == NAL_IDR_N_LP
                    || t == NAL_CRA) {
                return true;
            }
        }
        return false;
    }

    public static boolean hasParameterSets(byte[] b, int off, int len) {
        boolean vps = false, sps = false, pps = false;
        for (int s : nalStarts(b, off, len)) {
            int t = nalType(b, s, off + len - s);
            if (t == NAL_VPS) vps = true;
            if (t == NAL_SPS) sps = true;
            if (t == NAL_PPS) pps = true;
        }
        return vps && sps && pps;
    }

    /**
     * Return the access unit ready to send. For a keyframe with
     * known csd-0 parameter sets, in-band VPS/SPS/PPS/AUD are
     * removed and csd-0 is prepended exactly once. Anything
     * else (non-keyframe, unknown csd) is returned as a copy
     * unchanged.
     */
    public static byte[] prepare(byte[] au, int off, int len,
                                 byte[] csd0) {
        if (csd0 == null || csd0.length == 0
                || !isKeyframe(au, off, len)) {
            byte[] copy = new byte[len];
            System.arraycopy(au, off, copy, 0, len);
            return copy;
        }
        ByteArrayOutputStream out =
                new ByteArrayOutputStream(csd0.length + len);
        out.write(csd0, 0, csd0.length);
        int[] starts = nalStarts(au, off, len);
        for (int i = 0; i < starts.length; i++) {
            int s = starts[i];
            int e = (i + 1 < starts.length) ? starts[i + 1] : off + len;
            int t = nalType(au, s, e - s);
            if (t == NAL_VPS || t == NAL_SPS || t == NAL_PPS
                    || t == NAL_AUD) {
                continue;
            }
            out.write(au, s, e - s);
        }
        return out.toByteArray();
    }

    /** Offsets of every Annex-B start code in the range. Bytes
     *  before the first start code are ignored by callers. */
    static int[] nalStarts(byte[] b, int off, int len) {
        java.util.ArrayList<Integer> starts =
                new java.util.ArrayList<>();
        int end = off + len;
        int i = off;
        while (i + 2 < end) {
            if (b[i] == 0 && b[i + 1] == 0 && b[i + 2] == 1) {
                // Prefer the 4-byte form when a zero precedes.
                int s = (i > off && b[i - 1] == 0) ? i - 1 : i;
                if (starts.isEmpty()
                        || starts.get(starts.size() - 1) != s) {
                    starts.add(s);
                }
                i += 3;
            } else {
                i++;
            }
        }
        int[] r = new int[starts.size()];
        for (int k = 0; k < r.length; k++) r[k] = starts.get(k);
        return r;
    }
}
