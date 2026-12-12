# [2026-12-12 BT.1120 修正後狀態] `ascent-f401-bt1120`

本文件下方是 DSI 假設時期的設計稿（歷史）。現行實作：
profile `ascent-f401-bt1120`（kernel 0049，raster 2200×1125
Hpw280/Vpw45、panel driver、CSC/dither 已驗證、DPI/DVP/PLL
編碼 UNVERIFIED）、GM8827C 獨立 I2C client（0050，D1 候選
i2c4/0x39、ID 0x4401 才送表、失敗不擋開機）、DTS &vo 直掛
panel/&dsi disabled/PDWN GPIO20 主、S45 面板時序腳本。
證據與未證實清單見 `../goggles-l-fork-comparison.md`、
`../../board-401/display.md`、WRITE-PLAN §6。

---
# Display profile 設計稿：`ascent-f401-1080p`（B7）

寫於 2026-12-11。**設計稿、主機端、未驗證**：本文件只寫要怎麼
在上游實現 CX10 的顯示路徑，不改上游樹、不含可刷版本。
實作被 D1（GM8827C I2C bus／位址）與 D2（PDWN 腳位）擋住，
見 `../WRITE-PLAN.md` §D；D1、D2 未解之前不要寫 bridge 驅動的
bus／位址、不要把 PDWN 寫死。

## 現況（證據都已在手）

- 顯示鏈：VO → DSI → **GM8827C**（DSI→LVDS 橋接器）→ 4.5 吋
  1920×1080@60 LCD。證據：`board-401/display.md`、
  `board-401/gm8827c-init.json`（`libmpp_service.so` 反組譯）。
- DTS 已先寫好 profile 名稱：`board-401/dts/ascent-f401.dts` 的
  `&vo` 與 `&dsi` 都已設 `artosyn,display-profile = "ascent-f401-1080p"`，
  `port@1` 故意留空（沒有 GM8827C 節點，不自創 compatible）。
- 背光已接好：`pwm-backlight`，`pwms = <&pwm0 5 20000>`，
  11 級（0–19000），預設關；映射已確認（上游 pwm0 = 原廠 pwmchip0）。
- LCD 電源腳位已 hog（初始態全 0、ROM 1）：VS_EN 17、VCC_EN 19、
  UPDN 105、SHLR 106、STBYB 107、ROM 108、RST 109；PDWN 只 hog
  GPIO68（clean 腳本說法），GPIO20 先不動。
- i2c4 已開（偏壓 IC 0x3e，regs 0x00/0x01 = 0x14，VPOS 6.0 V /
  VNEG -6.0 V），DTS 內無 child node，與原廠 DTB 一致。
- `board-401/linux.fragment` 已開 `CONFIG_DRM=y`、
  `CONFIG_DRM_ARTOSYN=y`、`CONFIG_DRM_DISPLAY_CONNECTOR=y`；
  `CONFIG_DRM_LONTIUM_LT9611` 刻意不開（CX10 沒有 LT9611）。

## 上游的 profile 機制（對照所得）

`artosyn,display-profile` 字串由 VO 驅動與 DSI 驅動在 probe 時讀取，
未知字串直接拒絕（`-EINVAL`）。上游演進：

- `0003-drm-artosyn-display.patch`：只認 `ascent-1080p60`。
- `0025-drm-artosyn-ascent-hdmi-refresh-rates.patch`：改成
  `ar_display_profile()` enum：`AR_DISPLAY_1080P60` /
  `AR_DISPLAY_60HZ` / `AR_DISPLAY_HDMI`，字串對照表集中在一處。
- DT bindings（`0020`、`0024` 號 patch）也要同步加 enum 值。
- 參考板：VRX 用 `ascent-hdmi` + `lontium,lt9611` bridge 節點
  （`&i2c1` 下 `bridge@3b`，reg 0x3b，reset GPIO107）；
  P1 眼鏡用 `p1-goggle-1080p` + `qiyang,qy45043a0` panel 節點
  （DSI `panel@0`，reset GPIO43、enable GPIO95）。

## 要做的四件工作

### 1. Kernel：新增 `AR_DISPLAY_F401`（小 patch）

在 `ar_display_profile()` 的字串對照表加一條：

```c
if (!strcmp(name, "ascent-f401-1080p"))
	return AR_DISPLAY_F401;
```

並在 DT bindings 的 `artosyn,display-profile` enum 加
`ascent-f401-1080p`。行為上 F401 是 **1080p60-only**（像
`AR_DISPLAY_1080P60`，不開 720p）：時序固定 148.5 MHz
（htotal 2200、vtotal 1125、fp 88/4、sync 44/5、bp 148/36），
VO 暫存器寫法沿用 `ascent-1080p60` 的 raster／divider 設定——
這一點要實機驗證（`modetest` 看 60.00 Hz 是否穩定、方向是否正確），
不要假設 stock userspace 的 VO 暫存器值（0x1418／0x1430／0x1440／
0x1438／0x1448）可以直接搬進 kernel VO 驅動。

### 2. Kernel：新增 GM8827C bridge 驅動（新檔案，工作量最大）

上游樹裡**沒有 GM8827C 驅動**（`grep gm8827` 無結果；也沒有
對應的 `CONFIG_DRM_*`）。要新寫一個 I2C bridge 驅動，
結構仿 `drivers/gpu/drm/bridge/lontium-lt9611.c`（上游已有
`0010-drm-lt9611-optional-quirks.patch` 可參考其 I2C／regmap／
`atomic_enable` 寫法），內容全部取自 `gm8827c-init.json`：

- probe 時偵測：讀 reg `0x0000`，必須回 `0x4401`，不對就失敗
  （不要在偵測不到時繼續往下寫）。
- `atomic_enable`：前置寫入 reg `0x0002` = `0x0010` 再 = `0x0000`，
  接著 15 筆暫存器表（每筆寫完讀回比對，不符就報錯停下），
  最後 2-byte 寫入 `00 08`。完整表見 `gm8827c-init.json`，
  不要手打、不要抄 VRX／P1 的表。
- compatible 字串待定：不要自創。等 D1 解出 bus／位址、確認
  晶片身份後，再決定用 `gm8827c` 還是廠商前綴寫法，並補 DT
  bindings 文件。
- PDWN 腳位：驅動不要寫死 GPIO 號。DTS 目前 hog GPIO68
  （output-high），但 run.sh 說 GPIO20——等 D2 量測結果再決定
  該由驅動接手還是維持 hog；量測前驅動只做 I2C 初始化，
  不碰 PDWN。

### 3. DTS：補 bridge 節點與 endpoint（等 D1、D2）

D1 解出後，在正確的 I2C bus 節點下加 bridge 節點（reg = 實測位址），
並把 `&dsi` 的 `port@1` endpoint 接到 bridge 的輸入端，
bridge 的輸出端接一個 `panel` 節點（或 display-connector，
仿 VRX 的 `hdmi_in` 寫法；CX10 是內建 LCD，不是 HDMI，
不要抄 `lontium,lt9611` 的 port 結構）。LCD 電源時序
（VCC→VS→RST→STBYB，各 0.1／0.1／0.1／0.3 s）與 i2c4
偏壓 IC 寫入（regs 0x00/0x01 = 0x14）目前的歸屬建議：

- **首選**：由 bridge／panel 驅動在 enable 時按順序執行
  （GPIO + i2c4 寫入都在驅動內，開機路徑單一）。
- **備選**：維持 userspace init 腳本重現 stock `run.sh` 的順序
  （stock 本來就是 userspace 做的）。備選的缺點是顯示 bring-up
  散在兩處，優點是不用改驅動就能先點亮驗證。
- 無論哪一種，hog 只負責初始態，不要用 hog「做」時序。

### 4. linux.fragment：補 bridge 驅動的 config

等驅動寫好後加對應的 `CONFIG_DRM_*GM8827C*=y`（名稱依驅動
實際命名）。在那之前不要先加猜測的 config 名稱。

## 驗證清單（實機，沿用 P1 的手動測試法）

1. `modetest -M artosyn-vo -c` 找到 DSI connector；
   `modetest -M artosyn-vo -s <id>:1920x1080 -F smpte`，
   背光 brightness 設 5、bl_power 設 0。
2. 量測 60.00 Hz 是否穩定、方向是否正確、背光冷啟動是否需要
   先 unblank（P1 有這個問題，CX10 要實測）。
3. 確認 GM8827C 初始化後面板才有畫面，還是只要 GPIO 時序就夠
   （決定 bridge 驅動是否為點亮的必要條件）。
4. 斷電重開 3 次，確認初始化表每次都寫入且讀回比對通過
   （stock 的每筆寫完讀回比對是可靠性設計，不要省掉）。

## 不要做的事

- 不要把 VRX 的 `ascent-hdmi` profile 或 LT9611 節點套在 CX10 上。
- 不要把 P1 的 `qiyang,qy45043a0` panel 節點抄過來。
- 不要自創 GM8827C 的 compatible 字串或 I2C 位址；D1 未解前
  `port@1` 保持留空。
- 不要把 stock userspace 的 VO 暫存器值直接當作 kernel VO
  驅動的設定——那是 userspace `reg_panel_set` 的寫法，
  kernel 驅動有自己的 raster／divider 路徑。

## 實作狀態（2026-12-11，B7 推進：驅動骨架 + patch 草稿完成）

主機端靜態分析、未驗證、不可刷機。以下檔案都在
`upstream-integration/patches/`：

| 檔案 | 狀態 |
|---|---|
| `gm8827c.c`（新檔案草稿） | 完成。I2C + regmap（16-bit reg/val）+ drm_bridge，仿 LT9611／LT9611EX 結構；probe 讀 0x0000 須回 0x4401；atomic_enable 做前置寫入、15 筆表（逐筆讀回比對）、最後 2-byte 寫入 `00 08`；1080p60-only mode_valid；PDWN 用 `gpiod_get_optional` + `GPIOD_ASIS`（不驅動）；compatible 用佔位 `"TODO,gm8827c"` |
| `gen-gm8827c-table.py` | 完成。從 `board-401/gm8827c-init.json` 產生 gm8827c.c 內的表（驗證 detect／前置／15 筆／post `0008` 後寫入 markers 區間）；已交叉比對 15 筆全數相符，可重跑 |
| `ar-display-f401.patch` | 完成（unified diff，對 commit 61f4aaa，經 0025+0029+0044 後的狀態）。`ar_display_profile()` 加 `"ascent-f401-1080p"` → `AR_DISPLAY_F401`；`ar_display_timing()` 讓 F401 共用 VIC 16 項目（沿用 ascent-1080p60 的 raster 2293／DSI 44/148/1720／928.8 Mbps，待實機驗證）；vo／dsi 兩份 DT bindings enum 加 `ascent-f401-1080p` |
| `dts-bridge-f401.dtsi.txt` | 完成（文字草稿，非 .dts）。bus／位址／compatible 全留 TODO(D1) 佔位；port@1 接 bridge 輸入的寫法；LCD 電源時序歸屬建議（首選驅動內執行、備選 userspace 腳本）；hog 只負責初始態 |

驗證結果：

- `ar-display-f401.patch`：在重建的 post-0044 檔案上（`artosyn_display.h` 由 0025+0029+0044 的 hunk 程式重建；兩份 yaml 由 0020+0024+0029+0044 的 context 重建），GNU patch 2.7.6 `--dry-run -p1` exit 0，7 個 hunk 全數套用（yaml hunk 因測試檔行號與實際檔差異而 offset −1／−3 行；部分 hunk 有 fuzz 2——起因是空白 context 行，套用結果已逐行核對正確）；`git apply --check` 與實際 `git apply` 也都通過，套用後 `AR_DISPLAY_F401`、`ascent-f401-1080p`、VIC 16 條件、三處 enum 皆就位。注意：patch 目標檔是 kernel 原始碼內的檔案，不在 fpvOS 樹內——在上游樹複製品（`cp -r` 到 /tmp）上跑 dry-run 時 patch 找不到目標檔（預期如此，不是衝突）；有意義的 dry-run 是在重建檔上做的。`/tmp` 當時曾滿載（512M tmpfs 100%，他 session 的 linux 樹佔用），驗證改用 workspace 暫存區完成。
- `gm8827c.c`：`gcc -fsyntax-only` 通過（`-Wall` 無警告；`-Wextra` 只有標準 DRM ops 的 unused-parameter 與 stub 造成的 missing-field-initializer 警告，皆為良性）。檢查用的是手寫最小 stub headers（非真實 kernel headers），所以只驗證語法與自我一致性，不驗證 kernel API 正確性——完整編譯要等進 Buildroot kernel build。檢查過程中為驅動補了兩個標準 include（`<linux/errno.h>`、`<linux/kernel.h>`）。

待填參數清單（未解前不要填、不要猜）：

- D1：GM8827C 的 I2C bus 號 + 7-bit slave 位址（實機用 stock `bin/camera` 或 i2cdetect 掃描、讀 0x0000 比對 0x4401）；確認後才能定 compatible 字串、寫 DT bindings 文件、填 DTS 節點。
- D1 衍生：regmap 16-bit 大端寫入假設（4-byte `[reg_hi, reg_lo, val_hi, val_lo]`）待邏輯分析儀／i2c dump 驗證；DSI mode flags（VIDEO + HSE、sync-event）待驗證。
- D2：PDWN 腳位 GPIO20（run.sh）vs GPIO68（clean 腳本）+ active level（實機量測）；定案前驅動維持 `GPIOD_ASIS` 不驅動，DTS 維持只 hog GPIO68；定案後二選一（驅動接手並移除 hog，或 hog 續留），不可兩邊同時擁有。
- 未定：bridge 輸出端接法（panel 節點 vs display-connector 節點）、LCD 電源時序歸屬（首選驅動內、備選 userspace）、`CONFIG_DRM_GM8827C`（提案名稱，待驅動進 kernel build 時確認）、VO raster 2293 vs CTA 2200（modetest 驗 60.00 Hz 穩定與掃描方向）。
- 仍缺：實機驗證全部（見上方驗證清單）、Kconfig／Makefile patch（待驅動位置定案）、linux.fragment 的 `CONFIG_DRM_GM8827C=y`（待 D1／D2 後）。
