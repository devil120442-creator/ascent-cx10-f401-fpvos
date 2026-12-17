import com.cx10.usbstream.HudData;
import com.cx10.usbstream.TSDemuxer;

import java.io.ByteArrayOutputStream;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;

/** Host test: live HUD packet + hud_v1 parse, TS HUD PID demux. */
public class HudPacketTest {
    static int failures = 0;

    static void check(String name, boolean ok) {
        System.out.println((ok ? "PASS " : "FAIL ") + name);
        if (!ok) failures++;
    }

    static final class W {
        final ByteArrayOutputStream o = new ByteArrayOutputStream();
        W u(long v, int n) {
            for (int i = 0; i < n; i++) o.write((int) (v >> (8 * i)) & 0xff);
            return this;
        }
        W flag(boolean b) { return u(b ? 1 : 0, 1); }
        W frac(float f) { return u(Float.floatToIntBits(f) & 0xffffffffL, 4); }
        W text(String s) throws Exception {
            byte[] b = s.getBytes("UTF-8");
            u(b.length, 2);
            o.write(b, 0, b.length);
            return this;
        }
        byte[] bytes() { return o.toByteArray(); }
    }

    static byte[] hudV1() throws Exception {
        W w = new W();
        w.flag(true).flag(true).flag(true).u(2, 4).text("LINK OK");
        for (int side = 0; side < 2; side++) {
            w.flag(true).flag(side == 0).flag(true).flag(side == 0)
                    .flag(false);
            for (float f : new float[]{0.8f, 1f, 1f, 0.9f, 0.7f,
                    0.6f, 0.4f, 1f}) w.frac(f);
            if (side == 0) {
                w.text("16.80").text("V").text("12.3").text("A")
                        .text("ARMED").text("CELL").text("SAG")
                        .text("ACRO").text("55C");
            } else {
                w.text("42").text("km/h").text("120").text("m")
                        .text("").text("RC").text("VIDEO")
                        .text("5658 MHz").text("25 Mbps");
            }
        }
        w.flag(false).u(1, 2);
        w.u(1, 2).flag(true).flag(true).frac(0.5f)
                .text("CELL").text("4.20").text("V").u(2, 1)
                .text("0").text("5");
        w.u(12, 1); // text scale
        for (int side = 0; side < 2; side++) {
            w.text(side == 0 ? " 500mW" : " 40C").text("")
                    .text("").text(side == 0 ? "DISARMED" : "");
            w.flag(side == 0).flag(true).flag(false).flag(false);
            w.frac(0.75f);
            for (int a : new int[]{0, 1, 0, 0, 0, 0, 0}) w.u(a, 1);
        }
        w.u(1, 1); // ARENA
        for (int side = 0; side < 2; side++) {
            w.u(1, 1).frac(0.1f).frac(0.04f).u(2, 1);
            w.frac(0.5f).frac(0f).frac(0.9f).frac(1f);
            w.frac(0.25f).frac(1f).frac(1f).frac(0f);
            w.u(1, 1).frac(0.2f).frac(0.07f)
                    .text(side == 0 ? "12ms" : "LINK 80%")
                    .frac(0f).frac(0.9f).frac(1f)
                    .text(side == 0 ? "" : "STANDBY | ")
                    .frac(1f).frac(0.75f).frac(0.2f);
        }
        return w.bytes();
    }

    static byte[] packet(byte[] hud) throws Exception {
        ByteArrayOutputStream o = new ByteArrayOutputStream();
        o.write("CX10HUD1".getBytes("US-ASCII"));
        o.write(1);
        o.write(1 | 2 | 4); // fresh + BF enabled + grid
        o.write(0); o.write(0);
        W h = new W();
        h.u(42, 4).u(123456789L, 8).u(hud.length, 4)
                .u(53 * 20 * 2, 4).u(5, 2).u(0, 2);
        byte[] hb = h.bytes();
        o.write(hb, 0, hb.length);
        o.write(hud, 0, hud.length);
        for (int i = 0; i < 53 * 20; i++) {
            int glyph = i == 0 ? 'A' : i == 53 * 20 - 1 ? 0x1234 : 32;
            o.write(glyph & 0xff);
            o.write((glyph >> 8) & 0xff);
        }
        o.write("12:34".getBytes("UTF-8"));
        return o.toByteArray();
    }

    static byte[] tsPacket(int pid, boolean pusi, byte[] payload,
                           int off, int len) {
        byte[] pkt = new byte[188];
        Arrays.fill(pkt, (byte) 0xff);
        pkt[0] = 0x47;
        pkt[1] = (byte) ((pusi ? 0x40 : 0) | ((pid >> 8) & 0x1f));
        pkt[2] = (byte) pid;
        if (len == 184) {
            pkt[3] = 0x10;
            System.arraycopy(payload, off, pkt, 4, len);
        } else {
            pkt[3] = 0x30;
            int stuffing = 184 - len - 1;
            pkt[4] = (byte) stuffing;
            if (stuffing > 0) pkt[5] = 0;
            System.arraycopy(payload, off, pkt, 5 + stuffing, len);
        }
        return pkt;
    }

    static byte[] pes(int streamId, byte[] payload, long pts90) {
        ByteArrayOutputStream o = new ByteArrayOutputStream();
        o.write(0); o.write(0); o.write(1); o.write(streamId);
        int pesLen = streamId == 0xe0 ? 0 : 3 + 5 + payload.length;
        o.write((pesLen >> 8) & 0xff); o.write(pesLen & 0xff);
        o.write(0x80); o.write(0x80); o.write(5);
        o.write((int) (0x20 | (((pts90 >> 30) & 7) << 1) | 1));
        o.write((int) (pts90 >> 22) & 0xff);
        o.write((int) ((((pts90 >> 15) & 0x7f) << 1) | 1));
        o.write((int) (pts90 >> 7) & 0xff);
        o.write((int) (((pts90 & 0x7f) << 1) | 1));
        o.write(payload, 0, payload.length);
        return o.toByteArray();
    }

    static byte[] tsStream(int pid, byte[] pesBytes) {
        ByteArrayOutputStream o = new ByteArrayOutputStream();
        int off = 0;
        boolean first = true;
        while (off < pesBytes.length) {
            int len = Math.min(184, pesBytes.length - off);
            byte[] pkt = tsPacket(pid, first, pesBytes, off, len);
            o.write(pkt, 0, pkt.length);
            off += len;
            first = false;
        }
        return o.toByteArray();
    }

    public static void main(String[] args) throws Exception {
        byte[] pkt = packet(hudV1());
        HudData.Packet p = HudData.parse(pkt, 1000000);
        check("sequence/capture", p.sequence == 42
                && p.captureUs == 123456789L && p.ptsUs == 1000000);
        check("flags/clock", p.osdFresh && p.bfEnabled
                && "12:34".equals(p.clock));
        check("hud head", p.enabled && p.theme == 2
                && "LINK OK".equals(p.status) && p.textScale == 12);
        check("left panel", "16.80".equals(p.panels[0].primary)
                && "ARMED".equals(p.panels[0].state)
                && p.panels[0].recording && p.panels[0].recDot
                && p.panels[0].detail2Alert == 1);
        check("right panel", "42".equals(p.panels[1].primary)
                && "km/h".equals(p.panels[1].primaryUnit));
        check("metric", p.metrics.size() == 1
                && "4.20".equals(p.metrics.get(0).value)
                && p.metrics.get(0).scale.size() == 2);
        check("arena", p.arenaStyle == 1
                && p.arenaPanels[1].rows.size() == 1
                && "LINK 80%".equals(p.arenaPanels[1].rows.get(0).text.text)
                && "STANDBY | ".equals(p.arenaPanels[1].rows.get(0).lead.text)
                && p.arenaPanels[0].bars.get(0).parts.size() == 2);
        check("grid", p.grid != null && p.grid[0] == 'A'
                && p.grid[53 * 20 - 1] == 0x1234);

        boolean rejected = false;
        try {
            byte[] bad = pkt.clone();
            bad[0] = 'X';
            HudData.parse(bad, 0);
        } catch (IllegalArgumentException e) {
            rejected = true;
        }
        check("bad magic rejected", rejected);

        // TS demux: video PES PTS, then HUD PES split over packets,
        // fed in odd-sized chunks; order and PTS must survive.
        final List<String> events = new ArrayList<>();
        final List<byte[]> hudOut = new ArrayList<>();
        TSDemuxer demux = new TSDemuxer(new TSDemuxer.Listener() {
            public void onVideoData(byte[] d, int off, int len) {
                events.add("video:" + len);
            }
            public void onAudioData(byte[] d, int off, int len) {
                events.add("audio:" + len);
            }
            public void onVideoPts(long pts90) {
                events.add("vpts:" + pts90);
            }
            public void onHudData(byte[] d, long pts90) {
                events.add("hud:" + pts90 + ":" + d.length);
                hudOut.add(d);
            }
        });
        byte[] videoPes = pes(0xe0, new byte[]{0, 0, 0, 1, 0x26, 1, 2, 3},
                90000);
        byte[] hudPes = pes(0xbd, pkt, 94500);
        ByteArrayOutputStream stream = new ByteArrayOutputStream();
        byte[] v = tsStream(TSDemuxer.VIDEO_PID, videoPes);
        byte[] h = tsStream(TSDemuxer.HUD_PID, hudPes);
        stream.write(v, 0, v.length);
        stream.write(h, 0, h.length);
        byte[] all = stream.toByteArray();
        for (int off = 0; off < all.length; off += 100) {
            demux.feed(all, off, Math.min(100, all.length - off));
        }
        check("ts events order", events.size() == 3
                && "vpts:90000".equals(events.get(0))
                && events.get(1).startsWith("video:")
                && ("hud:94500:" + pkt.length).equals(events.get(2)));
        check("ts hud payload", hudOut.size() == 1
                && Arrays.equals(hudOut.get(0), pkt)
                && demux.hudPackets > 10);

        // Partial HUD interrupted by video is discarded, not parsed.
        final int[] hudCount = {0};
        TSDemuxer demux2 = new TSDemuxer(new TSDemuxer.Listener() {
            public void onVideoData(byte[] d, int off, int len) { }
            public void onAudioData(byte[] d, int off, int len) { }
            public void onHudData(byte[] d, long pts90) { hudCount[0]++; }
        });
        byte[] partial = tsPacket(TSDemuxer.HUD_PID, true, hudPes, 0, 184);
        demux2.feed(partial, 0, partial.length);
        demux2.feed(v, 0, v.length);
        byte[] rest = tsStream(TSDemuxer.HUD_PID,
                Arrays.copyOfRange(hudPes, 184, hudPes.length));
        // Continuation packets without PUSI after the discard.
        for (int off = 0; off < rest.length; off += 188) {
            rest[off + 1] &= ~0x40;
        }
        demux2.feed(rest, 0, rest.length);
        check("partial hud discarded", hudCount[0] == 0);

        // v2 packet: trick section appended after the clock.
        check("v1 trick null", p.trick == null);
        {
            W t = new W();
            t.flag(true).flag(true).flag(false).flag(true)
                    .flag(true).u(0, 1).u(3, 1).u(2, 1);
            int[] fields = {1234, 2000, 7, 3, 450, 4000, 2500,
                    300, 4, 2, 1, 120, 900, 5, 334, 800, -1,
                    10000, 0, 0, 3};
            for (int f : fields) t.u(f & 0xffffffffL, 4);
            t.text("BACKFLIP x2").text("TRIPLE");
            byte[] trick = t.bytes();
            byte[] v2 = Arrays.copyOf(pkt, pkt.length + trick.length);
            System.arraycopy(trick, 0, v2, pkt.length, trick.length);
            v2[8] = 2;                 // version
            v2[9] |= 8;                // trick present
            v2[34] = (byte) trick.length;
            v2[35] = (byte) (trick.length >> 8);
            HudData.Packet q = HudData.parse(v2, 0);
            check("v2 trick", q.trick != null && q.trick.on
                    && q.trick.flying && q.trick.newBest
                    && q.trick.score == 1234 && q.trick.best == 2000
                    && q.trick.comboMult == 3
                    && q.trick.comboLeftMs == 2500
                    && q.trick.lastPoints == 300
                    && "BACKFLIP x2".equals(q.trick.lastName)
                    && "TRIPLE".equals(q.trick.bestTrick)
                    && q.trick.summaryAgeMs == -1);
            boolean rejected2 = false;
            try {
                byte[] bad = v2.clone();
                bad[34] = (byte) (trick.length - 1);
                HudData.parse(bad, 0);
            } catch (IllegalArgumentException e) {
                rejected2 = true;
            }
            check("v2 bad trick_len rejected", rejected2);
        }

        System.out.println(failures == 0 ? "ALL PASS" : failures + " FAIL");
        if (failures != 0) System.exit(1);
    }
}
