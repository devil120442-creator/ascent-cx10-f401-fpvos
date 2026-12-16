package com.cx10.usbstream;

import android.app.Activity;
import android.content.Context;
import android.media.MediaCodec;
import android.media.MediaFormat;
import android.net.ConnectivityManager;
import android.net.LinkProperties;
import android.net.Network;
import android.net.NetworkCapabilities;
import android.os.Build;
import android.os.Bundle;
import android.view.Gravity;
import android.view.Surface;
import android.view.SurfaceHolder;
import android.view.SurfaceView;
import android.view.View;
import android.view.WindowManager;
import android.widget.Button;
import android.widget.FrameLayout;
import android.widget.TextView;

import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.Socket;
import java.nio.ByteBuffer;
import java.util.Locale;

/**
 * CX10 r80 USB live stream viewer for Android.
 *
 * The goggles expose a CDC-NCM USB network (192.168.3.1) serving raw
 * Annex-B H.265 at http://192.168.3.1:8080/stream.h265 (single viewer,
 * no HUD, no audio). This app binds its socket to the Ethernet
 * transport so traffic cannot leak onto Wi-Fi, parses access units,
 * and feeds MediaCodec in low-latency mode with arrival timestamps.
 * It never schedules by a guessed frame rate: output buffers are
 * drained and only the newest is rendered, so latency cannot pile up
 * the way a default-fps player queue does.
 */
public class MainActivity extends Activity implements SurfaceHolder.Callback {

    private static final String HOST = "192.168.3.1";
    private static final int PORT = 8080;
    private static final String PATH = "/stream.h265";

    private SurfaceView surfaceView;
    private TextView statusView;
    private Button connectButton;

    private volatile boolean running;
    private volatile boolean wantConnect = true;
    private Thread worker;
    private Surface surface;

    // Stats shared with the UI thread.
    private volatile String stateLine = "尚未連線";
    private volatile long statBytes;
    private volatile long statAus;
    private volatile long statRendered;
    private volatile long statDropped;
    private volatile String statSize = "-";
    private volatile String statNet = "-";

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

        statusView = new TextView(this);
        statusView.setTextColor(0xffffffff);
        statusView.setTextSize(14);
        statusView.setBackgroundColor(0x88000000);
        statusView.setPadding(24, 16, 24, 16);
        FrameLayout.LayoutParams sp = new FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.WRAP_CONTENT,
                FrameLayout.LayoutParams.WRAP_CONTENT, Gravity.TOP | Gravity.START);
        root.addView(statusView, sp);

        connectButton = new Button(this);
        connectButton.setText("重新連線 Reconnect");
        connectButton.setOnClickListener(new View.OnClickListener() {
            @Override public void onClick(View v) {
                wantConnect = true;
                restartWorker();
            }
        });
        FrameLayout.LayoutParams bp = new FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.WRAP_CONTENT,
                FrameLayout.LayoutParams.WRAP_CONTENT, Gravity.BOTTOM | Gravity.END);
        root.addView(connectButton, bp);

        setContentView(root);
        setStatus("等待畫面 Surface…\n眼鏡：天空端連線有畫面、SYSTEM > USB 直播 ON\nUSB-C 資料線直連手機");
    }

    @Override
    protected void onDestroy() {
        wantConnect = false;
        stopWorker();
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
        stopWorker();
    }

    // ---- Worker ------------------------------------------------------------

    private synchronized void restartWorker() {
        stopWorkerLocked();
        if (surface == null) return;
        running = true;
        worker = new Thread(new Runnable() {
            @Override public void run() { workerLoop(); }
        }, "cx10-stream");
        worker.start();
    }

    private synchronized void stopWorker() {
        stopWorkerLocked();
    }

    private void stopWorkerLocked() {
        running = false;
        Thread t = worker;
        worker = null;
        if (t != null) {
            t.interrupt();
            try { t.join(1500); } catch (InterruptedException ignored) { }
        }
    }

    private void workerLoop() {
        while (running && wantConnect) {
            try {
                streamOnce();
            } catch (Exception e) {
                if (running) {
                    setStatus("連線失敗：" + describe(e)
                            + "\n判讀：無乙太網路=手機不認 CDC-NCM 或線材/角色問題；"
                            + "\n503=單一 viewer 被佔，先關 PC 播放器；"
                            + "\n連得上沒畫面=天空端未連線或等 keyframe。");
                }
            }
            if (running && wantConnect) {
                setStatus(stateLine + "\n2 秒後重連…");
                try { Thread.sleep(2000); } catch (InterruptedException ignored) { }
            }
        }
    }

    private String describe(Exception e) {
        String m = e.getMessage();
        return e.getClass().getSimpleName() + (m != null ? ": " + m : "");
    }

    /** Find the Ethernet (USB CDC-NCM) network, or null. */
    private Network findEthernetNetwork() {
        ConnectivityManager cm = (ConnectivityManager) getSystemService(Context.CONNECTIVITY_SERVICE);
        if (cm == null) return null;
        Network[] networks = cm.getAllNetworks();
        for (Network n : networks) {
            NetworkCapabilities cap = cm.getNetworkCapabilities(n);
            if (cap != null && cap.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET)) {
                LinkProperties lp = cm.getLinkProperties(n);
                StringBuilder sb = new StringBuilder("乙太網路");
                if (lp != null) {
                    for (android.net.LinkAddress la : lp.getLinkAddresses()) {
                        InetAddress a = la.getAddress();
                        if (a != null && a.getHostAddress() != null
                                && a.getHostAddress().contains(".")) {
                            sb.append(' ').append(a.getHostAddress());
                        }
                    }
                }
                statNet = sb.toString();
                return n;
            }
        }
        statNet = "未偵測到乙太網路介面";
        return null;
    }

    private void streamOnce() throws IOException {
        Network ethernet = findEthernetNetwork();
        setStatus((ethernet != null
                ? "已偵測到乙太網路，連線眼鏡中…"
                : "未偵測到乙太網路介面，仍嘗試直連 " + HOST + "…")
                + "\n（若一直失敗：手機可能不認 CDC-NCM，先看設定有無乙太網路與 192.168.3.x IP）");

        Socket socket = new Socket();
        try {
            if (ethernet != null) {
                ethernet.bindSocket(socket);
            }
            socket.connect(new InetSocketAddress(HOST, PORT), 5000);
            socket.setTcpNoDelay(true);
            socket.setSoTimeout(200);

            OutputStream out = socket.getOutputStream();
            out.write(("GET " + PATH + " HTTP/1.1\r\nHost: " + HOST
                    + "\r\nConnection: close\r\n\r\n").getBytes("US-ASCII"));
            out.flush();

            InputStream in = socket.getInputStream();
            int status = readHttpHeaders(in);
            if (status == 503) {
                throw new IOException("HTTP 503：單一 viewer 被佔，先關 PC 播放器/VLC 分頁");
            }
            if (status != 200) {
                throw new IOException("HTTP " + status);
            }
            setStatus("已連上串流，等待 keyframe…（天空端要有畫面）");
            decodeLoop(in);
        } finally {
            try { socket.close(); } catch (IOException ignored) { }
        }
    }

    private int readHttpHeaders(InputStream in) throws IOException {
        // Read byte-wise until CRLFCRLF; stream bytes after that are video.
        StringBuilder sb = new StringBuilder();
        int matched = 0;
        long deadline = System.currentTimeMillis() + 8000;
        while (matched < 4) {
            int b;
            try {
                b = in.read();
            } catch (java.net.SocketTimeoutException e) {
                if (System.currentTimeMillis() > deadline) throw e;
                if (!running) throw new IOException("已停止");
                continue;
            }
            if (b < 0) throw new IOException("眼鏡關閉連線（USB 直播是否 ON？）");
            sb.append((char) b);
            if (b == '\r' && (matched == 0 || matched == 2)) matched++;
            else if (b == '\n' && (matched == 1 || matched == 3)) matched++;
            else matched = (b == '\r') ? 1 : 0;
            if (sb.length() > 8192) throw new IOException("HTTP header 太大");
        }
        String first = sb.toString().split("\r\n")[0];
        String[] parts = first.split(" ");
        if (parts.length >= 2) {
            try { return Integer.parseInt(parts[1]); } catch (NumberFormatException ignored) { }
        }
        throw new IOException("無法解析 HTTP 回應：" + first);
    }

    // ---- Decode ------------------------------------------------------------

    private MediaCodec codec;
    private boolean codecStarted;
    private byte[] csd;

    private void decodeLoop(InputStream in) throws IOException {
        statBytes = 0; statAus = 0; statRendered = 0; statDropped = 0;
        final long startMs = System.currentTimeMillis();
        final long[] lastUiMs = {0};

        AnnexBParser parser = new AnnexBParser(new AnnexBParser.Listener() {
            @Override
            public void onParameterSets(byte[] vps, byte[] sps, byte[] pps) {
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
            public void onAccessUnit(byte[] data, boolean keyframe) {
                statAus++;
                feedCodec(data, keyframe);
            }
        });

        byte[] chunk = new byte[64 * 1024];
        try {
            while (running) {
                int n;
                try {
                    n = in.read(chunk);
                } catch (java.net.SocketTimeoutException e) {
                    drainOutput();
                    continue;
                }
                if (n < 0) throw new IOException("串流結束（眼鏡關閉或 USB 拔除）");
                if (n == 0) continue;
                statBytes += n;
                parser.feed(chunk, 0, n);
                drainOutput();

                long now = System.currentTimeMillis();
                if (now - lastUiMs[0] >= 500) {
                    lastUiMs[0] = now;
                    double secs = Math.max(0.5, (now - startMs) / 1000.0);
                    setStatus(String.format(Locale.US,
                            "直播中 %s  %s\n%.1f Mbps  AU %.0f fps  顯示 %.0f fps  丟棄 %d",
                            statSize, statNet,
                            statBytes * 8.0 / secs / 1e6,
                            statAus / secs, statRendered / secs, statDropped));
                }
            }
        } finally {
            releaseCodec();
            csd = null;
        }
    }

    private void restartCodec() {
        releaseCodec();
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

    private void feedCodec(byte[] data, boolean keyframe) {
        if (codec == null || !codecStarted) {
            statDropped++;
            return;
        }
        try {
            int idx = codec.dequeueInputBuffer(keyframe ? 50000 : 0);
            if (idx < 0) {
                // Decoder busy: drop this AU rather than queue latency.
                // Picture may glitch until the next IDR; that is the
                // low-latency trade-off, same as the goggles sink.
                statDropped++;
                return;
            }
            ByteBuffer buf = codec.getInputBuffer(idx);
            if (buf == null) {
                codec.queueInputBuffer(idx, 0, 0, 0, 0);
                statDropped++;
                return;
            }
            buf.clear();
            if (data.length > buf.capacity()) {
                codec.queueInputBuffer(idx, 0, 0, 0, 0);
                statDropped++;
                return;
            }
            buf.put(data);
            long ptsUs = System.nanoTime() / 1000;
            codec.queueInputBuffer(idx, 0, data.length, ptsUs,
                    keyframe ? MediaCodec.BUFFER_FLAG_KEY_FRAME : 0);
        } catch (Exception e) {
            statDropped++;
        }
    }

    private void drainOutput() {
        if (codec == null || !codecStarted) return;
        try {
            MediaCodec.BufferInfo info = new MediaCodec.BufferInfo();
            int latest = -1;
            while (true) {
                int idx = codec.dequeueOutputBuffer(info, 0);
                if (idx == MediaCodec.INFO_OUTPUT_FORMAT_CHANGED) {
                    MediaFormat f = codec.getOutputFormat();
                    if (f.containsKey(MediaFormat.KEY_WIDTH)) {
                        final int vw = f.getInteger(MediaFormat.KEY_WIDTH);
                        final int vh = f.getInteger(MediaFormat.KEY_HEIGHT);
                        statSize = vw + "x" + vh;
                        runOnUiThread(new Runnable() {
                            @Override public void run() { fitSurface(vw, vh); }
                        });
                    }
                    continue;
                }
                if (idx < 0) break;
                if (latest >= 0) {
                    codec.releaseOutputBuffer(latest, false); // superseded
                    statDropped++;
                }
                latest = idx;
            }
            if (latest >= 0) {
                codec.releaseOutputBuffer(latest, true);
                statRendered++;
            }
        } catch (Exception ignored) {
            // Codec may be restarting; next AU recreates state.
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
    }

    private void setStatus(final String text) {
        stateLine = text;
        runOnUiThread(new Runnable() {
            @Override public void run() { statusView.setText(text); }
        });
    }
}
