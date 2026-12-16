package com.cx10.usbdiag;

import android.app.Activity;
import android.content.BroadcastReceiver;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.content.pm.PackageManager;
import android.hardware.usb.UsbConstants;
import android.hardware.usb.UsbDevice;
import android.hardware.usb.UsbEndpoint;
import android.hardware.usb.UsbInterface;
import android.hardware.usb.UsbManager;
import android.net.ConnectivityManager;
import android.net.LinkProperties;
import android.net.Network;
import android.net.NetworkCapabilities;
import android.os.Build;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.view.ViewGroup;
import android.widget.Button;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;
import android.widget.Toast;

import java.net.InetAddress;
import java.net.NetworkInterface;
import java.text.SimpleDateFormat;
import java.util.ArrayList;
import java.util.Collections;
import java.util.Date;
import java.util.List;
import java.util.Locale;
import java.util.Map;

/**
 * Read-only USB enumeration diagnostic for the CX10 goggles on Android
 * (built for the Xiaomi Pad 5 case: r81 flashed, still no Ethernet).
 *
 * It only lists what UsbManager enumerates plus the network interfaces
 * the kernel created. It never requests USB permission, never claims an
 * interface, and never transfers data, so it cannot disturb the goggles
 * or the single stream viewer.
 */
public class MainActivity extends Activity {
    private static final int CX10_VID = 0x1d6b;
    private static final int CX10_PID = 0x0104;

    private TextView reportView;
    private String lastReport = "";
    private final List<String> events = new ArrayList<>();
    private final Handler handler = new Handler(Looper.getMainLooper());
    private final Runnable ticker = new Runnable() {
        @Override public void run() {
            refresh();
            handler.postDelayed(this, 2000);
        }
    };

    private final BroadcastReceiver usbReceiver = new BroadcastReceiver() {
        @Override public void onReceive(Context context, Intent intent) {
            String action = intent.getAction();
            UsbDevice device = intent.getParcelableExtra(UsbManager.EXTRA_DEVICE);
            String id = device == null ? "?"
                    : String.format(Locale.US, "%04x:%04x",
                            device.getVendorId(), device.getProductId());
            events.add(stamp() + " " + action + " " + id);
            refresh();
        }
    };

    @Override protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);

        LinearLayout root = new LinearLayout(this);
        root.setOrientation(LinearLayout.VERTICAL);
        root.setPadding(24, 24, 24, 24);

        LinearLayout buttons = new LinearLayout(this);
        buttons.setOrientation(LinearLayout.HORIZONTAL);
        Button refresh = new Button(this);
        refresh.setText("重新整理");
        refresh.setOnClickListener(new android.view.View.OnClickListener() {
            @Override public void onClick(android.view.View v) { refresh(); }
        });
        Button copy = new Button(this);
        copy.setText("複製報告");
        copy.setOnClickListener(new android.view.View.OnClickListener() {
            @Override public void onClick(android.view.View v) {
            ClipboardManager cm = (ClipboardManager) getSystemService(CLIPBOARD_SERVICE);
            if (cm != null) {
                cm.setPrimaryClip(ClipData.newPlainText("cx10-usb-diag", lastReport));
                Toast.makeText(MainActivity.this, "報告已複製，貼回聊天室即可", Toast.LENGTH_LONG).show();
            }
            }
        });
        buttons.addView(refresh);
        buttons.addView(copy);
        root.addView(buttons);

        ScrollView scroll = new ScrollView(this);
        reportView = new TextView(this);
        reportView.setTextSize(13);
        reportView.setTypeface(android.graphics.Typeface.MONOSPACE);
        reportView.setTextIsSelectable(true);
        scroll.addView(reportView);
        root.addView(scroll, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f));
        setContentView(root);
    }

    @Override protected void onResume() {
        super.onResume();
        IntentFilter filter = new IntentFilter();
        filter.addAction(UsbManager.ACTION_USB_DEVICE_ATTACHED);
        filter.addAction(UsbManager.ACTION_USB_DEVICE_DETACHED);
        if (Build.VERSION.SDK_INT >= 33) {
            registerReceiver(usbReceiver, filter, Context.RECEIVER_NOT_EXPORTED);
        } else {
            registerReceiver(usbReceiver, filter);
        }
        handler.post(ticker);
    }

    @Override protected void onPause() {
        super.onPause();
        handler.removeCallbacks(ticker);
        try { unregisterReceiver(usbReceiver); } catch (IllegalArgumentException ignored) {}
    }

    private static String stamp() {
        return new SimpleDateFormat("HH:mm:ss", Locale.US).format(new Date());
    }

    private static String hex2(int v) {
        return String.format(Locale.US, "%02x", v & 0xff);
    }

    private static String className(int cls, int sub) {
        switch (cls) {
            case UsbConstants.USB_CLASS_COMM:
                if (sub == 0x0d) return "CDC Control / NCM";
                if (sub == 0x06) return "CDC Control / ECM";
                if (sub == 0x02) return "CDC Control / ACM";
                return "CDC Control";
            case UsbConstants.USB_CLASS_CDC_DATA: return "CDC Data";
            case UsbConstants.USB_CLASS_MISC: return "Misc (IAD)";
            case UsbConstants.USB_CLASS_VENDOR_SPEC: return "Vendor specific";
            case UsbConstants.USB_CLASS_PER_INTERFACE: return "Per-interface";
            default: return "class " + hex2(cls);
        }
    }

    private void refresh() {
        StringBuilder sb = new StringBuilder();
        sb.append("CX10 USB 枚舉診斷（唯讀，不請求權限、不傳資料）\n");
        sb.append("時間 ").append(new SimpleDateFormat("yyyy-MM-dd HH:mm:ss", Locale.US)
                .format(new Date())).append('\n');
        sb.append("裝置 ").append(Build.MANUFACTURER).append(' ').append(Build.MODEL)
          .append(" Android ").append(Build.VERSION.RELEASE)
          .append(" (API ").append(Build.VERSION.SDK_INT).append(")\n");

        boolean hostFeature = getPackageManager()
                .hasSystemFeature(PackageManager.FEATURE_USB_HOST);
        sb.append("USB host 功能: ").append(hostFeature ? "有" : "無").append("\n\n");

        UsbManager usb = (UsbManager) getSystemService(USB_SERVICE);
        Map<String, UsbDevice> devices = usb == null
                ? Collections.emptyMap() : usb.getDeviceList();
        sb.append("USB 裝置數: ").append(devices.size()).append('\n');

        boolean cx10 = false, ncmControl = false, cdcData = false;
        for (UsbDevice d : devices.values()) {
            boolean isCx10 = d.getVendorId() == CX10_VID && d.getProductId() == CX10_PID;
            if (isCx10) cx10 = true;
            sb.append("\n[").append(String.format(Locale.US, "%04x:%04x",
                    d.getVendorId(), d.getProductId())).append("] ")
              .append(isCx10 ? "<== CX10 眼鏡" : "").append('\n');
            sb.append("  name=").append(d.getDeviceName())
              .append(" class=").append(hex2(d.getDeviceClass()))
              .append('/').append(hex2(d.getDeviceSubclass()))
              .append('/').append(hex2(d.getDeviceProtocol()))
              .append(" configs=").append(d.getConfigurationCount())
              .append(" interfaces=").append(d.getInterfaceCount()).append('\n');
            sb.append("  manufacturer=").append(d.getManufacturerName())
              .append(" product=").append(d.getProductName()).append('\n');
            for (int i = 0; i < d.getInterfaceCount(); i++) {
                UsbInterface itf = d.getInterface(i);
                int cls = itf.getInterfaceClass();
                int sub = itf.getInterfaceSubclass();
                if (isCx10 && cls == UsbConstants.USB_CLASS_COMM && sub == 0x0d) ncmControl = true;
                if (isCx10 && cls == UsbConstants.USB_CLASS_CDC_DATA) cdcData = true;
                sb.append("  if").append(itf.getId())
                  .append(" alt=").append(itf.getAlternateSetting())
                  .append(' ').append(hex2(cls)).append('/').append(hex2(sub))
                  .append('/').append(hex2(itf.getInterfaceProtocol()))
                  .append(' ').append(className(cls, sub))
                  .append(" endpoints=").append(itf.getEndpointCount()).append('\n');
                for (int e = 0; e < itf.getEndpointCount(); e++) {
                    UsbEndpoint ep = itf.getEndpoint(e);
                    sb.append("    ep ").append(hex2(ep.getAddress()))
                      .append(ep.getDirection() == UsbConstants.USB_DIR_IN ? " IN " : " OUT")
                      .append(" type=").append(ep.getType())
                      .append(" maxPacket=").append(ep.getMaxPacketSize())
                      .append('\n');
                }
            }
        }
        if (devices.isEmpty()) {
            sb.append("（沒有任何 USB 裝置。眼鏡開機、USB-C 資料線直連後看這裡有沒有出現 1d6b:0104）\n");
        }

        // Kernel network interfaces: usbX means the driver bound but
        // Android's EthernetTracker ignores it; ethX is what it tracks.
        boolean usbNet = false, ethNet = false, gogglesIp = false;
        sb.append("\n網路介面:\n");
        try {
            List<NetworkInterface> ifaces =
                    Collections.list(NetworkInterface.getNetworkInterfaces());
            for (NetworkInterface ni : ifaces) {
                String name = ni.getName();
                if (name.startsWith("usb")) usbNet = true;
                if (name.startsWith("eth")) ethNet = true;
                sb.append("  ").append(name)
                  .append(ni.isUp() ? " up" : " down");
                for (InetAddress a : Collections.list(ni.getInetAddresses())) {
                    String host = a.getHostAddress();
                    if (host != null && host.contains(".")) {
                        sb.append(' ').append(host);
                        if (host.startsWith("192.168.3.")) gogglesIp = true;
                    }
                }
                sb.append('\n');
            }
        } catch (Exception e) {
            sb.append("  讀取失敗: ").append(e).append('\n');
        }

        sb.append("\n系統乙太網路 transport:\n");
        boolean ethTransport = false;
        try {
            ConnectivityManager cm =
                    (ConnectivityManager) getSystemService(CONNECTIVITY_SERVICE);
            if (cm != null) {
                for (Network n : cm.getAllNetworks()) {
                    NetworkCapabilities caps = cm.getNetworkCapabilities(n);
                    if (caps != null && caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET)) {
                        ethTransport = true;
                        LinkProperties lp = cm.getLinkProperties(n);
                        sb.append("  ").append(lp == null ? "?" : lp.getInterfaceName());
                        if (lp != null) {
                            for (android.net.LinkAddress la : lp.getLinkAddresses()) {
                                InetAddress a = la.getAddress();
                                if (a != null && a.getHostAddress() != null
                                        && a.getHostAddress().contains(".")) {
                                    sb.append(' ').append(a.getHostAddress());
                                    if (a.getHostAddress().startsWith("192.168.3.")) gogglesIp = true;
                                }
                            }
                        }
                        sb.append('\n');
                    }
                }
            }
        } catch (Exception e) {
            sb.append("  讀取失敗: ").append(e).append('\n');
        }
        if (!ethTransport) sb.append("  無\n");

        String code = DiagVerdict.classify(hostFeature, !devices.isEmpty(), cx10,
                ncmControl, cdcData, usbNet, ethNet, gogglesIp);
        sb.append("\n判讀: ").append(code).append('\n');
        sb.append(DiagVerdict.describe(code)).append('\n');

        if (!events.isEmpty()) {
            sb.append("\n插拔事件:\n");
            for (String ev : events) sb.append("  ").append(ev).append('\n');
        }

        lastReport = sb.toString();
        reportView.setText(lastReport);
    }
}
