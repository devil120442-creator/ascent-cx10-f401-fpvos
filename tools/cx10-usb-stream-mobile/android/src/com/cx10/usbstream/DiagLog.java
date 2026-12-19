package com.cx10.usbstream;

import java.text.SimpleDateFormat;
import java.util.ArrayDeque;
import java.util.Date;
import java.util.Locale;

/** v24: bounded timestamped status history for field diagnosis.
 * Status lines used to flash past faster than a screenshot;
 * every setStatus() now lands here and can be copied/shared. */
public final class DiagLog {
    private static final int MAX_ENTRIES = 200;
    private final ArrayDeque<String> entries = new ArrayDeque<>();
    private String lastText;

    public synchronized void add(String text) {
        if (text == null || text.equals(lastText)) return;
        lastText = text;
        String ts = new SimpleDateFormat("HH:mm:ss.SSS", Locale.US)
                .format(new Date());
        entries.addLast("[" + ts + "] " + text);
        while (entries.size() > MAX_ENTRIES) entries.removeFirst();
    }

    public synchronized String snapshot() {
        StringBuilder sb = new StringBuilder();
        sb.append("CX10 USB 直播診斷 log\n");
        for (String e : entries) sb.append(e).append("\n---\n");
        return sb.toString();
    }

    public synchronized int size() { return entries.size(); }
    public synchronized void clear() { entries.clear(); lastText = null; }
}
