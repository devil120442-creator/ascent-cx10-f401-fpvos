import com.cx10.usbstream.HevcSendPrep;
import com.cx10.usbstream.TcpClient;

import java.io.IOException;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;

/** Host test: HEVC send prep + TcpClient send queue/window. */
public class ScreenSendTest {
    static int failures = 0;

    static void check(boolean cond, String name) {
        if (!cond) {
            failures++;
            System.out.println("FAIL: " + name);
        }
    }

    static byte[] nal(int type, int payloadBytes, int fill) {
        byte[] b = new byte[4 + 2 + payloadBytes];
        b[3] = 1;
        b[4] = (byte) (type << 1);
        b[5] = 1;
        Arrays.fill(b, 6, b.length, (byte) fill);
        return b;
    }

    static byte[] concat(byte[]... parts) {
        int len = 0;
        for (byte[] p : parts) len += p.length;
        byte[] out = new byte[len];
        int off = 0;
        for (byte[] p : parts) {
            System.arraycopy(p, 0, out, off, p.length);
            off += p.length;
        }
        return out;
    }

    static final byte[] OUR_MAC = {0x02, (byte) 0x93, 0x11, 0, 0, 0x02};
    static final byte[] PEER_MAC = {0x02, (byte) 0x93, 0x11, 0, 0, 0x01};
    static final byte[] OUR_IP = {(byte) 192, (byte) 168, 3, (byte) 210};
    static final byte[] PEER_IP = {(byte) 192, (byte) 168, 3, 1};

    static class FakeNet implements TcpClient.Sender, TcpClient.Listener {
        List<byte[]> sent = new ArrayList<>();
        boolean established;
        public void sendFrame(byte[] frame) { sent.add(frame.clone()); }
        public void onPayload(byte[] d, int off, int len) { }
        public void onEstablished() { established = true; }
    }

    static byte[] peerTcp(int seq, int ack, int flags, int window) {
        byte[] f = new byte[14 + 20 + 20];
        System.arraycopy(OUR_MAC, 0, f, 0, 6);
        System.arraycopy(PEER_MAC, 0, f, 6, 6);
        TcpClient.put16(f, 12, 0x0800);
        int ip = 14;
        f[ip] = 0x45;
        TcpClient.put16(f, ip + 2, 40);
        f[ip + 8] = 64;
        f[ip + 9] = 6;
        System.arraycopy(PEER_IP, 0, f, ip + 12, 4);
        System.arraycopy(OUR_IP, 0, f, ip + 16, 4);
        int tcp = ip + 20;
        TcpClient.put16(f, tcp, 8081);
        TcpClient.put16(f, tcp + 2, 40000);
        TcpClient.put32(f, tcp + 4, seq);
        TcpClient.put32(f, tcp + 8, ack);
        f[tcp + 12] = 5 << 4;
        f[tcp + 13] = (byte) flags;
        TcpClient.put16(f, tcp + 14, window);
        return f;
    }

    static byte[] peerArpReply() {
        byte[] f = new byte[14 + 28];
        System.arraycopy(OUR_MAC, 0, f, 0, 6);
        System.arraycopy(PEER_MAC, 0, f, 6, 6);
        TcpClient.put16(f, 12, 0x0806);
        int o = 14;
        TcpClient.put16(f, o, 1);
        TcpClient.put16(f, o + 2, 0x0800);
        f[o + 4] = 6; f[o + 5] = 4;
        TcpClient.put16(f, o + 6, 2);
        System.arraycopy(PEER_MAC, 0, f, o + 8, 6);
        System.arraycopy(PEER_IP, 0, f, o + 14, 4);
        System.arraycopy(OUR_MAC, 0, f, o + 18, 6);
        System.arraycopy(OUR_IP, 0, f, o + 24, 4);
        return f;
    }

    static int payloadLen(byte[] f) {
        return TcpClient.u16(f, 14 + 2) - 40;
    }

    public static void main(String[] args) throws IOException {
        // ---- HevcSendPrep ----
        byte[] csd = concat(nal(32, 4, 1), nal(33, 4, 2), nal(34, 4, 3));
        byte[] idr = nal(19, 100, 9);
        byte[] trail = nal(1, 50, 7);

        byte[] prepared = HevcSendPrep.prepare(idr, 0, idr.length, csd);
        check(HevcSendPrep.hasParameterSets(prepared, 0, prepared.length),
                "keyframe gets VPS/SPS/PPS");
        check(prepared.length == csd.length + idr.length,
                "csd prepended exactly once");

        byte[] inBand = concat(nal(35, 1, 0), csd, idr);
        byte[] dedup = HevcSendPrep.prepare(inBand, 0, inBand.length, csd);
        check(dedup.length == csd.length + idr.length,
                "in-band AUD/params stripped, csd once");

        byte[] pFrame = HevcSendPrep.prepare(trail, 0, trail.length, csd);
        check(Arrays.equals(pFrame, trail), "non-keyframe untouched");

        byte[] noCsd = HevcSendPrep.prepare(idr, 0, idr.length, null);
        check(Arrays.equals(noCsd, idr), "unknown csd passes through");
        check(HevcSendPrep.isKeyframe(idr, 0, idr.length), "IDR key");
        check(!HevcSendPrep.isKeyframe(trail, 0, trail.length),
                "trailing not key");

        // ---- TcpClient send queue / window / retransmit ----
        FakeNet net = new FakeNet();
        TcpClient tcp = new TcpClient(net, net, OUR_MAC, OUR_IP, PEER_IP,
                8081, 40000, PEER_MAC, 1000);
        tcp.start(0);
        tcp.onFrame(peerArpReply(), 42, 10); // -> SYN
        // SYN-ACK: peer seq 5000, ack our isn+1, window 3000.
        byte[] synAck = peerTcp(5000, 1001, 0x12, 3000);
        tcp.onFrame(synAck, synAck.length, 20);
        check(net.established && tcp.isEstablished(), "established");

        byte[] payload = new byte[5000];
        Arrays.fill(payload, (byte) 0x5a);
        tcp.queueSend(payload, 0, payload.length);
        check(tcp.backlogBytes() == 5000, "backlog queued");
        int before = net.sent.size();
        tcp.tick(30);
        int sentPayload = 0;
        for (int i = before; i < net.sent.size(); i++) {
            sentPayload += payloadLen(net.sent.get(i));
        }
        check(sentPayload == 3000,
                "window caps in-flight at 3000, got " + sentPayload);
        check(tcp.backlogBytes() == 5000, "backlog counts unacked");

        // ACK 2000 bytes, window opens to 3000 again.
        byte[] ack = peerTcp(5001, 1001 + 2000, 0x10, 3000);
        tcp.onFrame(ack, ack.length, 40);
        check(tcp.backlogBytes() == 3000,
                "ack trims backlog, got " + tcp.backlogBytes());

        // Drop queued unsent payload (backpressure path).
        tcp.dropQueued();
        check(tcp.backlogBytes() <= 3000, "dropQueued keeps unacked only");

        // RTO retransmit after 500 ms without ACK progress.
        int framesBeforeRto = net.sent.size();
        tcp.tick(40 + 600);
        check(net.sent.size() > framesBeforeRto && tcp.retransmits == 1,
                "RTO retransmits unacked tail");

        if (failures > 0) {
            System.out.println("ScreenSendTest FAILURES=" + failures);
            System.exit(1);
        }
        System.out.println("ScreenSendTest OK");
    }
}
