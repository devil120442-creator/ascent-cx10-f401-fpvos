import com.cx10.usbdiag.DiagVerdict;
public class DiagVerdictTest {
    static void eq(String want, String got) {
        if (!want.equals(got)) throw new AssertionError(want + " != " + got);
        if (DiagVerdict.describe(got) == null || DiagVerdict.describe(got).isEmpty())
            throw new AssertionError("no describe for " + got);
    }
    public static void main(String[] a) {
        eq("NO_USB_HOST_FEATURE", DiagVerdict.classify(false,false,false,false,false,false,false,false));
        eq("NO_DEVICE_ENUMERATED", DiagVerdict.classify(true,false,false,false,false,false,false,false));
        eq("DEVICE_BUT_NOT_CX10", DiagVerdict.classify(true,true,false,false,false,false,false,false));
        eq("ENUM_OK_ETHERNET_IP_OK", DiagVerdict.classify(true,true,true,true,true,false,true,true));
        eq("ENUM_OK_USB_IFACE_IGNORED", DiagVerdict.classify(true,true,true,true,true,true,false,false));
        eq("ENUM_OK_ETH_IFACE_NO_GOGGLES_IP", DiagVerdict.classify(true,true,true,true,true,false,true,false));
        eq("ENUM_OK_NCM_NO_NET_IFACE", DiagVerdict.classify(true,true,true,true,true,false,false,false));
        eq("ENUM_OK_INTERFACES_UNEXPECTED", DiagVerdict.classify(true,true,true,false,false,false,false,false));
        System.out.println("DiagVerdictTest PASS");
    }
}
