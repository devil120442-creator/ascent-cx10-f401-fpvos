package com.cx10.usbstream;

import java.io.ByteArrayOutputStream;
import java.util.ArrayList;
import java.util.List;

/**
 * Incremental Annex-B H.265 parser for the CX10 r80 USB live stream
 * (raw stream, no timestamps). Pure Java, no Android dependencies,
 * so it can be host-tested.
 *
 * Access units are split on AUD NALs or on a VCL NAL whose
 * first_slice_segment_in_pic_flag is set while the current access
 * unit already holds a VCL NAL. Parameter sets (VPS/SPS/PPS) are
 * reported separately whenever they change, and are also kept in
 * the access unit bytes so a decoder can resync on a keyframe.
 */
public final class AnnexBParser {

    public interface Listener {
        /** VPS/SPS/PPS (each including a 4-byte start code) changed. */
        void onParameterSets(byte[] vps, byte[] sps, byte[] pps);

        /** One access unit, Annex-B with 4-byte start codes.
         *  temporalId is the VCL nuh_temporal_id (0 = base layer;
         *  higher layers never reference-check against dropping:
         *  a picture may only reference temporal_id <= its own,
         *  so shedding tid>=1 AUs cannot break the tid 0 chain). */
        void onAccessUnit(byte[] data, boolean keyframe, int temporalId);
    }

    private static final int MAX_PENDING = 4 * 1024 * 1024;

    private final Listener listener;
    private final ByteArrayOutputStream pending = new ByteArrayOutputStream();
    private final List<byte[]> auNals = new ArrayList<>();
    private boolean auHasVcl;
    private boolean auKeyframe;
    private int auTemporalId;

    private byte[] vps, sps, pps;
    private boolean paramSetsDirty;

    public long resyncDrops;
    public long accessUnits;
    public long keyframes;

    public AnnexBParser(Listener listener) {
        this.listener = listener;
    }

    public synchronized void reset() {
        pending.reset();
        auNals.clear();
        auHasVcl = false;
        auKeyframe = false;
        auTemporalId = 0;
        vps = sps = pps = null;
        paramSetsDirty = false;
    }

    public synchronized void feed(byte[] data, int off, int len) {
        pending.write(data, off, len);
        byte[] buf = pending.toByteArray();
        int pos = 0;
        int nalStart = -1; // index just after the start code
        int i = 0;
        while (i + 3 <= buf.length) {
            int scLen = startCodeLen(buf, i);
            if (scLen == 0) {
                i++;
                continue;
            }
            if (nalStart >= 0) {
                emitNal(buf, nalStart, i);
            } else if (i > 0) {
                // Garbage before the first start code.
                resyncDrops++;
            }
            i += scLen;
            nalStart = i;
            pos = i;
        }
        // Keep the incomplete tail: from the last start code onward,
        // minus a possible partial start code at the very end.
        pending.reset();
        if (nalStart >= 0) {
            // Re-emit the start code so the tail stays self-contained.
            pending.write(0);
            pending.write(0);
            pending.write(0);
            pending.write(1);
            pending.write(buf, nalStart, buf.length - nalStart);
        } else {
            int keep = Math.min(buf.length, 3);
            pending.write(buf, buf.length - keep, keep);
        }
        if (pending.size() > MAX_PENDING) {
            // No start code for megabytes: drop and resync.
            pending.reset();
            resyncDrops++;
        }
    }

    /** Flush a trailing access unit (end of stream). */
    public synchronized void flush() {
        byte[] buf = pending.toByteArray();
        pending.reset();
        int sc = startCodeLen(buf, 0);
        if (sc > 0 && buf.length > sc) {
            emitNal(buf, sc, buf.length);
        }
        flushAu();
    }

    private static int startCodeLen(byte[] b, int i) {
        if (i + 4 <= b.length && b[i] == 0 && b[i + 1] == 0 && b[i + 2] == 0 && b[i + 3] == 1) {
            return 4;
        }
        if (i + 3 <= b.length && b[i] == 0 && b[i + 1] == 0 && b[i + 2] == 1) {
            return 3;
        }
        return 0;
    }

    private void emitNal(byte[] buf, int from, int to) {
        // Trim trailing zero bytes that belong to the next start code
        // prefix (zero_byte / trailing_zero_8bits are not part of the NAL).
        int end = to;
        while (end > from && buf[end - 1] == 0) {
            end--;
        }
        if (end - from < 2) {
            return; // too short for a NAL header
        }
        int nalType = (buf[from] >> 1) & 0x3f;
        byte[] nal = new byte[4 + (end - from)];
        nal[3] = 1;
        System.arraycopy(buf, from, nal, 4, end - from);

        boolean isVcl = nalType <= 31;
        boolean isAud = nalType == 35;
        boolean firstSlice = isVcl && end - from >= 3 && (buf[from + 2] & 0x80) != 0;

        if (isAud || (firstSlice && auHasVcl)) {
            flushAu();
        }
        if (!isVcl && auHasVcl && nalType != 36 && nalType != 37) {
            // Parameter sets / SEI after a picture belong to the next AU.
            // (36/37 are EOS/EOB and stay with the current AU.)
            flushAu();
        }

        if (nalType == 32) {
            if (!java.util.Arrays.equals(vps, nal)) { vps = nal; paramSetsDirty = true; }
        } else if (nalType == 33) {
            if (!java.util.Arrays.equals(sps, nal)) { sps = nal; paramSetsDirty = true; }
        } else if (nalType == 34) {
            if (!java.util.Arrays.equals(pps, nal)) { pps = nal; paramSetsDirty = true; }
        }

        auNals.add(nal);
        if (isVcl) {
            if (!auHasVcl && end - from >= 2) {
                // nuh_temporal_id_plus1 is the low 3 bits of the
                // second NAL header byte.
                auTemporalId = Math.max(0, (buf[from + 1] & 0x07) - 1);
            }
            auHasVcl = true;
            if (nalType >= 16 && nalType <= 21) {
                auKeyframe = true; // BLA / IDR / CRA
            }
        }
    }

    private void flushAu() {
        if (!auHasVcl) {
            // Only parameter sets / SEI so far: keep them for the next AU,
            // but still report changed parameter sets right away.
            reportParamSets();
            return;
        }
        int total = 0;
        for (byte[] n : auNals) total += n.length;
        byte[] data = new byte[total];
        int p = 0;
        for (byte[] n : auNals) {
            System.arraycopy(n, 0, data, p, n.length);
            p += n.length;
        }
        boolean key = auKeyframe;
        int tid = auTemporalId;
        auNals.clear();
        auHasVcl = false;
        auKeyframe = false;
        auTemporalId = 0;
        reportParamSets();
        accessUnits++;
        if (key) keyframes++;
        listener.onAccessUnit(data, key, tid);
    }

    private void reportParamSets() {
        if (paramSetsDirty && vps != null && sps != null && pps != null) {
            paramSetsDirty = false;
            listener.onParameterSets(vps, sps, pps);
        }
    }
}
