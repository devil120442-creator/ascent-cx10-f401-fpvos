package com.cx10.usbstream;

import android.content.Context;
import android.graphics.Bitmap;

import java.io.ByteArrayOutputStream;
import java.io.InputStream;
import java.util.Arrays;
import java.util.HashMap;
import java.util.Map;
import java.util.zip.GZIPInputStream;

/**
 * The goggles canopy font atlas (assets/canopy-font.kuf.gz, the
 * same asset the PC HUD compose tool embeds), so tablet HUD text
 * has the goggles' glyph shapes and advances instead of the
 * Android system sans (v13 mismatch reported on hardware).
 *
 * Format (render.go loadFont): u32 magic 'KUFI', u32 version 1,
 * u32 pixels/cell/baseline, u32 count, then per glyph u32 code,
 * u32 width, u32 advance (1/64 px), width*cell ink bytes, then
 * count*count i16 kerning (1/64 px). Glyphs sorted by code.
 */
public final class CanopyFont {

    public final int pixels;
    public final int cell;
    public final int baseline;

    private final int[] codes;
    private final int[] widths;
    private final int[] advances;
    private final byte[][] ink;
    private final short[] kerning;

    // Rasterized strips, keyed by text+colour; HUD strings repeat
    // at 10 Hz, so this keeps per-frame allocation near zero.
    private final Map<String, Bitmap> stripCache = new HashMap<>();

    private CanopyFont(int pixels, int cell, int baseline, int count) {
        this.pixels = pixels;
        this.cell = cell;
        this.baseline = baseline;
        codes = new int[count];
        widths = new int[count];
        advances = new int[count];
        ink = new byte[count][];
        kerning = new short[count * count];
    }

    public static CanopyFont load(Context context) {
        try {
            InputStream raw = context.getAssets()
                    .open("canopy-font.kuf.gz");
            GZIPInputStream gz = new GZIPInputStream(raw);
            ByteArrayOutputStream out = new ByteArrayOutputStream();
            byte[] buf = new byte[16384];
            int n;
            while ((n = gz.read(buf)) > 0) out.write(buf, 0, n);
            gz.close();
            return parse(out.toByteArray());
        } catch (Exception e) {
            return null; // caller falls back to system sans
        }
    }

    static CanopyFont parse(byte[] b) {
        int[] at = {0};
        if (u32(b, at) != 0x4649554b || u32(b, at) != 1) {
            throw new IllegalArgumentException("bad canopy font");
        }
        int pixels = (int) u32(b, at);
        int cell = (int) u32(b, at);
        int baseline = (int) u32(b, at);
        int count = (int) u32(b, at);
        if (count < 2 || count > 1024 || cell < 8 || cell > 256) {
            throw new IllegalArgumentException("bad canopy font size");
        }
        CanopyFont f = new CanopyFont(pixels, cell, baseline, count);
        for (int i = 0; i < count; i++) {
            f.codes[i] = (int) u32(b, at);
            f.widths[i] = (int) u32(b, at);
            f.advances[i] = (int) u32(b, at);
            int size = f.widths[i] * cell;
            if (f.widths[i] < 1 || f.widths[i] > 192
                    || at[0] + size > b.length) {
                throw new IllegalArgumentException("bad glyph");
            }
            f.ink[i] = Arrays.copyOfRange(b, at[0], at[0] + size);
            at[0] += size;
        }
        for (int i = 0; i < f.kerning.length; i++) {
            if (at[0] + 2 > b.length) {
                throw new IllegalArgumentException("bad kerning");
            }
            f.kerning[i] = (short) ((b[at[0]] & 0xff)
                    | ((b[at[0] + 1] & 0xff) << 8));
            at[0] += 2;
        }
        return f;
    }

    private static long u32(byte[] b, int[] at) {
        if (at[0] + 4 > b.length) {
            throw new IllegalArgumentException("truncated font");
        }
        long v = (b[at[0]] & 0xffL) | ((b[at[0] + 1] & 0xffL) << 8)
                | ((b[at[0] + 2] & 0xffL) << 16)
                | ((b[at[0] + 3] & 0xffL) << 24);
        at[0] += 4;
        return v;
    }

    private int glyph(int code) {
        int i = Arrays.binarySearch(codes, code);
        if (i >= 0) return i;
        i = Arrays.binarySearch(codes, '?');
        return i >= 0 ? i : 0;
    }

    private int[] indices(String text) {
        int[] idx = new int[text.codePointCount(0, text.length())];
        int j = 0;
        for (int i = 0; i < text.length();) {
            int cp = text.codePointAt(i);
            idx[j++] = glyph(cp);
            i += Character.charCount(cp);
        }
        return idx;
    }

    /** Advance in font px (unscaled), kerning included. */
    public float advance(String text) {
        int[] idx = indices(text);
        long w = 0;
        for (int i = 0; i < idx.length; i++) {
            w += advances[idx[i]];
            if (i + 1 < idx.length) {
                w += kerning[idx[i] * codes.length + idx[i + 1]];
            }
        }
        return Math.max(0, w) / 64f;
    }

    /** Strip width the goggles rasterize: advance+6, 16-aligned. */
    public int stripWidth(String text) {
        return ((int) Math.ceil(advance(text) + 6) + 15) & ~15;
    }

    /**
     * Text rasterized into an ARGB strip tinted {@code rgb}
     * (0xRRGGBB), alpha from glyph ink. Cached; do not recycle.
     */
    public Bitmap strip(String text, int rgb) {
        String key = rgb + "\n" + text;
        Bitmap cached = stripCache.get(key);
        if (cached != null) return cached;
        if (stripCache.size() > 256) stripCache.clear();
        int w = Math.max(16, stripWidth(text));
        int[] px = new int[w * cell];
        int[] idx = indices(text);
        long cursor = 0; // 1/64 px
        for (int i = 0; i < idx.length; i++) {
            int gi = idx[i];
            float pos = cursor / 64f;
            int x0 = (int) Math.floor(pos);
            float frac = pos - x0;
            byte[] g = ink[gi];
            int gw = widths[gi];
            for (int y = 0; y < cell; y++) {
                for (int x = 0; x < gw; x++) {
                    int a = g[y * gw + x] & 0xff;
                    if (a == 0) continue;
                    for (int d = 0; d < 2; d++) {
                        int dest = x0 + x + d;
                        if (dest < 0 || dest >= w) continue;
                        float weight = d == 0 ? 1 - frac : frac;
                        int at = y * w + dest;
                        int na = (px[at] >>> 24)
                                + Math.round(a * weight);
                        if (na > 255) na = 255;
                        px[at] = (na << 24) | rgb;
                    }
                }
            }
            cursor += advances[gi];
            if (i + 1 < idx.length) {
                cursor += kerning[gi * codes.length + idx[i + 1]];
            }
        }
        Bitmap bmp = Bitmap.createBitmap(px, w, cell,
                Bitmap.Config.ARGB_8888);
        stripCache.put(key, bmp);
        return bmp;
    }
}
