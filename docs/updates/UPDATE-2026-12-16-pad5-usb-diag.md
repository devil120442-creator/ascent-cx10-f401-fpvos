# Pad 5 USB 枚舉診斷 APK（2026-12-16）

## 為什麼先做這個

r81 已刷入、Pad 5 仍無乙太網路。Dot 交接提醒：cdc_ncm 命名
假說不能鎖定根因，也不能排除 USB 連線角色或枚舉本身沒過。
在決定 kernel 加 ECM 或 app 自己講 NCM 之前，先用唯讀診斷分清
三層：Pad 有沒有枚舉到眼鏡、kernel 有沒有建網路介面
（usbX/ethX）、系統有沒有給 192.168.3.x IP。

## 工具

- `cx10-usb-diag-android.apk`（16,811 bytes，SHA-256
  `33d326d7c719e0a6151dd4096a4eb6b860da79f688f0d754c46c7f8054f15e02`，
  debug 簽名，package `com.cx10.usbdiag`，minSdk 26）
- 原始碼 `tools/cx10-usb-stream-mobile/android-diag/`
  （純 Java、無 Gradle，`build-apk.sh` 建置）
- 唯讀：只列 UsbManager 枚舉（VID:PID、介面 class/subclass、
  endpoints）、kernel 網路介面、乙太網路 transport 與 IP，
  自動判讀並可一鍵複製報告。不請求 USB 權限、不 claim 介面、
  不傳資料，不會干擾眼鏡或單一 viewer。

## 使用步驟

1. APK 傳到 Pad 5 安裝，開「CX10 USB 診斷」。
2. 眼鏡開機（r81 即可，不需天空端連線、不需開 USB 直播），
   USB-C 資料線直連 Pad 5。
3. 看判讀行；點「複製報告」把完整報告貼回。
4. 若顯示沒枚舉：換資料線/翻轉 USB-C 再插一次，看插拔事件
   有沒有出現。

## 判讀分支

- `NO_DEVICE_ENUMERATED`：枚舉層沒過，先查線材/host 角色/供電，
  ECM/RNDIS 救不了。
- `DEVICE_BUT_NOT_CX10`：有裝置但不是 1d6b:0104，看 VID:PID。
- `ENUM_OK_NCM_NO_NET_IFACE`：枚舉與 NCM 介面正常，kernel 沒建
  usb/eth 介面（缺或未綁 cdc_ncm）→ ECM kernel 或 app 講 NCM。
- `ENUM_OK_USB_IFACE_IGNORED`：kernel 建了 usbX、系統不接管，
  符合 EthernetTracker 只認 ethX 的命名假說 → 同上二選一。
- `ENUM_OK_ETH_IFACE_NO_GOGGLES_IP`：ethX 在、缺 192.168.3.x，
  查 DHCP。
- `ENUM_OK_ETHERNET_IP_OK`：乙太網路就緒，直接開直播 app。

## 驗證

host 判讀邏輯測試 PASS（8 分支）；APK apksigner verify 與
aapt2 badging 通過。未實機確認，Pad 5 報告才是判準。

---

# Pad 5 USB enumeration diagnostic APK (2026-12-16)

r81 is flashed and the Pad 5 still shows no Ethernet. Before choosing
between an ECM kernel rebuild and an app speaking NCM itself, this
read-only diagnostic separates the layers: does the Pad enumerate the
goggles at all, did the kernel create a network interface (usbX/ethX),
and did the system assign a 192.168.3.x address.

`cx10-usb-diag-android.apk` (16,811 bytes, SHA-256
`33d326d7c719e0a6151dd4096a4eb6b860da79f688f0d754c46c7f8054f15e02`,
debug-signed, `com.cx10.usbdiag`, minSdk 26); source in
`tools/cx10-usb-stream-mobile/android-diag/`. It lists UsbManager
enumeration, kernel network interfaces, and Ethernet transport/IP,
prints a verdict, and can copy the full report. It never requests USB
permission, claims an interface, or transfers data.

Use: install on the Pad 5, power the goggles (r81 is fine; no air-unit
link or USB-stream toggle needed), connect a USB-C data cable, open
the app, copy the report back. Verdicts: `NO_DEVICE_ENUMERATED`
(cable/host-role/power first), `ENUM_OK_NCM_NO_NET_IFACE` (missing or
unbound cdc_ncm), `ENUM_OK_USB_IFACE_IGNORED` (usbX created but
EthernetTracker ignores it), `ENUM_OK_ETH_IFACE_NO_GOGGLES_IP` (DHCP),
`ENUM_OK_ETHERNET_IP_OK` (ready for the stream app).

Host verdict tests pass (8 branches); apksigner verify and aapt2
badging pass. Not yet hardware-confirmed; the Pad 5 report decides.
