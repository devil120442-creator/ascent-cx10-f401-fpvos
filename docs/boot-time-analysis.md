# CX10 lou-base 開機流程加速分析（2026-12-14，只分析未改版）

## 資料來源與限制

- r42 `.fwu` rootfs 實際 init.d 全表（抽 cpio 查證）。
- install log UART boot log（r16b）：**無時間戳**（kernel printk 時間未開、UART 無 host timestamp），
  所以各段秒數是依 script 固定等待 + 輪詢量化推估，非實測。精確量化需一版加
  `date +%s.%N` 戳記的診斷或 UART host timestamp 重錄。
- 使用者體感：r40 約 20 秒出畫面（含連線 handshake，非純開機）。

## 目前流程（rcS 循序執行，BusyBox init）

S01 seedrng/syslogd → S02 klogd/sysctl → S11 modules → S40 USB gadget + network
→ **S43 radio-fw（內部先跑 S45 SD + S46 state）** → S44 radio 載入
→ S45 SD（重跑，已 mount 快速返回）→ S45 panel → S46 state（重跑）
→ S47 sd-update 檢查 → S50 crond/dropbear → S55 media → S59 settings migrate
→ **S60 kestrel** → S61 usb → S62 panel-fix（背景）→ S63/64 watcher（背景）→ S65

畫面可用點 = S45 panel 背光 + S60 kestrel 起來；連上天空端還要加 handshake（r41 已處理重送節奏）。

## 量化（推估）

| 段 | 耗時來源 | 推估 |
|---|---|---|
| SPL+U-Boot | DDR training、SPINAND 讀 kernel 6MB+dtb、lz4 解壓、gmac phy init fail（可能 timeout） | 2–4s，autoboot=0 已最快 |
| kernel+initramfs | gzip rootfs 15.9MB 解壓（cpio 23.8MB）+ driver probe（i2c deferred） | 2–4s |
| S01–S11 | syslog/klog sleep 0.1×2、modules | <0.5s |
| S40 USB+network | 4 個 modprobe、configfs、udhcpd、ifup | 0.5–1.5s，**在 panel/kestrel 之前** |
| S43（含 S45+S46） | SD 等卡輪詢 0.2s、blkid、exfat mount | 有卡 1–2s；**無卡固定等 4s**（20×0.2） |
| S44 radio | 4 modprobe + arlink 載 firmware + wait_ready **sleep 1 輪詢** | 1–3s，量化誤差平均 +0.5s |
| S45 panel | 固定 sleep 0.1+0.1+0.1+0.3 | 0.6s（硬體時序，不可刪） |
| S50 crond/dropbear | dropbear -R 產 host key（SD 有存則快） | 0.2–1s，**在 kestrel 之前** |
| S55 media | wave5/ge2d/temp modprobe | 0.3–1s |
| S59+S60 | migrate grep/sed、squashfs mount、supervisor | 0.5–1.5s |
| S62 panel-fix | 背景，不擋開機；bias 補寫等 i2c node | 0（背景） |

總估計：上電到 kestrel 畫面約 **9–15 秒**（有 SD 卡）；無卡 +4 秒。
20 秒體感 = 開機 ~12s + 連線 handshake/掃描 ~5–8s。

## 可縮短項（依效益/風險）

1. **S44 wait_ready 輪詢 1s → 0.1s**：平均省 ~0.45s，零風險。單變數首選。
2. **S40 USB/network、S50 crond/dropbear 移到 S60 之後或背景**：畫面不依賴 USB/SSH，
   省 0.7–2.5s。風險：刷機/SSH 可用時間延後（仍在開機後數秒內）；S61 bridge 模式依賴順序需保留相對位置。
3. **無卡 SD 等待 4s → 2s**：只影響無卡開機；有卡不受影響。風險：慢卡被判無卡 → 設定不保存/不能錄影，
   kestrel-gnd-run 已有重跑 S45 的補救（r29）。
4. **S43 重跑 S45/S46 的第二次執行**：已 mount 快速返回，僅 ~0.1s，不值得動。
5. **rootfs gzip → lz4/zstd 或減小**：解壓省 0.5–1.5s，但 lou kernel 支援格式未驗證，
   且動 rootfs 打包格式風險高，排最後。
6. **U-Boot gmac phy fail**：若 phy init 有 timeout，env 關 net 可省；但動 U-Boot env 風險高
   （無合法 shell 驗證路徑），不建議。
7. panel 0.6s 固定時序、S62 背景等待：**不要動**（bias/keys 已驗證路徑）。

## 建議單變數順序

- 第一版：只改 S44 輪詢 0.1s（省 ~0.5s，零風險）＋ init 各段加時間戳 log，
  先拿到實測分段，再決定是否動 S40/S50 順序。
- 第二版（有實測後）：S40/S50 後移，預估再省 1–2.5s。
- 合計可省約 **1.5–3 秒**（開機段）；連線段已由 r40/r41 處理，兩者分開判讀。
