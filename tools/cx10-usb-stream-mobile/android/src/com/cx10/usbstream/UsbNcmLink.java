package com.cx10.usbstream;

import android.content.Context;
import android.hardware.usb.UsbConstants;
import android.hardware.usb.UsbDevice;
import android.hardware.usb.UsbDeviceConnection;
import android.hardware.usb.UsbEndpoint;
import android.hardware.usb.UsbInterface;
import android.hardware.usb.UsbManager;

import java.io.IOException;
import java.util.ArrayList;
import java.util.List;
import java.util.Locale;

/**
 * USB CDC-NCM link to the CX10 for the screen -> goggles mode
 * (v20): claims the NCM interfaces over the USB host API (Pad 5
 * kernel creates no usable network interface) and runs the
 * app's own ARP/IPv4/TCP client (TcpClient) to the goggles'
 * PC screen receiver at 192.168.3.1:8081. The viewer path in
 * MainActivity keeps its own copy of this setup; this class
 * exists so screen mode can be added without touching the
 * user-confirmed viewer session code.
 *
 * Threading: one worker thread owns bulk IN + TcpClient
 * tick/onFrame (which pumps queued payload out). send() only
 * enqueues into TcpClient, so the encoder thread never blocks
 * on USB.
 */
public final class UsbNcmLink implements ScreenStreamer.Sink {

    public interface Listener {
        void onStatus(String status);
        void onClosed(String reason);
    }

    private static final int CX10_VID = 0x1d6b;
    private static final int CX10_PID = 0x0104;
    private static final byte[] OUR_MAC = {0x02, (byte) 0x93, 0x11, 0, 0, 0x02};
    private static final byte[] GOGGLES_MAC = {0x02, (byte) 0x93, 0x11, 0, 0, 0x01};
    private static final byte[] OUR_IP = {(byte) 192, (byte) 168, 3, (byte) 210};
    private static final byte[] GOGGLES_IP = {(byte) 192, (byte) 168, 3, 1};
    public static final int SCREEN_PORT = 8081;

    private final Context context;
    private final Listener listener;
    private volatile boolean running;
    private volatile TcpClient tcp;
    private volatile String closeReason;
    private Thread thread;

    public UsbNcmLink(Context context, Listener listener) {
        this.context = context.getApplicationContext();
        this.listener = listener;
    }

    public static boolean isCx10(UsbDevice device) {
        return device.getVendorId() == CX10_VID
                && device.getProductId() == CX10_PID;
    }

    public static UsbDevice findCx10(UsbManager manager) {
        for (UsbDevice device : manager.getDeviceList().values()) {
            if (isCx10(device)) return device;
        }
        return null;
    }

    /** Start the link thread; returns immediately. Poll
     *  {@link #isReady()} / {@link #closeReason()}. */
    public void start(final int localPort) {
        running = true;
        thread = new Thread(new Runnable() {
            @Override public void run() { loop(localPort); }
        }, "cx10-screen-usb");
        thread.start();
    }

    @Override
    public boolean isReady() {
        TcpClient t = tcp;
        return t != null && t.isEstablished();
    }

    public String closeReason() {
        return closeReason;
    }

    /** Block until TCP established, closed, or timeout (v26:
     *  encoder must not start before handshake completes;
     *  v25 field log queued 57KB pre-connect and 1.4MB while
     *  SYN retried, burying the first keyframe in stale data). */
    public boolean awaitReady(long timeoutMs) {
        long deadline = System.currentTimeMillis() + timeoutMs;
        while (System.currentTimeMillis() < deadline) {
            if (isReady()) return true;
            if (closeReason != null) return false;
            Thread t = thread;
            if (t == null || !t.isAlive()) return isReady();
            try { Thread.sleep(50); }
            catch (InterruptedException e) { return false; }
        }
        return isReady();
    }

    @Override
    public void send(byte[] data, boolean keyframe) throws IOException {
        TcpClient t = tcp;
        if (t == null || t.isClosed()) {
            throw new IOException("USB 連線已關閉"
                    + (closeReason != null ? "：" + closeReason : ""));
        }
        if (!t.isEstablished()) {
            throw new IOException("USB TCP 未連線（" + t.stateName()
                    + "），不積壓編碼資料");
        }
        t.queueSend(data, 0, data.length);
    }

    @Override
    public int backlogBytes() {
        TcpClient t = tcp;
        return t != null ? t.backlogBytes() : 0;
    }

    @Override
    public void dropQueued() {
        TcpClient t = tcp;
        if (t != null) t.dropQueued();
    }

    @Override
    public String describe() {
        TcpClient t = tcp;
        if (t == null) return "USB NCM 未啟動";
        return "USB NCM " + t.stateName()
                + " 已送 " + (t.txPayloadBytes / 1024) + "KB"
                + " 積壓 " + (t.backlogBytes() / 1024) + "KB"
                + " 佇列 " + (t.queuedBytes() / 1024) + "KB"
                + " 未ACK " + (t.unackedBytes() / 1024) + "KB"
                + " 窗口 " + (t.peerWindowBytes() / 1024) + "KB"
                + " 在途 " + (t.inFlightBytes() / 1024) + "KB"
                + " ACK齡 " + t.ackAgeMs(System.currentTimeMillis()) + "ms"
                + (t.retransmits > 0 ? " 重傳 " + t.retransmits : "");
    }

    @Override
    public void close() {
        running = false;
        Thread t = thread;
        thread = null;
        if (t != null && t != Thread.currentThread()) {
            t.interrupt();
            try { t.join(2000); } catch (InterruptedException ignored) { }
        }
    }

    private void loop(int localPort) {
        UsbManager manager = (UsbManager)
                context.getSystemService(Context.USB_SERVICE);
        UsbDeviceConnection conn = null;
        UsbInterface control = null;
        UsbInterface data = null;
        UsbInterface dataAlt0 = null;
        boolean claimedControl = false;
        boolean claimedData = false;
        try {
            if (manager == null) {
                throw new IOException("此裝置無 USB host 服務");
            }
            UsbDevice device = findCx10(manager);
            if (device == null) {
                StringBuilder seen = new StringBuilder();
                for (UsbDevice d : manager.getDeviceList().values()) {
                    seen.append(String.format(Locale.US, " %04x:%04x",
                            d.getVendorId(), d.getProductId()));
                }
                throw new IOException("找不到 CX10 眼鏡（1d6b:0104）"
                        + (seen.length() > 0
                                ? "，目前 USB 裝置：" + seen : "，無 USB 裝置")
                        + "。檢查資料線、眼鏡開機、USB 角色");
            }
            if (!manager.hasPermission(device)) {
                throw new IOException("USB 權限未允許：先開一次觀眾模式"
                        + "在對話框點允許，或重新插拔後允許");
            }
            for (int i = 0; i < device.getInterfaceCount(); i++) {
                UsbInterface iface = device.getInterface(i);
                if (iface.getInterfaceClass() == UsbConstants.USB_CLASS_COMM
                        && iface.getInterfaceSubclass() == 0x0d) {
                    control = iface;
                } else if (iface.getInterfaceClass()
                        == UsbConstants.USB_CLASS_CDC_DATA) {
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
                throw new IOException("CX10 介面不完整：control="
                        + (control != null) + " dataAlt1=" + (data != null)
                        + "（USB 相簿開著時介面不同，請先關相簿）");
            }
            UsbEndpoint epIn = null;
            UsbEndpoint epOut = null;
            for (int i = 0; i < data.getEndpointCount(); i++) {
                UsbEndpoint ep = data.getEndpoint(i);
                if (ep.getType() != UsbConstants.USB_ENDPOINT_XFER_BULK) {
                    continue;
                }
                if (ep.getDirection() == UsbConstants.USB_DIR_IN) epIn = ep;
                else epOut = ep;
            }
            if (epIn == null || epOut == null) {
                throw new IOException("CX10 NCM bulk endpoint 不完整");
            }
            conn = manager.openDevice(device);
            if (conn == null) {
                throw new IOException("openDevice 失敗（權限或裝置忙碌）");
            }
            claimedControl = conn.claimInterface(control, true);
            claimedData = conn.claimInterface(data, true);
            if (!claimedData) {
                throw new IOException("claim NCM data 介面失敗（kernel driver 佔用？）");
            }
            if (!conn.setInterface(data)) {
                throw new IOException("切換 NCM data alt setting 1 失敗");
            }
            ncmControlSetup(conn, control.getId());
            listener.onStatus("NCM 介面已啟用，連線眼鏡 PC 螢幕接收器…"
                    + "\n眼鏡需 SYSTEM > PC 螢幕 ON（預設 OFF）");

            final UsbDeviceConnection usbConn = conn;
            final UsbEndpoint outEp = epOut;
            final int[] ntbSeq = {0};
            tcp = new TcpClient(new TcpClient.Sender() {
                @Override public void sendFrame(byte[] ethFrame)
                        throws IOException {
                    byte[] ntb = Ncm.buildNtb(ethFrame, ntbSeq[0]++);
                    int sent = usbConn.bulkTransfer(
                            outEp, ntb, ntb.length, 1000);
                    if (sent < 0) {
                        throw new IOException("USB bulk OUT 失敗（拔線？）");
                    }
                }
            }, new TcpClient.Listener() {
                @Override public void onPayload(byte[] d, int off, int len) {
                    // The screen receiver sends nothing back.
                }
                @Override public void onEstablished() {
                    listener.onStatus("已連上眼鏡，開始推流…");
                }
            }, OUR_MAC, OUR_IP, GOGGLES_IP, SCREEN_PORT, localPort,
                    GOGGLES_MAC, (int) (System.nanoTime() & 0x3fffffff));
            tcp.start(System.currentTimeMillis());

            byte[] buf = new byte[32768];
            List<byte[]> frames = new ArrayList<>();
            long lastStatusMs = 0;
            while (running && !tcp.isClosed()) {
                // 5 ms timeout: tick() pumps queued encoder output,
                // so this bounds added latency on the send path.
                int n = conn.bulkTransfer(epIn, buf, buf.length, 5);
                long now = System.currentTimeMillis();
                if (n > 0) {
                    frames.clear();
                    int count = Ncm.parseNtb(buf, n, frames);
                    if (count >= 0) {
                        for (byte[] frame : frames) {
                            tcp.onFrame(frame, frame.length, now);
                        }
                    }
                } else if (n < 0 && findCx10(manager) == null) {
                    throw new IOException("USB 已拔除");
                }
                tcp.tick(now);
                if (now - lastStatusMs >= 1000 && !tcp.isEstablished()) {
                    lastStatusMs = now;
                    listener.onStatus("螢幕連線 192.168.3.1:8081："
                            + tcp.stateName()
                            + (tcp.arpResolved() ? "（ARP 已回應）" : "（等 ARP）")
                            + " rx=" + tcp.rxFrames
                            + " tx=" + tcp.txFrames
                            + " synRetry=" + tcp.synRetries()
                            + " synMode=" + tcp.synMode()
                            + " localPort=" + tcp.localPort()
                            + " lastPeerTcp=" + tcp.lastPeerTcpDiag()
                            + "\n眼鏡需 SYSTEM > PC 螢幕 ON；"
                            + "USB 直播/相簿開著會互鎖關閉 PC 螢幕");
                }
            }
            if (tcp.isClosed() && running) {
                throw new IOException(tcp.closeReason);
            }
        } catch (Exception e) {
            if (running) {
                closeReason = e.getMessage() != null
                        ? e.getMessage() : e.toString();
                listener.onClosed(closeReason);
            }
        } finally {
            running = false;
            if (tcp != null) tcp.close(System.currentTimeMillis());
            if (conn != null) {
                try {
                    if (dataAlt0 != null && claimedData) {
                        conn.setInterface(dataAlt0);
                    }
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
    }

    // Same best-effort CDC-NCM class requests as the viewer path:
    // the Linux f_ncm gadget defaults already match what we speak.
    private void ncmControlSetup(UsbDeviceConnection conn, int controlId) {
        byte[] params = new byte[28];
        conn.controlTransfer(0xa1, 0x80, 0, controlId,
                params, params.length, 1000); // GET_NTB_PARAMETERS
        conn.controlTransfer(0x21, 0x84, 0, controlId,
                new byte[0], 0, 1000); // SET_NTB_FORMAT NTB16
        conn.controlTransfer(0x21, 0x8a, 0, controlId,
                new byte[0], 0, 1000); // SET_CRC_MODE none
        conn.controlTransfer(0x21, 0x43, 0x000f, controlId,
                new byte[0], 0, 1000); // SET_ETHERNET_PACKET_FILTER
        byte[] size = new byte[4];
        Ncm.putLe16(size, 0, 16384 & 0xffff);
        Ncm.putLe16(size, 2, 16384 >> 16);
        conn.controlTransfer(0x21, 0x86, 0, controlId,
                size, 4, 1000); // SET_NTB_INPUT_SIZE
    }
}
