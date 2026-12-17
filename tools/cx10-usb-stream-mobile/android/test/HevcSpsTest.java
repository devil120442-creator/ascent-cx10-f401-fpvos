import com.cx10.usbstream.HevcSps;

import java.io.ByteArrayOutputStream;

/** Host test: SPS dimension parsing for the v15 recorder. */
public class HevcSpsTest {
    private static int checks;

    private static final class BitWriter {
        private final ByteArrayOutputStream out =
                new ByteArrayOutputStream();
        private int cur;
        private int bits;
        void u(int value, int n) {
            for (int i = n - 1; i >= 0; i--) {
                cur = (cur << 1) | ((value >> i) & 1);
                if (++bits == 8) {
                    out.write(cur);
                    cur = 0;
                    bits = 0;
                }
            }
        }
        void ue(int value) {
            int code = value + 1;
            int zeros = 31 - Integer.numberOfLeadingZeros(code);
            u(0, zeros);
            u(code, zeros + 1);
        }
        byte[] finish() {
            u(1, 1); // rbsp stop bit
            while (bits != 0) u(0, 1);
            return out.toByteArray();
        }
    }

    private static byte[] sps(int width, int height, int chroma,
                              int maxSubLayers, int cropRight,
                              int cropBottom) {
        BitWriter b = new BitWriter();
        b.u(0, 4);              // vps id
        b.u(maxSubLayers, 3);
        b.u(1, 1);              // temporal nesting
        b.u(0, 2); b.u(0, 1); b.u(1, 5);   // profile Main
        b.u(0x60000000, 32);
        b.u(1, 1); b.u(0, 1); b.u(0, 1); b.u(0, 1);
        b.u(0, 32); b.u(0, 12);
        b.u(120, 8);            // level 4.0
        for (int i = 0; i < maxSubLayers; i++) {
            b.u(0, 1); b.u(0, 1); // no sub-layer profile/level
        }
        if (maxSubLayers < 8) b.u(0, 2 * (8 - maxSubLayers));
        b.ue(0);                // sps id
        b.ue(chroma);
        if (chroma == 3) b.u(0, 1);
        b.ue(width);
        b.ue(height);
        if (cropRight > 0 || cropBottom > 0) {
            b.u(1, 1);
            b.ue(0); b.ue(cropRight); b.ue(0); b.ue(cropBottom);
        } else {
            b.u(0, 1);
        }
        byte[] rbsp = b.finish();
        // NAL header: type 33, layer 0, temporal+1 = 1.
        byte[] nal = new byte[4 + 2 + rbsp.length];
        nal[3] = 1;
        nal[4] = (byte) (33 << 1);
        nal[5] = 1;
        System.arraycopy(rbsp, 0, nal, 6, rbsp.length);
        return nal;
    }

    private static void eq(int w, int h, byte[] nal, String what) {
        checks++;
        int[] d = HevcSps.dimensions(nal);
        if (d == null || d[0] != w || d[1] != h) {
            throw new AssertionError(what + ": want " + w + "x" + h
                    + " got " + (d == null ? "null"
                            : d[0] + "x" + d[1]));
        }
    }

    public static void main(String[] args) {
        eq(1536, 864, sps(1536, 864, 1, 1, 0, 0), "864p chroma420");
        eq(1920, 1080, sps(1920, 1080, 1, 0, 0, 0), "1080p sub0");
        eq(1280, 720, sps(1280, 720, 1, 6, 0, 0), "720p sub6");
        // Conformance window: coded 1536x864 cropped by
        // right=0 bottom=... chroma420 crop units 2x2.
        eq(1536, 860, sps(1536, 864, 1, 1, 0, 2), "crop bottom");
        eq(1528, 864, sps(1536, 864, 1, 1, 4, 0), "crop right");
        checks++;
        if (HevcSps.dimensions(null) != null) {
            throw new AssertionError("null sps");
        }
        checks++;
        if (HevcSps.dimensions(new byte[]{0, 0, 0, 1, 0x40, 1, 0})
                != null) {
            throw new AssertionError("non-sps rejected");
        }
        checks++;
        if (HevcSps.dimensions(new byte[]{0, 0, 0, 1, 0x42, 1})
                != null) {
            throw new AssertionError("truncated sps rejected");
        }
        System.out.println("HevcSpsTest PASS (" + checks + " checks)");
    }
}
