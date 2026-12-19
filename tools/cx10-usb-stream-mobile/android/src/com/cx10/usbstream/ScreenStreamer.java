package com.cx10.usbstream;

import android.content.Context;
import android.graphics.Point;
import android.graphics.SurfaceTexture;
import android.hardware.display.DisplayManager;
import android.hardware.display.VirtualDisplay;
import android.media.MediaCodec;
import android.media.MediaCodecInfo;
import android.media.MediaFormat;
import android.media.projection.MediaProjection;
import android.opengl.GLES11Ext;
import android.opengl.GLES20;
import android.os.Build;
import android.os.Handler;
import android.os.HandlerThread;
import android.util.DisplayMetrics;
import android.view.Display;
import android.view.Surface;
import android.view.WindowManager;

import java.io.IOException;
import java.io.PrintWriter;
import java.io.StringWriter;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.FloatBuffer;

/**
 * Screen -> goggles sender (v20): MediaProjection capture,
 * letterboxed through GL into a MediaCodec HEVC encoder
 * (1280x720@30, 8 Mbps, 1 s GOP, no B-frames -- the same shape
 * the PC tool sends), Annex-B access units handed to a Sink
 * (USB NCM TcpClient to 192.168.3.1:8081, or a system-Ethernet
 * socket). The goggles firmware is unchanged: its PC screen
 * receiver does not care whether a PC or a tablet produced
 * the stream.
 *
 * Letterbox/rotation: the virtual display mirrors the real
 * display into a SurfaceTexture at (capped) native size; the
 * GL pass draws it into the 1280x720 encoder surface with a
 * centred viewport, so 16:10 landscape gets thin top/bottom
 * bars and portrait gets side bars instead of a stretched
 * picture. Rotation changes resize the virtual display.
 *
 * Backpressure: if the sink backlog grows past ~256 KB,
 * non-keyframe units are dropped (sequence numbers are only
 * assigned at send time in TcpClient, so the byte stream
 * stays valid) and a fresh keyframe is requested once the
 * backlog drains, instead of accumulating seconds of latency.
 */
public final class ScreenStreamer {

    public interface Sink {
        void send(byte[] data, boolean keyframe) throws IOException;
        int backlogBytes();
        void dropQueued();
        boolean isReady();
        String describe();
        void close();
    }

    public interface Listener {
        void onStatus(String status);
        void onStopped(String reason);
    }

    public static final int OUT_W = 1280;
    public static final int OUT_H = 720;
    public static final int OUT_FPS = 30;
    public static final int OUT_BITRATE = 8_000_000;
    private static final int BACKLOG_DROP_BYTES = 256 * 1024;

    private final Context context;
    private final Listener listener;
    private volatile boolean running;
    private volatile boolean suppressStopped;
    private MediaProjection projection;
    private VirtualDisplay virtualDisplay;
    private SurfaceTexture captureTexture;
    private Surface captureSurface;
    private MediaCodec encoder;
    private Surface encoderSurface;
    private Sink sink;
    private Thread drainThread;
    private HandlerThread glThread;
    private Handler glHandler;
    private EglCore egl;
    private int texId;
    private int program;
    private int captureW;
    private int captureH;
    private int lastRotation = -1;
    private byte[] csd0;
    private volatile long statFrames;
    private volatile long statBytes;
    private volatile long statDropped;
    private volatile long statKeyframes;
    private volatile long statFirstKeyBytes;
    private volatile String statFormat = "";
    private volatile String statEncoder = "-";
    private boolean needKeyframeAfterDrop;

    public ScreenStreamer(Context context, Listener listener) {
        this.context = context.getApplicationContext();
        this.listener = listener;
    }

    public boolean isRunning() {
        return running;
    }

    /**
     * Start capture+encode into an already-connecting sink.
     * The sink may still be connecting; encoded units queue in
     * it (TcpClient) or block briefly (socket), and the first
     * keyframe carries VPS/SPS/PPS either way.
     */
    public void start(MediaProjection projection, Sink sink)
            throws IOException {
        this.projection = projection;
        this.sink = sink;
        running = true;

        // v25: Pad 5 field log showed IllegalArgumentException
        // synchronously in start(), after 8081 connected but
        // before the "啟動中" status: the HEVC encoder rejected
        // one of the optional MediaFormat keys in configure()
        // (low-latency / repeat-previous-frame / VBR are not
        // supported by every vendor encoder, and configure()
        // throws IllegalArgumentException for unsupported
        // parameters). Try a degradation ladder instead of
        // failing the whole stream; static-screen repeat is
        // also covered by VirtualDisplay redraws on change,
        // and the goggles idle timeout is the only loss.
        String[] attemptNames = {
                "full(low-latency+repeat+vbr)",
                "no-low-latency(repeat+vbr)",
                "minimal(no-low-latency/repeat/vbr)"};
        Exception lastError = null;
        for (int attempt = 0; attempt < attemptNames.length
                && encoder == null; attempt++) {
            MediaFormat format = MediaFormat.createVideoFormat(
                    MediaFormat.MIMETYPE_VIDEO_HEVC, OUT_W, OUT_H);
            format.setInteger(MediaFormat.KEY_COLOR_FORMAT,
                    MediaCodecInfo.CodecCapabilities.COLOR_FormatSurface);
            format.setInteger(MediaFormat.KEY_BIT_RATE, OUT_BITRATE);
            format.setInteger(MediaFormat.KEY_FRAME_RATE, OUT_FPS);
            format.setInteger(MediaFormat.KEY_I_FRAME_INTERVAL, 1);
            if (attempt == 0 && Build.VERSION.SDK_INT >= 30) {
                format.setInteger(MediaFormat.KEY_LOW_LATENCY, 1);
            }
            if (attempt < 2) {
                // Repeat last frame on static screen so the
                // goggles' 10 s idle timeout never fires.
                format.setLong(
                        MediaFormat.KEY_REPEAT_PREVIOUS_FRAME_AFTER,
                        500_000L);
                format.setInteger(MediaFormat.KEY_BITRATE_MODE,
                        MediaCodecInfo.EncoderCapabilities
                                .BITRATE_MODE_VBR);
            }
            MediaCodec candidate = null;
            try {
                candidate = MediaCodec.createEncoderByType(
                        MediaFormat.MIMETYPE_VIDEO_HEVC);
                candidate.configure(format, null, null,
                        MediaCodec.CONFIGURE_FLAG_ENCODE);
                Surface surface = candidate.createInputSurface();
                candidate.start();
                encoder = candidate;
                encoderSurface = surface;
                statEncoder = encoder.getName()
                        + " [" + attemptNames[attempt] + "]";
            } catch (Exception e) {
                lastError = e;
                listener.onStatus("[螢幕模式 8081] 編碼器參數 "
                        + attemptNames[attempt] + " 被拒，降級重試\n"
                        + stackTrace(e));
                if (candidate != null) {
                    try { candidate.release(); }
                    catch (Exception ignored) { }
                }
            }
        }
        if (encoder == null) {
            running = false;
            throw new IOException("HEVC 編碼器所有參數組合都被拒："
                    + (lastError != null ? stackTrace(lastError) : "?"));
        }

        glThread = new HandlerThread("cx10-screen-gl");
        glThread.start();
        glHandler = new Handler(glThread.getLooper());
        // Non-null handler: some Android versions reject a
        // null handler in registerCallback.
        projection.registerCallback(new MediaProjection.Callback() {
            @Override public void onStop() {
                stopInternal("螢幕擷取被系統停止（授權撤銷或投影結束）");
            }
        }, glHandler);
        glHandler.post(new Runnable() {
            @Override public void run() { setupGlAndCapture(); }
        });

        drainThread = new Thread(new Runnable() {
            @Override public void run() { drainLoop(); }
        }, "cx10-screen-encode");
        drainThread.start();
        listener.onStatus("螢幕串流啟動中：編碼器 " + statEncoder
                + " 1280x720@30 H.265\n" + sink.describe());
    }

    public void stop() {
        stopInternal(null);
    }

    public void stopWithReason(String reason) {
        stopInternal(reason);
    }

    /** Stop without firing onStopped (caller already latched
     *  its own diagnostic; auto-restore must not overwrite). */
    public void stopSilently() {
        suppressStopped = true;
        stopInternal(null);
    }

    private synchronized void stopInternal(String reason) {
        if (!running) return;
        running = false;
        if (virtualDisplay != null) {
            virtualDisplay.release();
            virtualDisplay = null;
        }
        if (captureSurface != null) {
            captureSurface.release();
            captureSurface = null;
        }
        if (projection != null) {
            try { projection.stop(); } catch (Exception ignored) { }
            projection = null;
        }
        if (glThread != null) {
            glThread.quitSafely();
            glThread = null;
        }
        Thread t = drainThread;
        drainThread = null;
        if (t != null && t != Thread.currentThread()) {
            t.interrupt();
            try { t.join(1500); } catch (InterruptedException ignored) { }
        }
        if (encoder != null) {
            try { encoder.stop(); } catch (Exception ignored) { }
            encoder.release();
            encoder = null;
        }
        if (encoderSurface != null) {
            encoderSurface.release();
            encoderSurface = null;
        }
        if (sink != null) {
            sink.close();
            sink = null;
        }
        ScreenStreamService.stop(context);
        if (!suppressStopped) listener.onStopped(reason);
    }

    public static String stackTrace(Throwable e) {
        StringWriter sw = new StringWriter();
        e.printStackTrace(new PrintWriter(sw));
        return sw.toString().trim();
    }

    public String statsLine() {
        return "螢幕→眼鏡 推流中 " + statFrames + " 幀 "
                + (statBytes / 1024) + "KB"
                + (statDropped > 0 ? " 丟棄 " + statDropped : "")
                + " key=" + statKeyframes
                + " firstKey=" + statFirstKeyBytes + "B"
                + (statFormat.isEmpty() ? "" : " fmt=" + statFormat)
                + "\n" + (sink != null ? sink.describe() : "-")
                + " 編碼器 " + statEncoder + " 無聲音";
    }

    // ---- capture + GL letterbox -------------------------------------------

    private void setupGlAndCapture() {
        try {
            egl = new EglCore(encoderSurface);
            egl.makeCurrent();
            texId = createExternalTexture();
            program = buildProgram();
            captureTexture = new SurfaceTexture(texId);
            int[] size = captureSize();
            captureW = size[0];
            captureH = size[1];
            captureTexture.setDefaultBufferSize(captureW, captureH);
            captureSurface = new Surface(captureTexture);
            DisplayMetrics metrics =
                    context.getResources().getDisplayMetrics();
            virtualDisplay = projection.createVirtualDisplay(
                    "CX10ScreenStream", captureW, captureH,
                    metrics.densityDpi,
                    DisplayManager.VIRTUAL_DISPLAY_FLAG_AUTO_MIRROR,
                    captureSurface, null, null);
            if (virtualDisplay == null) {
                stopInternal("createVirtualDisplay 失敗（授權或系統限制）");
                return;
            }
            captureTexture.setOnFrameAvailableListener(
                    new SurfaceTexture.OnFrameAvailableListener() {
                        @Override public void onFrameAvailable(
                                SurfaceTexture st) {
                            drawFrame();
                        }
                    }, glHandler);
            listener.onStatus("擷取中 " + captureW + "x" + captureH
                    + " → 1280x720（黑邊保持比例）\n"
                    + (sink != null ? sink.describe() : "-"));
        } catch (Exception e) {
            stopInternal("擷取初始化失敗：\n" + stackTrace(e));
        }
    }

    /** Real display size capped at 1920 on the long edge,
     *  even dimensions, following current rotation. */
    private int[] captureSize() {
        WindowManager wm = (WindowManager)
                context.getSystemService(Context.WINDOW_SERVICE);
        Display display = wm.getDefaultDisplay();
        Point size = new Point();
        display.getRealSize(size);
        lastRotation = display.getRotation();
        int w = size.x;
        int h = size.y;
        int max = Math.max(w, h);
        if (max > 1920) {
            w = w * 1920 / max;
            h = h * 1920 / max;
        }
        return new int[]{w & ~1, h & ~1};
    }

    private void drawFrame() {
        if (!running || egl == null) return;
        try {
            // Rotation: resize the virtual display so portrait
            // content is captured portrait, then letterboxed.
            WindowManager wm = (WindowManager)
                    context.getSystemService(Context.WINDOW_SERVICE);
            int rotation = wm.getDefaultDisplay().getRotation();
            if (rotation != lastRotation && virtualDisplay != null) {
                int[] size = captureSize();
                if (size[0] != captureW || size[1] != captureH) {
                    captureW = size[0];
                    captureH = size[1];
                    captureTexture.setDefaultBufferSize(captureW, captureH);
                    virtualDisplay.resize(captureW, captureH,
                            context.getResources()
                                    .getDisplayMetrics().densityDpi);
                }
            }
            captureTexture.updateTexImage();
            float[] matrix = new float[16];
            captureTexture.getTransformMatrix(matrix);

            GLES20.glBindFramebuffer(GLES20.GL_FRAMEBUFFER, 0);
            GLES20.glViewport(0, 0, OUT_W, OUT_H);
            GLES20.glClearColor(0f, 0f, 0f, 1f);
            GLES20.glClear(GLES20.GL_COLOR_BUFFER_BIT);
            // Centred letterbox viewport preserving aspect.
            float contentAspect = (float) captureW / captureH;
            float outAspect = (float) OUT_W / OUT_H;
            int vw = OUT_W, vh = OUT_H;
            if (contentAspect > outAspect) {
                vh = Math.round(OUT_W / contentAspect);
            } else {
                vw = Math.round(OUT_H * contentAspect);
            }
            GLES20.glViewport((OUT_W - vw) / 2, (OUT_H - vh) / 2, vw, vh);
            GLES20.glUseProgram(program);
            int posLoc = GLES20.glGetAttribLocation(program, "aPos");
            int texLoc = GLES20.glGetAttribLocation(program, "aTex");
            int matLoc = GLES20.glGetUniformLocation(program, "uTexMatrix");
            int samplerLoc = GLES20.glGetUniformLocation(program, "uTex");
            FloatBuffer verts = floatBuffer(new float[]{
                    -1f, -1f, 0f, 0f,
                    1f, -1f, 1f, 0f,
                    -1f, 1f, 0f, 1f,
                    1f, 1f, 1f, 1f});
            GLES20.glEnableVertexAttribArray(posLoc);
            GLES20.glVertexAttribPointer(posLoc, 2, GLES20.GL_FLOAT,
                    false, 16, verts);
            verts.position(2);
            GLES20.glEnableVertexAttribArray(texLoc);
            GLES20.glVertexAttribPointer(texLoc, 2, GLES20.GL_FLOAT,
                    false, 16, verts);
            GLES20.glUniformMatrix4fv(matLoc, 1, false, matrix, 0);
            GLES20.glActiveTexture(GLES20.GL_TEXTURE0);
            GLES20.glBindTexture(GLES11Ext.GL_TEXTURE_EXTERNAL_OES, texId);
            GLES20.glUniform1i(samplerLoc, 0);
            GLES20.glDrawArrays(GLES20.GL_TRIANGLE_STRIP, 0, 4);
            GLES20.glDisableVertexAttribArray(posLoc);
            GLES20.glDisableVertexAttribArray(texLoc);
            egl.setPresentationTime(System.nanoTime());
            egl.swapBuffers();
        } catch (Exception e) {
            stopInternal("GL 繪製失敗：\n" + stackTrace(e));
        }
    }

    private static FloatBuffer floatBuffer(float[] data) {
        ByteBuffer bb = ByteBuffer.allocateDirect(data.length * 4);
        bb.order(ByteOrder.nativeOrder());
        FloatBuffer fb = bb.asFloatBuffer();
        fb.put(data);
        fb.position(0);
        return fb;
    }

    private int createExternalTexture() {
        int[] ids = new int[1];
        GLES20.glGenTextures(1, ids, 0);
        GLES20.glBindTexture(GLES11Ext.GL_TEXTURE_EXTERNAL_OES, ids[0]);
        GLES20.glTexParameteri(GLES11Ext.GL_TEXTURE_EXTERNAL_OES,
                GLES20.GL_TEXTURE_MIN_FILTER, GLES20.GL_LINEAR);
        GLES20.glTexParameteri(GLES11Ext.GL_TEXTURE_EXTERNAL_OES,
                GLES20.GL_TEXTURE_MAG_FILTER, GLES20.GL_LINEAR);
        GLES20.glTexParameteri(GLES11Ext.GL_TEXTURE_EXTERNAL_OES,
                GLES20.GL_TEXTURE_WRAP_S, GLES20.GL_CLAMP_TO_EDGE);
        GLES20.glTexParameteri(GLES11Ext.GL_TEXTURE_EXTERNAL_OES,
                GLES20.GL_TEXTURE_WRAP_T, GLES20.GL_CLAMP_TO_EDGE);
        return ids[0];
    }

    private int buildProgram() {
        String vs = "attribute vec2 aPos;\n"
                + "attribute vec2 aTex;\n"
                + "uniform mat4 uTexMatrix;\n"
                + "varying vec2 vTex;\n"
                + "void main() {\n"
                + "  gl_Position = vec4(aPos, 0.0, 1.0);\n"
                + "  vTex = (uTexMatrix * vec4(aTex, 0.0, 1.0)).xy;\n"
                + "}\n";
        String fs = "#extension GL_OES_EGL_image_external : require\n"
                + "precision mediump float;\n"
                + "uniform samplerExternalOES uTex;\n"
                + "varying vec2 vTex;\n"
                + "void main() { gl_FragColor = texture2D(uTex, vTex); }\n";
        int v = compileShader(GLES20.GL_VERTEX_SHADER, vs);
        int f = compileShader(GLES20.GL_FRAGMENT_SHADER, fs);
        int p = GLES20.glCreateProgram();
        GLES20.glAttachShader(p, v);
        GLES20.glAttachShader(p, f);
        GLES20.glLinkProgram(p);
        int[] status = new int[1];
        GLES20.glGetProgramiv(p, GLES20.GL_LINK_STATUS, status, 0);
        if (status[0] == 0) {
            throw new RuntimeException("GL program link: "
                    + GLES20.glGetProgramInfoLog(p));
        }
        return p;
    }

    private int compileShader(int type, String source) {
        int shader = GLES20.glCreateShader(type);
        GLES20.glShaderSource(shader, source);
        GLES20.glCompileShader(shader);
        int[] status = new int[1];
        GLES20.glGetShaderiv(shader, GLES20.GL_COMPILE_STATUS, status, 0);
        if (status[0] == 0) {
            throw new RuntimeException("GL shader: "
                    + GLES20.glGetShaderInfoLog(shader));
        }
        return shader;
    }

    // ---- encoder drain ------------------------------------------------------

    private void drainLoop() {
        MediaCodec.BufferInfo info = new MediaCodec.BufferInfo();
        byte[] scratch = new byte[512 * 1024];
        long lastStatusMs = 0;
        try {
            while (running) {
                int index = encoder.dequeueOutputBuffer(info, 10_000);
                if (index == MediaCodec.INFO_OUTPUT_FORMAT_CHANGED) {
                    MediaFormat out = encoder.getOutputFormat();
                    ByteBuffer csd = out.getByteBuffer("csd-0");
                    if (csd != null) {
                        csd0 = new byte[csd.remaining()];
                        csd.get(csd0);
                    }
                    statFormat = out.toString();
                    listener.onStatus("編碼格式就緒 "
                            + out.getInteger(MediaFormat.KEY_WIDTH) + "x"
                            + out.getInteger(MediaFormat.KEY_HEIGHT)
                            + (csd0 != null
                                    ? " VPS/SPS/PPS " + csd0.length + "B"
                                    : " 無 csd-0（靠 in-band 參數集）")
                            + "\n" + sink.describe());
                    continue;
                }
                if (index < 0) {
                    long now = System.currentTimeMillis();
                    if (now - lastStatusMs >= 2000 && statFrames > 0) {
                        lastStatusMs = now;
                        listener.onStatus(statsLine());
                    }
                    continue;
                }
                ByteBuffer buf = encoder.getOutputBuffer(index);
                boolean codecConfig = (info.flags
                        & MediaCodec.BUFFER_FLAG_CODEC_CONFIG) != 0;
                boolean keyframe = (info.flags
                        & MediaCodec.BUFFER_FLAG_KEY_FRAME) != 0;
                if (buf != null && info.size > 0) {
                    buf.position(info.offset);
                    buf.limit(info.offset + info.size);
                    if (codecConfig) {
                        csd0 = new byte[info.size];
                        buf.get(csd0);
                    } else {
                        if (scratch.length < info.size) {
                            scratch = new byte[info.size];
                        }
                        buf.get(scratch, 0, info.size);
                        boolean isKey = keyframe
                                || HevcSendPrep.isKeyframe(
                                        scratch, 0, info.size);
                        if (!sink.isReady()) {
                            // v26: never queue encoded units
                            // before/without TCP; stale keyframes
                            // buried under backlog were the v25
                            // field failure. Next keyframe after
                            // reconnect resyncs.
                            statDropped++;
                            needKeyframeAfterDrop = true;
                        } else if (!isKey
                                && sink.backlogBytes()
                                        > BACKLOG_DROP_BYTES) {
                            // Link cannot keep up: drop this unit
                            // rather than queue seconds of delay;
                            // ask for a keyframe once drained.
                            statDropped++;
                            needKeyframeAfterDrop = true;
                        } else {
                            if (isKey && sink.backlogBytes()
                                    > BACKLOG_DROP_BYTES) {
                                // Fresh keyframe supersedes all
                                // queued stale units.
                                sink.dropQueued();
                            }
                            byte[] ready = HevcSendPrep.prepare(
                                    scratch, 0, info.size, csd0);
                            sink.send(ready, isKey);
                            statFrames++;
                            statBytes += ready.length;
                            if (isKey) {
                                statKeyframes++;
                                if (statFirstKeyBytes == 0) {
                                    statFirstKeyBytes = ready.length;
                                }
                            }
                            if (needKeyframeAfterDrop && !isKey
                                    && sink.backlogBytes()
                                            < BACKLOG_DROP_BYTES / 4) {
                                needKeyframeAfterDrop = false;
                                android.os.Bundle params =
                                        new android.os.Bundle();
                                params.putInt(
                                        MediaCodec.PARAMETER_KEY_REQUEST_SYNC_FRAME,
                                        0);
                                encoder.setParameters(params);
                            }
                        }
                    }
                }
                encoder.releaseOutputBuffer(index, false);
                long now = System.currentTimeMillis();
                if (now - lastStatusMs >= 2000) {
                    lastStatusMs = now;
                    listener.onStatus(statsLine());
                }
            }
        } catch (Exception e) {
            if (running) {
                stopInternal("推流失敗：\n" + stackTrace(e)
                        + "\n（眼鏡 PC 螢幕是否 ON、USB 是否拔除）");
            }
        }
    }

    // ---- minimal EGL ---------------------------------------------------------

    private static final class EglCore {
        private final android.opengl.EGLDisplay display;
        private final android.opengl.EGLContext context;
        private final android.opengl.EGLSurface surface;

        EglCore(Surface window) {
            display = android.opengl.EGL14.eglGetDisplay(
                    android.opengl.EGL14.EGL_DEFAULT_DISPLAY);
            int[] version = new int[2];
            android.opengl.EGL14.eglInitialize(display, version, 0,
                    version, 1);
            int[] configAttribs = {
                    android.opengl.EGL14.EGL_RED_SIZE, 8,
                    android.opengl.EGL14.EGL_GREEN_SIZE, 8,
                    android.opengl.EGL14.EGL_BLUE_SIZE, 8,
                    android.opengl.EGL14.EGL_ALPHA_SIZE, 8,
                    android.opengl.EGL14.EGL_RENDERABLE_TYPE, 0x40,
                    android.opengl.EGL14.EGL_SURFACE_TYPE,
                    android.opengl.EGL14.EGL_WINDOW_BIT,
                    android.opengl.EGL14.EGL_NONE};
            android.opengl.EGLConfig[] configs =
                    new android.opengl.EGLConfig[1];
            int[] num = new int[1];
            android.opengl.EGL14.eglChooseConfig(display, configAttribs, 0,
                    configs, 0, 1, num, 0);
            int[] contextAttribs = {
                    android.opengl.EGL14.EGL_CONTEXT_CLIENT_VERSION, 2,
                    android.opengl.EGL14.EGL_NONE};
            context = android.opengl.EGL14.eglCreateContext(display,
                    configs[0], android.opengl.EGL14.EGL_NO_CONTEXT,
                    contextAttribs, 0);
            int[] surfaceAttribs = {
                    android.opengl.EGL14.EGL_NONE};
            surface = android.opengl.EGL14.eglCreateWindowSurface(display,
                    configs[0], window, surfaceAttribs, 0);
        }

        void makeCurrent() {
            android.opengl.EGL14.eglMakeCurrent(display, surface, surface,
                    context);
        }

        void setPresentationTime(long nsec) {
            android.opengl.EGLExt.eglPresentationTimeANDROID(
                    display, surface, nsec);
        }

        void swapBuffers() {
            android.opengl.EGL14.eglSwapBuffers(display, surface);
        }
    }
}
