# CX10 顯示黑畫面判讀框架（display bring-up）

狀態：2026-12-12，r13 已成功安裝並開機進完整 fpvOS（Kestrel、
decoder、SSH 正常），**螢幕黑畫面**。本文是 `cx10-display-diag.exe`
log 的判讀框架：候選原因排序、每項在 log 裡看什麼、確認後怎麼修、
以及需使用者確認才可做的手動實驗清單。

顯示鏈（已驗證部分見 `../board-401/display.md`）：
BT.1120 16-bit 平行 VO（1280×720 內容、1920×1080 raster
2200×1125@148.5 MHz）→ GM8827C TTL→LVDS → 4.5" LCD。
LCD GPIO：19 VCC_EN、17 VS_EN、109 RST、107 STBYB、
105 UPDN=0、106 SHLR=0、108 ROM=1；序列
bias(i2c4 0x3e ±6 V)→VCC→VS→RST→STBYB→背光 pwmchip0 ch5
→PDWN 釋放（GPIO20 主、GPIO68 衝突候選）。
GM8827C I2C 候選 i2c4/0x39、ID 0x4401 才送 15 筆表（D1 未證實）。

## 已有證據（診斷前）

- Recovery diag dmesg：`gm8827c 2-0039: candidate 0x39 ID 0x0000
  != 0x4401; no init table sent`。注意 bus 編號是 2：fpvOS kernel
  只註冊 i2c0/i2c1/i2c4 三個 adapter，0x1208000（原廠 i2c4）
  在 Linux 裡編號為 i2c-2，S45 腳本以位址搜尋 bus 是對的。
  ID 回 0x0000 表示 0x39 有裝置應答但 detect 讀法/時機/身分
  有一項不對，15 筆表**從未送出**。
- 同 log：`[drm] Initialized artosyn-vo`，VO driver 有起來；
  `/soc/display@8810000` 與 `/panel` dependency cycle 被 kernel
  自動解開（fixed），panel probe 順序可能受影響。
- Boot log（完整 fpvOS）：Kestrel 啟動、decoder ready、SSH 上線；
  loglevel quiet，S45 輸出看不到。Radio SDIO 失敗與顯示無直接
  關係（除非 Kestrel 因無圖傳不畫 UI，見原因 8）。

## 候選原因排序

### 1. S45 電源序列根本沒執行（gpio-hog 擋 sysfs export）— 首要嫌疑

DTS 把 17/19/105/106/107/108/109/20 全部 gpio-hog（初值 0、
ROM=1、PDWN=1）。被 hog 的 GPIO 已被 kernel claim，userspace
寫 `/sys/class/gpio/export` 會 EBUSY；S45 的 `gpio_set` 對
109/107/17/19/20 逐一 export，預期全部失敗印
`WARN cannot export GPIOx (hogged?)`，結果 VCC/VS/RST/STBYB
**永遠停在 0**，面板完全沒電——與「系統全活、螢幕全黑」吻合。
S45 註解寫「hogs already set these; harmless if hogged」是錯的：
hog 只設初值 0，序列的拉高動作被擋掉。

- log 判讀：`GPIO 狀態` 段 debugfs gpio dump 看
  gpio-17/19/107/109 是否 `out lo` 且 consumer 是 hog；
  已匯出 sysfs 清單裡沒有這些腳位；dmesg/主控台有無
  `ascent-f401-panel: WARN cannot export`。
- 修正（擇一，建議 a）：
  a. DTS 移除 17/19/107/109（及 PDWN 20）的 hog，只留
     UPDN/SHLR/ROM 固定 strap hog；S45 照原廠序列驅動。
     缺點：S45 執行前腳位浮接（原廠也是 userspace 驅動，可接受）。
  b. 把序列搬進 kernel panel driver（`panel-simple` +
     regulator/GPIO 描述或自寫 panel driver），S45 只做 bias。
     較正確但工較大，且 bias IC 仍需 userspace 或 driver。
  c. hog 直接設最終值（17/19/107/109=1）：無時序保證，
     原廠有 0.1/0.1/0.1/0.3 s 間隔，冷啟動可能不穩；
     僅作快速驗證用，不作最終版。
- 快速驗證（需確認，見實驗 E1）：SSH 手動 unexport 不行
  （hog 不能從 userspace 解除），所以此項**無法**靠手動拉
  GPIO 驗證，必須改 DTS 重刷 DTB。反過來說：若 log 證實
  腳位停在 lo，修 DTS 是唯一路徑，不要浪費時間試其他項。

### 2. PDWN 錯腳（GPIO68 才是真 PDWN，橋接器被 power-down）

run.sh 用 GPIO20、clean 腳本用 GPIO68（D2 未決）。若真 PDWN
是 68 且預設狀態為低，GM8827C 整顆關閉：LVDS 無輸出、
I2C detect 讀回 0x0000 也可由此解釋（晶片未醒）。

- log 判讀：debugfs gpio 看 gpio-20（hog，out hi）與
  gpio-68 的方向/電位/consumer；68 若 `in` 或 `out lo`
  且無 consumer，嫌疑上升。i2cdetect 在 i2c-2 是否有 0x39。
- 修正：量測（D2 計畫）或實驗 E2 手動拉高 GPIO68 觀察；
  確認後 DTS hog + S45 `PDWN_GPIO` 一起換 68。
- 注意：原因 1 未排除前，拉 68 也看不到畫面（面板沒電），
  實驗順序先 1 後 2；但 68 拉高後若 0x39 ID 變 0x4401，
  單獨即可證實 PDWN=68。

### 3. GM8827C 未 init（15 筆表從未送出）或 TTL 模式不需要 init

ID 0x0000 ≠ 0x4401，driver 跳過整表。若橋接器 strap 預設
不足以把 BT.1120 轉 LVDS（輸入格式/時脈/LVDS 映射需暫存器
設定），即使面板有電、背光亮，也只會黑或花屏。反之原廠
TTL 路徑可能根本不送表（init 程式碼在 libmpp 無直接 caller，
fork 也沒送表且作者回報可用），則此項無關。

- log 判讀：dmesg gm8827c 行（ID 值）、i2cdetect 0x39 是否
  應答、0x39 byte/word 讀值（參考）、其他 bus 有無未知位址
  （真橋接器可能在別條 bus/位址）。
- 分辨：原因 1/2 修好後仍黑且背光亮 → 此項嫌疑上升；
  邏輯分析儀抓原廠開機 i2c4（D1 計畫）是決定性證據。
- 修正方向：確認 bus/位址/PDWN 時機後讓 driver 在 PDWN
  釋放後再 probe（目前 probe 在開機早期、S45 之前，
  若 PDWN 靠 S45 拉高，probe 時晶片還睡著——hog 高電位
  本應避開此問題，但若 PDWN=68 則 probe 必失敗）；
  或 S45 在序列尾端用 i2c-tools 送表（需先證實位址）。

### 4. LCD bias 未設定（0x3e regs 不是 0x14）

S45 `configure_bias` 依賴 i2c-tools（i2cget/i2cset）存在；
rootfs 若沒包 i2c-tools，bias 被跳過，VPOS/VNEG ±6 V 不建立，
面板不顯示（背光可能亮、近看無影像）。

- log 判讀：`GM8827C 候選與 bias` 段 0x3e reg 0x00/0x01
  是否 0x14；`NO_I2CGET` 表示工具缺失；
  `S45 status` 段輸出；i2cdetect i2c-2 有無 0x3e。
- 修正：rootfs 加入 i2c-tools，或 bias 改由 kernel driver
  （regulator）設定；S45 失敗應 log 到可見處。

### 5. 背光未開

DTS pwm-backlight 預設 brightness 0，靠 S45 寫 10（max）；
若 backlight sysfs 名稱不同、pwm 未匯出、或 Kestrel 之後
把亮度寫回 0，螢幕全黑但面板可能已有影像（暗處斜看或
手電筒照可見 faint image）。

- log 判讀：backlight 段 brightness/actual_brightness/
  bl_power（應 10/10/0）；PWM 段 pwm5 period/duty/enable
  （應 20000/19000/1）；使用者肉眼：暗處有無背光輝光。
- 修正：S45 路徑/名稱對齊實際 sysfs；或 DTS 預設亮度
  非 0；確認 Kestrel 亮度設定不覆寫。

### 6. BT.1120 VO 未輸出或時序錯

VO driver 已 init，但 Kestrel 是否成功 modeset、connector
是否 connected、plane 是否綁定，未知。raster 2200×1125
（Hpw280/Vpw45）與 panel 宣告的 CEA-16 nominal mode
（porches 88/44/148、4/5/36，total 2200×1125 相同但
sync 位置不同）若 driver 用 panel mode 而非原廠 raster，
橋接器可能鎖不住。VO_DPI_CTRL/DVP_OUT_CTRL/PLL 值取自
fork、標 UNVERIFIED，也可能錯。

- log 判讀：DRM 段 connector status/enabled/modes、
  modetest -c/-p 輸出、debugfs dri state（CRTC active、
  plane fb）、fb blank/state、dmesg vo/drm 錯誤行。
- 修正：panel mode 改原廠 raster（display-timings）；
  VO 暫存器值以原廠 dump/邏輯分析儀核對 fork 值；
  確認 pinmux 把 BT.1120 腳位切到 VO 功能（DTS 未見
  顯示 pinmux 節點，靠 driver/預設，需核對）。

### 7. LVDS 模式不符（JEIDA/VESA、單/雙通道、位元映射）

GM8827C 輸出格式由暫存器表（如 reg 0x0022=0x0840）或
strap 決定；不符通常是花屏/錯色/半屏而非全黑，排序靠後。
全黑排除其他項後、或出現花屏時再查此項；修正靠送對
init 表（原因 3）或改表內映射位元。

### 8. Kestrel 未畫 UI（radio 失敗連帶）

Radio SDIO 初始化失敗，Kestrel 可能停在等待圖傳/黑屏狀態
而非畫選單；decoder ready 只證明解碼器在。

- log 判讀：kestrel 行程存活、log 尾端訊息、fb/plane 是否
  有 fb 綁定（有綁定但黑 → 內容是黑的，查 Kestrel；
  無綁定 → 查 modeset，原因 6）。
- 修正：radio bring-up 是另一條線；顯示驗證可先用
  modetest pattern（實驗 E4，需確認）繞過 Kestrel。

## log 判讀順序（拿到 cx10-display-diag log 後）

1. GPIO debugfs：17/19/107/109 電位 → 原因 1 是否成立
   （成立就先修 DTS，其他判讀僅供記錄）。
2. backlight/PWM：背光是否真的開（原因 5）+ 使用者肉眼輝光。
3. bias regs 0x14？（原因 4）；i2cdetect 各 bus 位址表
   （0x39/0x3e 在哪、其他未知位址）。
4. dmesg gm8827c ID 行 + gpio-68 狀態（原因 2/3）。
5. DRM connector/plane/fb 狀態（原因 6/8）。

## 手動實驗清單（寫入型，需使用者逐項確認，不自動執行）

診斷 exe 全唯讀。以下實驗會寫 GPIO/I2C/DRM，**逐項經使用者
確認後**才由使用者或一鍵工具執行；每項做完記錄畫面變化，
重開機即還原（不寫 NAND）。

- E1（原因 1 旁證）：無。hog 不能 userspace 解除；
  若 log 證實腳位 lo，直接改 DTS（移除 hog）重刷 DTB 驗證。
- E2 拉高 GPIO68（原因 2）：export 68 → out → 1，觀察畫面；
  再讀 0x39 ID（i2cget 參考或重跑 diag 看 dmesg 無法，
  需 driver reprobe；以畫面與 i2cdetect 應答變化為準）。
  風險：68 若為其他功能腳（鄰近 ADV7280 66/67），拉高
  可能影響 AV 輸入晶片，短時間實驗可接受、重開還原。
- E3 手動補 bias（原因 4）：`i2cset -y <bus> 0x3e 0x00 0x14`
  與 `0x01 0x14` 後觀察。原廠 run.sh 本就這樣寫，低風險。
- E4 modetest pattern（原因 6/8）：
  `modetest -M artosyn-vo -s <connector>:1920x1080 -F smpte`
  繞過 Kestrel 直接 modeset；有 pattern → VO/橋接/面板通，
  問題在 Kestrel；無 → 回原因 1–6。
- E5 手動背光（原因 5）：寫 backlight brightness=max、
  bl_power=0 後觀察輝光。
- E6 送 GM8827C init 表（原因 3，高風險，最後手段）：
  僅在位址/PDWN 證實後，用 i2c-tools 逐筆送 15 筆表並
  讀回比對；位址未證實前不做（可能寫到別的晶片）。

## 修正交付路徑

原因確認後：改 DTS/S45/driver → 重編 .fwu → 以既有
cx10-install.exe 流程更新（或僅 DTB 更新若 backend 支援）→
重跑 display-diag + 肉眼確認。每次只改一項，保留 log 對照。

## r14 判讀結果（2026-12-12，diag log 131150）

原因 1（S45/hog）+ 5（背光）+ 4（i2c-tools）同時成立，且比原排序
更根本：inittab **從未呼叫** S45（只有 S45ar9311-sd），序列根本
沒執行；DTS hog 又讓 export 必 EBUSY；kernel 缺
`CONFIG_BACKLIGHT_CLASS_DEVICE/BACKLIGHT_PWM`，`/sys/class/backlight`
不存在（log 證實）。DRM connector connected/enabled 1920x1080、
VO 已 init，排除原因 6 的 modeset 層。r14 修正：移除 sequenced
hog、inittab 呼叫 S45（S46 後/S60 前）、啟用 pwm-backlight +
預設亮度 10 + PWM sysfs fallback、打包 i2c-tools、S45 全程 log
到 `/tmp/cx10-panel.log`、PDWN 釋放後 rebind gm8827c 重跑 ID
gate、PDWN 68 實驗路徑（cmdline `cx10_pdwn=68` 或
`/persist/fpvos/pdwn-gpio`，預設 20 不雙拉）。diag 工具加讀
panel log、空輸出重試、不掛 debugfs。

r14 後仍黑的判讀順序：panel log 每步 OK/FAIL（GPIO export 是否
還 EBUSY、bias readback 是否 0x14、backlight 是否出現）→
dmesg gm8827c ID（rebind 後是否 0x4401；仍 0x0000 則原因 2/3
嫌疑上升，考慮 PDWN=68 實驗或 D1 量測）→ 肉眼背光輝光
（有背光無影像查橋接/VO，無背光查 PWM 通道）。

## r15 更新（2026-12-12 花屏照片後）

r14 實機：背光亮、logo/Ready 清晰、幾何同步正確、顏色黃/紫
色階化。boot log：S45 GPIO export 全 FAIL
（CONFIG_GPIO_SYSFS 未啟），PDWN 未拉、GM8827C 未 init。
根因排序改為：1) GM8827C 未 init（YCbCr 被當 RGB）；
2) 電源序列未跑（與清晰畫面不符，降序）；3) VO CSC enable/
DPI_CTRL；4) LVDS mapping（可能同源於 init 表）；5) raster
排除。r15 啟用 GPIO_SYSFS 使序列真執行，ID 是否變 0x4401
為判讀點。詳見 `UPDATE-2026-12-12-r15.md`。

## r16（2026-12-12）：bias 先設（原廠順序）

r15 證據：GPIO 序列真執行但 bias ERR、背光亮無畫面。
原廠 run.sh bias 在拉低 rails 之前。r16 修正後判讀：
花屏=回到 r14 狀態攻色彩；正常=完成；仍無畫面=查 bias readback。
GM8827C ID 仍 0x0000，D2 嫌疑上升，GPIO68 待確認實驗。

## r17（2026-12-12）：GPIO68 PDWN 實驗

r16 bias/序列全 OK 仍無畫面。逐項對照原廠 run.sh 唯一差異：
原廠從不拉低 PDWN（序列後 export 直接設 1），r15/r16 先拉
PDWN=0。r17（使用者確認）：PDWN 預設 GPIO68、永不拉低、
GPIO20 完全不驅動（浮接同 r14）。判讀：花屏=序列修好攻色彩；
正常+ID 0x4401=D1/D2 證實；仍無畫面+ID 0x0000=需邏輯分析儀。
詳見 UPDATE-2026-12-12-r17.md。

## r18（2026-12-12）：強制送 GM8827C init 表到 0x39（實驗）

r17 實機：畫面回來（幾何/同步正確）但黃/紫色階化；boot log
bias/序列/背光 OK，GPIO68 設 1 readback=0，gm8827c ID 仍
0x0000、15 筆表被 ID gate 擋下未送。判讀：電源/VO/同步/時序
已證實，故障在色彩格式或橋接器 init。r18（使用者確認，單一
變因、不改 VO）：S45 在 PDWN 釋放+reprobe 後，若 ID 非
0x4401，log 明示 EXPERIMENT 並以 i2ctransfer 強制送完整原廠
序列（2 前置+15 筆表+final 00 08）到未證實的 0x39，逐筆
寫後讀回 log，不因 mismatch 中止，失敗不擋開機；
`/persist/fpvos/no-force-bridge-init` 可關閉。風險：寫未知
裝置，暫存器狀態重開機應還原，非揮發副作用無證據但不可
完全排除。判讀：顏色正常=D1 證實且 init 為關鍵；色偏改變=
0x39 是橋接器但表/格式需調；無變化=0x39 非橋接器或 strap
決定格式/橋接器未供電，下一步 VO CSC/DPI_CTRL 或邏輯分析
儀。詳見 UPDATE-2026-12-12-r18.md。

## r19（2026-12-12）：fork 正常顯示證據 → PDWN GPIO20 釋放

使用者確認 fork 作者 carabidulebabat 的 CX10 顯示正常。逐項 diff
（`analysis/goggles-l-fork/` vs board-401/build tree）：VO kernel
patch 全同（DPI_CTRL=0x00110211、DVP_OUT_CTRL=0x002c0181、BT.709
limited CSC 表+clamp、dither 三值、PLL、2200x1125 raster、panel
mode），DTS 顯示節點全同（&vo profile/pll-syscon、panel 直掛、
&dsi disabled、straps hog、pwm5；差 bridge@39 節點與背光刻度），
linux.fragment 顯示項全同。→ CSC enable（表 word12=1 @0x1f20）/
index/矩陣、DPI/DVP 格式欄位、dither 全部排除為花屏根因。
色彩相關唯一差異在 S45：fork 與原廠 run.sh 都在序列後把
**GPIO20 驅動為 1**（fork 先拉低、原廠從不拉低），且 fork 無
GM8827C I2C init；我們花屏的 r14/r17/r18 從未驅動 GPIO20
（r17/r18 驅動 GPIO68、readback=0），r15/r16 先拉低 GPIO20
約 1 s 則無畫面。判讀：GM8827C PDWN 浮接時以錯誤輸入格式
（BT.1120 YCbCr 當 RGB）工作，幾何/同步正常但黃/紫色階化；
序列後乾淨釋放 GPIO20=1 才進正確模式。r19：S45 預設
PDWN=GPIO20、永不拉低、背光後設 1（原廠形狀，GPIO68 仍可
cmdline/persist 選）；force-init 預設關（r18 已排除 0x39，
opt-in `/persist/fpvos/force-bridge-init`）；VO pipe_enable 加
dmesg readback log（DPI/DVP/CSC_EN/CSC_CLAMP0/DITHER_CTRL）。
判讀：顏色正常=PDWN 釋放即根因，D2=GPIO20 定案；仍花屏=
看 dmesg f401 bt1120 行與 panel log GPIO20 readback，下一步
才輪到 bridge@39 driver 移除（fork 無此節點）或 bias 時序
（fork 在 VS_EN 後設 bias，原廠/我們在 rails 前）單一變因；
無畫面=PDWN 拉低脈衝假設需重估，對照 fork 低→高形狀。

## r19（2026-12-12）
r18 force-init 無效（0x39 readback 全 0）→ bridge init 排除。
fork diff：VO 暫存器全同；差異為 PDWN——r19 改回 GPIO20
直接釋放（永不拉低）、force-init 預設關閉。併入 radio
GPIO35 vqmmc。詳 UPDATE-2026-12-12-r19.md。

## r20（2026-12-12）

r19：PDWN GPIO20=1 readback=1、radio arlink0 ready（圖傳通），
顯示仍花屏 -> PDWN 釋放假設排除。fork 剩餘差異逐項 diff 後，
r20 單一變因移除 bridge@39 DTS 節點 + S45 reprobe（0x39 已由
r18 排除，fork/原廠皆無 bridge 節點；r19 每開機 probe 0x39
兩次）。次一順位：S45 fork 形狀（PDWN 先拉低 + bias 在 VS_EN
後）、kestrel-native defaults/runtime。詳 UPDATE-2026-12-12-r20.md。

## r21（2026-12-12）

r20 移除 bridge@39 仍花屏 -> probe 干擾排除。r21 單一顯示
變因：S45 改 fork 形狀逐行等效（lows 含 PDWN、無初始
0.2 s、VCC +0.1、VS +0.1、bias 在 VS_EN 後、RST +0.1、
STBYB +0.3、背光、PDWN=1；PDWN 低約 0.6 s）。與 r15
（bias 在 rails 低時 ERR）/r16（bias 序列前 + 0.2 s、PDWN
低約 0.8 s、無畫面）差異在 bias 位置與初始 sleep。radio
不動。詳 UPDATE-2026-12-12-r21.md。

## r22（2026-12-12）：GPIO41 A/B

r21 S45 fork 形狀全 OK 仍花屏。三路深挖（DTS 全文/pinmux、
kernel config/patches、kestrel overlay/defaults）結論：軟體
差異幾乎排除，DTS 層唯一實體 pin 差異是 fork 拉高 GPIO41
（always-on regulator），我們不驅動。r22 單一變因加 fork 式
GPIO41→GPIO12 兩級電源。陰性則 DTS 層排除，下一步 pinned
runtime 對照實驗或邏輯分析儀抓原廠 i2c4（SDA/SCL，power-on
錄 20 s，找 0x3e burst 與 bridge 寫入）+ BT.1120 clk/data
對照原廠與 fpvOS 的格式/時序。詳 UPDATE-2026-12-12-r22.md。

## r23（2026-12-12）：官方 runtime 對照

r22 GPIO41 仍花屏，DTS 層排除。使用者選 pinned runtime
對照先行。r23 只換 kestrel runtime 為官方 release
2026.11.beta1 ascent-vrx .fwu 內抽出的 runtime.squashfs
（SHA-256 36145414…b89bc，與其 runtime.sha256 自洽；非
樹上 pin 3ddf5d4c，本機無 Docker 無法重建）。dev runtime
含本地 gnd401 panel 修改，官方版無 -> 本版暫失前板按鍵，
僅供色彩判讀。顏色正常 = runtime 根因；仍花 = runtime
排除，進邏輯分析儀量測（r22 節計畫）。詳
UPDATE-2026-12-12-r23.md。

## r24：strap 翻轉實驗（JEIDA/VESA mapping）

r23 runtime 排除後，花紋（幾何正確、黃/紫色階化）符合 LVDS
JEIDA/VESA MSB 錯位 solarization。straps 105/106/108 移除
hog，S45 依 /persist/fpvos/strap105|106|108 驅動（預設
0/0/1）；cx10-strap.exe 逐隻翻轉+reboot 判讀。詳
UPDATE-2026-12-12-r24.md。

## lou .fwu A/B（2026-12-12）

lou 提供 fpvos-goggles-l.fwu（21,311,222 bytes，SHA-256
83f01a080f2a0856cda6bcc42d694969a0c0fe14a3909ce746f1516bd7765547，
board_id 401）；與 r24 diff 無色彩關鍵差異（straps/S45/panel
實質相同）。cx10-install-lou.exe 內嵌 lou .fwu 做決定性 A/B：
流程同 install（quiesce→preflight→verify→YES→寫入→reboot）。
警告：lou 版按鍵 adc-keys 可能不工作、radio 可能不通，僅判讀
色彩，刷回 r24 恢復。顏色正常=binary 細節差異；仍花=硬體
個體差異（strap 實驗/量測）。

### lou A/B verify 拒絕修正（2026-12-12）

首跑 verify 被 backend 拒（invalid/incompatible，未寫入）。根因：
profile names 要求 `ascent-f401.dtb`、DTB compatible 要求
`caddx,ascent-f401`；lou 為 `goggles-l.dtb` / `caddx,goggles-l`。
改用相容版 backend（`upstream-integration/lou-ab-backend/`，lou
payload 原封不動，安全檢查不放寬），主機端同源實測 verify 通過、
竄改仍拒。cx10-install-lou.exe 重編 SHA-256
`b6ee44d0682293ccf1e5fc47e24627952af865840734c2632e21777ec2f9b547`。

## lou A/B 結果與組件二分（2026-12-12 晚）

lou 版 .fwu 刷入使用者 CX10：顯示完全正常、圖傳可連。strap 實驗：
105=UPDN 上下翻轉、106/108 無變化，strap 非 mapping 決定者。
差異確定在 binary 細節，組件二分工具已備（analysis/bisect/README.md）：
第 1 組 lou kernel、 第 2 組 lou dtb（相容 backend）、第 3 組 lou rootfs，
依序刷入判讀色彩定位組件。

### bisect1 recovery 根因與 identity shim（2026-12-12 19:14）

舊 bisect1（lou kernel + 我們 dtb/rootfs）install 成功但開機進 USB
recovery：lou kernel 內嵌 recovery backend 只接受 model
`Caddx Goggles L (AR9311)`，我們 DTB model 不符，`ar9311-nandctl boot`
在讀 root 前 rc=2。另有 package entry 名、root compatible、
display-profile、panel compatible 四處 identity 必須與 kernel 對齊；
舊 bisect2 對稱中招。已做 bisect1b/2b identity shim（DTB 硬體節點
不動、只改四個 identity 欄位，package/backend profile 對齊 kernel，
安全檢查不放寬），詳見 `analysis/bisect/README.md`。舊 bisect1/2
作廢。當前 recovery 可用 `cx10-install-lou.exe` 直接刷回 lou 版：
現 DTB model 為我們版，正好符合該工具與其內嵌 backend，recovery 為
RAM root、SSH 192.168.3.1 可用。

### install 工具 model 雙接受（2026-12-12 19:38）

bisect1b 系統（DTB shim model `Caddx Goggles L (AR9311)`、黑畫面、SSH 可用）
上跑舊 `cx10-install-lou.exe` 被 PC 工具身份檢查擋下（只接受我們 model），
未寫入。修：`cx10-install` 與 `cx10-install-lou` 身份檢查同時接受兩種
model（同 CX10/board 401，與 bisect 工具及兩版 backend `board()` 一致）；
GPT/bank/board_id/verify/YES 閘門不變。新增 lou model 接受測試，
go vet/test PASS。新 exe：install-lou SHA-256 `3992e828…173b7`、
install（r24）`80099a67…02b00`；舊版作廢。恢復路徑：install-lou 刷回
lou 版確認顯示正常 → bisect2b（`f76d4898…ec251`）。

## r25：採納 lou kernel VO 輸出設定（2026-12-12）

bisect2b（我們 kernel + lou dtb + 我們 rootfs）仍花，DTB
排除。Kernel binary diff（ar_vo_pipe_enable profile 6）顯示
lou 實際 .fwu 值不同於其 fork branch（fork 值即我們
r14–r24 那組）：output CSC lou 只寫 0 到 VO+0x1f20 停用
（我們寫 BT.709 limited 13-entry 表 + clamp 啟用）、
DVP_OUT_CTRL（0x1f70）lou 0x0000a189（我們 0x002c0181）、
DPI_CTRL（0x1f40）lou 0x00110200（我們 0x00110211）、MIPI
TX PLL lou 序列 0x04=1、0xa0=0、0x2c0=0x06bbe7dd、
0x2c4=0x0410b016、0x2c8=0x002468ac、0x38c=0x00011400、
0xa0=0xd、0xa0=0xf、udelay(100)（我們 0xa0=2、0x2c4、
0x38c、0x2c0）。DPI_FORMAT=5 兩邊同。r25 在 patch 0049
F401 分支整組採納（同一輸出格式設定），radio/keys/rootfs
不變，DTB hash 與 r24 相同。86 項 host tests PASS；.fwu
19,987,751 bytes SHA-256 f50a4098…ca1be4；cx10-install.exe
（r25、YES 閘門、雙 model）9933ef8b…dec09c。判讀：顏色
正常=修復完成（根因在此設定組）；仍花=rootfs 候選
（GE2D/顯示時機/runtime），進 rootfs 檔案級 diff。詳
UPDATE-2026-12-12-r25.md。

## r26（2026-12-12 晚）：GE2D 停載實驗

r25（lou VO 值）實機仍花屏，kernel VO 組排除。r26 單一
變因：`ar9311-media-start` 移除 `modprobe ar9311_ge2d`
（lou 版無 GE2D；GE2D probe 碰共享 DC syscon），.ko 仍
打包不載入。kernel/DTB/radio/keys/runtime 不變。tests 87
PASS，.fwu `a05e5b0f…db65`，install exe `8ce94dff…80b`
（標題 r26）。詳 `UPDATE-2026-12-12-r26.md`。仍花則下一步
panel→modeset 時機延遲（候選②）。

## r27（2026-12-12）：panel→modeset 延遲

r26 GE2D 停用實機仍花（boot log 確認 skipped 行），GE2D
排除。lou rootfs 解包量化：S45 panel 後經 S46/S47/S50×2/
S55 才 S60 modeset，間隔數秒；我們 panel→media→S60 幾乎
立即。r27 inittab 在 S60 前加 sleep 3（單一變因，保留
r25 VO 值與 GE2D 停用），tests 88 PASS，.fwu
`86d14acf…`，install exe `3e7a5ead…`（標題 r27）。仍花
下一步候選③ lou runtime 換測。詳見 UPDATE-2026-12-12-r27.md。

## r28（2026-12-12）：lou runtime 換測

r27 modeset 延遲實機仍花，時機排除。r28 單一變因：
kestrel runtime 換 lou 客製版 `e161f387…2d`（含
goggles-l panel 路徑），保留 r25 VO 值、GE2D 停用、
延遲 3s；按鍵 namespace 可能失效，僅判讀色彩。tests
88 PASS，.fwu `d4889624…d09`，install exe
`bc4de030…6b`（標題 r28）。仍花下一步 wave5.ko /
kernel 更深 diff。詳見 UPDATE-2026-12-12-r28.md。

## persist 殘留設定檢查（2026-12-12，r28 後）

r25 VO 值、r26 GE2D、r27 modeset 時機、r28 lou runtime 全排除。
下一候選：S46 讀內部 UBIFS `/persist/fpvos/kestrel/ui.conf` +
`receiver.conf`（跨刷機保留，lou 用全新狀態），殘留顯示設定可能
造成花屏。零刷機工具 `cx10-persist-check.exe`
（`cx10-persist-check-pc-src/`，SHA-256 `44885469…6f3`）：SSH 讀
persist 清單與兩份 conf 全文存 log、標顯示相關鍵值；選單 1 備份
改名 `.bak-時間戳` + sync + reboot 全新狀態驗證，選單 2 還原。
判讀：備份後顏色正常＝殘留設定為根因（再二分 ui/receiver 與鍵值）；
仍花＝persist 排除，下一步 wave5.ko / kernel 更深 diff。

## bisect4 判讀 + r29 ADC builtin（2026-12-12）

persist conf 不存在，殘留設定排除。bisect4（lou kernel+rootfs
+ 我們 dtb）顏色正常：DTB 無辜，差異在 kernel/rootfs。
bisect4 上下顛倒推測為 strap 無人驅動（我們 DTB 無 hog、
lou rootfs 不驅動 GPIO105 UPDN）；我們 rootfs 的 S45 有驅動，
r29 起應無此問題。r29：linux.fragment 只開 CONFIG_IIO=y +
CONFIG_ARTOSYN_ADC=y（lou ADC probe 寫 0xa108000 bank，我們
有節點無 driver），runtime 恢復 dev 版（按鍵回來），保留
r25 VO/GE2D 停用/延遲 3s。tests 89 PASS，.fwu `f77f2ef2…883`，
install exe `13cb92dd…10b`（標題 r29）。仍花下一步 MMC
builtin。詳見 UPDATE-2026-12-12-r29.md。

## r29 判讀 + r30 MMC builtin（2026-12-12）

r29 ADC builtin 實機仍花，ADC 排除。r30：linux.fragment
MMC/DW/PWRSEQ 六符號改 =y（lou 早期 probe、我們模組晚載），
保留 ADC/VO/GE2D 停用/延遲/dev runtime。tests 90 PASS，
kernel 5,588,992、rootfs 14,377,555，.fwu `2907643d…3534`，
install exe `3ef66dc4…7bd8`（標題 r30）。仍花下一步
kestrel-native → wave5.ko → kernel config 全組比對。
詳見 UPDATE-2026-12-12-r30.md。

r31（2026-12-12）：r30 MMC builtin 仍花，MMC 排除。IKCONFIG
全組 diff 無新 kernel 候選（INPUT/ADC/MMC 已排除、DEVMEM 低、
我方獨有 RTC/RESET/GM8827C）。init 逐行 diff 發現 r27 延遲在
wave5 之後，wave5 probe 相對 panel 時機未測；r31 把 3s 延遲
移到 media-start 前。tests 90 PASS，.fwu `c5f8745e…0cfa`，
install exe `1bf5e5e4…aa33`（標題 r31）。仍花下一步
kestrel-native 背光 → ar9311_temp early modprobe → S46 順序。
詳見 UPDATE-2026-12-12-r31.md。

## 2026-12-12 lou-base r1：改以 lou 版為基底

使用者提議以 lou 版更迭。bisect4 顏色正常但上下顛倒（strap 無人
驅動、我們 DTB 無 adc-keys）。r1 = lou kernel/rootfs + 我們 dtb
（lou identity shim）+ strap hog（105=0/106=0/108=1，同 lou DTB，
lou S45 明載 hog 相容）+ lou adc-keys 節點；radio vqmmc 已在 DTB。
dev runtime gnd401 換入列 r2 候選（顏色未驗證，先最小變因）。
.fwu `142af4cf…7826a`，工具 cx10-install-lou-base.exe
`12538030…1e40`。詳見 UPDATE-2026-12-12-lou-base-r1.md。

## 刷機工具整合 UART boot log 錄製（2026-12-12 使用者要求）

cx10-install / cx10-install-lou / cx10-install-lou-base / cx10-bisect1-4
共用同一份 `bootlog.go`（四個 *-pc-src 目錄同步複製，md5 相同）。
刷機完成選 y reboot（或選自行重開機）時：reboot 前先開 UART
（COM 自動偵測優先 COM23、1,152,000 baud 8N1）、清殘留輸出、
被動錄製不送字元，錄到 console/login prompt 且安靜 3s 或逾時 60s，
存 `cx10-bootlog-時間.log` 於 exe 旁並印關鍵行摘要
（panel/radio/decoder/error 等，上限 60 行），即時 echo 亦進 install log。
UART 開不了只警告、reboot 照常，不擋刷機。
旗標：`-uart-port COMx`、`-uart-baud`、`-bootlog-timeout 秒`、`-no-bootlog`。
mock serial 測試（bootlog_test.go）涵蓋 port 選擇、prompt 結束、逾時、
關鍵行、存檔、UART 失敗不擋、-no-bootlog；四目錄 go vet/test 全 PASS。
內嵌韌體不變（install r31 c5f8745e…、lou 83f01a08…、lou-base 142af4cf…）。

## lou-base r2（2026-12-12）：dev runtime 前板按鍵

r1 實機畫面正常、按鍵無反應。adc-keys/SoC ADC 為原廠死路徑，
lou 按鍵本來就沒通。r2 只換 lou rootfs 內 runtime.squashfs 為
dev runtime（gnd401：i2c-1 0x54 前板 ADC），kernel/DTB 不變。
詳 UPDATE-2026-12-12-lou-base-r2.md。

## lou-base r3（2026-12-12）：DTB i2c aliases 修按鍵；自製 build 同病

r2 實機 boot log：`goggles-l-panel: WARN /dev/i2c-4 not present`，
按鍵仍死。根因：我們 DTB aliases 只有 serial0，三條啟用 i2c
（1202000 按鍵/1206000/1208000 LCD bias）動態編號 0/1/2，
`/dev/i2c-1` = 1206000 錯 bus，gnd401 讀 0x54 讀不到；lou DTB 有
`i2c1="/soc/i2c@1202000"`、`i2c4="/soc/i2c@1208000"` 固定編號。
r3 = r2 kernel/rootfs byte-identical + DTB fdtput 加兩 alias
（反編譯 diff 僅兩行），.fwu `6d508fb7…4ca89a`，工具標題
lou-base r3。詳 UPDATE-2026-12-12-lou-base-r3.md。

**自製 build 同樣缺 alias**：`board-401/dts/ascent-f401.dts` aliases
只有 serial0，r24 DTB 反編譯確認。自製 build 的 gnd401
`/dev/i2c-1` 亦為 1206000 錯 bus、`/dev/i2c-4` 不存在，按鍵在
自製 build 也會死（與花屏根因無關，獨立問題）。回頭修自製
build 時 aliases 必須加 i2c1/i2c4，否則按鍵/panel bias bus 全錯。

## lou-base r3 按鍵仍無反應 + log 合併（2026-12-12 22:04）

r3 log 仍有 `WARN /dev/i2c-4 not present`：panel script 從 sysfs
找到 1208000=bus4，但 `/dev/i2c-4` 字元裝置不存在，懷疑 /dev
i2c 節點未建立（devtmpfs/mdev），runtime 讀 /dev/i2c-1 0x54
同樣失敗。新增唯讀診斷工具 `cx10-key-diag.exe`
（`cx10-key-diag-pc-src/`）：SSH 讀 /dev/i2c-*、sysfs bus 對照、
aliases、dmesg、各 bus i2cdetect、0x54 reg0 放開/按住 OK 採樣
換算 mV、kestrel log 按鍵行，單一 log。

Log 合併：boot log 原已 echo 進 install log，獨立
`cx10-bootlog-*.log` 為重複檔，已移除 saveBootLog，四目錄
bootlog.go 同步（md5 18656904…），7 支刷機 exe 重編，
go vet/test 全 PASS。之後只傳 install log 一份。

## lou-base r4（2026-12-12）：panel ADC unavailable 時序修復

key-diag v2 確認 dev runtime/gnd401 正常分派但 `panel: ADC=unavailable`，
無占用者、硬體讀取正常。根因：rcS 期間 i2c adapter devtmpfs 節點尚未
出現（r3 boot log S45 `WARN /dev/i2c-4 not present`，i2c-dev/DesignWare
皆 builtin，deferred probe 晚註冊），panel 在 S60 只 open 一次不重試。
r4 新增 S62cx10-panel-fix：背景等 /dev/i2c-1+/dev/i2c-4（≤60s）、補 LCD
bias 0x14、ADC=unavailable 時重啟 S60 一次。kernel/DTB 同 r3。
詳見 UPDATE-2026-12-12-lou-base-r4.md。

## 圖傳連上又斷（2026-12-12 晚，lou-base r4）
- 按鍵/畫面正常，VRX Radio Firmware 選 Open8030，天空端 Lite+ 官方 fpvOS beta1 連上後斷、HUD 幾秒消失無影像。
- 嫌疑：lou rootfs 實際載 stock bb_demo，選單 Open8030 未生效 → 兩端 radio firmware 不匹配（官方 TROUBLESHOOTING 已知：Open8030/Artosyn 混搭畫面損壞或不到）。
- 工具 `cx10-link-diag.exe`（源碼 cx10-link-diag-pc-src/）：SSH 眼鏡讀 kestrel/ar8030 log、設定實際值、/lib/firmware hash、arlink；兩段快照（重現前後）；天空端 USB 連接時讀 fpvos-diag。單一 log + 本地判讀。

## lou-base r5（2026-12-12）

選單 Open8030 未生效根因：/etc/default/ar9311-radio 寫死 bb_demo。r5 改 open8030 + S59 設定遷移（1080p60→864p120、25→150mW）。詳 UPDATE-2026-12-12-lou-base-r5.md。

## lou-base r6：radio firmware 選單可切換（2026-12-12）

選單 RADIO > VRX Radio Firmware 存 `ar8030_firmware`
（0 stock、1 Open8030，預設 1）於 receiver.conf，但 native
SDIO `restart_with()` 直接返回、無即時套用。r6 新增
S43cx10-radio-fw（S44 前先跑 S45/S46 掛 SD state，讀
receiver.conf、退 persist 旗標 `/persist/fpvos/radio-fw`、再退
open8030，寫 /etc/default/ar9311-radio）。選單切換+重開機生效；
無 SD 時設定在 tmpfs 不持久，PC 備用工具 cx10-radio-switch.exe
寫 conf+旗標。詳見 UPDATE-2026-12-12-lou-base-r6.md。
