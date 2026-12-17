package com.cx10.usbstream;

import android.content.ContentValues;
import android.content.Context;
import android.media.MediaCodec;
import android.media.MediaFormat;
import android.media.MediaMuxer;
import android.media.MediaScannerConnection;
import android.net.Uri;
import android.os.Build;
import android.os.Environment;
import android.os.ParcelFileDescriptor;
import android.provider.MediaStore;

import java.io.File;
import java.nio.ByteBuffer;
import java.text.SimpleDateFormat;
import java.util.ArrayDeque;
import java.util.Date;
import java.util.Locale;

/**
 * v15 tablet recorder: muxes the received H.265 access units
 * and AAC frames into an MP4 in Movies/CX10 without
 * re-encoding, so recording costs file I/O only and does not
 * compete with the low-latency decoder for CPU/GPU. HUD is not
 * burned in (same rule as the goggles: FPV picture only; HUD
 * state stays a live overlay). Trick/HUD post-composition is
 * the PC tool's job from the goggles recording.
 *
 * Threading: samples are offered from the decoder thread and
 * must never block it (v11/v12 lesson: a stalled decoder
 * thread grows the receive queue to overflow). Offers only
 * enqueue; a writer thread owns MediaMuxer/MediaStore. If the
 * writer falls more than QUEUE_MAX_BYTES behind (slow storage),
 * recording stops with a visible error instead of stalling
 * the live picture: live view wins over the recording.
 *
 * Segment rules (RecordTimeline): start at a keyframe, rebase
 * PTS, monotonic per track. A stream restart (reconnect /
 * replug, PTS epoch resets) or a format change finalizes the
 * current file and starts a new segment file at the next
 * keyframe while recording stays armed.
 */
public final class Mp4Recorder {

    public interface Listener {
        /** Human-readable state change for the status line. */
        void onRecordState(String message);
    }

    private static final long QUEUE_MAX_BYTES = 16L * 1024 * 1024;
    private static final long AUDIO_WAIT_MS = 2000;

    private final Context context;
    private final Listener listener;
    private final RecordTimeline timeline = new RecordTimeline();

    // Guarded by this.
    private boolean wanted;
    private boolean segmentActive;
    // v16: when the current wait-for-keyframe began (arm or
    // segment rollover) and when we last forced a reconnect
    // to obtain one. Intra-refresh streams rarely emit a
    // mid-stream keyframe, so waiting alone never starts.
    private long waitStartMs;
    private long lastForceReconnectMs;
    private byte[] videoCsd;
    private int videoWidth;
    private int videoHeight;
    private byte[] audioCsd;
    private int audioRate;
    private int audioChannels;
    private int segmentCount;
    private String currentName = "-";
    private String state = "未錄影";

    private volatile long bytesWritten;
    private volatile long samplesWritten;

    // Writer queue, guarded by queueLock.
    private final Object queueLock = new Object();
    private final ArrayDeque<Object> queue = new ArrayDeque<>();
    private long queueBytes;
    private Thread writerThread;
    private volatile boolean writerRunning = true;

    private static final class Sample {
        final boolean audio;
        final byte[] data;
        final long ptsUs;
        final boolean keyframe;
        Sample(boolean audio, byte[] data, long ptsUs, boolean key) {
            this.audio = audio;
            this.data = data;
            this.ptsUs = ptsUs;
            this.keyframe = key;
        }
    }

    private static final class StartSegment {
        final String name;
        final byte[] videoCsd;
        final int width;
        final int height;
        final byte[] audioCsd; // null = video only
        final int audioRate;
        final int audioChannels;
        StartSegment(String name, byte[] vCsd, int w, int h,
                     byte[] aCsd, int rate, int ch) {
            this.name = name;
            this.videoCsd = vCsd;
            this.width = w;
            this.height = h;
            this.audioCsd = aCsd;
            this.audioRate = rate;
            this.audioChannels = ch;
        }
    }

    private static final Object STOP_SEGMENT = new Object();
    private static final Object POISON = new Object();

    public Mp4Recorder(Context context, Listener listener) {
        this.context = context.getApplicationContext();
        this.listener = listener;
        writerThread = new Thread(new Runnable() {
            @Override public void run() { writerLoop(); }
        }, "cx10-recorder");
        writerThread.start();
    }

    public synchronized boolean isWanted() {
        return wanted;
    }

    public synchronized boolean isRecording() {
        return segmentActive;
    }

    public synchronized String state() {
        return state;
    }

    public synchronized String currentName() {
        return currentName;
    }

    /** Armed but no segment yet (waiting for a keyframe). */
    public synchronized boolean isWaiting() {
        return wanted && !segmentActive;
    }

    public synchronized long waitingMs() {
        return isWaiting() && waitStartMs > 0
                ? Math.max(0, System.currentTimeMillis() - waitStartMs)
                : 0;
    }

    /** UI tick: true when a reconnect should be forced to get
     *  a fresh keyframe (see RecordTimeline). */
    public synchronized boolean shouldForceReconnect() {
        long now = System.currentTimeMillis();
        return RecordTimeline.shouldForceReconnect(wanted,
                segmentActive, waitingMs(),
                lastForceReconnectMs == 0
                        ? Long.MAX_VALUE : now - lastForceReconnectMs);
    }

    public void noteForcedReconnect() {
        synchronized (this) {
            lastForceReconnectMs = System.currentTimeMillis();
        }
        setState("錄影待命：重連取 keyframe…");
    }

    public long durationMs() {
        return Math.max(0, timeline.durationUs() / 1000);
    }

    public long bytesWritten() {
        return bytesWritten;
    }

    private void setState(String message) {
        synchronized (this) {
            state = message;
        }
        if (listener != null) listener.onRecordState(message);
    }

    /** UI thread: arm recording; starts at the next keyframe. */
    public void start() {
        synchronized (this) {
            if (wanted) return;
            wanted = true;
            waitStartMs = System.currentTimeMillis();
            segmentCount = 0;
        }
        setState("錄影待命（等 keyframe）");
    }

    /** UI thread: stop and finalize the current file. */
    public void stop() {
        boolean wasActive;
        synchronized (this) {
            if (!wanted) return;
            wanted = false;
            wasActive = segmentActive;
            segmentActive = false;
            timeline.reset();
            waitStartMs = 0;
        }
        if (wasActive) {
            enqueue(STOP_SEGMENT, 0);
            setState("錄影存檔中…");
        } else {
            // v15 said just "未錄影" here, hiding that the
            // recording never started and nothing was saved.
            setState("錄影取消（未等到 keyframe，未存檔）");
        }
    }

    /** Activity teardown: finalize, then end the writer. */
    public void close() {
        stop();
        enqueue(POISON, 0);
        writerRunning = false;
        if (writerThread != null
                && writerThread != Thread.currentThread()) {
            try { writerThread.join(3000); }
            catch (InterruptedException ignored) { }
        }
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

    private void failRecording(String reason) {
        synchronized (this) {
            wanted = false;
            if (segmentActive) {
                segmentActive = false;
                enqueue(STOP_SEGMENT, 0);
            }
            timeline.reset();
        }
        setState("錄影停止：" + reason);
    }

    /**
     * Decoder thread: offer one video access unit. Format
     * arguments may be null/0 until known; they are remembered
     * so arming later can start without waiting for a change.
     */
    public void offerVideo(byte[] au, boolean keyframe, long rawPtsUs,
                           byte[] csd, int width, int height) {
        StartSegment start = null;
        Sample sample = null;
        boolean finalizeFirst = false;
        synchronized (this) {
            boolean formatChanged = false;
            if (csd != null && width > 0 && height > 0) {
                if (videoCsd == null
                        || !java.util.Arrays.equals(videoCsd, csd)
                        || videoWidth != width || videoHeight != height) {
                    formatChanged = segmentActive;
                    videoCsd = csd.clone();
                    videoWidth = width;
                    videoHeight = height;
                }
            }
            if (!wanted) return;
            if (segmentActive && (formatChanged
                    || timeline.isRestart(rawPtsUs))) {
                // Reconnect / mode change: close this file and
                // roll into a new segment at the next keyframe.
                segmentActive = false;
                timeline.reset();
                waitStartMs = System.currentTimeMillis();
                finalizeFirst = true;
            }
            if (!segmentActive) {
                if (!keyframe || videoCsd == null) return;
                if (audioCsd == null
                        && System.currentTimeMillis() - waitStartMs
                                < AUDIO_WAIT_MS) {
                    // Give the microphone track a short chance to
                    // appear so the MP4 has sound; after the wait
                    // record video-only (Lite has no microphone
                    // and must not block recording forever).
                    // v16: measured from arming, not from the
                    // first keyframe: v15 restarted the wait at
                    // every keyframe check, so a keyframe could
                    // be skipped and the next one might be a
                    // whole intra-refresh cycle away (or never).
                    return;
                }
                segmentCount++;
                currentName = makeName(segmentCount);
                start = new StartSegment(currentName, videoCsd.clone(),
                        videoWidth, videoHeight,
                        audioCsd != null ? audioCsd.clone() : null,
                        audioRate, audioChannels);
                segmentActive = true;
                bytesWritten = 0;
                samplesWritten = 0;
            }
            long pts = timeline.videoPts(rawPtsUs, keyframe);
            if (pts < 0) return;
            sample = new Sample(false,
                    HevcAu.forMuxer(au, videoCsd, keyframe),
                    pts, keyframe);
        }
        if (finalizeFirst) enqueue(STOP_SEGMENT, 0);
        if (start != null) {
            enqueue(start, 0);
            setState("錄影中 " + start.name
                    + (start.audioCsd != null ? "（含聲音）" : "（無聲）"));
        }
        if (sample != null && !enqueue(sample, sample.data.length)) {
            failRecording("儲存跟不上（佇列滿），直播優先");
        }
    }

    /** Decoder thread: offer one raw AAC frame. */
    public void offerAudio(byte[] aac, long rawPtsUs, int sampleRate,
                           int channels, byte[] csd0) {
        Sample sample = null;
        boolean finalizeFirst = false;
        synchronized (this) {
            boolean formatChanged = false;
            if (csd0 != null && sampleRate > 0 && channels > 0) {
                if (audioCsd == null
                        || !java.util.Arrays.equals(audioCsd, csd0)
                        || audioRate != sampleRate
                        || audioChannels != channels) {
                    formatChanged = segmentActive;
                    audioCsd = csd0.clone();
                    audioRate = sampleRate;
                    audioChannels = channels;
                }
            }
            if (!wanted || !segmentActive) return;
            if (formatChanged) {
                segmentActive = false;
                timeline.reset();
                waitStartMs = System.currentTimeMillis();
                finalizeFirst = true;
            } else {
                long pts = timeline.audioPts(rawPtsUs);
                if (pts < 0) return;
                sample = new Sample(true, aac, pts, false);
            }
        }
        if (finalizeFirst) {
            enqueue(STOP_SEGMENT, 0);
            setState("錄影分段（音訊格式變更，等 keyframe）");
        }
        if (sample != null && !enqueue(sample, sample.data.length)) {
            failRecording("儲存跟不上（佇列滿），直播優先");
        }
    }

    private String makeName(int segment) {
        String stamp = new SimpleDateFormat("yyyyMMdd_HHmmss",
                Locale.US).format(new Date());
        return "CX10_" + stamp + (segment > 1 ? "_" + segment : "")
                + ".mp4";
    }

    // ---- Writer thread: owns MediaMuxer + output -------------------------

    private void writerLoop() {
        MediaMuxer muxer = null;
        ParcelFileDescriptor pfd = null;
        Uri pendingUri = null;
        File outFile = null;
        String outName = null;
        int videoTrack = -1;
        int audioTrack = -1;
        long segmentSamples = 0;
        while (true) {
            Object item;
            synchronized (queueLock) {
                while (queue.isEmpty()) {
                    if (!writerRunning) return;
                    try { queueLock.wait(200); }
                    catch (InterruptedException ignored) { }
                }
                item = queue.poll();
                if (item instanceof Sample) {
                    queueBytes -= ((Sample) item).data.length;
                }
            }
            try {
                if (item == POISON) {
                    // Finalize anything still open, then exit.
                    if (muxer != null) {
                        finishSegment(muxer, pfd, pendingUri, outFile,
                                outName, segmentSamples);
                    }
                    return;
                } else if (item instanceof StartSegment) {
                    if (muxer != null) { // safety: close previous
                        finishSegment(muxer, pfd, pendingUri, outFile,
                                outName, segmentSamples);
                        muxer = null; pfd = null; pendingUri = null;
                        outFile = null;
                    }
                    StartSegment s = (StartSegment) item;
                    outName = s.name;
                    segmentSamples = 0;
                    MediaFormat vf = MediaFormat.createVideoFormat(
                            MediaFormat.MIMETYPE_VIDEO_HEVC,
                            s.width, s.height);
                    vf.setByteBuffer("csd-0", ByteBuffer.wrap(s.videoCsd));
                    if (Build.VERSION.SDK_INT >= 29) {
                        ContentValues values = new ContentValues();
                        values.put(MediaStore.Video.Media.DISPLAY_NAME,
                                s.name);
                        values.put(MediaStore.Video.Media.MIME_TYPE,
                                "video/mp4");
                        values.put(MediaStore.Video.Media.RELATIVE_PATH,
                                Environment.DIRECTORY_MOVIES + "/CX10");
                        values.put(MediaStore.Video.Media.IS_PENDING, 1);
                        pendingUri = context.getContentResolver().insert(
                                MediaStore.Video.Media
                                        .EXTERNAL_CONTENT_URI, values);
                        if (pendingUri == null) {
                            throw new IllegalStateException(
                                    "MediaStore 建立檔案失敗");
                        }
                        pfd = context.getContentResolver()
                                .openFileDescriptor(pendingUri, "w");
                        if (pfd == null) {
                            throw new IllegalStateException(
                                    "開啟錄影檔失敗");
                        }
                        muxer = new MediaMuxer(pfd.getFileDescriptor(),
                                MediaMuxer.OutputFormat.MUXER_OUTPUT_MPEG_4);
                    } else {
                        File dir = new File(context.getExternalFilesDir(
                                Environment.DIRECTORY_MOVIES), "CX10");
                        if (!dir.exists()) dir.mkdirs();
                        outFile = new File(dir, s.name);
                        muxer = new MediaMuxer(outFile.getAbsolutePath(),
                                MediaMuxer.OutputFormat.MUXER_OUTPUT_MPEG_4);
                    }
                    videoTrack = muxer.addTrack(vf);
                    audioTrack = -1;
                    if (s.audioCsd != null) {
                        MediaFormat af = MediaFormat.createAudioFormat(
                                MediaFormat.MIMETYPE_AUDIO_AAC,
                                s.audioRate, s.audioChannels);
                        af.setByteBuffer("csd-0",
                                ByteBuffer.wrap(s.audioCsd));
                        af.setInteger(MediaFormat.KEY_AAC_PROFILE, 2);
                        audioTrack = muxer.addTrack(af);
                    }
                    muxer.start();
                } else if (item instanceof Sample) {
                    if (muxer == null) continue; // start failed/dropped
                    Sample sample = (Sample) item;
                    int track = sample.audio ? audioTrack : videoTrack;
                    if (track < 0) continue;
                    MediaCodec.BufferInfo info =
                            new MediaCodec.BufferInfo();
                    info.offset = 0;
                    info.size = sample.data.length;
                    info.presentationTimeUs = sample.ptsUs;
                    info.flags = sample.keyframe
                            ? MediaCodec.BUFFER_FLAG_KEY_FRAME : 0;
                    muxer.writeSampleData(track,
                            ByteBuffer.wrap(sample.data), info);
                    segmentSamples++;
                    samplesWritten++;
                    bytesWritten += sample.data.length;
                } else if (item == STOP_SEGMENT) {
                    if (muxer != null) {
                        finishSegment(muxer, pfd, pendingUri, outFile,
                                outName, segmentSamples);
                        muxer = null; pfd = null; pendingUri = null;
                        outFile = null; outName = null;
                        videoTrack = -1; audioTrack = -1;
                        segmentSamples = 0;
                    }
                }
            } catch (Exception e) {
                // A muxer/storage failure stops this segment and
                // disarms recording; the live picture is untouched
                // and the reason is shown, never silent.
                try {
                    if (muxer != null) muxer.release();
                } catch (Exception ignored) { }
                try {
                    if (pfd != null) pfd.close();
                } catch (Exception ignored) { }
                if (pendingUri != null) {
                    try {
                        context.getContentResolver().delete(
                                pendingUri, null, null);
                    } catch (Exception ignored) { }
                }
                muxer = null; pfd = null; pendingUri = null;
                outFile = null;
                synchronized (this) {
                    wanted = false;
                    segmentActive = false;
                    timeline.reset();
                }
                setState("錄影失敗：" + e.getClass().getSimpleName()
                        + (e.getMessage() != null
                                ? " " + e.getMessage() : ""));
            }
        }
    }

    private void finishSegment(MediaMuxer muxer,
                               ParcelFileDescriptor pfd, Uri pendingUri,
                               File outFile, String outName,
                               long segmentSamples) {
        boolean ok = false;
        try {
            if (segmentSamples > 0) {
                muxer.stop();
                ok = true;
            }
        } catch (Exception ignored) {
            ok = false;
        }
        try { muxer.release(); } catch (Exception ignored) { }
        try {
            if (pfd != null) pfd.close();
        } catch (Exception ignored) { }
        if (pendingUri != null) {
            if (ok) {
                ContentValues values = new ContentValues();
                values.put(MediaStore.Video.Media.IS_PENDING, 0);
                try {
                    context.getContentResolver().update(
                            pendingUri, values, null, null);
                } catch (Exception ignored) { }
            } else {
                try {
                    context.getContentResolver().delete(
                            pendingUri, null, null);
                } catch (Exception ignored) { }
            }
        }
        if (outFile != null) {
            if (ok) {
                MediaScannerConnection.scanFile(context,
                        new String[]{outFile.getAbsolutePath()},
                        new String[]{"video/mp4"}, null);
            } else {
                outFile.delete();
            }
        }
        if (ok) {
            // Segment rollover keeps recording armed; do not let
            // the saved message hide that the next file is live.
            setState(isWanted()
                    ? "錄影已存 Movies/CX10/" + outName + "，續錄中"
                    : "錄影已存 Movies/CX10/" + outName);
        } else if (segmentSamples == 0) {
            setState("錄影未存檔（無畫面樣本）");
        } else {
            setState("錄影存檔失敗（檔案已移除）");
        }
    }
}
