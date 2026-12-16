import com.cx10.usbstream.AnnexBParser;
import java.io.ByteArrayOutputStream;
import java.util.ArrayList;
import java.util.List;

/** Host test: javac AnnexBParser + this file, run main. */
public class AnnexBParserTest {
    static List<String> events = new ArrayList<>();
    static int failures = 0;

    static byte[] nal(int type, int... payload) {
        ByteArrayOutputStream o = new ByteArrayOutputStream();
        o.write(0); o.write(0); o.write(0); o.write(1);
        o.write((type << 1) & 0x7e); // forbidden_zero + type
        o.write(1);                  // nuh_layer_id + temporal_id_plus1
        for (int b : payload) o.write(b);
        return o.toByteArray();
    }

    static byte[] sliceTid(int type, int temporalId, int fill) {
        ByteArrayOutputStream o = new ByteArrayOutputStream();
        o.write(0); o.write(0); o.write(0); o.write(1);
        o.write((type << 1) & 0x7e);
        o.write((temporalId + 1) & 0x07); // nuh_temporal_id_plus1
        o.write(0x80); o.write(fill); o.write(fill); o.write(0x40);
        return o.toByteArray();
    }

    static byte[] slice(int type, boolean first, int fill) {
        // first payload byte: first_slice_segment_in_pic_flag in bit 7
        return nal(type, first ? 0x80 : 0x00, fill, fill, 0x40);
    }

    static void check(String name, boolean ok) {
        System.out.println((ok ? "PASS " : "FAIL ") + name);
        if (!ok) failures++;
    }

    public static void main(String[] args) throws Exception {
        AnnexBParser p = new AnnexBParser(new AnnexBParser.Listener() {
            public void onParameterSets(byte[] v, byte[] s, byte[] pp) {
                events.add("params");
            }
            public void onAccessUnit(byte[] d, boolean key, int tid) {
                events.add("au key=" + key + " len=" + d.length);
            }
        });

        ByteArrayOutputStream stream = new ByteArrayOutputStream();
        stream.write(nal(32, 1, 2, 3));        // VPS
        stream.write(nal(33, 4, 5, 6, 7));     // SPS
        stream.write(nal(34, 8, 9));           // PPS
        stream.write(slice(19, true, 0x11));   // IDR
        stream.write(slice(1, true, 0x22));    // non-IDR
        stream.write(slice(1, false, 0x33));   // same AU second slice
        stream.write(nal(35, 0x10));           // AUD
        stream.write(slice(1, true, 0x44));    // non-IDR after AUD
        stream.write(slice(19, true, 0x55));   // IDR
        byte[] data = stream.toByteArray();

        // Feed in awkward 7-byte chunks to cross every boundary.
        for (int i = 0; i < data.length; i += 7) {
            p.feed(data, i, Math.min(7, data.length - i));
        }
        p.flush();
        System.out.println(events);
        check("params reported once", events.stream().filter(e -> e.equals("params")).count() == 1);
        check("4 access units", p.accessUnits == 4);
        check("2 keyframes", p.keyframes == 2);
        check("first AU is keyframe", events.get(1).startsWith("au key=true"));
        check("second AU (2 slices) not key", events.get(2).startsWith("au key=false"));

        // Garbage prefix + 3-byte start codes resync.
        events.clear();
        AnnexBParser p2 = new AnnexBParser(new AnnexBParser.Listener() {
            public void onParameterSets(byte[] v, byte[] s, byte[] pp) { events.add("params"); }
            public void onAccessUnit(byte[] d, boolean key, int tid) { events.add("au key=" + key); }
        });
        ByteArrayOutputStream s2 = new ByteArrayOutputStream();
        s2.write(new byte[]{9, 9, 9});
        s2.write(new byte[]{0, 0, 1, (32 << 1), 1, 1});
        s2.write(new byte[]{0, 0, 1, (33 << 1), 1, 2});
        s2.write(new byte[]{0, 0, 1, (34 << 1), 1, 3});
        s2.write(slice(19, true, 0x66));
        byte[] d2 = s2.toByteArray();
        p2.feed(d2, 0, d2.length);
        p2.flush();
        System.out.println(events);
        check("resync after garbage", p2.accessUnits == 1 && p2.keyframes == 1);

        // Temporal ids: base layer tid 0, enhancement tid 2.
        final List<Integer> tids = new ArrayList<>();
        AnnexBParser p3 = new AnnexBParser(new AnnexBParser.Listener() {
            public void onParameterSets(byte[] v, byte[] s, byte[] pp) { }
            public void onAccessUnit(byte[] d, boolean key, int tid) { tids.add(tid); }
        });
        ByteArrayOutputStream s3 = new ByteArrayOutputStream();
        s3.write(sliceTid(19, 0, 0x11));
        s3.write(sliceTid(1, 2, 0x22));
        s3.write(sliceTid(1, 1, 0x33));
        s3.write(sliceTid(1, 0, 0x44));
        byte[] d3 = s3.toByteArray();
        p3.feed(d3, 0, d3.length);
        p3.flush();
        check("temporal ids 0,2,1,0", tids.toString().equals("[0, 2, 1, 0]"));

        System.out.println(failures == 0 ? "ALL PASS" : failures + " FAILURES");
        System.exit(failures == 0 ? 0 : 1);
    }
}
