package com.cx10.usbstream;

import java.util.ArrayList;
import java.util.List;
import java.util.Locale;

/**
 * Selectable low-value alarms over the live HUD packet (v17).
 * Pure Java, host-testable; MainActivity owns persistence, the
 * banner and the beep. The PC viewer (cx10-pc-hud-live alarm.go)
 * implements the same items/thresholds/hysteresis so both
 * spectator screens warn identically.
 *
 * Values come from hud_v1 metrics (ids from hud_data.hpp:
 * 1 Voltage, 3 Rc, 4 Mcs, 6 ReceiverVoltage, 13 Altitude);
 * only valid metrics are evaluated, so a disconnected air unit
 * (valid=false, value "--") never false-alarms. Battery: the
 * metric label is CELL or PACK depending on the goggles setting;
 * a cell-scale threshold (<= 5.5 V) against a PACK reading is
 * scaled by the learned cell count, a pack-scale threshold is
 * compared directly.
 */
public final class HudAlarm {

    public static final class Item {
        public final String key;
        public final String name;      // settings UI (Chinese)
        public final String shortName; // banner (latin, font-safe)
        public final int metricId;
        public final String unit;
        public final double step, min, max, hysteresis;
        public final int decimals;
        public boolean enabled;
        public double threshold;
        public boolean active;
        // Last evaluated reading, for the settings UI / banner.
        public boolean haveValue;
        public double value;
        public String valueLabel = "";

        Item(String key, String name, String shortName, int metricId,
             String unit, double step, double min, double max,
             double hysteresis, int decimals,
             boolean enabled, double threshold) {
            this.key = key;
            this.name = name;
            this.shortName = shortName;
            this.metricId = metricId;
            this.unit = unit;
            this.step = step;
            this.min = min;
            this.max = max;
            this.hysteresis = hysteresis;
            this.decimals = decimals;
            this.enabled = enabled;
            this.threshold = threshold;
        }

        public String format(double v) {
            return String.format(Locale.US, "%." + decimals + "f%s",
                    v, unit);
        }

        public void adjust(int dir) {
            double t = threshold + dir * step;
            // Keep binary float dust out of persisted values.
            t = Math.round(t * 100.0) / 100.0;
            threshold = Math.max(min, Math.min(max, t));
        }
    }

    public final List<Item> items = new ArrayList<>();
    public boolean sound = true;
    // Learned pack cell count (battery item, PACK label only).
    private int learnedCells;

    public HudAlarm() {
        items.add(new Item("battery", "電池電壓", "BATTERY", 1, "V",
                0.05, 3.0, 26.0, 0.05, 2, true, 3.50));
        items.add(new Item("rc", "RC 訊號", "RC", 3, "%",
                5, 0, 100, 5, 0, true, 30));
        items.add(new Item("mcs", "VIDEO MCS", "MCS", 4, "",
                1, -2, 10, 1, 0, false, 2));
        items.add(new Item("goggles", "眼鏡電壓", "GOGGLES", 6, "V",
                0.1, 5.0, 13.0, 0.1, 1, false, 7.0));
        items.add(new Item("altitude", "高度", "ALT", 13, "m",
                1, 0, 100, 1, 0, false, 10));
    }

    public Item byKey(String key) {
        for (Item it : items) if (it.key.equals(key)) return it;
        return null;
    }

    /** Effective low threshold for this reading (battery PACK
     *  scaling); other items compare against threshold as-is. */
    double effectiveThreshold(Item it, double value, String label) {
        if ("battery".equals(it.key) && "PACK".equals(label)
                && it.threshold <= 5.5 && value > 6.0) {
            int cells = (int) Math.round(value / 3.9);
            cells = Math.max(2, Math.min(8, cells));
            if (cells > learnedCells) learnedCells = cells;
            if (learnedCells > 0) return it.threshold * learnedCells;
        }
        return it.threshold;
    }

    /**
     * Evaluate one HUD packet. Returns the banner text of the
     * currently active alarms ("" when none). Hysteresis: an
     * alarm trips below the threshold and clears only above
     * threshold + hysteresis, so a value hovering on the line
     * does not chatter the beeper.
     */
    public String evaluate(HudData.Packet packet) {
        if (packet == null) {
            for (Item it : items) {
                it.active = false;
                it.haveValue = false;
            }
            return "";
        }
        StringBuilder banner = new StringBuilder();
        for (Item it : items) {
            HudData.Metric m = null;
            for (HudData.Metric cand : packet.metrics) {
                if (cand.id == it.metricId) { m = cand; break; }
            }
            Double v = null;
            if (m != null && m.valid) {
                try {
                    v = Double.parseDouble(m.value.trim());
                } catch (Exception ignored) {
                    v = null;
                }
            }
            if (v == null || Double.isNaN(v)) {
                it.haveValue = false;
                it.active = false;
                continue;
            }
            it.haveValue = true;
            it.value = v;
            it.valueLabel = m.label == null ? "" : m.label;
            double thr = effectiveThreshold(it, v, it.valueLabel);
            if (!it.enabled) {
                it.active = false;
            } else if (it.active) {
                if (v >= thr + it.hysteresis) it.active = false;
            } else if (v < thr) {
                it.active = true;
            }
            if (it.active) {
                if (banner.length() > 0) banner.append("  ");
                banner.append("⚠ ").append(it.shortName).append(' ')
                        .append(it.format(v)).append(" < ")
                        .append(it.format(thr));
            }
        }
        return banner.toString();
    }

    public boolean anyActive() {
        for (Item it : items) if (it.active) return true;
        return false;
    }
}
