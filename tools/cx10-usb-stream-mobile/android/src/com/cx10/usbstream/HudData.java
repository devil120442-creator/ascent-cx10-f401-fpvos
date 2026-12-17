package com.cx10.usbstream;

import java.io.UnsupportedEncodingException;
import java.util.ArrayList;
import java.util.List;

/**
 * Parser for the CX10 live HUD packet (r113 source candidate,
 * dvr/live_hud.hpp) and the hud_v1 payload inside it
 * (kestrel_ui::hud_ipc::encode(HudData), little-endian:
 * flag = 1 byte, fraction = f32 in [0,1], text = u16 length +
 * UTF-8 bytes). Pure Java, host-testable.
 *
 * The current hud_v1 layout is tried first; the pre-rebase legacy
 * layout (detail1_quiet flag, recording text, 4 alerts, no arena)
 * is accepted as a fallback, mirroring the goggles' decode_data.
 */
public final class HudData {

    public static final class Panel {
        public boolean visible, picked, fresh, armed, primaryBlinkDim;
        public float shade, rule, block, dim = 1f, railDim = 1f;
        public float upperLevel, lowerLevel, stateOpacity;
        public String primary = "--", primaryUnit = "";
        public String secondary = "", secondaryUnit = "";
        public String state = "", stateOld = "";
        public String upperLabel = "", lowerLabel = "";
        public String detail1 = "", detail2 = "";
        public String detail1Tail = "", detail2Tail = "";
        public boolean recording, recDot, wifi, debug;
        public String recFailed = "";
        public float armFront; // 0..1 across the frame (arm wipe)
        public int detail1Alert, detail2Alert, lowerAlert, supplyAlert;
        public int primaryAlert, upperAlert, stateAlert;
    }

    public static final class Metric {
        public int id;
        public boolean valid, metered;
        public float level;
        public String label = "", value = "--", unit = "";
        public final List<String> scale = new ArrayList<>();
    }

    public static final class Span {
        public String text = "";
        public float r = 1f, g = 1f, b = 1f;
    }

    public static final class ArenaPart {
        public float value;
        public float r = 1f, g = 1f, b = 1f;
    }

    public static final class ArenaBar {
        public float y, height;
        public final List<ArenaPart> parts = new ArrayList<>();
    }

    public static final class ArenaRow {
        public float y, size = 0.07f;
        public final Span text = new Span();
        public final Span lead = new Span();
    }

    public static final class ArenaPanel {
        public final List<ArenaBar> bars = new ArrayList<>();
        public final List<ArenaRow> rows = new ArrayList<>();
    }

    /** Trick Score state (packet v2 trailing section, r115). */
    public static final class Trick {
        public boolean on, flying, summary, newBest, haveLast, statsPage;
        public int score, best, tricks;
        public int comboN, comboMult = 1, comboPoints;
        public int comboMs = 2500, comboLeftMs;
        public int lastPoints, lastKind = -1, lastTurns = 1, lastDir = 1;
        public int lastAgeMs = -1;
        public String lastName = "";
        public int bankedPoints, bankedN, bankedMult = 1, scoreBefore;
        public int bankedAgeMs = -1;
        public int summaryAgeMs = -1, summaryForMs = 10000;
        public int endedScore, endedTricks, endedBestCombo;
        public String bestTrick = "";
    }

    /** One decoded live HUD packet. */
    public static final class Packet {
        public long sequence;
        public long captureUs;
        public long ptsUs;       // TS PTS on the video timeline
        public long receivedMs;  // tablet wall clock at parse time
        public boolean osdFresh;
        public boolean bfEnabled; // Betaflight OSD on in the goggles
        public String clock = "";
        public Trick trick; // null on v1 packets (pre-r115)
        public int[] grid;        // 53x20 glyph codes, or null

        public boolean enabled = true, details = true, showStatus = true;
        public int theme;
        public String status = "";
        public final Panel[] panels = {new Panel(), new Panel()};
        public boolean simulated;
        public final List<Metric> metrics = new ArrayList<>();
        public int textScale = 10;
        public int arenaStyle;    // 0 canopy, 1 ARENA, 2 ARENA FULL
        public final ArenaPanel[] arenaPanels =
                {new ArenaPanel(), new ArenaPanel()};
    }

    private static final class Reader {
        private final byte[] in;
        private int at;

        Reader(byte[] in, int off, int len) {
            this.in = new byte[len];
            System.arraycopy(in, off, this.in, 0, len);
        }

        long u(int n) {
            if (at + n > in.length) {
                throw new IllegalArgumentException("truncated HUD packet");
            }
            long v = 0;
            for (int i = 0; i < n; i++) {
                v |= (long) (in[at++] & 0xff) << (8 * i);
            }
            return v;
        }

        boolean flag() {
            long v = u(1);
            if (v > 1) throw new IllegalArgumentException("invalid HUD flag");
            return v == 1;
        }

        float fraction() {
            float f = Float.intBitsToFloat((int) u(4));
            if (Float.isNaN(f) || f < 0f || f > 1f) {
                throw new IllegalArgumentException("invalid HUD fraction");
            }
            return f;
        }

        String text() {
            int n = (int) u(2);
            if (n > 128 || at + n > in.length) {
                throw new IllegalArgumentException("invalid HUD text length");
            }
            String s;
            try {
                s = new String(in, at, n, "UTF-8");
            } catch (UnsupportedEncodingException e) {
                s = "";
            }
            at += n;
            if (s.indexOf('\0') >= 0) {
                throw new IllegalArgumentException("invalid HUD text");
            }
            return s;
        }

        int alert() {
            int v = (int) u(1);
            if (v > 2) throw new IllegalArgumentException("invalid HUD alert");
            return v;
        }

        boolean done() {
            return at == in.length;
        }

        int remaining() {
            return in.length - at;
        }
    }

    private static long le(byte[] b, int off, int n) {
        long v = 0;
        for (int i = 0; i < n; i++) {
            v |= (long) (b[off + i] & 0xff) << (8 * i);
        }
        return v;
    }

    /** Parse one live HUD packet payload (PES payload, header included). */
    public static Packet parse(byte[] data, long ptsUs) {
        if (data == null || data.length < 36) {
            throw new IllegalArgumentException("short HUD packet");
        }
        String magic;
        try {
            magic = new String(data, 0, 8, "US-ASCII");
        } catch (UnsupportedEncodingException e) {
            magic = "";
        }
        if (!"CX10HUD1".equals(magic)) {
            throw new IllegalArgumentException("bad HUD magic");
        }
        int version = data[8] & 0xff;
        if (version != 1 && version != 2) {
            throw new IllegalArgumentException("unsupported HUD version");
        }
        int flags = data[9] & 0xff;
        long hudLen = le(data, 24, 4);
        long gridLen = le(data, 28, 4);
        int clockLen = (int) le(data, 32, 2);
        // v2: bytes 34-35 = trick section length, section after
        // the clock text; flags bit3 = trick present.
        int trickLen = version >= 2 ? (int) le(data, 34, 2) : 0;
        if (hudLen <= 0 || hudLen > 8192
                || (gridLen != 0 && gridLen != 53 * 20 * 2)
                || clockLen > 64 || trickLen > 1024
                || 36 + hudLen + gridLen + clockLen + trickLen
                        != data.length) {
            throw new IllegalArgumentException("bad HUD lengths");
        }
        Packet p = new Packet();
        p.sequence = le(data, 12, 4);
        p.captureUs = le(data, 16, 8);
        p.ptsUs = ptsUs;
        p.receivedMs = System.currentTimeMillis();
        p.osdFresh = (flags & 1) != 0;
        p.bfEnabled = (flags & 2) != 0;
        int at = 36;
        decodeHud(p, data, at, (int) hudLen);
        at += (int) hudLen;
        if (gridLen > 0) {
            p.grid = new int[53 * 20];
            for (int i = 0; i < p.grid.length; i++) {
                p.grid[i] = (data[at + 2 * i] & 0xff)
                        | ((data[at + 2 * i + 1] & 0xff) << 8);
            }
            at += (int) gridLen;
        }
        if (clockLen > 0) {
            try {
                p.clock = new String(data, at, clockLen, "UTF-8");
            } catch (UnsupportedEncodingException e) {
                p.clock = "";
            }
            at += clockLen;
        }
        if (trickLen > 0 && (flags & 8) != 0) {
            p.trick = parseTrick(data, at, trickLen);
        }
        return p;
    }

    private static Trick parseTrick(byte[] data, int off, int len) {
        Reader r = new Reader(data, off, len);
        Trick t = new Trick();
        t.on = r.flag();
        t.flying = r.flag();
        t.summary = r.flag();
        t.newBest = r.flag();
        t.haveLast = r.flag();
        t.statsPage = r.flag();
        t.comboMult = Math.max(1, (int) r.u(1));
        t.bankedMult = Math.max(1, (int) r.u(1));
        t.score = (int) r.u(4);
        t.best = (int) r.u(4);
        t.tricks = (int) r.u(4);
        t.comboN = (int) r.u(4);
        t.comboPoints = (int) r.u(4);
        t.comboMs = (int) r.u(4);
        if (t.comboMs <= 0) t.comboMs = 2500;
        t.comboLeftMs = Math.max(0, (int) r.u(4));
        t.lastPoints = (int) r.u(4);
        t.lastKind = (int) r.u(4);
        t.lastTurns = Math.max(1, (int) r.u(4));
        t.lastDir = (int) r.u(4);
        t.lastAgeMs = (int) r.u(4);
        t.bankedPoints = (int) r.u(4);
        t.bankedN = (int) r.u(4);
        t.scoreBefore = (int) r.u(4);
        t.bankedAgeMs = (int) r.u(4);
        t.summaryAgeMs = (int) r.u(4);
        t.summaryForMs = (int) r.u(4);
        if (t.summaryForMs <= 0) t.summaryForMs = 10000;
        t.endedScore = (int) r.u(4);
        t.endedTricks = (int) r.u(4);
        t.endedBestCombo = (int) r.u(4);
        t.lastName = r.text();
        t.bestTrick = r.text();
        if (!r.done()) {
            throw new IllegalArgumentException("trailing trick fields");
        }
        return t;
    }

    private static void decodeHud(Packet p, byte[] data, int off, int len) {
        try {
            decodeHudLayout(p, data, off, len, false);
        } catch (IllegalArgumentException current) {
            // Pre-rebase recordings/store layout; live packets from a
            // current runtime never take this path.
            Packet retry = new Packet();
            decodeHudLayout(retry, data, off, len, true);
            copyHud(retry, p);
        }
    }

    private static void copyHud(Packet from, Packet to) {
        to.enabled = from.enabled;
        to.details = from.details;
        to.showStatus = from.showStatus;
        to.theme = from.theme;
        to.status = from.status;
        for (int i = 0; i < 2; i++) {
            to.panels[i] = from.panels[i];
            to.arenaPanels[i] = from.arenaPanels[i];
        }
        to.simulated = from.simulated;
        to.metrics.clear();
        to.metrics.addAll(from.metrics);
        to.textScale = from.textScale;
        to.arenaStyle = from.arenaStyle;
    }

    private static void decodeHudLayout(Packet p, byte[] data, int off,
                                        int len, boolean legacy) {
        Reader r = new Reader(data, off, len);
        p.enabled = r.flag();
        p.details = r.flag();
        p.showStatus = r.flag();
        long theme = r.u(4);
        if (theme > 255) {
            throw new IllegalArgumentException("invalid HUD theme");
        }
        p.theme = (int) theme;
        p.status = r.text();
        for (Panel panel : p.panels) {
            panel.visible = r.flag();
            panel.picked = r.flag();
            panel.fresh = r.flag();
            panel.armed = r.flag();
            boolean fifth = r.flag(); // primary_blink_dim / detail1_quiet
            panel.primaryBlinkDim = !legacy && fifth;
            panel.shade = r.fraction();
            panel.rule = r.fraction();
            panel.block = r.fraction();
            panel.dim = r.fraction();
            panel.railDim = r.fraction();
            panel.upperLevel = r.fraction();
            panel.lowerLevel = r.fraction();
            panel.stateOpacity = r.fraction();
            panel.primary = r.text();
            panel.primaryUnit = r.text();
            panel.secondary = r.text();
            panel.secondaryUnit = r.text();
            panel.state = r.text();
            panel.upperLabel = r.text();
            panel.lowerLabel = r.text();
            panel.detail1 = r.text();
            panel.detail2 = r.text();
        }
        p.simulated = r.flag();
        int count = (int) r.u(2);
        if (count > 24) {
            throw new IllegalArgumentException("too many HUD metrics");
        }
        int seen = 0;
        for (int i = 0; i < count; i++) {
            Metric m = new Metric();
            m.id = (int) r.u(2);
            if (m.id <= 0 || m.id > 20 || (seen & (1 << m.id)) != 0) {
                throw new IllegalArgumentException("invalid HUD metric id");
            }
            seen |= 1 << m.id;
            m.valid = r.flag();
            m.metered = r.flag();
            m.level = r.fraction();
            m.label = r.text();
            m.value = r.text();
            m.unit = r.text();
            int labels = (int) r.u(1);
            if (labels > 6) {
                throw new IllegalArgumentException("too many scale labels");
            }
            for (int j = 0; j < labels; j++) {
                m.scale.add(r.text());
            }
            p.metrics.add(m);
        }
        p.textScale = (int) r.u(1);
        if (p.textScale < 5 || p.textScale > 20) {
            throw new IllegalArgumentException("invalid HUD text scale");
        }
        for (Panel panel : p.panels) {
            panel.detail1Tail = r.text();
            panel.detail2Tail = r.text();
            if (legacy) {
                String recording = r.text();
                panel.recording = !recording.isEmpty();
                panel.recDot = panel.recording;
                panel.recFailed = "";
                panel.detail1Alert = r.alert();
                panel.detail2Alert = r.alert();
                panel.lowerAlert = r.alert();
                panel.supplyAlert = r.alert();
            } else {
                panel.recFailed = r.text();
                panel.stateOld = r.text();
                panel.recording = r.flag();
                panel.recDot = r.flag();
                panel.wifi = r.flag();
                panel.debug = r.flag();
                panel.armFront = r.fraction();
                panel.detail1Alert = r.alert();
                panel.detail2Alert = r.alert();
                panel.lowerAlert = r.alert();
                panel.supplyAlert = r.alert();
                panel.primaryAlert = r.alert();
                panel.upperAlert = r.alert();
                panel.stateAlert = r.alert();
            }
        }
        p.arenaStyle = 0;
        if (!legacy && r.remaining() > 0) {
            p.arenaStyle = (int) r.u(1);
            if (p.arenaStyle > 2) {
                throw new IllegalArgumentException("invalid arena style");
            }
            if (p.arenaStyle != 0) {
                for (ArenaPanel panel : p.arenaPanels) {
                    int bars = (int) r.u(1);
                    if (bars > 4) {
                        throw new IllegalArgumentException("too many arena bars");
                    }
                    for (int i = 0; i < bars; i++) {
                        ArenaBar bar = new ArenaBar();
                        bar.y = r.fraction();
                        bar.height = r.fraction();
                        int parts = (int) r.u(1);
                        if (parts > 6) {
                            throw new IllegalArgumentException(
                                    "too many arena bar parts");
                        }
                        for (int j = 0; j < parts; j++) {
                            ArenaPart part = new ArenaPart();
                            part.value = r.fraction();
                            part.r = r.fraction();
                            part.g = r.fraction();
                            part.b = r.fraction();
                            bar.parts.add(part);
                        }
                        panel.bars.add(bar);
                    }
                    int rows = (int) r.u(1);
                    if (rows > 8) {
                        throw new IllegalArgumentException("too many arena rows");
                    }
                    for (int i = 0; i < rows; i++) {
                        ArenaRow row = new ArenaRow();
                        row.y = r.fraction();
                        row.size = r.fraction();
                        readSpan(r, row.text);
                        readSpan(r, row.lead);
                        panel.rows.add(row);
                    }
                }
            }
        }
        if (!r.done()) {
            throw new IllegalArgumentException("trailing HUD fields");
        }
    }

    private static void readSpan(Reader r, Span span) {
        span.text = r.text();
        span.r = r.fraction();
        span.g = r.fraction();
        span.b = r.fraction();
    }
}
