package com.cx10.usbstream;

import android.content.Context;
import android.graphics.Bitmap;
import android.graphics.Canvas;
import android.graphics.LinearGradient;
import android.graphics.Matrix;
import android.graphics.Paint;
import android.graphics.Path;
import android.graphics.Rect;
import android.graphics.RectF;
import android.graphics.Shader;
import android.graphics.Typeface;
import android.view.View;

import java.io.ByteArrayOutputStream;
import java.io.InputStream;
import java.util.zip.GZIPInputStream;

/**
 * Transparent HUD overlay drawn by the tablet (Android v14).
 *
 * v13 drew flat bottom-corner panels in the Android system sans
 * with a single-offset halo; on hardware the size, font and
 * shading did not match the goggles. v14 ports the goggles
 * canopy layout 1:1 (the same port the PC HUD compose tool
 * uses, canopy.go from kestrel-gnd hud_view.cpp + canopy.hpp):
 * 1200x620 mockup, 0.26 rad panel yaw, 3.4 degree slant,
 * projected wedge ground with the baked alpha stops, rails,
 * segmented tracks and panel text rasterized from the goggles
 * canopy font atlas (assets/canopy-font.kuf.gz) and warped onto
 * the projected text quad. No halo on canopy text (the goggles
 * have none); Trick Score text keeps the goggles' four-diagonal
 * dark outline plus tier glow (view_tricks.cpp).
 *
 * Trick Score (packet v2, r115) draws the score plate, combo
 * ring, landed-trick popup, banked call-out and flight card at
 * the goggles' positions/timeline, animated from packet ages
 * plus time since the packet was drawn, so motion stays smooth
 * between 10 Hz packets. The view invalidates itself while a
 * trick animation is live; otherwise only on new packets.
 *
 * Sits above the MediaCodec SurfaceView, never touches that
 * surface. Betaflight OSD uses the same glyph atlas as the
 * goggles/PC tool.
 */
public final class HudOverlayView extends View {

    // Theme colours (text, data, accent, ground, quiet), hudThemes.
    private static final int[][] THEMES = {
            {0xffffff, 0x00e6ff, 0xb3ff00, 0x062033, 0x8c9eb3},
            {0xfff5e6, 0xffb021, 0xff6b1a, 0x1a0e06, 0xb3a18f},
            {0xffffff, 0x8fd4ff, 0x00e6ff, 0x06182b, 0x94a8bd},
            {0xffffff, 0xcfd9de, 0xffffff, 0x101314, 0x808a8f},
            {0xffffff, 0x7dc4ff, 0xd46bff, 0x17082b, 0x9e94b8},
    };
    private static final int AMBER = 0xffb826;
    private static final int RED = 0xff4d40;
    private static final int REST = 0xa9b4bd;
    private static final int LIME = 0xb3ff00;
    private static final int CYAN = 0x00e6ff;
    private static final int GOLD = 0xffb021;
    private static final int DARK = 0x00080e;
    private static final int INK = 0x050f17;

    // Canopy design constants (canopy.go / canopy.hpp).
    private static final double BLEED = 60, SLANT = 0.05934, DROP = 12;
    private static final double TEXT_BIG = 0.185, TEXT_UNIT = 0.082;
    private static final double TEXT_SMALL = 0.055, TEXT_ROW = 0.058;
    private static final double TEXT_LABEL = 0.040, TEXT_STATE = 0.125;
    private static final double FONT_PX = 40, CELL_H = 64, BASELINE = 48;
    private static final double[] WEDGE_X = {-BLEED, 156, 252, 300};
    private static final double[] WEDGE_TOP = {462, 462, 462, 526};
    private static final double[] WEDGE_BOT = {590, 590, 590, 526};
    private static final float[] WEDGE_A = {0.66f, 0.34f, 0.11f, 0f};

    private final Paint paint = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Paint textPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Paint bmpPaint = new Paint(
            Paint.ANTI_ALIAS_FLAG | Paint.FILTER_BITMAP_FLAG);
    private final Path path = new Path();
    private final Rect srcRect = new Rect();
    private final RectF dstRect = new RectF();
    private final Matrix matrix = new Matrix();

    private HudData.Packet packet;
    private boolean bfVisible;
    private Bitmap bfAtlas;
    private int bfGlyphW, bfGlyphH;
    private CanopyFont font;
    private long packetDrawnMs;

    public HudOverlayView(Context context) {
        super(context);
        setWillNotDraw(false);
        textPaint.setTypeface(Typeface.create("sans-serif",
                Typeface.BOLD));
        font = CanopyFont.load(context);
        loadBfAtlas(context);
    }

    public void setPacket(HudData.Packet packet, boolean bfVisible) {
        this.packet = packet;
        this.bfVisible = bfVisible;
        packetDrawnMs = System.currentTimeMillis();
        invalidate();
    }

    public void clear() {
        if (packet != null) {
            packet = null;
            invalidate();
        }
    }

    // ---- Betaflight glyph atlas -------------------------------------------

    private void loadBfAtlas(Context context) {
        try {
            InputStream raw = context.getAssets().open("betaflight.kui.gz");
            GZIPInputStream gz = new GZIPInputStream(raw);
            ByteArrayOutputStream out = new ByteArrayOutputStream();
            byte[] buf = new byte[8192];
            int n;
            while ((n = gz.read(buf)) > 0) out.write(buf, 0, n);
            gz.close();
            byte[] b = out.toByteArray();
            if (b.length < 16 || b[0] != 'K' || b[1] != 'B'
                    || b[2] != 'F' || b[3] != '1') {
                return;
            }
            int gw = le32(b, 4), gh = le32(b, 8), count = le32(b, 12);
            if (count != 512 || gw < 8 || gw > 72 || gh < 12 || gh > 108
                    || b.length != 16 + 512 * gw * gh * 4) {
                return;
            }
            int cols = 32, rows = 16;
            int[] pixels = new int[gw * cols * gh * rows];
            for (int glyph = 0; glyph < 512; glyph++) {
                int base = 16 + glyph * gw * gh * 4;
                int ox = (glyph % cols) * gw;
                int oy = (glyph / cols) * gh;
                for (int y = 0; y < gh; y++) {
                    for (int x = 0; x < gw; x++) {
                        int at = base + (y * gw + x) * 4;
                        pixels[(oy + y) * gw * cols + ox + x] = le32(b, at);
                    }
                }
            }
            bfAtlas = Bitmap.createBitmap(pixels, gw * cols, gh * rows,
                    Bitmap.Config.ARGB_8888);
            bfGlyphW = gw;
            bfGlyphH = gh;
        } catch (Exception ignored) {
            bfAtlas = null;
        }
    }

    private static int le32(byte[] b, int off) {
        return (b[off] & 0xff) | ((b[off + 1] & 0xff) << 8)
                | ((b[off + 2] & 0xff) << 16) | ((b[off + 3] & 0xff) << 24);
    }

    // ---- Canopy projection (canopy.go) --------------------------------------

    private static final class Frame {
        double ux, u, lx, rx, by;
        double my(double y) { return by + (620 - DROP - y) * u; }
        double lxo(double x) { return lx + x * ux; }
        double rxo(double x) { return rx - x * ux; }
    }

    private Frame screenFrame() {
        double w = getWidth(), h = getHeight();
        double fh = Math.tan(0.785 / 2) * 3.2;
        double fw = fh * w / h;
        double tilt = 0.26, depth = 3.2, overscan = 0.02;
        double ct = Math.cos(tilt), st = Math.sin(tilt);
        double targetX = fw - overscan;
        double ex = targetX * depth / (ct * depth + targetX * st);
        double mag = depth / (depth - st * ex);
        Frame f = new Frame();
        f.ux = fw * 2 / 1200 / mag;
        f.u = fh * 2 / 620 / mag;
        f.lx = -ex;
        f.rx = ex;
        f.by = (-fh + overscan) / mag;
        return f;
    }

    /** Project design (x,y) to screen px; returns {x,y}. */
    private float[] project(boolean left, double x, double y) {
        double w = getWidth(), h = getHeight();
        Frame f = screenFrame();
        double sx0 = left ? f.lxo(x) : f.rxo(x);
        double sy0 = f.my(y);
        double px = left ? f.lxo(56) : f.rxo(56);
        double py = f.my(502);
        double angle = left ? SLANT : -SLANT;
        double dx = sx0 - px, dy = sy0 - py;
        double sx = px + dx * Math.cos(angle) - dy * Math.sin(angle);
        double sy = py + dx * Math.sin(angle) + dy * Math.cos(angle);
        double yaw = left ? 0.26 : -0.26;
        double fh = Math.tan(0.785 / 2) * 3.2;
        double fw = fh * w / h;
        double mag = 3.2 / (3.2 + sx * Math.sin(yaw));
        return new float[]{
                (float) (w * (0.5 + sx * Math.cos(yaw) * mag / (2 * fw))),
                (float) (h * (0.5 - sy * mag / (2 * fh)))};
    }

    private float designAdvance(String text, double size, float scale) {
        if (font == null) {
            textPaint.setTextSize((float) (size * 400));
            return textPaint.measureText(text) / 400f;
        }
        return (float) (font.advance(text) * size * scale
                / (CELL_H * screenFrame().ux));
    }

    // ---- Text ---------------------------------------------------------------

    /**
     * Panel text: canopy font strip warped onto the projected
     * quad (PerspectiveText::panel). Falls back to system sans
     * at the same projected size if the atlas failed to load.
     */
    private void panelText(Canvas canvas, String text, boolean left,
                           double x, double y, double size,
                           boolean rightAlign, int color, float alpha,
                           float scale) {
        if (text == null || text.isEmpty() || alpha <= 0) return;
        double sz = size * scale;
        Frame f = screenFrame();
        if (font == null) {
            float[] p = project(left, x, y);
            float px = (float) (sz / f.u * getHeight() / 1080f * 2.2f);
            drawSans(canvas, text, p[0], p[1], px, color, alpha,
                    rightAlign ? Paint.Align.RIGHT : Paint.Align.LEFT,
                    false);
            return;
        }
        double advance = font.advance(text);
        double bitmapWidth = font.stripWidth(text);
        double wx = left ? f.lxo(x) : f.rxo(x);
        if (rightAlign) wx -= advance * sz / CELL_H;
        double wy = f.my(y);
        double ww = bitmapWidth * sz / CELL_H;
        // Quad TL,TR,BR,BL in world, projected like text_quad:
        // project() takes design coords, so go through design
        // inverse for the world offsets by projecting design
        // points offset in design units.
        double dxDesign = ww / f.ux;
        double dyDesign = sz / f.u;
        double xDesign = left ? (wx - f.lx) / f.ux
                : (f.rx - wx) / f.ux;
        double yDesign = 620 - DROP - (wy - f.by) / f.u;
        float[] tl = project(left, xDesign, yDesign - dyDesign);
        float[] tr = project(left, xDesign + (left ? dxDesign : -dxDesign),
                yDesign - dyDesign);
        float[] br = project(left, xDesign + (left ? dxDesign : -dxDesign),
                yDesign);
        float[] bl = project(left, xDesign, yDesign);
        Bitmap strip = font.strip(text, color);
        float[] src = {0, 0, strip.getWidth(), 0,
                strip.getWidth(), strip.getHeight(),
                0, strip.getHeight()};
        float[] dst = {tl[0], tl[1], tr[0], tr[1],
                br[0], br[1], bl[0], bl[1]};
        matrix.reset();
        if (!matrix.setPolyToPoly(src, 0, dst, 0, 4)) return;
        bmpPaint.setAlpha((int) (255 * clamp01(alpha)));
        canvas.drawBitmap(strip, matrix, bmpPaint);
        bmpPaint.setAlpha(255);
    }

    /** Flat canvas text (PerspectiveText::canvas), px at 1080p. */
    private float canvasAdvance(String text, float pixels, float scale) {
        if (font == null) {
            textPaint.setTextSize(pixels * scale);
            return textPaint.measureText(text);
        }
        return (float) (font.advance(text) * pixels * scale / FONT_PX);
    }

    private void canvasText(Canvas canvas, String text, float x,
                            float baseline, float pixels, int color,
                            float alpha, float scale) {
        canvasText(canvas, text, x, baseline, pixels, color, alpha,
                scale, 0, 0);
    }

    private void canvasText(Canvas canvas, String text, float x,
                            float baseline, float pixels, int color,
                            float alpha, float scale,
                            float offX, float offY) {
        if (text == null || text.isEmpty() || alpha <= 0) return;
        float px = pixels * scale;
        if (font == null) {
            drawSans(canvas, text, x + offX, baseline + offY, px,
                    color, alpha, Paint.Align.LEFT, false);
            return;
        }
        float pf = (float) (px / FONT_PX);
        Bitmap strip = font.strip(text, color);
        float w = strip.getWidth() * pf;
        float h = (float) (CELL_H * pf);
        float top = baseline - (float) (BASELINE * pf);
        dstRect.set(x + offX, top + offY, x + offX + w, top + offY + h);
        bmpPaint.setAlpha((int) (255 * clamp01(alpha)));
        canvas.drawBitmap(strip, null, dstRect, bmpPaint);
        bmpPaint.setAlpha(255);
    }

    /** Trick text: 4-diagonal dark outline + optional glow. */
    private void trickText(Canvas canvas, String text, float cx,
                           float baseline, float px, int align,
                           int color, float alpha, float scale,
                           int glow, float glowA) {
        if (text == null || text.isEmpty() || alpha <= 0.01f) return;
        float x = cx;
        if (align == 1) x -= canvasAdvance(text, px, scale) / 2;
        if (align == 2) x -= canvasAdvance(text, px, scale);
        float u = getHeight() / 1080f;
        if (glowA > 0.01f) {
            float g = Math.max(2, px * 0.10f);
            for (int[] d : new int[][]{{1, 1}, {-1, 1}, {1, -1}, {-1, -1}}) {
                canvasText(canvas, text, x, baseline, px, glow,
                        alpha * glowA * 0.22f, scale, d[0] * g, d[1] * g);
            }
        }
        float r = Math.max(1, px * 0.05f);
        for (int[] d : new int[][]{{1, 1}, {-1, 1}, {1, -1}, {-1, -1}}) {
            canvasText(canvas, text, x, baseline, px, DARK,
                    alpha * 0.75f, scale, d[0] * r, d[1] * r);
        }
        canvasText(canvas, text, x, baseline, px, color, alpha, scale);
        // u kept for callers' sizing; outline offsets are in px.
        if (u == 0) return;
    }

    private void drawSans(Canvas canvas, String text, float x, float y,
                          float size, int color, float alpha,
                          Paint.Align align, boolean halo) {
        if (text.isEmpty() || alpha <= 0) return;
        textPaint.setTextSize(size);
        textPaint.setTextAlign(align);
        if (halo) {
            textPaint.setColor(((int) (200 * clamp01(alpha)) << 24));
            float o = Math.max(1f, size / 18f);
            canvas.drawText(text, x + o, y + o, textPaint);
        }
        textPaint.setColor(((int) (255 * clamp01(alpha)) << 24) | color);
        canvas.drawText(text, x, y, textPaint);
    }

    // ---- Drawing ------------------------------------------------------------

    @Override
    protected void onDraw(Canvas canvas) {
        super.onDraw(canvas);
        HudData.Packet p = packet;
        if (p == null || getWidth() <= 0 || getHeight() <= 0) return;
        float w = getWidth(), h = getHeight();
        float scale = Math.max(0.5f, Math.min(2f, p.textScale / 10f));
        int[] theme = THEMES[p.theme >= 0 && p.theme < THEMES.length
                ? p.theme : 0];
        if (p.enabled) {
            if (p.arenaStyle != 0) {
                drawArenaPanel(canvas, p, true, theme, scale);
                drawArenaPanel(canvas, p, false, theme, scale);
            } else {
                drawCanopyPanel(canvas, p, true, theme, scale);
                drawCanopyPanel(canvas, p, false, theme, scale);
            }
            if (p.showStatus) {
                canvasText(canvas, "KESTREL",
                        (w - canvasAdvance("KESTREL", 48 * h / 1080f,
                                scale)) / 2,
                        h * 0.39f, 48 * h / 1080f, theme[0], 0.9f, scale);
                String status = clean(p.status);
                canvasText(canvas, status,
                        (w - canvasAdvance(status, 20 * h / 1080f,
                                scale)) / 2,
                        h * 0.44f, 20 * h / 1080f, theme[4], 1f, scale);
            }
            drawTricks(canvas, p, theme, scale);
        }
        if (!p.clock.isEmpty()) {
            float size = 24 * h / 1080f;
            canvasText(canvas, p.clock,
                    (w - canvasAdvance(p.clock, size, scale)) / 2,
                    36 * h / 1080f, size, theme[0], 0.9f, scale);
        }
        if (bfVisible && p.osdFresh && p.grid != null) {
            drawBfGrid(canvas, p, theme);
        }
        if (trickAnimating(p)) {
            postInvalidateDelayed(33);
        }
    }

    private long trickAdvanceMs() {
        return Math.max(0, System.currentTimeMillis() - packetDrawnMs);
    }

    private boolean trickAnimating(HudData.Packet p) {
        HudData.Trick t = p.trick;
        if (t == null || !t.on) return false;
        long adv = trickAdvanceMs();
        if (t.haveLast && t.lastAgeMs >= 0 && t.lastAgeMs + adv < 2350) {
            return true;
        }
        if (t.bankedAgeMs >= 0 && t.bankedAgeMs + adv < 2200) return true;
        if (t.summary && t.summaryAgeMs >= 0
                && t.summaryAgeMs + adv < t.summaryForMs) return true;
        return t.comboN >= 1 && t.comboLeftMs - adv > 0;
    }

    private void drawBfGrid(Canvas canvas, HudData.Packet p, int[] theme) {
        float w = getWidth(), h = getHeight();
        float cellW = w * 36f / 1920f;
        float cellH = h * 54f / 1080f;
        float x0 = 6f * w / 1920f;
        paint.setAlpha(255);
        paint.setFilterBitmap(true);
        for (int row = 0; row < 20; row++) {
            for (int col = 0; col < 53; col++) {
                int glyph = p.grid[row * 53 + col];
                if (glyph == 0 || glyph == 32 || glyph >= 512) continue;
                float dx = x0 + col * cellW;
                float dy = row * cellH;
                if (bfAtlas != null) {
                    srcRect.set((glyph % 32) * bfGlyphW,
                            (glyph / 32) * bfGlyphH,
                            (glyph % 32 + 1) * bfGlyphW,
                            (glyph / 32 + 1) * bfGlyphH);
                    dstRect.set(dx, dy, dx + cellW, dy + cellH);
                    canvas.drawBitmap(bfAtlas, srcRect, dstRect, paint);
                } else if (glyph > 32 && glyph < 127) {
                    drawSans(canvas, String.valueOf((char) glyph),
                            dx, dy + cellH * 0.78f, cellH * 0.72f,
                            theme[0], 1f, Paint.Align.LEFT, false);
                }
            }
        }
    }

    private void drawCanopyPanel(Canvas canvas, HudData.Packet p,
                                 boolean left, int[] theme, float scale) {
        HudData.Panel panel = p.panels[left ? 0 : 1];
        if (!panel.visible) return;
        float content = clamp01(panel.dim * panel.block);
        if (left && !panel.fresh) content *= 0.75f;

        // Wedge ground: projected outline, alpha stops baked in
        // the goggles mask (0.66/0.34/0.11/0 toward centre).
        float[] topPts = new float[8];
        float[] botPts = new float[8];
        for (int i = 0; i < 4; i++) {
            float[] t = project(left, WEDGE_X[i], WEDGE_TOP[i]);
            float[] b = project(left, WEDGE_X[i], WEDGE_BOT[i]);
            topPts[i * 2] = t[0]; topPts[i * 2 + 1] = t[1];
            botPts[i * 2] = b[0]; botPts[i * 2 + 1] = b[1];
        }
        path.reset();
        path.moveTo(topPts[0], topPts[1]);
        for (int i = 1; i < 4; i++) path.lineTo(topPts[i * 2], topPts[i * 2 + 1]);
        for (int i = 3; i >= 0; i--) path.lineTo(botPts[i * 2], botPts[i * 2 + 1]);
        path.close();
        float groundAlpha = clamp01(panel.dim * panel.shade);
        int[] gradColors = new int[4];
        float[] gradPos = new float[4];
        float gx0 = topPts[0], gx1 = topPts[6];
        for (int i = 0; i < 4; i++) {
            int a = (int) (255 * WEDGE_A[i] * groundAlpha);
            gradColors[i] = (a << 24) | theme[3];
            gradPos[i] = gx1 == gx0 ? i / 3f
                    : clamp01((topPts[i * 2] - gx0) / (gx1 - gx0));
        }
        paint.setStyle(Paint.Style.FILL);
        paint.setShader(new LinearGradient(gx0, 0, gx1, 0,
                gradColors, gradPos, Shader.TileMode.CLAMP));
        canvas.drawPath(path, paint);
        paint.setShader(null);

        Frame frame = screenFrame();
        double stateX = left ? 60 : 150;

        if (left) {
            int primaryCol = panel.primaryAlert > 0
                    ? alertColor(panel.primaryAlert, theme[0])
                    : (panel.primaryUnit.isEmpty() ? theme[4] : theme[0]);
            float primaryAlpha = content
                    * (panel.primaryBlinkDim ? 0.45f : 1f);
            panelText(canvas, clean(panel.primary), true, 14, 512,
                    TEXT_BIG, false, primaryCol, primaryAlpha, scale);
            double x = 14 + digitsWidth(panel.primary, TEXT_BIG, scale);
            if (!panel.primaryUnit.isEmpty()) {
                panelText(canvas, clean(panel.primaryUnit), true, x,
                        (512 - (TEXT_BIG - TEXT_UNIT) * 0.25 / frame.u), TEXT_UNIT, false,
                        theme[0], content * 0.72f, scale);
                x += designAdvance(clean(panel.primaryUnit),
                        TEXT_UNIT, scale);
            }
            if (!panel.secondary.isEmpty()) {
                x += 10 * frame.u / frame.ux;
                panelText(canvas, "•", true, x, (512 - (TEXT_BIG - TEXT_UNIT) * 0.25 / frame.u),
                        TEXT_UNIT, false, theme[4], content, scale);
                x += designAdvance("•", TEXT_UNIT, scale)
                        + 10 * frame.u / frame.ux;
                stateX = x;
                panelText(canvas, clean(panel.secondary), true, x,
                        (512 - (TEXT_BIG - TEXT_UNIT) * 0.25 / frame.u), TEXT_UNIT, false,
                        theme[0], content * 0.82f, scale);
                x += digitsWidth(panel.secondary, TEXT_UNIT, scale);
                panelText(canvas, clean(panel.secondaryUnit), true, x,
                        (512 - (TEXT_BIG - TEXT_SMALL) * 0.25 / frame.u), TEXT_SMALL, false,
                        theme[0], content * 0.72f, scale);
            }
        } else {
            int primaryCol = panel.primaryAlert > 0
                    ? alertColor(panel.primaryAlert, theme[0])
                    : (panel.primaryUnit.isEmpty() ? theme[4] : theme[0]);
            float primaryAlpha = content
                    * (panel.primaryBlinkDim ? 0.45f : 1f);
            if (!panel.primaryUnit.isEmpty()) {
                panelText(canvas, clean(panel.primaryUnit), false, 14,
                        (512 - (TEXT_BIG - TEXT_SMALL) * 0.25 / frame.u), TEXT_SMALL, true,
                        theme[0], content * 0.72f, scale);
                panelText(canvas, clean(panel.primary), false,
                        14 + designAdvance(clean(panel.primaryUnit),
                                TEXT_SMALL, scale),
                        512, TEXT_BIG, true, primaryCol, primaryAlpha,
                        scale);
            } else {
                panelText(canvas, clean(panel.primary), false, 14, 512,
                        TEXT_BIG, true, primaryCol, primaryAlpha, scale);
            }
            if (!panel.secondary.isEmpty()) {
                double x = 14 + digitsWidth(panel.primary, TEXT_BIG, scale)
                        + designAdvance(clean(panel.primaryUnit),
                                TEXT_SMALL, scale)
                        + 10 * frame.u / frame.ux;
                panelText(canvas, "•", false, x, (512 - (TEXT_BIG - TEXT_UNIT) * 0.25 / frame.u),
                        TEXT_UNIT, true, theme[4], content, scale);
                x += designAdvance("•", TEXT_UNIT, scale)
                        + 10 * frame.u / frame.ux;
                panelText(canvas, clean(panel.secondaryUnit), false, x,
                        (512 - (TEXT_BIG - TEXT_SMALL) * 0.25 / frame.u), TEXT_SMALL, true,
                        theme[0], content * 0.72f, scale);
                x += designAdvance(clean(panel.secondaryUnit),
                        TEXT_SMALL, scale);
                panelText(canvas, clean(panel.secondary), false, x,
                        (512 - (TEXT_BIG - TEXT_UNIT) * 0.25 / frame.u), TEXT_UNIT, true,
                        theme[0], content * 0.82f, scale);
            }
        }

        // REC / WiFi / DBG marks (left panel, above state rail).
        if (left && (panel.recording || !panel.recFailed.isEmpty())) {
            float[] at = project(true, 14, 440);
            float size = Math.max(4, getHeight() / 120f);
            if (panel.recording && panel.recDot) {
                paint.setColor(0xff000000 | RED);
                paint.setStyle(Paint.Style.FILL);
                canvas.drawRect(at[0], at[1] - size, at[0] + size,
                        at[1], paint);
            }
            panelText(canvas,
                    panel.recording ? "REC" : clean(panel.recFailed),
                    true, 30, 442, TEXT_ROW, false, RED, 1f, scale);
        }
        if (left && (panel.wifi || panel.debug)) {
            String marks = (panel.wifi ? "WiFi " : "")
                    + (panel.debug ? "DBG" : "");
            panelText(canvas, marks.trim(), true, 120, 442, TEXT_ROW,
                    false, theme[4], content, scale);
        }

        // Rails with a gap for the state word on the top rail.
        float stateWidth = designAdvance(clean(panel.state),
                TEXT_STATE, scale);
        for (double ry : new double[]{456, 596}) {
            double reach = panel.picked ? 252 : 252 * panel.rule;
            for (int i = 0; i < 32; i++) {
                double x0 = -BLEED + (252 + BLEED) * i / 32;
                double x1 = Math.min(reach,
                        -BLEED + (252 + BLEED) * (i + 1) / 32);
                if (x1 <= x0) continue;
                double[][] spans = {{x0, x1}};
                if (!panel.state.isEmpty() && ry == 456) {
                    spans = new double[][]{
                            {x0, Math.min(x1, stateX - 8)},
                            {Math.max(x0, stateX + stateWidth + 10), x1}};
                }
                for (double[] span : spans) {
                    if (span[1] <= span[0]) continue;
                    float[] a = project(left, span[0], ry);
                    float[] b = project(left, span[1], ry);
                    float width = Math.max(1, getHeight() / 360f);
                    int col = REST;
                    float alpha = 0.8f * clamp01(panel.railDim);
                    if (panel.picked) {
                        width = Math.max(2, getHeight() / 270f);
                        alpha = 1f;
                    }
                    if (panel.picked || panel.armed) col = theme[2];
                    double taper = clamp01((float) ((span[0] - 126) / 126));
                    paint.setStyle(Paint.Style.STROKE);
                    paint.setStrokeWidth(width);
                    paint.setStrokeCap(Paint.Cap.ROUND);
                    paint.setColor(((int) (255 * (1 - taper * taper)
                            * alpha) << 24) | col);
                    canvas.drawLine(a[0], a[1], b[0], b[1], paint);
                }
            }
        }
        paint.setStyle(Paint.Style.FILL);

        // Labels + segmented tracks.
        float labelWidth = designAdvance(clean(panel.upperLabel),
                TEXT_LABEL, scale);
        if (!left) {
            labelWidth = Math.max(labelWidth,
                    designAdvance(clean(panel.lowerLabel),
                            TEXT_LABEL, scale));
        }
        double start = 14 + labelWidth + 12;
        panelText(canvas, clean(panel.upperLabel), left, 14, 527,
                TEXT_LABEL, !left, theme[0], content, scale);
        panelText(canvas, clean(panel.lowerLabel), left, 14, 537,
                TEXT_LABEL, !left, theme[2], content, scale);
        drawTrack(canvas, left, start, 271, 525, 9, 20,
                panel.upperLevel,
                panel.upperAlert > 0
                        ? alertColor(panel.upperAlert, theme[1])
                        : theme[1],
                content, panel.block);
        drawTrack(canvas, left, start, 271, 534, 4, left ? 20 : 7,
                panel.lowerLevel,
                alertColor(panel.lowerAlert, theme[2]),
                content, panel.block);

        if (!panel.state.isEmpty()) {
            int col = panel.stateAlert > 0
                    ? alertColor(panel.stateAlert, theme[4])
                    : (left && panel.armed ? theme[2] : theme[4]);
            float alpha = left
                    ? content * clamp01(panel.stateOpacity)
                    : clamp01(panel.stateOpacity);
            panelText(canvas, clean(panel.state), left, stateX,
                    456 + TEXT_STATE / frame.u / 2, TEXT_STATE, !left,
                    col, alpha, scale);
        }

        if (!p.details) return;
        drawDetailRow(canvas, left, panel.detail1, panel.detail1Tail,
                560, theme[0],
                alertColor(panel.detail1Alert, theme[0]),
                content, scale);
        drawDetailRow(canvas, left, panel.detail2, panel.detail2Tail,
                584, alertColor(panel.detail2Alert, theme[0]),
                alertColor(panel.supplyAlert, theme[0]),
                content, scale);
    }

    private float digitsWidth(String value, double size, float scale) {
        StringBuilder b = new StringBuilder(value);
        for (int i = 0; i < b.length(); i++) {
            char c = b.charAt(i);
            if (c >= '0' && c <= '9') b.setCharAt(i, '0');
        }
        return designAdvance(clean(b.toString()), size, scale);
    }

    private void drawDetailRow(Canvas canvas, boolean left, String body,
                               String tail, double y, int bodyCol,
                               int tailCol, float alpha, float scale) {
        String b = clean(body), t = clean(tail);
        if (left) {
            panelText(canvas, b, true, 14, y, TEXT_ROW, false,
                    bodyCol, alpha, scale);
            panelText(canvas, t, true,
                    14 + designAdvance(b, TEXT_ROW, scale), y, TEXT_ROW,
                    false, tailCol, alpha, scale);
        } else {
            panelText(canvas, t, false, 14, y, TEXT_ROW, true,
                    tailCol, alpha, scale);
            panelText(canvas, b, false,
                    14 + designAdvance(t, TEXT_ROW, scale), y, TEXT_ROW,
                    true, bodyCol, alpha, scale);
        }
    }

    private void drawTrack(Canvas canvas, boolean left, double start,
                           double end, double y, double height,
                           int segments, float level, int color,
                           float alpha, float block) {
        double pitch = (end - start) / (segments * (1 - 0.32 / 2));
        double cursor = start;
        int shown = Math.round(clamp01(level) * segments);
        int revealed = Math.round(clamp01(block) * segments);
        paint.setStyle(Paint.Style.FILL);
        for (int i = 0; i < segments && i < revealed; i++) {
            double factor = 1 - 0.32 * i / Math.max(1, segments - 1);
            double step = pitch * factor;
            double width = step * 10 / 13;
            float[] p0 = project(left, cursor, y - height * factor);
            float[] p1 = project(left, cursor + width,
                    y - height * factor);
            float[] p2 = project(left, cursor + width, y);
            float[] p3 = project(left, cursor, y);
            float a = i < shown
                    ? 0.7f + 0.3f * (1 - (float) i / segments) : 0.12f;
            paint.setColor(((int) (255 * a * alpha) << 24) | color);
            path.reset();
            path.moveTo(p0[0], p0[1]);
            path.lineTo(p1[0], p1[1]);
            path.lineTo(p2[0], p2[1]);
            path.lineTo(p3[0], p3[1]);
            path.close();
            canvas.drawPath(path, paint);
            cursor += step;
        }
    }

    private void drawArenaPanel(Canvas canvas, HudData.Packet p,
                                boolean left, int[] theme, float scale) {
        HudData.ArenaPanel panel = p.arenaPanels[left ? 0 : 1];
        float w = getWidth(), h = getHeight();
        float edge = left ? 0 : w;
        float inner = left ? w * 0.36f : w * 0.64f;
        float top = h * 0.60f, bottom = h * 0.985f;
        path.reset();
        path.moveTo(edge, top + h * 0.04f);
        path.lineTo(inner, top);
        path.lineTo(inner, bottom - h * 0.03f);
        path.lineTo(edge, bottom);
        path.close();
        paint.setStyle(Paint.Style.FILL);
        paint.setShader(new LinearGradient(edge, 0, inner, 0,
                (0xB0 << 24) | theme[3], theme[3], Shader.TileMode.CLAMP));
        canvas.drawPath(path, paint);
        paint.setShader(null);

        float x = left ? w * 0.025f : w * 0.975f;
        float dir = left ? 1f : -1f;
        float worldToPx = (bottom - top) / 0.9f * scale;
        float baseY = bottom - h * 0.055f;
        for (HudData.ArenaBar bar : panel.bars) {
            float y = baseY - bar.y * worldToPx;
            float barH = Math.max(3f, bar.height * worldToPx);
            float barW = w * 0.30f;
            int segments = 34;
            float pitch = barW / segments;
            int done = 0;
            for (HudData.ArenaPart part : bar.parts) {
                int count = Math.round(clamp01(part.value) * segments);
                paint.setColor((0xE6 << 24) | rgb(part.r, part.g, part.b));
                for (int i = 0; i < count && done < segments; i++, done++) {
                    float sx = x + dir * pitch * done;
                    float leftEdge = dir > 0 ? sx : sx - pitch * 0.8f;
                    canvas.drawRect(leftEdge, y - barH,
                            leftEdge + pitch * 0.8f, y, paint);
                }
            }
        }
        for (HudData.ArenaRow row : panel.rows) {
            float y = baseY - row.y * worldToPx;
            float size = Math.max(12f, row.size * worldToPx * 1.35f);
            String text = clean(row.text.text);
            float used = canvasAdvance(text, size, 1f);
            float tx = left ? x : x - used;
            canvasText(canvas, text, tx, y, size,
                    rgb(row.text.r, row.text.g, row.text.b), 1f, 1f);
            if (!row.lead.text.isEmpty()) {
                String lead = clean(row.lead.text);
                float lx = left ? x + used
                        : x - used - canvasAdvance(lead, size, 1f);
                canvasText(canvas, lead, lx, y, size,
                        rgb(row.lead.r, row.lead.g, row.lead.b), 1f, 1f);
            }
        }
    }

    // ---- Trick Score (view_tricks.cpp) ---------------------------------------

    private void drawTricks(Canvas canvas, HudData.Packet p,
                            int[] theme, float scale) {
        HudData.Trick t = p.trick;
        if (t == null || !t.on) return;
        float w = getWidth(), h = getHeight();
        float u = h / 1080f, cx = w / 2;
        long adv = trickAdvanceMs();
        long age = t.haveLast && t.lastAgeMs >= 0
                ? t.lastAgeMs + adv : Long.MAX_VALUE / 4;
        long bq = t.bankedAgeMs >= 0
                ? t.bankedAgeMs + adv : Long.MAX_VALUE / 4;
        float popY = h * 0.30f;

        // Score plate + combo ring.
        if (t.flying && (t.tricks > 0 || t.comboN > 0)) {
            int shown = t.score;
            float glow = 0;
            if (bq < 1050) {
                float k = easeOut((bq - 350) / 700f);
                shown = t.scoreBefore
                        + Math.round((t.score - t.scoreBefore) * k);
                glow = 1f;
            } else if (bq < 1450) {
                glow = 1f - clamp01((bq - 1050) / 400f);
            }
            float pw = 340 * u, ph = 84 * u, scoreY = 92 * u;
            box(canvas, cx - pw / 2, scoreY - ph / 2 - 10 * u, pw, ph,
                    16 * u, theme[3], 0.62f, theme[1], 0.35f, 2 * u);
            trickText(canvas, "SCORE", cx - pw / 2 + 20 * u,
                    scoreY + 2 * u, 20 * u, 0, theme[4], 0.95f, scale,
                    0, 0);
            trickText(canvas, commas(shown), cx + pw / 2 - 20 * u,
                    scoreY + 16 * u, 54 * u, 2, 0xffffff, 1f, scale,
                    LIME, glow);
            if (t.bankedN >= 2) {
                sparks(canvas, cx, scoreY, 30, LIME, 700 * u,
                        bq / 1000f, 4 * u, t.bankedAgeMs);
            }
            boolean inCombo = t.haveLast && t.comboN > 0
                    && t.comboLeftMs + age >= t.comboMs - 150
                    && t.comboLeftMs + age <= t.comboMs + 150;
            boolean onWay = inCombo && age < 1450;
            int shownN = onWay ? t.comboN - 1 : t.comboN;
            int shownP = onWay ? t.comboPoints - t.lastPoints
                    : t.comboPoints;
            long comboLeft = t.comboLeftMs - adv;
            if (shownN >= 1 && comboLeft > 0) {
                float leftFrac = clamp01(
                        (float) comboLeft / Math.max(1, t.comboMs));
                int rc = leftFrac > 0.55f ? CYAN
                        : leftFrac > 0.25f ? GOLD : RED;
                float blink = leftFrac < 0.25f
                        ? (Math.sin((packetDrawnMs + adv) / 1000.0
                                * 2 * Math.PI * 5) > 0 ? 1f : 0.35f)
                        : 1f;
                float ringX = cx - 92 * u, ringY = 188 * u, ringR = 40 * u;
                box(canvas, ringX - ringR - 12 * u,
                        ringY - ringR - 12 * u,
                        2 * ringR + 24 * u, 2 * ringR + 24 * u,
                        ringR + 12 * u, theme[3], 0.62f, 0, 0, 0);
                arc(canvas, ringX, ringY, ringR, 8 * u, 1f,
                        0xffffff, 0.12f);
                arc(canvas, ringX, ringY, ringR + 3 * u, 14 * u,
                        leftFrac, rc, 0.22f * blink);
                arc(canvas, ringX, ringY, ringR, 8 * u, leftFrac,
                        rc, blink);
                int mult = Math.max(1, Math.min(5, shownN));
                long arrived = inCombo ? age - 1450 : Long.MAX_VALUE / 4;
                float pop = arrived >= 0 && arrived < 260
                        ? 1f - arrived / 260f : 0f;
                trickText(canvas, "x" + mult, ringX, ringY + 13 * u,
                        36 * u, 1, 0xffffff, 1f, scale, rc, 0.6f + pop);
                trickText(canvas, "COMBO", ringX + 72 * u,
                        ringY - 26 * u, 18 * u, 0, theme[4], 1f, scale,
                        0, 0);
                String pts = commas(shownP);
                trickText(canvas, pts, ringX + 72 * u, ringY + 18 * u,
                        44 * u, 0, 0xffffff, 1f, scale, LIME, pop);
                if (shownN >= 3) {
                    float fl = 0.6f + 0.4f * (float) Math.sin(
                            (packetDrawnMs + adv) / 1000.0 * 10);
                    float px = ringX + 72 * u
                            + canvasAdvance(pts, 44 * u, scale) + 30 * u;
                    trickText(canvas, "ON FIRE", px, ringY + 14 * u,
                            24 * u, 0, GOLD, fl, scale, GOLD, 0.8f);
                }
            }
        }

        // Banked combo call-out.
        boolean callout = t.bankedN >= 2 && bq < 2200;
        if (callout) {
            String[] names = {"", "", "NICE!", "SICK!", "HUGE!",
                    "INSANE!"};
            float a = clamp01(bq / 80f) * clamp01((2200 - bq) / 400f);
            float dy = -40 * u * (1 - easeBack(bq / 350f));
            trickText(canvas, names[Math.min(5, t.bankedMult)], cx,
                    popY + 20 * u + dy, 104 * u, 1, LIME, a, scale,
                    LIME, 1f);
            trickText(canvas, "x" + t.bankedMult + "  -  "
                            + commas(t.bankedPoints),
                    cx, popY + 84 * u + dy, 38 * u, 1, 0xffffff, a,
                    scale, 0, 0);
        } else if (t.haveLast && age < 2350 && !t.lastName.isEmpty()) {
            int tier = t.lastPoints >= 900 ? 3 : t.lastPoints >= 300 ? 2
                    : t.lastPoints >= 150 ? 1 : 0;
            int col = tier >= 3 ? GOLD : tier == 2 ? CYAN
                    : tier == 1 ? LIME : 0xffffff;
            float out = clamp01((age - 1150) / 300f);
            float a = clamp01(age / 120f) * (1 - easeOut(out));
            float sx = 0, sy = 0;
            if (tier >= 3 && age >= 440 && age < 890) {
                float k = 1 - (age - 440) / 450f;
                sx = (noise((int) (packetDrawnMs + adv)) - 0.5f)
                        * 18 * u * k;
                sy = (noise((int) (packetDrawnMs + adv) + 1) - 0.5f)
                        * 12 * u * k;
            }
            float y = popY - 60 * u * (1 - easeBack(age / 380f))
                    - 16 * u * easeOut(out) + sy;
            float x = cx + sx;
            float[] tierPx = {64, 64, 72, 84};
            float namePx = tierPx[tier] * u;
            float room = 1300 * u - (tier >= 3 ? 140 * u : 0);
            float nameW = canvasAdvance(t.lastName, namePx, scale);
            if (nameW > room) namePx *= room / nameW;
            if (a > 0.01f) {
                if (tier >= 3) {
                    float bw = canvasAdvance(t.lastName, namePx, scale)
                            + 120 * u;
                    float bh = 124 * u;
                    box(canvas, x - bw / 2 - 6 * u,
                            y - 20 * u - bh / 2 - 6 * u,
                            bw + 12 * u, bh + 12 * u, 22 * u, GOLD, 0,
                            GOLD, 0.15f * a, 10 * u);
                    box(canvas, x - bw / 2, y - 20 * u - bh / 2, bw, bh,
                            18 * u, GOLD, 0.18f * a, GOLD, 0.95f * a,
                            5 * u);
                }
                float[] tierGlow = {0f, 0.6f, 0.85f, 1f};
                float burst = age >= 440
                        ? (float) Math.exp(-(age - 440) / 250.0) : 0f;
                trickText(canvas, t.lastName, x, y, namePx, 1, col, a,
                        scale, col,
                        Math.min(1f, tierGlow[tier] + 0.8f * burst));
                if (age >= 420) {
                    float pa = age - 420;
                    float pal = clamp01(pa / 100f) * (1 - easeOut(out));
                    float py = y + 64 * u
                            - 24 * u * (1 - easeBack(pa / 260f));
                    trickText(canvas, "+" + t.lastPoints, cx, py,
                            38 * u, 1, LIME, pal, scale, LIME, 0.6f);
                }
            }
            int[] sparkN = {10, 18, 28, 48};
            sparks(canvas, cx, popY - 20 * u, sparkN[tier], col,
                    (600 + 260 * tier) * u, (age - 440) / 1000f,
                    (3 + tier) * u, t.lastAgeMs);
        }

        // Flight card.
        if (t.summary && t.summaryAgeMs >= 0) {
            long ca = t.summaryAgeMs + adv;
            if (ca < t.summaryForMs) {
                float a = clamp01(ca / 250f)
                        * clamp01((t.summaryForMs - ca) / 600f);
                float cw = 1180 * u, ch = 150 * u, x0 = cx - cw / 2;
                float y0 = (t.statsPage ? 34 * u : popY - ch / 2)
                        - 30 * u * (1 - easeBack(ca / 450f));
                box(canvas, x0, y0, cw, ch, 20 * u, theme[3], 0.82f * a,
                        LIME, 0.55f * a, 3 * u);
                box(canvas, x0 + 20 * u, y0, cw - 40 * u, 4 * u, 0,
                        LIME, a, 0, 0, 0);
                trickText(canvas, "FLIGHT", x0 + 40 * u, y0 + 58 * u,
                        22 * u, 0, theme[4], a, scale, 0, 0);
                int counted = Math.round(t.endedScore
                        * easeOut((ca - 300) / 1100f));
                float done = clamp01((ca - 1400) / 300f);
                trickText(canvas, commas(counted), x0 + 40 * u,
                        y0 + 128 * u, 68 * u, 0, 0xffffff, a, scale,
                        LIME, t.newBest ? done : 0);
                if (t.newBest && ca >= 1450) {
                    float b = clamp01((ca - 1450) / 200f)
                            * (0.8f + 0.2f * (float) Math.sin(
                                    ca / 1000.0 * 6));
                    box(canvas, x0 + 330 * u, y0 + 76 * u, 168 * u,
                            46 * u, 23 * u, LIME, a * b, 0, 0, 0);
                    trickText(canvas, "NEW BEST", x0 + 414 * u,
                            y0 + 108 * u, 24 * u, 1, INK, a * b, scale,
                            0, 0);
                    sparks(canvas, x0 + 414 * u, y0 + 100 * u, 24, LIME,
                            600 * u, (ca - 1450) / 1000f, 4 * u,
                            t.summaryAgeMs);
                } else if (!t.newBest && t.best > 0) {
                    trickText(canvas, "BEST " + commas(t.best),
                            x0 + 340 * u, y0 + 110 * u, 22 * u, 0,
                            theme[4],
                            a * clamp01((ca - 1300) / 200f), scale, 0, 0);
                }
                float f1 = clamp01((ca - 600) / 300f);
                float f2 = clamp01((ca - 820) / 300f);
                float f3 = clamp01((ca - 1040) / 300f);
                float fx = x0 + 530 * u;
                trickText(canvas, "TRICKS", fx, y0 + 62 * u, 19 * u, 0,
                        theme[4], a * f1, scale, 0, 0);
                trickText(canvas, String.valueOf(t.endedTricks), fx,
                        y0 + 108 * u, 34 * u, 0, 0xffffff, a * f1,
                        scale, 0, 0);
                trickText(canvas, "BEST COMBO", fx + 130 * u,
                        y0 + 62 * u, 19 * u, 0, theme[4], a * f2, scale,
                        0, 0);
                trickText(canvas, t.endedBestCombo > 0
                                ? commas(t.endedBestCombo) : "-",
                        fx + 130 * u, y0 + 108 * u, 34 * u, 0, 0xffffff,
                        a * f2, scale, 0, 0);
                if (!t.bestTrick.isEmpty()) {
                    float slot = x0 + cw - 30 * u - (fx + 320 * u);
                    float bpx = 28 * u;
                    float bw = canvasAdvance(t.bestTrick, bpx, scale);
                    if (bw > slot) {
                        bpx = Math.max(14 * u, bpx * slot / bw);
                    }
                    trickText(canvas, "BEST TRICK", fx + 320 * u,
                            y0 + 62 * u, 19 * u, 0, theme[4], a * f3,
                            scale, 0, 0);
                    trickText(canvas, t.bestTrick, fx + 320 * u,
                            y0 + 108 * u, bpx, 0, GOLD, a * f3, scale,
                            0, 0);
                }
            }
        }
    }

    private void box(Canvas canvas, float x, float y, float w, float h,
                     float radius, int fill, float fillA, int edge,
                     float edgeA, float edgeW) {
        dstRect.set(x, y, x + w, y + h);
        if (fillA > 0) {
            paint.setStyle(Paint.Style.FILL);
            paint.setColor(((int) (255 * clamp01(fillA)) << 24) | fill);
            canvas.drawRoundRect(dstRect, radius, radius, paint);
        }
        if (edgeA > 0 && edgeW > 0) {
            paint.setStyle(Paint.Style.STROKE);
            paint.setStrokeWidth(Math.max(1, edgeW));
            paint.setColor(((int) (255 * clamp01(edgeA)) << 24) | edge);
            canvas.drawRoundRect(dstRect, radius, radius, paint);
            paint.setStyle(Paint.Style.FILL);
        }
    }

    private void arc(Canvas canvas, float x, float y, float r, float w,
                     float frac, int color, float alpha) {
        if (alpha <= 0.01f || frac <= 0) return;
        dstRect.set(x - r, y - r, x + r, y + r);
        paint.setStyle(Paint.Style.STROKE);
        paint.setStrokeWidth(Math.max(1, w));
        paint.setStrokeCap(Paint.Cap.ROUND);
        paint.setColor(((int) (255 * clamp01(alpha)) << 24) | color);
        canvas.drawArc(dstRect, -90, 360 * Math.min(1, frac), false,
                paint);
        paint.setStyle(Paint.Style.FILL);
    }

    private void sparks(Canvas canvas, float x, float y, int n, int color,
                        float speed, float sinceS, float size, int seed) {
        float life = 0.85f;
        if (sinceS < 0 || sinceS > life) return;
        float k = 2.6f, fl = 1 - sinceS / life;
        float drift = (1 - (float) Math.exp(-k * sinceS)) / k;
        float u = getHeight() / 1080f;
        paint.setStyle(Paint.Style.STROKE);
        paint.setStrokeCap(Paint.Cap.ROUND);
        for (int i = 0; i < n; i++) {
            float an = noise(seed + i * 3) * 2 * (float) Math.PI;
            float sp = speed * (0.35f + 0.65f * noise(seed + i * 3 + 1));
            float vx = (float) Math.cos(an) * sp;
            float vy = (float) Math.sin(an) * sp * 0.7f - 150 * u;
            float px = x + vx * drift;
            float py = y + vy * drift + 300 * u * sinceS * sinceS;
            float tail = 0.025f * (float) Math.exp(-k * sinceS);
            paint.setStrokeWidth(Math.max(1,
                    (size * (0.6f + 0.8f * noise(seed + i * 3 + 2)))
                            * fl + 1));
            paint.setColor(((int) (255 * clamp01(fl)) << 24) | color);
            canvas.drawLine(px, py, px - vx * tail, py - vy * tail,
                    paint);
        }
        paint.setStyle(Paint.Style.FILL);
    }

    private static float noise(int s) {
        s ^= s >>> 16;
        s *= 0x7feb352d;
        s ^= s >>> 15;
        s *= 0x846ca68b;
        s ^= s >>> 16;
        return (s & 0xffffff) / 16777216f;
    }

    private static float easeOut(float t) {
        t = 1 - clamp01(t);
        return 1 - t * t * t;
    }

    private static float easeBack(float t) {
        t = clamp01(t);
        float c = 1.70158f, u = t - 1;
        return 1 + (c + 1) * u * u * u + c * u * u;
    }

    private static String commas(int v) {
        String raw = String.valueOf(Math.max(0, v));
        StringBuilder out = new StringBuilder();
        for (int i = 0; i < raw.length(); i++) {
            if (i > 0 && (raw.length() - i) % 3 == 0) out.append(',');
            out.append(raw.charAt(i));
        }
        return out.toString();
    }

    private static int alertColor(int alert, int normal) {
        if (alert == 2) return RED;
        if (alert == 1) return AMBER;
        return normal;
    }

    private static int rgb(float r, float g, float b) {
        return ((int) (clamp01(r) * 255) << 16)
                | ((int) (clamp01(g) * 255) << 8)
                | (int) (clamp01(b) * 255);
    }

    private static float clamp01(float v) {
        return v < 0f ? 0f : Math.min(1f, v);
    }

    /**
     * Detail rows contain private-use icon glyphs; the canopy
     * atlas has them, so keep them when the font loaded. Without
     * it, drop them for the system sans.
     */
    String clean(String s) {
        if (s == null || s.isEmpty()) return "";
        if (font != null) return s.trim();
        StringBuilder out = new StringBuilder(s.length());
        boolean lastSpace = false;
        for (int i = 0; i < s.length(); i++) {
            char c = s.charAt(i);
            if (c >= 0xE000 && c <= 0xF8FF) continue;
            if (c == ' ' || c == '\t') {
                if (lastSpace || out.length() == 0) continue;
                lastSpace = true;
            } else {
                lastSpace = false;
            }
            out.append(c);
        }
        return out.toString().trim();
    }
}
