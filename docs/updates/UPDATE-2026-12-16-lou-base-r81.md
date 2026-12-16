# lou-base r81 候選：Android USB 乙太網路 MAC 修正（未實機）

## 症狀與原因
- Xiaomi Pad 5 接 r80 眼鏡，app 顯示未偵測到乙太網路。
- Linux usbnet 以 host MAC 的 locally-administered bit 決定介面名：
  `02:...`（bit=1）命名 `usbX`，bit=0 命名 `ethX`。
  舊 Android EthernetTracker 只追蹤 `ethX`，所以介面即使存在
  也被系統忽略、拿不到 DHCP。CX10 的
  `USB_HOST_MAC=02:93:11:00:00:02` 正是 `02:` 開頭。
- 這與 Pixel 上觀察到的現象同機制，但 Pad 5 本身尚未證明
  kernel 有 CDC-NCM host 驅動；r81 是單一變數驗證。

## 解法（r81，r80 只改一 byte）
- `etc/default/ar9311-usb`：`USB_HOST_MAC` 由
  `02:93:11:00:00:02` 改 `00:93:11:00:00:02`
  （只清 locally-administered bit）。
- device MAC、gadget 功能（NCM+ACM）、VID:PID、runtime、
  kernel、DTB 全不變；USB 直播功能不變。
- 注意：PC 端會看到新的 host MAC，Windows 可能新增一個
  網路介面設定檔，屬正常；IP 仍 192.168.3.1、DHCP .200-.209。

## 驗證（host）
- 打包腳本斷言：r80 基底 SHA 相符、設定檔只差一 byte、
  整包 CRC/分區上限通過。
- go vet/test 中英 PASS（安裝器建置內）。

## 檔案
- cx10-install-lou-base-r81.exe SHA-256 de5471edfa8b59e4fbeacb2916153a2b6a782db10c5c9cc39a7d2e1f6524ecbf
- cx10-install-lou-base-r81-en.exe SHA-256 0fef73b52e16f7516d96c353ebb76bba1a3ce6aa4b57c5c3845329da75d02fbb
- fpvos-cx10-lou-base-r81.fwu 21,230,709 bytes SHA-256 fabd262a3c15be800346f049807d96283575227bee0c7da58708469f397ec84c（餘裕 527,243）
- 打包 analysis/lou-base/make-lou-base-r81.py

## 測試步驟
1. 刷 r81，先接 PC 確認 USB 網路/串流仍正常（回歸）。
2. 眼鏡天空端連線有畫面、SYSTEM > USB 直播 ON，
   關 PC 播放器（單一 viewer）。
3. USB-C 資料線直連 Pad 5，開 app 看狀態列；
   若仍未偵測，關 Wi-Fi 再插一次，並回報狀態文字。
4. 若乙太網路出現但無畫面，回報 app 狀態（503/等 keyframe/IP）。
5. 異常退 r80/r67。

## 未驗證
- Pad 5 kernel CDC-NCM host 驅動、DHCP、實機延遲。
- Windows/macOS/Linux 對新 host MAC 的回歸（預期無影響）。

---

# lou-base r81 candidate: Android USB Ethernet MAC fix (untested)

Pad 5 did not detect Ethernet from r80. Linux usbnet names a CDC link
`usbX` when the host MAC is locally administered (`02:...`) and `ethX`
otherwise; older Android EthernetTracker only tracks `ethX`, so the
interface is ignored and never gets DHCP. r81 changes exactly one byte
of r80: `USB_HOST_MAC=02:93:11:00:00:02` -> `00:93:11:00:00:02`.
Device MAC, gadget functions, runtime, kernel and DTB are unchanged.
PCs will see a new host MAC (Windows may create a new network profile);
the address stays 192.168.3.1 with DHCP .200-.209. Candidate, not
hardware-confirmed; fall back to r80/r67. Test: flash r81, verify PC
USB stream still works, then connect the Pad 5 with USB stream ON and
report the app status line (retry with Wi-Fi off if still undetected).
