/* CX10 USB gallery mass-storage responder (r111 candidate:
 * Dot 22:02 offline FAT contrast on the same 223 files:
 * r110 image failed only Gallery/.. cluster=2 (parent is
 * root, Microsoft FAT spec wants 0); r111 stores 0 and the
 * image passes, differing in exactly one byte. Pad 5 cause
 * still unproven. Identity PID 0x0115 / CX10-GALLERY-R111 /
 * bcdDevice 0x0111 (valid BCD). r110 candidate:
 * r108 hardware (user 2026-12-17 21:34 Taipei): replug fixed,
 * Xiaomi Pad 5 still shows no disk. MBR was not (the only)
 * cause. Next Android-specific variable: cluster geometry.
 * r103-r108 used 128 sectors/cluster (64 KiB, the FAT32 max,
 * chosen to keep the FAT small); Windows/iOS tolerate it, but
 * Android vold runs fsck_msdos -p -f then kernel vfat +
 * FUSE, a stricter path than either. r109 uses the
 * conventional 16 sectors/cluster (8 KiB, standard mkfs.vfat
 * geometry for this size) and logs the first 200 CBWs (all
 * ops, READ LBA) so a Pad attempt log distinguishes not
 * enumerated / MBR not read / partition not read / read but
 * not mounted (Dot 21:28: do not blind-change partition
 * format again). Identity PID 0x0114 / CX10-GALLERY-R110 /
 * bcdDevice 0x0110 (valid BCD). Candidate, not hardware-
 * confirmed; fall back r108 (replug fixed) / r107 / r102.
 * r108 candidate:
 * r107 hardware (user 2026-12-17 21:21 Taipei): iPhone and
 * Windows both normal, Xiaomi Pad 5 (21051182G, Android 13)
 * showed no disk. r107's virtual volume was a superfloppy --
 * FAT32 boot sector at LBA 0, hidden sectors 0, no partition
 * table. Windows/iOS mount that; Android vold builds public
 * volumes from the partition table (sgdisk scan, MBR types
 * 0x06/0x0B/0x0C/0x0E), and an unpartitioned disk only gets a
 * blkid whole-disk fallback that vendor vold may not take.
 * r108 presents a standard USB-stick layout instead: MBR at
 * LBA 0, partition 1 type 0x0C (W95 FAT32 LBA) starting at
 * sector 2048 (1 MiB aligned, like vold partitionPublic),
 * FAT32 volume shifted by that offset, BPB hidden sectors
 * 2048, READ CAPACITY / FORMAT CAPACITIES report the whole
 * disk. Windows/iOS accept MBR equally. READ CBW log now
 * carries LBA for the first 60 READs so an Android log shows
 * whether it read the MBR / partition boot sector / FAT.
 * Identity PID 0x0112 / CX10-GALLERY-R108 / bcdDevice 0x0108
 * (valid BCD). Also r108 replug fix (user 21:25: r107 replug
 * to Windows/iPhone no longer recognised): DISABLE/UNBIND
 * queue UNIT ATTENTION (06/28/00 medium may have changed)
 * for the next non-INQUIRY command after re-enable, so the
 * host re-probes capacity/medium instead of trusting the
 * stale session; gadget re-enumeration watcher is in the
 * switch script. Candidate, not hardware-confirmed; fall back
 * r107 (iPhone/Windows confirmed) / r102 / r90 / r67.
 * r107 candidate:
 * r106 log 2026-12-17 20:53: ep0 thread worked -- GetMaxLUN
 * write=1, INQUIRY x2 OK -- then Windows sent READ FORMAT
 * CAPACITIES (0x23, xfer=252), we answered unsupported/invalid
 * opcode status=1, host never sent REQUEST SENSE / READ
 * CAPACITY / READ, no disk/volume, Explorer no device; MTP got
 * only the 4 driver-probe ops (1002/1001/9801/1014), shell
 * never opened storage. r107 implements 0x23 exactly like
 * Linux f_mass_storage do_read_format_capacities. Dot 20:52:
 * pthread_create failure must not still write ready, and the
 * sense triple needs real synchronisation (mutex), not
 * volatile. r106 candidate:
 * r105 log 2026-12-17 20:46: Windows enumerated MI_01 USBSTOR
 * status=OK, this daemon drained BIND/ENABLE promptly, yet no
 * GetMaxLUN SETUP and no CBW ever arrived and no disk/volume
 * appeared; the MTP side logged zero ops with ep0 undrained
 * (see MTP header). Dot 20:45: O_NONBLOCK does not guarantee
 * FunctionFS synchronous reads never wait in-kernel; ep0 needs
 * independent handling. r106: dedicated ep0 thread in both
 * daemons, bulk loops never touch ep0. r105 candidate.
 * r105: r104 enumerated on Windows (MI_00 WPD + MI_01 USBSTOR
 * both status=OK) yet Explorer showed no device (user 20:39,
 * test log 20:37). Daemon evidence: MTP got only 4 driver-probe
 * ops (no storage enumeration) and the MSC daemon logged NO ep0
 * event during ON -- ENABLE and the GetMaxLUN SETUP were only
 * drained after switch OFF, and the GetMaxLUN reply write=-1
 * (host already gone). So the MSC serve loop was stuck in the
 * blocking 31-byte CBW read_all (bulk OUT poll reporting
 * readable before/without a CBW) and never serviced ep0:
 * GetMaxLUN went unanswered, USBSTOR never started SCSI, no
 * disk. r105 assembles the CBW non-blocking across poll
 * iterations, drains ALL queued ep0 events before bulk, logs
 * every non-READ CBW (READ sampled) and ep0 reply errno.
 *
 * r104: r103 auto-OFF, FAIL_STEP=msc-daemon-ready (user photo +
 * test log 2026-12-17 20:32 Taipei). Root cause: write_descriptors
 * wrote header/FS/HS in three write() calls; FunctionFS parses
 * the descriptors from ONE ep0 write (the MTP daemon writes a
 * single buffer), so the MSC daemon exited before ready and
 * start() rolled back. r104 writes one buffer. Also Dot 20:18:
 * short/error pread no longer silently zero-fills (SCSI medium
 * error), and scan fstats the opened fd.
 *
 * Why: iPhone/iPad Files cannot speak MTP (no MTP host in iOS),
 * but it mounts USB mass-storage volumes (FAT32/exFAT). The
 * lou-base kernel has no mass-storage gadget function
 * (modules.builtin lists usb_f_acm/ncm/fs only), and exporting
 * the SD block device would expose the whole card, which the
 * user explicitly ruled out ("USB only reads the gallery
 * folder"). So, like the MTP daemon, this speaks FunctionFS in
 * userspace: USB Bulk-Only Transport + a small SCSI command set
 * serving a VIRTUAL read-only FAT32 volume generated on the fly.
 * The volume contains one folder, Gallery, holding only the
 * whitelisted recordings (.mp4/.h265/.telemetry.jsonl, regular
 * non-symlink files directly in the gallery folder). File data
 * sectors are pread() from the real files; nothing else on the
 * card is addressable. Writes are refused three ways: MODE
 * SENSE reports write-protect, WRITE commands are drained and
 * failed with DATA PROTECT sense, and there is no code path
 * that opens a gallery file for writing.
 *
 * Snapshot semantics: the file list and sizes are frozen when
 * the daemon starts (USB gallery switched ON). A recording in
 * progress keeps its size at switch-on; switch OFF/ON to
 * refresh. FAT32 caps files below 4 GiB; larger recordings are
 * omitted here (still visible over MTP) and logged.
 *
 * Host test: build with -DHOST_TEST; serves BOT over a
 * socketpair, checks INQUIRY/capacity/boot sector/directory/
 * file bytes/write refusal, and can dump the virtual image
 * (CX10_MSC_DUMP=path) for an external FAT checker.
 */
#define _GNU_SOURCE
#include <ctype.h>
#include <dirent.h>
#include <errno.h>
#include <fcntl.h>
#include <limits.h>
#include <poll.h>
#include <pthread.h>
#include <signal.h>
#include <stdatomic.h>
#include <stdbool.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/socket.h>
#include <sys/stat.h>
#include <sys/wait.h>
#include <time.h>
#include <unistd.h>
#ifndef HOST_TEST
#include <linux/usb/ch9.h>
#include <linux/usb/functionfs.h>
#include <endian.h>
#endif

#define MAX_FILES 4096
#define SECTOR 512u
#define SPC 16u                  /* 8 KiB clusters (r109: conventional
                                    FAT32 geometry for Android vold/
                                    fsck_msdos; was 128 = 64 KiB max) */
#define CLUSTER_BYTES (SECTOR * SPC)
#define RESERVED 32u
#define PART_START 2048u         /* MBR partition 1 LBA (1 MiB) */
#define NFATS 2u
#define BULK_CHUNK 8192          /* proven FunctionFS write size */

typedef struct {
    char name[256];
    char alias[12];              /* 8.3, space padded, no NUL */
    uint64_t size;
    int64_t mtime;
    uint32_t first_cluster;      /* 0 if empty file */
    uint32_t clusters;
    int fd;
} FileEnt;

static char g_gallery[PATH_MAX];
static FileEnt g_files[MAX_FILES];
static int g_nfiles = 0;
static volatile sig_atomic_t g_stop = 0;
static void on_signal(int sig) { (void)sig; g_stop = 1; }

/* Virtual volume layout */
static uint32_t g_fat_sectors, g_vol_sectors, g_total_sectors, g_total_clusters;
static uint32_t g_root_cluster = 2, g_dir_cluster, g_dir_clusters;
static uint32_t *g_fat = NULL;           /* g_total_clusters+2 entries */
static uint8_t *g_root_dir = NULL;       /* one cluster */
static uint8_t *g_gallery_dir = NULL;    /* g_dir_clusters clusters */
static uint32_t g_free_clusters;

static int g_in = -1, g_out = -1, g_ep0 = -1;
/* Dot 20:52: sense is written by the bulk loop and cleared by
 * the ep0 thread (BOT reset / DISABLE); guard the triple with
 * a mutex so REQUEST SENSE never reads a torn combination. */
static pthread_mutex_t g_sense_lock = PTHREAD_MUTEX_INITIALIZER;
static _Atomic bool g_ua_pending = false;  /* r108 replug UA */
static uint8_t g_sense_key = 0, g_sense_asc = 0, g_sense_ascq = 0;

static bool write_all(int fd, const void *buf, size_t n) {
    const uint8_t *p = buf;
    while (n) {
        ssize_t w = write(fd, p, n);
        if (w < 0) { if (errno == EINTR && !g_stop) continue; return false; }
        p += w; n -= (size_t)w;
    }
    return true;
}
static bool poll_ep0(int timeout_ms);
static bool read_all(int fd, void *buf, size_t n) {
    uint8_t *p = buf;
    while (n) {
        ssize_t r = read(fd, p, n);
        if (r < 0) {
            if (errno == EINTR && !g_stop) continue;
            /* r105: bulk OUT is O_NONBLOCK so CBW assembly cannot
             * starve ep0; data-out drain waits here instead,
             * still servicing ep0 while it waits. */
            if ((errno == EAGAIN || errno == EWOULDBLOCK) && !g_stop) {
                /* ep0 has its own thread (r106); wait for bulk. */
                struct pollfd pfd = { .fd = fd, .events = POLLIN };
                poll(&pfd, 1, 500);
                continue;
            }
            return false;
        }
        if (r == 0) return false;
        p += r; n -= (size_t)r;
    }
    return true;
}
static void put16(uint8_t *p, uint16_t v) { p[0] = v; p[1] = v >> 8; }
static void put32(uint8_t *p, uint32_t v) { for (int i = 0; i < 4; i++) p[i] = v >> (8 * i); }
static uint32_t get32(const uint8_t *p) { return p[0] | p[1] << 8 | (uint32_t)p[2] << 16 | (uint32_t)p[3] << 24; }
static uint32_t be32(const uint8_t *p) { return (uint32_t)p[0] << 24 | p[1] << 16 | p[2] << 8 | p[3]; }
static uint16_t be16(const uint8_t *p) { return (uint16_t)(p[0] << 8 | p[1]); }
static void put_be32(uint8_t *p, uint32_t v) { p[0] = v >> 24; p[1] = v >> 16; p[2] = v >> 8; p[3] = v; }
static void put_be16(uint8_t *p, uint16_t v) { p[0] = v >> 8; p[1] = v; }

/* ---------- gallery scan (same whitelist as MTP) ---------- */
static bool ends_ci(const char *s, const char *suffix) {
    size_t a = strlen(s), b = strlen(suffix);
    if (a < b) return false;
    for (size_t i = 0; i < b; i++)
        if (tolower((uint8_t)s[a - b + i]) != tolower((uint8_t)suffix[i])) return false;
    return true;
}
static bool whitelisted(const char *name) {
    if (name[0] == '.') return false;
    return ends_ci(name, ".mp4") || ends_ci(name, ".h265") ||
           ends_ci(name, ".telemetry.jsonl");
}
static int cmp_name(const void *a, const void *b) {
    return strcmp(((const FileEnt *)a)->name, ((const FileEnt *)b)->name);
}
static void make_alias(FileEnt *f, int idx) {
    /* r110: the 8.3 alias MUST be unique. The old scheme took
     * 6 chars of "fpvOS_..." plus "~<idx>" truncated to the
     * remaining 2 chars, so 223 recordings collapsed to 9
     * aliases (FPVOS_~1 x111). Windows/iOS browse by LFN and
     * tolerate it; Android vold runs fsck_msdos first, which
     * treats duplicate short names as directory corruption,
     * tries to repair, gets DATA PROTECT, and vold marks the
     * volume unmountable (Pad 5: enumerated, read capacity +
     * ~1000 CBWs of FAT, no disk). Two name chars + '~' +
     * zero-padded index is unique for MAX_FILES (4096). */
    memset(f->alias, ' ', 11);
    const char *dot = strrchr(f->name, '.');
    size_t blen = dot ? (size_t)(dot - f->name) : strlen(f->name);
    int o = 0;
    for (size_t i = 0; i < blen && o < 2; i++) {
        char c = f->name[i];
        if (isalnum((uint8_t)c) || c == '_' || c == '-')
            f->alias[o++] = toupper((uint8_t)c);
    }
    while (o < 2) f->alias[o++] = 'F';
    char tail[16];
    snprintf(tail, sizeof tail, "~%05d", (idx + 1) % 100000);
    memcpy(f->alias + 2, tail, 6);
    if (dot) {
        int e = 0;
        for (const char *p = dot + 1; *p && e < 3; p++)
            if (isalnum((uint8_t)*p)) f->alias[8 + e++] = toupper((uint8_t)*p);
    }
}
static bool scan_gallery(void) {
    DIR *d = opendir(g_gallery);
    if (!d) return false;
    struct dirent *e;
    while ((e = readdir(d)) && g_nfiles < MAX_FILES) {
        if (!whitelisted(e->d_name)) continue;
        char path[PATH_MAX];
        snprintf(path, sizeof path, "%s/%s", g_gallery, e->d_name);
        struct stat st;
        if (lstat(path, &st) != 0 || !S_ISREG(st.st_mode)) continue;
        if ((uint64_t)st.st_size >= 0xFFFFFFFFull) {
            fprintf(stderr, "cx10-gallery-msc: %s >=4GiB, omitted from FAT32 volume (MTP only)\n", e->d_name);
            continue;
        }
        FileEnt *f = &g_files[g_nfiles];
        memset(f, 0, sizeof *f);
        snprintf(f->name, sizeof f->name, "%s", e->d_name);
        f->size = (uint64_t)st.st_size;
        f->mtime = (int64_t)st.st_mtime;
        f->fd = open(path, O_RDONLY | O_CLOEXEC);
        if (f->fd < 0) continue;
        /* Dot 20:18: verify the opened fd, not just pre-open stat. */
        struct stat fst;
        if (fstat(f->fd, &fst) != 0 || !S_ISREG(fst.st_mode) ||
            (uint64_t)fst.st_size >= 0xFFFFFFFFull) { close(f->fd); continue; }
        f->size = (uint64_t)fst.st_size;
        f->mtime = (int64_t)fst.st_mtime;
        g_nfiles++;
    }
    closedir(d);
    qsort(g_files, g_nfiles, sizeof(FileEnt), cmp_name);
    for (int i = 0; i < g_nfiles; i++) make_alias(&g_files[i], i);
    return true;
}

/* ---------- FAT32 construction ---------- */
static void fat_time(int64_t mtime, uint16_t *t, uint16_t *d) {
    struct tm tmv;
    time_t tt = (time_t)mtime;
    gmtime_r(&tt, &tmv);
    if (tmv.tm_year < 80) { *t = 0; *d = (1 << 5) | 1; return; }
    *t = (uint16_t)((tmv.tm_hour << 11) | (tmv.tm_min << 5) | (tmv.tm_sec / 2));
    *d = (uint16_t)(((tmv.tm_year - 80) << 9) | ((tmv.tm_mon + 1) << 5) | tmv.tm_mday);
}
static uint8_t lfn_checksum(const char alias[11]) {
    uint8_t sum = 0;
    for (int i = 0; i < 11; i++) sum = (uint8_t)(((sum & 1) << 7) + (sum >> 1) + (uint8_t)alias[i]);
    return sum;
}
/* Write LFN entries + short entry at dir+off; returns bytes used. */
static size_t dir_entry(uint8_t *dir, const char *name, const char alias[11],
                        uint8_t attr, uint32_t cluster, uint32_t size, int64_t mtime) {
    size_t len = strlen(name);
    int n_lfn = (int)((len + 12) / 13);
    uint8_t csum = lfn_checksum(alias);
    size_t off = 0;
    for (int i = n_lfn - 1; i >= 0; i--) {
        uint8_t *e = dir + off;
        memset(e, 0, 32);
        e[0] = (uint8_t)(i + 1) | (i == n_lfn - 1 ? 0x40 : 0);
        e[11] = 0x0F; e[12] = 0; e[13] = csum;
        /* name chars i*13 .. i*13+12 in UTF-16LE slots 1,3,5,7,9,14..24,28,30 */
        static const int slots[13] = {1,3,5,7,9,14,16,18,20,22,24,28,30};
        bool terminated = false;
        for (int j = 0; j < 13; j++) {
            size_t pos = (size_t)i * 13 + j;
            uint16_t ch;
            if (terminated) ch = 0xFFFF;
            else if (pos < len) ch = (uint8_t)name[pos];
            else { ch = 0; terminated = true; }
            put16(e + slots[j], ch);
        }
        off += 32;
    }
    uint8_t *e = dir + off;
    memset(e, 0, 32);
    memcpy(e, alias, 11);
    e[11] = attr;
    uint16_t t, d;
    fat_time(mtime, &t, &d);
    put16(e + 14, t); put16(e + 16, d);   /* creation */
    put16(e + 18, d);                      /* access date */
    put16(e + 20, (uint16_t)(cluster >> 16));
    put16(e + 22, t); put16(e + 24, d);   /* write */
    put16(e + 26, (uint16_t)cluster);
    put32(e + 28, size);
    return off + 32;
}

static bool build_volume(void) {
    /* Directory size first (cluster assignment depends on it). */
    size_t dir_bytes = 64; /* . and .. */
    for (int i = 0; i < g_nfiles; i++)
        dir_bytes += ((strlen(g_files[i].name) + 12) / 13 + 1) * 32;
    g_dir_clusters = (uint32_t)((dir_bytes + CLUSTER_BYTES - 1) / CLUSTER_BYTES);
    if (g_dir_clusters == 0) g_dir_clusters = 1;

    uint32_t next = 2;
    g_root_cluster = next++;                       /* 2 */
    g_dir_cluster = next; next += g_dir_clusters;  /* 3.. */
    for (int i = 0; i < g_nfiles; i++) {
        FileEnt *f = &g_files[i];
        f->clusters = (uint32_t)((f->size + CLUSTER_BYTES - 1) / CLUSTER_BYTES);
        f->first_cluster = f->clusters ? next : 0;
        next += f->clusters;
    }
    uint32_t used = next - 2;
    /* FAT32 needs >= 65525 clusters or hosts call it FAT16. */
    g_total_clusters = used + 1024; /* r110: not near-full (was +16) */
    if (g_total_clusters < 65525) g_total_clusters = 65525;
    g_free_clusters = g_total_clusters - used;
    g_fat_sectors = (uint32_t)(((uint64_t)(g_total_clusters + 2) * 4 + SECTOR - 1) / SECTOR);
    g_vol_sectors = RESERVED + NFATS * g_fat_sectors + g_total_clusters * SPC;
    g_total_sectors = PART_START + g_vol_sectors;   /* whole disk */

    g_fat = calloc((size_t)g_total_clusters + 2, 4);
    g_root_dir = calloc(1, CLUSTER_BYTES);
    g_gallery_dir = calloc(g_dir_clusters, CLUSTER_BYTES);
    if (!g_fat || !g_root_dir || !g_gallery_dir) return false;
    g_fat[0] = 0x0FFFFFF8u;
    g_fat[1] = 0xFFFFFFFFu;
    /* chain helper inline */
    struct { uint32_t first, count; } chains[MAX_FILES + 2];
    int nc = 0;
    chains[nc++] = (typeof(chains[0])){g_root_cluster, 1};
    chains[nc++] = (typeof(chains[0])){g_dir_cluster, g_dir_clusters};
    for (int i = 0; i < g_nfiles; i++)
        if (g_files[i].clusters)
            chains[nc++] = (typeof(chains[0])){g_files[i].first_cluster, g_files[i].clusters};
    for (int i = 0; i < nc; i++)
        for (uint32_t c = 0; c < chains[i].count; c++)
            g_fat[chains[i].first + c] =
                (c + 1 < chains[i].count) ? chains[i].first + c + 1 : 0x0FFFFFFFu;

    struct stat gst;
    int64_t gmtime_ = stat(g_gallery, &gst) == 0 ? (int64_t)gst.st_mtime : 0;
    /* Root: volume label + Gallery folder */
    uint8_t *e = g_root_dir;
    memset(e, ' ', 11);
    memcpy(e, "CX10GALLERY", 11);
    e[11] = 0x08; /* volume label */
    char galias[11];
    memset(galias, ' ', 11); memcpy(galias, "GALLERY", 7);
    dir_entry(g_root_dir + 32, "Gallery", galias, 0x11, g_dir_cluster, 0, gmtime_);
    /* Gallery dir: . .. files */
    size_t off = 0;
    char dot[11]; memset(dot, ' ', 11); dot[0] = '.';
    char dotdot[11]; memset(dotdot, ' ', 11); dotdot[0] = '.'; dotdot[1] = '.';
    /* short-only entries for . and .. */
    for (int k = 0; k < 2; k++) {
        uint8_t *de = g_gallery_dir + off;
        memcpy(de, k ? dotdot : dot, 11);
        de[11] = 0x10;
        /* Dot 22:02 offline contrast: Gallery's parent is the
         * FAT32 root directory, and the Microsoft FAT spec says
         * the .. entry then stores cluster 0, not the root
         * cluster number (2). Same 223-file image: original
         * failed only this check; fixed image passes. Whether
         * this is the Pad 5 mount cause is still unproven. */
        uint32_t cl = k ? 0 : g_dir_cluster;
        uint16_t t, d; fat_time(gmtime_, &t, &d);
        put16(de + 14, t); put16(de + 16, d); put16(de + 18, d);
        put16(de + 20, (uint16_t)(cl >> 16));
        put16(de + 22, t); put16(de + 24, d);
        put16(de + 26, (uint16_t)cl);
        off += 32;
    }
    for (int i = 0; i < g_nfiles; i++) {
        FileEnt *f = &g_files[i];
        off += dir_entry(g_gallery_dir + off, f->name, f->alias, 0x21,
                         f->first_cluster, (uint32_t)f->size, f->mtime);
    }
    fprintf(stderr, "cx10-gallery-msc: disk %u sectors, MBR partition1 type 0x0c start %u volume %u sectors (%llu MiB), %d files, %u clusters used, %u free\n",
            g_total_sectors, PART_START, g_vol_sectors,
            (unsigned long long)g_vol_sectors / 2048,
            g_nfiles, used, g_free_clusters);
    return true;
}

static void boot_sector(uint8_t *s) {
    memset(s, 0, SECTOR);
    s[0] = 0xEB; s[1] = 0x58; s[2] = 0x90;
    memcpy(s + 3, "CX10MSC ", 8);
    put16(s + 11, SECTOR);
    s[13] = SPC;
    put16(s + 14, RESERVED);
    s[16] = NFATS;
    put16(s + 17, 0);              /* root entries (FAT32) */
    put16(s + 19, 0);              /* total16 */
    s[21] = 0xF8;
    put16(s + 22, 0);              /* fatsz16 */
    put16(s + 24, 63); put16(s + 26, 255);
    put32(s + 28, PART_START);     /* hidden sectors before partition */
    put32(s + 32, g_vol_sectors);
    put32(s + 36, g_fat_sectors);
    put16(s + 40, 0); put16(s + 42, 0);
    put32(s + 44, g_root_cluster);
    put16(s + 48, 1);              /* FSInfo */
    put16(s + 50, 6);              /* backup boot */
    s[64] = 0x80; s[66] = 0x29;
    put32(s + 67, 0xC1032026u);
    memcpy(s + 71, "CX10GALLERY", 11);
    memcpy(s + 82, "FAT32   ", 8);
    s[510] = 0x55; s[511] = 0xAA;
}
static void fsinfo_sector(uint8_t *s) {
    memset(s, 0, SECTOR);
    put32(s + 0, 0x41615252u);
    put32(s + 484, 0x61417272u);
    put32(s + 488, g_free_clusters);
    put32(s + 492, g_total_clusters - g_free_clusters + 2);
    put32(s + 508, 0xAA550000u);
}

/* MBR: one partition, type 0x0C (W95 FAT32 LBA) -- the type
 * Android vold recognises for a public FAT volume -- starting
 * at PART_START, covering the whole FAT32 volume. */
static void mbr_sector(uint8_t *s) {
    memset(s, 0, SECTOR);
    put32(s + 440, 0xC1082026u);   /* disk signature */
    uint8_t *e = s + 446;
    e[0] = 0x00;                   /* not bootable */
    e[1] = 0x20; e[2] = 0x21; e[3] = 0x00;   /* first CHS (LBA used) */
    e[4] = 0x0C;                   /* W95 FAT32 (LBA) */
    e[5] = 0xFE; e[6] = 0xFF; e[7] = 0xFF;   /* last CHS */
    put32(e + 8, PART_START);
    put32(e + 12, g_vol_sectors);
    s[510] = 0x55; s[511] = 0xAA;
}

/* Fill one 512-byte sector of the virtual disk. */
/* Returns false on real-file short read / error (Dot 20:18:
 * never silently zero-fill file data; caller fails the READ). */
static bool read_sector(uint32_t lba, uint8_t *out) {
    memset(out, 0, SECTOR);
    if (lba == 0) { mbr_sector(out); return true; }
    if (lba < PART_START) return true;    /* alignment gap: zeros */
    lba -= PART_START;                    /* partition-relative */
    if (lba == 0 || lba == 6) { boot_sector(out); return true; }
    if (lba == 1 || lba == 7) { fsinfo_sector(out); return true; }
    if (lba == 2 || lba == 8) {
        /* r110: conventional FAT32 reserved signature sector
         * (mkfs.fat writes it; ours was zeros). */
        put32(out + 0, 0x41615252u);
        put32(out + 484, 0x61417272u);
        put32(out + 508, 0xAA550000u);
        return true;
    }
    if (lba < RESERVED) return true;
    uint32_t fat_start = RESERVED;
    uint32_t data_start = RESERVED + NFATS * g_fat_sectors;
    if (lba < data_start) {
        uint32_t off = ((lba - fat_start) % g_fat_sectors) * SECTOR;
        const uint8_t *fat = (const uint8_t *)g_fat;
        uint32_t fat_bytes = (g_total_clusters + 2) * 4;
        if (off < fat_bytes) {
            uint32_t n = fat_bytes - off;
            if (n > SECTOR) n = SECTOR;
            memcpy(out, fat + off, n);
        }
        return true;
    }
    uint32_t cluster = 2 + (lba - data_start) / SPC;
    uint32_t within = ((lba - data_start) % SPC) * SECTOR;
    if (cluster == g_root_cluster) {
        memcpy(out, g_root_dir + within, SECTOR);
        return true;
    }
    if (cluster >= g_dir_cluster && cluster < g_dir_cluster + g_dir_clusters) {
        memcpy(out, g_gallery_dir + (cluster - g_dir_cluster) * CLUSTER_BYTES + within, SECTOR);
        return true;
    }
    for (int i = 0; i < g_nfiles; i++) {
        FileEnt *f = &g_files[i];
        if (!f->clusters) continue;
        if (cluster >= f->first_cluster && cluster < f->first_cluster + f->clusters) {
            uint64_t foff = (uint64_t)(cluster - f->first_cluster) * CLUSTER_BYTES + within;
            if (foff < f->size) {
                size_t want = SECTOR;
                if (foff + want > f->size) want = (size_t)(f->size - foff);
                size_t got = 0;
                while (got < want) {
                    ssize_t r = pread(f->fd, out + got, want - got,
                                      (off_t)(foff + got));
                    if (r < 0 && errno == EINTR) continue;
                    if (r <= 0) {
                        fprintf(stderr, "cx10-gallery-msc: pread %s off=%llu want=%zu got=%zu errno=%d\n",
                                f->name, (unsigned long long)foff, want, got,
                                r < 0 ? errno : 0);
                        return false;
                    }
                    got += (size_t)r;
                }
            }
            return true;
        }
    }
    /* free cluster: zeros */
    return true;
}

/* ---------- SCSI / BOT ---------- */
static void set_sense(uint8_t key, uint8_t asc, uint8_t ascq) {
    pthread_mutex_lock(&g_sense_lock);
    g_sense_key = key; g_sense_asc = asc; g_sense_ascq = ascq;
    pthread_mutex_unlock(&g_sense_lock);
}
static bool send_data(const uint8_t *buf, uint32_t n) {
    while (n) {
        uint32_t chunk = n > BULK_CHUNK ? BULK_CHUNK : n;
        if (!write_all(g_out, buf, chunk)) return false;
        buf += chunk; n -= chunk;
    }
    return true;
}
static bool drain_data(uint32_t n) {
    uint8_t buf[BULK_CHUNK];
    while (n) {
        uint32_t chunk = n > sizeof buf ? sizeof buf : n;
        if (!read_all(g_in, buf, chunk)) return false;
        n -= chunk;
    }
    return true;
}

/* Returns CSW status (0 ok, 1 fail); *residue set. */
static int handle_scsi(const uint8_t *cb, uint32_t xfer, bool dir_in, uint32_t *residue) {
    uint8_t op = cb[0];
    *residue = xfer;
    /* r108: after a replug (DISABLE/UNBIND), answer the first
     * non-INQUIRY/REQUEST-SENSE command with UNIT ATTENTION
     * so the host re-probes instead of reusing stale state. */
    if (g_ua_pending && op != 0x12 && op != 0x03) {
        g_ua_pending = false;
        if (!dir_in && xfer && !drain_data(xfer)) return 1;
        set_sense(0x06, 0x28, 0x00);
        fprintf(stderr, "cx10-gallery-msc: UNIT ATTENTION on op %02x (replug)\n", op);
        return 1;
    }
    uint8_t buf[256];
    switch (op) {
    case 0x00: /* TEST UNIT READY */
    case 0x1B: /* START STOP UNIT */
    case 0x1E: /* PREVENT ALLOW MEDIUM REMOVAL */
    case 0x35: /* SYNCHRONIZE CACHE(10) */
    case 0x91: /* SYNCHRONIZE CACHE(16) */
    case 0x2F: /* VERIFY(10) */
        *residue = 0;
        return 0;
    case 0x12: { /* INQUIRY */
        uint16_t alloc = be16(cb + 3);
        memset(buf, 0, sizeof buf);
        if (cb[1] & 1) { /* EVPD */
            buf[0] = 0; buf[1] = cb[2];
            if (cb[2] == 0x00) {
                buf[3] = 4; buf[4] = 0x00; buf[5] = 0x80; buf[6] = 0x83; buf[7] = 0xB0;
                uint32_t n = 8;
                if (n > alloc) n = alloc;
                if (n > xfer) n = xfer;
                if (!send_data(buf, n)) return 1;
                *residue = xfer - n;
                return 0;
            } else if (cb[2] == 0x80) {
                const char *serial = "CX10-GALLERY-R111";
                size_t sl = strlen(serial);
                buf[3] = (uint8_t)sl;
                memcpy(buf + 4, serial, sl);
                uint32_t n = 4 + (uint32_t)sl;
                if (n > alloc) n = alloc;
                if (n > xfer) n = xfer;
                if (!send_data(buf, n)) return 1;
                *residue = xfer - n;
                return 0;
            } else if (cb[2] == 0x83) {
                buf[3] = 20;
                buf[4] = 0x02; buf[5] = 0x01; buf[7] = 16;
                memcpy(buf + 8, "CX10-GALLERY-R111", 16);
                uint32_t n = 24;
                if (n > alloc) n = alloc;
                if (n > xfer) n = xfer;
                if (!send_data(buf, n)) return 1;
                *residue = xfer - n;
                return 0;
            } else if (cb[2] == 0xB0) { /* BLOCK LIMITS */
                buf[3] = 0x3C;
                buf[5] = 0; /* WSNZ */
                put_be16(buf + 6, 0); /* optimal transfer granularity */
                put_be32(buf + 8, 0x10000); /* max transfer length blocks */
                put_be32(buf + 12, 0); /* optimal */
                put_be32(buf + 16, 0); /* max prefetch */
                put_be32(buf + 20, 0xFFFFFFFFu); /* max unmap LBA count */
                put_be32(buf + 24, 0); /* max unmap descriptor count */
                put_be32(buf + 28, 0); /* optimal unmap granularity */
                uint32_t n = 64;
                if (n > alloc) n = alloc;
                if (n > xfer) n = xfer;
                if (!send_data(buf, n)) return 1;
                *residue = xfer - n;
                return 0;
            }
            set_sense(0x05, 0x24, 0x00);
            return 1;
        }
        buf[0] = 0x00;          /* direct access */
        buf[1] = 0x80;          /* removable */
        buf[2] = 0x06;          /* SPC-4 */
        buf[3] = 0x02;          /* response format */
        buf[4] = 0x1F;          /* additional length */
        buf[7] = 0x02;          /* CmdQue */
        memcpy(buf + 8, "CX10    ", 8);
        memcpy(buf + 16, "Ascent Gallery  ", 16);
        memcpy(buf + 32, "1.03", 4);
        uint32_t n = 36;
        if (n > alloc) n = alloc;
        if (n > xfer) n = xfer;
        if (!send_data(buf, n)) return 1;
        *residue = xfer - n;
        return 0;
    }
    case 0x03: { /* REQUEST SENSE */
        uint8_t alloc = cb[4];
        memset(buf, 0, 18);
        buf[0] = 0x70;
        pthread_mutex_lock(&g_sense_lock);
        buf[2] = g_sense_key;
        buf[12] = g_sense_asc;
        buf[13] = g_sense_ascq;
        pthread_mutex_unlock(&g_sense_lock);
        buf[7] = 10;
        uint32_t n = 18;
        if (n > alloc) n = alloc;
        if (n > xfer) n = xfer;
        if (!send_data(buf, n)) return 1;
        *residue = xfer - n;
        set_sense(0, 0, 0);
        return 0;
    }
    case 0x23: { /* READ FORMAT CAPACITIES */
        /* r106 log: Windows asks this right after INQUIRY
         * (xfer=252); answering invalid-opcode ended the disk
         * probe -- no REQUEST SENSE, no READ CAPACITY, no disk.
         * Reply exactly like Linux f_mass_storage
         * do_read_format_capacities: header list length 8, one
         * Current/Maximum descriptor (number of blocks,
         * descriptor code 0x02 formatted media, block length). */
        uint16_t alloc = be16(cb + 7);
        memset(buf, 0, 12);
        buf[3] = 8;             /* capacity list length */
        put_be32(buf + 4, g_total_sectors);
        put_be32(buf + 8, SECTOR);
        buf[8] = 0x02;          /* formatted media */
        uint32_t n = 12;
        if (n > alloc) n = alloc;
        if (n > xfer) n = xfer;
        if (!send_data(buf, n)) return 1;
        *residue = xfer - n;
        return 0;
    }
    case 0x25: { /* READ CAPACITY(10) */
        put_be32(buf, g_total_sectors - 1);
        put_be32(buf + 4, SECTOR);
        uint32_t n = 8;
        if (n > xfer) n = xfer;
        if (!send_data(buf, n)) return 1;
        *residue = xfer - n;
        return 0;
    }
    case 0x9E: { /* READ CAPACITY(16) via SERVICE ACTION IN */
        if ((cb[1] & 0x1F) != 0x10) { set_sense(0x05, 0x20, 0); return 1; }
        memset(buf, 0, 32);
        uint64_t last = g_total_sectors - 1;
        for (int i = 0; i < 8; i++) buf[i] = (uint8_t)(last >> (56 - 8 * i));
        put_be32(buf + 8, SECTOR);
        uint32_t alloc = be32(cb + 10);
        uint32_t n = 32;
        if (n > alloc) n = alloc;
        if (n > xfer) n = xfer;
        if (!send_data(buf, n)) return 1;
        *residue = xfer - n;
        return 0;
    }
    case 0x1A: { /* MODE SENSE(6) */
        uint8_t alloc = cb[4];
        memset(buf, 0, sizeof buf);
        buf[0] = 3;             /* mode data length (excl. this byte) */
        buf[1] = 0;
        buf[2] = 0x80;          /* WP: write protected */
        buf[3] = 0;             /* no block descriptors */
        uint32_t n = 4;
        uint8_t page = cb[2] & 0x3F;
        if (page == 0x08) {     /* caching page */
            buf[0] = 3 + 20;
            buf[4] = 0x08; buf[5] = 18;
            n = 24;
        } else if (page == 0x3F) {
            buf[0] = 3 + 20;
            buf[4] = 0x08; buf[5] = 18;
            n = 24;
        } else if (page != 0) {
            fprintf(stderr, "cx10-gallery-msc: MODE SENSE(6) unsupported page=%02x subpage=%02x alloc=%u\n",
                    page, cb[3], alloc);
            set_sense(0x05, 0x24, 0);
            return 1;
        }
        if (n > alloc) n = alloc;
        if (n > xfer) n = xfer;
        if (!send_data(buf, n)) return 1;
        *residue = xfer - n;
        return 0;
    }
    case 0x5A: { /* MODE SENSE(10) */
        uint16_t alloc = be16(cb + 7);
        memset(buf, 0, sizeof buf);
        put_be16(buf, 6);
        buf[2] = 0;
        buf[3] = 0x80;          /* WP */
        uint32_t n = 8;
        uint8_t page = cb[2] & 0x3F;
        if (page == 0x08 || page == 0x3F) {
            put_be16(buf, 6 + 20);
            buf[8] = 0x08; buf[9] = 18;
            n = 28;
        } else if (page != 0) {
            fprintf(stderr, "cx10-gallery-msc: MODE SENSE(10) unsupported page=%02x subpage=%02x alloc=%u\n",
                    page, cb[3], alloc);
            set_sense(0x05, 0x24, 0);
            return 1;
        }
        if (n > alloc) n = alloc;
        if (n > xfer) n = xfer;
        if (!send_data(buf, n)) return 1;
        *residue = xfer - n;
        return 0;
    }
    case 0x28: case 0x88: { /* READ(10) / READ(16) */
        uint32_t lba, blocks;
        if (op == 0x28) { lba = be32(cb + 2); blocks = be16(cb + 7); }
        else {
            uint64_t l = 0;
            for (int i = 0; i < 8; i++) l = (l << 8) | cb[2 + i];
            if (l > 0xFFFFFFFFull) { set_sense(0x05, 0x21, 0); return 1; }
            lba = (uint32_t)l; blocks = be32(cb + 10);
        }
        if (blocks == 0) { *residue = 0; return 0; }
        if ((uint64_t)lba + blocks > g_total_sectors) {
            set_sense(0x05, 0x21, 0); /* LBA out of range */
            return 1;
        }
        uint32_t want = blocks * SECTOR;
        if (want > xfer) want = xfer;
        uint32_t sent = 0;
        uint8_t sec[SECTOR];
        uint8_t chunk[BULK_CHUNK];
        while (sent < want) {
            uint32_t n = want - sent;
            if (n > BULK_CHUNK) n = BULK_CHUNK;
            for (uint32_t o = 0; o < n; o += SECTOR) {
                if (!read_sector(lba + (sent + o) / SECTOR, sec)) {
                    set_sense(0x03, 0x11, 0x00); /* MEDIUM ERROR */
                    *residue = xfer - sent;
                    return 1;
                }
                uint32_t c = n - o > SECTOR ? SECTOR : n - o;
                memcpy(chunk + o, sec, c);
            }
            if (!write_all(g_out, chunk, n)) return 1;
            sent += n;
        }
        *residue = xfer - sent;
        return 0;
    }
    case 0x2A: case 0x8A: case 0xAA: case 0x2E: case 0x41: case 0x42:
    case 0x15: case 0x55: /* WRITE*/ /* WRITE AND VERIFY */ /* UNMAP */
    case 0x04: /* FORMAT UNIT */
        /* Read-only volume: drain the data-out phase so the BOT
         * stream stays in sync, then fail DATA PROTECT. */
        if (!dir_in && xfer && !drain_data(xfer)) return 1;
        *residue = 0;
        set_sense(0x07, 0x27, 0x00); /* DATA PROTECT / write protected */
        fprintf(stderr, "cx10-gallery-msc: write op %02x refused (read-only)\n", op);
        return 1;
    default:
        if (!dir_in && xfer && !drain_data(xfer)) return 1;
        set_sense(0x05, 0x20, 0x00); /* invalid opcode */
        fprintf(stderr, "cx10-gallery-msc: unsupported SCSI op %02x\n", op);
        return 1;
    }
}

static unsigned g_cbw_count = 0;
/* r110 (Dot 21:40): per-host session diagnostics. The first
 * 200 CBWs are logged per ENABLE session (not per daemon
 * lifetime, so a Pad attempt after a Windows session is not
 * sampled away), each line carries session + monotonic time. */
static _Atomic unsigned g_session = 0;
static _Atomic int g_log_budget = 200;
static double mono_s(void) {
    struct timespec ts;
    clock_gettime(CLOCK_MONOTONIC, &ts);
    return ts.tv_sec + ts.tv_nsec / 1e9;
}
static bool serve_one(const uint8_t *cbw) {
    if (get32(cbw) != 0x43425355u) { /* "USBC" */
        fprintf(stderr, "cx10-gallery-msc: bad CBW signature %08x\n", get32(cbw));
        return false;
    }
    uint32_t tag = get32(cbw + 4);
    uint32_t xfer = get32(cbw + 8);
    bool dir_in = (cbw[12] & 0x80) != 0;
    uint8_t cb_len = cbw[14] & 0x1F;
    if (cb_len > 16) cb_len = 16;
    uint32_t residue = xfer;
    g_cbw_count++;
    /* r109: log the first 200 CBWs (every op, READ with LBA)
     * so an Android attempt log shows INQUIRY -> capacity ->
     * MBR (0) -> partition boot (2048) -> FAT/root progression,
     * or exactly where the host stopped (Dot 21:28). After
     * that, sample READs. */
    static unsigned read_count = 0;
    if (cbw[15] == 0x28) read_count++;
    int budget = atomic_fetch_sub(&g_log_budget, 1);
    bool log_cbw = budget > 0 || cbw[15] != 0x28 ||
                   (read_count % 1000) == 0;
    if (log_cbw) {
        if (cbw[15] == 0x28 || cbw[15] == 0x2A)
            fprintf(stderr, "cx10-gallery-msc: sess=%u t=%.1f CBW #%u op=%02x lba=%u blocks=%u xfer=%u dir=%s tag=%u\n",
                    g_session, mono_s(), g_cbw_count, cbw[15], be32(cbw + 17), be16(cbw + 22),
                    xfer, dir_in ? "in" : "out", tag);
        else
            fprintf(stderr, "cx10-gallery-msc: sess=%u t=%.1f CBW #%u op=%02x xfer=%u dir=%s tag=%u\n",
                    g_session, mono_s(), g_cbw_count, cbw[15], xfer, dir_in ? "in" : "out", tag);
    }
    int status = handle_scsi(cbw + 15, xfer, dir_in, &residue);
    if (log_cbw)
        fprintf(stderr, "cx10-gallery-msc: CSW #%u status=%d residue=%u\n",
                g_cbw_count, status, residue);
    uint8_t csw[13];
    memset(csw, 0, sizeof csw);
    put32(csw, 0x53425355u); /* "USBS" */
    put32(csw + 4, tag);
    put32(csw + 8, residue);
    csw[12] = (uint8_t)status;
    if (!write_all(g_out, csw, sizeof csw)) return false;
    return true;
}

#ifndef HOST_TEST
static bool poll_ep0(int timeout_ms) {
    if (g_ep0 < 0) return false;
    struct pollfd pfd = { .fd = g_ep0, .events = POLLIN };
    if (poll(&pfd, 1, timeout_ms) <= 0) return false;
    struct usb_functionfs_event ev;
    ssize_t r = read(g_ep0, &ev, sizeof ev);
    if (r < (ssize_t)sizeof ev) return false;
    if (ev.type == FUNCTIONFS_SETUP) {
        const struct usb_ctrlrequest *s = &ev.u.setup;
        fprintf(stderr, "cx10-gallery-msc: ep0 SETUP type=%02x req=%02x val=%04x idx=%04x len=%04x\n",
                s->bRequestType, s->bRequest, le16toh(s->wValue),
                le16toh(s->wIndex), le16toh(s->wLength));
        if ((s->bRequestType & 0x60) == 0x20 && s->bRequest == 0xFE) {
            /* Get Max LUN: one LUN */
            uint8_t lun = 0;
            ssize_t w = write(g_ep0, &lun, 1);
            fprintf(stderr, "cx10-gallery-msc: GetMaxLUN reply write=%zd errno=%d\n",
                    w, w < 0 ? errno : 0);
            return true;
        }
        if ((s->bRequestType & 0x60) == 0x20 && s->bRequest == 0xFF) {
            /* Bulk-Only Mass Storage Reset: ack, clear sense */
            set_sense(0, 0, 0);
            ssize_t w = write(g_ep0, "", 0);
            fprintf(stderr, "cx10-gallery-msc: BOT reset ack write=%zd errno=%d\n",
                    w, w < 0 ? errno : 0);
            return true;
        }
        if (s->bRequestType & 0x80) { ssize_t x = read(g_ep0, NULL, 0); (void)x; }
        else { ssize_t x = write(g_ep0, NULL, 0); (void)x; }
        return true;
    } else {
        static const char *names[] = {"BIND","UNBIND","ENABLE","DISABLE","SETUP","SUSPEND","RESUME"};
        fprintf(stderr, "cx10-gallery-msc: ep0 event %s (%d)\n",
                ev.type < 7 ? names[ev.type] : "?", ev.type);
        if (ev.type == FUNCTIONFS_ENABLE) {
            g_session++;
            atomic_store(&g_log_budget, 200);
            fprintf(stderr, "cx10-gallery-msc: sess=%u t=%.1f host session start\n",
                    g_session, mono_s());
        }
        if (ev.type == FUNCTIONFS_DISABLE || ev.type == FUNCTIONFS_UNBIND) {
            set_sense(0, 0, 0);
            g_ua_pending = true;   /* r108: replug re-probe */
        }
        return true;
    }
}
/* r106: independent ep0 thread (Dot 20:45). */
static void *ep0_thread(void *arg) {
    (void)arg;
    while (!g_stop) poll_ep0(500);
    return NULL;
}
#else
static bool poll_ep0(int timeout_ms) { (void)timeout_ms; return false; }
#endif

static void serve(void) {
    /* r105: never block in a CBW read while ep0 waits. r104's
     * blocking read_all(31) starved ep0 for the whole ON period
     * (GetMaxLUN only drained at switch OFF, reply write=-1), so
     * USBSTOR never issued SCSI and no disk appeared. Assemble
     * the CBW across poll iterations; drain every queued ep0
     * event first, every iteration. */
    uint8_t cbw[31];
    size_t have = 0;
    int last_revents = 0;
    while (!g_stop) {
        struct pollfd pfds[1] = {
            { .fd = g_in, .events = POLLIN },
        };
        int nfds = 1; /* ep0 thread owns control (r106) */
        int r = poll(pfds, nfds, 500);
        if (r < 0) { if (errno == EINTR) continue; break; }
        if (!(pfds[0].revents & (POLLIN | POLLHUP | POLLERR)))
            continue;
        if (pfds[0].revents != last_revents) {
            fprintf(stderr, "cx10-gallery-msc: bulk OUT revents=%x have=%zu\n",
                    pfds[0].revents, have);
            last_revents = pfds[0].revents;
        }
        ssize_t n = read(g_in, cbw + have, sizeof cbw - have);
        if (n < 0 && (errno == EAGAIN || errno == EWOULDBLOCK)) {
            /* Poll said readable but no CBW bytes (endpoint not
             * yet enabled / host gone): do not spin, ep0 above
             * still gets serviced every 500 ms iteration. */
            poll(NULL, 0, 100);
            continue;
        }
        if (n <= 0) {
#ifdef HOST_TEST
            return;
#else
            if (have || n < 0)
                fprintf(stderr, "cx10-gallery-msc: host gone (read=%zd errno=%d have=%zu), session reset\n",
                        n, n < 0 ? errno : 0, have);
            have = 0;
            set_sense(0, 0, 0);
            poll(NULL, 0, 100);
            continue;
#endif
        }
        have += (size_t)n;
        if (have < sizeof cbw) continue;
        have = 0;
        if (!serve_one(cbw)) {
#ifdef HOST_TEST
            return;
#else
            fprintf(stderr, "cx10-gallery-msc: host gone, session reset\n");
            set_sense(0, 0, 0);
#endif
        }
    }
}

#ifndef HOST_TEST
static bool write_descriptors(int ep0) {
    /* Mass storage, SCSI transparent command set, BOT protocol.
     * Endpoints 0x84 IN / 0x05 OUT: distinct numbers from the MTP
     * function's 0x81/0x02/0x83 in the same composite gadget. */
    static const uint8_t fs_desc[] = {
        9, 4, 0, 0, 2, 8, 6, 0x50, 1,   /* interface MSC/SCSI/BOT */
        7, 5, 0x84, 2, 64, 0, 0,
        7, 5, 0x05, 2, 64, 0, 0,
    };
    static const uint8_t hs_desc[] = {
        9, 4, 0, 0, 2, 8, 6, 0x50, 1,
        7, 5, 0x84, 2, 0, 2, 0,
        7, 5, 0x05, 2, 0, 2, 0,
    };
    /* FunctionFS parses descriptors from ONE ep0 write (r103
     * wrote header/FS/HS separately, daemon died before ready,
     * auto-OFF). Assemble a single buffer like the MTP daemon. */
    uint8_t desc[4 * 5 + sizeof fs_desc + sizeof hs_desc];
    uint32_t total = sizeof desc;
    put32(desc + 0, FUNCTIONFS_DESCRIPTORS_MAGIC_V2);
    put32(desc + 4, total);
    put32(desc + 8, FUNCTIONFS_HAS_FS_DESC | FUNCTIONFS_HAS_HS_DESC);
    put32(desc + 12, 3);
    put32(desc + 16, 3);
    memcpy(desc + 20, fs_desc, sizeof fs_desc);
    memcpy(desc + 20 + sizeof fs_desc, hs_desc, sizeof hs_desc);
    if (!write_all(ep0, desc, sizeof desc)) return false;
    uint8_t str[4 * 4 + 2 + 13];
    memset(str, 0, sizeof str);
    put32(str + 0, FUNCTIONFS_STRINGS_MAGIC);
    put32(str + 4, sizeof str);
    put32(str + 8, 1);
    put32(str + 12, 1);
    put16(str + 16, 0x0409);
    memcpy(str + 18, "Gallery Disk", 13);
    return write_all(ep0, str, sizeof str);
}

int main(int argc, char **argv) {
    const char *ffs_dir = "/run/ffs-msc";
    const char *ready = "/run/cx10-usb-gallery-msc.ready";
    const char *logfile = NULL;
    snprintf(g_gallery, sizeof g_gallery, "%s", "/mnt/sd/fpvos/recordings");
    for (int i = 1; i < argc; i++) {
        if (!strcmp(argv[i], "--gallery") && i + 1 < argc)
            snprintf(g_gallery, sizeof g_gallery, "%s", argv[++i]);
        else if (!strcmp(argv[i], "--ffs") && i + 1 < argc) ffs_dir = argv[++i];
        else if (!strcmp(argv[i], "--ready") && i + 1 < argc) ready = argv[++i];
        else if (!strcmp(argv[i], "--log") && i + 1 < argc) logfile = argv[++i];
        else { fprintf(stderr, "usage: %s [--gallery DIR] [--ffs DIR] [--ready FILE]\n", argv[0]); return 2; }
    }
    signal(SIGTERM, on_signal);
    signal(SIGINT, on_signal);
    signal(SIGPIPE, SIG_IGN);
    setvbuf(stderr, NULL, _IOLBF, 0);
    if (logfile) {
        int lfd = open(logfile, O_WRONLY | O_CREAT | O_APPEND, 0644);
        if (lfd >= 0) { dup2(lfd, 2); close(lfd); setvbuf(stderr, NULL, _IOLBF, 0); }
    }
    fprintf(stderr, "cx10-gallery-msc: start gallery=%s ffs=%s (fpvOS r111)\n", g_gallery, ffs_dir);
    if (!scan_gallery() || !build_volume()) {
        fprintf(stderr, "cx10-gallery-msc: gallery scan/volume build failed\n");
        return 1;
    }
    char path[PATH_MAX];
    snprintf(path, sizeof path, "%s/ep0", ffs_dir);
    g_ep0 = open(path, O_RDWR | O_CLOEXEC);
    if (g_ep0 < 0) { perror("open ep0"); return 1; }
    if (!write_descriptors(g_ep0)) { perror("write descriptors"); return 1; }
    snprintf(path, sizeof path, "%s/ep1", ffs_dir);
    g_out = open(path, O_RDWR | O_CLOEXEC);
    if (g_out < 0) perror("open ep1 (bulk IN)");
    snprintf(path, sizeof path, "%s/ep2", ffs_dir);
    g_in = open(path, O_RDWR | O_CLOEXEC);
    if (g_in < 0) perror("open ep2 (bulk OUT)");
    if (g_in < 0 || g_out < 0) return 1;
    /* r105: CBW assembly must not block ep0 (see serve()). */
    int fl = fcntl(g_in, F_GETFL, 0);
    if (fl < 0 || fcntl(g_in, F_SETFL, fl | O_NONBLOCK) < 0)
        fprintf(stderr, "cx10-gallery-msc: WARN O_NONBLOCK bulk OUT failed (%s)\n",
                strerror(errno));
    pthread_t ep0_tid;
    if (pthread_create(&ep0_tid, NULL, ep0_thread, NULL) != 0) {
        /* Dot 20:52: without the ep0 thread GetMaxLUN is never
         * answered; do not write ready and fake ON. */
        fprintf(stderr, "cx10-gallery-msc: ep0 thread create failed, exiting before ready\n");
        return 1;
    }
    pthread_detach(ep0_tid);
    fprintf(stderr, "cx10-gallery-msc: endpoints open, serving %d files read-only\n", g_nfiles);
    int rfd = open(ready, O_WRONLY | O_CREAT | O_TRUNC, 0644);
    if (rfd >= 0) { dprintf(rfd, "%d\n", (int)getpid()); close(rfd); }
    serve();
    return 0;
}
#else
/* ---------- host test ---------- */
static int g_test_fd;
static int failures = 0;
#define CHECK(cond, msg) do { if (!(cond)) { printf("FAIL: %s\n", msg); failures++; } \
                              else printf("ok: %s\n", msg); } while (0)
static uint32_t g_tag = 1;
/* Send CBW (+optional data-out), read data-in + CSW. Returns status. */
static int bot(const uint8_t *cb, int cb_len, uint32_t xfer, bool dir_in,
               const uint8_t *data_out, uint8_t *data_in) {
    uint8_t cbw[31];
    memset(cbw, 0, sizeof cbw);
    put32(cbw, 0x43425355u);
    put32(cbw + 4, g_tag);
    put32(cbw + 8, xfer);
    cbw[12] = dir_in ? 0x80 : 0x00;
    cbw[13] = 0;
    cbw[14] = (uint8_t)cb_len;
    memcpy(cbw + 15, cb, cb_len);
    if (!write_all(g_test_fd, cbw, sizeof cbw)) { perror("cbw"); exit(1); }
    if (!dir_in && xfer && data_out) write_all(g_test_fd, data_out, xfer);
    if (dir_in && xfer && data_in) {
        /* Server may send less than xfer on failure; read what the
         * CSW says by peeking: for this test, successes send full
         * xfer and failures we only use with xfer=0 data phases. */
        if (!read_all(g_test_fd, data_in, xfer)) { fprintf(stderr, "data-in EOF\n"); exit(1); }
    }
    uint8_t csw[13];
    if (!read_all(g_test_fd, csw, sizeof csw)) { fprintf(stderr, "csw EOF\n"); exit(1); }
    CHECK(get32(csw) == 0x53425355u && get32(csw + 4) == g_tag, "CSW signature+tag");
    g_tag++;
    return csw[12];
}
static bool dump_image(const char *dump) {
    FILE *df = fopen(dump, "wb");
    if (!df) { perror("dump fopen"); return false; }
    uint8_t sec[SECTOR];
    static const uint8_t zero[SECTOR];
    for (uint32_t lba = 0; lba < g_total_sectors; lba++) {
        if (!read_sector(lba, sec)) {
            fprintf(stderr, "dump read_sector failed lba=%u\n", lba);
            fclose(df);
            return false;
        }
        /* Sparse dump: seek over zero sectors, truncate to the
         * full logical size at the end. Same image bytes. */
        if (memcmp(sec, zero, SECTOR) == 0) {
            if (fseek(df, SECTOR, SEEK_CUR) != 0) { perror("dump fseek"); fclose(df); return false; }
        } else if (fwrite(sec, 1, SECTOR, df) != SECTOR) {
            perror("dump fwrite"); fclose(df); return false;
        }
    }
    if (fflush(df) != 0 || ftruncate(fileno(df), (off_t)g_total_sectors * SECTOR) != 0) {
        perror("dump truncate"); fclose(df); return false;
    }
    fclose(df);
    printf("dumped %u sectors to %s\n", g_total_sectors, dump);
    return true;
}
int main(void) {
    setvbuf(stdout, NULL, _IOLBF, 0);
    /* Offline FAT contrast (Dot 22:02): CX10_MSC_GALLERY=<dir>
     * CX10_MSC_DUMP=<image> dumps the virtual disk for a given
     * file set without the BOT test, so the same files can be
     * checked before/after a format change. */
    const char *env_gallery = getenv("CX10_MSC_GALLERY");
    if (env_gallery) {
        snprintf(g_gallery, sizeof g_gallery, "%s", env_gallery);
        if (!scan_gallery() || !build_volume()) {
            fprintf(stderr, "offline dump: scan/build failed\n");
            return 1;
        }
        printf("offline dump: %d files, %u sectors\n", g_nfiles, g_total_sectors);
        const char *dump = getenv("CX10_MSC_DUMP");
        return dump && dump_image(dump) ? 0 : 1;
    }
    char tmpl[] = "/tmp/cx10-gallery-msc-test-XXXXXX";
    char *dir = mkdtemp(tmpl);
    if (!dir) { perror("mkdtemp"); return 1; }
    snprintf(g_gallery, sizeof g_gallery, "%s", dir);
    char path[PATH_MAX];
    snprintf(path, sizeof path, "%s/fpvOS_0001.mp4", dir);
    FILE *f = fopen(path, "wb");
    for (int i = 0; i < 200000; i++) fputc(i * 31 + 7, f);
    fclose(f);
    snprintf(path, sizeof path, "%s/fpvOS_0001.mp4.telemetry.jsonl", dir);
    f = fopen(path, "w"); fputs("{}\n", f); fclose(f);
    snprintf(path, sizeof path, "%s/secret.txt", dir);
    f = fopen(path, "w"); fputs("nope", f); fclose(f);
    snprintf(path, sizeof path, "%s/link.mp4", dir);
    symlink("/etc/passwd", path);
    CHECK(scan_gallery() && g_nfiles == 2, "whitelist: 2 files (txt/symlink hidden)");
    CHECK(build_volume(), "volume builds");
    CHECK(g_total_clusters >= 65525, "FAT32 cluster count floor");
    CHECK(SPC == 16, "r109-r111 conventional 8 KiB clusters");
    { /* r110: 8.3 aliases unique at gallery scale (223 files
       * collapsed to 9 aliases before; fsck_msdos/vold) */
        static char aliases[512][12];
        bool uniq = true;
        for (int i = 0; i < 512; i++) {
            FileEnt fe; memset(&fe, 0, sizeof fe);
            snprintf(fe.name, sizeof fe.name, "fpvOS_20260103_%06d.mp4", i);
            make_alias(&fe, i);
            memcpy(aliases[i], fe.alias, 11); aliases[i][11] = 0;
            for (int j = 0; j < i; j++)
                if (!memcmp(aliases[i], aliases[j], 11)) uniq = false;
        }
        CHECK(uniq, "8.3 aliases unique for 512 same-prefix files");
    }

    const char *dump = getenv("CX10_MSC_DUMP");
    if (dump) CHECK(dump_image(dump), "dump image");

    g_ua_pending = true;  /* simulate replug DISABLE/UNBIND */
    int sv[2];
    if (socketpair(AF_UNIX, SOCK_STREAM, 0, sv) != 0) { perror("socketpair"); return 1; }
    pid_t pid = fork();
    if (pid == 0) {
        close(sv[0]);
        g_in = sv[1]; g_out = sv[1]; g_ep0 = -1;
        serve();
        _exit(0);
    }
    close(sv[1]);
    g_test_fd = sv[0];
    uint8_t buf[65536];

    uint8_t cb_inq[6] = {0x12, 0, 0, 0, 36, 0};
    CHECK(bot(cb_inq, 6, 36, true, NULL, buf) == 0 &&
          memcmp(buf + 8, "CX10", 4) == 0 && (buf[1] & 0x80),
          "INQUIRY removable CX10");
    uint8_t cb_tur[6] = {0x00,0,0,0,0,0};
    CHECK(bot(cb_tur, 6, 0, true, NULL, NULL) == 1,
          "replug UNIT ATTENTION on first TUR");
    uint8_t cb_sense_ua[6] = {0x03,0,0,0,18,0};
    CHECK(bot(cb_sense_ua, 6, 18, true, NULL, buf) == 0 &&
          buf[2] == 0x06 && buf[12] == 0x28,
          "sense UNIT ATTENTION/medium changed");
    CHECK(bot(cb_tur, 6, 0, true, NULL, NULL) == 0, "TEST UNIT READY");
    /* Windows probes READ FORMAT CAPACITIES (0x23, alloc 252)
     * right after INQUIRY; r106 answered invalid opcode and the
     * disk probe stopped there. */
    uint8_t cb_rfc[10] = {0x23,0,0,0,0,0,0,0,252,0};
    memset(buf, 0xAA, 252);
    /* Server sends 12 of the 252 requested; CSW residue must be
     * 240 (bot() reads a full xfer, so do this one by hand). */
    {
        uint8_t cbw[31]; memset(cbw, 0, sizeof cbw);
        put32(cbw, 0x43425355u); put32(cbw + 4, g_tag);
        put32(cbw + 8, 252); cbw[12] = 0x80; cbw[14] = 10;
        memcpy(cbw + 15, cb_rfc, 10);
        CHECK(write_all(g_test_fd, cbw, sizeof cbw), "RFC CBW sent");
        CHECK(read_all(g_test_fd, buf, 12), "RFC 12-byte data phase");
        uint8_t csw[13];
        CHECK(read_all(g_test_fd, csw, sizeof csw) &&
              get32(csw) == 0x53425355u && get32(csw + 4) == g_tag &&
              get32(csw + 8) == 240 && csw[12] == 0,
              "RFC CSW ok residue 240");
        g_tag++;
    }
    CHECK(buf[3] == 8 && be32(buf + 4) == g_total_sectors &&
          buf[8] == 0x02 && ((buf[9] << 16) | (buf[10] << 8) | buf[11]) == 512,
          "READ FORMAT CAPACITIES formatted media");
    uint8_t cb_cap[10] = {0x25,0,0,0,0,0,0,0,0,0};
    CHECK(bot(cb_cap, 10, 8, true, NULL, buf) == 0 &&
          be32(buf) == g_total_sectors - 1 && be32(buf + 4) == 512,
          "READ CAPACITY");
    uint8_t cb_ms[6] = {0x1A, 0, 0x3F, 0, 24, 0};
    CHECK(bot(cb_ms, 6, 24, true, NULL, buf) == 0 && (buf[2] & 0x80),
          "MODE SENSE WP bit set");
    /* MBR at LBA 0: partition 1 type 0x0C at PART_START (r108;
     * r107 superfloppy showed no disk on Android Pad 5) */
    uint8_t cb_rd[10] = {0x28,0,0,0,0,0,0,0,1,0};
    CHECK(bot(cb_rd, 10, 512, true, NULL, buf) == 0 &&
          buf[510] == 0x55 && buf[511] == 0xAA &&
          buf[446] == 0x00 && buf[450] == 0x0C &&
          get32(buf + 454) == PART_START &&
          get32(buf + 458) == g_vol_sectors &&
          buf[462] == 0 && buf[466] == 0,
          "MBR partition1 type 0x0C start 2048");
    /* partition boot sector at PART_START, hidden=PART_START */
    put_be32(cb_rd + 2, PART_START); put_be16(cb_rd + 7, 1);
    CHECK(bot(cb_rd, 10, 512, true, NULL, buf) == 0 &&
          buf[510] == 0x55 && buf[511] == 0xAA &&
          memcmp(buf + 82, "FAT32", 5) == 0 && buf[13] == SPC &&
          get32(buf + 28) == PART_START &&
          get32(buf + 32) == g_vol_sectors,
          "partition boot sector FAT32 hidden=2048");
    /* root dir cluster */
    uint32_t data_start = PART_START + RESERVED + NFATS * g_fat_sectors;
    uint32_t root_lba = data_start;
    put_be32(cb_rd + 2, root_lba); put_be16(cb_rd + 7, 1);
    CHECK(bot(cb_rd, 10, 512, true, NULL, buf) == 0 &&
          memcmp(buf, "CX10GALLERY", 11) == 0,
          "root volume label");
    /* gallery dir: LFN for mp4 present, secret absent */
    uint32_t dir_lba = data_start + (g_dir_cluster - 2) * SPC;
    put_be32(cb_rd + 2, dir_lba); put_be16(cb_rd + 7, 8);
    CHECK(bot(cb_rd, 10, 4096, true, NULL, buf) == 0, "read gallery dir");
    bool found_lfn = false, found_secret = false;
    for (int o = 0; o + 32 <= 4096; o += 32) {
        if (buf[o] == 0) break;
        if (buf[o + 11] == 0x0F) {
            /* first LFN chunk chars at slot 1 */
            if (buf[o + 1] == 'f' && buf[o + 3] == 'p') found_lfn = true;
        }
        if (memcmp(buf + o, "SECRET", 6) == 0) found_secret = true;
    }
    CHECK(found_lfn, "LFN entry for fpvOS_0001.mp4");
    CHECK(!found_secret, "secret.txt not in volume");
    /* Dot 22:02: Gallery/. is its own cluster; Gallery/.. must
     * be 0 when the parent is the FAT32 root directory
     * (Microsoft FAT spec), not the root cluster number 2. */
    CHECK(buf[0] == '.' && buf[1] == ' ' &&
          ((uint32_t)(buf[20] | buf[21] << 8) << 16 | (buf[26] | buf[27] << 8)) == g_dir_cluster,
          "Gallery/. cluster is Gallery itself");
    CHECK(buf[32] == '.' && buf[33] == '.' &&
          ((uint32_t)(buf[52] | buf[53] << 8) << 16 | (buf[58] | buf[59] << 8)) == 0,
          "Gallery/.. cluster is 0 (parent is root)");
    /* file data: first file sorted is fpvOS_0001.mp4 */
    uint32_t file_lba = data_start + (g_files[0].first_cluster - 2) * SPC;
    uint32_t blocks = (200000 + 511) / 512;
    put_be32(cb_rd + 2, file_lba); put_be16(cb_rd + 7, (uint16_t)blocks);
    uint8_t *fbuf = malloc(blocks * 512);
    CHECK(bot(cb_rd, 10, blocks * 512, true, NULL, fbuf) == 0, "read file data");
    bool bytes_ok = true;
    for (int i = 0; i < 200000; i++)
        if (fbuf[i] != (uint8_t)(i * 31 + 7)) { bytes_ok = false; break; }
    CHECK(bytes_ok, "file bytes exact");
    free(fbuf);
    /* WRITE refused + sense */
    uint8_t cb_wr[10] = {0x2A,0,0,0,0,0,0,0,1,0};
    uint8_t junk[512];
    memset(junk, 0xAA, sizeof junk);
    CHECK(bot(cb_wr, 10, 512, false, junk, NULL) == 1, "WRITE(10) failed status");
    uint8_t cb_sense[6] = {0x03,0,0,0,18,0};
    CHECK(bot(cb_sense, 6, 18, true, NULL, buf) == 0 &&
          buf[2] == 0x07 && buf[12] == 0x27,
          "sense DATA PROTECT/write protected");
    /* out-of-range read fails (xfer 0 shape for test simplicity:
     * server sends no data on this failure) */
    put_be32(cb_rd + 2, g_total_sectors + 10); put_be16(cb_rd + 7, 1);
    CHECK(bot(cb_rd, 10, 0, true, NULL, NULL) == 1, "out-of-range READ fails");

    close(g_test_fd);
    int status;
    waitpid(pid, &status, 0);
    printf(failures ? "HOST TEST FAILED (%d)\n" : "HOST TEST PASS\n", failures);
    return failures ? 1 : 0;
}
#endif
