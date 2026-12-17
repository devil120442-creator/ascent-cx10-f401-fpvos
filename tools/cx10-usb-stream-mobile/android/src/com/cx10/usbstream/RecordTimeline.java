package com.cx10.usbstream;

/**
 * Pure-Java recording timeline decisions for the v15 tablet
 * recorder, host-testable without Android. The recorder muxes
 * the received H.265 access units and AAC frames into MP4
 * without re-encoding; this class owns the rules that keep the
 * file valid:
 *
 * - A segment only starts on a video keyframe, so the MP4 never
 *   opens with dependent frames a player cannot decode.
 * - Stream PTS (TS timeline, arbitrary epoch) is rebased to the
 *   segment's first keyframe; audio keeps its offset against
 *   that keyframe (clamped at 0) so lip sync survives.
 * - Timestamps handed to the muxer are strictly monotonic per
 *   track (MediaMuxer rejects going backwards); a repeated or
 *   slightly early PTS is nudged 1 us past the previous sample
 *   instead of failing the whole recording.
 * - A PTS jump backwards by more than a second means the
 *   stream restarted (reconnect / replug / mode change): the
 *   caller finalizes the current file and starts a new segment
 *   at the next keyframe instead of writing a broken timeline.
 */
public final class RecordTimeline {

    public static final long RESTART_BACKWARD_US = 1000000L;

    // v16: the air encoder uses intra refresh, so mid-stream
    // keyframes are rare (viewer connect / mode change). v15
    // armed recording and waited for a keyframe that might
    // never come: nothing was ever saved and the waiting state
    // was only in the hidden debug panel. If no keyframe has
    // started the segment after this grace period, reconnect
    // once: a fresh viewer makes the goggles start on a fresh
    // keyframe (same mechanism the decoder watchdog uses).
    public static final long KEYFRAME_WAIT_MS = 1200;
    public static final long FORCE_RECONNECT_COOLDOWN_MS = 8000;

    /** Pure decision, host-tested: force a reconnect to get a
     *  keyframe only while armed-but-not-recording, after the
     *  grace period, and not more often than the cooldown. */
    public static boolean shouldForceReconnect(boolean wanted,
            boolean segmentActive, long waitingMs,
            long sinceLastForceMs) {
        return wanted && !segmentActive
                && waitingMs >= KEYFRAME_WAIT_MS
                && sinceLastForceMs >= FORCE_RECONNECT_COOLDOWN_MS;
    }

    private boolean started;
    private long basePtsUs;
    private long lastVideoPtsUs = -1;
    private long lastAudioPtsUs = -1;
    private long lastRawVideoPtsUs = -1;

    public void reset() {
        started = false;
        basePtsUs = 0;
        lastVideoPtsUs = -1;
        lastAudioPtsUs = -1;
        lastRawVideoPtsUs = -1;
    }

    public boolean started() {
        return started;
    }

    /** True when this raw video PTS belongs to a restarted
     *  stream and the current segment must be finalized first. */
    public boolean isRestart(long rawVideoPtsUs) {
        return started && lastRawVideoPtsUs >= 0
                && rawVideoPtsUs < lastRawVideoPtsUs - RESTART_BACKWARD_US;
    }

    /**
     * Offer a video access unit. Returns the muxer PTS in
     * microseconds, or -1 to skip this AU (not started yet and
     * not a keyframe). The first keyframe starts the segment.
     */
    public long videoPts(long rawPtsUs, boolean keyframe) {
        if (!started) {
            if (!keyframe) return -1;
            started = true;
            basePtsUs = rawPtsUs;
            lastVideoPtsUs = -1;
            lastAudioPtsUs = -1;
        }
        lastRawVideoPtsUs = rawPtsUs;
        long pts = rawPtsUs - basePtsUs;
        if (pts < 0) pts = 0;
        if (pts <= lastVideoPtsUs) pts = lastVideoPtsUs + 1;
        lastVideoPtsUs = pts;
        return pts;
    }

    /**
     * Offer an audio frame. Returns the muxer PTS, or -1 to skip
     * (segment not started yet: audio before the first keyframe
     * has no picture to sync to and is dropped, at most one GOP).
     */
    public long audioPts(long rawPtsUs) {
        if (!started) return -1;
        long pts = rawPtsUs - basePtsUs;
        if (pts < 0) pts = 0;
        if (pts <= lastAudioPtsUs) pts = lastAudioPtsUs + 1;
        lastAudioPtsUs = pts;
        return pts;
    }

    /** Segment duration so far (newest sample), microseconds. */
    public long durationUs() {
        return Math.max(lastVideoPtsUs, lastAudioPtsUs);
    }
}
