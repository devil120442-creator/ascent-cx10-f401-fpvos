package com.cx10.usbstream;

/**
 * Minimal HEVC SPS dimension parser (pure Java, host-testable).
 * The v15 recorder needs picture width/height for the MP4
 * track format before it can start at a keyframe; waiting for
 * the decoder output format can miss the first keyframe and,
 * with this encoder's long GOP, delay recording start by a
 * whole GOP. Parsing the SPS the parser already delivers
 * removes that wait. Only the fields up to the conformance
 * window are read; anything malformed returns null and the
 * caller falls back to the decoder-reported size.
 */
public final class HevcSps {

    private HevcSps() { }

    private static final class Bits {
        private final byte[] data;
        private int pos; // bit position
        Bits(byte[] data) { this.data = data; }
        int u(int n) {
            int v = 0;
            for (int i = 0; i < n; i++) {
                int byteIdx = pos >> 3;
                if (byteIdx >= data.length) {
                    throw new IndexOutOfBoundsException("sps short");
                }
                v = (v << 1) | ((data[byteIdx] >> (7 - (pos & 7))) & 1);
                pos++;
            }
            return v;
        }
        int ue() {
            int zeros = 0;
            while (u(1) == 0) {
                zeros++;
                if (zeros > 31) {
                    throw new IllegalArgumentException("ue too long");
                }
            }
            return (1 << zeros) - 1 + (zeros > 0 ? u(zeros) : 0);
        }
    }

    /** Strip emulation-prevention bytes (00 00 03 -> 00 00). */
    private static byte[] unescape(byte[] in, int off, int len) {
        byte[] out = new byte[len];
        int o = 0;
        int zeros = 0;
        for (int i = off; i < off + len; i++) {
            int b = in[i] & 0xff;
            if (zeros >= 2 && b == 0x03) {
                zeros = 0;
                continue;
            }
            out[o++] = in[i];
            zeros = b == 0 ? zeros + 1 : 0;
        }
        byte[] trimmed = new byte[o];
        System.arraycopy(out, 0, trimmed, 0, o);
        return trimmed;
    }

    /**
     * Parse an SPS NAL (with or without Annex-B start code).
     * Returns {width, height} display size, or null.
     */
    public static int[] dimensions(byte[] spsNal) {
        if (spsNal == null) return null;
        int off = 0;
        if (spsNal.length >= 4 && spsNal[0] == 0 && spsNal[1] == 0
                && spsNal[2] == 0 && spsNal[3] == 1) {
            off = 4;
        } else if (spsNal.length >= 3 && spsNal[0] == 0
                && spsNal[1] == 0 && spsNal[2] == 1) {
            off = 3;
        }
        if (spsNal.length - off < 3) return null;
        int nalType = (spsNal[off] >> 1) & 0x3f;
        if (nalType != 33) return null; // not SPS
        try {
            Bits b = new Bits(unescape(spsNal, off + 2,
                    spsNal.length - off - 2));
            b.u(4); // sps_video_parameter_set_id
            int maxSubLayers = b.u(3);
            b.u(1); // sps_temporal_id_nesting_flag
            // profile_tier_level(general, maxSubLayers)
            b.u(2); b.u(1); b.u(5); // profile_space/tier/profile_idc
            b.u(32);                 // profile_compatibility_flags
            b.u(1); b.u(1); b.u(1); b.u(1); // source/constraint flags
            b.u(32); b.u(12);        // reserved 44 bits
            b.u(8);                  // general_level_idc
            boolean[] subProfile = new boolean[maxSubLayers];
            boolean[] subLevel = new boolean[maxSubLayers];
            for (int i = 0; i < maxSubLayers; i++) {
                subProfile[i] = b.u(1) != 0;
                subLevel[i] = b.u(1) != 0;
            }
            if (maxSubLayers < 8) {
                b.u(2 * (8 - maxSubLayers)); // reserved_zero_2bits
            }
            for (int i = 0; i < maxSubLayers; i++) {
                if (subProfile[i]) {
                    b.u(2); b.u(1); b.u(5); b.u(32);
                    b.u(1); b.u(1); b.u(1); b.u(1);
                    b.u(32); b.u(12);
                }
                if (subLevel[i]) b.u(8);
            }
            b.ue(); // sps_seq_parameter_set_id
            int chroma = b.ue();
            if (chroma == 3) b.u(1); // separate_colour_plane_flag
            int width = b.ue();
            int height = b.ue();
            if (b.u(1) != 0) { // conformance_window_flag
                int left = b.ue();
                int right = b.ue();
                int top = b.ue();
                int bottom = b.ue();
                int subW = chroma == 1 || chroma == 2 ? 2 : 1;
                int subH = chroma == 1 ? 2 : 1;
                width -= subW * (left + right);
                height -= subH * (top + bottom);
            }
            if (width <= 0 || height <= 0
                    || width > 8192 || height > 8192) {
                return null;
            }
            return new int[]{width, height};
        } catch (Exception e) {
            return null;
        }
    }
}
