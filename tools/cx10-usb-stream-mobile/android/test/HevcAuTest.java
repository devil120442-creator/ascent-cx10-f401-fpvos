import com.cx10.usbstream.HevcAu;
import com.cx10.usbstream.RecordTimeline;

import java.util.Arrays;

/** Host tests for v16 recording fixes: AU cleanup for the
 *  muxer and the force-reconnect decision. */
public class HevcAuTest {
    static int checks;
    static void ok(boolean cond, String name) {
        checks++;
        if (!cond) throw new AssertionError("FAIL: " + name);
    }

    static byte[] nal(int type, int payload) {
        // 4-byte start code + 2-byte header + payload bytes.
        byte[] b = new byte[4 + 2 + payload];
        b[3] = 1;
        b[4] = (byte) (type << 1);
        b[5] = 1;
        for (int i = 0; i < payload; i++) b[6 + i] = (byte) (0x40 + i);
        return b;
    }

    static byte[] cat(byte[]... parts) {
        int n = 0;
        for (byte[] p : parts) n += p.length;
        byte[] out = new byte[n];
        int pos = 0;
        for (byte[] p : parts) {
            System.arraycopy(p, 0, out, pos, p.length);
            pos += p.length;
        }
        return out;
    }

    public static void main(String[] args) {
        byte[] csd = cat(nal(32, 4), nal(33, 8), nal(34, 3));
        byte[] idr = nal(19, 20);
        byte[] trail = nal(1, 10);
        byte[] aud = nal(35, 1);

        // AUD stripped, IDR kept.
        byte[] cleaned = HevcAu.forMuxer(cat(aud, csd, idr), csd, true);
        ok(Arrays.equals(cleaned, cat(csd, idr)), "aud stripped");

        // Keyframe without parameter sets gets csd prepended.
        cleaned = HevcAu.forMuxer(cat(aud, idr), csd, true);
        ok(Arrays.equals(cleaned, cat(csd, idr)), "csd prepended");

        // Non-keyframe: no prepend, AUD still stripped.
        cleaned = HevcAu.forMuxer(cat(aud, trail), csd, false);
        ok(Arrays.equals(cleaned, trail), "non-key no prepend");

        // Clean AU returned unchanged (same array).
        byte[] clean = cat(csd, idr);
        ok(HevcAu.forMuxer(clean, csd, true) == clean, "clean unchanged");

        // 3-byte start codes normalized when cleaning.
        byte[] aud3 = {0, 0, 1, (byte) (35 << 1), 1, 0x50};
        byte[] trail3 = {0, 0, 1, (byte) (1 << 1), 1, 0x41, 0x42};
        cleaned = HevcAu.forMuxer(cat(aud3, trail3), csd, false);
        ok(cleaned.length == 4 + 4 && cleaned[3] == 1
                && ((cleaned[4] >> 1) & 0x3f) == 1, "3-byte normalized");

        // Force-reconnect decision (v16): only while armed and
        // waiting, after the grace period, with cooldown.
        ok(!RecordTimeline.shouldForceReconnect(false, false, 5000, 99999),
                "not wanted");
        ok(!RecordTimeline.shouldForceReconnect(true, true, 5000, 99999),
                "already recording");
        ok(!RecordTimeline.shouldForceReconnect(true, false, 500, 99999),
                "grace period");
        ok(RecordTimeline.shouldForceReconnect(true, false, 1500, 99999),
                "waiting too long");
        ok(!RecordTimeline.shouldForceReconnect(true, false, 1500, 3000),
                "cooldown");
        ok(RecordTimeline.shouldForceReconnect(true, false, 1500, 9000),
                "cooldown over");

        System.out.println("HevcAuTest PASS (" + checks + " checks)");
    }
}
