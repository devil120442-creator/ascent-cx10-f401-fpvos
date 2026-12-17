package com.cx10.usbstream;

import android.content.Context;
import android.graphics.Bitmap;
import android.graphics.Canvas;
import android.graphics.LinearGradient;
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
 * Transparent HUD overlay drawn by the tablet (Android v13).
 *
 * The goggles send display-ready HUD state (hud_v1) in the TS
 * stream; this view draws it with Android Canvas at the HUD packet
 * rate (~10 Hz), never at video fps, and only invalidates itself.
 * It sits above the MediaCodec SurfaceView and never touches that
 * surface (lockCanvas on the producer surface broke output in v5).
 *
 * Layout follows the goggles canopy/arena panels (left/right
 * wedges, primary/secondary/state/detail rows, segmented tracks,
 * theme colours from the PC HUD compose tool) in flat form: the
 * exact perspective warp and canopy font stay on the goggles/PC
 * tool, the tablet uses its system sans. The Betaflight OSD grid
 * uses the same glyph atlas as the goggles/PC tool
 * (assets/betaflight.kui.gz, 512 glyphs), so icons match.
 */
public final class HudOverlayView extends View {

    // Theme colours (text, data, accent, ground, quiet), mirroring
    // hudThemes in the PC HUD compose tool / goggles hud_theme.
    private static final int[][] THEMES = {
            {0xffffff, 0x00e6ff, 0xb3ff00, 0x062033, 0x8c9eb3}, // KESTREL
            {0xfff5e6, 0xffb021, 0xff6b1a, 0x1a0e06, 0xb3a18f}, // EMBER
            {0xffffff, 0x8fd4ff, 0x00e6ff, 0x06182b, 0x94a8bd}, // ICE
            {0xffffff, 0xcfd9de, 0xffffff, 0x101314, 0x808a8f}, // MONO
            {0xffffff, 0x7dc4ff, 0xd46bff, 0x17082b, 0x9e94b8}, // VIOLET
    };
    private static final int AMBER = 0xffb826;
    private static final int RED = 0xff4d40;
    private static final int REST = 0xa9b4bd;

    private final Paint paint = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Paint textPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Path path = new Path();
    private final Rect srcRect = new Rect();
    private final RectF dstRect = new RectF();

    private HudData.Packet packet;
    private boolean bfVisible;
    private Bitmap bfAtlas;
    private int bfGlyphW, bfGlyphH;

    public HudOverlayView(Context context) {
        super(context);
        setWillNotDraw(false);
        textPaint.setTypeface(Typeface.create("sans-serif",
                Typeface.BOLD));
        loadBfAtlas(context);
    }

    public void setPacket(HudData.Packet packet, boolean bfVisible) {
        this.packet = packet;
        this.bfVisible = bfVisible;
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
            // Rearrange 512 glyphs into a 32x16 sheet: a 28x22016
            // strip would exceed common GPU texture limits.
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
            bfAtlas = null; // ASCII fallback in drawBfGrid
        }
    }

    private static int le32(byte[] b, int off) {
        return (b[off] & 0xff) | ((b[off + 1] & 0xff) << 8)
                | ((b[off + 2] & 0xff) << 16) | ((b[off + 3] & 0xff) << 24);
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
                drawCentered(canvas, "KESTREL", w / 2, h * 0.39f,
                        48f * h / 1080f * scale, theme[0], 0.9f);
                drawCentered(canvas, clean(p.status), w / 2, h * 0.44f,
                        20f * h / 1080f * scale, theme[4], 1f);
            }
        }
        if (!p.clock.isEmpty()) {
            drawCentered(canvas, p.clock, w / 2, 44f * h / 1080f,
                    24f * h / 1080f * scale, theme[0], 0.9f);
        }
        if (bfVisible && p.osdFresh && p.grid != null) {
            drawBfGrid(canvas, p, theme);
        }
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
                    // No atlas: printable ASCII only, icons skipped.
                    textPaint.setTextSize(cellH * 0.72f);
                    textPaint.setColor(0xff000000 | theme[0]);
                    textPaint.setTextAlign(Paint.Align.LEFT);
                    canvas.drawText(String.valueOf((char) glyph),
                            dx, dy + cellH * 0.78f, textPaint);
                }
            }
        }
    }

    private void drawCanopyPanel(Canvas canvas, HudData.Packet p,
                                 boolean left, int[] theme, float scale) {
        HudData.Panel panel = p.panels[left ? 0 : 1];
        if (!panel.visible) return;
        float w = getWidth(), h = getHeight();
        float edge = left ? 0 : w;
        float inner = left ? w * 0.32f : w * 0.68f;
        float top = h * 0.665f, bottom = h * 0.985f;
        float content = clamp01(panel.dim * panel.block);
        if (left && !panel.fresh) content *= 0.75f;

        // Wedge ground, fading towards the centre and the top.
        path.reset();
        path.moveTo(edge, top);
        path.lineTo(inner, top + h * 0.055f);
        path.lineTo(inner, bottom - h * 0.035f);
        path.lineTo(edge, bottom);
        path.close();
        int ground = theme[3];
        int aEdge = (int) (255 * 0.66f * clamp01(panel.dim * panel.shade));
        paint.setStyle(Paint.Style.FILL);
        paint.setShader(new LinearGradient(edge, 0, inner, 0,
                (aEdge << 24) | ground, ground, Shader.TileMode.CLAMP));
        canvas.drawPath(path, paint);
        paint.setShader(null);

        float x = left ? w * 0.025f : w * 0.975f;
        Paint.Align align = left ? Paint.Align.LEFT : Paint.Align.RIGHT;
        float dir = left ? 1f : -1f;
        float unit = h / 1080f * scale;

        // Rails (top/bottom rules), accent while picked/armed.
        drawRail(canvas, left, top + h * 0.012f, panel, theme);
        drawRail(canvas, left, bottom - h * 0.012f, panel, theme);

        // Recording / WiFi / debug marks, state word.
        float stateY = h * 0.725f;
        float cursor = x;
        if (left && (panel.recording || !panel.recFailed.isEmpty())) {
            if (panel.recording && panel.recDot) {
                paint.setColor(0xff000000 | RED);
                paint.setStyle(Paint.Style.FILL);
                canvas.drawCircle(cursor + 7 * unit, stateY - 9 * unit,
                        7 * unit, paint);
            }
            String rec = panel.recording ? "REC" : clean(panel.recFailed);
            cursor += dir * (22 * unit
                    + drawText(canvas, rec, cursor + dir * 22 * unit,
                            stateY, 30 * unit, RED, 1f, align));
        }
        if (left && (panel.wifi || panel.debug)) {
            String marks = (panel.wifi ? "WiFi " : "")
                    + (panel.debug ? "DBG" : "");
            drawText(canvas, marks.trim(), cursor + dir * 14 * unit,
                    stateY, 24 * unit, theme[4], content, align);
        }
        if (!panel.state.isEmpty()) {
            int col = panel.stateAlert > 0 ? alertColor(panel.stateAlert,
                    theme[4]) : (panel.armed ? theme[2] : theme[4]);
            float alpha = content * clamp01(panel.stateOpacity);
            float sx = left ? Math.max(cursor + 18 * unit, w * 0.10f) : x;
            drawText(canvas, clean(panel.state), sx, stateY,
                    40 * unit, col, alpha, align);
        }

        // Primary + unit + secondary.
        float primaryY = h * 0.815f;
        int primaryCol = panel.primaryAlert > 0
                ? alertColor(panel.primaryAlert, theme[0])
                : (panel.primaryUnit.isEmpty() ? theme[4] : theme[0]);
        float primaryAlpha = content
                * (panel.primaryBlinkDim ? 0.45f : 1f);
        float used = drawText(canvas, clean(panel.primary), x, primaryY,
                74 * unit, primaryCol, primaryAlpha, align);
        float cx = x + dir * (used + 8 * unit);
        if (!panel.primaryUnit.isEmpty()) {
            cx += dir * (drawText(canvas, clean(panel.primaryUnit), cx,
                    primaryY, 32 * unit, theme[0], content * 0.72f, align)
                    + 14 * unit);
        }
        if (!panel.secondary.isEmpty()) {
            cx += dir * drawText(canvas, "•", cx, primaryY, 32 * unit,
                    theme[4], content, align);
            cx += dir * 12 * unit;
            cx += dir * (drawText(canvas, clean(panel.secondary), cx,
                    primaryY, 34 * unit, theme[0], content * 0.82f, align)
                    + 6 * unit);
            drawText(canvas, clean(panel.secondaryUnit), cx, primaryY,
                    26 * unit, theme[0], content * 0.72f, align);
        }

        // Labels + segmented tracks.
        float labelW = Math.max(
                measure(clean(panel.upperLabel), 22 * unit),
                measure(clean(panel.lowerLabel), 22 * unit));
        float trackStart = x + dir * (labelW + 14 * unit);
        float trackEnd = left ? w * 0.285f : w * 0.715f;
        drawText(canvas, clean(panel.upperLabel), x, h * 0.855f,
                22 * unit, theme[0], content, align);
        drawText(canvas, clean(panel.lowerLabel), x, h * 0.885f,
                22 * unit, theme[2], content, align);
        drawTrack(canvas, trackStart, trackEnd, h * 0.845f, 11 * unit,
                20, panel.upperLevel,
                panel.upperAlert > 0
                        ? alertColor(panel.upperAlert, theme[1]) : theme[1],
                content, panel.block);
        drawTrack(canvas, trackStart, trackEnd, h * 0.878f, 6 * unit,
                left ? 20 : 7, panel.lowerLevel,
                alertColor(panel.lowerAlert, theme[2]),
                content, panel.block);

        if (!p.details) return;
        drawDetailRow(canvas, panel.detail1, panel.detail1Tail,
                panel.detail1Alert, x, h * 0.930f, 30 * unit,
                theme, content, align, dir);
        drawDetailRow(canvas, panel.detail2, panel.detail2Tail,
                panel.detail2Alert, x, h * 0.968f, 30 * unit,
                theme, content, align, dir);
    }

    private void drawDetailRow(Canvas canvas, String body, String tail,
                               int alert, float x, float y, float size,
                               int[] theme, float alpha,
                               Paint.Align align, float dir) {
        String b = clean(body), t = clean(tail);
        if (b.isEmpty() && t.isEmpty()) return;
        float used = drawText(canvas, b, x, y, size,
                alertColor(alert, theme[0]), alpha, align);
        if (!t.isEmpty()) {
            drawText(canvas, t, x + dir * used, y, size,
                    alertColor(alert, theme[0]), alpha, align);
        }
    }

    private void drawRail(Canvas canvas, boolean left, float y,
                          HudData.Panel panel, int[] theme) {
        float w = getWidth(), h = getHeight();
        float x0 = left ? 0 : w;
        float reach = w * 0.30f * (panel.picked ? 1f : clamp01(panel.rule));
        float x1 = left ? reach : w - reach;
        int col = (panel.picked || panel.armed) ? theme[2] : REST;
        float alpha = panel.picked ? 1f : 0.8f * clamp01(panel.railDim);
        paint.setStyle(Paint.Style.STROKE);
        paint.setStrokeWidth(Math.max(1.5f, h / 360f));
        paint.setColor(((int) (255 * alpha) << 24) | col);
        canvas.drawLine(x0, y, x1, y, paint);
        paint.setStyle(Paint.Style.FILL);
    }

    private void drawTrack(Canvas canvas, float start, float end, float y,
                           float height, int segments, float level,
                           int color, float alpha, float block) {
        if (segments <= 0 || alpha <= 0) return;
        float total = Math.abs(end - start);
        float dir = end >= start ? 1f : -1f;
        float pitch = total / segments;
        int shown = Math.round(clamp01(level) * segments);
        int revealed = Math.round(clamp01(block) * segments);
        paint.setStyle(Paint.Style.FILL);
        for (int i = 0; i < segments && i < revealed; i++) {
            float factor = 1f - 0.32f * i / Math.max(1, segments - 1);
            float segW = pitch * factor * 10f / 13f;
            float sx = start + dir * pitch * i;
            float a = i < shown
                    ? 0.7f + 0.3f * (1f - (float) i / segments) : 0.12f;
            paint.setColor(((int) (255 * a * alpha) << 24) | color);
            float leftEdge = dir > 0 ? sx : sx - segW;
            canvas.drawRect(leftEdge, y - height * factor,
                    leftEdge + segW, y, paint);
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
        Paint.Align align = left ? Paint.Align.LEFT : Paint.Align.RIGHT;
        float dir = left ? 1f : -1f;
        // Arena y/size are world units above the first bar; map the
        // panel's 0.9 world height onto the wedge height.
        float worldToPx = (bottom - top) / 0.9f * scale;
        float baseY = bottom - h * 0.055f;
        for (HudData.ArenaBar bar : panel.bars) {
            float y = baseY - bar.y * worldToPx;
            float barH = Math.max(3f, bar.height * worldToPx);
            float barW = w * 0.30f;
            float cursor = x;
            int segments = 34;
            float pitch = barW / segments;
            int done = 0;
            for (HudData.ArenaPart part : bar.parts) {
                int count = Math.round(clamp01(part.value) * segments);
                paint.setColor((0xE6 << 24) | rgb(part.r, part.g, part.b));
                for (int i = 0; i < count && done < segments; i++, done++) {
                    float sx = cursor + dir * pitch * done;
                    float leftEdge = dir > 0 ? sx : sx - pitch * 0.8f;
                    canvas.drawRect(leftEdge, y - barH,
                            leftEdge + pitch * 0.8f, y, paint);
                }
            }
        }
        for (HudData.ArenaRow row : panel.rows) {
            float y = baseY - row.y * worldToPx;
            float size = Math.max(12f, row.size * worldToPx * 1.35f);
            float used = drawText(canvas, clean(row.text.text), x, y, size,
                    rgb(row.text.r, row.text.g, row.text.b), 1f, align);
            if (!row.lead.text.isEmpty()) {
                drawText(canvas, clean(row.lead.text),
                        x + dir * used, y, size,
                        rgb(row.lead.r, row.lead.g, row.lead.b), 1f, align);
            }
        }
    }

    // ---- Text helpers ---------------------------------------------------------

    private float measure(String text, float size) {
        if (text.isEmpty()) return 0;
        textPaint.setTextSize(size);
        return textPaint.measureText(text);
    }

    /** Draws text, returns its advance width. Alpha is 0..1. */
    private float drawText(Canvas canvas, String text, float x, float y,
                           float size, int color, float alpha,
                           Paint.Align align) {
        if (text.isEmpty() || alpha <= 0) return 0;
        textPaint.setTextSize(size);
        textPaint.setTextAlign(align);
        float width = textPaint.measureText(text);
        // Dark halo first so HUD stays readable over bright video.
        textPaint.setColor(((int) (200 * clamp01(alpha)) << 24));
        float o = Math.max(1f, size / 18f);
        canvas.drawText(text, x + o, y + o, textPaint);
        textPaint.setColor(((int) (255 * clamp01(alpha)) << 24) | color);
        canvas.drawText(text, x, y, textPaint);
        return width;
    }

    private void drawCentered(Canvas canvas, String text, float x, float y,
                              float size, int color, float alpha) {
        drawText(canvas, text, x, y, size, color, alpha,
                Paint.Align.CENTER);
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
     * Goggles detail rows contain private-use icon glyphs (canopy
     * font); the tablet system font has none, so drop them and
     * collapse the padding spaces that followed.
     */
    static String clean(String s) {
        if (s == null || s.isEmpty()) return "";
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
