import com.cx10.usbstream.HudAlarm;
import com.cx10.usbstream.HudData;

public class HudAlarmTest {
    static int checks;
    static void check(boolean cond, String what) {
        checks++;
        if (!cond) throw new AssertionError(what);
    }

    static HudData.Packet packet(Object... idLabelValue) {
        HudData.Packet p = new HudData.Packet();
        for (int i = 0; i < idLabelValue.length; i += 3) {
            HudData.Metric m = new HudData.Metric();
            m.id = (Integer) idLabelValue[i];
            m.label = (String) idLabelValue[i + 1];
            m.value = (String) idLabelValue[i + 2];
            m.valid = !"--".equals(m.value);
            p.metrics.add(m);
        }
        return p;
    }

    public static void main(String[] args) {
        HudAlarm a = new HudAlarm();
        // Defaults: battery + RC on, others off.
        check(a.byKey("battery").enabled, "battery default on");
        check(a.byKey("rc").enabled, "rc default on");
        check(!a.byKey("mcs").enabled, "mcs default off");

        // Healthy values: no alarm.
        check(a.evaluate(packet(1, "CELL", "4.10", 3, "LQ", "95"))
                .isEmpty(), "healthy no alarm");
        // Low cell + low RC trip together.
        String b = a.evaluate(packet(1, "CELL", "3.42", 3, "LQ", "22"));
        check(b.contains("BATTERY 3.42V < 3.50V"), "battery banner: " + b);
        check(b.contains("RC 22% < 30%"), "rc banner: " + b);
        // Hysteresis: 3.52 is above threshold but inside the
        // 0.05 band, alarm stays; 3.56 clears.
        check(a.evaluate(packet(1, "CELL", "3.52", 3, "LQ", "60"))
                .contains("BATTERY"), "hysteresis holds");
        check(a.evaluate(packet(1, "CELL", "3.56", 3, "LQ", "60"))
                .isEmpty(), "hysteresis clears");
        // Invalid / missing metrics never alarm.
        check(a.evaluate(packet(1, "CELL", "--", 3, "LQ", "--"))
                .isEmpty(), "invalid no alarm");
        check(a.evaluate(packet()).isEmpty(), "no metrics no alarm");
        check(a.evaluate(null).isEmpty(), "null packet no alarm");

        // PACK label: cell threshold scales by learned cells.
        HudAlarm pack = new HudAlarm();
        check(pack.evaluate(packet(1, "PACK", "16.40")).isEmpty(),
                "4S full no alarm");
        String pb = pack.evaluate(packet(1, "PACK", "13.80"));
        check(pb.contains("BATTERY 13.80V < 14.00V"),
                "4S low banner: " + pb);
        // Pack-scale threshold compares directly.
        pack.byKey("battery").threshold = 14.40;
        check(pack.evaluate(packet(1, "PACK", "14.20"))
                .contains("< 14.40V"), "pack threshold direct");

        // Disabled item never alarms; enabling MCS works.
        HudAlarm m = new HudAlarm();
        check(m.evaluate(packet(4, "VIDEO MCS", "0")).isEmpty(),
                "mcs disabled no alarm");
        m.byKey("mcs").enabled = true;
        check(m.evaluate(packet(4, "VIDEO MCS", "1"))
                .contains("MCS 1 < 2"), "mcs alarm");
        check(m.evaluate(packet(4, "VIDEO MCS", "3")).isEmpty(),
                "mcs clears with hysteresis");

        // Adjust clamps to range and step.
        HudAlarm.Item rc = new HudAlarm().byKey("rc");
        rc.adjust(1);
        check(rc.threshold == 35, "rc step up");
        for (int i = 0; i < 30; i++) rc.adjust(-1);
        check(rc.threshold == 0, "rc clamp min");
        HudAlarm.Item bat = new HudAlarm().byKey("battery");
        bat.adjust(-1);
        check(Math.abs(bat.threshold - 3.45) < 1e-9, "battery step");

        System.out.println("HudAlarmTest OK (" + checks + " checks)");
    }
}
