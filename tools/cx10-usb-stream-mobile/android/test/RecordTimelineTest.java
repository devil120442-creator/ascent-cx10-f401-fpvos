import com.cx10.usbstream.RecordTimeline;

/** Host test: v15 recorder timeline rules. */
public class RecordTimelineTest {
    private static int checks;

    private static void eq(long want, long got, String what) {
        checks++;
        if (want != got) {
            throw new AssertionError(what + ": want " + want
                    + " got " + got);
        }
    }

    private static void isTrue(boolean cond, String what) {
        checks++;
        if (!cond) throw new AssertionError(what);
    }

    public static void main(String[] args) {
        RecordTimeline t = new RecordTimeline();
        // Audio and non-keyframe video before the first keyframe
        // are skipped: the MP4 must open on a decodable picture.
        eq(-1, t.audioPts(5000000), "audio before start skipped");
        eq(-1, t.videoPts(5000000, false), "non-key before start skipped");
        isTrue(!t.started(), "not started before keyframe");

        // First keyframe rebases the arbitrary TS epoch to 0.
        eq(0, t.videoPts(5000000, true), "keyframe rebased to 0");
        isTrue(t.started(), "started at keyframe");
        eq(8333, t.videoPts(5008333, false), "120 fps step kept");
        // Audio keeps its offset against the keyframe; an audio
        // frame stamped slightly before it clamps to 0.
        eq(0, t.audioPts(4999000), "early audio clamped");
        eq(128000, t.audioPts(5128000), "audio offset kept");
        // Repeated / early PTS is nudged monotonic, never fails.
        eq(8334, t.videoPts(5008333, false), "repeat video nudged");
        eq(128001, t.audioPts(5128000), "repeat audio nudged");
        eq(128001, t.durationUs(), "duration is newest sample");

        // Small backward jitter is not a restart; a >1 s jump
        // backwards (reconnect, PTS epoch reset) is.
        isTrue(!t.isRestart(5000000), "small jitter not restart");
        isTrue(t.isRestart(3000000), "big backward jump is restart");

        // After reset (new segment) the next keyframe re-bases.
        t.reset();
        eq(-1, t.videoPts(100000, false), "new segment waits keyframe");
        eq(0, t.videoPts(108333, true), "new segment rebased");
        eq(4167, t.audioPts(112500), "new segment audio offset");

        System.out.println("RecordTimelineTest PASS (" + checks
                + " checks)");
    }
}
