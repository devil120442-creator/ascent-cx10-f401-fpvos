package com.cx10.usbstream;

import android.content.ContentValues;
import android.content.Context;
import android.graphics.Bitmap;
import android.media.MediaCodec;
import android.media.MediaCodecInfo;
import android.media.MediaFormat;
import android.media.MediaMuxer;
import android.media.MediaScannerConnection;
import android.net.Uri;
import android.opengl.EGL14;
import android.opengl.EGLConfig;
import android.opengl.EGLContext;
import android.opengl.EGLDisplay;
import android.opengl.EGLExt;
import android.opengl.EGLSurface;
import android.opengl.GLES20;
import android.opengl.GLUtils;
import android.os.Build;
import android.os.Environment;
import android.os.ParcelFileDescriptor;
import android.os.Process;
import android.os.SystemClock;
import android.provider.MediaStore;
import android.view.Surface;

import java.io.File;
import java.io.IOException;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.FloatBuffer;
import java.text.SimpleDateFormat;
import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Date;
import java.util.List;
import java.util.Locale;

/**
 * v19 tablet recorder: records what the tablet is actually
 * showing -- the received picture with the HUD drawn on it --
 * instead of muxing the raw received H.265 (v15-v17, no HUD,
 * keyframe-gated start, forced reconnect to obtain one).
 *
 * User direction 2026-12-18: record the received picture plus
 * the drawn HUD directly, without waiting for the aircraft to
 * arm/unlock, and (v19, same day) at the received stream's
 * native resolution instead of v18's fixed 1280x720. So the
 * button press starts the file clock immediately and
 * snapshots the current stream size (1536x864 in 864p mode,
 * 1920x1080 in 1080p, 1280x720 in 720p; 1920x1080 if REC is
 * pressed before any link, when the size is not known yet --
 * one MP4 cannot change dimensions mid-file, so a mode
 * change during recording is scaled into the file size and
 * the next recording picks up the new native size).
 * MainActivity captures the SurfaceView picture (PixelCopy)
 * and draws the same HudOverlayView (plus the alarm banner)
 * onto a native-size bitmap; this class encodes that bitmap
 * at 30 fps (native size, not native frame rate, to bound
 * the Pad 5 load) through an OpenGL-rendered
 * MediaCodec input surface (Canvas lockCanvas on an encoder
 * surface is documented to possibly fail, and Xiaomi devices
 * are reported to have hardware-canvas problems, so GL is the
 * supported path) and muxes the received AAC microphone
 * frames alongside when present.
 *
 * No arm state, no stream keyframe and no reconnect are
 * involved: before the air unit links (or while disarmed) the
 * file simply contains the black/no-signal picture with
 * whatever HUD is on screen, and it keeps recording across
 * reconnects, mode changes and arm/disarm -- exactly what the
 * spectator saw. The trade-off versus v15-v17 is deliberate:
 * the file is a native-size 30 fps H.264 composite (HUD
 * burned in, bit rate scaled by pixel count: ~11.5 Mbps at
 * 1536x864, ~18 Mbps at 1920x1080), not the full-rate raw
 * H.265; the goggles recording remains the full-quality
 * original. Native size costs more PixelCopy + GL upload +
 * encode load than v18's 720p on the tablet only (the
 * goggles see no extra load: same stream, same single
 * viewer); if the encoder refuses the native size the
 * recording falls back to 1280x720 and the state line says
 * so, instead of losing the file. Dot v18 review items
 * also fixed here: video/audio share the button-press
 * zero point (encoder PTS rebased by epoch, not first
 * frame) and close() no longer joins threads on the UI
 * thread.
 *
 * Threading: a capture thread paces frames, asks the
 * FrameSource for a composited bitmap, renders it to the
 * encoder and drains encoder output; a writer thread owns
 * MediaMuxer/MediaStore; AAC is offered from the decoder
 * thread. Offers only enqueue (bounded); if storage falls
 * behind, recording stops with a visible reason instead of
 * stalling the live picture.
 */
public final class Mp4Recorder {

    public interface Listener {
        /** Human-readable state change for the status line. */
        void onRecordState(String message);
    }

    /** MainActivity: return a bitmap of the given size filled
     *  with picture + HUD, or null to skip this frame
     *  (duration preserved by timestamps). Called on the
     *  capture thread; must not block. Ownership of a
     *  returned bitmap passes to the recorder, which hands
     *  it back through release() after GL upload -- each
     *  in-flight PixelCopy owns its own bitmap, so a late
     *  callback can never write into a bitmap another frame
     *  is using (Dot v18 review). */
    public interface FrameSource {
        Bitmap capture(int width, int height);
        void release(Bitmap bitmap);
    }

    // Encoder-refusal fallback only; normal recordings use
    // the native stream size (ScreenRecordClock.recordSize).
    private static final int FALLBACK_ENC_WIDTH = 1280;
    private static final int FALLBACK_ENC_HEIGHT = 720;
    private static final long QUEUE_MAX_BYTES = 16L * 1024 * 1024;
    // How long the muxer waits for a microphone format that is
    // not known yet before starting video-only. The recording
    // itself (frames, clock, REC banner) starts at once; only
    // the MP4 track layout decision waits, and encoded samples
    // are buffered meanwhile, so nothing is lost.
    private static final long AUDIO_WAIT_MS = 700;

    private final Context context;
    private final Listener listener;
    private final FrameSource frameSource;

    // Guarded by this.
    private boolean wanted;
    private boolean finalizing;
    private int generation;
    private long startElapsedMs;
    private long startNanoTime;
    private long lastDurationMs;
    private String currentName = "-";
    private String state = "未錄影";
    private int sessionAudioRate;
    private int sessionAudioChannels;
    private byte[] sessionAudioCsd;
    private long lastAudioPtsUs = -1;
    private boolean audioLayoutNoAudio;
    private Thread captureThread;
    private volatile int recordWidth;
    private volatile int recordHeight;

    private volatile long bytesWritten;
    private volatile long framesEncoded;
    private volatile long captureFailures;

    // Writer queue, guarded by queueLock.
    private final Object queueLock = new Object();
    private final ArrayDeque<Object> queue = new ArrayDeque<>();
    private long queueBytes;
    private Thread writerThread;
    private volatile boolean writerRunning = true;

    private static final class StartEvent {
        final int gen;
        final String name;
        final int width;
        final int height;
        final long videoEpochUs;
        final long audioDeadlineMs;
        final int audioRate;
        final int audioChannels;
        final byte[] audioCsd; // null = not known yet
        StartEvent(int gen, String name, int width, int height,
                   long videoEpochUs, long deadline,
                   int rate, int ch, byte[] csd) {
            this.gen = gen;
            this.name = name;
            this.width = width;
            this.height = height;
            this.videoEpochUs = videoEpochUs;
            this.audioDeadlineMs = deadline;
            this.audioRate = rate;
            this.audioChannels = ch;
            this.audioCsd = csd;
        }
    }

    private static final class AudioFormatEvent {
        final int gen;
        final int rate;
        final int channels;
        final byte[] csd;
        AudioFormatEvent(int gen, int rate, int ch, byte[] csd) {
            this.gen = gen;
            this.rate = rate;
            this.channels = ch;
            this.csd = csd;
        }
    }

    private static final class VideoFormatEvent {
        final int gen;
        final MediaFormat format;
        VideoFormatEvent(int gen, MediaFormat format) {
            this.gen = gen;
            this.format = format;
        }
    }

    private static final class Sample {
        final int gen;
        final boolean audio;
        final byte[] data;
        final long ptsUs;
        final int flags;
        Sample(int gen, boolean audio, byte[] data, long ptsUs,
               int flags) {
            this.gen = gen;
            this.audio = audio;
            this.data = data;
            this.ptsUs = ptsUs;
            this.flags = flags;
        }
    }

    private static final class FinishEvent {
        final int gen;
        final String reason; // null = normal stop
        FinishEvent(int gen, String reason) {
            this.gen = gen;
            this.reason = reason;
        }
    }

    private static final Object POISON = new Object();

    public Mp4Recorder(Context context, Listener listener,
                       FrameSource frameSource) {
        this.context = context.getApplicationContext();
        this.listener = listener;
        this.frameSource = frameSource;
        writerThread = new Thread(new Runnable() {
            @Override public void run() { writerLoop(); }
        }, "cx10-recorder-writer");
        writerThread.start();
    }

    public synchronized boolean isWanted() {
        return wanted;
    }

    /** True from the button press until stop/failure: the
     *  file clock runs immediately, there is no armed/waiting
     *  state any more. */
    public synchronized boolean isRecording() {
        return wanted;
    }

    public synchronized boolean isFinalizing() {
        return finalizing;
    }

    /** Kept for the status line: v18 never waits. */
    public synchronized boolean isWaiting() {
        return false;
    }

    public synchronized long waitingMs() {
        return 0;
    }

    public synchronized String state() {
        return state;
    }

    public synchronized String currentName() {
        return currentName;
    }

    public long durationMs() {
        synchronized (this) {
            if (wanted || finalizing) {
                return Math.max(0, SystemClock.elapsedRealtime()
                        - startElapsedMs);
            }
            return lastDurationMs;
        }
    }

    public int recordWidth() {
        return recordWidth;
    }

    public int recordHeight() {
        return recordHeight;
    }

    public long bytesWritten() {
        return bytesWritten;
    }

    public long framesEncoded() {
        return framesEncoded;
    }

    public long captureFailures() {
        return captureFailures;
    }

    private void setState(String message) {
        synchronized (this) {
            state = message;
        }
        if (listener != null) listener.onRecordState(message);
    }

    /**
     * UI thread: start recording the displayed picture + HUD
     * right now. knownAudio* describe the microphone format if
     * audio has already been received (rate/channels/csd0), so
     * the MP4 can carry the audio track from the first frame;
     * pass 0/0/null when unknown -- audio arriving within
     * AUDIO_WAIT_MS still joins the file, later audio is
     * dropped for this file and the state line says 無聲.
     */
    public void start(int knownAudioRate, int knownAudioChannels,
                      byte[] knownAudioCsd,
                      int nativeWidth, int nativeHeight) {
        final int gen;
        final String name;
        final long startMs;
        final long startNs;
        final int snapAudioRate;
        final int snapAudioChannels;
        final byte[] snapAudioCsd;
        final int width;
        final int height;
        synchronized (this) {
            if (wanted) return;
            if (finalizing) {
                setState("上一段錄影存檔中，稍後再按錄影");
                return;
            }
            wanted = true;
            generation++;
            gen = generation;
            startElapsedMs = SystemClock.elapsedRealtime();
            startNanoTime = System.nanoTime();
            startMs = startElapsedMs;
            startNs = startNanoTime;
            lastDurationMs = 0;
            bytesWritten = 0;
            framesEncoded = 0;
            captureFailures = 0;
            lastAudioPtsUs = -1;
            audioLayoutNoAudio = false;
            if (knownAudioRate > 0 && knownAudioChannels > 0
                    && knownAudioCsd != null) {
                sessionAudioRate = knownAudioRate;
                sessionAudioChannels = knownAudioChannels;
                sessionAudioCsd = knownAudioCsd.clone();
            } else {
                sessionAudioRate = 0;
                sessionAudioChannels = 0;
                sessionAudioCsd = null;
            }
            int[] size = ScreenRecordClock.recordSize(
                    nativeWidth, nativeHeight);
            recordWidth = size[0];
            recordHeight = size[1];
            width = size[0];
            height = size[1];
            currentName = makeName();
            name = currentName;
            snapAudioRate = sessionAudioRate;
            snapAudioChannels = sessionAudioChannels;
            snapAudioCsd = sessionAudioCsd != null
                    ? sessionAudioCsd.clone() : null;
        }
        enqueue(new StartEvent(gen, name, width, height,
                startNs / 1000,
                startMs + AUDIO_WAIT_MS,
                snapAudioRate, snapAudioChannels,
                snapAudioCsd), 0);
        captureThread = new Thread(new Runnable() {
            @Override public void run() {
                captureLoop(gen, startMs, startNs, width, height);
            }
        }, "cx10-recorder-capture");
        captureThread.start();
        setState("錄影中（畫面+HUD " + width + "x" + height
                + "@30）" + name
                + (snapAudioCsd != null
                        ? "（含聲音）" : "（等聲音/無聲）"));
    }

    /** UI thread: stop and finalize the file. */
    public void stop() {
        synchronized (this) {
            if (!wanted) return;
            wanted = false;
            finalizing = true;
            lastDurationMs = Math.max(0,
                    SystemClock.elapsedRealtime() - startElapsedMs);
        }
        setState("錄影存檔中…");
    }

    /** Activity teardown: finalize in the background. The
     *  joins run on a closer thread, never the UI thread:
     *  capture may be waiting on UI-thread PixelCopy work,
     *  so joining it from onDestroy can deadlock/stall the
     *  main thread (Dot v18 review). */
    public void close() {
        stop();
        final Thread cap;
        synchronized (this) { cap = captureThread; }
        Thread closer = new Thread(new Runnable() {
            @Override public void run() {
                if (cap != null
                        && cap != Thread.currentThread()) {
                    try { cap.join(4000); }
                    catch (InterruptedException ignored) { }
                }
                enqueue(POISON, 0);
                writerRunning = false;
                if (writerThread != null
                        && writerThread != Thread.currentThread()) {
                    try { writerThread.join(3000); }
                    catch (InterruptedException ignored) { }
                }
            }
        }, "cx10-recorder-closer");
        closer.start();
    }

    private boolean enqueue(Object item, long bytes) {
        synchronized (queueLock) {
            if (queueBytes + bytes > QUEUE_MAX_BYTES) return false;
            queue.add(item);
            queueBytes += bytes;
            queueLock.notify();
            return true;
        }
    }

    private boolean enqueuePair(Object first, Object second,
                                long secondBytes) {
        synchronized (queueLock) {
            if (queueBytes + secondBytes > QUEUE_MAX_BYTES) {
                return false;
            }
            if (first != null) queue.add(first);
            queue.add(second);
            queueBytes += secondBytes;
            queueLock.notify();
            return true;
        }
    }

    /** Writer: MP4 track layout is fixed; late audio after a
     *  video-only start is dropped instead of claiming sound. */
    private void noteMuxerStarted(boolean hasAudio) {
        synchronized (this) {
            if (!hasAudio) audioLayoutNoAudio = true;
        }
    }

    /** Stop recording because something failed; the capture
     *  thread still finalizes whatever was encoded so a
     *  partial file is saved when possible, and the reason
     *  stays visible instead of a silent missing file. */
    private void failRecording(int gen, String reason) {
        synchronized (this) {
            if (gen != generation) return;
            if (!wanted && !finalizing) return;
            wanted = false;
            finalizing = true;
            // The capture thread notices wanted=false, drains
            // the encoder and enqueues FinishEvent with this
            // reason attached.
            pendingFailReason = reason;
            lastDurationMs = Math.max(0,
                    SystemClock.elapsedRealtime() - startElapsedMs);
        }
        setState("錄影停止：" + reason);
    }

    private String pendingFailReason;

    /**
     * Decoder thread: offer one raw AAC frame. Stamped by
     * arrival elapsed time on the recording clock -- the same
     * clock the picture is captured on -- so sound stays with
     * the displayed picture without depending on stream PTS
     * epochs across reconnects.
     */
    public void offerAudio(byte[] aac, int sampleRate,
                           int channels, byte[] csd0) {
        Sample sample = null;
        AudioFormatEvent formatEvent = null;
        synchronized (this) {
            if (!wanted || audioLayoutNoAudio) return;
            if (sessionAudioCsd == null) {
                if (sampleRate <= 0 || channels <= 0
                        || csd0 == null) {
                    return;
                }
                sessionAudioRate = sampleRate;
                sessionAudioChannels = channels;
                sessionAudioCsd = csd0.clone();
                formatEvent = new AudioFormatEvent(generation,
                        sampleRate, channels, csd0.clone());
            } else if (sampleRate != sessionAudioRate
                    || channels != sessionAudioChannels
                    || !Arrays.equals(sessionAudioCsd, csd0)) {
                // Microphone format changed mid-file: the MP4
                // track layout is fixed, so drop the new-format
                // audio instead of segmenting the picture file.
                return;
            }
            long elapsedUs = (SystemClock.elapsedRealtime()
                    - startElapsedMs) * 1000;
            long pts = ScreenRecordClock.audioPtsUs(elapsedUs,
                    lastAudioPtsUs, sessionAudioRate);
            lastAudioPtsUs = pts;
            sample = new Sample(generation, true, aac.clone(),
                    pts, 0);
        }
        if (!enqueuePair(formatEvent, sample,
                sample.data.length)) {
            failRecording(sample.gen, "儲存跟不上（佇列滿），直播優先");
            return;
        }
        if (formatEvent != null) {
            setState("錄影中（畫面+HUD " + recordWidth + "x"
                    + recordHeight + "@30，含聲音）"
                    + currentName());
        }
    }

    private String makeName() {
        String stamp = new SimpleDateFormat("yyyyMMdd_HHmmss",
                Locale.US).format(new Date());
        return "CX10_" + stamp + ".mp4";
    }

    // ---- Capture thread: pace, composite, encode -------------------------

    /** Encoder + GL surface bundle for one size attempt. */
    private static final class EncoderSetup {
        MediaCodec encoder;
        Surface inputSurface;
        GlSurface gl;
        int width;
        int height;
        void releaseAll() {
            if (gl != null) { gl.release(); gl = null; }
            if (inputSurface != null) {
                inputSurface.release();
                inputSurface = null;
            }
            if (encoder != null) {
                try { encoder.stop(); } catch (Exception ignored) { }
                try { encoder.release(); } catch (Exception ignored) { }
                encoder = null;
            }
        }
    }

    private EncoderSetup setupEncoder(int width, int height)
            throws Exception {
        EncoderSetup setup = new EncoderSetup();
        setup.width = width;
        setup.height = height;
        try {
            MediaFormat format = MediaFormat.createVideoFormat(
                    MediaFormat.MIMETYPE_VIDEO_AVC, width, height);
            format.setInteger(MediaFormat.KEY_COLOR_FORMAT,
                    MediaCodecInfo.CodecCapabilities.COLOR_FormatSurface);
            format.setInteger(MediaFormat.KEY_BIT_RATE,
                    ScreenRecordClock.recordBitRate(width, height));
            format.setInteger(MediaFormat.KEY_FRAME_RATE,
                    ScreenRecordClock.FPS);
            format.setInteger(MediaFormat.KEY_I_FRAME_INTERVAL, 2);
            setup.encoder = MediaCodec.createEncoderByType(
                    MediaFormat.MIMETYPE_VIDEO_AVC);
            setup.encoder.configure(format, null, null,
                    MediaCodec.CONFIGURE_FLAG_ENCODE);
            setup.inputSurface = setup.encoder.createInputSurface();
            setup.gl = new GlSurface(setup.inputSurface);
            setup.encoder.start();
            return setup;
        } catch (Exception e) {
            setup.releaseAll();
            throw e;
        }
    }

    private void captureLoop(int gen, long startMs, long startNs,
                             int width, int height) {
        Process.setThreadPriority(Process.THREAD_PRIORITY_DISPLAY);
        EncoderSetup setup = null;
        String failReason = null;
        try {
            try {
                setup = setupEncoder(width, height);
            } catch (Exception nativeFail) {
                if (width == FALLBACK_ENC_WIDTH
                        && height == FALLBACK_ENC_HEIGHT) {
                    throw nativeFail;
                }
                // Encoder refused the native size: keep the
                // recording at 720p and say so, rather than
                // losing the file entirely.
                setup = setupEncoder(FALLBACK_ENC_WIDTH,
                        FALLBACK_ENC_HEIGHT);
                recordWidth = FALLBACK_ENC_WIDTH;
                recordHeight = FALLBACK_ENC_HEIGHT;
                setState("錄影中（畫面+HUD "
                        + FALLBACK_ENC_WIDTH + "x"
                        + FALLBACK_ENC_HEIGHT
                        + "@30，原生 " + width + "x" + height
                        + " 編碼失敗降級）" + currentName());
                width = FALLBACK_ENC_WIDTH;
                height = FALLBACK_ENC_HEIGHT;
            }
            long lastFrameIndex = -1;
            boolean firstFrame = true;
            while (firstFrame || isWanted()) {
                long elapsedMs = SystemClock.elapsedRealtime()
                        - startMs;
                long frameIndex =
                        ScreenRecordClock.frameIndexForElapsedMs(
                                elapsedMs);
                if (!firstFrame && frameIndex <= lastFrameIndex) {
                    // Pace to 30 fps; drain while waiting so
                    // encoder output never backs up.
                    drainEncoder(gen, setup.encoder, false);
                    sleepQuietly(4);
                    continue;
                }
                Bitmap bitmap = frameSource.capture(width, height);
                if (bitmap == null) {
                    captureFailures++;
                    drainEncoder(gen, setup.encoder, false);
                    if (!isWanted()) break;
                    sleepQuietly(4);
                    continue;
                }
                boolean sizeMismatch =
                        bitmap.getWidth() != width
                        || bitmap.getHeight() != height;
                try {
                    if (sizeMismatch) {
                        captureFailures++;
                    } else {
                        long ptsUs = ScreenRecordClock
                                .framePtsUs(frameIndex);
                        setup.gl.drawBitmap(bitmap,
                                startNs + ptsUs * 1000,
                                width, height);
                        framesEncoded++;
                        lastFrameIndex = frameIndex;
                        firstFrame = false;
                    }
                } finally {
                    frameSource.release(bitmap);
                }
                drainEncoder(gen, setup.encoder, false);
                if (sizeMismatch) {
                    if (!isWanted()) break;
                    sleepQuietly(4);
                }
            }
            // End of stream: flush the encoder so the last
            // frames land in the file.
            try {
                setup.encoder.signalEndOfInputStream();
            } catch (Exception ignored) { }
            drainEncoder(gen, setup.encoder, true);
        } catch (Exception e) {
            failReason = "編碼失敗：" + e.getClass().getSimpleName()
                    + (e.getMessage() != null
                            ? " " + e.getMessage() : "");
        } finally {
            if (setup != null) setup.releaseAll();
            String reason = failReason;
            synchronized (this) {
                if (reason == null && gen == generation) {
                    reason = pendingFailReason;
                }
                if (gen == generation) pendingFailReason = null;
                if (gen == generation && wanted) {
                    // Encoder died while still wanted (setup
                    // failure): move to finalizing so the UI
                    // does not sit in REC forever.
                    wanted = false;
                    finalizing = true;
                    lastDurationMs = Math.max(0,
                            SystemClock.elapsedRealtime()
                                    - startElapsedMs);
                }
            }
            enqueue(new FinishEvent(gen, reason), 0);
        }
    }

    private void sleepQuietly(long ms) {
        try { Thread.sleep(ms); }
        catch (InterruptedException ignored) { }
    }

    /** Drain encoder output into the writer queue. With
     *  endOfStream, wait (bounded) for the EOS sample. */
    private void drainEncoder(int gen, MediaCodec encoder,
                              boolean endOfStream) {
        MediaCodec.BufferInfo info = new MediaCodec.BufferInfo();
        long deadline = SystemClock.elapsedRealtime() + 3000;
        while (true) {
            int idx;
            try {
                idx = encoder.dequeueOutputBuffer(info,
                        endOfStream ? 10000 : 0);
            } catch (Exception e) {
                return;
            }
            if (idx == MediaCodec.INFO_OUTPUT_FORMAT_CHANGED) {
                enqueue(new VideoFormatEvent(gen,
                        encoder.getOutputFormat()), 0);
                continue;
            }
            if (idx < 0) {
                if (endOfStream
                        && SystemClock.elapsedRealtime() < deadline) {
                    continue;
                }
                return;
            }
            try {
                if ((info.flags
                        & MediaCodec.BUFFER_FLAG_CODEC_CONFIG) == 0
                        && info.size > 0) {
                    ByteBuffer buf = encoder.getOutputBuffer(idx);
                    if (buf != null) {
                        buf.position(info.offset);
                        buf.limit(info.offset + info.size);
                        byte[] data = new byte[info.size];
                        buf.get(data);
                        Sample sample = new Sample(gen, false, data,
                                info.presentationTimeUs, info.flags);
                        if (!enqueue(sample, data.length)) {
                            failRecording(gen,
                                    "儲存跟不上（佇列滿），直播優先");
                        }
                    }
                }
            } finally {
                try {
                    encoder.releaseOutputBuffer(idx, false);
                } catch (Exception ignored) { }
            }
            if ((info.flags
                    & MediaCodec.BUFFER_FLAG_END_OF_STREAM) != 0) {
                return;
            }
        }
    }

    // ---- Writer thread: owns MediaMuxer + output -------------------------

    private void writerLoop() {
        WriterSession session = null;
        while (true) {
            Object item = null;
            synchronized (queueLock) {
                long waitUntil = SystemClock.elapsedRealtime() + 100;
                while (queue.isEmpty()) {
                    if (!writerRunning) return;
                    long remain = waitUntil
                            - SystemClock.elapsedRealtime();
                    if (remain <= 0) break;
                    try { queueLock.wait(remain); }
                    catch (InterruptedException ignored) { }
                }
                if (!queue.isEmpty()) {
                    item = queue.poll();
                    if (item instanceof Sample) {
                        queueBytes -= ((Sample) item).data.length;
                    }
                }
            }
            try {
                if (item == POISON) {
                    if (session != null) {
                        session.finish(null);
                        session = null;
                    }
                    return;
                } else if (item instanceof StartEvent) {
                    if (session != null) {
                        // Safety: never leak a previous file.
                        session.finish(null);
                    }
                    session = new WriterSession((StartEvent) item);
                } else if (session == null) {
                    // Stale event from a finished session.
                    continue;
                } else if (item instanceof VideoFormatEvent) {
                    VideoFormatEvent e = (VideoFormatEvent) item;
                    if (e.gen == session.gen) {
                        session.videoFormat = e.format;
                    }
                } else if (item instanceof AudioFormatEvent) {
                    AudioFormatEvent e = (AudioFormatEvent) item;
                    if (e.gen == session.gen
                            && !session.muxerStarted) {
                        session.audioRate = e.rate;
                        session.audioChannels = e.channels;
                        session.audioCsd = e.csd;
                    }
                } else if (item instanceof Sample) {
                    Sample s = (Sample) item;
                    if (s.gen == session.gen && !session.failed) {
                        session.offer(s);
                    }
                } else if (item instanceof FinishEvent) {
                    FinishEvent e = (FinishEvent) item;
                    if (e.gen == session.gen) {
                        session.finish(e.reason);
                        session = null;
                        noteFinished();
                    }
                }
                if (session != null && !session.failed) {
                    session.maybeStartMuxer(false);
                }
            } catch (Exception e) {
                String reason = "錄影失敗："
                        + e.getClass().getSimpleName()
                        + (e.getMessage() != null
                                ? " " + e.getMessage() : "");
                if (session != null) {
                    session.abort();
                    if (!session.finishSeen) {
                        // Keep the session shell so the coming
                        // FinishEvent still resets the UI state;
                        // samples are dropped meanwhile.
                        session.failed = true;
                        failRecording(session.gen, reason);
                    } else {
                        session = null;
                        noteFinished();
                    }
                }
                setState(reason);
            }
        }
    }

    private void noteFinished() {
        synchronized (this) {
            finalizing = false;
        }
        if (listener != null) listener.onRecordState(state());
    }

    /** Writer-thread-only state for one recording file. */
    private final class WriterSession {
        final int gen;
        final String name;
        final int width;
        final int height;
        final long videoEpochUs;
        final long audioDeadlineMs;
        MediaFormat videoFormat;
        int audioRate;
        int audioChannels;
        byte[] audioCsd;
        MediaMuxer muxer;
        ParcelFileDescriptor pfd;
        Uri pendingUri;
        File outFile;
        int videoTrack = -1;
        int audioTrack = -1;
        boolean muxerStarted;
        boolean failed;
        boolean finishSeen;
        long videoSamples;
        long audioSamples;
        long lastVideoPtsUs = -1;
        long lastAudioPtsUs = -1;
        final List<Sample> buffered = new ArrayList<>();
        long bufferedBytes;

        WriterSession(StartEvent e) {
            gen = e.gen;
            name = e.name;
            width = e.width;
            height = e.height;
            videoEpochUs = e.videoEpochUs;
            audioDeadlineMs = e.audioDeadlineMs;
            audioRate = e.audioRate;
            audioChannels = e.audioChannels;
            audioCsd = e.audioCsd;
        }

        void offer(Sample s) throws IOException {
            if (muxerStarted) {
                write(s);
                return;
            }
            buffered.add(s);
            bufferedBytes += s.data.length;
            if (bufferedBytes > QUEUE_MAX_BYTES) {
                throw new IOException("儲存跟不上（緩衝滿），直播優先");
            }
        }

        void maybeStartMuxer(boolean finishing) throws IOException {
            if (muxerStarted || failed) return;
            boolean ready = ScreenRecordClock.muxerReady(
                    videoFormat != null, audioCsd != null,
                    SystemClock.elapsedRealtime(),
                    audioDeadlineMs, finishing);
            if (!ready) return;
            startMuxer();
            List<Sample> flush = new ArrayList<>(buffered);
            buffered.clear();
            bufferedBytes = 0;
            for (Sample s : flush) write(s);
            if (audioCsd == null && isWanted()) {
                setState("錄影中（畫面+HUD " + recordWidth + "x"
                        + recordHeight + "@30，無聲）" + name);
            }
        }

        private void startMuxer() throws IOException {
            if (Build.VERSION.SDK_INT >= 29) {
                ContentValues values = new ContentValues();
                values.put(MediaStore.Video.Media.DISPLAY_NAME, name);
                values.put(MediaStore.Video.Media.MIME_TYPE,
                        "video/mp4");
                values.put(MediaStore.Video.Media.RELATIVE_PATH,
                        Environment.DIRECTORY_MOVIES + "/CX10");
                values.put(MediaStore.Video.Media.IS_PENDING, 1);
                pendingUri = context.getContentResolver().insert(
                        MediaStore.Video.Media.EXTERNAL_CONTENT_URI,
                        values);
                if (pendingUri == null) {
                    throw new IOException("MediaStore 建立檔案失敗");
                }
                pfd = context.getContentResolver()
                        .openFileDescriptor(pendingUri, "w");
                if (pfd == null) {
                    throw new IOException("開啟錄影檔失敗");
                }
                muxer = new MediaMuxer(pfd.getFileDescriptor(),
                        MediaMuxer.OutputFormat.MUXER_OUTPUT_MPEG_4);
            } else {
                File dir = new File(context.getExternalFilesDir(
                        Environment.DIRECTORY_MOVIES), "CX10");
                if (!dir.exists()) dir.mkdirs();
                outFile = new File(dir, name);
                muxer = new MediaMuxer(outFile.getAbsolutePath(),
                        MediaMuxer.OutputFormat.MUXER_OUTPUT_MPEG_4);
            }
            videoTrack = muxer.addTrack(videoFormat);
            audioTrack = -1;
            if (audioCsd != null) {
                MediaFormat af = MediaFormat.createAudioFormat(
                        MediaFormat.MIMETYPE_AUDIO_AAC,
                        audioRate, audioChannels);
                af.setByteBuffer("csd-0",
                        ByteBuffer.wrap(audioCsd));
                af.setInteger(MediaFormat.KEY_AAC_PROFILE, 2);
                audioTrack = muxer.addTrack(af);
            }
            muxer.start();
            muxerStarted = true;
            noteMuxerStarted(audioTrack >= 0);
        }

        private void write(Sample s) {
            int track = s.audio ? audioTrack : videoTrack;
            if (track < 0) return; // audio arrived after layout
            long pts = s.ptsUs;
            if (s.audio) {
                if (pts <= lastAudioPtsUs) pts = lastAudioPtsUs + 1;
                lastAudioPtsUs = pts;
                audioSamples++;
            } else {
                // Encoder PTS are on the nanoTime epoch (GL
                // presentation time); rebase by the recording
                // epoch (button press), the same zero audio
                // uses -- not by the first frame, which would
                // trim encoder-setup time off video only and
                // shift sound ahead of picture.
                pts = ScreenRecordClock.videoPtsUs(pts,
                        videoEpochUs, lastVideoPtsUs,
                        videoSamples > 0);
                lastVideoPtsUs = pts;
                videoSamples++;
            }
            MediaCodec.BufferInfo info = new MediaCodec.BufferInfo();
            info.offset = 0;
            info.size = s.data.length;
            info.presentationTimeUs = pts;
            info.flags = s.flags
                    & ~MediaCodec.BUFFER_FLAG_END_OF_STREAM;
            muxer.writeSampleData(track,
                    ByteBuffer.wrap(s.data), info);
            bytesWritten += s.data.length;
        }

        void finish(String reason) {
            finishSeen = true;
            boolean ok = false;
            try {
                if (!failed) {
                    maybeStartMuxer(true);
                }
                if (muxerStarted && videoSamples > 0) {
                    muxer.stop();
                    ok = true;
                }
            } catch (Exception ignored) {
                ok = false;
            }
            ok = cleanup(ok);
            if (ok) {
                setState(reason != null
                        ? reason + "（已存部分 Movies/CX10/"
                                + name + "）"
                        : "錄影已存 Movies/CX10/" + name
                                + "（畫面+HUD "
                                + recordWidth + "x" + recordHeight
                                + "@30"
                                + (audioSamples > 0
                                        ? "，含聲音" : "，無聲")
                                + "）");
            } else if (reason != null) {
                setState(reason + "（未存檔）");
            } else if (videoSamples == 0) {
                setState("錄影未存檔（無畫面樣本）");
            } else {
                setState("錄影存檔失敗（檔案已移除）");
            }
        }

        void abort() {
            cleanup(false);
            buffered.clear();
            bufferedBytes = 0;
        }

        private boolean cleanup(boolean ok) {
            if (muxer != null) {
                try { muxer.release(); } catch (Exception ignored) { }
                muxer = null;
            }
            muxerStarted = false;
            if (pfd != null) {
                try { pfd.close(); } catch (Exception ignored) { }
                pfd = null;
            }
            if (pendingUri != null) {
                boolean published = false;
                if (ok) {
                    ContentValues values = new ContentValues();
                    values.put(MediaStore.Video.Media.IS_PENDING, 0);
                    try {
                        published = context.getContentResolver()
                                .update(pendingUri, values,
                                        null, null) == 1;
                    } catch (Exception ignored) { }
                }
                if (!published) {
                    // A file stuck pending is invisible in the
                    // gallery; delete it rather than reporting
                    // a save the user cannot find. finish()
                    // already chose its message from ok, so
                    // correct it here when publish failed.
                    try {
                        context.getContentResolver().delete(
                                pendingUri, null, null);
                    } catch (Exception ignored) { }
                    if (ok) ok = false; // publish failed
                }
                pendingUri = null;
            }
            if (outFile != null) {
                if (ok) {
                    MediaScannerConnection.scanFile(context,
                            new String[]{outFile.getAbsolutePath()},
                            new String[]{"video/mp4"}, null);
                } else {
                    outFile.delete();
                }
                outFile = null;
            }
            return ok;
        }
    }

    // ---- OpenGL rendering into the encoder input surface -----------------
    //
    // The encoder surface must be rendered with a
    // hardware-accelerated API (MediaCodec docs: lockCanvas
    // may fail or produce unexpected results), so the
    // composited bitmap is uploaded as a texture and drawn as
    // a fullscreen quad with an explicit presentation time.

    private static final class GlSurface {
        private EGLDisplay display = EGL14.EGL_NO_DISPLAY;
        private EGLContext context = EGL14.EGL_NO_CONTEXT;
        private EGLSurface surface = EGL14.EGL_NO_SURFACE;
        private int program;
        private int texture;
        private int positionLoc;
        private int texCoordLoc;
        private boolean textureAllocated;
        private final FloatBuffer vertices;
        private final FloatBuffer texCoords;

        GlSurface(Surface inputSurface) throws IOException {
            float[] verts = {
                    -1f, -1f, 1f, -1f, -1f, 1f, 1f, 1f};
            // Bitmap row 0 is the top; GL v=0 samples it, so
            // the bottom vertices take v=1.
            float[] tex = {
                    0f, 1f, 1f, 1f, 0f, 0f, 1f, 0f};
            vertices = ByteBuffer.allocateDirect(verts.length * 4)
                    .order(ByteOrder.nativeOrder())
                    .asFloatBuffer();
            vertices.put(verts).position(0);
            texCoords = ByteBuffer.allocateDirect(tex.length * 4)
                    .order(ByteOrder.nativeOrder())
                    .asFloatBuffer();
            texCoords.put(tex).position(0);
            try {
                display = EGL14.eglGetDisplay(
                        EGL14.EGL_DEFAULT_DISPLAY);
                if (display == EGL14.EGL_NO_DISPLAY) {
                    throw new IOException("EGL 無顯示裝置");
                }
                int[] version = new int[2];
                if (!EGL14.eglInitialize(display, version, 0,
                        version, 1)) {
                    throw new IOException("EGL 初始化失敗");
                }
                int[] configAttribs = {
                        EGL14.EGL_RED_SIZE, 8,
                        EGL14.EGL_GREEN_SIZE, 8,
                        EGL14.EGL_BLUE_SIZE, 8,
                        EGL14.EGL_ALPHA_SIZE, 8,
                        EGL14.EGL_RENDERABLE_TYPE,
                        EGL14.EGL_OPENGL_ES2_BIT,
                        EGL14.EGL_SURFACE_TYPE,
                        EGL14.EGL_WINDOW_BIT,
                        // EGL_RECORDABLE_ANDROID: required for
                        // configs feeding a MediaCodec encoder
                        // surface on some devices.
                        0x3142, 1,
                        EGL14.EGL_NONE};
                EGLConfig[] configs = new EGLConfig[1];
                int[] numConfigs = new int[1];
                if (!EGL14.eglChooseConfig(display, configAttribs,
                        0, configs, 0, 1, numConfigs, 0)
                        || numConfigs[0] == 0) {
                    throw new IOException("EGL 無可用 config");
                }
                int[] contextAttribs = {
                        EGL14.EGL_CONTEXT_CLIENT_VERSION, 2,
                        EGL14.EGL_NONE};
                context = EGL14.eglCreateContext(display,
                        configs[0], EGL14.EGL_NO_CONTEXT,
                        contextAttribs, 0);
                if (context == EGL14.EGL_NO_CONTEXT) {
                    throw new IOException("EGL context 建立失敗");
                }
                int[] surfaceAttribs = {EGL14.EGL_NONE};
                surface = EGL14.eglCreateWindowSurface(display,
                        configs[0], inputSurface, surfaceAttribs, 0);
                if (surface == EGL14.EGL_NO_SURFACE) {
                    throw new IOException("EGL surface 建立失敗");
                }
                if (!EGL14.eglMakeCurrent(display, surface,
                        surface, context)) {
                    throw new IOException("EGL makeCurrent 失敗");
                }
                program = buildProgram();
                positionLoc = GLES20.glGetAttribLocation(program,
                        "aPosition");
                texCoordLoc = GLES20.glGetAttribLocation(program,
                        "aTexCoord");
                int[] textures = new int[1];
                GLES20.glGenTextures(1, textures, 0);
                texture = textures[0];
                GLES20.glBindTexture(GLES20.GL_TEXTURE_2D, texture);
                GLES20.glTexParameteri(GLES20.GL_TEXTURE_2D,
                        GLES20.GL_TEXTURE_MIN_FILTER,
                        GLES20.GL_LINEAR);
                GLES20.glTexParameteri(GLES20.GL_TEXTURE_2D,
                        GLES20.GL_TEXTURE_MAG_FILTER,
                        GLES20.GL_LINEAR);
                GLES20.glTexParameteri(GLES20.GL_TEXTURE_2D,
                        GLES20.GL_TEXTURE_WRAP_S,
                        GLES20.GL_CLAMP_TO_EDGE);
                GLES20.glTexParameteri(GLES20.GL_TEXTURE_2D,
                        GLES20.GL_TEXTURE_WRAP_T,
                        GLES20.GL_CLAMP_TO_EDGE);
                checkGl("setup");
            } catch (IOException e) {
                release();
                throw e;
            }
        }

        void drawBitmap(Bitmap bitmap, long presentationNs,
                        int width, int height)
                throws IOException {
            GLES20.glViewport(0, 0, width, height);
            GLES20.glClearColor(0f, 0f, 0f, 1f);
            GLES20.glClear(GLES20.GL_COLOR_BUFFER_BIT);
            GLES20.glUseProgram(program);
            GLES20.glActiveTexture(GLES20.GL_TEXTURE0);
            GLES20.glBindTexture(GLES20.GL_TEXTURE_2D, texture);
            if (!textureAllocated) {
                GLUtils.texImage2D(GLES20.GL_TEXTURE_2D, 0,
                        bitmap, 0);
                textureAllocated = true;
            } else {
                GLUtils.texSubImage2D(GLES20.GL_TEXTURE_2D, 0,
                        0, 0, bitmap);
            }
            GLES20.glEnableVertexAttribArray(positionLoc);
            GLES20.glVertexAttribPointer(positionLoc, 2,
                    GLES20.GL_FLOAT, false, 0, vertices);
            GLES20.glEnableVertexAttribArray(texCoordLoc);
            GLES20.glVertexAttribPointer(texCoordLoc, 2,
                    GLES20.GL_FLOAT, false, 0, texCoords);
            GLES20.glDrawArrays(GLES20.GL_TRIANGLE_STRIP, 0, 4);
            GLES20.glDisableVertexAttribArray(positionLoc);
            GLES20.glDisableVertexAttribArray(texCoordLoc);
            checkGl("draw");
            EGLExt.eglPresentationTimeANDROID(display, surface,
                    presentationNs);
            if (!EGL14.eglSwapBuffers(display, surface)) {
                throw new IOException("EGL swap 失敗 0x"
                        + Integer.toHexString(
                                EGL14.eglGetError()));
            }
        }

        void release() {
            if (display != EGL14.EGL_NO_DISPLAY) {
                EGL14.eglMakeCurrent(display,
                        EGL14.EGL_NO_SURFACE,
                        EGL14.EGL_NO_SURFACE,
                        EGL14.EGL_NO_CONTEXT);
                if (texture != 0) {
                    GLES20.glDeleteTextures(1,
                            new int[]{texture}, 0);
                    texture = 0;
                }
                if (program != 0) {
                    GLES20.glDeleteProgram(program);
                    program = 0;
                }
                if (surface != EGL14.EGL_NO_SURFACE) {
                    EGL14.eglDestroySurface(display, surface);
                    surface = EGL14.EGL_NO_SURFACE;
                }
                if (context != EGL14.EGL_NO_CONTEXT) {
                    EGL14.eglDestroyContext(display, context);
                    context = EGL14.EGL_NO_CONTEXT;
                }
                EGL14.eglTerminate(display);
                display = EGL14.EGL_NO_DISPLAY;
            }
        }

        private int buildProgram() throws IOException {
            String vertex =
                    "attribute vec4 aPosition;\n"
                    + "attribute vec2 aTexCoord;\n"
                    + "varying vec2 vTexCoord;\n"
                    + "void main() {\n"
                    + "  gl_Position = aPosition;\n"
                    + "  vTexCoord = aTexCoord;\n"
                    + "}\n";
            String fragment =
                    "precision mediump float;\n"
                    + "varying vec2 vTexCoord;\n"
                    + "uniform sampler2D uTexture;\n"
                    + "void main() {\n"
                    + "  gl_FragColor = texture2D(uTexture,"
                    + " vTexCoord);\n"
                    + "}\n";
            int vs = compileShader(GLES20.GL_VERTEX_SHADER, vertex);
            int fs = compileShader(GLES20.GL_FRAGMENT_SHADER,
                    fragment);
            int prog = GLES20.glCreateProgram();
            GLES20.glAttachShader(prog, vs);
            GLES20.glAttachShader(prog, fs);
            GLES20.glLinkProgram(prog);
            int[] status = new int[1];
            GLES20.glGetProgramiv(prog, GLES20.GL_LINK_STATUS,
                    status, 0);
            GLES20.glDeleteShader(vs);
            GLES20.glDeleteShader(fs);
            if (status[0] == 0) {
                String log = GLES20.glGetProgramInfoLog(prog);
                GLES20.glDeleteProgram(prog);
                throw new IOException("GL program 連結失敗 " + log);
            }
            return prog;
        }

        private int compileShader(int type, String source)
                throws IOException {
            int shader = GLES20.glCreateShader(type);
            GLES20.glShaderSource(shader, source);
            GLES20.glCompileShader(shader);
            int[] status = new int[1];
            GLES20.glGetShaderiv(shader,
                    GLES20.GL_COMPILE_STATUS, status, 0);
            if (status[0] == 0) {
                String log = GLES20.glGetShaderInfoLog(shader);
                GLES20.glDeleteShader(shader);
                throw new IOException("GL shader 編譯失敗 " + log);
            }
            return shader;
        }

        private void checkGl(String where) throws IOException {
            int err = GLES20.glGetError();
            if (err != GLES20.GL_NO_ERROR) {
                throw new IOException("GL 錯誤 " + where + " 0x"
                        + Integer.toHexString(err));
            }
        }
    }
}
