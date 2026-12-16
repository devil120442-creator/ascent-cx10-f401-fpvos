# Pad 5 r81 仍不認乙太網路：RNDIS／ECM 還有解嗎（2026-12-16）

## 結論

有解，但不是改設定就能好。r81 已實機刷入仍無乙太網路，
原因也找到了：**r81 的 MAC 改法對 Pad 5 這代 kernel 原理上無效**。
剩下兩條路：眼鏡 kernel 加 ECM（或 RNDIS）gadget function，
或 Android app 改走 USB host API 自己講 NCM 繞過系統乙太網路。

## 原因（r81 為什麼沒用）

- Android `EthernetTracker` 只追蹤命名 `ethX` 的介面，
  `config_ethernet_iface_regex` 預設 `eth\d`；`usbX` 被忽略、
  不跑 DHCP，設定與 app 都看不到乙太網路。
- usbnet 命名邏輯：驅動有 `FLAG_ETHER | FLAG_POINTTOPOINT` 時，
  host MAC 非 locally-administered 才命名 `ethX`，否則 `usbX`。
  ECM（cdc_ether）與 RNDIS（rndis_host）自古如此，
  所以 r81 清 MAC bit 對這兩者有效。
- 但 **cdc_ncm 的 `FLAG_ETHER` 是 2021-06 才加的**
  （commit c1a3d406，kernel 5.14 世代）。Pad 5 是
  4.14 世代 kernel（HyperOS），其 cdc_ncm 只有
  `FLAG_POINTTOPOINT`，NCM 介面**永遠命名 usbX，與 MAC 無關**。
  r81 單一變數實驗已排除 MAC 假說，這是預期結果、不是刷錯。
- 尚未證明 Pad 5 有成功枚舉眼鏡（USB 角色／線材／複合描述），
  也未證明其 kernel 有 cdc_ncm host 驅動；但即使兩者都成立，
  usbX 命名仍會被 EthernetTracker 忽略，所以先修命名路徑。

## 眼鏡端現況（實證）

- lou kernel（r81 .fwu 內 kernel.img，LZ4 解壓後抽 IKCFG）：
  `CONFIG_USB_CONFIGFS_NCM=y`、`ACM=y`、`F_FS=y`，
  **`ECM`／`RNDIS`／`EEM` 皆未啟用**。rootfs 也無 usb_f_*.ko。
  所以只改 S40ar9311-usb 腳本加 ecm/rndis function 會直接失敗，
  必須重編 kernel。
- 原廠 stock gadget 是 RNDIS+serial，但那是原廠 4.9 kernel，
  與 lou-base 的 6.18 kernel 無關，不能沿用。
- 重編 kernel 的風險：lou-base 用 lou 的 kernel binary，
  自編 kernel 歷史上有顯示色偏（garble）未解，kernel/rootfs
  二分未定論。用 lou IKCFG 原 config 只加 ECM/RNDIS 重編，
  是單一變數候選；若色偏但 USB 網路正常，仍可 SSH 刷回 r81，
  不至於變磚，但要先確認 ACM/NCM 救援路徑在。

## 方案比較

### A. Kernel 加 ECM，雙 function NCM+ECM+ACM（推薦先試）

- Android：cdc_ether 是 Kconfig `default y`（有 USBNET 就有），
  Pad 5 有驅動的機率最高；ECM + r81 的全域 host MAC
  -> 命名 ethX -> EthernetTracker 接管、DHCP .200-.209。
- iOS：原生支援 ECM 與 NCM，任一可通（未實機）。
- Windows：ECM 無內建驅動，會多一個未知裝置，但 NCM 照常
  工作，PC 串流/SSH/刷機不受影響。不可做 ECM-only，
  否則 Windows 失去 USB 網路救援路徑。
- 眼鏡端：S40 加 ecm.usb1 function，usb0/usb1 橋接或同 IP
  雙 DHCP；host 同時綁兩個介面時路由需實測。
- 成功率主觀估：kernel 重編後顯示正常約五成（garble 風險），
  顯示正常前提下 Pad 5 認 ECM 約 70-85%。

### B. Kernel 加 RNDIS，雙 function NCM+RNDIS+ACM

- Android：rndis_host 有 FLAG_ETHER，命名 ethX 同理；
  但 `USB_NET_RNDIS_HOST` 無 default y，Pad 5 kernel
  有沒有此驅動未證實，機率低於 ECM。
- Windows：RNDIS 原生支援（需 os_desc compatible_id），
  與 NCM 雙 NIC 同網段可能路由混淆。
- iOS：不支援 RNDIS，靠 NCM。
- 可與 A 一起開（ECM+RNDIS+NCM 三 function），
  kernel 只重編一次，覆蓋面最大；描述符複雜度與
  Windows/Android/iOS 三邊回歸成本也最高。

### C. Android app 走 USB host API 自己講 NCM（不改韌體）

- UsbManager 取得權限後 claim NCM 介面、bulk endpoint
  收發 NTB16 framing，app 內自做 DHCP 或直接用靜態
  192.168.3.200 對 192.168.3.1 開 socket。
  完全繞過 EthernetTracker 與 kernel 驅動，不需 root。
- 代價：NCM framing/重組、權限對話框、MIUI USB host
  權限行為都要實作與實測；成功率主觀約 60-70%，
  但不碰眼鏡韌體、無 garble/救援風險。
- 順帶可加 USB 枚舉診斷（VID:PID/介面清單顯示在狀態列），
  先分清 Pad 5 到底有沒有枚舉到眼鏡。

### D. adb overlay 改 config_ethernet_iface_regex（便宜但多半無效）

- 理論上把 regex 改 `eth\d|usb\d` 即可讓系統接管 usb0，
  但需 root 或 overlay fabricate，MIUI 上成功案例未見；
  可花十分鐘試，不值得當主線。

## 建議順序

1. 先做 C 的枚舉診斷版 APK：插上 Pad 5 看 app 是否列出
   1d6b:0104 與介面，確認枚舉層沒問題（同時是 C 的第一步）。
2. 枚舉正常 -> 二選一：想最快看到 Pad 5 畫面走 C 全實作；
   想一次修好所有 Android 走 A（ECM+NCM，kernel 重編候選，
   bench 桌測、保留 SSH 救援、色偏即退 r81）。
3. iPhone 路徑不受影響，IPA 已建置，照常側載實測 NCM。

## 未驗證

- Pad 5 枚舉、cdc_ether/rndis_host 驅動存在、MIUI
  EthernetTracker regex 實際值。
- 自編 kernel（lou config + ECM/RNDIS）顯示是否色偏。
- 雙 function 橋接/DHCP/路由在三邊 host 的行為。

來源：kernel commit c1a3d406（cdc_ncm FLAG_ETHER，2021-06）、
jordemort.dev「Why Android can't use CDC Ethernet」、
lou kernel IKCFG 實抽（r81 .fwu）、S40ar9311-usb 原始碼。

---

# Pad 5 still sees no Ethernet on r81: RNDIS/ECM options (2026-12-16)

r81 was flashed and the Pad 5 still shows no Ethernet. Root cause
found: the MAC change cannot work on this kernel generation.
Android's EthernetTracker only tracks `ethX` interfaces; usbnet
names a link `ethX` only for drivers with FLAG_ETHER when the host
MAC is globally administered. ECM (cdc_ether) and RNDIS
(rndis_host) have had FLAG_ETHER forever, but cdc_ncm only gained
it in 2021-06 (commit c1a3d406, kernel 5.14 era). The Pad 5 runs a
4.14-generation kernel, so its NCM interface is always `usbX`
regardless of MAC, and is ignored. r81 excluded the MAC hypothesis.

The lou kernel in r81 (IKCFG extracted from the .fwu) has
CONFIG_USB_CONFIGFS_NCM/ACM/F_FS only; ECM/RNDIS/EEM are not
enabled, so switching gadget function requires a kernel rebuild
(with the known own-build colour-garble risk; keep the NCM/ACM
SSH rescue path and fall back to r81). Stock RNDIS was the stock
4.9 kernel and does not carry over.

Options: (A) kernel + ECM as dual NCM+ECM+ACM — cdc_ether is
Kconfig default-y so the Pad 5 most likely has it, ECM plus the
r81 global host MAC yields ethX; Windows keeps using NCM (never
ECM-only, that would kill the Windows USB rescue path).
(B) kernel + RNDIS dual with NCM — ethX likewise, but
USB_NET_RNDIS_HOST has no default and may be absent on the Pad 5;
iOS has no RNDIS. (C) Android app via USB host API speaking NCM
itself (UsbManager, NTB16 framing, static IP), bypassing
EthernetTracker and kernel drivers entirely, no firmware change;
also the right place for a USB enumeration diagnostic.
(D) adb overlay of config_ethernet_iface_regex — cheap, likely
blocked on MIUI without root. Suggested order: enumeration
diagnostic APK first, then C for fastest Pad 5 picture or A to
fix Android generally. Unverified: Pad 5 enumeration and host
drivers, rebuilt-kernel display, dual-function bridging on all
three host OSes.
