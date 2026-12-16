package com.cx10.usbdiag;

/** Pure classification logic, host-testable. No Android imports. */
public final class DiagVerdict {
    private DiagVerdict() {}

    public static String classify(boolean usbHostFeature, boolean anyDevice,
            boolean cx10Found, boolean ncmControl, boolean cdcData,
            boolean usbNetIface, boolean ethNetIface, boolean gogglesSubnetIp) {
        if (!usbHostFeature) return "NO_USB_HOST_FEATURE";
        if (!anyDevice) return "NO_DEVICE_ENUMERATED";
        if (!cx10Found) return "DEVICE_BUT_NOT_CX10";
        if (gogglesSubnetIp && ethNetIface) return "ENUM_OK_ETHERNET_IP_OK";
        if (usbNetIface && !ethNetIface) return "ENUM_OK_USB_IFACE_IGNORED";
        if (ethNetIface && !gogglesSubnetIp) return "ENUM_OK_ETH_IFACE_NO_GOGGLES_IP";
        if (ncmControl && cdcData) return "ENUM_OK_NCM_NO_NET_IFACE";
        return "ENUM_OK_INTERFACES_UNEXPECTED";
    }

    public static String describe(String code) {
        switch (code) {
            case "NO_USB_HOST_FEATURE":
                return "此裝置未宣告 USB host 功能，先換 host 角色/線材再測";
            case "NO_DEVICE_ENUMERATED":
                return "完全沒枚舉到 USB 裝置：先查線材是否資料線、眼鏡是否開機、Pad 是否 host 角色，換 ECM/RNDIS 也救不了枚舉層";
            case "DEVICE_BUT_NOT_CX10":
                return "有枚舉到裝置但不是眼鏡 1d6b:0104，看下方 VID:PID 是什麼";
            case "ENUM_OK_ETHERNET_IP_OK":
                return "枚舉正常且已有乙太網路與 192.168.3.x IP，可直接開直播 app";
            case "ENUM_OK_USB_IFACE_IGNORED":
                return "枚舉正常、kernel 有建 usbX 網路介面，但系統沒接管（EthernetTracker 只認 ethX），符合 cdc_ncm 命名假說；下一步 ECM kernel 或 app 自己講 NCM";
            case "ENUM_OK_ETH_IFACE_NO_GOGGLES_IP":
                return "枚舉正常且有 ethX 介面，但沒有 192.168.3.x IP：查 DHCP/眼鏡 USB 直播與網路服務";
            case "ENUM_OK_NCM_NO_NET_IFACE":
                return "枚舉正常、NCM 介面都在，但 kernel 沒建任何 usb/eth 網路介面：Pad 可能缺 cdc_ncm host 驅動或驅動未綁定；下一步 ECM kernel 或 app 自己講 NCM";
            default:
                return "枚舉到眼鏡但介面組合不如預期（應有 NCM 控制+CDC Data），把完整報告傳回";
        }
    }
}
