import com.cx10.usbstream.ScreenRecordClock;

public class ScreenRecordClockTest {
    private static int checks;

    private static void check(boolean ok, String name) {
        checks++;
        if (!ok) throw new AssertionError(name);
    }

    public static void main(String[] args) {
        // Frame 0 is due immediately: no arm/keyframe wait.
        check(ScreenRecordClock.frameIndexForElapsedMs(0) == 0,
                "frame0 immediate");
        check(ScreenRecordClock.framePtsUs(0) == 0, "pts0");
        check(ScreenRecordClock.frameIndexForElapsedMs(33) == 0,
                "33ms still frame0");
        check(ScreenRecordClock.frameIndexForElapsedMs(34) == 1,
                "34ms frame1");
        check(ScreenRecordClock.frameIndexForElapsedMs(1000) == 30,
                "1s frame30");
        check(ScreenRecordClock.framePtsUs(30) == 1000000,
                "frame30 pts 1s");
        // Slow capture: index jumps by elapsed, duration honest.
        check(ScreenRecordClock.frameIndexForElapsedMs(250) == 7,
                "250ms frame7");
        check(ScreenRecordClock.nextFrameElapsedMs(0) == 33,
                "next frame 33ms");
        check(ScreenRecordClock.nextFrameElapsedMs(29) == 1000,
                "next after 29 is 1s");

        // Audio arrival stamps, monotonic by one AAC frame
        // (1024 samples at 8 kHz = 128 ms).
        check(ScreenRecordClock.audioPtsUs(0, -1, 8000) == 0,
                "audio first at 0");
        check(ScreenRecordClock.audioPtsUs(10000, 0, 8000) == 128000,
                "audio burst nudged");
        check(ScreenRecordClock.audioPtsUs(200000, 0, 8000) == 200000,
                "audio late keeps arrival");
        check(ScreenRecordClock.audioPtsUs(-5, -1, 8000) == 0,
                "audio negative clamped");

        // Muxer start: needs encoder format; audio format,
        // deadline, or finishing each release it. Nothing here
        // waits for arm state or a stream keyframe.
        check(!ScreenRecordClock.muxerReady(false, true, 0, 700, false),
                "no video format no muxer");
        check(ScreenRecordClock.muxerReady(true, true, 0, 700, false),
                "audio known starts now");
        check(!ScreenRecordClock.muxerReady(true, false, 699, 700, false),
                "audio wait holds briefly");
        check(ScreenRecordClock.muxerReady(true, false, 700, 700, false),
                "audio deadline starts video-only");
        check(ScreenRecordClock.muxerReady(true, false, 10, 700, true),
                "stop starts muxer to finalize");

        System.out.println("ScreenRecordClockTest PASS " + checks);
    }
}
