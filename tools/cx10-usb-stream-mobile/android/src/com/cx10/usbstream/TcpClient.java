package com.cx10.usbstream;

import java.io.IOException;

/**
 * Minimal ARP + IPv4 + TCP client for one point-to-point Ethernet
 * link (the CX10 CDC-NCM gadget at 192.168.3.1), pure Java so it can
 * be host-tested with a fake transport. It exists because some
 * Android kernels (Xiaomi Pad 5, 4.14 generation) enumerate the
 * goggles' CDC-NCM but never create a network interface the system
 * will use, so the app speaks NCM itself over the USB host API and
 * needs its own tiny stack above the Ethernet frames.
 *
 * Deliberately small: one connection, in-order delivery only (a gap
 * gets a duplicate ACK and the peer retransmits; USB bulk is
 * reliable, so gaps mean we dropped something), no SACK, no window
 * scaling (64 KiB window over a ~1 ms USB RTT is far above the
 * stream bitrate), payload delivered synchronously to the listener
 * so the advertised window is always honest.
 *
 * All methods run on the caller's single worker thread; tick() must
 * be called regularly (the USB read timeout drives it) for ARP/SYN/
 * request retransmission, delayed ACK flush and keepalive.
 */
public final class TcpClient {

    public interface Sender {
        void sendFrame(byte[] ethFrame) throws IOException;
    }

    public interface Listener {
        void onPayload(byte[] data, int off, int len) throws IOException;
        void onEstablished();
    }

    private static final int ETH_ARP = 0x0806;
    private static final int ETH_IPV4 = 0x0800;
    private static final int WINDOW = 65535;
    private static final int OUR_MSS = 1460;

    private static final int ST_ARP = 0;
    private static final int ST_SYN = 1;
    private static final int ST_ESTABLISHED = 2;
    private static final int ST_CLOSED = 3;

    private final Sender sender;
    private final Listener listener;
    private final byte[] ourMac;
    private final byte[] ourIp;
    private final byte[] peerIp;
    private final int peerPort;
    private int localPort;
    private final byte[] fallbackPeerMac;

    private int state = ST_ARP;
    private byte[] peerMac;
    private boolean arpResolved;

    private int isn;
    private int sndUna;
    private int sndNxt;
    private int rcvNxt;
    private int ipId;

    private byte[] request;
    private int requestSeq;
    private boolean requestAcked;
    private long lastRequestMs;

    private long startMs;
    private long lastArpMs;
    private long lastSynMs;
    private int synRetries;
    private long lastRxMs;
    private long lastKeepaliveMs;

    private int ackPendingBytes;
    private long ackPendingSinceMs;

    // v20 send path (screen -> goggles): queued payload not yet
    // assigned sequence numbers, plus the unacked tail kept for
    // retransmission. Sequence numbers are assigned at send time,
    // so dropping queued access units (backpressure) never breaks
    // the byte stream; the next keyframe simply follows whatever
    // was already sent.
    private final java.util.ArrayDeque<byte[]> sendQueue =
            new java.util.ArrayDeque<>();
    private int sendQueueBytes;
    private byte[] unacked = new byte[0];
    private int peerWindow = 65535;
    private int peerWindowScale;
    private long lastAckProgressMs;
    private long rtoMs = 500;
    private boolean offeredWindowScale;
    // v27 SYN compatibility ladder: 0=MSS+WScale (v26), 1=MSS only
    // (v25, field-proven to connect), 2=no options. Each step also
    // rotates local port + ISN so a stale TIME_WAIT / half-open
    // incarnation on the goggles (pc_screen backlog=1, one sender)
    // cannot swallow every SYN of the new attempt.
    private int synPhase;
    private String lastPeerTcpDiag = "none";
    public int peerWindowBytes() { return peerWindow; }
    public int inFlightBytes() { return sndNxt - sndUna; }
    public synchronized int queuedBytes() { return sendQueueBytes; }
    public synchronized int unackedBytes() { return unacked.length; }
    public long ackAgeMs(long nowMs) {
        return lastAckProgressMs == 0 ? -1 : nowMs - lastAckProgressMs;
    }
    public long txPayloadBytes;
    public long retransmits;

    public String closeReason;
    public long rxFrames;
    public long txFrames;
    public long rxPayloadBytes;
    public long dupAcksSent;
    public long gapsSeen;

    public TcpClient(Sender sender, Listener listener,
                     byte[] ourMac, byte[] ourIp, byte[] peerIp,
                     int peerPort, int localPort,
                     byte[] fallbackPeerMac, int isn) {
        this.sender = sender;
        this.listener = listener;
        this.ourMac = ourMac.clone();
        this.ourIp = ourIp.clone();
        this.peerIp = peerIp.clone();
        this.peerPort = peerPort;
        this.localPort = localPort;
        this.fallbackPeerMac = fallbackPeerMac != null ? fallbackPeerMac.clone() : null;
        this.peerMac = this.fallbackPeerMac;
        this.isn = isn;
        this.sndUna = isn;
        this.sndNxt = isn;
    }

    public void setRequest(byte[] request) {
        this.request = request.clone();
    }

    /** Queue payload for sending once established (thread-safe). */
    public synchronized void queueSend(byte[] data, int off, int len) {
        if (state == ST_CLOSED || len <= 0) return;
        byte[] copy = new byte[len];
        System.arraycopy(data, off, copy, 0, len);
        sendQueue.add(copy);
        sendQueueBytes += len;
    }

    /** Queued + unacked bytes; the caller's backpressure signal. */
    public synchronized int backlogBytes() {
        return sendQueueBytes + unacked.length;
    }

    /** Drop queued (unsent) payload; unacked bytes stay. */
    public synchronized void dropQueued() {
        sendQueue.clear();
        sendQueueBytes = 0;
    }

    // Send as much queued payload as the peer window allows.
    // Called from tick()/onFrame() on the USB worker thread.
    private void pumpSend(long nowMs) throws IOException {
        if (state != ST_ESTABLISHED) return;
        while (!sendQueue.isEmpty()) {
            int inFlight = sndNxt - sndUna;
            int room = peerWindow - inFlight;
            if (room <= 0) return;
            byte[] head = sendQueue.peek();
            int n = Math.min(Math.min(head.length, OUR_MSS), room);
            sendTcp(sndNxt, rcvNxt, 0x18, head, 0, n);
            // Keep the sent bytes until ACKed (retransmit tail).
            byte[] grown = new byte[unacked.length + n];
            System.arraycopy(unacked, 0, grown, 0, unacked.length);
            System.arraycopy(head, 0, grown, unacked.length, n);
            unacked = grown;
            sndNxt += n;
            txPayloadBytes += n;
            sendQueueBytes -= n;
            if (n == head.length) {
                sendQueue.poll();
            } else {
                byte[] rest = new byte[head.length - n];
                System.arraycopy(head, n, rest, 0, rest.length);
                sendQueue.poll();
                sendQueue.addFirst(rest);
            }
            if (lastAckProgressMs == 0) lastAckProgressMs = nowMs;
        }
    }

    public boolean isEstablished() {
        return state == ST_ESTABLISHED;
    }

    public boolean isClosed() {
        return state == ST_CLOSED;
    }

    public String stateName() {
        switch (state) {
            case ST_ARP: return "ARP";
            case ST_SYN: return "SYN";
            case ST_ESTABLISHED: return "已連線";
            default: return "已關閉";
        }
    }

    public byte[] peerMac() {
        return peerMac;
    }

    public boolean arpResolved() {
        return arpResolved;
    }

    public long lastRxMs() {
        return lastRxMs;
    }

    public int synRetries() {
        return synRetries;
    }

    public int localPort() {
        return localPort;
    }

    public String synMode() {
        return synPhase == 0 ? "mss+wscale"
                : synPhase == 1 ? "mss-only" : "no-options";
    }

    public String lastPeerTcpDiag() {
        return lastPeerTcpDiag;
    }

    public void start(long nowMs) throws IOException {
        startMs = nowMs;
        lastRxMs = nowMs;
        sendArpRequest(nowMs);
    }

    // ---- timers ------------------------------------------------------------

    public void tick(long nowMs) throws IOException {
        if (state == ST_ARP) {
            if (nowMs - lastArpMs >= 500) {
                if (nowMs - startMs >= 3000 && peerMac != null) {
                    // No ARP reply but the gadget MAC is known from its
                    // rootfs config; try SYN anyway. Our ARP requests
                    // already taught the goggles our MAC/IP, and we
                    // keep answering its ARP requests below.
                    sendSyn(nowMs);
                } else if (nowMs - startMs >= 8000) {
                    close("ARP 無回應（眼鏡未開機、線材或 USB 角色問題）");
                } else {
                    sendArpRequest(nowMs);
                }
            }
        } else if (state == ST_SYN) {
            if (nowMs - lastSynMs >= 500) {
                synRetries++;
                if (synRetries == 6 || synRetries == 13) {
                    // Compatibility fallback (v27): v26 added the
                    // Window Scale option and the field unit then
                    // never answered SYN (rx=1 = ARP only), while
                    // v25 MSS-only connected. Degrade options and
                    // rotate the 4-tuple to escape any stale
                    // incarnation held by the single-sender
                    // receiver.
                    synPhase++;
                    localPort = localPort >= 60999 ? 40000 : localPort + 1;
                    isn += 0x10000;
                    offeredWindowScale = false;
                    peerWindowScale = 0;
                    sendSynSegment(nowMs);
                } else if (synRetries > 20) {
                    close("TCP SYN 無回應 port=" + peerPort
                            + " arp=" + arpResolved
                            + " rx=" + rxFrames + " tx=" + txFrames
                            + " synMode=" + synMode()
                            + " localPort=" + localPort
                            + " lastPeerTcp=" + lastPeerTcpDiag
                            + "（arp=false/rx=0=眼鏡網路未回應或介面被佔；"
                            + "arp=true 且 lastPeerTcp=none=服務未 ON 或"
                            + "上一 session 未結束，請 PC 螢幕 OFF/ON）");
                } else {
                    sendSynSegment(nowMs);
                }
            }
        } else if (state == ST_ESTABLISHED) {
            if (request != null && !requestAcked
                    && nowMs - lastRequestMs >= 1000) {
                sendRequest(nowMs); // retransmit, same sequence
            }
            if (ackPendingBytes > 0 && nowMs - ackPendingSinceMs >= 10) {
                sendAck();
            }
            pumpSend(nowMs);
            if (unacked.length > 0 && lastAckProgressMs > 0
                    && nowMs - lastAckProgressMs >= rtoMs) {
                // RTO / persist probe: resend only the first
                // unacked segment (v25 resent the whole tail,
                // which can flood a stalled receiver and make
                // ACK recovery worse). Back off 500->2000 ms;
                // ACK progress resets rtoMs below.
                lastAckProgressMs = nowMs;
                rtoMs = Math.min(rtoMs * 2, 2000);
                retransmits++;
                int n = Math.min(OUR_MSS, unacked.length);
                sendTcp(sndUna, rcvNxt, 0x18, unacked, 0, n);
            }
            if (nowMs - lastRxMs >= 10000
                    && nowMs - lastKeepaliveMs >= 10000) {
                // Keepalive probe: old sequence elicits an ACK from
                // the peer, proving the path is still alive while we
                // wait for a keyframe. Not a failure by itself.
                lastKeepaliveMs = nowMs;
                sendTcp(sndNxt - 1, rcvNxt, 0x10, null, 0, 0);
            }
        }
    }

    // ---- receive -----------------------------------------------------------

    public void onFrame(byte[] frame, int len, long nowMs) throws IOException {
        if (len < 14 || state == ST_CLOSED) {
            return;
        }
        rxFrames++;
        int ethType = u16(frame, 12);
        if (ethType == ETH_ARP) {
            onArp(frame, len, nowMs);
        } else if (ethType == ETH_IPV4) {
            onIpv4(frame, len, nowMs);
        }
    }

    private void onArp(byte[] f, int len, long nowMs) throws IOException {
        if (len < 14 + 28) return;
        int op = u16(f, 14 + 6);
        byte[] senderMac = slice(f, 14 + 8, 6);
        byte[] senderIp = slice(f, 14 + 14, 4);
        byte[] targetIp = slice(f, 14 + 24, 4);
        if (eq(senderIp, peerIp)) {
            peerMac = senderMac;
            arpResolved = true;
            lastRxMs = nowMs;
            if (state == ST_ARP && op == 2) {
                sendSyn(nowMs);
                return;
            }
        }
        if (op == 1 && eq(targetIp, ourIp)) {
            // Answer the goggles' ARP request for us.
            byte[] reply = new byte[14 + 28];
            System.arraycopy(senderMac, 0, reply, 0, 6);
            System.arraycopy(ourMac, 0, reply, 6, 6);
            put16(reply, 12, ETH_ARP);
            int o = 14;
            put16(reply, o, 1);      // Ethernet
            put16(reply, o + 2, ETH_IPV4);
            reply[o + 4] = 6;
            reply[o + 5] = 4;
            put16(reply, o + 6, 2);  // reply
            System.arraycopy(ourMac, 0, reply, o + 8, 6);
            System.arraycopy(ourIp, 0, reply, o + 14, 4);
            System.arraycopy(senderMac, 0, reply, o + 18, 6);
            System.arraycopy(senderIp, 0, reply, o + 24, 4);
            send(reply);
        }
    }

    private void onIpv4(byte[] f, int len, long nowMs) throws IOException {
        if (len < 14 + 20) return;
        int ihl = (f[14] & 0x0f) * 4;
        if ((f[14] >> 4) != 4 || ihl < 20 || 14 + ihl > len) return;
        int total = u16(f, 14 + 2);
        if (total < ihl || 14 + total > len) {
            total = len - 14; // tolerate padding-only mismatch
            if (total < ihl) return;
        }
        if ((f[14 + 6] & 0x3f) != 0 || f[14 + 7] != 0) return; // fragmented
        if (f[14 + 9] != 6) return; // not TCP
        if (!eq(slice(f, 14 + 16, 4), ourIp)) return;
        if (!eq(slice(f, 14 + 12, 4), peerIp)) return;
        // Learn the peer MAC from the frame itself as a fallback.
        if (!arpResolved) {
            peerMac = slice(f, 6, 6);
        }
        onTcp(f, 14 + ihl, 14 + total, nowMs);
    }

    private void onTcp(byte[] f, int off, int end, long nowMs) throws IOException {
        if (end - off < 20) return;
        int srcPort = u16(f, off);
        int dstPort = u16(f, off + 2);
        if (srcPort == peerPort) {
            int fl = f[off + 13] & 0xff;
            int doff = ((f[off + 12] >> 4) & 0x0f) * 4;
            StringBuilder optHex = new StringBuilder();
            for (int i = off + 20; i < Math.min(end, off + doff); i++) {
                optHex.append(String.format("%02x", f[i] & 0xff));
            }
            lastPeerTcpDiag = "src=" + srcPort + " dst=" + dstPort
                    + " flags=0x" + Integer.toHexString(fl)
                    + " seq=" + s32(f, off + 4)
                    + " ack=" + s32(f, off + 8)
                    + " ackDelta=" + (s32(f, off + 8) - (isn + 1))
                    + " win=" + u16(f, off + 14)
                    + " opts=" + (optHex.length() == 0 ? "-" : optHex);
        }
        if (srcPort != peerPort || dstPort != localPort) return;
        int seq = s32(f, off + 4);
        int ack = s32(f, off + 8);
        int dataOff = ((f[off + 12] >> 4) & 0x0f) * 4;
        if (dataOff < 20 || off + dataOff > end) return;
        int flags = f[off + 13] & 0xff;
        boolean syn = (flags & 0x02) != 0;
        boolean ackFlag = (flags & 0x10) != 0;
        boolean fin = (flags & 0x01) != 0;
        boolean rst = (flags & 0x04) != 0;
        boolean psh = (flags & 0x08) != 0;
        int payloadOff = off + dataOff;
        int payloadLen = end - payloadOff;
        lastRxMs = nowMs;

        if (state == ST_SYN && rst) {
            if (ackFlag && ack == isn + 1) {
                close("對端 RST（串流服務未啟動或已關閉）");
            }
            // RST for some older incarnation of this 4-tuple: it
            // cleared that socket; keep retransmitting our SYN.
            return;
        }
        if (rst) {
            close("對端 RST（串流服務未啟動或已關閉）");
            return;
        }

        if (state == ST_SYN) {
            if (ackFlag && !syn && ack != isn + 1) {
                // Challenge ACK from a previous incarnation of this
                // 4-tuple still alive / in TIME_WAIT on the goggles
                // (seen on Pad 5 v4: reconnect-for-keyframe reused
                // local port 40000, ARP answered but every SYN was
                // dropped and the app sat in SYN over a stale frame).
                // RFC 793: answer with RST whose sequence is the
                // ACK field, which kills the old socket, then retry
                // with a fresh ISN instead of ignoring it forever.
                sendTcp(ack, 0, 0x04, null, 0, 0);
                isn += 0x10000;
                synRetries = 0;
                sendSynSegment(nowMs);
                return;
            }
            if (syn && ackFlag && ack == isn + 1) {
                // SYN window is unscaled; later windows are
                // shifted by the wscale option negotiated here.
                peerWindow = u16(f, off + 14);
                int opt = off + 20;
                while (opt + 1 < payloadOff) {
                    int kind = f[opt] & 0xff;
                    if (kind == 0) break;
                    if (kind == 1) { opt++; continue; }
                    int olen = f[opt + 1] & 0xff;
                    if (olen < 2 || opt + olen > payloadOff) break;
                    if (kind == 3 && olen == 3 && offeredWindowScale) {
                        // RFC 7323: scaling only if both SYNs
                        // carried the option. Applying a scale we
                        // never offered overshoots the receive
                        // window and ACKs stall at the edge.
                        peerWindowScale = Math.min(f[opt + 2] & 0xff, 14);
                    }
                    opt += olen;
                }
                lastAckProgressMs = nowMs;
                rcvNxt = seq + 1;
                sndUna = ack;
                sndNxt = ack;
                state = ST_ESTABLISHED;
                listener.onEstablished();
                sendAck();
                if (request != null) {
                    requestSeq = sndNxt;
                    sendRequest(nowMs);
                    sndNxt += request.length;
                }
            }
            return;
        }
        if (state != ST_ESTABLISHED) {
            return;
        }

        peerWindow = u16(f, off + 14) << peerWindowScale;
        if (ackFlag && seqAfter(ack, sndUna) && !seqAfter(ack, sndNxt)) {
            int acked = ack - sndUna;
            sndUna = ack;
            lastAckProgressMs = nowMs;
            rtoMs = 500;
            if (acked >= unacked.length) {
                unacked = new byte[0];
            } else if (acked > 0) {
                byte[] rest = new byte[unacked.length - acked];
                System.arraycopy(unacked, acked, rest, 0, rest.length);
                unacked = rest;
            }
            if (request != null && !seqAfter(requestSeq + request.length, ack)) {
                requestAcked = true;
            }
            pumpSend(nowMs);
        }

        if (payloadLen > 0 || fin) {
            int segSeq = seq;
            int pOff = payloadOff;
            int pLen = payloadLen;
            if (seqBefore(segSeq, rcvNxt)) {
                int overlap = rcvNxt - segSeq;
                if (overlap >= pLen + (fin ? 1 : 0)) {
                    sendAck(); // pure retransmit
                    return;
                }
                pOff += overlap;
                pLen -= overlap;
                segSeq = rcvNxt;
                fin = fin && overlap <= payloadLen;
            }
            if (segSeq != rcvNxt) {
                gapsSeen++;
                dupAcksSent++;
                sendAck(); // duplicate ACK, peer retransmits the gap
                return;
            }
            if (pLen > 0) {
                rxPayloadBytes += pLen;
                listener.onPayload(f, pOff, pLen);
                rcvNxt += pLen;
                if (ackPendingBytes == 0) {
                    ackPendingSinceMs = nowMs;
                }
                ackPendingBytes += pLen;
                if (psh || ackPendingBytes >= OUR_MSS) {
                    sendAck();
                }
            }
            if (fin) {
                rcvNxt += 1;
                sendAck();
                close("對端結束串流（FIN）");
            }
        }
    }

    // ---- send --------------------------------------------------------------

    private void sendArpRequest(long nowMs) throws IOException {
        lastArpMs = nowMs;
        byte[] req = new byte[14 + 28];
        for (int i = 0; i < 6; i++) req[i] = (byte) 0xff;
        System.arraycopy(ourMac, 0, req, 6, 6);
        put16(req, 12, ETH_ARP);
        int o = 14;
        put16(req, o, 1);
        put16(req, o + 2, ETH_IPV4);
        req[o + 4] = 6;
        req[o + 5] = 4;
        put16(req, o + 6, 1); // request
        System.arraycopy(ourMac, 0, req, o + 8, 6);
        System.arraycopy(ourIp, 0, req, o + 14, 4);
        // target MAC zero
        System.arraycopy(peerIp, 0, req, o + 24, 4);
        send(req);
    }

    private void sendSyn(long nowMs) throws IOException {
        state = ST_SYN;
        synRetries = 0;
        sendSynSegment(nowMs);
    }

    private void sendSynSegment(long nowMs) throws IOException {
        lastSynMs = nowMs;
        sndUna = isn;
        sndNxt = isn + 1;
        sendTcp(isn, 0, 0x02, null, 0, 0); // SYN, MSS option added inside
    }

    private void sendRequest(long nowMs) throws IOException {
        lastRequestMs = nowMs;
        sendTcp(requestSeq, rcvNxt, 0x18, request, 0, request.length);
    }

    private void sendAck() throws IOException {
        ackPendingBytes = 0;
        sendTcp(sndNxt, rcvNxt, 0x10, null, 0, 0);
    }

    /** Best-effort FIN; the USB link may already be gone. */
    public void close(long nowMs) {
        if (state == ST_ESTABLISHED) {
            try {
                sendTcp(sndNxt, rcvNxt, 0x11, null, 0, 0);
            } catch (IOException ignored) { }
        }
        if (state != ST_CLOSED) {
            state = ST_CLOSED;
            if (closeReason == null) closeReason = "本端關閉";
        }
    }

    private void close(String reason) {
        state = ST_CLOSED;
        closeReason = reason;
    }

    private void sendTcp(int seq, int ack, int flags,
                         byte[] payload, int pOff, int pLen) throws IOException {
        boolean syn = (flags & 0x02) != 0;
        int headerLen = 20 + (syn ? (synPhase == 0 ? 8 : synPhase == 1 ? 4 : 0) : 0);
        int tcpLen = headerLen + pLen;
        int ipLen = 20 + tcpLen;
        byte[] frame = new byte[14 + ipLen];
        System.arraycopy(peerMac, 0, frame, 0, 6);
        System.arraycopy(ourMac, 0, frame, 6, 6);
        put16(frame, 12, ETH_IPV4);
        int ip = 14;
        frame[ip] = 0x45;
        put16(frame, ip + 2, ipLen);
        put16(frame, ip + 4, ipId++ & 0xffff);
        put16(frame, ip + 6, 0x4000); // DF
        frame[ip + 8] = 64;
        frame[ip + 9] = 6;
        System.arraycopy(ourIp, 0, frame, ip + 12, 4);
        System.arraycopy(peerIp, 0, frame, ip + 16, 4);
        put16(frame, ip + 10, checksum(frame, ip, 20));
        int tcp = ip + 20;
        put16(frame, tcp, localPort);
        put16(frame, tcp + 2, peerPort);
        put32(frame, tcp + 4, seq);
        put32(frame, tcp + 8, ack);
        frame[tcp + 12] = (byte) ((headerLen / 4) << 4);
        frame[tcp + 13] = (byte) flags;
        put16(frame, tcp + 14, WINDOW);
        if (syn && synPhase < 2) {
            frame[tcp + 20] = 2; // MSS
            frame[tcp + 21] = 4;
            put16(frame, tcp + 22, OUR_MSS);
            if (synPhase == 0) {
                offeredWindowScale = true;
                frame[tcp + 24] = 3; // Window Scale
                frame[tcp + 25] = 3;
                frame[tcp + 26] = 2; // shift 2
                frame[tcp + 27] = 1; // NOP pad
            }
        }
        if (pLen > 0) {
            System.arraycopy(payload, pOff, frame, tcp + headerLen, pLen);
        }
        put16(frame, tcp + 16, tcpChecksum(frame, tcp, tcpLen));
        send(frame);
    }

    private int tcpChecksum(byte[] frame, int tcpOff, int tcpLen) {
        long sum = 0;
        sum += u16(ourIp, 0) + u16(ourIp, 2);
        sum += u16(peerIp, 0) + u16(peerIp, 2);
        sum += 6 + tcpLen;
        sum += sumWords(frame, tcpOff, tcpLen);
        return fold(sum);
    }

    public static int checksum(byte[] b, int off, int len) {
        return fold(sumWords(b, off, len));
    }

    private static long sumWords(byte[] b, int off, int len) {
        long sum = 0;
        int i = off;
        int end = off + len;
        while (i + 1 < end) {
            sum += u16(b, i);
            i += 2;
        }
        if (i < end) {
            sum += (b[i] & 0xff) << 8;
        }
        return sum;
    }

    private static int fold(long sum) {
        while ((sum >> 16) != 0) {
            sum = (sum & 0xffff) + (sum >> 16);
        }
        return (int) (~sum & 0xffff);
    }

    private void send(byte[] frame) throws IOException {
        txFrames++;
        sender.sendFrame(frame);
    }

    // ---- helpers -----------------------------------------------------------

    public static int u16(byte[] b, int off) {
        return ((b[off] & 0xff) << 8) | (b[off + 1] & 0xff);
    }

    public static int s32(byte[] b, int off) {
        return (b[off] << 24) | ((b[off + 1] & 0xff) << 16)
                | ((b[off + 2] & 0xff) << 8) | (b[off + 3] & 0xff);
    }

    public static void put16(byte[] b, int off, int v) {
        b[off] = (byte) (v >> 8);
        b[off + 1] = (byte) v;
    }

    public static void put32(byte[] b, int off, int v) {
        b[off] = (byte) (v >> 24);
        b[off + 1] = (byte) (v >> 16);
        b[off + 2] = (byte) (v >> 8);
        b[off + 3] = (byte) v;
    }

    private static byte[] slice(byte[] b, int off, int len) {
        byte[] out = new byte[len];
        System.arraycopy(b, off, out, 0, len);
        return out;
    }

    private static boolean eq(byte[] a, byte[] b) {
        if (a.length != b.length) return false;
        for (int i = 0; i < a.length; i++) {
            if (a[i] != b[i]) return false;
        }
        return true;
    }

    /** Serial-number arithmetic (RFC 1982) for sequence comparison. */
    public static boolean seqAfter(int a, int b) {
        return a != b && (a - b) > 0;
    }

    public static boolean seqBefore(int a, int b) {
        return a != b && (a - b) < 0;
    }
}
