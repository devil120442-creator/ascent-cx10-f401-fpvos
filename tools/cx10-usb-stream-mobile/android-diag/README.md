# CX10 USB enumeration diagnostic (Android)

Read-only diagnostic APK for the Xiaomi Pad 5 case (goggles on r81,
still no Ethernet). It lists what `UsbManager` enumerates (VID:PID,
interfaces, endpoints), the kernel network interfaces (`usbX` vs
`ethX`), any Ethernet transport / `192.168.3.x` address, and prints a
verdict code. It never requests USB permission, never claims an
interface, and never transfers data.

Build (JDK 17 + Android SDK 34, no Gradle):

```sh
./build-apk.sh cx10-usb-diag-android.apk
```

Use: install on the Pad 5, power the goggles, connect with a USB-C
data cable, open "CX10 USB 診斷", then tap 複製報告 and paste the
report back. Verdicts:

- `NO_DEVICE_ENUMERATED` — nothing enumerated; cable/host-role/power
  first, ECM/RNDIS cannot fix the enumeration layer.
- `ENUM_OK_NCM_NO_NET_IFACE` — goggles + NCM interfaces enumerated but
  the kernel created no usb/eth interface (missing/unbound cdc_ncm).
- `ENUM_OK_USB_IFACE_IGNORED` — kernel made `usbX`, Android's
  EthernetTracker ignores it (the cdc_ncm naming hypothesis).
- `ENUM_OK_ETH_IFACE_NO_GOGGLES_IP` — `ethX` exists, DHCP/IP problem.
- `ENUM_OK_ETHERNET_IP_OK` — Ethernet + `192.168.3.x` ready; use the
  stream app.
