# CX10 PR 包子任務 C：音頻 kestrel-air + 格式文件盤點（2026-12-16）

不實際送 PR。資料來源：`~/workspace/fpvOS-ascent-goggles/upstream-integration/audio-*.md`、
`analysis/ascent-air/audio-phase2/`、公開 repo `~/workspace/ascent-cx10-f401-fpvos/patches/kestrel-air-audio/`
（與 phase2 目錄 diff 完全一致）、`docs/updates/UPDATE-2026-12-15-air-audio-phase*.md`、
`UPDATE-2026-12-15-lou-base-r58.md`、`UPDATE-2026-12-16-lou-base-r76.md`、公開 repo README 中英。

## 0. 先講結論

- kestrel-air 音頻 patch 本體小而完整：1 個 commands.c hunk + 3 個新檔（audio.c 236 行、
  audio.h 5 行、g726_enc.h 217 行），預設關、cmd43 閘門、Lite/AR9311 no-op，
  2026-12-15 已實機確認（deploy v3 softfp + 眼鏡 r58 Open8030 錄影聲音正確）。
- 格式規格已可寫成文件：stock fmt3 = G.726LE 24kbps、3bit/sample、8kHz mono、LSB-first，
  port2 com-msg type 6、8-byte header、512 samples/192B/64ms 一包。證據鏈完整（stock 地面
  程式 DWARF + r57 實測計數 + r58 修正後聲音正確 + ffmpeg 向量）。
- 主要缺口不在功能，在 PR 形式：現有 .patch 只含 commands.c hunk，新檔未納入 patch、
  Makefile 是否自動收 `src/audio/audio.c` 未驗證、無 SPDX/license header、ioctl magic
  出處文件未整理、fmt2 定位需在文件中講清（見 §4，不要把早期錯誤結論寫進 PR）。

## 1. 可送 kestrel-air 的 patch 內容盤點

上游目標：gehee/kestrel-air（fpvOS br-external pin `e075f6e86cb48bb2ab4ed561c23342d250c8af63`，
patch 即對此 pin 製作）。GPL-3.0 with additional permission。

### 1.1 `src/ground/commands.c`（現有 kestrel-air-audio.patch，21 行，唯一 hunk）

- 新增 `#include "audio/audio.h"`。
- cmd `0x2b`（十進位 43，stock `SG_MSG_ID_SET_AUDIO_SEND_EN`）由 log stub
  `printf("ground: audio chn %d on %d (no audio here)\n", ...)` 改為
  `audio_set_enabled(p[1] /*chn*/, p[2] /*en*/)`，長度不足時以 0 代替。
- 地面端送法（屬 kestrel-gnd PR，非本包）：payload `{0, en}`，即 chn=0。
  stock 地面亦以 chn 欄位送；air 端目前忽略 chn 值（只 log）。

### 1.2 `src/audio/audio.h`（新檔，5 行）

- 單一 API：`void audio_set_enabled(int chn, int en)`，註明 Lite/AR9311 no-op。

### 1.3 `src/audio/audio.c`（新檔，236 行）核心

- 平台閘門：`KA_PLATFORM_AR9311` 時整檔 stub no-op；HiSilicon 路徑才編入實作。
- 型號閘門：`model_lite_plus()` 為假直接 return（Lite 有 IMU、無麥克風，cmd43 忽略不報錯）。
- 執行緒模型：`want_on` volatile 旗標 + mutex 保護的單一 detached capture thread；
  enable 才起 thread，disable 後 session 自行拆解退出；錯誤路徑 while want_on 每 1 秒重試 session。
  預設關：沒收 cmd43 enable 不開 AI、不送封包，行為與原版相同（PR 賣點，零回歸面）。
- AI 擷取（ioctl shim，不依賴完整 MPI——出貨 libss_mpi.so 是子集、無 ss_mpi_ai_* 符號；
  ioctl 號與結構由 stock `ar_ldyhs_sky` 逆向，phase1 實機驗證）：
  - `/dev/ab` AB_INIT_POOL `0x7307`、`/dev/sys` SYS_AUDIO_INIT `0x5924`、
    SYS_GET_KERNEL_CFG `0x8008590e`；
  - `/dev/ai` AI_BIND_CHN `0x40045a00`、AI_SET_DEV_ATTR `0x40285a01`
    （aio_attr 照 stock 值 `{8000,1,0,0,0,5,1024,1,1,0}`：8kHz、16bit、mono、
    frame_num 5、1024 samples/frame、chn 1、clk_sel 1）、AI_ENABLE_DEV `0x5a03`；
  - AI_GET_POOL_ID `0x80045a05` → `/dev/ab` AB_GET_POOL_INFO `0xc0287309` 取 pool
    phys/size → `/dev/mmz_userdev` mmap（frame phys 位址換算 virt，含邊界檢查）；
  - `/dev/acodec`：RESET `0x4100`、SET_FS `0xc0044101`=1（8kHz）、
    SET_MIXER `0xc0044102`=2（input_mode，麥克風輸入）、SET_IN_VOL `0xc0044103`=30；
  - 鏡像 stock 順序：init 後 AI_DISABLE_DEV、enable 時 re-enable + AI_ENABLE_CHN `0x5a0c`；
  - 擷取迴圈 AI_GET_FRAME `0xc0785a08`（milli_sec=200，timeout/EAGAIN 續等）、
    AI_RELEASE_FRAME `0x40705a09`；PCM 跨 frame 累積湊滿 512 samples 才編碼送出；
  - 拆解照 stock 順序：AI_DISABLE_CHN `0x5a0d`、AI_GET_POOL_USER_CNT `0x80045a24`、
    AI_DISABLE_DEV `0x5a04`、munmap、AB_EXIT_POOL `0x7308`、SYS_AUDIO_EXIT `0x5925`、close。
  - 結構大小有 `_Static_assert`（aio_attr 0x28、audio_frame 0x30、ai_get_frame 0x78）。
- 編碼+送出：軟體 G.726LE（§1.4）→ fmt3 封包（§2）→ 既有 `ground_send(pkt, 200)`
  （port2 com-msg type 6，與 MSP relay 同路徑）。pts_ms = session 起始 `mono_ms32()`
  + samples_sent/8（樣本計數推進，單調、無漂移累積；不用 AI frame pts）。
  seq 逐包 +1、只送低 6 bit。log：capture on/off、首包與每 200 包計數。

### 1.4 `src/audio/g726_enc.h`（新檔，217 行，header-only）

- G.726 24kbps 編碼器：3bit/sample、8kHz mono、LSB-first 連續打包
  （512 samples → 192 bytes）。
- 狀態更新逐式鏡像地面 r58 解碼器（ITU-T G.726 §4.2 方程）；編碼以 8 個 code
  窮舉挑重建差最接近 (pcm14 − signal estimate) 者，再以解碼器更新推進共享狀態，
  保證編/解狀態同步。host 驗證：編碼→r58 解碼 SNR 31.4 dB。
- 純整數運算、無浮點（與 softfp ABI 相容，見 §3）；CPU 量級 8k×8 步/秒，可忽略。

### 1.5 相依上游既有 API（PR 前須對最新 kestrel-air 再確認簽名）

- `ground_send()`（ground/ground.h）、`model_lite_plus()`（unit/model.h）、
  `mono_ms32()`（common/clock.h）、`KA_PLATFORM_AR9311` 巨集。
- 驅動面零新增：fpvOS 天空端保留 stock kernel/rootfs/usrdata，stock 載入器在 fpvOS
  hook 前已無條件 insmod ot_aio/ai/ao/aenc/adec/acodec 六模組，/dev/ai、/dev/aenc、
  /dev/acodec、/dev/aio、/dev/ab 開機即存在（phase0 實機確認）。不需 AENC/AAC 硬體路徑。

## 2. 格式規格文件要點（建議獨立文件或 PR description 附錄）

### 2.1 啟用控制

- 地面→天空 sky cmd 43（0x2b）SET_AUDIO_SEND_EN，payload `[0]=chn(0), [1]=en(0/1)`。
- stock 行為：地面錄影且錄音開關 ON 時送 en=1、停止送 en=0；stock 天空端另有
  bb 連線 + 非 high-cpu-hog 閘門（patched kestrel-air 目前只有 cmd43 閘門，見 §5）。
- Lite（無麥克風）收到 cmd43 直接忽略；AR9311 平台 no-op。

### 2.2 音頻封包（天空→地面，port2 com-msg type 6）

8-byte header + payload，總長 200 bytes（fmt3）：

| byte | 值 |
|---|---|
| [0] | 6（com-msg type） |
| [1] | 0x10 |
| [2] | fmt：3 = G.726LE（本規格）；2 = AAC 8kHz mono（見 §4 定位） |
| [3] | seq & 0x3f，逐包遞增（stock 地面解析稱 chn/seq；實測為遞增序號） |
| [4..7] | pts_ms，uint32 LE（天空端時鐘毫秒；patched 版為 session 起始 mono + 樣本計數/8） |
| [8..199] | 192 bytes G.726LE，512 samples = 64ms @8kHz，約 15.6 包/秒 |

- 注意早期計畫文件寫 [4..6] pts 低 24bit + [7]=0，已被 r58 stock 地面程式解析
  （[4..7] pts_ms LE）推翻，文件以 32bit LE 為準。

### 2.3 fmt3 編碼參數（證據鏈要寫進文件）

- G.726 ADPCM 24kbps、3bit/sample、8kHz、mono、16bit PCM 輸入、**LSB-first** 連續打包
  （ffmpeg/FFmpeg `AV_CODEC_ID_ADPCM_G726LE` = 0x11023 慣例；MSB-first 的
  `AV_CODEC_ID_ADPCM_G726` = 0x1100b 是錯的，r42–r57 誤用解出全雜音）。
- 證據：stock 地面 `ar_ldy_gnd`（18.21.17，DWARF 未 strip）
  `audio_g726dec_init(8000, 24000)` → `avcodec_find_decoder(0x11023)`、
  bit_rate=24000、sample_rate=8000、channels=1；`Fxn_receive_audio_data` header 解析
  與上表一致、payload 自 offset 8 直餵 `fpv_audio_g726_soft_re_enc`。
- 實測：r57 原廠天空端＋STOCK 模式 port2 1090 包、fmt3=1090、fmt_other=0、
  aac_frames=516、offset 47ms；r58 只改 LSB-first 解包後聲音正確（實機確認）。
- host 向量：ffmpeg `adpcm_g726le` 24kbps 440Hz tone，LSB SNR +7.7dB vs MSB −20.1dB；
  回歸向量首位元組 0xdf = codes 7,3,3（地面 audio_record_test 已含）。
- 易混淆點：stock 碼中的 32000 是 AAC 落檔位元率（`addio_pcm2aac_init(8000, 32000)`），
  不是 G.726 位元率，不要誤寫成 32kbps/4bit。
- stock 格式列舉另有 `AUDIO_FORMAT_G726_8K_16BIT_24kbps_MONO`、MEDIA_G726_16K/24K/32K/40K、
  `AUDIO_FORMAT_AAC_8K_16BIT_16kbps_MONO`、`AUDIO_FORMAT_AAC_48K_16BIT_MONO`（列舉存在≠線上使用）。

### 2.4 地面落檔（規格文件交界，實作屬 kestrel-gnd PR）

- fmt3 解碼 PCM 8kHz → AAC-LC 8kHz mono 音軌（r57 起與 fmt2 同軌；r42 原為升頻 16k）；
  pts_ms 對影像 capture stamp 對齊首包 offset、靜音幀補 gap；DVR「錄音」開關預設 OFF，
  OFF 時單軌檔案不變；相簿匯出音軌透傳。vo-aacenc 0.1.3（Apache-2.0）vendored。
- 頻寬 24kbps+header 相對影像可忽略；與解析度/幀率無關，各 FPV 錄影模式都帶音軌。

## 3. ABI 注意（softfp）——PR 文件必寫，部署事故前例

- Lite+ 天空端 binary 必須 **softfp**：interpreter `/lib/ld-musl-arm.so.1`、
  `-mfloat-abi=softfp`（實測建置參數 arm-linux-musleabi sysroot、
  `-mcpu=cortex-a7 -mfpu=neon-vfpv4 -mfloat-abi=softfp`，ELF 屬性/NEEDED 與原版一致）。
- hard-float 版（interpreter `/lib/ld-musl-armhf.so.1`、VFP register arguments）裝置上
  無 loader、exec 不起來，影像與 USB 網路 gadget 一起起不來（deploy v1/v2 實測，
  cmd43 未啟用前就死，與音頻路徑無關；rollback v2 退回原版確認有畫面）。
- 現行 phase2 binary：124,972 bytes，SHA-256
  `6f3eb89d12c3eae9d538302a32d3126bbc3c33830ea53a6412ddc4ae4929a630`，
  `file` 驗證 ELF 32-bit ARM EABI5、interpreter `/lib/ld-musl-arm.so.1`、stripped。
- 防再犯（部署工具層，非 kestrel-air 本體）：deploy v3 起上傳 /tmp 先試跑 `--help`
  （走 loader＋全部 vendor libs BIND_NOW、不碰相機管線），TRIAL-RC=0 才原子替換。
- 對上游 PR 的含義：若上游 buildroot 工具鏈本身即 softfp（出貨 binary 即是），
  PR 內不需改建置設定；但 PR description 應註明此 ABI 約束，避免他人以 armhf
  工具鏈重編部署。g726_enc.h/audio.c 無浮點運算，不引入新的 ABI 需求。

## 4. fmt2 定位（文件寫法，勿重蹈早期結論）

- 早期計畫文件（audio-air-unit-implementation-plan.md，2026-12-14）依 stock 天空端
  反組譯（`uav_ar_audio_*` 走 MPI AENC、PT_AAC 0x25、AAC 16kbps、1024 samples/幀）
  結論「原廠實際送 AAC fmt2、不是 G.726」——**已被 r57/r58 實機推翻**：Lite+ 線上
  實際送 fmt3（1090/1090 包，fmt_other=0），phase1 文件已明載此修正。
- fmt2（AAC-LC 8kHz mono）目前證據僅：stock 地面 header fmt 欄位接受 2/3、
  格式列舉、stock 天空端 binary 內有 AAC 編碼路徑。**從未在線上抓到 fmt2 包**，
  可能是其他機型/舊路徑/未啟用分支；ADTS 有無亦未驗。
- 地面 r57/r58/r76 已含 fmt2 raw/ADTS 透傳進 8kHz 音軌（DSI 0x15 0x88、pts 對齊、
  靜音補 gap、首包 hex log），host 測試通過，但無實機 fmt2 流量驗證。
- 文件建議寫法：fmt3 為已驗證規格；fmt2 標 reserved/observed-in-stock-code-only，
  地面透傳為防禦性相容，不宣稱 Lite+ 會送。patched kestrel-air 只送 fmt3
  （刻意對齊 stock 線上行為，不送 AAC）。

## 5. 驗證狀態

### 已實機確認

- phase0：Lite+ fpvOS 模式 /dev/ai、/dev/aenc、/dev/acodec、/dev/aio、/dev/ab 節點存在、
  ot_* 音頻模組在機上；USB serial→網路模式自動切換 + SSH 通。
- phase1：AI ioctl shim 獨立擷取 10 秒 PCM/WAV 可辨識，RMS 242、peak 7758（2026-12-15）。
- r57（地面，STOCK 模式原廠天空端）：port2 1090 包全 fmt3、pts 對齊 offset 47ms，
  封包路徑/cmd43 啟用成立；聲音全雜音（MSB-first 解包錯誤）。
- **r58 雙模式確認**：(a) STOCK 模式原廠天空端 fmt3 改 LSB-first 後聲音正確；
  (b) Open8030 模式 patched kestrel-air（deploy v3 softfp）+ r58 眼鏡 DVR 錄音 ON，
  錄影有聲音且正確（2026-12-15）。rollback v2 還原原版亦實機驗證。
- host：g726 編→r58 解 SNR 31.4dB、512 samples=192B；地面 audio_record_test
  （G.726 向量、0xdf 解包序、fmt2 raw/ADTS 透傳、雙軌、空軌、斷電恢復、export）PASS。

### 候選/未明

- **r76（Rebase 後雙模式音頻接回）使用者確認「有聲音」，但模式未明**：未區分
  STOCK 原廠天空端 / Open8030 patched Lite+ 哪一（或兩）模式、未回 log 計數；
  r76 文件本身寫「候選未實機」，判讀步驟要求雙模式各錄一段，尚未收到對應回報。
  PR 文件引用 r76 時只能寫「Rebase 地面端已接回、使用者回報有聲音、雙模式逐項
  確認待補」，不能寫雙模式已確認（雙模式確認的是 r58 舊樹）。
- air-audio deploy v7（備份大小讀不到改警告）：host 測試 PASS，未實機；
  已部署成功的裝置不需重跑。web-flashable 音頻天空端韌體（dist/cx10-air-audio-webflash.zip，
  Lite+ only）未實機確認。
- 長錄影同步漂移（5 分鐘級）、弱訊號下音頻對影像影響、cmd43 反覆開關/斷線重連
  後 session 重啟、Lite 實機收到 cmd43 的 no-op 行為：均未實測記錄。

## 6. 缺口（送 PR 前要補/要決定）

### PR 形式缺口

1. 現有 `kestrel-air-audio.patch` 只含 commands.c hunk；audio.c/audio.h/g726_enc.h
   以散檔放在 `patches/kestrel-air-audio/audio/`，未做成可 `git apply` 的完整 patch
   （路徑應為 `src/audio/...`）。需在 kestrel-air checkout 內正式 commit 產出。
2. **Makefile 納入方式未驗證**：本機無 kestrel-air 原始碼樹（僅 fpvOS br-external
   package 定義，pin e075f6e8），無法確認其 Makefile 是否 wildcard 收 `src/**/*.c`；
   若是逐檔列舉，PR 需加 Makefile hunk 把 audio.c 納入（AR9311 後端也要能編 stub）。
3. 新檔無 SPDX/license header；上游 GPL-3.0+exception，送 PR 前補。
4. ioctl magic/結構出處未整理成註解文件：audio.c 只有常數表，逆向來源
   （stock ar_ldyhs_sky、phase1 REPORT）與每個 ioctl 語意應在檔頭或 PR description 交代，
   否則上游 review 難以接受一排 magic number。`SYS_GET_KERNEL_CFG` 結果目前讀了不用，
   `AI_GET_POOL_USER_CNT` 同理——保留 stock 鏡像或刪除需決定並註明。
5. 與最新上游的 rebase：patch 對 pin e075f6e8；送 PR 前對 kestrel-air 最新 main
   重做並編譯雙後端（hisilicon + AR9311 stub）。

### 程式面可被 review 挑的點（先自知）

6. 多數 ioctl 回傳未檢查（bind/enable/pool_id=-1/acodec 開檔失敗靜默續行）；
   set_dev_attr 與 get_frame 有檢查。失敗時 session 錯誤路徑每 1 秒重試 init/exit，
   SYS_AUDIO_EXIT 可能拆共用狀態（phase1 文件已註此風險，standalone 可接受、
   嵌入 kestrel-air 待評估）——重試上限/退避與 exit 安全性需交代。
7. stock 的 bb 連線 + high-cpu-hog 閘門未實作：目前只靠地面 cmd43；斷線時地面
   若未送 en=0，天空端持續擷取送包（ground_send 推測在未連線時丟棄）。是否補連線
   狀態閘門由上游決定，PR description 應明載此差異。
8. chn 參數忽略（stock 為 chn 欄位，地面送 0）；多聲道/多麥克風機型未考慮。
9. 型號閘門寫死 `model_lite_plus()`：其他 HiSilicon 機型（如 P1 等）有無麥克風未知，
   上游可能要求改成 model 能力表；目前證據只有 Lite+ 有、Lite 無。
10. pts 用 session mono 起點+樣本計數，不用 AI frame pts；地面以首包 offset 對齊，
    r58 實測 offset 47ms 合理，但長錄影漂移未驗（見 §5）。
11. 編碼器每 session reset 狀態，地面解碼器狀態跨 session/錄影的重置行為靠地面
    gap 填充邏輯，未在規格文件明寫——文件應註明 session 邊界狀態重置。
12. g726_enc.h header-only static 函式、窮舉編碼：可接受但上游可能要求拆 .c
    或附 host 測試向量（SNR 31.4dB 測試目前不在 patch 內，建議附最小 encode/decode
    向量測試，含 0xdf 首位元組檢查）。

### 文件面缺口

13. 格式規格尚無獨立文件：現散在 README 音頻節、r58/phase2 UPDATE、
    audio-*.md（且含已被推翻的 fmt2 結論與 [4..6] pts 舊寫法）。
    送 PR 時以 §2 為準新寫，舊計畫文件不要直接附上。
14. 地面端（kestrel-gnd）為另一 PR：cmd43 發送、port2 type6/port3 PS type2 入口、
    fmt3 解碼、fmt2 透傳、DVR AAC 音軌、vo-aacenc vendoring、選單開關。
    air PR 單獨合入無地面配合時不產生聲音（預設關、無害），PR description 應
    互相引用並說明合入順序不拘、功能需雙邊。
15. r76 雙模式逐項確認待補（§5）；若 PR 引 Rebase 地面端為驗證證據，先補測：
    STOCK 原廠天空端一段 + Open8030 patched Lite+ 一段，各附 log fmt3 計數。

## 7. 建議 PR 切分

- PR-C1（kestrel-air）：commands.c hunk + src/audio/{audio.c,audio.h,g726_enc.h}
  （+ Makefile hunk 如需）+ SPDX + ioctl 出處註解。標題方向：
  "audio: Lite+ microphone capture, stock fmt3 G.726LE send on cmd 43 (default off)"。
- PR-C2（文件，可併入 C1 description 或 fpvOS docs）：§2 格式規格 + §3 softfp 約束
  + §4 fmt2 定位。
- 地面端另案（非本包）：kestrel-gnd 音頻接收/DVR 音軌 PR，與 C1 交叉引用。
