# Lite+ (Hi3516CV610) AI PCM 採集 ioctl 逆向報告 — phase1

日期：2026-12-15。靜態逆向，未實機驗證（candidate）。目標：不依賴出貨 libss_mpi.so 子集（無 ss_mpi_ai_*），
直接 ioctl 錄 PCM（8 kHz / 16-bit / mono）。AENC/G.726 不在本報告範圍（原廠 AAC 前提已推翻，
實際 fmt3 G.726LE；phase1 只需 PCM）。

## 提取

- 來源映像：`../Ascent_H_Sky_18_21_17.img`（16,954,273 B，
  sha256 `63548ca86f1f94d29fee482a5e193756d4c8f9c3db45fbf52e74773ad5e27d3a`）
- 格式：ASW 容器（非 OTRA）。分區表在檔偏移 0x14、每筆 12 B（id/flags u32、NAND size u32、檔偏移 u32）：
  id4 rootfs UBI @0x3ab3a1、id5 usrdata UBI @0x78b3a1，各 NAND size 0xf00000。
  UBI：PEB 0x20000、VID +0x800、data +0x1000、LEB 0x1f000，vol0 依 LEB 序重組。
  UBIFS：node magic 0x06101831；data node payload +48、壓縮 0=stored/1=LZO/2=raw deflate（`zlib.decompress(p,-15)`）；
  dent node name +56。
- 提取器：`extract_sky.py`（需 venv python：`~/workspace/fpvOS-ascent-goggles/.venv/bin/python`，含 lzokay/capstone）
- 產物（本目錄）：`rootfs.ubifs`、`usrdata.ubifs`、`rootfs/`、`usrdata/`（各含 manifest.json）、
  `disasm/*.txt`（userspace）、`disasm-ko/*.txt`（kernel，llvm-objdump-23 -dr）、`disasm_arm.py`（Thumb 反組譯器）
- 主二進位：`usrdata/fpv/ar_ldyhs_sky`（2,486,456 B，
  sha256 `9ab04dfa421d5725a50906f11e8d15854ca42a0dd19ecd824e4da9796c901cdf`）
  ELF32 ARM EABI5、musl、stripped symtab 但 dynsym 4913 筆保留，含靜態連結的 MPI audio 符號。
  Thumb；`ss_mpi_*` 是 4-byte thunk 跳 `ot_mpi_*`。
- 對照 kernel 模組（usrdata/fpv/ko_cv610_20s/）：ot_ai.ko、ot_aio.ko、ot_acodec.ko、ot_sys.ko
  （ioctl 表在各自 .data 的 cmd/handler 配對，handler 名直接對應下表）。

## 證據符號（ar_ldyhs_sky，dynsym 位址，Thumb bit 已含）

| 符號 | 位址 |
|---|---|
| uav_ar_audio_init / enable / disable / read | 0x62cc5 / 0x62df9 / 0x62ee5 / 0x62fd9 |
| sample_comm_audio_start_ai | 0x629bd |
| sample_inner_codec_cfg_audio | 0x62a09（size 0x1b4） |
| sample_comm_audio_cfg_acodec | 0x62bbd |
| ss_mpi_audio_init thunk → ot_mpi_audio_init | 0xfe685 → 0x1117f5 |
| ot_mpi_audio_exit | 0x1118e5 |
| ss_mpi_ai_set_pub_attr thunk → ot_mpi_ai_set_pub_attr | 0xfe699 → 0x104265 |
| ot_mpi_ai_enable / disable | 0x1056c1 / 0x105845 |
| ot_mpi_ai_enable_chn / disable_chn | 0x105a25 / 0x105c55 |
| ot_mpi_ai_get_frame / release_frame | 0x10b45d / 0x10b6dd |
| mpi_ai_get_user_frame（direct get） | 0x104b88 |
| mpi_ai_chn_get_frm_proc（AIE pump thread） | 0x1051cd |
| ot_mpi_ab_get_pool_info | 0x112bad |
| ot_mpi_sys_mmap / munmap | 0x81a95 / 0x81c09 |

無名 helper（以字串辨識）：ai_check_open @0x1038a0、ai_get_ab_frame @0x103754、
ai_frame_get_ab_virt_addr @0x1036c4、/dev/sys check-open @0x111344、/dev/ab check-open @0x112acc、
/dev/aio check-open @0x1113a0（基本採集路徑未用）。

## ioctl 總表

所有裝置 `open(path, O_RDWR)`。錯誤碼慣例：MPI 回 `0xa0xx80xx` 類碼，ioctl handler 直接回該碼；
shim 請同時 log ioctl 回傳值與 errno。

### /dev/sys（magic 'Y'=0x59，ot_sys.ko）

| ioctl | 名稱 | 用途 |
|---|---|---|
| 0x5924 `_IO('Y',0x24)` | sys_ioctl_user_audio_init | audio_init 第一步（kernel：已初始化則 log 後回 0，否則 cmpi_init_modules_for_audio） |
| 0x5925 `_IO('Y',0x25)` | sys_ioctl_user_audio_exit | audio_exit |
| 0x8008590e `_IOR('Y',0x0e,8)` | sys_ioctl_get_kernel_cfg | 8 B zeroed struct，首 u32 存全域 0x2a4294；欄位意義未明，可照呼叫並 log、忽略值 |

### /dev/ab（magic 's'=0x73，ot_aio.ko）

| ioctl | 名稱 | 用途 |
|---|---|---|
| 0x7307 `_IO('s',7)` | ab_ioctl_init_pool | audio_init 內；kernel 冪等（已 init 回 0） |
| 0x7308 `_IO('s',8)` | ab_ioctl_exit_pool | audio_exit 內 |
| 0xc0287309 `_IOWR('s',9,0x28)` | ab_ioctl_get_pool_info | 見下方 struct |

AB pool info struct（0x28 B）：`+0x00 pool_id`（in）、`+0x18 size`（out）、`+0x20 phys`（out），其餘欄位未明、清零。
證據：ot_mpi_ab_get_pool_info 把 kernel struct +8 起 0x20 B 複製給呼叫端；
ot_mpi_ai_enable 用呼叫端 +0x10 當 size、+0x18 當 phys 呼叫 sys_mmap → kernel struct +0x18/+0x20。
kernel ab_get_pool_info（ot_aio.ko .text+0x158）寫入 +0x04/+0x08/+0x10/+0x14/+0x18/+0x1c/+0x20，與上一致。

### /dev/ai（magic 'Z'=0x5a，ot_ai.ko）

| ioctl | kernel handler | 用途 |
|---|---|---|
| 0x40045a00 `_IOW('Z',0,4)` | ai_ioctl_bind_channel_to_fd | open 後立刻綁 fd；arg=int 全域通道號 `dev*4+chn`（kernel .text+0x34c 存入 fd context，dev=bound>>2）。dev0/chn0 → 0 |
| 0x40285a01 `_IOW('Z',1,0x28)` | ai_ioctl_set_dev_attr | AI pub attr，見下 |
| 0x80285a02 `_IOR('Z',2,0x28)` | ai_ioctl_get_dev_attr | 讀回 attr（驗證用） |
| 0x5a03 `_IO('Z',3)` | ai_ioctl_enable_dev | enable dev |
| 0x5a04 `_IO('Z',4)` | ai_ioctl_disable_dev | disable dev |
| 0x80045a05 `_IOR('Z',5,4)` | ai_ioctl_get_pool_id | enable 後取 pool_id（int，init -1） |
| 0x80045a24 `_IOR('Z',0x24,4)` | ai_ioctl_get_pool_user_cnt | disable 前查 pool 使用者數 |
| 0x5a0c `_IO('Z',0x0c)` | ai_ioctl_enable_chn | enable chn |
| 0x5a0d `_IO('Z',0x0d)` | ai_ioctl_disable_chn | disable chn |
| 0xc0785a08 `_IOWR('Z',8,0x78)` | ai_ioctl_get_ai_frame | **direct get frame**（建議路徑） |
| 0x40705a09 `_IOW('Z',9,0x70)` | ai_ioctl_release_ai_frame | release frame |
| 0xc0705a20 `_IOWR('Z',0x20,0x70)` | ai_ioctl_put_aie_frame | AIE pump（fallback 才需要） |
| 0xc0785a21 `_IOWR('Z',0x21,0x78)` | ai_ioctl_get_aie_frame | AIE get（fallback） |

其餘表內 ioctl（track_mode/clk_dir/gain/chn_param/vqe/resample/save_file 等）phase1 不需。

重要 fd 語意：MPI fd 陣列以全域通道號索引（base 0x26dd9c）。set_pub_attr/enable 用 index dev=0，
enable_chn 用 index chn=0 → **dev0/chn0 是同一個 fd**，只 open/bind 一次。
disable_chn 會 close 該 fd；MPI 的 ai_disable 會再 ai_check_open 重開。raw shim 應 disable dev 後才 close，
或重開 bind 再 disable。

### /dev/acodec（magic 'A'=0x41，ot_acodec.ko）

sample_inner_codec_cfg_audio @0x62a08，參數 = AI attr 首欄 sample_rate：

| 順序 | ioctl | kernel handler | 值 |
|---|---|---|---|
| 1 | 0x4100 `_IO('A',0)` | acodec_soft_reset | 無 arg |
| 2 | 0xc0044101 `_IOWR('A',1,4)` | acodec_set_i2s1_fs | sample_rate code：8000→1（11025→2,12000→3,16000→4,22050→5,24000→6,32000→7,44100→8,48000→9,64000→10,96000→11） |
| 3 | 0xc0044102 `_IOWR('A',2,4)` | acodec_set_mixer | 2（userspace 字串 "select acodec input_mode failed"） |
| 4 | 0xc0044103 `_IOWR('A',3,4)` | acodec_set_input_vol | 30（"set acodec micin volume failed"） |

完成後 close fd。成功 log "set inner audio codec ok: sample_rate = %d.\n"。

### /dev/aio（magic 'S'=0x53）— 不需

0x40045300 set_mod_param / 0x80045301 get_mod_param / 0x80045302 get_vendor_id。
mpi_aio_init 只設 userspace flag，不 open /dev/aio；uav 採集路徑未呼叫 mod_param。

## 結構

### AI pub attr（0x28 B = 10×u32）

uav_ar_audio_init @0x62cc4 在 stack 清零 0x28 後填入（唯一呼叫路徑，xref 確認 start_ai 僅此一處呼叫）：

```
{8000, 1, 0, 0, 0, 5, 1024, 1, 1, 0}
```

| offset | 值 | 欄位（名稱慣例，值已驗證） |
|---|---|---|
| +0x00 | 8000 | sample_rate |
| +0x04 | 1 | bit_width（16-bit enum） |
| +0x08 | 0 | work_mode |
| +0x0c | 0 | sound_mode（mono） |
| +0x10 | 0 | expand_flag |
| +0x14 | 5 | frame_num |
| +0x18 | 1024 | point_num_per_frame |
| +0x1c | 1 | chn_cnt |
| +0x20 | 1 | clk_sel / clk_share（kernel proc 字串作 clk_share） |
| +0x24 | 0 | i2s_type（kernel ai_drv_set_dev_attr 驗證 ≤3） |

kernel 佐證：ai_set_dev_attr（ot_ai.ko .text+0x42b4）memcpy 0x28 到 dev ctx+0x10；
proc 字串含 sample_rate/bit_width/work_mode/expand_flag/frame_num/point_num/chn_cnt/clk_share/i2s_type。
dev 必須 0，否則 userspace 回 0xa0158001；attr NULL 回 0xa015800a。

注意：point_num=1024 @8kHz = 128 ms/frame，與天空端 fmt3 封包 512 samples/64 ms 不同 —
encoder 端如何切分未逆向，phase1 以實機 frame len 為準，不要預設 512。

### Audio frame（0x30 B）

```c
struct ot_audio_frame {          // 0x30
    uint32_t bit_width;          // +0x00
    uint32_t sound_mode;         // +0x04  0=mono 1=stereo（ai_get_ab_frame 以 ==1 決定迴圈數）
    void    *virt_addr[2];       // +0x08/+0x0c  userspace 由 phys 換算填入，kernel 回傳時未填
    uint32_t phys_addr[2];       // +0x10/+0x14  kernel 填
    uint64_t pts;                // +0x18（名稱慣例）
    uint32_t seq;                // +0x20（名稱慣例）
    uint32_t len;                // +0x24  VQE/resample 路徑以此為 frame 長度
    uint32_t pool_id[2];         // +0x28/+0x2c（名稱慣例）
};
```

virt 換算（ai_frame_get_ab_virt_addr @0x1036c4）：`virt = pool_virt + (phys - pool_phys)`。
所以 enable dev 後必須先 mmap AB pool，否則只有 phys。

AEC ref frame：user struct 0x38（內嵌 frame 0x30 + valid u32 @+0x30 + u32 @+0x34）；
kernel struct 預留 0x40：get struct 0x78 = frame 0x30 + aec 0x40 + timeout/pad 0x08，
**timeout (int32 ms) 在 +0x70**（kernel get 內部 .text+0x1a74 讀 struct+0x70，驗證 ≥-1）；
release/put struct 0x70 = frame 0x30 + aec 0x40，aec valid flag 在 +0x60。
不用 AEC 時整 struct 清零、只填 timeout。

## 兩條 get_frame 路徑

1. **Direct（建議）**：mpi_ai_get_user_frame @0x104b88 → ioctl 0xc0785a08。
   這是 VQE-bypass 模式與 AIE pump thread 本身用的路徑；
   kernel ai_ioctl_get_ai_frame（.text+0x1fe4）與 get_aie（.text+0x1f84）共用內部函式，
   只差 flag 0/1 選 queue，direct 是 kernel 正式支援路徑，不需先 enable VQE。
2. **AIE（原廠預設）**：ot_mpi_ai_get_frame 在 chn state+0x84==0 時走 AIE：
   enable_chn 建 thread mpi_ai_chn_get_frm_proc，迴圈 direct get → ioctl 0xc0705a20 put_aie；
   user get 用 0xc0785a21。原廠 AENC bind 消費端走這條。
   shim 若 direct get 實機失敗，fallback 是複製 pump thread + put/get AIE。
   **兩條不可同時跑同一 chn**（搶 frame）。

逾時/重試：milli_sec=-1 且回 0xa0158016 時原廠重試；有限逾時把該碼當 timeout 處理。
release：每 frame 必須以原 struct（phys/pool 欄位原樣）ioctl 0x40705a09 歸還，複製 PCM 後立刻 release。

## 原廠順序（uav_ar_audio_init/enable/disable）

init：audio_exit → audio_init（sys 0x5924、ab 0x7307、sys get_kernel_cfg）→ aenc_aac_init（phase1 略）
→ start_ai（set_pub_attr + ai_enable，含 pool mmap）→ cfg_acodec → start_aenc（略）→ **ai_disable**。
enable(chn)：ai_enable → ai_enable_chn → sys_bind AI(0x15)→AENC(0x17)（PCM shim 略 bind）。
disable(chn)：sys_unbind → ai_disable_chn → aenc_clr_chn_buf → ai_disable。

PCM shim 建議鏡像原廠狀態轉換：init 段做完 disable 一次，再 enable + enable_chn 進錄音迴圈；
若實機有問題再試精簡版（不 disable 直接 enable_chn）作對照。骨架見 `ai_pcm_shim.c`（未編譯/未實機驗證）。

## pool mmap

ot_mpi_sys_mmap @0x81a94：open `/dev/mmz_userdev`（flags 字面 0x101002，O_RDWR|O_SYNC 類，名稱未完全確認），
`mmap(NULL, align(size+(phys&0xfff)), PROT_READ|PROT_WRITE, MAP_SHARED, fd, phys&~0xfff)`，回傳 base+(phys&0xfff)。
出貨 `usrdata/fpv/air/lib/libss_mpi_sysmem.so` 有 ss_mpi_sys_mmap @0x2151 / munmap @0x2159，
shim 可連結/dlopen 它，或照上自實作（骨架採自實作，少依賴）。

## 不確定處

1. **未實機驗證**：全部靜態逆向。direct get 在 fpvOS 模式（kestrel-air 同時跑、無 stock sender）是否順利、
   與既有 sys/VB 初始化的交互，未驗證。
2. sys/ab init 共存：ab init_pool 與 sys user_audio_init kernel 側冪等（已 init 回 0），
   但 audio_exit（ab 0x7308 / sys 0x5925）可能拆掉其他使用者共用的 audio 模組狀態 —
   standalone 測試程序結束時照原廠做，嵌入 kestrel-air 時不要隨意 exit。
3. frame `len` 語意（bytes vs samples、per-channel vs total）與 1024 point_num 下的實際值：
   預期 mono 16-bit = 2048 B，但須實機 log 確認；shim 先 log 全部欄位並以 sanity cap 複製。
4. attr 欄位名 +0x08/+0x10/+0x20/+0x24 與 frame pts/seq/pool_id 名稱為慣例推定；值與 offset 已驗證。
5. AB pool info 其餘欄位、sys kernel cfg 8 B 欄位意義未明（照呼叫、log、忽略）。
6. chn 號：uav enable 的 chn 由呼叫端傳入，推定 0（AENC read 用 chn0）；shim 用 chn0。
7. AENC attr 首 word 0x17701 與計畫文件 AAC bitrate 說法不一致，AENC 路徑未逆向（out of scope）。
8. 程序異常結束未 cleanup 時 pool user count / AB 狀態可能殘留；測試工具務必走 cleanup 並 log 每步回傳。

## 首次實機測試 log 清單

每步 ioctl 回傳值+errno；pool_id/size/phys 與 pool info 全部 10 word；get_kernel_cfg 兩 word；
每 frame 的 bit_width/sound_mode/phys[0]/pts/seq/len/pool_id[0]/aec valid@+0x60；
PCM 前 64 B hex 與 RMS/peak（確認非靜音、非噪聲）；release 回傳；disable 前 pool_user_cnt。
