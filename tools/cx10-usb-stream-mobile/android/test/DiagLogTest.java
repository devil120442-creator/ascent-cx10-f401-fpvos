import com.cx10.usbstream.DiagLog;
public class DiagLogTest {
    public static void main(String[] a) {
        DiagLog log = new DiagLog();
        log.add("first"); log.add("first"); log.add("second\nline2");
        if (log.size() != 2) throw new AssertionError("dedup");
        String s = log.snapshot();
        if (!s.contains("first") || !s.contains("line2"))
            throw new AssertionError("snapshot");
        for (int i = 0; i < 300; i++) log.add("e" + i);
        if (log.size() != 200) throw new AssertionError("bound");
        if (log.snapshot().contains("] first"))
            throw new AssertionError("evict");
        log.clear();
        if (log.size() != 0) throw new AssertionError("clear");
        System.out.println("DiagLogTest OK");
    }
}
