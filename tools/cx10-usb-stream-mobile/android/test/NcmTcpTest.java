import com.cx10.usbstream.Ncm;
import com.cx10.usbstream.TcpClient;

import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;

/** Host test: javac Ncm + TcpClient + this file, run main. */
public class NcmTcpTest {
    static int failures = 0;

    static void check(boolean cond, String name) {
        if (!cond) {
            failures++;
            System.out.println("FAIL: " + name);
        }
    }

    static final byte[] OUR_MAC = {0x02, (byte) 0x93, 0x11, 0, 0, 0x02};
    static final byte[] PEER_MAC = {0x02, (byte) 0x93, 0x11, 0, 0, 0x01};
    static final byte[] OUR_IP = {(byte) 192, (byte) 168, 3, (byte) 210};
    static final byte[] PEER_IP = {(byte) 192, (byte) 168, 3, 1};

    static class FakeNet implements TcpClient.Sender, TcpClient.Listener {
        List<byte[]> sent = new ArrayList<>();
        ByteArrayOutputStream payload = new ByteArrayOutputStream();
        boolean established;

        public void sendFrame(byte[] frame) { sent.add(frame.clone()); }
        public void onPayload(byte[] d, int off, int len) {
            payload.write(d, off, len);
        }
        public void onEstablished() { established = true; }
        byte[] last() { return sent.get(sent.size() - 1); }
    }

    // Build a peer->us Ethernet/IPv4/TCP frame (checksums zero; the
    // client does not verify them, USB bulk already has CRC).
    static byte[] peerTcp(int seq, int ack, int flags, byte[] payload) {
        int tcpLen = 20 + payload.length;
        byte[] f = new byte[14 + 20 + tcpLen];
        System.arraycopy(OUR_MAC, 0, f, 0, 6);
        System.arraycopy(PEER_MAC, 0, f, 6, 6);
        TcpClient.put16(f, 12, 0x0800);
        int ip = 14;
        f[ip] = 0x45;
        TcpClient.put16(f, ip + 2, 20 + tcpLen);
        f[ip + 8] = 64;
        f[ip + 9] = 6;
        System.arraycopy(PEER_IP, 0, f, ip + 12, 4);
        System.arraycopy(OUR_IP, 0, f, ip + 16, 4);
        int tcp = ip + 20;
        TcpClient.put16(f, tcp, 8080);
        TcpClient.put16(f, tcp + 2, 40000);
        TcpClient.put32(f, tcp + 4, seq);
        TcpClient.put32(f, tcp + 8, ack);
        f[tcp + 12] = 5 << 4;
        f[tcp + 13] = (byte) flags;
        TcpClient.put16(f, tcp + 14, 65535);
        System.arraycopy(payload, 0, f, tcp + 20, payload.length);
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

    static int tcpSeq(byte[] f) { return TcpClient.s32(f, 14 + 20 + 4); }
    static int tcpAck(byte[] f) { return TcpClient.s32(f, 14 + 20 + 8); }
    static int tcpFlags(byte[] f) { return f[14 + 20 + 13] & 0xff; }

    public static void main(String[] args) throws IOException {
        // ---- NTB16 build/parse round trip, odd frame length ----
        byte[] frame = new byte[61];
        for (int i = 0; i < frame.length; i++) frame[i] = (byte) i;
        byte[] ntb = Ncm.buildNtb(frame, 7);
        check(ntb[0] == 'N' && ntb[3] == 'H', "NTH signature");
        List<byte[]> out = new ArrayList<>();
        check(Ncm.parseNtb(ntb, ntb.length, out) == 1, "NTB parse count");
        check(Arrays.equals(out.get(0), frame), "NTB round trip bytes");

        // Padded transfer: block length shorter than transfer length.
        byte[] padded = Arrays.copyOf(ntb, 16384);
        out.clear();
        check(Ncm.parseNtb(padded, padded.length, out) == 1
                && Arrays.equals(out.get(0), frame), "NTB padded transfer");

        // Two datagrams in one NTB (gadget aggregation).
        byte[] f1 = new byte[60];
        byte[] f2 = new byte[100];
        Arrays.fill(f1, (byte) 1);
        Arrays.fill(f2, (byte) 2);
        int ndpAt = 12 + 60 + 100;
        ndpAt = (ndpAt + 3) & ~3;
        byte[] multi = new byte[ndpAt + 20];
        multi[0] = 'N'; multi[1] = 'C'; multi[2] = 'M'; multi[3] = 'H';
        Ncm.putLe16(multi, 4, 12);
        Ncm.putLe16(multi, 8, multi.length);
        Ncm.putLe16(multi, 10, ndpAt);
        System.arraycopy(f1, 0, multi, 12, 60);
        System.arraycopy(f2, 0, multi, 72, 100);
        multi[ndpAt] = 'N'; multi[ndpAt + 1] = 'C';
        multi[ndpAt + 2] = 'M'; multi[ndpAt + 3] = '0';
        Ncm.putLe16(multi, ndpAt + 4, 20);
        Ncm.putLe16(multi, ndpAt + 8, 12);
        Ncm.putLe16(multi, ndpAt + 10, 60);
        Ncm.putLe16(multi, ndpAt + 12, 72);
        Ncm.putLe16(multi, ndpAt + 14, 100);
        out.clear();
        check(Ncm.parseNtb(multi, multi.length, out) == 2
                && Arrays.equals(out.get(0), f1)
                && Arrays.equals(out.get(1), f2), "NTB two datagrams");

        // Garbage and truncated NTBs are rejected whole.
        check(Ncm.parseNtb(new byte[64], 64, new ArrayList<byte[]>()) == -1,
                "NTB garbage rejected");
        byte[] trunc = Arrays.copyOf(ntb, ntb.length - 4);
        check(Ncm.parseNtb(trunc, trunc.length, new ArrayList<byte[]>()) == -1,
                "NTB truncated rejected");

        // ---- TCP client: ARP -> SYN -> SYN-ACK -> GET -> data ----
        FakeNet net = new FakeNet();
        TcpClient tcp = new TcpClient(net, net, OUR_MAC, OUR_IP, PEER_IP,
                8080, 40000, PEER_MAC, 1000);
        byte[] request = "GET /stream.h265 HTTP/1.1\r\n\r\n".getBytes("US-ASCII");
        tcp.setRequest(request);
        tcp.start(0);
        check(net.sent.size() == 1
                && TcpClient.u16(net.last(), 12) == 0x0806, "ARP request sent");

        tcp.onFrame(peerArpReply(), 42, 10);
        check(tcp.arpResolved(), "ARP resolved");
        check((tcpFlags(net.last()) & 0x02) != 0 && tcpSeq(net.last()) == 1000,
                "SYN sent with ISN");
        // IP header checksum of our SYN must verify to zero.
        check(TcpClient.checksum(net.last(), 14, 20) == 0, "IP checksum valid");

        int peerIsn = 5000;
        tcp.onFrame(peerTcp(peerIsn, 1001, 0x12, new byte[0]), 54, 20);
        check(net.established && tcp.isEstablished(), "established");
        // Last frame is the GET (after the pure ACK).
        byte[] get = net.last();
        check(tcpSeq(get) == 1001 && tcpAck(get) == peerIsn + 1, "GET seq/ack");
        String getText = new String(get, 14 + 40, get.length - 54, "US-ASCII");
        check(getText.startsWith("GET /stream.h265"), "GET payload");

        // Data segment, PSH: payload delivered, immediate ACK.
        byte[] data1 = "hello".getBytes("US-ASCII");
        int sentBefore = net.sent.size();
        byte[] seg1 = peerTcp(peerIsn + 1, 1001 + request.length, 0x18, data1);
        tcp.onFrame(seg1, seg1.length, 30);
        check(net.payload.toString("US-ASCII").equals("hello"), "payload delivered");
        check(net.sent.size() == sentBefore + 1
                && tcpAck(net.last()) == peerIsn + 1 + 5, "ACK after PSH data");

        // Gap segment: dropped, duplicate ACK, no payload.
        byte[] gap = peerTcp(peerIsn + 100, 1001 + request.length, 0x18, data1);
        tcp.onFrame(gap, gap.length, 40);
        check(net.payload.size() == 5 && tcp.gapsSeen == 1, "gap dropped");
        check(tcpAck(net.last()) == peerIsn + 6, "dup ACK on gap");

        // Retransmit of the missing bytes fills the gap.
        byte[] fill = peerTcp(peerIsn + 6, 1001 + request.length, 0x18, data1);
        tcp.onFrame(fill, fill.length, 50);
        check(net.payload.size() == 10, "gap filled by retransmit");

        // Pure retransmit of old data: ACK, no duplicate payload.
        tcp.onFrame(fill, fill.length, 60);
        check(net.payload.size() == 10, "retransmit not redelivered");

        // FIN closes with reason.
        byte[] fin = peerTcp(peerIsn + 11, 1001 + request.length, 0x11, new byte[0]);
        tcp.onFrame(fin, fin.length, 70);
        check(tcp.isClosed() && tcp.closeReason != null
                && tcp.closeReason.contains("FIN"), "FIN closes");

        // ---- SYN retransmission and ARP fallback ----
        FakeNet net2 = new FakeNet();
        TcpClient tcp2 = new TcpClient(net2, net2, OUR_MAC, OUR_IP, PEER_IP,
                8080, 40001, PEER_MAC, 2000);
        tcp2.start(0);
        tcp2.tick(600);   // ARP retry
        tcp2.tick(1200);  // ARP retry
        check(net2.sent.size() == 3, "ARP retries");
        tcp2.tick(3600);  // fallback to known MAC -> SYN
        check("SYN".equals(tcp2.stateName()), "ARP fallback to SYN");
        int synCount = net2.sent.size();
        tcp2.tick(4700);  // SYN retransmit after 1 s
        check(net2.sent.size() == synCount + 1, "SYN retransmit");

        // RST closes.
        byte[] rst = peerTcp(9000, 2001, 0x14, new byte[0]);
        // peerTcp uses dst port 40000; rebuild for 40001.
        TcpClient.put16(rst, 14 + 20 + 2, 40001);
        tcp2.onFrame(rst, rst.length, 4800);
        check(tcp2.isClosed() && tcp2.closeReason.contains("RST"), "RST closes");

        // Request retransmission until ACKed.
        FakeNet net3 = new FakeNet();
        TcpClient tcp3 = new TcpClient(net3, net3, OUR_MAC, OUR_IP, PEER_IP,
                8080, 40000, PEER_MAC, 3000);
        tcp3.setRequest(request);
        tcp3.start(0);
        tcp3.onFrame(peerArpReply(), 42, 10);
        tcp3.onFrame(peerTcp(7000, 3001, 0x12, new byte[0]), 54, 20);
        int before = net3.sent.size();
        tcp3.tick(1100); // request unacked for >1 s
        check(net3.sent.size() == before + 1
                && tcpSeq(net3.last()) == 3001, "request retransmit");
        // ACK the request, then no more retransmits.
        byte[] ackSeg = peerTcp(7001, 3001 + request.length, 0x10, new byte[0]);
        tcp3.onFrame(ackSeg, ackSeg.length, 1200);
        before = net3.sent.size();
        tcp3.tick(3000);
        check(net3.sent.size() == before, "no retransmit after ACK");

        // Challenge ACK from a previous 4-tuple incarnation during
        // SYN (Pad 5 v4 stuck-in-SYN): must RST it (seq = its ACK
        // field) and retry SYN with a fresh ISN, then establish on
        // the new ISN. peerTcp dst port is 40000, use that port.
        FakeNet net4 = new FakeNet();
        TcpClient tcp4 = new TcpClient(net4, net4, OUR_MAC, OUR_IP, PEER_IP,
                8080, 40000, PEER_MAC, 10000);
        tcp4.setRequest(request);
        tcp4.start(0);
        tcp4.onFrame(peerArpReply(), 42, 10);
        check(tcpSeq(net4.last()) == 10000, "challenge: initial SYN ISN");
        byte[] challenge = peerTcp(777001, 424242, 0x10, new byte[0]);
        tcp4.onFrame(challenge, challenge.length, 20);
        check(!tcp4.isClosed() && "SYN".equals(tcp4.stateName()),
                "challenge ACK does not close");
        byte[] rstOut = net4.sent.get(net4.sent.size() - 2);
        check((tcpFlags(rstOut) & 0x04) != 0 && tcpSeq(rstOut) == 424242,
                "challenge ACK answered with RST seq=ack");
        int newIsn = tcpSeq(net4.last());
        check((tcpFlags(net4.last()) & 0x02) != 0 && newIsn != 10000,
                "SYN retried with fresh ISN");
        tcp4.onFrame(peerTcp(8000, newIsn + 1, 0x12, new byte[0]), 54, 30);
        check(net4.established && tcp4.isEstablished(),
                "established after challenge ACK recovery");

        // Stale RST (ack for an old ISN) during SYN must not close.
        FakeNet net5 = new FakeNet();
        TcpClient tcp5 = new TcpClient(net5, net5, OUR_MAC, OUR_IP, PEER_IP,
                8080, 40000, PEER_MAC, 20000);
        tcp5.start(0);
        tcp5.onFrame(peerArpReply(), 42, 10);
        byte[] staleRst = peerTcp(9000, 11111, 0x14, new byte[0]);
        tcp5.onFrame(staleRst, staleRst.length, 20);
        check(!tcp5.isClosed(), "stale RST during SYN ignored");

        // v27 SYN compatibility ladder: wscale -> MSS-only ->
        // no-options, rotating local port each step.
        FakeNet net6 = new FakeNet();
        TcpClient tcp6 = new TcpClient(net6, net6, OUR_MAC, OUR_IP, PEER_IP,
                8081, 41000, PEER_MAC, 30000);
        tcp6.start(0);
        tcp6.onFrame(peerArpReply(), 42, 10);
        check("mss+wscale".equals(tcp6.synMode()), "syn phase0 wscale");
        check(((net6.last()[14 + 20 + 12] >> 4) & 0xf) == 7,
                "syn phase0 header 28");
        for (int i = 1; i <= 6; i++) tcp6.tick(10 + i * 500L);
        check("mss-only".equals(tcp6.synMode())
                && tcp6.localPort() == 41001, "syn fallback mss-only+port");
        check(((net6.last()[14 + 20 + 12] >> 4) & 0xf) == 6,
                "syn phase1 header 24");
        for (int i = 7; i <= 13; i++) tcp6.tick(10 + i * 500L);
        check("no-options".equals(tcp6.synMode())
                && tcp6.localPort() == 41002, "syn fallback no-options+port");
        check(((net6.last()[14 + 20 + 12] >> 4) & 0xf) == 5,
                "syn phase2 header 20");
        // SYN-ACK on rotated port establishes; diag recorded.
        byte[] synAck = peerTcp(9000, TcpClient.s32(net6.last(), 14 + 20 + 4) + 1,
                0x12, new byte[0]);
        TcpClient.put16(synAck, 14 + 20, 8081);
        TcpClient.put16(synAck, 14 + 20 + 2, 41002);
        tcp6.onFrame(synAck, synAck.length, 7000);
        check(net6.established, "established after syn fallback");
        check(tcp6.lastPeerTcpDiag().contains("flags=0x12"),
                "syn-ack diag recorded");

        if (failures > 0) {
            System.out.println("NcmTcpTest: " + failures + " FAILURES");
            System.exit(1);
        }
        System.out.println("NcmTcpTest: ALL PASS");
    }
}
