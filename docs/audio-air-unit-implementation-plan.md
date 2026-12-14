# fpvOS 天空端（Lite+）音訊新建實作計畫（2026-12-14）

只分析、未改版。證據來源：fpvOS 天空端映像 `analysis/ascent-air/Ascent_H_Sky_18_21_17.img`
（ASW 封裝，UBIFS usrdata 分區提取：原廠 `ar_ldyhs_sky`、`ko_cv610_20s/`、
fpvOS `air/lib/libss_mpi.so`）、lou-base r42 地面端原始碼與
`UPDATE-2026-12-14-lou-base-r42.md`、`audio-record-feasibility.md`。

## 結論先講

- **比先前評估樂觀**：kernel 驅動不用新建。fpvOS 天空端保留原廠
  kernel/rootfs/usrdata，開機原廠載入器在 fpvOS hook 之前就無條件
  insmod 音訊模組；麥克風、acodec、AI、AENC 硬體路徑在 fpvOS 模式下
  已經就緒，缺的只有 userspace。
- **原廠實際送的是 AAC，不是 G.726**（反組譯證實，見下）。這修正
  r42 的前提：Lite+ 走 port2、fmt=2（AAC 8kHz mono 16kbps），
  r42 目前對 fmt2 只計數丟棄——r42 實機測試預期 log 會是
  `fmt_other` 在漲、`fmt3=0`，那不是失敗，是判讀分支命中。
  地面端要補 fmt2 處理（解碼或透傳），天空端新建則照原廠格式送，
  兩邊在同一格式上對接。
- **真正缺口只有一件**：出貨的 `libss_mpi.so` 是子集，無任何
  `ss_mpi_ai_*`/`ss_mpi_aenc_*`/`ss_mpi_audio_*` 符號（988 個 dynsym
  只有 venc/vi/vpss/sys/vb/rgn/vgs/log）。原廠 sky app 是把完整 MPI
  靜態連結進去的，機上沒有完整版 MPI 共享庫可借。
- 成功可能性：**中高**（原評估低～中）。分階段如下，每階段有停損。

## 已查證事實

### 1. 驅動與開機路徑（fpvOS 模式下已載入）

- 天空端映像 usrdata 含完整原廠模組集 `ko_cv610_20s/`，含
  `ot_aio.ko`、`ot_ai.ko`、`ot_ao.ko`、`ot_aenc.ko`、`ot_adec.ko`、
  `ot_acodec.ko`。
- 原廠 `fpv_run_cx482.sh`（Lite 482 與 Lite+ 472 共用）在 fpvOS hook
  之前執行 `fpv_load3516cv610_20s_debug -i`，其 `insert_ko()` 無條件
  呼叫 `insert_audio()` insmod 上列六個模組。fpvOS `air/start.sh` 接手
  時 `/dev/ai`、`/dev/aenc`、`/dev/acodec`、`/dev/aio` 應已存在
  （待實機 `ls /dev` 確認，階段 0）。
- DTS `aiao@17c00000`（reg-names `aiao`/`acodec`）是原廠節點，
  `sys_config.ko board=fpv405_qfn` 做 pinmux；kernel
  `CONFIG_SOUND=y`/`CONFIG_SND=y` 無 ALSA codec 驅動不影響——
  HiSilicon MPI 音訊走自家 char device，不走 ALSA。
- `ss_mpi_sys_bind/unbind` 在出貨的 `libss_mpi_sysbind.so` 裡有，
  AI→AENC 綁定這一步不用新建。

### 2. 原廠天空端採集路徑（ar_ldyhs_sky 反組譯）

`fpv_audio_send_init` 開傳送執行緒；`uav_ar_audio_init/enable/disable/read`
是完整參考實作，參數如下（照抄即可，不必猜）：

- `uav_ar_audio_init`：
  - `ss_mpi_audio_exit()` 後 `ss_mpi_audio_init()`；
    `ss_mpi_aenc_aac_init()`（註冊 AAC 編碼器，FDK-AAC 靜態連結）。
  - AI pub attr：sample_rate **8000**、bit_width 1（16bit）、
    sound_mode 0（mono）、frame/point 欄位值 5 與 **1024**、
    chn_cnt 1、clk_sel 1（欄位對應依 HiSilicon aio_attr 慣例，
    原始值序列 `8000,1,0,0,0,5,1024,1,1,0` 已記錄，實作時以
    SDK header 結構為準逐欄填）。
  - `sample_comm_audio_start_ai(dev=0, attr)`：
    `ss_mpi_ai_set_pub_attr` + `ss_mpi_ai_enable`。
  - `sample_comm_audio_cfg_acodec` → `sample_inner_codec_cfg_audio(8000)`：
    開 `/dev/acodec`，ioctl 設 sample rate（8000→code 1）、
    **input_mode=2**、**micin volume=30**（0x1e）。
  - `sample_comm_audio_start_aenc(chn_cnt=1, attr, type=0x25=PT_AAC)`：
    AAC attr bitrate **16000**、sample_rate 8000、sound_mode mono、
    其餘欄位值 1/1（type/trans 類）。
  - 最後 `ss_mpi_ai_disable(0)`——init 完先關，enable 時才開。
- `uav_ar_audio_enable(chn)`：`ss_mpi_ai_enable(0)` +
  `ss_mpi_ai_enable_chn(0, chn)` + `ss_mpi_sys_bind`
  （src mod 0x15=AI、dst mod 0x17=AENC，dev/chn 對應填）。
  disable 對稱 unbind + disable chn/dev。
- `uav_ar_audio_read(buf, timeout)`：
  `ss_mpi_aenc_get_stream(0, &stream, timeout)`，複製
  len/pts/seq 與 payload 後 `ss_mpi_aenc_release_stream`。
  傳送執行緒 timeout=300ms、buffer 上限 2040 bytes。
- 傳送執行緒閘門：bb 已連線 + cmd43 設的 audio-en 旗標
  （gctx+0x16c）+ 非 high-cpu-hog 才 enable 並送；斷線/旗標關
  就 disable。cmd43 handler 印
  `rcv msg SG_MSG_ID_SET_AUDIO_SEND_EN, chn=%d, en=%d`。
  （prj_type=8 是中繼機型走 com_event_fifo，與 Lite+ 無關。）

### 3. 封包格式（原廠送出端證實）

走 `do_bb_send_msg_by_sub_chn0(buf, len+8)`，即 **port2 com-msg
type 6**（r42 地面端入口 A），不是 port3 PS。8-byte header：

| byte | 值 |
|---|---|
| [0] | 6（com-msg type） |
| [1] | 0x10 |
| [2] | **2 = AAC 8kHz mono**（不是 3/G.726） |
| [3] | seq & 0x3f，逐包遞增 |
| [4..6] | pts_ms 低 24 bit LE（AENC stream pts µs / 1000） |
| [7] | 0 |

payload 是一幀 AAC（1024 samples @8kHz = 128ms，16kbps 約
256 bytes/包、約 7.8 包/秒）。有無 ADTS header 待抓包確認
（FDK-AAC 經 MPI AENC 通常出 raw AAC 或 ADTS，階段 2 判讀）。
G.726 編解碼符號在原廠 binary 裡存在但這條路徑沒用——
fmt3 可能是其他機型/舊路徑，Lite+ 以 fmt2 為準。

### 4. 地面端現況（r42）

- 入口 A（port2 type6）解析與 8-byte header 解析已實作，
  `data[1]==0x10` 檢查、seq/pts_ms 取值與原廠格式一致。
- fmt3 走 G.726 解碼→升頻→AAC 16k 落檔；**fmt2 只計數丟棄**。
  補法二選一（階段 3）：
  a. 解碼再編：AAC 8k 解 PCM → 既有 16k AAC 編碼管線。
     需 AAC 解碼器（vo-aacdec/faad 類，授權與體積評估）。
  b. 透傳：AAC 幀直接 mux 進 MP4。8kHz AAC-LC 部分播放器不收
     （r42 選 16k 的理由），且 pts/幀長要對齊；工程最小，
     相容性最差。建議 a，b 當快速驗證。
- 同步邏輯（首包 pts 對首幀 capture stamp）對 fmt2 同樣適用。

## 缺口與取得管道（userspace MPI 音訊）

三條路，依優先序：

1. **取得完整版 HI3516CV610 SDK 的 libss_mpi.so**（含 ai/aenc/audio）。
   出貨子集來自 gehee gist archive（`hi3516cv610-sdk.mk`，
   HI3516CV610_MPP_V1.0.2.0 B051）；完整 SDK 同版本應含音訊符號。
   問 gehee 能否擴充 archive（他手上有 SDK），或 OpenIPC CV610
   支援（waybeam 已實作 inner ACODEC→AI 音訊，證明 SDK header/lib
   在社群可得）。注意授權：MPI 庫 PROPRIETARY、REDISTRIBUTE=NO，
   沿用現有 archive 模式，不進公開 repo。
2. **自寫最小 MPI-audio shim**：只實作需要的十餘個函式
   （audio_init/exit、aenc_aac_init、ai_set_pub_attr、ai_enable/
   disable、ai_enable_chn/disable_chn、acodec cfg ioctl、
   aenc_create_chn/destroy、aenc_get_stream/release_stream），
   直接 ioctl `/dev/ai`、`/dev/aenc`、`/dev/acodec`。
   ioctl 號與結構從原廠 binary 靜態 MPI 程式碼逆向
   （`mpi_ai_*`、`mpi_aenc_*` 符號都在）。工程量中，
   但完全自主、無授權問題；AAC 編碼改用軟體編碼器
   （AI 幀 PCM 出來自己編，跳過 AENC）可再砍一半——
   即只逆 AI 採集，編碼用 vo-aacenc 8k/16k。
3. 從原廠 binary 抽靜態物件重連結：不可行/不乾淨，不考慮。

建議先走 1（問 gehee / 查 OpenIPC CV610 SDK 來源），
卡住再走 2 的「AI 採集 shim + 軟體 AAC」變體。

## 分階段計畫（每階段驗證與停損）

### 階段 0：實機唯讀確認（半天內，零風險）
- Lite+ fpvOS 模式 SSH：`ls /dev/ai /dev/aenc /dev/acodec`、
  `lsmod | grep ot_a`、dmesg 音訊相關行。
- 驗證：六模組已載入、device node 存在。
- 停損：模組沒載入 → 查載入器在 fpvOS 映像是否被改；
  仍可由 start.sh 補 insmod（模組在機上），不算死路。

### 階段 1：採集打通（天空端獨立驗證，不碰鏈路）
- 取得 MPI 音訊庫（管道 1）或寫 AI shim（管道 2）；
  小程式照原廠參數 init/enable，讀 AENC stream 或 AI PCM，
  存檔回 PC 驗證聽得到、取樣率/聲道正確、無爆音。
- 驗證：對麥克風說話/敲擊，錄到可辨識聲音；CPU 佔用可忽略。
- 停損：MPI 庫取得失敗且 shim ioctl 逆向超過預估 →
  停在這裡回報，不硬撐。麥克風無聲 → 查 input_mode/volume/
  pinmux（sys_config board 參數），對照原廠模式同機錄音排除硬體。

### 階段 2：封包送出（kestrel-air 接 cmd43）
- cmd43 handler 從空殼改為設旗標；傳送執行緒照原廠閘門
  （連線 + 旗標 + 非高負載）enable/read/打包，
  header 逐 byte 照上表，經既有 sky com-msg 送出路徑送 type 6。
  確認 kestrel-air/ar-libre 有通用 com-msg 送出 API
  （MSP relay 0x02 同路徑，type 改 6）；沒有就補。
- 驗證：地面 r42 log `port2_pkts` 增長、header hex
  `06 10 02 ..`、包長約 264、節奏約 7.8/s；ADTS 有無在此判讀。
- 停損：送出路徑不通（arlink port2 限制）→ 評估改走
  video side-channel（地面入口 B 已有解析骨架）。

### 階段 3：地面 fmt2 落檔（r43 候選）
- fmt2 解碼→PCM→既有 16k AAC 管線（或先透傳驗證再換解碼）。
- 驗證：fpvOS 天空端 + Open8030 + 錄音開，錄 30 秒，
  音軌存在、同步誤差 <0.5s、匯出不丟音軌。
- 同步注意：pts_ms 是天空端 AENC 時鐘，與影像 capture stamp
  同源（同一台天空端），offset 應穩定；漂移沿用 r42 策略不校正，
  實測長錄影（5 分鐘）看漂移量再決定。

### 階段 4：收尾
- 開關預設關、關閉時零行為變化（不 enable AI、不送封包）；
  Lite（無麥克風，IMU 版）cmd43 直接忽略不報錯；
  中英文件、README、UPDATE 原因/解法；上游 PR 準備
  （kestrel-air 新功能 + kestrel-gnd fmt2，拆兩個 PR）。

## 風險

- MPI 庫版本必須與機上 ot_*.ko 同 SDK build（B051），
  版本不符 ioctl 結構可能對不上——管道 1 取得時先驗
  `ss_mpi_audio_init` 回傳與 ai_enable 行為。
- AI/AENC 是 kernel 狀態，kestrel-air 崩潰重啟路徑
  （run-kestrel-air.sh 重開機策略）下音訊物件殘留：
  init 前先 exit 清理（原廠就是這樣做）。
- 64MB RAM 天空端：AAC 軟編（若走 shim 變體）8k mono 負載小；
  MPI AENC 硬體路徑更省。傳送執行緒 buffer 2KB 級，可忽略。
- 頻寬 16kbps + header，相對影像可忽略；原廠 high-cpu-hog
  閘門要保留，避免弱訊號時音訊擠影像。

## 成功可能性

- 階段 0–1：高（驅動已就緒，參數全知，唯一變數是 MPI 庫取得）。
- 階段 2：高（格式與閘門全知，送出路徑有現成同類訊息）。
- 階段 3：中高（AAC 解碼器選型與同步實測）。
- 整體：**中高**。最可能的卡點是完整 MPI 庫的取得/授權，
  次之 AAC 解碼器授權；兩者都有 shim/軟體編碼備案。
