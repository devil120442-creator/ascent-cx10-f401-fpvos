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

        // v19 native recording size: exact CX10 mode sizes,
        // unknown -> 1920x1080 fallback, odd -> even crop,
        // oversize -> capped preserving aspect.
        int[] sz = ScreenRecordClock.recordSize(1536, 864);
        check(sz[0] == 1536 && sz[1] == 864, "864 native exact");
        sz = ScreenRecordClock.recordSize(1920, 1080);
        check(sz[0] == 1920 && sz[1] == 1080, "1080 native exact");
        sz = ScreenRecordClock.recordSize(1280, 720);
        check(sz[0] == 1280 && sz[1] == 720, "720 native exact");
        sz = ScreenRecordClock.recordSize(0, 0);
        check(sz[0] == 1920 && sz[1] == 1080,
                "unknown size fallback 1080");
        sz = ScreenRecordClock.recordSize(1535, 863);
        check(sz[0] == 1534 && sz[1] == 862, "odd size even crop");
        sz = ScreenRecordClock.recordSize(3840, 2160);
        check(sz[0] == 1920 && sz[1] == 1080, "oversize capped");
        check(ScreenRecordClock.recordBitRate(1280, 720)
                == 8017920, "720 bitrate ~8M");
        check(ScreenRecordClock.recordBitRate(1536, 864)
                == 11545804, "864 bitrate ~11.5M");
        check(ScreenRecordClock.recordBitRate(1920, 1080)
                == 18040320, "1080 bitrate ~18M");

        // Shared A/V zero: first video frame 250 ms after the
        // press keeps 250 ms (not trimmed to 0), audio at the
        // same elapsed time lands on the same PTS.
        check(ScreenRecordClock.videoPtsUs(1000250000L,
                1000000000L, -1, false) == 250000,
                "first frame offset kept");
        check(ScreenRecordClock.videoPtsUs(999000000L,
                1000000000L, -1, false) == 0,
                "pre-epoch clamped");
        check(ScreenRecordClock.videoPtsUs(1000250000L,
                1000000000L, 250000, true) == 250001,
                "video pts monotonic");

        System.out.println("ScreenRecordClockTest PASS " + checks);
    }
}
