import com.cx10.usbstream.LoadShedder;

public class LoadShedderTest {
    static int failures;

    static void check(String name, boolean ok) {
        System.out.println((ok ? "PASS " : "FAIL ") + name);
        if (!ok) failures++;
    }

    public static void main(String[] args) {
        LoadShedder s = new LoadShedder();
        check("empty queue admits tid2", !s.shouldShed(2, false, 0));
        check("tid0 never shed (Pad v11 case)",
                !new LoadShedder().shouldShed(0, false,
                        10 * 1024 * 1024));
        // Crossing the tid2 threshold sheds tid>=2 only.
        check("backlog sheds tid2",
                s.shouldShed(2, false, 200 * 1024));
        check("backlog still admits tid1",
                !s.shouldShed(1, false, 200 * 1024));
        // Queue dips: ceiling must not rise again within the GOP,
        // later tid2 AUs may reference the shed ones (Dot v11).
        check("ceiling latched after dip",
                s.shouldShed(2, false, 0));
        // Deeper backlog lowers to base layer only.
        check("deep backlog sheds tid1",
                s.shouldShed(1, false, 500 * 1024));
        check("deep backlog admits tid0",
                !s.shouldShed(0, false, 500 * 1024));
        check("tid1 latched after dip",
                s.shouldShed(1, false, 0));
        // Keyframe is always admitted and resets the ceiling.
        check("keyframe admitted", !s.shouldShed(0, true, 500 * 1024));
        check("ceiling reset at keyframe",
                !s.shouldShed(2, false, 0));
        if (failures > 0) {
            System.out.println(failures + " FAILURES");
            System.exit(1);
        }
        System.out.println("ALL PASS");
    }
}
