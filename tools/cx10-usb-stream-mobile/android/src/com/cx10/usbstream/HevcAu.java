package com.cx10.usbstream;

import java.io.ByteArrayOutputStream;

/**
 * Pure-Java Annex-B access-unit cleanup for the tablet recorder
 * (v16), host-testable without Android.
 *
 * MediaMuxer's MPEG-4 writer converts Annex-B samples to
 * length-prefixed form itself, but two stream habits can make
 * it reject or mis-mark a segment:
 *
 * - AUD NALs (type 35) carry no picture data; some muxer
 *   builds treat a sample starting with AUD as non-sync even
 *   when the IDR follows in the same sample, which can make
 *   muxer.stop() fail and the whole file get deleted.
 * - A CRA/BLA keyframe AU may arrive without VPS/SPS/PPS in
 *   the AU (parameter sets were sent earlier in the stream);
 *   the MP4 sample then is not self-contained for players
 *   that seek to it. Prepending the known csd (VPS+SPS+PPS,
 *   Annex-B) fixes that.
 *
 * Only the recorded copy is cleaned; the decoder keeps
 * receiving the original AU untouched.
 */
public final class HevcAu {

    private HevcAu() { }

    /**
     * Return the AU with AUD NALs removed and, for keyframes
     * lacking a VPS, csd prepended. Returns the original array
     * when nothing needs changing.
     */
    public static byte[] forMuxer(byte[] au, byte[] csd,
                                  boolean keyframe) {
        if (au == null || au.length == 0) return au;
        boolean hasAud = false;
        boolean hasVps = false;
        int i = 0;
        while (i + 3 <= au.length) {
            int sc = startCodeLen(au, i);
            if (sc == 0) { i++; continue; }
            int nal = i + sc;
            if (nal < au.length) {
                int type = (au[nal] >> 1) & 0x3f;
                if (type == 35) hasAud = true;
                if (type == 32) hasVps = true;
            }
            i = nal + 1;
        }
        boolean prepend = keyframe && !hasVps
                && csd != null && csd.length > 0;
        if (!hasAud && !prepend) return au;
        ByteArrayOutputStream out = new ByteArrayOutputStream(
                au.length + (prepend ? csd.length : 0));
        if (prepend) out.write(csd, 0, csd.length);
        // Copy NAL by NAL, skipping AUDs. Bytes before the
        // first start code (should not happen) are dropped.
        int pos = 0;
        while (pos + 3 <= au.length) {
            int sc = startCodeLen(au, pos);
            if (sc == 0) { pos++; continue; }
            int nalStart = pos;
            int nal = pos + sc;
            int next = au.length;
            for (int j = nal; j + 3 <= au.length; j++) {
                if (startCodeLen(au, j) > 0) { next = j; break; }
            }
            int type = nal < au.length
                    ? (au[nal] >> 1) & 0x3f : -1;
            if (type != 35) {
                // Normalize to a 4-byte start code.
                out.write(0); out.write(0); out.write(0); out.write(1);
                out.write(au, nal, next - nal);
            }
            pos = next;
            if (next == au.length) break;
        }
        return out.toByteArray();
    }

    private static int startCodeLen(byte[] b, int i) {
        if (i + 4 <= b.length && b[i] == 0 && b[i + 1] == 0
                && b[i + 2] == 0 && b[i + 3] == 1) return 4;
        if (i + 3 <= b.length && b[i] == 0 && b[i + 1] == 0
                && b[i + 2] == 1) return 3;
        return 0;
    }
}
