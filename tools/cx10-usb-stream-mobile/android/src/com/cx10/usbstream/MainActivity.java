package com.cx10.usbstream;

import android.app.Activity;
import android.app.PendingIntent;
import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.hardware.usb.UsbConstants;
import android.hardware.usb.UsbDevice;
import android.hardware.usb.UsbDeviceConnection;
import android.hardware.usb.UsbEndpoint;
import android.hardware.usb.UsbInterface;
import android.hardware.usb.UsbManager;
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

import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.Socket;
import java.nio.ByteBuffer;
import java.util.ArrayList;
import java.util.List;
import java.util.Locale;

/**
 * CX10 r80/r81 USB live stream viewer for Android, v2.
 *
 * The goggles expose a CDC-NCM USB network (192.168.3.1) serving raw
 * Annex-B H.265 at http://192.168.3.1:8080/stream.h265 (single
 * viewer, no HUD, no audio). Two paths to that stream:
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
 * Decode is shared: Annex-B access units into MediaCodec in
 * low-latency mode with arrival timestamps, output drained to the
 * newest frame only, and after any dropped access unit the decoder
 * waits for the next keyframe instead of feeding dependent frames.
 */
public class MainActivity extends Activity implements SurfaceHolder.Callback {

    private static final String HOST = "192.168.3.1";
    private static final int PORT = 8080;
    private static final String PATH = "/stream.h265";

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
    private TextView statusView;
    private Button connectButton;

    private volatile boolean running;
    private volatile boolean wantConnect = true;
    private Thread worker;
    private Surface surface;
    private long lastPermissionRequestMs;
    private volatile boolean permissionDenied;

    // Stats shared with the UI thread.
    private volatile String stateLine = "尚未連線";
    private volatile long statBytes;
    private volatile long statAus;
    private volatile long statRendered;
    private volatile long statDropped;
    private volatile String statSize = "-";
    private volatile String statNet = "-";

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
                permissionDenied = false;
                restartWorker();
            }
        });
        FrameLayout.LayoutParams bp = new FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.WRAP_CONTENT,
                FrameLayout.LayoutParams.WRAP_CONTENT, Gravity.BOTTOM | Gravity.END);
        root.addView(connectButton, bp);

        setContentView(root);

        IntentFilter filter = new IntentFilter();
        filter.addAction(ACTION_USB_PERMISSION);
        filter.addAction(UsbManager.ACTION_USB_DEVICE_ATTACHED);
        filter.addAction(UsbManager.ACTION_USB_DEVICE_DETACHED);
        if (Build.VERSION.SDK_INT >= 33) {
            registerReceiver(usbReceiver, filter, Context.RECEIVER_EXPORTED);
        } else {
            registerReceiver(usbReceiver, filter);
        }

        setStatus("等待畫面 Surface…\n眼鏡：天空端連線有畫面、SYSTEM > USB 直播 ON\n"
                + "USB-C 資料線直連，USB 權限對話框請點允許");
    }

    @Override
    protected void onDestroy() {
        wantConnect = false;
        stopWorker();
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
        if (t != null && t != Thread.currentThread()) {
            t.interrupt();
            try { t.join(2000); } catch (InterruptedException ignored) { }
        }
    }

    private void workerLoop() {
        while (running && wantConnect) {
            try {
                streamOnce();
            } catch (Exception e) {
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

    private static byte[] httpRequest() throws IOException {
        return ("GET " + PATH + " HTTP/1.1\r\nHost: " + HOST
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
            StreamDecoder decoder = new StreamDecoder("系統乙太網路");
            byte[] chunk = new byte[64 * 1024];
            try {
                while (running) {
                    int n;
                    try {
                        n = in.read(chunk);
                    } catch (java.net.SocketTimeoutException e) {
                        drainOutput();
                        decoder.maybeUpdateStatus();
                        continue;
                    }
                    if (n < 0) throw new IOException("串流結束（眼鏡關閉或 USB 拔除）");
                    if (n == 0) continue;
                    decoder.feed(chunk, 0, n);
                    drainOutput();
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

            decoder = new StreamDecoder("USB NCM");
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
            }, OUR_MAC, OUR_IP, GOGGLES_IP, PORT, 40000, GOGGLES_MAC,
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
                    drainOutput();
                } else if (n < 0) {
                    // Timeout (normal, drives timers) or disconnect.
                    if (findCx10(manager) == null) {
                        throw new IOException("USB 已拔除");
                    }
                }
                tcp.tick(now);
                if (now - lastStatusMs >= 500) {
                    lastStatusMs = now;
                    if (decoder.isStreaming()) {
                        decoder.maybeUpdateStatus(true);
                    } else if (!tcp.isEstablished()) {
                        setStatus("NCM 連線中：" + tcp.stateName()
                                + (tcp.arpResolved() ? "（ARP 已回應）" : "（等 ARP）")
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
        if (r >= 18) {
            int inMax = le32(params, 4);
            int outMax = le32(params, 14);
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
     * Incremental HTTP response + Annex-B decoder shared by the
     * socket and USB-NCM paths. Header bytes accumulate until
     * CRLFCRLF; the rest feeds the Annex-B parser.
     */
    private class StreamDecoder {
        private final String pathLabel;
        private final ByteArrayOutputStream headerBuf = new ByteArrayOutputStream();
        private boolean headerDone;
        private final AnnexBParser parser;
        private final long startMs = System.currentTimeMillis();
        private long lastUiMs;

        StreamDecoder(String pathLabel) {
            this.pathLabel = pathLabel;
            statBytes = 0; statAus = 0; statRendered = 0; statDropped = 0;
            waitingKeyframe = true;
            parser = new AnnexBParser(new AnnexBParser.Listener() {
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
                    if (waitingKeyframe && !keyframe) {
                        statDropped++;
                        return;
                    }
                    if (feedCodec(data, keyframe)) {
                        if (keyframe) waitingKeyframe = false;
                    } else {
                        // Dropped AU: dependent frames would glitch,
                        // wait for the next keyframe (Dot review).
                        waitingKeyframe = true;
                    }
                }
            });
        }

        boolean isStreaming() {
            return headerDone;
        }

        void feed(byte[] data, int off, int len) throws IOException {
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
                    parser.feed(data, i, end - i);
                }
            } else {
                statBytes += len;
                parser.feed(data, off, len);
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
            if (status != 200) {
                throw new IOException("HTTP 回應異常：" + first);
            }
            headerDone = true;
            setStatus("已連上串流（" + pathLabel + "），等待 keyframe…"
                    + "（天空端要有畫面）");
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
            setStatus(String.format(Locale.US,
                    "直播中 %s  %s\n%.1f Mbps  AU %.0f fps  顯示 %.0f fps  丟棄 %d",
                    statSize, statNet,
                    statBytes * 8.0 / secs / 1e6,
                    statAus / secs, statRendered / secs, statDropped));
        }

        void close() {
            releaseCodec();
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
    private boolean feedCodec(byte[] data, boolean keyframe) {
        if (codec == null || !codecStarted) {
            statDropped++;
            return false;
        }
        try {
            int idx = codec.dequeueInputBuffer(keyframe ? 50000 : 0);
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
            long ptsUs = System.nanoTime() / 1000;
            codec.queueInputBuffer(idx, 0, data.length, ptsUs,
                    keyframe ? MediaCodec.BUFFER_FLAG_KEY_FRAME : 0);
            return true;
        } catch (Exception e) {
            statDropped++;
            return false;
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
