package com.cx10.usbstream;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.DialogInterface;
import android.content.SharedPreferences;
import android.media.AudioManager;
import android.media.ToneGenerator;
import android.app.PendingIntent;
import android.content.BroadcastReceiver;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.widget.Toast;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.hardware.usb.UsbConstants;
import android.hardware.usb.UsbDevice;
import android.hardware.usb.UsbDeviceConnection;
import android.hardware.usb.UsbEndpoint;
import android.hardware.usb.UsbInterface;
import android.hardware.usb.UsbManager;
import android.media.AudioAttributes;
import android.media.AudioFormat;
import android.media.AudioTrack;
import android.media.MediaCodec;
import android.media.MediaFormat;
import android.media.projection.MediaProjection;
import android.media.projection.MediaProjectionManager;
import android.net.ConnectivityManager;
import android.net.LinkProperties;
import android.net.Network;
import android.net.NetworkCapabilities;
import android.os.Build;
import android.os.Process;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.view.Gravity;
import android.view.PixelCopy;
import android.view.Surface;
import android.view.SurfaceHolder;
import android.view.SurfaceView;
import android.view.View;
import android.view.WindowManager;
import android.widget.Button;
import android.widget.CheckBox;
import android.widget.ScrollView;
import android.widget.FrameLayout;
import android.widget.LinearLayout;
import android.widget.TextView;
import android.graphics.Bitmap;
import android.graphics.Canvas;
import android.graphics.drawable.GradientDrawable;
import android.util.TypedValue;

import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.Socket;
import java.nio.ByteBuffer;
import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.List;
import java.util.Locale;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;

/**
 * CX10 USB live stream viewer for Android, v19 (composite
 * recording at native resolution: the REC button records
 * the picture the tablet is showing with the drawn HUD on
 * it at the received stream's native size -- 1536x864 in
 * 864p mode, 1920x1080 in 1080p, 1280x720 in 720p, still
 * 30 fps H.264 plus AAC microphone audio into Movies/CX10,
 * starting on the button press -- no waiting for the
 * aircraft to arm, no stream keyframe, no forced
 * reconnect; disarmed or no-signal time records the black
 * picture with whatever HUD is on screen, and recording
 * continues across reconnects/mode changes (a mid-recording
 * mode change is scaled into the file size, the next
 * recording uses the new native size; REC before any link
 * uses 1920x1080 because the size is not known yet and one
 * MP4 cannot change dimensions mid-file). v18 was the same
 * recording fixed at 1280x720. v15-v17 muxed the raw received
 * H.265 without HUD and needed a keyframe to start, which
 * the intra-refresh stream rarely provides mid-stream.
 * v14 (canopy-font
 * perspective HUD matching the goggles, Trick Score drawing
 * from packet v2/r115, hidden debug panel + auto-hiding
 * pill controls). v13 (tablet HUD:
 * the goggles send display-ready HUD state as a private-data PES
 * in /stream.ts, PID 0x102, r113 source candidate; this app
 * parses hud_v1 + Betaflight grid + clock and draws canopy/arena
 * panels, status and BF OSD itself on a transparent overlay at
 * ~10 Hz, scheduled against the rendered frame PTS so HUD does
 * not lead the picture. Old firmware without the HUD PID keeps
 * working video/audio and the status line says HUD is waiting;
 * no reconnect loop. HUD/BF buttons bottom-left; BF follows the
 * goggles setting by default. v12 was user-confirmed OK on the
 * Pad 5 2026-12-17, audio slightly delayed but acceptable.
 * v12 (Pad 5 v11
 * video 2026-12-17: 1536x864, AU 90 fps, display 40-42 fps,
 * receive queue 524->1217 KB in ~3 s, shed count 0, overflow
 * at 1535 KB peak, session=11 -- the encoder marks every AU
 * tid 0, so v11 temporal shedding never fired, and the
 * decoder thread fell behind arrival until overflow/reconnect
 * cycled. The thread was also doing binder work per ~1460 B
 * TCP chunk: drainOutput + drainAudioOutput after every chunk
 * (~460 chunks/s) plus a drain on every 1 ms feed-wait slice.
 * v12 batches queued chunks (up to 64 KB) before draining,
 * throttles output drain to every 4 ms and audio drain to
 * every 50 ms, waits for input buffers in 4 ms slices, and
 * sheds render load reference-safely while the queue is deep
 * (render cap 18 ms -> 33 ms above 256 KB -> 100 ms above
 * 512 KB; decoding/reference chain untouched). Temporal
 * shedding moves to LoadShedder with lower thresholds and a
 * ceiling that only lowers within a GOP, resetting at the
 * next keyframe (Dot v11 review). Status adds decoder output
 * fps and max temporal id seen, so the next report separates
 * tid-0 streams from layered ones and feed stalls from output
 * stalls. Overflow message reports the measured AU fps
 * instead of a hardcoded 120.
 * v11 (v10 Pad 5:
 * smooth for ~2 s, then progressively laggier, then disconnect/
 * reconnect, repeating. v10's 120 ms feed wait turned drops
 * into queue growth: decode/render recycling cannot sustain
 * the full 120 fps AU rate in this pipeline, so the 1.5 MB
 * receive queue (~2 s of stream) filled, overflowed, waited
 * for a keyframe and reconnected. v11 attacks the recycling
 * rate and sheds load instead of accumulating latency: render
 * at most every 18 ms (the old 16 ms cap is 62.5 fps into a
 * 60 Hz panel, so the SurfaceView buffer queue slowly fills
 * and stalls codec output), drain output every 1 ms while
 * waiting for an input buffer (was 10 ms slices, delaying
 * output-buffer recycling past a frame period), shed
 * temporal-layer AUs (tid>=2, then tid>=1) when the receive
 * queue backs up -- base-layer reference chain is unaffected
 * -- and reconnect immediately on queue overflow for a fresh
 * keyframe instead of freezing through a long GOP. Status
 * adds queue peak / shed count / max feed wait so the next
 * report can separate decoder throughput from surface stall.
 * v10 (v9 Pad 5:
 * sound normal but picture dropped after the first frame. v9
 * split receive/decode but feedCodec still waited only 8 ms
 * for an input buffer; the queue now delivers AUs in bursts
 * instead of paced by USB arrival, so a busy decoder dropped
 * an AU and everything after it waited for a keyframe. v10
 * waits up to 120 ms on the decoder thread (the receive queue
 * absorbs bursts, which is what the split was for), bounds
 * stale queue at 1.5 MB, clears TS/ADTS partial buffers on
 * overflow, and reconnects if frames stop coming out while
 * data still flows. v8 (r85 Pad 5 video:
 * picture up but a black flash every few seconds, session=18->31
 * in ~50 s, status waiting-for-keyframe with 50-116 dropped AUs
 * and 1-2 rendered fps against ~110 AU fps. One busy-decoder
 * drop waited for a keyframe, the 1.5 s bound reconnected, and
 * the per-session black overlay flashed; feeding 120 fps into a
 * 60 Hz SurfaceView also backpressures the codec output queue.
 * v8 renders at most ~60 fps (intermediate decoded frames are
 * released unrendered, so the surface queue cannot stall the
 * decoder), waits up to 4 s for a natural keyframe before
 * reconnecting, waits 8 ms for an input buffer, and keeps the
 * last frame on screen across reconnects instead of blacking
 * it. v7 (with audio;
 * v6 picture was normal on the Pad 5 but no audio came in.
 * v7 keeps the AAC decoder + AudioTrack alive across video
 * sessions (keyframe/watchdog reconnects used to tear audio
 * down every session), retries /stream.ts 30 s after a 404
 * fallback instead of staying video-only until the button,
 * reconnects at most twice when a TS session delivers video
 * but zero audio packets (retriggering the goggles' cmd43
 * microphone request), and shows which audio stage stalled:
 * no TS audio packets / no ADTS frame / no PCM / PCM playing.
 * v6
 * v5 cleared the SurfaceView with lockCanvas() per session and
 * the picture went black on the Pad 5: that surface belongs to
 * the MediaCodec producer, and locking it for software canvas
 * drawing can disconnect/break codec output on some devices.
 * v6 never touches the producer surface; a black overlay View
 * above the SurfaceView masks any stale frame until the first
 * rendered frame of the session, and a first-frame watchdog
 * reports distinct blockers (no data / AU but no rendered
 * frame) instead of sitting on a silent black screen. v5
 * v4 could sit in TCP SYN over a stale mosaic frame after its
 * reconnect-for-keyframe: it reused local port 40000, so the
 * goggles' previous socket for that 4-tuple answered the new
 * SYN with a challenge ACK and dropped it. v5 rotates the
 * ephemeral port every connection, answers a challenge ACK
 * with RST + fresh ISN, and clears the surface per session).
 *
 * The goggles expose a CDC-NCM USB network (192.168.3.1) serving
 * MPEG-TS (H.265 + AAC-LC 8 kHz mono microphone audio) at
 * http://192.168.3.1:8080/stream.ts since r83 (single viewer, no
 * HUD). On older firmware without /stream.ts the app falls back
 * to the raw Annex-B H.265 /stream.h265 (video only) and says so
 * in the status line. Two paths to that stream:
 *
 * 1. System Ethernet: if Android created a usable Ethernet network
 *    on 192.168.3.x, bind a socket to it (low CPU, kernel stack).
 * 2. App-speaks-NCM: some kernels (Xiaomi Pad 5, 4.14 generation)
 *    enumerate the CDC-NCM gadget but never create a network
 *    interface Android will use (cdc_ncm lacked FLAG_ETHER until
 *    kernel 5.14, so the interface is named usbX and ignored by
 *    EthernetTracker; verified on the Pad 5 by the enumeration
 *    diagnostic: ENUM_OK_NCM_NO_NET_IFACE). For those, this app
 *    claims the NCM interfaces over the USB host API and runs its
 *    own NTB16 + ARP/IPv4/TCP client (Ncm.java, TcpClient.java),
 *    static 192.168.3.210 (outside the goggles' DHCP pool
 *    .200-.209, so no lease can collide).
 *
 * Decode is shared: TS is demuxed (TSDemuxer), video Annex-B
 * access units go into MediaCodec in low-latency mode with
 * arrival timestamps, output drained to the newest frame only,
 * and after any dropped access unit the decoder waits for the
 * next keyframe instead of feeding dependent frames. The
 * encoder GOP can be long, so waiting is bounded: if no
 * keyframe arrives within 4 s of a drop after streaming had
 * started, the app reconnects, which makes the goggles start
 * the new viewer on a fresh keyframe (v3 waited forever and
 * froze on the last rendered frame while audio kept playing).
 * Feeding also drains decoder output first and waits briefly
 * for an input buffer instead of dropping on a zero timeout.
 * Audio ADTS
 * frames (AdtsParser) go into an AAC MediaCodec + low-latency
 * AudioTrack; a full audio buffer is flushed rather than letting
 * sound lag accumulate (environment audio, latency over sync).
 */
public class MainActivity extends Activity implements SurfaceHolder.Callback {

    private static final String HOST = "192.168.3.1";
    private static final int PORT = 8080;
    private static final String PATH_TS = "/stream.ts";
    private static final String PATH_H265 = "/stream.h265";
    // Prefer TS (audio, r83+); a 404 flips this to the video-only
    // fallback until the user presses reconnect.
    private volatile boolean useTs = true;

    // CX10 gadget identity (proven by enumeration diagnostic).
    private static final int CX10_VID = 0x1d6b;
    private static final int CX10_PID = 0x0104;
    private static final byte[] OUR_MAC = {0x02, (byte) 0x93, 0x11, 0, 0, 0x02};
    private static final byte[] GOGGLES_MAC = {0x02, (byte) 0x93, 0x11, 0, 0, 0x01};
    private static final byte[] OUR_IP = {(byte) 192, (byte) 168, 3, (byte) 210};
    private static final byte[] GOGGLES_IP = {(byte) 192, (byte) 168, 3, 1};

    private static final String ACTION_USB_PERMISSION =
            "com.cx10.usbstream.USB_PERMISSION";

    private SurfaceView surfaceView;
    private View blackOverlay;
    private HudOverlayView hudOverlay;
    private Button hudButton;
    private Button bfButton;
    private Button recButton;
    private Mp4Recorder recorder;
    private volatile String statRecord = "未錄影";
    private volatile int videoWidth;
    private volatile int videoHeight;
    private boolean hudEnabled = true;
    private int bfMode; // 0 follow goggles, 1 off, 2 on
    private volatile int sessionCount;
    private volatile boolean everRendered;
    private long lastRenderMs;
    private volatile String lastError = "-";
    private TextView statusView;
    private TextView pillView;
    // v16: always-visible recording state (top-right). v15
    // showed it only in the hidden debug panel and the
    // auto-hiding control bar, so waiting/failed/saved were
    // invisible and "pressed REC, nothing saved" had no
    // on-screen explanation.
    private TextView recStatusView;
    private volatile long recResultUntilMs;
    private LinearLayout controlBar;
    private Button debugButton;
    private boolean debugVisible;
    private final Handler uiHandler = new Handler(Looper.getMainLooper());
    private final Runnable hideControls = new Runnable() {
        @Override public void run() {
            if (controlBar != null) controlBar.setVisibility(View.GONE);
        }
    };
    private Button connectButton;
    // v20 screen -> goggles mode.
    private Button screenButton;
    // v24: persistent diagnosis. Field status flashed past
    // faster than a screenshot; failures now latch a panel
    // with full history until manually closed, plus copy/share.
    private final DiagLog diagLog = new DiagLog();
    private LinearLayout diagPanel;
    private TextView diagText;
    private ScrollView diagScroll;
    private volatile boolean diagLatched;
    private volatile String diagFrozen = "";
    private ScreenStreamer screenStreamer;
    private volatile boolean screenMode;
    private volatile boolean screenPending;
    private static final int REQ_SCREEN_CAPTURE = 20;
    // v17: selectable low-value HUD alarms (HudAlarm). Banner is
    // top-centre, flashing; beep repeats while active.
    private final HudAlarm hudAlarm = new HudAlarm();
    private Button alarmButton;
    private TextView alarmView;
    private volatile String alarmBanner = "";
    private long lastAlarmBeepMs;
    private ToneGenerator alarmTone;

    private volatile boolean running;
    private volatile boolean wantConnect = true;
    private Thread worker;
    private Surface surface;
    private long lastPermissionRequestMs;
    // Ephemeral source port, rotated per connection so a reconnect
    // never reuses the previous 4-tuple (see class comment, v5).
    private static int nextLocalPort =
            40000 + (int) ((System.nanoTime() >>> 16) % 20000);
    private volatile boolean permissionDenied;

    // Stats shared with the UI thread.
    private volatile String stateLine = "尚未連線";
    private volatile long statBytes;
    private volatile long statAus;
    private volatile long statRendered;
    private volatile long statDecoded;
    private volatile long statDropped;
    private volatile String statSize = "-";
    private volatile String statNet = "-";
    private volatile long statAudioFrames;
    private volatile long statAudioDropped;
    private volatile long statAudioPcmBytes;
    private volatile long statQueueBytes;
    private volatile long statQueueOverflow;
    private volatile long statFed;
    private volatile long statShed;
    private volatile long statOutput;
    private volatile int statMaxTid;
    private volatile long statQueuePeak;
    private volatile long statFeedWaitMaxMs;
    private volatile long lastFrameProgressMs;
    private volatile long lastDataMs;
    // /stream.ts 404 fallback expiry: retry the audio path
    // automatically instead of staying on /stream.h265 forever.
    private volatile long tsRetryAfterMs;
    private volatile int audioReconnects;
    private volatile String statAudio = "-";
    private volatile String statVideoState = "等 keyframe";
    // HUD (v13): packets parsed on the decoder thread, drawn on
    // the UI thread against the rendered frame PTS.
    private volatile long statHudPackets;
    private volatile long statHudErrors;
    private volatile long statHudSeq;
    private volatile long lastHudPacketMs;
    private volatile long renderedPtsUs;
    private volatile String statHud = "等待 HUD（眼鏡需 r113+）";
    private final ArrayDeque<HudData.Packet> pendingHud =
            new ArrayDeque<>();
    private HudData.Packet currentHud;
    private final Handler hudHandler =
            new Handler(Looper.getMainLooper());
    private boolean hudTickScheduled;
    private final Runnable hudTick = new Runnable() {
        @Override public void run() {
            hudTickScheduled = false;
            processHudQueue();
        }
    };

    private final BroadcastReceiver usbReceiver = new BroadcastReceiver() {
        @Override
        public void onReceive(Context context, Intent intent) {
            String action = intent.getAction();
            if (ACTION_USB_PERMISSION.equals(action)) {
                boolean granted = intent.getBooleanExtra(
                        UsbManager.EXTRA_PERMISSION_GRANTED, false);
                permissionDenied = !granted;
                if (granted) {
                    setStatus("USB 權限已允許，連線中…");
                    if (wantConnect) restartWorker();
                } else {
                    setStatus("USB 權限被拒：請重新插拔或按重新連線，"
                            + "在對話框點允許（app 需要直接講 NCM）。");
                }
            } else if (UsbManager.ACTION_USB_DEVICE_ATTACHED.equals(action)) {
                UsbDevice device = intent.getParcelableExtra(UsbManager.EXTRA_DEVICE);
                if (device != null && isCx10(device) && wantConnect) {
                    setStatus("偵測到 CX10 眼鏡，連線中…");
                    restartWorker();
                }
            } else if (UsbManager.ACTION_USB_DEVICE_DETACHED.equals(action)) {
                UsbDevice device = intent.getParcelableExtra(UsbManager.EXTRA_DEVICE);
                if (device != null && isCx10(device) && screenMode
                        && screenStreamer != null) {
                    screenStreamer.stop();
                }
                if (device != null && isCx10(device)) {
                    setStatus("CX10 眼鏡已拔除。重新插上後自動連線，"
                            + "或按重新連線。");
                }
            }
        }
    };

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);

        FrameLayout root = new FrameLayout(this);
        root.setBackgroundColor(0xff000000);

        surfaceView = new SurfaceView(this);
        surfaceView.getHolder().addCallback(this);
        root.addView(surfaceView, new FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.MATCH_PARENT,
                FrameLayout.LayoutParams.MATCH_PARENT, Gravity.CENTER));

        // Opaque overlay masking any stale decoder frame until the
        // first rendered frame of a session. Never lockCanvas() the
        // SurfaceView itself: it is the MediaCodec producer surface
        // and software-canvas locking broke picture output (v5).
        blackOverlay = new View(this);
        blackOverlay.setBackgroundColor(0xff000000);
        root.addView(blackOverlay, new FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.MATCH_PARENT,
                FrameLayout.LayoutParams.MATCH_PARENT, Gravity.CENTER));

        // HUD overlay above the picture (and the black mask), below
        // status/buttons. Transparent; fitSurface keeps it aligned
        // with the letterboxed video rect.
        hudOverlay = new HudOverlayView(this);
        root.addView(hudOverlay, new FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.MATCH_PARENT,
                FrameLayout.LayoutParams.MATCH_PARENT, Gravity.CENTER));

        // v14 UI: a small status pill by default; controls and
        // the debug panel stay hidden until asked for (tap the
        // pill for controls, long-press it or use the debug
        // button in the control bar for the stats panel), so the
        // picture/HUD are not covered while flying.
        statusView = new TextView(this);
        statusView.setTextColor(0xffe8f4ff);
        statusView.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
        statusView.setTypeface(android.graphics.Typeface.MONOSPACE);
        statusView.setBackground(pillBackground(0xcc06182b, 0x6600e6ff));
        statusView.setPadding(dp(14), dp(10), dp(14), dp(10));
        statusView.setVisibility(View.GONE);
        FrameLayout.LayoutParams sp = new FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.WRAP_CONTENT,
                FrameLayout.LayoutParams.WRAP_CONTENT,
                Gravity.TOP | Gravity.START);
        sp.setMargins(dp(14), dp(52), dp(14), dp(14));
        root.addView(statusView, sp);

        pillView = new TextView(this);
        pillView.setText("● CX10 直播");
        pillView.setTextColor(0xffffffff);
        pillView.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13);
        pillView.setTypeface(android.graphics.Typeface.DEFAULT_BOLD);
        pillView.setBackground(pillBackground(0xb306182b, 0x8000e6ff));
        pillView.setPadding(dp(16), dp(8), dp(16), dp(8));
        pillView.setOnClickListener(new View.OnClickListener() {
            @Override public void onClick(View v) { toggleControls(); }
        });
        pillView.setOnLongClickListener(new View.OnLongClickListener() {
            @Override public boolean onLongClick(View v) {
                // v24: long-press pill opens persistent log.
                diagLatched = true;
                if (diagFrozen.isEmpty()) diagFrozen = stateLine;
                showDiag();
                return true;
            }
        });
        FrameLayout.LayoutParams pp = new FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.WRAP_CONTENT,
                FrameLayout.LayoutParams.WRAP_CONTENT,
                Gravity.TOP | Gravity.START);
        pp.setMargins(dp(14), dp(12), 0, 0);
        root.addView(pillView, pp);

        recStatusView = new TextView(this);
        recStatusView.setTextColor(0xffffffff);
        recStatusView.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13);
        recStatusView.setTypeface(android.graphics.Typeface.DEFAULT_BOLD);
        recStatusView.setBackground(pillBackground(0xb34a0d12, 0xccff5252));
        recStatusView.setPadding(dp(16), dp(8), dp(16), dp(8));
        recStatusView.setVisibility(View.GONE);
        FrameLayout.LayoutParams rp = new FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.WRAP_CONTENT,
                FrameLayout.LayoutParams.WRAP_CONTENT,
                Gravity.TOP | Gravity.END);
        rp.setMargins(0, dp(12), dp(14), 0);
        root.addView(recStatusView, rp);

        alarmView = new TextView(this);
        alarmView.setTextColor(0xffffffff);
        alarmView.setTextSize(TypedValue.COMPLEX_UNIT_SP, 18);
        alarmView.setTypeface(android.graphics.Typeface.DEFAULT_BOLD);
        alarmView.setBackground(pillBackground(0xd9b00020, 0xffff5252));
        alarmView.setPadding(dp(20), dp(10), dp(20), dp(10));
        alarmView.setVisibility(View.GONE);
        FrameLayout.LayoutParams ap = new FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.WRAP_CONTENT,
                FrameLayout.LayoutParams.WRAP_CONTENT,
                Gravity.TOP | Gravity.CENTER_HORIZONTAL);
        ap.setMargins(dp(14), dp(56), dp(14), 0);
        root.addView(alarmView, ap);
        loadAlarmPrefs();

        controlBar = new LinearLayout(this);
        controlBar.setOrientation(LinearLayout.HORIZONTAL);
        controlBar.setGravity(Gravity.CENTER_VERTICAL);
        controlBar.setBackground(pillBackground(0xb306182b, 0x6600e6ff));
        controlBar.setPadding(dp(8), dp(6), dp(8), dp(6));
        controlBar.setVisibility(View.GONE);

        recorder = new Mp4Recorder(this, new Mp4Recorder.Listener() {
            @Override public void onRecordState(String message) {
                statRecord = message;
                // Keep saved/failed/cancelled visible for a
                // while even after recording disarms.
                if (!recorder.isWanted()) {
                    recResultUntilMs =
                            System.currentTimeMillis() + 15000;
                }
                runOnUiThread(new Runnable() {
                    @Override public void run() {
                        updateRecButton();
                        updateRecStatus();
                    }
                });
            }
        }, new Mp4Recorder.FrameSource() {
            @Override public Bitmap capture(int width, int height) {
                return captureRecordFrame(width, height);
            }
            @Override public void release(Bitmap bitmap) {
                releaseRecordBitmap(bitmap);
            }
        });
        recButton = pillButton(new View.OnClickListener() {
            @Override public void onClick(View v) {
                if (recorder.isWanted()) {
                    recorder.stop();
                } else {
                    // Known microphone format (if audio already
                    // arrived) lets the MP4 carry sound from
                    // frame 0; unknown is fine too.
                    // Native size snapshot: current stream
                    // dimensions from SPS/decoder format
                    // (0x0 before any link -> recorder uses
                    // its 1920x1080 fallback).
                    recorder.start(audioSampleRate, audioChannels,
                            audioCsd, videoWidth, videoHeight);
                }
                updateRecButton();
                pokeControls();
            }
        });
        controlBar.addView(recButton);
        hudButton = pillButton(new View.OnClickListener() {
            @Override public void onClick(View v) {
                hudEnabled = !hudEnabled;
                updateHudButtons();
                updateHudOverlay();
                pokeControls();
            }
        });
        controlBar.addView(hudButton);
        bfButton = pillButton(new View.OnClickListener() {
            @Override public void onClick(View v) {
                bfMode = (bfMode + 1) % 3;
                updateHudButtons();
                updateHudOverlay();
                pokeControls();
            }
        });
        controlBar.addView(bfButton);
        alarmButton = pillButton(new View.OnClickListener() {
            @Override public void onClick(View v) {
                showAlarmSettings();
                pokeControls();
            }
        });
        alarmButton.setText("警報");
        controlBar.addView(alarmButton);
        debugButton = pillButton(new View.OnClickListener() {
            @Override public void onClick(View v) {
                setDebugVisible(!debugVisible);
                pokeControls();
            }
        });
        controlBar.addView(debugButton);
        connectButton = pillButton(new View.OnClickListener() {
            @Override public void onClick(View v) {
                wantConnect = true;
                permissionDenied = false;
                useTs = true;
                tsRetryAfterMs = 0;
                audioReconnects = 0;
                restartWorker();
                pokeControls();
            }
        });
        connectButton.setText("重新連線");
        controlBar.addView(connectButton);
        // v23: screen entry was buried in the auto-hiding
        // control bar (tap pill, 6 s window, last small pill);
        // field test never reached it and viewer 8080 retries
        // looked like the failure. Always-visible big button.
        screenButton = new Button(this);
        screenButton.setText("螢幕 → 眼鏡 (8081)");
        screenButton.setTextColor(0xffffffff);
        screenButton.setTextSize(TypedValue.COMPLEX_UNIT_SP, 20);
        screenButton.setTypeface(android.graphics.Typeface.DEFAULT_BOLD);
        screenButton.setAllCaps(false);
        screenButton.setBackground(pillBackground(0xe6007a87, 0xff00e6ff));
        screenButton.setPadding(dp(36), dp(16), dp(36), dp(16));
        screenButton.setOnClickListener(new View.OnClickListener() {
            @Override public void onClick(View v) {
                toggleScreenStream();
            }
        });
        FrameLayout.LayoutParams sbp = new FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.WRAP_CONTENT,
                FrameLayout.LayoutParams.WRAP_CONTENT,
                Gravity.BOTTOM | Gravity.CENTER_HORIZONTAL);
        sbp.setMargins(0, 0, 0, dp(84));
        root.addView(screenButton, sbp);

        FrameLayout.LayoutParams hp = new FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.WRAP_CONTENT,
                FrameLayout.LayoutParams.WRAP_CONTENT,
                Gravity.BOTTOM | Gravity.CENTER_HORIZONTAL);
        hp.setMargins(0, 0, 0, dp(18));
        root.addView(controlBar, hp);
        updateHudButtons();

        // v24 diagnosis panel: history + copy/share/close.
        diagPanel = new LinearLayout(this);
        diagPanel.setOrientation(LinearLayout.VERTICAL);
        diagPanel.setBackground(pillBackground(0xe606182b, 0xff00e6ff));
        diagPanel.setPadding(dp(12), dp(8), dp(12), dp(8));
        diagPanel.setVisibility(View.GONE);
        LinearLayout diagButtons = new LinearLayout(this);
        diagButtons.setOrientation(LinearLayout.HORIZONTAL);
        Button copyBtn = pillButton(new View.OnClickListener() {
            @Override public void onClick(View v) { copyDiagLog(); }
        }); copyBtn.setText("複製 log"); diagButtons.addView(copyBtn);
        Button shareBtn = pillButton(new View.OnClickListener() {
            @Override public void onClick(View v) { shareDiagLog(); }
        }); shareBtn.setText("分享 log"); diagButtons.addView(shareBtn);
        Button closeBtn = pillButton(new View.OnClickListener() {
            @Override public void onClick(View v) { closeDiag(); }
        }); closeBtn.setText("關閉診斷"); diagButtons.addView(closeBtn);
        diagPanel.addView(diagButtons);
        diagText = new TextView(this);
        diagText.setTextColor(0xffe8f4ff);
        diagText.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
        diagText.setTypeface(android.graphics.Typeface.MONOSPACE);
        diagText.setTextIsSelectable(true);
        diagScroll = new ScrollView(this);
        diagScroll.addView(diagText);
        diagPanel.addView(diagScroll, new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, dp(260)));
        FrameLayout.LayoutParams dpp = new FrameLayout.LayoutParams(
                dp(760), FrameLayout.LayoutParams.WRAP_CONTENT,
                Gravity.TOP | Gravity.START);
        dpp.setMargins(dp(14), dp(104), dp(14), 0);
        root.addView(diagPanel, dpp);

        setContentView(root);
        uiHandler.postDelayed(recTick, 500);

        IntentFilter filter = new IntentFilter();
        filter.addAction(ACTION_USB_PERMISSION);
        filter.addAction(UsbManager.ACTION_USB_DEVICE_ATTACHED);
        filter.addAction(UsbManager.ACTION_USB_DEVICE_DETACHED);
        if (Build.VERSION.SDK_INT >= 33) {
            registerReceiver(usbReceiver, filter, Context.RECEIVER_EXPORTED);
        } else {
            registerReceiver(usbReceiver, filter);
        }

        setStatus("等待畫面 Surface…\n眼鏡 r83+ 有聲音（Lite 無麥克風沒聲正常）、r113+ 平板繪製 HUD、天空端連線有畫面、SYSTEM > USB 直播 ON\n"
                + "USB-C 資料線直連，USB 權限對話框請點允許；下方大按鈕直接切螢幕→眼鏡，點膠囊開控制列，● 錄影以原生解析度直接錄畫面+HUD 存 Movies/CX10（不用等飛機解鎖）");
    }

    @Override
    protected void onDestroy() {
        if (screenStreamer != null) screenStreamer.stop();
        uiHandler.removeCallbacks(recTick);
        uiHandler.removeCallbacks(hideControls);
        hudHandler.removeCallbacks(hudTick);
        if (recorder != null) recorder.close();
        if (alarmTone != null) { alarmTone.release(); alarmTone = null; }
        wantConnect = false;
        stopWorker();
        releaseAudioCodec();
        try { unregisterReceiver(usbReceiver); } catch (Exception ignored) { }
        super.onDestroy();
    }

    // ---- Surface lifecycle -------------------------------------------------

    @Override
    public void surfaceCreated(SurfaceHolder holder) {
        surface = holder.getSurface();
        if (wantConnect) restartWorker();
    }

    @Override
    public void surfaceChanged(SurfaceHolder holder, int format, int w, int h) {
        surface = holder.getSurface();
    }

    @Override
    public void surfaceDestroyed(SurfaceHolder holder) {
        surface = null;
        // Finalize the recording file while we still can; a
        // segment left open across backgrounding risks a
        // corrupt MP4 if the process is killed.
        if (recorder != null) recorder.stop();
        stopWorker();
    }

    // ---- HUD (v13) ---------------------------------------------------------

    private int dp(int v) {
        return Math.round(v * getResources().getDisplayMetrics().density);
    }

    private GradientDrawable pillBackground(int fill, int stroke) {
        GradientDrawable d = new GradientDrawable();
        d.setShape(GradientDrawable.RECTANGLE);
        d.setCornerRadius(dp(999));
        d.setColor(fill);
        d.setStroke(Math.max(1, dp(1)), stroke);
        return d;
    }

    private Button pillButton(View.OnClickListener listener) {
        Button b = new Button(this);
        b.setTextColor(0xffffffff);
        b.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13);
        b.setTypeface(android.graphics.Typeface.DEFAULT_BOLD);
        b.setAllCaps(false);
        b.setBackground(pillBackground(0x3300e6ff, 0x6600e6ff));
        b.setPadding(dp(16), dp(6), dp(16), dp(6));
        b.setMinWidth(0);
        b.setMinimumWidth(0);
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.WRAP_CONTENT,
                LinearLayout.LayoutParams.WRAP_CONTENT);
        lp.setMargins(dp(4), 0, dp(4), 0);
        b.setLayoutParams(lp);
        b.setOnClickListener(listener);
        return b;
    }

    private void toggleControls() {
        if (controlBar.getVisibility() == View.VISIBLE) {
            controlBar.setVisibility(View.GONE);
            uiHandler.removeCallbacks(hideControls);
        } else {
            controlBar.setVisibility(View.VISIBLE);
            pokeControls();
        }
    }

    private void pokeControls() {
        uiHandler.removeCallbacks(hideControls);
        uiHandler.postDelayed(hideControls, 6000);
    }

    private void setDebugVisible(boolean visible) {
        debugVisible = visible;
        statusView.setVisibility(visible ? View.VISIBLE : View.GONE);
        if (visible) statusView.setText(stateLine);
        updateHudButtons();
    }

    private void updateRecButton() {
        if (recButton == null || recorder == null) return;
        if (!recorder.isWanted()) {
            recButton.setText("● 錄影");
        } else if (recorder.isRecording()) {
            long s = recorder.durationMs() / 1000;
            recButton.setText(String.format(Locale.US,
                    "■ %d:%02d", s / 60, s % 60));
        } else if (recorder.isFinalizing()) {
            recButton.setText("存檔中");
        } else {
            recButton.setText("● 錄影");
        }
    }

    // 500 ms UI tick driving the always-visible recording
    // banner. v18 recording needs no keyframe, so the v16
    // forced-reconnect-for-keyframe path is gone: pressing
    // REC must never disturb the live link.
    private final Runnable recTick = new Runnable() {
        @Override public void run() {
            if (recorder != null) {
                updateRecStatus();
                updateAlarmBanner();
                if (recorder.isWanted()
                        || recorder.isFinalizing()) {
                    updateRecButton();
                }
            }
            uiHandler.postDelayed(this, 500);
        }
    };

    private void updateRecStatus() {
        if (recStatusView == null || recorder == null) return;
        long now = System.currentTimeMillis();
        String text = null;
        if (recorder.isRecording()) {
            long sec = recorder.durationMs() / 1000;
            text = String.format(Locale.US,
                    "●REC %d:%02d %dx%d %.1fMB",
                    sec / 60, sec % 60,
                    recorder.recordWidth(),
                    recorder.recordHeight(),
                    recorder.bytesWritten() / 1048576.0);
        } else if (recorder.isFinalizing()) {
            text = "●錄影存檔中…";
        } else if (now < recResultUntilMs) {
            text = statRecord;
        }
        if (text == null) {
            recStatusView.setVisibility(View.GONE);
        } else {
            recStatusView.setText(text);
            recStatusView.setVisibility(View.VISIBLE);
        }
    }

    // ---- Composite recording frame source (v18/v19) ----------------------
    //
    // The recorder asks for one composited bitmap per output
    // frame at the native stream size: the SurfaceView
    // picture captured by PixelCopy, then the same
    // HudOverlayView (and alarm banner) drawn over it. No
    // arm state or keyframe is consulted: with no picture
    // yet the frame is black plus whatever HUD is on screen,
    // which is what the spectator sees. UI chrome (pill,
    // control bar, REC banner) is not recorded.
    //
    // Bitmap ownership (Dot v18 review): every in-flight
    // PixelCopy owns its own pooled bitmap. A capture that
    // times out is marked abandoned; its late callback then
    // returns that bitmap to the pool without touching any
    // bitmap another frame is using, and nothing is recycled
    // while a callback may still write into it. Outstanding
    // bitmaps are capped so a stuck PixelCopy cannot leak
    // unbounded native-size buffers.

    private final Object recordCaptureLock = new Object();
    private final ArrayDeque<Bitmap> recordBitmapPool =
            new ArrayDeque<>();
    private int recordBitmapOutstanding;
    private volatile long recordCaptureFailures;

    private static final class RecordCaptureRequest {
        final Bitmap bitmap;
        final CountDownLatch done = new CountDownLatch(1);
        boolean finished;
        boolean abandoned;
        boolean ok;
        RecordCaptureRequest(Bitmap bitmap) {
            this.bitmap = bitmap;
        }
    }

    /** Capture thread: acquire a pooled bitmap of this size. */
    private Bitmap acquireRecordBitmap(int width, int height) {
        synchronized (recordCaptureLock) {
            while (!recordBitmapPool.isEmpty()) {
                Bitmap pooled = recordBitmapPool.poll();
                if (pooled.getWidth() == width
                        && pooled.getHeight() == height
                        && !pooled.isRecycled()) {
                    recordBitmapOutstanding++;
                    return pooled;
                }
                pooled.recycle(); // size changed between sessions
            }
            if (recordBitmapOutstanding >= 4) return null;
            recordBitmapOutstanding++;
        }
        try {
            return Bitmap.createBitmap(width, height,
                    Bitmap.Config.ARGB_8888);
        } catch (OutOfMemoryError e) {
            synchronized (recordCaptureLock) {
                recordBitmapOutstanding--;
            }
            return null;
        }
    }

    /** Return a bitmap to the pool (recorder after GL upload,
     *  or a late/abandoned capture callback). */
    private void releaseRecordBitmap(Bitmap bitmap) {
        if (bitmap == null) return;
        synchronized (recordCaptureLock) {
            recordBitmapOutstanding--;
            if (recordBitmapPool.size() < 3
                    && !bitmap.isRecycled()) {
                recordBitmapPool.add(bitmap);
            } else {
                bitmap.recycle();
            }
        }
    }

    /** UI thread: a capture finished rendering into its own
     *  bitmap. If the capture thread already gave up on it
     *  (abandoned), the bitmap goes straight back to the
     *  pool and no other frame's bitmap is touched. */
    private void finishRecordCapture(RecordCaptureRequest req,
                                     boolean ok) {
        boolean recycleToPool = false;
        synchronized (recordCaptureLock) {
            if (req.abandoned) {
                recycleToPool = true;
            } else if (!req.finished) {
                req.finished = true;
                req.ok = ok;
                req.done.countDown();
            }
        }
        if (recycleToPool) releaseRecordBitmap(req.bitmap);
    }

    /** Capture thread: picture + HUD at native size, or null
     *  to skip this output frame. */
    private Bitmap captureRecordFrame(int width, int height) {
        Bitmap bitmap = acquireRecordBitmap(width, height);
        if (bitmap == null) {
            recordCaptureFailures++;
            return null;
        }
        final RecordCaptureRequest req =
                new RecordCaptureRequest(bitmap);
        runOnUiThread(new Runnable() {
            @Override public void run() {
                try {
                    if (surface == null || surfaceView == null
                            || surfaceView.getWidth() == 0
                            || (blackOverlay != null
                                    && blackOverlay.getVisibility()
                                            == View.VISIBLE)) {
                        req.bitmap.eraseColor(0xff000000);
                        drawRecordHud(req.bitmap);
                        finishRecordCapture(req, true);
                        return;
                    }
                    PixelCopy.request(surfaceView, req.bitmap,
                            new PixelCopy.OnPixelCopyFinishedListener() {
                                @Override
                                public void onPixelCopyFinished(
                                        int result) {
                                    boolean ok = true;
                                    try {
                                        if (result
                                                != PixelCopy.SUCCESS) {
                                            // No queued picture
                                            // buffer (not linked /
                                            // disarmed): record
                                            // black + HUD, which
                                            // is what is on screen.
                                            recordCaptureFailures++;
                                            req.bitmap.eraseColor(
                                                    0xff000000);
                                        }
                                        drawRecordHud(req.bitmap);
                                    } catch (Exception ignored) {
                                        ok = false;
                                    }
                                    finishRecordCapture(req, ok);
                                }
                            }, uiHandler);
                } catch (Exception e) {
                    try {
                        req.bitmap.eraseColor(0xff000000);
                        drawRecordHud(req.bitmap);
                    } catch (Exception ignored) { }
                    finishRecordCapture(req, false);
                }
            }
        });
        try {
            req.done.await(150, TimeUnit.MILLISECONDS);
        } catch (InterruptedException ignored) {
            // Fall through to the abandon check below.
        }
        synchronized (recordCaptureLock) {
            if (req.finished) {
                if (req.ok) return req.bitmap;
                // Render failed: hand the bitmap back here;
                // the recorder never saw it.
                // (release outside the lock below)
            } else {
                // PixelCopy is late (or interrupted): abandon
                // this request. Its callback owns the bitmap
                // and returns it to the pool when it lands;
                // the next frame uses a different bitmap.
                req.abandoned = true;
                recordCaptureFailures++;
                return null;
            }
        }
        releaseRecordBitmap(req.bitmap);
        return null;
    }

    /** UI thread: draw HUD overlay + alarm banner onto the
     *  captured picture, scaled from display to record size. */
    private void drawRecordHud(Bitmap target) {
        if (hudOverlay == null || hudOverlay.getWidth() == 0
                || hudOverlay.getHeight() == 0) {
            return;
        }
        Canvas canvas = new Canvas(target);
        float scaleX = (float) target.getWidth()
                / hudOverlay.getWidth();
        float scaleY = (float) target.getHeight()
                / hudOverlay.getHeight();
        canvas.save();
        canvas.scale(scaleX, scaleY);
        hudOverlay.draw(canvas);
        canvas.restore();
        if (alarmView != null
                && alarmView.getVisibility() == View.VISIBLE
                && alarmView.getWidth() > 0) {
            canvas.save();
            canvas.translate(
                    (alarmView.getLeft() - hudOverlay.getLeft())
                            * scaleX,
                    (alarmView.getTop() - hudOverlay.getTop())
                            * scaleY);
            canvas.scale(scaleX, scaleY);
            alarmView.draw(canvas);
            canvas.restore();
        }
    }

    // ---- Low-value alarms (v17) ------------------------------------------

    private void loadAlarmPrefs() {
        SharedPreferences prefs =
                getSharedPreferences("cx10-alarms", MODE_PRIVATE);
        hudAlarm.sound = prefs.getBoolean("sound", true);
        for (HudAlarm.Item it : hudAlarm.items) {
            it.enabled = prefs.getBoolean(it.key + ".on", it.enabled);
            it.threshold = prefs.getFloat(it.key + ".thr",
                    (float) it.threshold);
        }
    }

    private void saveAlarmPrefs() {
        SharedPreferences.Editor e =
                getSharedPreferences("cx10-alarms", MODE_PRIVATE).edit();
        e.putBoolean("sound", hudAlarm.sound);
        for (HudAlarm.Item it : hudAlarm.items) {
            e.putBoolean(it.key + ".on", it.enabled);
            e.putFloat(it.key + ".thr", (float) it.threshold);
        }
        e.apply();
    }

    /** UI thread, on every drawn HUD packet. */
    private void updateAlarms() {
        alarmBanner = hudAlarm.evaluate(currentHud);
        updateAlarmBanner();
    }

    /** Flash + beep while an alarm is active (500 ms tick). */
    private void updateAlarmBanner() {
        if (alarmView == null) return;
        if (alarmBanner.isEmpty()) {
            alarmView.setVisibility(View.GONE);
            return;
        }
        alarmView.setText(alarmBanner);
        // Flash by alternating alpha; text stays readable.
        boolean phase = (System.currentTimeMillis() / 500) % 2 == 0;
        alarmView.setAlpha(phase ? 1f : 0.45f);
        alarmView.setVisibility(View.VISIBLE);
        long now = System.currentTimeMillis();
        if (hudAlarm.sound && now - lastAlarmBeepMs >= 2000) {
            lastAlarmBeepMs = now;
            try {
                if (alarmTone == null) {
                    alarmTone = new ToneGenerator(
                            AudioManager.STREAM_ALARM, 80);
                }
                alarmTone.startTone(ToneGenerator.TONE_PROP_BEEP, 250);
            } catch (Exception ignored) { }
        }
    }

    private void showAlarmSettings() {
        LinearLayout box = new LinearLayout(this);
        box.setOrientation(LinearLayout.VERTICAL);
        box.setPadding(dp(20), dp(8), dp(20), dp(8));
        TextView note = new TextView(this);
        note.setText("勾選要監看的項目，低於門檻跳警報橫幅"
                + (hudAlarm.sound ? "並嗶聲" : "")
                + "。電池門檻為單節電壓，眼鏡顯示 PACK 時自動換算。");
        box.addView(note);
        final CheckBox soundBox = new CheckBox(this);
        soundBox.setText("警報聲音");
        soundBox.setChecked(hudAlarm.sound);
        soundBox.setOnClickListener(new View.OnClickListener() {
            @Override public void onClick(View v) {
                hudAlarm.sound = soundBox.isChecked();
                saveAlarmPrefs();
            }
        });
        box.addView(soundBox);
        for (final HudAlarm.Item it : hudAlarm.items) {
            LinearLayout row = new LinearLayout(this);
            row.setOrientation(LinearLayout.HORIZONTAL);
            row.setGravity(Gravity.CENTER_VERTICAL);
            final CheckBox on = new CheckBox(this);
            on.setChecked(it.enabled);
            on.setOnClickListener(new View.OnClickListener() {
                @Override public void onClick(View v) {
                    it.enabled = on.isChecked();
                    saveAlarmPrefs();
                    updateAlarms();
                }
            });
            row.addView(on);
            final TextView label = new TextView(this);
            label.setTextSize(TypedValue.COMPLEX_UNIT_SP, 15);
            final Runnable refresh = new Runnable() {
                @Override public void run() {
                    String cur = it.haveValue
                            ? it.format(it.value)
                                    + ("battery".equals(it.key)
                                            && !it.valueLabel.isEmpty()
                                            ? " " + it.valueLabel : "")
                            : "--";
                    label.setText(it.name + "  現在 " + cur
                            + "  低於 " + it.format(it.threshold));
                }
            };
            refresh.run();
            LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
                    0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f);
            row.addView(label, lp);
            Button minus = new Button(this);
            minus.setText("-");
            minus.setOnClickListener(new View.OnClickListener() {
                @Override public void onClick(View v) {
                    it.adjust(-1);
                    saveAlarmPrefs();
                    refresh.run();
                    updateAlarms();
                }
            });
            row.addView(minus);
            Button plus = new Button(this);
            plus.setText("+");
            plus.setOnClickListener(new View.OnClickListener() {
                @Override public void onClick(View v) {
                    it.adjust(1);
                    saveAlarmPrefs();
                    refresh.run();
                    updateAlarms();
                }
            });
            row.addView(plus);
            box.addView(row);
        }
        ScrollView scroll = new ScrollView(this);
        scroll.addView(box);
        new AlertDialog.Builder(this)
                .setTitle("HUD 低值警報")
                .setView(scroll)
                .setPositiveButton("完成",
                        new DialogInterface.OnClickListener() {
                            @Override public void onClick(
                                    DialogInterface d, int w) {
                                saveAlarmPrefs();
                                updateAlarms();
                            }
                        })
                .show();
    }

    private void updateHudButtons() {
        updateRecButton();
        if (hudButton != null) {
            hudButton.setText(hudEnabled ? "HUD ON" : "HUD OFF");
        }
        if (bfButton != null) {
            bfButton.setText(bfMode == 0 ? "BF 跟隨眼鏡"
                    : bfMode == 1 ? "BF OFF" : "BF ON");
        }
        if (debugButton != null) {
            debugButton.setText(debugVisible ? "除錯 ON" : "除錯");
        }
    }

    private boolean bfVisibleFor(HudData.Packet packet) {
        return hudEnabled && packet != null
                && (bfMode == 2 || (bfMode == 0 && packet.bfEnabled));
    }

    private void updateHudOverlay() {
        if (hudOverlay == null) return;
        if (!hudEnabled || currentHud == null) {
            hudOverlay.clear();
        } else {
            hudOverlay.setPacket(currentHud, bfVisibleFor(currentHud));
        }
    }

    /** Decoder thread: parse and queue; drawing stays on the UI. */
    private void queueHudPacket(byte[] data, long ptsUs) {
        try {
            HudData.Packet packet = HudData.parse(data, ptsUs);
            statHudPackets++;
            statHudSeq = packet.sequence;
            lastHudPacketMs = System.currentTimeMillis();
            statHud = "接收中";
            synchronized (pendingHud) {
                pendingHud.add(packet);
                while (pendingHud.size() > 20) pendingHud.poll();
            }
            scheduleHudTick();
        } catch (Exception e) {
            statHudErrors++;
            statHud = "HUD 解析錯誤（" + e.getMessage() + "）";
        }
    }

    private void scheduleHudTick() {
        hudHandler.post(new Runnable() {
            @Override public void run() {
                if (!hudTickScheduled) {
                    hudTickScheduled = true;
                    hudHandler.postDelayed(hudTick, 30);
                }
            }
        });
    }

    /** UI thread: draw the newest HUD whose PTS the picture has
     *  reached; a packet older than 700 ms draws anyway so a
     *  stalled/odd PTS path cannot hide HUD forever. */
    private void processHudQueue() {
        long now = System.currentTimeMillis();
        boolean changed = false;
        synchronized (pendingHud) {
            while (!pendingHud.isEmpty()) {
                HudData.Packet next = pendingHud.peek();
                long age = now - next.receivedMs;
                boolean due = next.ptsUs <= renderedPtsUs + 20000
                        || age > 700;
                if (!due) break;
                pendingHud.poll();
                if (currentHud == null
                        || next.sequence != currentHud.sequence) {
                    currentHud = next;
                    changed = true;
                }
            }
        }
        if (currentHud != null && lastHudPacketMs > 0
                && now - lastHudPacketMs > 2500) {
            currentHud = null;
            changed = true;
            statHud = "HUD 已停止（等待新封包）";
        } else if (currentHud != null) {
            statHud = "繪製中 seq=" + currentHud.sequence
                    + " age=" + Math.max(0, now - currentHud.receivedMs)
                    + "ms";
        }
        if (changed) {
            updateHudOverlay();
            updateAlarms();
        }
        boolean more;
        synchronized (pendingHud) {
            more = !pendingHud.isEmpty();
        }
        if ((more || currentHud != null) && !hudTickScheduled) {
            hudTickScheduled = true;
            hudHandler.postDelayed(hudTick, 50);
        }
    }

    private void clearHudState() {
        synchronized (pendingHud) {
            pendingHud.clear();
        }
        renderedPtsUs = 0;
        statHudPackets = 0;
        statHudErrors = 0;
        statHudSeq = 0;
        lastHudPacketMs = 0;
        statHud = "等待 HUD（眼鏡需 r113+）";
        // Alarm state is UI-owned (Dot v17 review): evaluate
        // and clear the drawn packet on the UI thread, not on
        // the decoder thread that calls this.
        hudHandler.post(new Runnable() {
            @Override public void run() {
                currentHud = null;
                alarmBanner = hudAlarm.evaluate(null);
                updateAlarmBanner();
                if (hudOverlay != null) hudOverlay.clear();
            }
        });
    }

    // ---- v20 screen -> goggles ------------------------------------------

    private void toggleScreenStream() {
        if (screenPending) {
            setStatus("[螢幕模式 8081] 切換中，等待擷取授權…");
            return;
        }
        if (screenMode && screenStreamer != null) {
            setStatus("停止螢幕串流，回到觀眾模式…");
            screenStreamer.stop();
            return;
        }
        MediaProjectionManager mpm = (MediaProjectionManager)
                getSystemService(Context.MEDIA_PROJECTION_SERVICE);
        if (mpm == null) {
            setStatus("此裝置無 MediaProjection，無法擷取螢幕");
            return;
        }
        // v23: stop viewer retries immediately on tap, before
        // the capture dialog, so 8080 RST loop cannot block or
        // mask the switch. Denied capture resumes viewer below.
        screenPending = true;
        wantConnect = false;
        updateScreenButton();
        setStatus("[螢幕模式 8081] 停止觀眾重試中…"
                + "\n確認眼鏡 SYSTEM > PC 螢幕 ON，再允許擷取");
        new Thread(new Runnable() {
            @Override public void run() { stopWorker(); }
        }, "cx10-screen-prep").start();
        startActivityForResult(mpm.createScreenCaptureIntent(),
                REQ_SCREEN_CAPTURE);
    }

    @Override
    protected void onActivityResult(int requestCode, int resultCode,
                                    Intent data) {
        super.onActivityResult(requestCode, resultCode, data);
        if (requestCode != REQ_SCREEN_CAPTURE) return;
        if (resultCode != RESULT_OK || data == null) {
            screenPending = false;
            wantConnect = true;
            updateScreenButton();
            setStatus("[觀眾模式 8080] 螢幕擷取授權被拒，恢復觀眾");
            restartWorker();
            return;
        }
        // v21 fix: the mediaProjection FGS must be RUNNING
        // (startForeground completed) before getMediaProjection,
        // otherwise Android throws SecurityException (Pad 5
        // field crash in v20, which called getMediaProjection
        // first and started the service afterwards).
        final int rc = resultCode;
        final Intent resultData = data;
        ScreenStreamService.start(this, new Runnable() {
            @Override public void run() {
                MediaProjectionManager mpm = (MediaProjectionManager)
                        getSystemService(
                                Context.MEDIA_PROJECTION_SERVICE);
                MediaProjection projection = null;
                try {
                    projection = mpm.getMediaProjection(rc, resultData);
                } catch (SecurityException e) {
                    setStatus("MediaProjection 被系統拒絕（前台服務）："
                            + e.getMessage() + "，維持觀眾模式");
                    ScreenStreamService.stop(MainActivity.this);
                    return;
                }
                if (projection == null) {
                    setStatus("取得 MediaProjection 失敗，維持觀眾模式");
                    ScreenStreamService.stop(MainActivity.this);
                    return;
                }
                beginScreenStream(projection);
            }
        });
    }

    private void beginScreenStream(final MediaProjection projection) {
        screenPending = false;
        screenMode = true;
        wantConnect = false;
        if (recorder != null) recorder.stop();
        updateScreenButton();
        new Thread(new Runnable() {
            @Override public void run() {
                // v22: viewer and screen link must never claim the
                // NCM interface at the same time. stopWorker only
                // joins 2 s; a viewer stuck in decoder close could
                // still hold the interface, making ARP rx=0.
                stopWorker();
                long deadline = System.currentTimeMillis() + 10000;
                while (workerAlive()
                        && System.currentTimeMillis() < deadline) {
                    try { Thread.sleep(100); }
                    catch (InterruptedException ignored) { }
                }
                if (workerAlive()) {
                    screenMode = false;
                    latchDiag("螢幕→眼鏡中止：觀眾執行緒未退出，"
                            + "NCM 介面仍被佔用。請關閉 app 重開再試");
                    try { projection.stop(); } catch (Exception ignored) { }
                    ScreenStreamService.stop(MainActivity.this);
                    runOnUiThread(new Runnable() {
                        @Override public void run() { updateScreenButton(); }
                    });
                    return;
                }
                startScreenStream(projection);
            }
        }, "cx10-screen-start").start();
    }

    private void startScreenStream(MediaProjection projection) {
        screenStreamer = new ScreenStreamer(this,
                new ScreenStreamer.Listener() {
                    @Override public void onStatus(String status) {
                        setStatus(status);
                    }
                    @Override public void onStopped(String reason) {
                        screenMode = false;
                        screenStreamer = null;
                        runOnUiThread(new Runnable() {
                            @Override public void run() {
                                updateScreenButton();
                            }
                        });
                        if (reason != null) {
                            // v22: keep the screen failure on screen.
                            // Auto-restarting the viewer overwrote it
                            // with viewer SYN retries (8080, USB live
                            // OFF by interlock) and hid the real 8081
                            // cause. User taps reconnect/screen again.
                            wantConnect = false;
                            latchDiag(reason
                                    + "\n已停在診斷畫面，未自動回觀眾模式。"
                                    + "\n截圖此狀態；確認眼鏡 PC 螢幕 ON 後"
                                    + "再按螢幕→眼鏡重試");
                            return;
                        }
                        setStatus("螢幕串流已停止\n"
                                + "回到觀眾模式（眼鏡需 USB 直播 ON）");
                        wantConnect = true;
                        new Thread(new Runnable() {
                            @Override public void run() {
                                restartWorker();
                            }
                        }, "cx10-screen-restore").start();
                    }
                });
        try {
            Network ethernet = findGogglesEthernetNetwork();
            ScreenStreamer.Sink sink;
            if (ethernet != null) {
                sink = new SocketSink(ethernet);
                setStatus("螢幕→眼鏡：系統乙太網路連線 192.168.3.1:8081…");
            } else {
                UsbNcmLink link = new UsbNcmLink(this,
                        new UsbNcmLink.Listener() {
                            @Override public void onStatus(String status) {
                                setStatus(status);
                            }
                            @Override public void onClosed(String reason) {
                                if (screenStreamer != null) {
                                    screenStreamer.stopWithReason(
                                            "USB 連線結束：" + reason);
                                }
                                // v23: do not overwrite; onStopped
                                // shows the retained 8081 diag.
                            }
                        });
                link.start(nextLocalPort());
                sink = link;
                // v26: complete ARP+TCP handshake BEFORE
                // starting capture/encoder. The goggles
                // receiver serves one sender (listen backlog
                // 1); a previous session may still be draining
                // / idle-timing-out, so allow up to 12 s.
                setStatus("[螢幕模式 8081] 等待 TCP 連線完成，"
                        + "連上後才啟動編碼器…");
                if (!link.awaitReady(12000)) {
                    String why = link.closeReason();
                    link.close();
                    throw new IOException("TCP 連線未完成"
                            + (why != null ? "：" + why
                                    : "（12 秒逾時，眼鏡上一"
                                    + "session 可能未結束，請等"
                                    + "10 秒或重開 PC 螢幕 OFF/ON）"));
                }
            }
            screenStreamer.start(projection, sink);
        } catch (Exception e) {
            screenMode = false;
            screenPending = false;
            wantConnect = false;
            latchDiag("[螢幕模式 8081] 啟動失敗：\n"
                    + ScreenStreamer.stackTrace(e)
                    + "\n目標 192.168.3.1:8081；檢查眼鏡 PC 螢幕 ON、"
                    + "USB 直播/相簿 OFF。已停診斷畫面，複製 log 傳回");
            // stop() would fire onStopped(null) and auto-restore
            // the viewer, overwriting this diag (seen in v24 log:
            // failure then "回到觀眾模式" 40 ms later).
            if (screenStreamer != null) {
                screenStreamer.stopSilently();
            }
            ScreenStreamService.stop(this);
            updateScreenButton();
        }
    }

    private void updateScreenButton() {
        runOnUiThread(new Runnable() {
            @Override public void run() {
                if (screenButton != null) {
                    screenButton.setText(screenMode
                            ? "■ 停止螢幕串流 (8081)"
                            : screenPending
                            ? "切換螢幕模式中… (8081)"
                            : "螢幕 → 眼鏡 (8081)");
                }
            }
        });
    }

    /** System-Ethernet path to the goggles screen receiver. */
    private final class SocketSink implements ScreenStreamer.Sink {
        private final Socket socket = new Socket();
        private final OutputStream out;
        private volatile long sentBytes;

        SocketSink(Network ethernet) throws IOException {
            ethernet.bindSocket(socket);
            socket.connect(new InetSocketAddress(
                    HOST, UsbNcmLink.SCREEN_PORT), 5000);
            socket.setTcpNoDelay(true);
            out = socket.getOutputStream();
        }

        @Override public void send(byte[] data, boolean keyframe)
                throws IOException {
            out.write(data);
            out.flush();
            sentBytes += data.length;
        }

        @Override public int backlogBytes() { return 0; }
        @Override public void dropQueued() { }
        @Override public boolean isReady() { return socket.isConnected(); }
        @Override public String describe() {
            return "系統乙太網路 192.168.3.1:8081 已送 "
                    + (sentBytes / 1024) + "KB";
        }
        @Override public void close() {
            try { socket.close(); } catch (IOException ignored) { }
        }
    }

    // ---- Worker ------------------------------------------------------------

    private synchronized void restartWorker() {
        if (screenMode || screenPending) return;
        stopWorkerLocked();
        if (surface == null) return;
        running = true;
        worker = new Thread(new Runnable() {
            @Override public void run() { workerLoop(); }
        }, "cx10-stream");
        lastWorker = worker;
        worker.start();
    }

    private synchronized void stopWorker() {
        stopWorkerLocked();
    }

    private volatile Thread lastWorker;
    private boolean workerAlive() {
        Thread t = lastWorker;
        return t != null && t.isAlive();
    }

    private void stopWorkerLocked() {
        running = false;
        Thread t = worker;
        worker = null;
        if (t != null && t != Thread.currentThread()) {
            t.interrupt();
            try { t.join(2000); } catch (InterruptedException ignored) { }
        }
    }

    private void workerLoop() {
        Process.setThreadPriority(Process.THREAD_PRIORITY_URGENT_DISPLAY);
        while (running && wantConnect) {
            try {
                streamOnce();
            } catch (Exception e) {
                lastError = describe(e);
                if (running) {
                    setStatus("連線失敗：" + describe(e)
                            + "\n判讀：找不到 CX10=線材/角色/眼鏡未開機；"
                            + "\n權限被拒=對話框點允許；503=單一 viewer 被佔，"
                            + "先關 PC 播放器；等 keyframe=天空端未連線。");
                }
            }
            if (running && wantConnect) {
                try { Thread.sleep(2000); } catch (InterruptedException ignored) { }
            }
        }
    }

    private String describe(Exception e) {
        String m = e.getMessage();
        return e.getClass().getSimpleName() + (m != null ? ": " + m : "");
    }

    private void streamOnce() throws IOException {
        if (!useTs && System.currentTimeMillis() >= tsRetryAfterMs) {
            useTs = true; // 404 fallback expired: retry audio path
        }
        sessionCount++;
        // Keep the last frame across reconnects: blacking the
        // screen every session turned the keyframe-reconnect
        // loop into a black flash every few seconds (r85 video).
        if (!everRendered) showBlackOverlay(true);
        // Prefer the kernel stack when Android actually gave us an
        // Ethernet network on the goggles subnet; otherwise speak
        // NCM ourselves. An Ethernet network on some other subnet
        // (e.g. a LAN adapter) must not capture the stream.
        Network ethernet = findGogglesEthernetNetwork();
        if (ethernet != null) {
            streamViaSocket(ethernet);
        } else {
            streamViaUsbNcm();
        }
    }

    /** Ethernet network that has a 192.168.3.x address, or null. */
    private Network findGogglesEthernetNetwork() {
        ConnectivityManager cm = (ConnectivityManager)
                getSystemService(Context.CONNECTIVITY_SERVICE);
        if (cm == null) return null;
        for (Network n : cm.getAllNetworks()) {
            NetworkCapabilities cap = cm.getNetworkCapabilities(n);
            if (cap == null
                    || !cap.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET)) {
                continue;
            }
            LinkProperties lp = cm.getLinkProperties(n);
            if (lp == null) continue;
            for (android.net.LinkAddress la : lp.getLinkAddresses()) {
                InetAddress a = la.getAddress();
                String host = a != null ? a.getHostAddress() : null;
                if (host != null && host.startsWith("192.168.3.")) {
                    statNet = "系統乙太網路 " + host;
                    return n;
                }
            }
        }
        return null;
    }

    private String streamPath() {
        return useTs ? PATH_TS : PATH_H265;
    }

    private byte[] httpRequest() throws IOException {
        return ("GET " + streamPath() + " HTTP/1.1\r\nHost: " + HOST
                + "\r\nConnection: close\r\n\r\n").getBytes("US-ASCII");
    }

    // ---- Path 1: system Ethernet socket ------------------------------------

    private void streamViaSocket(Network ethernet) throws IOException {
        setStatus("已偵測到系統乙太網路（192.168.3.x），連線眼鏡中…");
        Socket socket = new Socket();
        try {
            ethernet.bindSocket(socket);
            socket.connect(new InetSocketAddress(HOST, PORT), 5000);
            socket.setTcpNoDelay(true);
            socket.setSoTimeout(200);
            OutputStream out = socket.getOutputStream();
            out.write(httpRequest());
            out.flush();
            InputStream in = socket.getInputStream();
            StreamDecoder decoder = new StreamDecoder("系統乙太網路", useTs);
            byte[] chunk = new byte[64 * 1024];
            try {
                while (running) {
                    int n;
                    try {
                        n = in.read(chunk);
                    } catch (java.net.SocketTimeoutException e) {
                        String wd = decoder.checkWatchdog();
                        if (wd != null) throw new IOException(wd);
                        decoder.maybeUpdateStatus();
                        continue;
                    }
                    if (n < 0) throw new IOException("串流結束（眼鏡關閉或 USB 拔除）");
                    if (n == 0) continue;
                    decoder.feed(chunk, 0, n);
                }
            } finally {
                decoder.close();
            }
        } finally {
            try { socket.close(); } catch (IOException ignored) { }
        }
    }

    // ---- Path 2: app speaks CDC-NCM over the USB host API ------------------

    private static boolean isCx10(UsbDevice device) {
        return device.getVendorId() == CX10_VID
                && device.getProductId() == CX10_PID;
    }

    private UsbDevice findCx10(UsbManager manager) {
        for (UsbDevice device : manager.getDeviceList().values()) {
            if (isCx10(device)) return device;
        }
        return null;
    }

    private void requestUsbPermission(final UsbManager manager,
                                      final UsbDevice device) {
        long now = System.currentTimeMillis();
        if (now - lastPermissionRequestMs < 10000) return;
        lastPermissionRequestMs = now;
        runOnUiThread(new Runnable() {
            @Override public void run() {
                int flags = PendingIntent.FLAG_UPDATE_CURRENT;
                if (Build.VERSION.SDK_INT >= 31) {
                    // System fills in the device/grant extras.
                    flags |= PendingIntent.FLAG_MUTABLE;
                }
                PendingIntent intent = PendingIntent.getBroadcast(
                        MainActivity.this, 0,
                        new Intent(ACTION_USB_PERMISSION), flags);
                manager.requestPermission(device, intent);
            }
        });
    }

    private static synchronized int nextLocalPort() {
        int port = nextLocalPort;
        nextLocalPort = 40000 + (nextLocalPort - 40000 + 1) % 20000;
        return port;
    }

    /** Mask any stale frame without touching the codec surface. */
    private void showBlackOverlay(final boolean show) {
        runOnUiThread(new Runnable() {
            @Override public void run() {
                if (blackOverlay != null) {
                    blackOverlay.setVisibility(
                            show ? View.VISIBLE : View.GONE);
                }
            }
        });
    }

    private void streamViaUsbNcm() throws IOException {
        UsbManager manager = (UsbManager) getSystemService(Context.USB_SERVICE);
        if (manager == null) throw new IOException("此裝置無 USB host 服務");

        UsbDevice device = findCx10(manager);
        if (device == null) {
            StringBuilder seen = new StringBuilder();
            for (UsbDevice d : manager.getDeviceList().values()) {
                seen.append(String.format(Locale.US, " %04x:%04x",
                        d.getVendorId(), d.getProductId()));
            }
            throw new IOException("找不到 CX10 眼鏡（1d6b:0104）"
                    + (seen.length() > 0 ? "，目前 USB 裝置：" + seen : "，無 USB 裝置")
                    + "。檢查資料線、眼鏡開機、USB 角色");
        }

        if (!manager.hasPermission(device)) {
            if (permissionDenied) {
                throw new IOException("USB 權限被拒，按重新連線後在對話框點允許");
            }
            setStatus("找到 CX10 眼鏡，請求 USB 權限中…（對話框請點允許）");
            requestUsbPermission(manager, device);
            long deadline = System.currentTimeMillis() + 30000;
            while (running && !manager.hasPermission(device)) {
                if (permissionDenied) {
                    throw new IOException("USB 權限被拒，按重新連線後在對話框點允許");
                }
                if (System.currentTimeMillis() > deadline) {
                    throw new IOException("等待 USB 權限逾時");
                }
                try { Thread.sleep(200); } catch (InterruptedException ignored) { }
            }
            if (!running) return;
        }

        // Locate NCM control + data (alt setting 1) interfaces and
        // their bulk endpoints by class, not by fixed index.
        UsbInterface control = null;
        UsbInterface data = null;
        UsbInterface dataAlt0 = null;
        for (int i = 0; i < device.getInterfaceCount(); i++) {
            UsbInterface iface = device.getInterface(i);
            if (iface.getInterfaceClass() == UsbConstants.USB_CLASS_COMM
                    && iface.getInterfaceSubclass() == 0x0d) { // CDC-NCM
                control = iface;
            } else if (iface.getInterfaceClass() == UsbConstants.USB_CLASS_CDC_DATA) {
                if (iface.getAlternateSetting() == 1) {
                    if (data == null) data = iface;
                } else if (iface.getAlternateSetting() == 0) {
                    if (dataAlt0 == null) dataAlt0 = iface;
                }
            }
        }
        if (data != null) {
            dataAlt0 = null;
            for (int i = 0; i < device.getInterfaceCount(); i++) {
                UsbInterface iface = device.getInterface(i);
                if (iface.getId() == data.getId()
                        && iface.getAlternateSetting() == 0) {
                    dataAlt0 = iface;
                    break;
                }
            }
        }
        if (control == null || data == null) {
            throw new IOException("CX10 介面不完整：control=" + (control != null)
                    + " dataAlt1=" + (data != null));
        }
        UsbEndpoint epIn = null;
        UsbEndpoint epOut = null;
        for (int i = 0; i < data.getEndpointCount(); i++) {
            UsbEndpoint ep = data.getEndpoint(i);
            if (ep.getType() != UsbConstants.USB_ENDPOINT_XFER_BULK) continue;
            if (ep.getDirection() == UsbConstants.USB_DIR_IN) epIn = ep;
            else epOut = ep;
        }
        if (epIn == null || epOut == null) {
            throw new IOException("CX10 NCM bulk endpoint 不完整");
        }

        UsbDeviceConnection conn = manager.openDevice(device);
        if (conn == null) throw new IOException("openDevice 失敗（權限或裝置忙碌）");
        boolean claimedControl = false;
        boolean claimedData = false;
        TcpClient tcp = null;
        StreamDecoder decoder = null;
        try {
            // Force claim detaches a kernel driver if one bound the
            // interface without creating a usable network.
            claimedControl = conn.claimInterface(control, true);
            claimedData = conn.claimInterface(data, true);
            if (!claimedData) {
                throw new IOException("claim NCM data 介面失敗（kernel driver 佔用？）");
            }
            if (!conn.setInterface(data)) {
                throw new IOException("切換 NCM data alt setting 1 失敗");
            }
            String ntbInfo = ncmControlSetup(conn, control.getId());
            statNet = "USB NCM 直連 192.168.3.210" + ntbInfo;
            setStatus("NCM 介面已啟用，ARP/TCP 連線眼鏡中…\n" + statNet);

            decoder = new StreamDecoder("USB NCM", useTs);
            final StreamDecoder dec = decoder;
            final UsbDeviceConnection usbConn = conn;
            final UsbEndpoint outEp = epOut;
            final int[] ntbSeq = {0};
            tcp = new TcpClient(new TcpClient.Sender() {
                @Override public void sendFrame(byte[] ethFrame) throws IOException {
                    byte[] ntb = Ncm.buildNtb(ethFrame, ntbSeq[0]++);
                    int sent = usbConn.bulkTransfer(outEp, ntb, ntb.length, 1000);
                    if (sent < 0) {
                        throw new IOException("USB bulk OUT 失敗（拔線？）");
                    }
                }
            }, new TcpClient.Listener() {
                @Override public void onPayload(byte[] d, int off, int len)
                        throws IOException {
                    dec.feed(d, off, len);
                }
                @Override public void onEstablished() {
                    setStatus("TCP 已連上眼鏡，等待串流/keyframe…"
                            + "（天空端要有畫面、USB 直播 ON）");
                }
            }, OUR_MAC, OUR_IP, GOGGLES_IP, PORT, nextLocalPort(), GOGGLES_MAC,
                    (int) (System.nanoTime() & 0x3fffffff));
            tcp.setRequest(httpRequest());
            tcp.start(System.currentTimeMillis());

            byte[] buf = new byte[32768];
            List<byte[]> frames = new ArrayList<>();
            long ntbErrors = 0;
            long lastStatusMs = 0;
            while (running && !tcp.isClosed()) {
                int n = conn.bulkTransfer(epIn, buf, buf.length, 100);
                long now = System.currentTimeMillis();
                if (n > 0) {
                    frames.clear();
                    int count = Ncm.parseNtb(buf, n, frames);
                    if (count < 0) {
                        ntbErrors++;
                    } else {
                        for (byte[] frame : frames) {
                            tcp.onFrame(frame, frame.length, now);
                        }
                    }
                } else if (n < 0) {
                    // Timeout (normal, drives timers) or disconnect.
                    if (findCx10(manager) == null) {
                        throw new IOException("USB 已拔除");
                    }
                }
                tcp.tick(now);
                if (now - lastStatusMs >= 500) {
                    lastStatusMs = now;
                    String wd = decoder.checkWatchdog();
                    if (wd != null) throw new IOException(wd);
                    if (decoder.isStreaming()) {
                        decoder.maybeUpdateStatus(true);
                    } else if (!tcp.isEstablished()) {
                        setStatus("NCM 連線中：" + tcp.stateName()
                                + (tcp.arpResolved() ? "（ARP 已回應）" : "（等 ARP）")
                                + " port=" + tcp.localPort()
                                + " synRetry=" + tcp.synRetries()
                                + " rx=" + tcp.rxFrames
                                + "\n" + statNet
                                + (ntbErrors > 0 ? "\nNTB 解析錯誤 " + ntbErrors : ""));
                    } else {
                        setStatus("TCP 已連上，等待串流/keyframe…"
                                + "（天空端要有畫面、USB 直播 ON）\n" + statNet);
                    }
                }
            }
            if (tcp.isClosed() && running) {
                throw new IOException(tcp.closeReason
                        + "（NTB 錯誤 " + ntbErrors + "）");
            }
        } finally {
            if (tcp != null) tcp.close(System.currentTimeMillis());
            if (decoder != null) decoder.close();
            // Reset NCM (alt 0) so the next session/replug starts
            // from a clean sequence state, then release.
            try {
                if (dataAlt0 != null && claimedData) conn.setInterface(dataAlt0);
            } catch (Exception ignored) { }
            try {
                if (claimedData) conn.releaseInterface(data);
            } catch (Exception ignored) { }
            try {
                if (claimedControl) conn.releaseInterface(control);
            } catch (Exception ignored) { }
            conn.close();
        }
    }

    /**
     * CDC-NCM class requests on the control interface. Each is
     * best-effort with the outcome recorded for diagnosis: the
     * Linux f_ncm gadget defaults (NTB16, no CRC, 16 KiB) already
     * match what we speak, so a failed request is information,
     * not automatically fatal. Returns a short status suffix.
     */
    private String ncmControlSetup(UsbDeviceConnection conn, int controlId) {
        StringBuilder info = new StringBuilder();
        byte[] params = new byte[28];
        int r = conn.controlTransfer(0xa1, 0x80, 0, controlId,
                params, params.length, 1000); // GET_NTB_PARAMETERS
        if (r >= 20) {
            // ntb_parameters: wLength, bmFormats, dwNtbInMaxSize@4,
            // wNdpInDivisor/Remainder/Alignment, reserved u16,
            // dwNtbOutMaxSize@16. (v4 read @14 and showed the
            // reserved+low-half as 1073741824.)
            int inMax = le32(params, 4);
            int outMax = le32(params, 16);
            info.append(" NTB in/out=").append(inMax).append('/').append(outMax);
        } else {
            info.append(" GET_NTB_PARAMETERS=").append(r);
        }
        // SET_NTB_FORMAT 0 = NTB16, SET_CRC_MODE 0 = no CRC.
        conn.controlTransfer(0x21, 0x84, 0, controlId, new byte[0], 0, 1000);
        conn.controlTransfer(0x21, 0x8a, 0, controlId, new byte[0], 0, 1000);
        // SET_ETHERNET_PACKET_FILTER: directed|broadcast|multicast|all-multicast.
        conn.controlTransfer(0x21, 0x43, 0x000f, controlId, new byte[0], 0, 1000);
        // SET_NTB_INPUT_SIZE 16384: largest NTB the gadget may send us.
        byte[] size = new byte[4];
        Ncm.putLe16(size, 0, 16384 & 0xffff);
        Ncm.putLe16(size, 2, 16384 >> 16);
        conn.controlTransfer(0x21, 0x86, 0, controlId, size, 4, 1000);
        return info.toString();
    }

    private static int le32(byte[] b, int off) {
        return (b[off] & 0xff) | ((b[off + 1] & 0xff) << 8)
                | ((b[off + 2] & 0xff) << 16) | ((b[off + 3] & 0xff) << 24);
    }

    // ---- Shared HTTP + Annex-B decode ---------------------------------------

    /**
     * Incremental HTTP response + stream decoder shared by the
     * socket and USB-NCM paths. Header bytes accumulate until
     * CRLFCRLF; the rest feeds the TS demuxer (r83+, video Annex-B
     * + audio ADTS) or, in fallback mode, the Annex-B parser
     * directly (video only).
     */
    private class StreamDecoder {
        private final String pathLabel;
        private final boolean tsMode;
        private final ByteArrayOutputStream headerBuf = new ByteArrayOutputStream();
        private volatile boolean headerDone;
        // v9: receive/decode decoupling. v8 decoded on the receive
        // thread, so a busy decoder (feedCodec waits up to 8 ms per
        // AU, 120 AU/s) stalled USB reads and TCP ACKs; the goggles
        // then sent in bursts and dropped to a keyframe, seen as
        // occasional stutter, worse while recording (goggles CPU /
        // pool pressure makes bursts bigger). The receive thread now
        // only enqueues copies; a decoder thread demuxes/feeds/drains.
        private static final int QUEUE_MAX_BYTES = 1536 * 1024;
        private final ArrayDeque<byte[]> chunkQueue = new ArrayDeque<>();
        private long chunkQueueBytes;
        private volatile boolean queueOverflow;
        private volatile String fatalReason;
        private volatile boolean decoderRunning = true;
        private Thread decoderThread;
        private final LoadShedder shedder = new LoadShedder();
        private final AnnexBParser parser;
        private final TSDemuxer demuxer;
        private final AdtsParser adtsParser;
        private final long startMs = System.currentTimeMillis();
        private long lastUiMs;
        // Bounded wait-for-keyframe after a dropped AU: reconnect
        // (fresh keyframe from the goggles) instead of freezing.
        private boolean everFedVideo;
        private long waitingSinceMs;
        private long droppedWhileWaiting;
        private boolean reconnectForKeyframe;
        private volatile long headerDoneMs;
        private String watchdogReason;
        // TS PTS (v13): video PES PTS queue aligned to access
        // units, 33-bit unwrap shared with HUD PTS so both land on
        // one microsecond timeline.
        private final ArrayDeque<Long> videoPtsQueue = new ArrayDeque<>();
        private final ArrayDeque<Long> audioPtsQueue = new ArrayDeque<>();
        private long lastAudioRawPtsUs = -1;
        private long lastRawPts90 = -1;
        private long ptsWrapOffset90;
        private long lastVideoPtsUs;

        StreamDecoder(String pathLabel, boolean tsMode) {
            this.pathLabel = pathLabel;
            this.tsMode = tsMode;
            statBytes = 0; statAus = 0; statRendered = 0; statDecoded = 0; statDropped = 0;
            statFed = 0; statShed = 0; statQueuePeak = 0;
            statOutput = 0; statMaxTid = 0;
            statFeedWaitMaxMs = 0;
            lastFrameProgressMs = 0; lastDataMs = 0;
            statAudioFrames = 0; statAudioDropped = 0;
            statAudioPcmBytes = 0;
            statAudio = tsMode ? "等音訊幀" : "無聲（眼鏡需 r83+，按重新連線重試）";
            statVideoState = "等 keyframe";
            clearHudState();
            if (!tsMode) statHud = "無 HUD（裸串流，眼鏡需 r113+）";
            waitingKeyframe = true;
            parser = new AnnexBParser(new AnnexBParser.Listener() {
                @Override
                public void onParameterSets(byte[] vps, byte[] sps, byte[] pps) {
                    // Recorder dimensions straight from the SPS:
                    // waiting for decoder output format could miss
                    // the first keyframe (long GOP).
                    int[] dims = HevcSps.dimensions(sps);
                    if (dims != null) {
                        videoWidth = dims[0];
                        videoHeight = dims[1];
                    }
                    byte[] all = new byte[vps.length + sps.length + pps.length];
                    System.arraycopy(vps, 0, all, 0, vps.length);
                    System.arraycopy(sps, 0, all, vps.length, sps.length);
                    System.arraycopy(pps, 0, all, vps.length + sps.length, pps.length);
                    if (!java.util.Arrays.equals(csd, all)) {
                        csd = all;
                        restartCodec();
                    }
                }

                @Override
                public void onAccessUnit(byte[] data, boolean keyframe,
                                         int temporalId) {
                    statAus++;
                    long ptsUs = -1;
                    if (tsMode) {
                        Long queued = videoPtsQueue.poll();
                        if (queued != null) {
                            ptsUs = queued;
                        } else if (lastVideoPtsUs > 0) {
                            // Parser/demuxer misalignment guard: keep
                            // the timeline monotonic instead of
                            // jumping to nanoTime and breaking HUD
                            // scheduling.
                            ptsUs = lastVideoPtsUs + 8333;
                        } else {
                            ptsUs = 1000000;
                        }
                        lastVideoPtsUs = ptsUs;
                    }
                    if (temporalId > statMaxTid) {
                        statMaxTid = temporalId;
                    }
                    // v18 recording captures the displayed
                    // picture + HUD (Mp4Recorder.FrameSource);
                    // raw access units are no longer recorded,
                    // so nothing here waits for a keyframe.
                    // Load shedding: temporal layers above the
                    // base can be dropped without breaking the
                    // base reference chain. LoadShedder latches
                    // the ceiling until the next keyframe (Dot
                    // v11). On the Pad 5 v11 video shed stayed 0
                    // with the queue past 1.2 MB: this encoder
                    // marks everything tid 0, so v12's actual
                    // fix is pipeline throughput + render shed.
                    if (!waitingKeyframe && shedder.shouldShed(
                            temporalId, keyframe, statQueueBytes)) {
                        statShed++;
                        return;
                    }
                    if (waitingKeyframe && !keyframe) {
                        statDropped++;
                        droppedWhileWaiting++;
                        statVideoState = "等 keyframe（已丟棄 "
                                + droppedWhileWaiting + " 幀）";
                        if (everFedVideo && waitingSinceMs > 0
                                && System.currentTimeMillis()
                                        - waitingSinceMs > 4000) {
                            // GOP too long to wait out: reconnecting
                            // makes the goggles start the new viewer
                            // on a fresh keyframe.
                            reconnectForKeyframe = true;
                        }
                        return;
                    }
                    if (feedCodec(data, keyframe, ptsUs)) {
                        everFedVideo = true;
                        if (keyframe) {
                            waitingKeyframe = false;
                            waitingSinceMs = 0;
                            droppedWhileWaiting = 0;
                        }
                        statVideoState = "直播中";
                    } else {
                        // Dropped AU: dependent frames would glitch,
                        // wait for the next keyframe (Dot review),
                        // but only bounded (see above).
                        if (!waitingKeyframe) {
                            waitingSinceMs = System.currentTimeMillis();
                            droppedWhileWaiting = 0;
                        }
                        waitingKeyframe = true;
                        statVideoState = "解碼器忙碌丟幀，等 keyframe";
                    }
                }
            });
            adtsParser = new AdtsParser(new AdtsParser.Listener() {
                @Override
                public void onAudioFrame(byte[] data, int sampleRate,
                                         int channels, byte[] csd0) {
                    // Recording PTS from the TS audio PES queue;
                    // extra frames in one PES step by frame
                    // duration (1024 samples).
                    Long queued = audioPtsQueue.poll();
                    long rawPtsUs;
                    if (queued != null) {
                        rawPtsUs = queued;
                    } else if (lastAudioRawPtsUs >= 0) {
                        rawPtsUs = lastAudioRawPtsUs
                                + 1024000000L / sampleRate;
                    } else {
                        rawPtsUs = System.nanoTime() / 1000;
                    }
                    lastAudioRawPtsUs = rawPtsUs;
                    feedAudio(data, sampleRate, channels, csd0, rawPtsUs);
                }
            });
            demuxer = new TSDemuxer(new TSDemuxer.Listener() {
                @Override
                public void onVideoData(byte[] data, int off, int len) {
                    parser.feed(data, off, len);
                }
                @Override
                public void onAudioData(byte[] data, int off, int len) {
                    adtsParser.feed(data, off, len);
                }
                @Override
                public void onVideoPts(long pts90) {
                    videoPtsQueue.add(unwrapPts90(pts90));
                    while (videoPtsQueue.size() > 240) {
                        videoPtsQueue.poll();
                    }
                }
                @Override
                public void onAudioPts(long pts90) {
                    audioPtsQueue.add(unwrapPts90(pts90));
                    while (audioPtsQueue.size() > 64) {
                        audioPtsQueue.poll();
                    }
                }
                @Override
                public void onHudData(byte[] data, long pts90) {
                    queueHudPacket(data,
                            pts90 >= 0 ? unwrapPts90(pts90) : -1);
                }
            });
            statQueueBytes = 0;
            statQueueOverflow = 0;
            decoderThread = new Thread(new Runnable() {
                @Override public void run() { decoderLoop(); }
            }, "cx10-decoder");
            decoderThread.start();
        }

        /** 33-bit 90 kHz PTS -> microseconds, unwrapped in stream
         *  order (video and HUD share the state). */
        private long unwrapPts90(long raw90) {
            if (lastRawPts90 >= 0
                    && raw90 < lastRawPts90 - (1L << 32)) {
                ptsWrapOffset90 += 1L << 33;
            }
            lastRawPts90 = raw90;
            return (raw90 + ptsWrapOffset90) * 100 / 9;
        }

        /** Decoder thread: demux, feed codec, drain output/audio. */
        private void decoderLoop() {
            Process.setThreadPriority(
                    Process.THREAD_PRIORITY_URGENT_DISPLAY);
            while (decoderRunning) {
                // Batch queued chunks (v12): TCP payloads arrive
                // in ~1460 B pieces; processing/draining per
                // chunk meant ~460 drainOutput+drainAudioOutput
                // binder rounds per second on this thread.
                java.util.List<byte[]> batch =
                        new java.util.ArrayList<>();
                synchronized (chunkQueue) {
                    if (chunkQueue.isEmpty() && !queueOverflow) {
                        try { chunkQueue.wait(5); }
                        catch (InterruptedException ignored) { }
                    }
                    if (queueOverflow) {
                        queueOverflow = false;
                        chunkQueue.clear();
                        chunkQueueBytes = 0;
                        statQueueBytes = 0;
                        // v11: overflow means decode fell ~2 s
                        // behind; the queued picture is stale and
                        // the GOP can be long, so reconnect at
                        // once -- the goggles start a new viewer
                        // on a fresh keyframe -- instead of
                        // freezing through the wait (v10 loop:
                        // smooth, laggier, disconnect, repeat).
                        if (fatalReason == null) {
                            double secs = Math.max(0.5,
                                    (System.currentTimeMillis()
                                            - startMs) / 1000.0);
                            fatalReason = "接收佇列溢位（解碼跟不上 AU "
                                    + Math.round(statAus / secs)
                                    + "fps，峰值 "
                                    + (statQueuePeak / 1024)
                                    + "KB 捨層 " + statShed
                                    + " tid峰值 " + statMaxTid
                                    + "），自動重連取新 keyframe";
                        }
                    }
                    long batchBytes = 0;
                    while (!chunkQueue.isEmpty()
                            && batchBytes < 64 * 1024) {
                        byte[] c = chunkQueue.poll();
                        batch.add(c);
                        batchBytes += c.length;
                        chunkQueueBytes -= c.length;
                    }
                    statQueueBytes = chunkQueueBytes;
                }
                for (byte[] chunk : batch) {
                    try {
                        processChunk(chunk, 0, chunk.length);
                    } catch (IOException e) {
                        if (fatalReason == null) {
                            fatalReason = e.getMessage();
                        }
                        break;
                    }
                }
                drainOutputThrottled();
                drainAudioThrottled();
            }
        }

        private void feedPayload(byte[] data, int off, int len) {
            if (tsMode) {
                demuxer.feed(data, off, len);
            } else {
                parser.feed(data, off, len);
            }
        }

        boolean isStreaming() {
            return headerDone;
        }

        /** Receive thread: enqueue only, never decode here (v9). */
        void feed(byte[] data, int off, int len) throws IOException {
            if (fatalReason != null) throw new IOException(fatalReason);
            byte[] copy = new byte[len];
            System.arraycopy(data, off, copy, 0, len);
            synchronized (chunkQueue) {
                if (chunkQueueBytes + len > QUEUE_MAX_BYTES) {
                    // Decoder >1.5 MB behind (~1-2 s of stream):
                    // the queued picture is stale; drop this chunk
                    // and let the decoder thread resync, rather than
                    // blocking USB reads / TCP ACKs.
                    queueOverflow = true;
                    statQueueOverflow++;
                } else {
                    chunkQueue.add(copy);
                    chunkQueueBytes += len;
                    statQueueBytes = chunkQueueBytes;
                    if (chunkQueueBytes > statQueuePeak) {
                        statQueuePeak = chunkQueueBytes;
                    }
                }
                chunkQueue.notify();
            }
        }

        private void processChunk(byte[] data, int off, int len)
                throws IOException {
            lastDataMs = System.currentTimeMillis();
            if (!headerDone) {
                int i = off;
                int end = off + len;
                while (i < end && !headerDone) {
                    headerBuf.write(data[i++]);
                    if (headerEndsWithCrlfCrlf()) {
                        finishHeaders();
                    } else if (headerBuf.size() > 8192) {
                        throw new IOException("HTTP header 太大");
                    }
                }
                if (i < end) {
                    statBytes += end - i;
                    feedPayload(data, i, end - i);
                }
            } else {
                statBytes += len;
                feedPayload(data, off, len);
            }
            if (reconnectForKeyframe) {
                reconnectForKeyframe = false;
                throw new IOException("影像丟幀後等不到 keyframe，"
                        + "自動重連取新 keyframe（聲音不受影響判讀）");
            }
            maybeUpdateStatus();
        }

        private boolean headerEndsWithCrlfCrlf() {
            byte[] h = headerBuf.toByteArray();
            int n = h.length;
            return n >= 4 && h[n - 4] == '\r' && h[n - 3] == '\n'
                    && h[n - 2] == '\r' && h[n - 1] == '\n';
        }

        private void finishHeaders() throws IOException {
            String first = headerBuf.toString().split("\r\n")[0];
            String[] parts = first.split(" ");
            int status = -1;
            if (parts.length >= 2) {
                try { status = Integer.parseInt(parts[1]); }
                catch (NumberFormatException ignored) { }
            }
            if (status == 503) {
                throw new IOException("HTTP 503：單一 viewer 被佔，先關 PC 播放器/VLC 分頁");
            }
            if (status == 404 && tsMode) {
                // Pre-r83 firmware has no /stream.ts: fall back to
                // video-only instead of failing the whole viewer,
                // but retry TS after 30 s (firmware may have been
                // updated, or the 404 was transient).
                useTs = false;
                tsRetryAfterMs = System.currentTimeMillis() + 30000;
                throw new IOException("眼鏡無 /stream.ts（聲音需 r83+），"
                        + "自動改連 /stream.h265 無聲畫面");
            }
            if (status != 200) {
                throw new IOException("HTTP 回應異常：" + first);
            }
            headerDone = true;
            headerDoneMs = System.currentTimeMillis();
            setStatus("已連上串流（" + pathLabel + "），等待 keyframe…"
                    + "（天空端要有畫面）");
        }

        /**
         * Distinct first-frame blockers, checked by both receive
         * loops. Returns a reconnect reason or null. A silent black
         * screen (v5 report) must say which stage stalled: TCP/HTTP
         * done but no bytes, bytes but no AU, or AU fed to the
         * decoder with no rendered frame coming out.
         */
        String checkWatchdog() {
            if (fatalReason != null) return fatalReason;
            if (watchdogReason != null) return watchdogReason;
            if (!headerDone) return null;
            if (statRendered > 0) {
                // Picture is up. If a TS session delivers no audio
                // packets at all, the goggles may not have started
                // the microphone (cmd43) for this viewer, e.g. it
                // connected before the air unit linked. Reconnect
                // at most twice to retrigger it; after that stay
                // connected and let the status line say so (Lite
                // has no microphone and must not loop forever).
                if (tsMode && demuxer.audioPackets == 0
                        && System.currentTimeMillis() - headerDoneMs > 8000
                        && audioReconnects < 2) {
                    audioReconnects++;
                    watchdogReason = "影像正常但眼鏡未送音訊封包，"
                            + "自動重連重觸發麥克風請求（第 "
                            + audioReconnects + "/2 次）";
                    return watchdogReason;
                }
                if (demuxer.audioPackets > 0) audioReconnects = 0;
                // Picture was up but no decoded frame has come out
                // for 4 s while data still flows (v9: first frame
                // then drops): reconnect for a fresh keyframe
                // instead of freezing with sound playing. The
                // waiting-keyframe path normally fires first;
                // this covers a codec that silently stops output.
                long nowMs = System.currentTimeMillis();
                if (lastFrameProgressMs > 0
                        && nowMs - lastFrameProgressMs > 4000
                        && nowMs - lastDataMs < 2000) {
                    watchdogReason = "畫面停滯 4 秒（AU=" + statAus
                            + " 餵入=" + statFed + " 丟棄=" + statDropped
                            + " 佇列=" + (statQueueBytes / 1024)
                            + "KB），自動重連取新 keyframe";
                    return watchdogReason;
                }
                return null;
            }
            long now = System.currentTimeMillis();
            if (now - headerDoneMs < 5000) return null;
            if (statBytes == 0) {
                watchdogReason = "已連上但 5 秒無串流資料"
                        + "（天空端未連線或 USB 直播未 ON），自動重連";
            } else if (statAus == 0) {
                watchdogReason = "有資料但 5 秒無影像 AU"
                        + "（解封裝/參數集異常），自動重連";
            } else {
                watchdogReason = "有 AU 但解碼器 5 秒無顯示幀"
                        + "（AU=" + statAus + " 丟棄=" + statDropped
                        + "），自動重連重建解碼器";
            }
            return watchdogReason;
        }

        void maybeUpdateStatus() {
            maybeUpdateStatus(false);
        }

        void maybeUpdateStatus(boolean force) {
            if (!headerDone) return;
            long now = System.currentTimeMillis();
            if (!force && now - lastUiMs < 500) return;
            lastUiMs = now;
            double secs = Math.max(0.5, (now - startMs) / 1000.0);
            String audioDiag;
            if (!tsMode) {
                audioDiag = statAudio;
            } else if (demuxer.audioPackets == 0) {
                audioDiag = headerDone && now - headerDoneMs > 5000
                        ? "眼鏡未送音訊封包（Lite無麥克風／天空端未連／"
                                + "韌體需r83+）"
                        : "等音訊封包";
            } else if (adtsParser.frames == 0) {
                audioDiag = "有音訊封包但無ADTS幀（解封裝異常）";
            } else if (statAudioPcmBytes == 0) {
                audioDiag = "AAC已餵但無PCM輸出（解碼器異常）";
            } else {
                audioDiag = statAudio + " PCM "
                        + (statAudioPcmBytes / 1024) + "KB";
            }
            setStatus(String.format(Locale.US,
                    "%s %s  %s  session=%d\n%.1f Mbps  AU %.0f fps  餵入 %d  輸出 %.0f fps  顯示 %.0f fps  丟棄 %d  佇列 %dKB  峰值 %dKB  捨層 %d  tid峰值 %d  等待峰值 %dms  溢位 %d"
                            + "\n聲音 %s  音訊封包 %d  音訊幀 %d  音訊丟棄 %d"
                            + "\nHUD %s  HUD封包 %d  HUD錯誤 %d"
                            + "\n錄影 %s"
                            + "\n上次錯誤：%s",
                    statVideoState, statSize, statNet, sessionCount,
                    statBytes * 8.0 / secs / 1e6,
                    statAus / secs, statFed, statOutput / secs,
                    statRendered / secs, statDropped,
                    statQueueBytes / 1024, statQueuePeak / 1024,
                    statShed, statMaxTid,
                    statFeedWaitMaxMs, statQueueOverflow,
                    audioDiag, demuxer.audioPackets,
                    statAudioFrames, statAudioDropped,
                    statHud, statHudPackets, statHudErrors,
                    recorder != null && recorder.isRecording()
                            ? statRecord + " " + (recorder.durationMs() / 1000)
                                    + "s " + (recorder.bytesWritten() / 1024)
                                    + "KB 幀" + recorder.framesEncoded()
                                    + " 擷取失敗"
                                    + (recorder.captureFailures()
                                            + recordCaptureFailures)
                            : statRecord,
                    lastError));
        }

        void close() {
            decoderRunning = false;
            synchronized (chunkQueue) { chunkQueue.notify(); }
            if (decoderThread != null
                    && decoderThread != Thread.currentThread()) {
                try { decoderThread.join(2000); }
                catch (InterruptedException ignored) { }
            }
            releaseCodec();
            // Keep the AAC decoder + AudioTrack across sessions:
            // keyframe/watchdog reconnects must not restart audio
            // every time (v6: picture normal, audio never came
            // in). Flush stale PCM so sound resyncs to live.
            if (audioTrack != null) {
                try { audioTrack.flush(); } catch (Exception ignored) { }
            }
            csd = null;
        }
    }

    // ---- Codec ---------------------------------------------------------------

    private MediaCodec codec;
    private boolean codecStarted;
    private byte[] csd;
    private volatile boolean waitingKeyframe = true;

    private void restartCodec() {
        releaseCodec();
        waitingKeyframe = true;
        if (surface == null || csd == null) return;
        try {
            codec = MediaCodec.createDecoderByType(MediaFormat.MIMETYPE_VIDEO_HEVC);
            MediaFormat format = MediaFormat.createVideoFormat(
                    MediaFormat.MIMETYPE_VIDEO_HEVC, 1920, 1080);
            format.setByteBuffer("csd-0", ByteBuffer.wrap(csd));
            if (Build.VERSION.SDK_INT >= 30) {
                format.setInteger(MediaFormat.KEY_LOW_LATENCY, 1);
            }
            if (Build.VERSION.SDK_INT >= 23) {
                format.setInteger(MediaFormat.KEY_PRIORITY, 0); // realtime
                format.setFloat(MediaFormat.KEY_OPERATING_RATE, 120f);
            }
            codec.configure(format, surface, null, 0);
            codec.start();
            codecStarted = true;
        } catch (Exception e) {
            setStatus("解碼器啟動失敗：" + describe(e)
                    + "\n此機可能不支援 HEVC 硬解或該解析度。");
            releaseCodec();
        }
    }

    private void releaseCodec() {
        if (codec != null) {
            try { if (codecStarted) codec.stop(); } catch (Exception ignored) { }
            try { codec.release(); } catch (Exception ignored) { }
            codec = null;
            codecStarted = false;
        }
    }

    /** Returns true if the access unit was queued to the decoder. */
    private boolean feedCodec(byte[] data, boolean keyframe, long ptsUs) {
        if (codec == null || !codecStarted) {
            statDropped++;
            return false;
        }
        try {
            // Recycle output first: within one receive chunk many
            // AUs are fed before the outer loop drains, and held
            // output buffers starve the input queue. Then wait
            // briefly for an input buffer instead of dropping on
            // a zero timeout, which used to freeze the picture
            // until the next (possibly distant) keyframe.
            // v10: wait properly. This runs on the decoder
            // thread and the receive queue absorbs bursts, so
            // blocking here paces feeding to the codec instead
            // of dropping an AU (which then waits for a distant
            // keyframe while sound keeps playing: v9 first
            // frame then drops). Drain output between slices so
            // rendered frames keep flowing while waiting.
            long waitStart = System.currentTimeMillis();
            long waitDeadline = waitStart + (keyframe ? 200 : 120);
            int idx = -1;
            while (true) {
                drainOutputThrottled();
                // 4 ms slices (v12): v11's 1 ms slice plus a
                // drain per slice was ~1000 binder rounds/s
                // while waiting, competing with the codec
                // service threads this wait is blocked on.
                idx = codec.dequeueInputBuffer(4000);
                if (idx >= 0
                        || System.currentTimeMillis() >= waitDeadline) {
                    break;
                }
            }
            long waited = System.currentTimeMillis() - waitStart;
            if (waited > statFeedWaitMaxMs) statFeedWaitMaxMs = waited;
            if (idx < 0) {
                // Decoder busy: drop rather than queue latency.
                statDropped++;
                return false;
            }
            ByteBuffer buf = codec.getInputBuffer(idx);
            if (buf == null || data.length > buf.capacity()) {
                codec.queueInputBuffer(idx, 0, 0, 0, 0);
                statDropped++;
                return false;
            }
            buf.clear();
            buf.put(data);
            // TS mode stamps the stream PTS (v13) so output PTS can
            // schedule HUD; raw fallback keeps arrival time.
            long stampUs = ptsUs >= 0 ? ptsUs : System.nanoTime() / 1000;
            codec.queueInputBuffer(idx, 0, data.length, stampUs,
                    keyframe ? MediaCodec.BUFFER_FLAG_KEY_FRAME : 0);
            statFed++;
            return true;
        } catch (Exception e) {
            statDropped++;
            return false;
        }
    }

    private long lastDrainMs;
    private long lastAudioDrainMs;

    /** Output drain at most every 4 ms (v12, see class comment). */
    private void drainOutputThrottled() {
        long now = System.currentTimeMillis();
        if (now - lastDrainMs < 4) return;
        lastDrainMs = now;
        drainOutput();
    }

    /** Audio drain at most every 50 ms from the decoder loop;
     *  feedAudio still drains directly per AAC frame. */
    private void drainAudioThrottled() {
        long now = System.currentTimeMillis();
        if (now - lastAudioDrainMs < 50) return;
        lastAudioDrainMs = now;
        drainAudioOutput();
    }

    private void drainOutput() {
        if (codec == null || !codecStarted) return;
        try {
            MediaCodec.BufferInfo info = new MediaCodec.BufferInfo();
            int latest = -1;
            long latestPtsUs = -1;
            while (true) {
                int idx = codec.dequeueOutputBuffer(info, 0);
                if (idx == MediaCodec.INFO_OUTPUT_FORMAT_CHANGED) {
                    MediaFormat f = codec.getOutputFormat();
                    if (f.containsKey(MediaFormat.KEY_WIDTH)) {
                        final int vw = f.getInteger(MediaFormat.KEY_WIDTH);
                        final int vh = f.getInteger(MediaFormat.KEY_HEIGHT);
                        statSize = vw + "x" + vh;
                        videoWidth = vw;
                        videoHeight = vh;
                        runOnUiThread(new Runnable() {
                            @Override public void run() { fitSurface(vw, vh); }
                        });
                    }
                    continue;
                }
                if (idx < 0) break;
                statOutput++;
                latestPtsUs = info.presentationTimeUs;
                if (latest >= 0) {
                    codec.releaseOutputBuffer(latest, false); // superseded
                    statDropped++;
                }
                latest = idx;
            }
            if (latest >= 0) {
                lastFrameProgressMs = System.currentTimeMillis();
                // Render at most every 18 ms (v11): the panel is
                // 60 Hz, and the old 16 ms cap is 62.5 fps, so the
                // SurfaceView buffer queue slowly filled until
                // codec output stalled and the receive queue grew
                // to overflow. 18 ms stays under panel rate.
                // Intermediate frames are released unrendered;
                // decoding (reference chain) continues.
                // v12 render shed: while the receive queue is
                // deep (tid-0 stream, nothing else can shed),
                // render less often so surface composition stops
                // competing with decode catch-up. Reference-safe:
                // frames are still decoded, just not presented.
                long renderIntervalMs = statQueueBytes > 512 * 1024
                        ? 100
                        : statQueueBytes > 256 * 1024 ? 33 : 18;
                long nowMs = System.currentTimeMillis();
                if (nowMs - lastRenderMs < renderIntervalMs) {
                    codec.releaseOutputBuffer(latest, false);
                    statDecoded++;
                    return;
                }
                lastRenderMs = nowMs;
                codec.releaseOutputBuffer(latest, true);
                if (latestPtsUs >= 0) renderedPtsUs = latestPtsUs;
                if (statRendered == 0) showBlackOverlay(false);
                everRendered = true;
                statRendered++;
            }
        } catch (Exception ignored) {
            // Codec may be restarting; next AU recreates state.
        }
    }

    // ---- Audio codec (AAC -> PCM -> AudioTrack) ---------------------------

    private MediaCodec audioCodec;
    private boolean audioCodecStarted;
    private AudioTrack audioTrack;
    private int audioSampleRate;
    private int audioChannels;
    private byte[] audioCsd;
    private long audioFrameIndex;

    private void restartAudioCodec(int sampleRate, int channels, byte[] csd0) {
        releaseAudioCodec();
        try {
            audioCodec = MediaCodec.createDecoderByType(
                    MediaFormat.MIMETYPE_AUDIO_AAC);
            MediaFormat format = MediaFormat.createAudioFormat(
                    MediaFormat.MIMETYPE_AUDIO_AAC, sampleRate, channels);
            format.setByteBuffer("csd-0", ByteBuffer.wrap(csd0));
            format.setInteger(MediaFormat.KEY_AAC_PROFILE, 2); // AAC-LC
            if (Build.VERSION.SDK_INT >= 30) {
                format.setInteger(MediaFormat.KEY_LOW_LATENCY, 1);
            }
            audioCodec.configure(format, null, null, 0);
            audioCodec.start();
            audioCodecStarted = true;
            audioSampleRate = sampleRate;
            audioChannels = channels;
            audioCsd = csd0.clone();
            audioFrameIndex = 0;
            startAudioTrack(sampleRate, channels);
            statAudio = sampleRate + "Hz " + channels + "ch";
        } catch (Exception e) {
            statAudio = "AAC 解碼器啟動失敗：" + describe(e);
            releaseAudioCodec();
        }
    }

    private void startAudioTrack(int sampleRate, int channels) {
        if (audioTrack != null) {
            try { audioTrack.stop(); } catch (Exception ignored) { }
            audioTrack.release();
            audioTrack = null;
        }
        int channelMask = channels == 2
                ? AudioFormat.CHANNEL_OUT_STEREO
                : AudioFormat.CHANNEL_OUT_MONO;
        int minBuffer = AudioTrack.getMinBufferSize(sampleRate, channelMask,
                AudioFormat.ENCODING_PCM_16BIT);
        // ~250 ms ceiling: enough to absorb AAC frame bursts
        // (128 ms/frame at 8 kHz) without building audible lag.
        int bufferSize = Math.max(minBuffer,
                sampleRate * channels * 2 / 4);
        audioTrack = new AudioTrack.Builder()
                .setAudioAttributes(new AudioAttributes.Builder()
                        .setUsage(AudioAttributes.USAGE_MEDIA)
                        .setContentType(AudioAttributes.CONTENT_TYPE_MOVIE)
                        .build())
                .setAudioFormat(new AudioFormat.Builder()
                        .setEncoding(AudioFormat.ENCODING_PCM_16BIT)
                        .setSampleRate(sampleRate)
                        .setChannelMask(channelMask)
                        .build())
                .setBufferSizeInBytes(bufferSize)
                .setTransferMode(AudioTrack.MODE_STREAM)
                .setPerformanceMode(AudioTrack.PERFORMANCE_MODE_LOW_LATENCY)
                .build();
        if (audioTrack.getState() != AudioTrack.STATE_INITIALIZED) {
            statAudio = "AudioTrack初始化失敗 state="
                    + audioTrack.getState();
        }
        audioTrack.play();
    }

    private void releaseAudioCodec() {
        if (audioCodec != null) {
            try { if (audioCodecStarted) audioCodec.stop(); }
            catch (Exception ignored) { }
            try { audioCodec.release(); } catch (Exception ignored) { }
            audioCodec = null;
            audioCodecStarted = false;
        }
        if (audioTrack != null) {
            try { audioTrack.stop(); } catch (Exception ignored) { }
            try { audioTrack.release(); } catch (Exception ignored) { }
            audioTrack = null;
        }
        audioSampleRate = 0;
        audioChannels = 0;
        audioCsd = null;
    }

    private void feedAudio(byte[] data, int sampleRate, int channels,
                           byte[] csd0, long rawPtsUs) {
        // Recording first: a decoder-busy drop below must not
        // punch a hole in the recorded audio track.
        if (recorder != null) {
            recorder.offerAudio(data, sampleRate, channels, csd0);
        }
        if (audioCodec == null || !audioCodecStarted
                || sampleRate != audioSampleRate
                || channels != audioChannels
                || !java.util.Arrays.equals(audioCsd, csd0)) {
            restartAudioCodec(sampleRate, channels, csd0);
            if (audioCodec == null || !audioCodecStarted) {
                statAudioDropped++;
                return;
            }
        }
        try {
            drainAudioOutput();
            // Short wait (v11): this shares the decoder thread
            // with video feeding; a 4 ms audio block per AAC
            // frame delays AU feeding. Drop the frame instead.
            int idx = audioCodec.dequeueInputBuffer(1000);
            if (idx < 0) {
                drainAudioOutput();
                idx = audioCodec.dequeueInputBuffer(0);
            }
            if (idx < 0) {
                // Decoder busy: drop this 128 ms frame rather than
                // queueing latency into the sound.
                statAudioDropped++;
                return;
            }
            ByteBuffer buf = audioCodec.getInputBuffer(idx);
            if (buf == null || data.length > buf.capacity()) {
                audioCodec.queueInputBuffer(idx, 0, 0, 0, 0);
                statAudioDropped++;
                return;
            }
            buf.clear();
            buf.put(data);
            long ptsUs = audioFrameIndex * 1024L * 1000000L / sampleRate;
            audioFrameIndex++;
            audioCodec.queueInputBuffer(idx, 0, data.length, ptsUs, 0);
            statAudioFrames++;
        } catch (Exception e) {
            statAudioDropped++;
        }
        drainAudioOutput();
    }

    private void drainAudioOutput() {
        if (audioCodec == null || !audioCodecStarted) return;
        try {
            MediaCodec.BufferInfo info = new MediaCodec.BufferInfo();
            while (true) {
                int idx = audioCodec.dequeueOutputBuffer(info, 0);
                if (idx == MediaCodec.INFO_OUTPUT_FORMAT_CHANGED) {
                    MediaFormat f = audioCodec.getOutputFormat();
                    int rate = f.containsKey(MediaFormat.KEY_SAMPLE_RATE)
                            ? f.getInteger(MediaFormat.KEY_SAMPLE_RATE)
                            : audioSampleRate;
                    int ch = f.containsKey(MediaFormat.KEY_CHANNEL_COUNT)
                            ? f.getInteger(MediaFormat.KEY_CHANNEL_COUNT)
                            : audioChannels;
                    if (rate > 0 && (audioTrack == null
                            || rate != audioSampleRate
                            || ch != audioChannels)) {
                        // Decoder reports its real output format;
                        // rebuild the track to match, keep decoding.
                        int keepRate = audioSampleRate;
                        int keepCh = audioChannels;
                        startAudioTrack(rate, ch);
                        audioSampleRate = keepRate;
                        audioChannels = keepCh;
                    }
                    continue;
                }
                if (idx < 0) break;
                ByteBuffer buf = audioCodec.getOutputBuffer(idx);
                if (buf != null && info.size > 0 && audioTrack != null) {
                    buf.position(info.offset);
                    buf.limit(info.offset + info.size);
                    int written = audioTrack.write(buf, info.size,
                            AudioTrack.WRITE_NON_BLOCKING);
                    if (written > 0) statAudioPcmBytes += written;
                    if (written < 0) {
                        statAudio = "AudioTrack寫入錯誤 " + written;
                        statAudioDropped++;
                    } else if (written < info.size) {
                        // Track buffer full = sound is lagging the
                        // picture; flush and resync to live instead
                        // of playing stale audio.
                        audioTrack.flush();
                        statAudioDropped++;
                    }
                }
                audioCodec.releaseOutputBuffer(idx, false);
            }
        } catch (Exception ignored) {
            // Codec may be restarting; next frame recreates state.
        }
    }

    private void fitSurface(int vw, int vh) {
        View parent = (View) surfaceView.getParent();
        int pw = parent.getWidth(), ph = parent.getHeight();
        if (pw == 0 || ph == 0 || vw == 0 || vh == 0) return;
        float scale = Math.min((float) pw / vw, (float) ph / vh);
        FrameLayout.LayoutParams lp = new FrameLayout.LayoutParams(
                Math.round(vw * scale), Math.round(vh * scale), Gravity.CENTER);
        surfaceView.setLayoutParams(lp);
        if (hudOverlay != null) {
            hudOverlay.setLayoutParams(new FrameLayout.LayoutParams(
                    Math.round(vw * scale), Math.round(vh * scale),
                    Gravity.CENTER));
        }
    }

    private void latchDiag(String text) {
        diagLatched = true;
        diagFrozen = text;
        setStatus(text);
        runOnUiThread(new Runnable() {
            @Override public void run() { showDiag(); }
        });
    }

    private void showDiag() {
        if (diagPanel == null) return;
        diagPanel.setVisibility(View.VISIBLE);
        diagText.setText("【診斷已鎖定，手動關閉前不會消失】\n"
                + diagFrozen + "\n\n=== 歷史 log ===\n"
                + diagLog.snapshot());
        diagScroll.post(new Runnable() {
            @Override public void run() {
                diagScroll.fullScroll(View.FOCUS_DOWN);
            }
        });
    }

    private void closeDiag() {
        diagLatched = false;
        diagFrozen = "";
        if (diagPanel != null) diagPanel.setVisibility(View.GONE);
        if (!debugVisible && !screenMode && !screenPending
                && statusView != null) {
            statusView.setVisibility(View.GONE);
        }
    }

    private void copyDiagLog() {
        ClipboardManager cm = (ClipboardManager)
                getSystemService(Context.CLIPBOARD_SERVICE);
        if (cm != null) {
            cm.setPrimaryClip(ClipData.newPlainText(
                    "CX10 diag", diagLog.snapshot()));
            Toast.makeText(this, "log 已複製", Toast.LENGTH_SHORT).show();
        }
    }

    private void shareDiagLog() {
        Intent send = new Intent(Intent.ACTION_SEND);
        send.setType("text/plain");
        send.putExtra(Intent.EXTRA_SUBJECT, "CX10 診斷 log");
        send.putExtra(Intent.EXTRA_TEXT, diagLog.snapshot());
        startActivity(Intent.createChooser(send, "分享診斷 log"));
    }

    private void setStatus(final String text) {
        stateLine = text;
        diagLog.add(text);
        runOnUiThread(new Runnable() {
            @Override public void run() {
                if (debugVisible || screenMode || screenPending || diagLatched) {
                    statusView.setVisibility(View.VISIBLE);
                    statusView.setText(diagLatched ? diagFrozen : text);
                }
                if (diagLatched) showDiag();
                String first = text;
                int nl = first.indexOf('\n');
                if (nl >= 0) first = first.substring(0, nl);
                if (first.length() > 42) {
                    first = first.substring(0, 42) + "…";
                }
                if (recorder != null && recorder.isRecording()) {
                    long s = recorder.durationMs() / 1000;
                    pillView.setText(String.format(Locale.US,
                            "●REC %d:%02d ", s / 60, s % 60) + first);
                    updateRecButton();
                } else if (recorder != null
                        && recorder.isFinalizing()) {
                    pillView.setText("●錄影存檔中 " + first);
                } else {
                    pillView.setText((screenMode || screenPending
                            ? "[螢幕8081] " : "[觀眾8080] ") + first);
                }
            }
        });
    }
}
