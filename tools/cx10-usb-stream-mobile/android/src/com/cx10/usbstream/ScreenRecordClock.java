package com.cx10.usbstream;

/**
 * Pure timing/size rules for composite (picture + HUD)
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
 * - v19 records at the received stream's native size
 *   (1536x864 stays 1536x864, 1920x1080 stays 1920x1080)
 *   instead of v18's fixed 1280x720, still at 30 fps so the
 *   PixelCopy + GL upload + encode load stays bounded on
 *   the Pad 5; bit rate scales with pixel count. Unknown
 *   size (REC pressed before any link) falls back to
 *   1920x1080, the goggles' panel/max mode size, because a
 *   single MP4 cannot change dimensions mid-file and REC
 *   must still start immediately without waiting for link.
 * - Video and audio share the button-press zero point:
 *   encoder PTS are rebased by the recording epoch, not by
 *   the first encoded frame, so a slow encoder setup does
 *   not shift sound ahead of picture (Dot v18 review).
 * - The muxer may start as soon as the encoder format is
 *   known and either the microphone format is known, the
 *   short audio wait expired, or the user already stopped;
 *   it never waits for arm/keyframe.
 */
public final class ScreenRecordClock {

    public static final int FPS = 30;
    public static final int FALLBACK_WIDTH = 1920;
    public static final int FALLBACK_HEIGHT = 1080;
    public static final int MAX_WIDTH = 1920;
    public static final int MAX_HEIGHT = 1080;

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

    /** Native recording size for a received stream size.
     *  Exact native size for every CX10 mode (1280x720,
     *  1536x864, 1920x1080); only guards are even dimensions
     *  (H.264 encoder requirement, at most 1 px cropped) and
     *  a 1920x1080 cap so a hypothetical larger stream cannot
     *  make encoder creation fail outright. Unknown size
     *  (<=0, REC before link) uses the fallback size. */
    public static int[] recordSize(int nativeWidth,
                                   int nativeHeight) {
        int w = nativeWidth;
        int h = nativeHeight;
        if (w <= 0 || h <= 0) {
            return new int[]{FALLBACK_WIDTH, FALLBACK_HEIGHT};
        }
        if (w > MAX_WIDTH || h > MAX_HEIGHT) {
            double scale = Math.min((double) MAX_WIDTH / w,
                    (double) MAX_HEIGHT / h);
            w = (int) Math.round(w * scale);
            h = (int) Math.round(h * scale);
        }
        w = Math.max(160, w & ~1);
        h = Math.max(90, h & ~1);
        return new int[]{w, h};
    }

    /** Bit rate scaled by pixel count from v18's
     *  1280x720@30 = 8 Mbps (~0.29 bit/pixel/frame):
     *  1536x864 -> ~11.5 Mbps, 1920x1080 -> ~18 Mbps. */
    public static int recordBitRate(int width, int height) {
        long rate = (long) width * height * 87 / 10;
        if (rate < 2000000L) rate = 2000000L;
        if (rate > 20000000L) rate = 20000000L;
        return (int) rate;
    }

    /** Rebase an encoder PTS (nanoTime epoch, us) onto the
     *  button-press zero point shared with audio. The first
     *  frame keeps its real offset (encoder setup time is a
     *  genuine gap, not trimmed), forced monotonic. */
    public static long videoPtsUs(long encoderPtsUs,
                                  long epochUs,
                                  long lastPtsUs,
                                  boolean haveLast) {
        long pts = encoderPtsUs - epochUs;
        if (pts < 0) pts = 0;
        if (haveLast && pts <= lastPtsUs) pts = lastPtsUs + 1;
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
