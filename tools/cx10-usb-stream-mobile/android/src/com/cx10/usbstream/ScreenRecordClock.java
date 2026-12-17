package com.cx10.usbstream;

/**
 * Pure timing rules for v18 composite (picture + HUD)
 * recording. Kept Android-free so the host tests can pin the
 * behaviour that matters on the tablet:
 *
 * - Recording starts on the button press, not on an air-unit
 *   arm state or a stream keyframe: frame 0 is due at elapsed
 *   0 and later frame indices come from wall-clock elapsed
 *   time, so a slow capture drops recording frames instead of
 *   stretching the file duration.
 * - AAC samples are stamped by arrival elapsed time (the same
 *   clock the displayed picture is captured on), forced
 *   monotonic by at least one AAC frame duration.
 * - The muxer may start as soon as the encoder format is
 *   known and either the microphone format is known, the
 *   short audio wait expired, or the user already stopped;
 *   it never waits for arm/keyframe.
 */
public final class ScreenRecordClock {

    public static final int FPS = 30;

    private ScreenRecordClock() { }

    public static long frameIndexForElapsedMs(long elapsedMs) {
        if (elapsedMs <= 0) return 0;
        return elapsedMs * FPS / 1000;
    }

    public static long framePtsUs(long frameIndex) {
        if (frameIndex <= 0) return 0;
        return frameIndex * 1000000L / FPS;
    }

    public static long nextFrameElapsedMs(long frameIndex) {
        return (frameIndex + 1) * 1000L / FPS;
    }

    public static long audioPtsUs(long elapsedUs, long lastPtsUs,
                           int sampleRate) {
        long pts = Math.max(0, elapsedUs);
        if (lastPtsUs >= 0 && sampleRate > 0) {
            long frameDurUs = 1024L * 1000000L / sampleRate;
            if (pts < lastPtsUs + frameDurUs) {
                pts = lastPtsUs + frameDurUs;
            }
        }
        return pts;
    }

    public static boolean muxerReady(boolean haveVideoFormat,
                              boolean haveAudioFormat,
                              long nowMs, long audioDeadlineMs,
                              boolean finishing) {
        if (!haveVideoFormat) return false;
        return haveAudioFormat || finishing
                || nowMs >= audioDeadlineMs;
    }
}
