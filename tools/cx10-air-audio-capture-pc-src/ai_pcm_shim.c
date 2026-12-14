/* Lite+ Hi3516CV610 AI PCM capture shim skeleton (phase1).
 * Reverse-engineered from stock ar_ldyhs_sky + ot_ai/ot_aio/ot_acodec/ot_sys.ko.
 * See REPORT.md in this directory for evidence addresses and uncertainties.
 * NOT compiled / NOT hardware-verified yet: candidate for first on-unit test.
 * Build: ARM32 musl cross gcc, e.g. arm-linux-musleabi-gcc -O2 -o ai_pcm ai_pcm_shim.c
 * Usage: ./ai_pcm [seconds] [out.pcm]   (8 kHz s16le mono raw)
 */
#define _GNU_SOURCE
#include <errno.h>
#include <fcntl.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/ioctl.h>
#include <sys/mman.h>
#include <time.h>
#include <unistd.h>

/* /dev/sys 'Y', /dev/ab 's', /dev/ai 'Z', /dev/acodec 'A' */
#define SYS_AUDIO_INIT     0x5924u
#define SYS_AUDIO_EXIT     0x5925u
#define SYS_GET_KERNEL_CFG 0x8008590eu
#define AB_INIT_POOL       0x7307u
#define AB_EXIT_POOL       0x7308u
#define AB_GET_POOL_INFO   0xc0287309u
#define AI_BIND_CHN        0x40045a00u
#define AI_SET_DEV_ATTR    0x40285a01u
#define AI_GET_DEV_ATTR    0x80285a02u
#define AI_ENABLE_DEV      0x5a03u
#define AI_DISABLE_DEV     0x5a04u
#define AI_GET_POOL_ID     0x80045a05u
#define AI_GET_POOL_USER_CNT 0x80045a24u
#define AI_ENABLE_CHN      0x5a0cu
#define AI_DISABLE_CHN     0x5a0du
#define AI_GET_FRAME       0xc0785a08u /* direct; AIE variant 0xc0785a21 */
#define AI_RELEASE_FRAME   0x40705a09u
#define ACODEC_RESET       0x4100u
#define ACODEC_SET_FS      0xc0044101u
#define ACODEC_SET_MIXER   0xc0044102u
#define ACODEC_SET_IN_VOL  0xc0044103u

struct aio_attr { /* 0x28, values from uav_ar_audio_init @0x62cc4 */
    uint32_t sample_rate, bit_width, work_mode, sound_mode, expand_flag;
    uint32_t frame_num, point_num_per_frame, chn_cnt, clk_sel, i2s_type;
};
struct audio_frame { /* 0x30 */
    uint32_t bit_width;    /* +0x00 */
    uint32_t sound_mode;   /* +0x04 0=mono 1=stereo */
    void *virt_addr[2];    /* +0x08 userspace-filled */
    uint32_t phys_addr[2]; /* +0x10 kernel-filled */
    uint64_t pts;          /* +0x18 */
    uint32_t seq;          /* +0x20 */
    uint32_t len;          /* +0x24 */
    uint32_t pool_id[2];   /* +0x28 */
};
struct ai_get_frame {      /* 0x78 */
    struct audio_frame frm;   /* +0x00 */
    uint8_t aec[0x40];        /* +0x30, valid flag at +0x60, zero if unused */
    int32_t milli_sec;        /* +0x70 */
    uint32_t pad;             /* +0x74 */
};
struct ai_release_frame {  /* 0x70 */
    struct audio_frame frm;
    uint8_t aec[0x40];
};
_Static_assert(sizeof(struct aio_attr) == 0x28, "aio_attr");
_Static_assert(sizeof(struct audio_frame) == 0x30, "audio_frame");
_Static_assert(sizeof(struct ai_get_frame) == 0x78, "ai_get_frame");
_Static_assert(sizeof(struct ai_release_frame) == 0x70, "ai_release_frame");

static int xioctl(int fd, unsigned long req, void *arg, const char *what)
{
    int r = ioctl(fd, req, arg);
    printf("%s ioctl 0x%lx -> %d errno=%d\n", what, req, r, r ? errno : 0);
    fflush(stdout);
    return r;
}

static void *mmz_mmap(uint32_t phys, uint32_t size, uint32_t *map_len)
{
    /* mirrors ot_mpi_sys_mmap @0x81a94 */
    static int fd = -1;
    if (fd < 0) fd = open("/dev/mmz_userdev", 0x101002);
    if (fd < 0) { perror("open /dev/mmz_userdev"); return NULL; }
    uint32_t off = phys & 0xfff, len = (size + off + 0xfff) & ~0xfffu;
    void *base = mmap(NULL, len, PROT_READ | PROT_WRITE, MAP_SHARED, fd, phys & ~0xfffu);
    if (base == MAP_FAILED) { perror("mmap mmz"); return NULL; }
    *map_len = len;
    return (uint8_t *)base + off;
}

int main(int argc, char **argv)
{
    int seconds = argc > 1 ? atoi(argv[1]) : 5;
    const char *outpath = argc > 2 ? argv[2] : "ai.pcm";
    FILE *out = fopen(outpath, "wb");
    if (!out) { perror("fopen out"); return 1; }

    int sysfd = open("/dev/sys", O_RDWR);
    int abfd = open("/dev/ab", O_RDWR);
    int aifd = open("/dev/ai", O_RDWR);
    printf("fds sys=%d ab=%d ai=%d errno=%d\n", sysfd, abfd, aifd, errno);
    if (sysfd < 0 || abfd < 0 || aifd < 0) return 1;

    /* ss_mpi_audio_init order: ab init, sys audio init, get kernel cfg */
    xioctl(abfd, AB_INIT_POOL, NULL, "ab_init_pool");
    xioctl(sysfd, SYS_AUDIO_INIT, NULL, "sys_audio_init");
    uint32_t kcfg[2] = {0, 0};
    xioctl(sysfd, SYS_GET_KERNEL_CFG, kcfg, "sys_get_kernel_cfg");
    printf("kernel_cfg = %u %u\n", kcfg[0], kcfg[1]);

    int gchn = 0; /* dev0*4+chn0; same fd serves dev and chn0 */
    xioctl(aifd, AI_BIND_CHN, &gchn, "ai_bind_chn");

    struct aio_attr attr = {8000, 1, 0, 0, 0, 5, 1024, 1, 1, 0};
    xioctl(aifd, AI_SET_DEV_ATTR, &attr, "ai_set_dev_attr");
    struct aio_attr rb = {0};
    if (xioctl(aifd, AI_GET_DEV_ATTR, &rb, "ai_get_dev_attr") == 0)
        printf("attr rb: %u %u %u %u %u %u %u %u %u %u\n", rb.sample_rate,
               rb.bit_width, rb.work_mode, rb.sound_mode, rb.expand_flag,
               rb.frame_num, rb.point_num_per_frame, rb.chn_cnt, rb.clk_sel,
               rb.i2s_type);

    /* ai_enable: enable dev, get pool id, mmap AB pool */
    void *pool_virt = NULL; uint32_t pool_phys = 0, pool_size = 0, map_len = 0;
    int pool_id = -1;
    xioctl(aifd, AI_ENABLE_DEV, NULL, "ai_enable_dev");
    xioctl(aifd, AI_GET_POOL_ID, &pool_id, "ai_get_pool_id");
    uint32_t pinfo[10] = {0};
    pinfo[0] = (uint32_t)pool_id;
    xioctl(abfd, AB_GET_POOL_INFO, pinfo, "ab_get_pool_info");
    printf("pool_id=%d pinfo:", pool_id);
    for (int i = 0; i < 10; i++) printf(" %u", pinfo[i]);
    printf("\n");
    pool_size = pinfo[6]; /* +0x18 */
    pool_phys = pinfo[8]; /* +0x20 */
    pool_virt = mmz_mmap(pool_phys, pool_size, &map_len);
    printf("pool phys=0x%x size=%u virt=%p\n", pool_phys, pool_size, pool_virt);
    if (!pool_virt) return 1;

    /* acodec cfg (sample_inner_codec_cfg_audio, 8000 Hz) */
    int acfd = open("/dev/acodec", O_RDWR);
    if (acfd >= 0) {
        int v;
        xioctl(acfd, ACODEC_RESET, NULL, "acodec_reset");
        v = 1;  xioctl(acfd, ACODEC_SET_FS, &v, "acodec_set_i2s1_fs(8000)");
        v = 2;  xioctl(acfd, ACODEC_SET_MIXER, &v, "acodec_set_mixer/input_mode");
        v = 30; xioctl(acfd, ACODEC_SET_IN_VOL, &v, "acodec_set_input_vol");
        close(acfd);
    } else perror("open /dev/acodec");

    /* original uav init disables AI here, enable path re-enables + enable_chn.
     * Mirror it: disable, re-enable, enable chn. Pool mapping is kept. */
    xioctl(aifd, AI_DISABLE_DEV, NULL, "ai_disable_dev(init)");
    xioctl(aifd, AI_ENABLE_DEV, NULL, "ai_enable_dev(enable)");
    xioctl(aifd, AI_ENABLE_CHN, NULL, "ai_enable_chn");

    struct timespec t0, now;
    clock_gettime(CLOCK_MONOTONIC, &t0);
    long frames = 0, bytes = 0;
    for (;;) {
        clock_gettime(CLOCK_MONOTONIC, &now);
        if (now.tv_sec - t0.tv_sec >= seconds) break;
        struct ai_get_frame g;
        memset(&g, 0, sizeof(g));
        g.milli_sec = 1000;
        int r = ioctl(aifd, AI_GET_FRAME, &g);
        if (r != 0) {
            printf("get_frame -> %d errno=%d (0xa0158016=timeout class)\n", r, errno);
            if (r == (int)0xa0158016 || errno == ETIMEDOUT || errno == EAGAIN)
                continue;
            break;
        }
        struct audio_frame *f = &g.frm;
        printf("frame %ld bw=%u sm=%u phys=0x%x pts=%llu seq=%u len=%u pool=%u aec_valid=%u\n",
               frames, f->bit_width, f->sound_mode, f->phys_addr[0],
               (unsigned long long)f->pts, f->seq, f->len, f->pool_id[0],
               *(uint32_t *)(g.aec + 0x30));
        uint32_t len = f->len;
        if (f->phys_addr[0] >= pool_phys &&
            f->phys_addr[0] + len <= pool_phys + pool_size && len <= 65536) {
            uint8_t *virt = (uint8_t *)pool_virt + (f->phys_addr[0] - pool_phys);
            fwrite(virt, 1, len, out);
            bytes += len;
        } else {
            printf("  !! phys/len outside pool, not copied\n");
        }
        struct ai_release_frame rel;
        memset(&rel, 0, sizeof(rel));
        rel.frm = *f;
        int rr = ioctl(aifd, AI_RELEASE_FRAME, &rel);
        if (rr != 0) printf("release_frame -> %d errno=%d\n", rr, errno);
        frames++;
    }
    printf("done frames=%ld bytes=%ld -> %s\n", frames, bytes, outpath);
    fclose(out);

    /* cleanup, original disable order (no AENC/bind here) */
    xioctl(aifd, AI_DISABLE_CHN, NULL, "ai_disable_chn");
    uint32_t user_cnt = 0;
    xioctl(aifd, AI_GET_POOL_USER_CNT, &user_cnt, "ai_get_pool_user_cnt");
    printf("pool_user_cnt=%u\n", user_cnt);
    xioctl(aifd, AI_DISABLE_DEV, NULL, "ai_disable_dev");
    if (pool_virt) munmap((uint8_t *)pool_virt - (pool_phys & 0xfff), map_len);
    close(aifd);
    xioctl(abfd, AB_EXIT_POOL, NULL, "ab_exit_pool");
    close(abfd);
    xioctl(sysfd, SYS_AUDIO_EXIT, NULL, "sys_audio_exit");
    close(sysfd);
    return 0;
}
