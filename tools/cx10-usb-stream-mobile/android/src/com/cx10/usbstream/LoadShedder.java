package com.cx10.usbstream;

/**
 * Temporal-layer load shedding for the CX10 USB stream viewer.
 * Pure Java, host-testable.
 *
 * A picture may only reference temporal_id <= its own, so
 * shedding AUs above a tid ceiling cannot break the base-layer
 * reference chain. But once a layer has been shed, later AUs of
 * that same layer may reference the shed ones, so the ceiling
 * only ever lowers within a GOP and resets at the next keyframe
 * (Dot review of v11: do not re-admit a shed layer just because
 * the queue dipped).
 *
 * Note the Pad 5 v11 video (2026-12-17): queue 524->1217 KB,
 * shed count stayed 0 at 1536x864 AU 90 fps -- this encoder
 * marks everything tid 0, so shedding never fires there and
 * the fix has to come from pipeline throughput / render load,
 * not from this class. It stays as protection for streams that
 * do carry temporal layers.
 */
public final class LoadShedder {

    static final long SHED_TID2_BYTES = 160 * 1024;
    static final long SHED_TID1_BYTES = 384 * 1024;

    /** Highest temporal id currently admitted; 99 = all. */
    private int ceiling = 99;

    public synchronized boolean shouldShed(int temporalId,
                                           boolean keyframe,
                                           long queueBytes) {
        if (keyframe) {
            ceiling = 99;
            return false;
        }
        if (queueBytes > SHED_TID1_BYTES) {
            ceiling = Math.min(ceiling, 0);
        } else if (queueBytes > SHED_TID2_BYTES) {
            ceiling = Math.min(ceiling, 1);
        }
        return temporalId > ceiling;
    }

    public synchronized int ceiling() {
        return ceiling;
    }
}
