/* CX10 USB gallery MTP responder (r111 candidate: MSC
 * Gallery/.. cluster 2 -> 0 after Dot 22:02 offline FAT
 * contrast (same 223 files, one-byte image diff); Pad 5
 * cause unproven. Identity PID 0x0115 / CX10-GALLERY-R111 /
 * bcdDevice 0x0111. r110 candidate: r108
 * replug fixed (user 21:34), Pad 5 still no disk; MSC cluster
 * geometry 64 KiB -> 8 KiB for Android vold/fsck_msdos (see
 * MSC header), watcher no longer resets a suspended host
 * (Dot 21:28), host-reset flag taken with atomic_exchange.
 * Identity PID 0x0114 / CX10-GALLERY-R110 / bcdDevice 0x0110.
 * r108 candidate: r107
 * confirmed by user 2026-12-17 21:21 on iPhone + Windows,
 * but Xiaomi Pad 5 (Android 13) showed no disk; the MSC
 * volume was a superfloppy (no partition table), which
 * Android vold may not mount. r108 adds an MBR partition
 * (type 0x0C at sector 2048) in the MSC daemon; here only
 * version strings change. Also r108 replug fix (user
 * 2026-12-17 21:25: r107 replug to Windows/iPhone no longer
 * recognised): ep0 DISABLE/UNBIND/DeviceReset now queue a
 * full session reset (session/pushback/cancel) for the bulk
 * loop, serve() no longer polls ep0 (its thread owns it) and
 * no longer busy-spins on bulk HUP while unplugged. The
 * gadget-level re-enumeration watcher lives in the switch
 * script (S41 skips gallery ON). Identity PID 0x0112 /
 * CX10-GALLERY-R108 / bcdDevice 0x0108 (valid BCD).
 * r107 candidate: r106 log
 * 2026-12-17 20:53 showed the ep0 thread working (MSC
 * GetMaxLUN write=1, INQUIRY OK) but Windows then sent MSC
 * READ FORMAT CAPACITIES 0x23, we refused it, and the disk
 * probe stopped -- no disk/volume, Explorer no device; this
 * daemon got only the 4 WPD driver-probe ops and the shell
 * never opened storage. r107 implements 0x23 in the MSC
 * daemon; here: Dot 20:52 pthread_create failure exits before
 * ready (no fake ON) and session/cancel become C11 atomics
 * instead of volatile. r106 candidate: r105 log
 * 2026-12-17 20:46 showed Windows enumerating the composite
 * (MI_00 WPD + MI_01 USBSTOR, DeviceInterfaceGUID registered)
 * yet Explorer showed no device and this daemon logged ZERO
 * ops and no ep0 BIND/ENABLE during ON -- ENABLE only drained
 * at switch OFF. The MSC daemon logged bulk OUT revents=1
 * have=0 before bind: FunctionFS bulk OUT polls readable
 * before enable, so this daemon's blocking bulk read() after
 * a spurious POLLIN hung for the whole ON period and ep0
 * (GetDeviceStatus) was never serviced. Dot 20:45: O_NONBLOCK
 * alone does not guarantee FunctionFS reads never wait; ep0
 * needs independent handling. r106: dedicated ep0 thread +
 * bulk OUT O_NONBLOCK container assembly. r104 candidate; r103 auto-OFF (MSC descriptors split writes, see MSC header); r102 user-confirmed working, r103 added MSC composite for iPhone; r101 still auto-OFF: bcdDevice 0x010B is not valid BCD, kernel refused the write (see script header). r100 was Dot 19:47 review of r99:
 * first write was 8192+12, small files also stuck at 0%, and
 * early EOF could still answer OK with fewer bytes than declared).
 *
 * Exposes ONLY the gallery (recordings) folder, read-only, as an MTP
 * device over FunctionFS (the lou-base kernel has
 * CONFIG_USB_CONFIGFS_F_FS=y; it has no mass-storage function, and a
 * mass-storage export would expose the whole card anyway).
 *
 * Read-only is enforced here, not by the host's goodwill:
 *  - storage AccessCapability = read-only without deletion
 *  - every object ProtectionStatus = read-only
 *  - write/delete/move/format operations are not advertised and are
 *    refused (AccessDenied) after their data phase is drained, so the
 *    transaction stream stays in sync
 *  - only regular, non-symlink files directly in the gallery folder
 *    with a recording extension (.mp4/.h265/.telemetry.jsonl) get a
 *    handle; subfolders (e.g. .thumbs) and everything else on the
 *    card are invisible. There is no path parameter anywhere in MTP,
 *    so there is nothing to traverse.
 *
 * The gadget switch itself (NCM+ACM -> MTP-only and back) lives in
 * cx10-usb-gallery (shell); this daemon only speaks FunctionFS + MTP.
 * It writes descriptors, opens the endpoints, touches the ready file
 * the script waits for, then serves until killed.
 *
 * Host test: build with -DHOST_TEST and run; it serves one session
 * over a socketpair against a temp gallery and checks the protocol,
 * the whitelist and the read-only refusals.
 */
#define _GNU_SOURCE
#include <arpa/inet.h>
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
#include <sys/statvfs.h>
#include <sys/wait.h>
#include <endian.h>
#include <sys/types.h>
#include <time.h>
#include <unistd.h>

#ifndef HOST_TEST
#include <linux/usb/ch9.h>
#include <linux/usb/functionfs.h>
#endif

#define STORAGE_ID 0x00010001u
#define FOLDER_HANDLE 1u
#define MAX_OBJECTS 4096
/* 8 KiB bulk writes: uMTP-Responder's proven default max USB write
 * buffer. r91-r98 wrote file data in 64 KiB write()s to FunctionFS
 * on the DWC2 gadget; enumeration datasets (<300 B) worked, but a
 * GetObject data phase is the first large write and Explorer copy
 * failed on r98. Keep writes small and packet-multiple. */
#define BULK_CHUNK 8192

/* Response codes */
enum {
    RC_OK = 0x2001, RC_GENERAL = 0x2002, RC_SESSION_NOT_OPEN = 0x2003,
    RC_INVALID_TXN = 0x2004, RC_OP_NOT_SUPPORTED = 0x2005,
    RC_INVALID_STORAGE = 0x2008, RC_INVALID_HANDLE = 0x2009,
    RC_ACCESS_DENIED = 0x200F, RC_STORE_NOT_AVAILABLE = 0x2013,
    RC_TXN_CANCELLED = 0x201F, RC_INVALID_PROP = 0xA801,
    RC_INVALID_DEVPROP = 0xA802,
};

/* Object formats */
enum {
    FMT_UNDEFINED = 0x3000, FMT_ASSOCIATION = 0x3001, FMT_TEXT = 0x3004,
    FMT_MP4 = 0xB982,
};

typedef struct {
    uint32_t handle;
    char name[256];
    uint64_t size;
    int64_t mtime;
    uint16_t format;
    bool is_folder;
} Object;

static char g_gallery[PATH_MAX];
static Object g_objects[MAX_OBJECTS];
static int g_nobjects = 0;
static uint32_t g_next_handle = 2;
/* Dot 20:52: ep0 thread touches session/cancel; use atomics,
 * not volatile, so the bulk loop sees defined values. */
static _Atomic bool g_session_open = false;
static uint32_t g_session_id = 0;
static char g_sync_partner[128] = "";
static char g_friendly_name[128] = "Ascent Goggles Gallery";
static volatile sig_atomic_t g_stop = 0;
static _Atomic bool g_cancel = false;
/* r108: ep0 thread queues a host reset on DISABLE/UNBIND/
 * DeviceReset; the bulk loop applies it (it owns pushback). */
static _Atomic bool g_host_reset = false;

static void on_signal(int sig) { (void)sig; g_stop = 1; }

/* ---------- little-endian buffer ---------- */
typedef struct { uint8_t *p; size_t len, cap; } Buf;
static void buf_put(Buf *b, const void *src, size_t n) {
    if (b->len + n > b->cap) {
        b->cap = (b->len + n) * 2 + 64;
        b->p = realloc(b->p, b->cap);
        if (!b->p) { perror("realloc"); exit(1); }
    }
    memcpy(b->p + b->len, src, n);
    b->len += n;
}
static void buf_u8(Buf *b, uint8_t v) { buf_put(b, &v, 1); }
static void buf_u16(Buf *b, uint16_t v) { uint8_t t[2] = {v, v >> 8}; buf_put(b, t, 2); }
static void buf_u32(Buf *b, uint32_t v) { uint8_t t[4]; for (int i = 0; i < 4; i++) t[i] = v >> (8 * i); buf_put(b, t, 4); }
static void buf_u64(Buf *b, uint64_t v) { uint8_t t[8]; for (int i = 0; i < 8; i++) t[i] = v >> (8 * i); buf_put(b, t, 8); }
/* PTP string: u8 char count (incl. NUL), UTF-16LE chars, NUL. */
static void buf_str(Buf *b, const char *s) {
    /* Decode UTF-8 crudely: ASCII passes, multibyte becomes one unit
     * per code point (BMP only; filenames here are fpvOS_NNNN.mp4). */
    uint16_t units[256]; int n = 0;
    const uint8_t *p = (const uint8_t *)s;
    while (*p && n < 254) {
        uint32_t cp;
        if (*p < 0x80) { cp = *p++; }
        else if ((*p & 0xE0) == 0xC0 && p[1]) { cp = ((*p & 0x1F) << 6) | (p[1] & 0x3F); p += 2; }
        else if ((*p & 0xF0) == 0xE0 && p[1] && p[2]) { cp = ((*p & 0x0F) << 12) | ((p[1] & 0x3F) << 6) | (p[2] & 0x3F); p += 3; }
        else { cp = '?'; p++; }
        units[n++] = cp > 0xFFFF ? '?' : (uint16_t)cp;
    }
    buf_u8(b, (uint8_t)(n + 1));
    for (int i = 0; i < n; i++) buf_u16(b, units[i]);
    buf_u16(b, 0);
}
static void buf_u16_array(Buf *b, const uint16_t *v, int n) {
    buf_u32(b, (uint32_t)n);
    for (int i = 0; i < n; i++) buf_u16(b, v[i]);
}
static void buf_u32_array(Buf *b, const uint32_t *v, int n) {
    buf_u32(b, (uint32_t)n);
    for (int i = 0; i < n; i++) buf_u32(b, v[i]);
}

/* ---------- gallery scan (whitelist) ---------- */
static bool ends_ci(const char *s, const char *suffix) {
    size_t a = strlen(s), b = strlen(suffix);
    if (a < b) return false;
    for (size_t i = 0; i < b; i++)
        if (tolower((uint8_t)s[a - b + i]) != tolower((uint8_t)suffix[i])) return false;
    return true;
}
static uint16_t format_of(const char *name) {
    if (ends_ci(name, ".mp4")) return FMT_MP4;
    if (ends_ci(name, ".telemetry.jsonl")) return FMT_TEXT;
    return FMT_UNDEFINED; /* .h265 */
}
static bool whitelisted(const char *name) {
    if (name[0] == '.') return false;
    return ends_ci(name, ".mp4") || ends_ci(name, ".h265") ||
           ends_ci(name, ".telemetry.jsonl");
}
static int cmp_name(const void *a, const void *b) {
    return strcmp(((const Object *)a)->name, ((const Object *)b)->name);
}
/* Refresh the object list. Handles are stable per name for the life of
 * the daemon, so a rescan never renumbers what the host already saw. */
static void scan_gallery(void) {
    /* Static, not stack: two MAX_OBJECTS arrays are ~2.4 MB, too
     * much to risk on a small musl main-thread stack (r92). */
    static Object found[MAX_OBJECTS];
    int nf = 0;
    DIR *d = opendir(g_gallery);
    if (d) {
        struct dirent *e;
        while ((e = readdir(d)) && nf < MAX_OBJECTS - 1) {
            if (!whitelisted(e->d_name)) continue;
            char path[PATH_MAX];
            snprintf(path, sizeof path, "%s/%s", g_gallery, e->d_name);
            struct stat st;
            if (lstat(path, &st) != 0 || !S_ISREG(st.st_mode)) continue;
            Object *o = &found[nf++];
            memset(o, 0, sizeof *o);
            snprintf(o->name, sizeof o->name, "%s", e->d_name);
            o->size = (uint64_t)st.st_size;
            o->mtime = (int64_t)st.st_mtime;
            o->format = format_of(e->d_name);
        }
        closedir(d);
    }
    qsort(found, nf, sizeof(Object), cmp_name);
    /* Folder first, then files; reuse handles by name. */
    static Object next[MAX_OBJECTS];
    int nn = 0;
    memset(&next[nn], 0, sizeof(Object));
    next[nn].handle = FOLDER_HANDLE;
    snprintf(next[nn].name, sizeof next[nn].name, "Gallery");
    next[nn].format = FMT_ASSOCIATION;
    next[nn].is_folder = true;
    struct stat gst;
    next[nn].mtime = stat(g_gallery, &gst) == 0 ? (int64_t)gst.st_mtime : 0;
    nn++;
    for (int i = 0; i < nf; i++) {
        uint32_t h = 0;
        for (int j = 0; j < g_nobjects; j++)
            if (!g_objects[j].is_folder && strcmp(g_objects[j].name, found[i].name) == 0)
                h = g_objects[j].handle;
        found[i].handle = h ? h : g_next_handle++;
        next[nn++] = found[i];
    }
    memcpy(g_objects, next, nn * sizeof(Object));
    g_nobjects = nn;
}
static Object *find_object(uint32_t handle) {
    for (int i = 0; i < g_nobjects; i++)
        if (g_objects[i].handle == handle) return &g_objects[i];
    return NULL;
}
static void fmt_date(int64_t mtime, char *out, size_t n) {
    struct tm tmv;
    time_t t = (time_t)mtime;
    gmtime_r(&t, &tmv);
    snprintf(out, n, "%04d%02d%02dT%02d%02d%02d",
             tmv.tm_year + 1900, tmv.tm_mon + 1, tmv.tm_mday,
             tmv.tm_hour, tmv.tm_min, tmv.tm_sec);
}

/* ---------- transport ---------- */
static int g_in = -1, g_out = -1, g_ep0 = -1;
static bool write_all(int fd, const void *buf, size_t n) {
    const uint8_t *p = buf;
    while (n) {
        ssize_t w = write(fd, p, n);
        if (w < 0) { if (errno == EINTR && !g_stop) continue; return false; }
        p += w; n -= (size_t)w;
    }
    return true;
}
static bool read_all(int fd, void *buf, size_t n) {
    uint8_t *p = buf;
    while (n) {
        ssize_t r = read(fd, p, n);
        if (r < 0) {
            if (errno == EINTR && !g_stop) continue;
            /* r106: bulk OUT is O_NONBLOCK (spurious POLLIN before
             * enable must not hang the daemon; ep0 has its own
             * thread, so waiting here cannot starve control). */
            if ((errno == EAGAIN || errno == EWOULDBLOCK) && !g_stop) {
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
static uint32_t rd32(const uint8_t *p) { return p[0] | p[1] << 8 | (uint32_t)p[2] << 16 | (uint32_t)p[3] << 24; }
static uint16_t rd16(const uint8_t *p) { return p[0] | p[1] << 8; }

/* PTP GetDeviceStatus reply: u16 wLength + u16 code, no params
 * (Android f_mtp.c). r91-r95 put the code first and zero-padded
 * to wLength; Windows sent 0x67 then never sent GetDeviceInfo
 * (Dot, 2026-12-17 18:53). */
static size_t device_status_reply(uint8_t out[4]) {
    out[0] = 4; out[1] = 0;
    out[2] = RC_OK & 0xFF; out[3] = RC_OK >> 8;
    return 4;
}
/* MS OS extended-properties descriptor (wIndex 5) advertising
 * DeviceInterfaceGUID. FunctionFS takes the property name/value
 * as ASCII and the kernel converts to UTF-16 for the wire
 * (Android adbd usb_linux_client.c); r95 sent UTF-16LE with
 * doubled lengths, so the GUID Windows saw was garbled. */
static void build_ms_os_ext_prop(Buf *prop) {
    static const char guid_name[] = "DeviceInterfaceGUID";
    static const char guid_val[] = "{6AC27878-A6FA-4155-BA85-F98F491D4F33}";
    buf_u8(prop, 0);                  /* interface */
    buf_u32(prop, 0);                 /* dwLength, patched below */
    buf_u16(prop, 1);                 /* bcdVersion */
    buf_u16(prop, 5);                 /* wIndex: ext properties */
    buf_u16(prop, 1);                 /* wCount */
    size_t prop_start = prop->len;
    buf_u32(prop, 0);                 /* dwSize, patched below */
    buf_u32(prop, 1);                 /* dwPropertyDataType: REG_SZ */
    buf_u16(prop, (uint16_t)sizeof guid_name); /* ASCII incl. NUL */
    buf_put(prop, guid_name, sizeof guid_name);
    buf_u32(prop, (uint32_t)sizeof guid_val);  /* ASCII incl. NUL */
    buf_put(prop, guid_val, sizeof guid_val);
    uint32_t prop_size = (uint32_t)(prop->len - prop_start);
    memcpy(prop->p + prop_start, &prop_size, 4);
    uint32_t prop_total = (uint32_t)prop->len;
    memcpy(prop->p + 1, &prop_total, 4);
}

#ifndef HOST_TEST
static void handle_setup(const struct usb_ctrlrequest *s);
static void poll_ep0(int timeout_ms) {
    if (g_ep0 < 0) return;
    struct pollfd pfd = { .fd = g_ep0, .events = POLLIN };
    if (poll(&pfd, 1, timeout_ms) <= 0) return;
    struct usb_functionfs_event ev;
    ssize_t r = read(g_ep0, &ev, sizeof ev);
    if (r != (ssize_t)sizeof ev) return;
    if (ev.type == FUNCTIONFS_SETUP) {
        fprintf(stderr, "cx10-gallery-mtp: ep0 SETUP type=%02x req=%02x "
                "value=%04x index=%04x len=%u\n",
                ev.u.setup.bRequestType, ev.u.setup.bRequest,
                le16toh(ev.u.setup.wValue), le16toh(ev.u.setup.wIndex),
                le16toh(ev.u.setup.wLength));
        handle_setup(&ev.u.setup);
    } else {
        static const char *names[] = {
            "BIND", "UNBIND", "ENABLE", "DISABLE", "SETUP",
            "SUSPEND", "RESUME",
        };
        fprintf(stderr, "cx10-gallery-mtp: ep0 event %s (%d)\n",
                ev.type < (int)(sizeof names / sizeof names[0])
                    ? names[ev.type] : "?", ev.type);
        if (ev.type == FUNCTIONFS_DISABLE ||
            ev.type == FUNCTIONFS_UNBIND)
            g_host_reset = true;   /* replug: drop stale session */
    }
}
/* r106: ep0 runs on its own thread (Dot 20:45). FunctionFS
 * synchronous bulk reads can wait in the kernel regardless of
 * O_NONBLOCK, and bulk OUT polls readable before enable; the
 * main thread must never be the only ep0 reader. */
static void *ep0_thread(void *arg) {
    (void)arg;
    while (!g_stop) poll_ep0(500);
    return NULL;
}
#else
static void poll_ep0(int timeout_ms) { (void)timeout_ms; }
#endif

static bool send_container(uint16_t type, uint16_t code, uint32_t txn,
                           const void *data, size_t n) {
    uint8_t hdr[12];
    uint32_t total = (uint32_t)(12 + n);
    hdr[0] = total; hdr[1] = total >> 8; hdr[2] = total >> 16; hdr[3] = total >> 24;
    hdr[4] = type; hdr[5] = type >> 8;
    hdr[6] = code; hdr[7] = code >> 8;
    hdr[8] = txn; hdr[9] = txn >> 8; hdr[10] = txn >> 16; hdr[11] = txn >> 24;
    /* Header+payload in ONE write: a 12-byte header as its own bulk
     * transfer can leave strict WPD hosts waiting for a container
     * that starts in the next packet (r94). */
    uint8_t *pkt = malloc(12 + n);
    if (!pkt) return false;
    memcpy(pkt, hdr, 12);
    if (n) memcpy(pkt + 12, data, n);
    bool ok = write_all(g_out, pkt, 12 + n);
    free(pkt);
    return ok;
}
static bool send_data(uint16_t code, uint32_t txn, const Buf *b) {
    return send_container(2, code, txn, b->p, b->len);
}
static bool send_response(uint16_t code, uint32_t txn, const uint32_t *params, int nparams) {
    uint8_t p[20];
    for (int i = 0; i < nparams; i++) {
        p[i * 4] = params[i]; p[i * 4 + 1] = params[i] >> 8;
        p[i * 4 + 2] = params[i] >> 16; p[i * 4 + 3] = params[i] >> 24;
    }
    return send_container(3, code, txn, p, nparams * 4);
}
/* Read a container's first bytes in ONE read() (up to cap), then
 * top up to the container length. FunctionFS bulk-OUT reads are
 * packet oriented: reading a 12-byte header first and the params
 * in a second read can discard the rest of the host's packet
 * (commands with params are 16-32 bytes in one packet). Returns
 * bytes in buf, or -1. buf must hold at least 12. */
static uint8_t g_pend[8192];
static size_t g_pend_len = 0;
static void clear_pushback(void) { g_pend_len = 0; }
static ssize_t read_container(uint8_t *buf, size_t cap) {
    /* Pushback for bytes read past one container (a stream socket
     * in the host test coalesces command + data phase; FunctionFS
     * packets do not, but the pushback keeps both correct).
     * Dot 19:28: a pending next command must not survive a session
     * reset, and serve() must not wait for POLLIN while one is
     * already buffered. */
    uint8_t *pend = g_pend;
    size_t *pend_lenp = &g_pend_len;
    #define pend_len (*pend_lenp)
    size_t have = 0;
    if (pend_len) {
        size_t take = pend_len < cap ? pend_len : cap;
        memcpy(buf, pend, take);
        memmove(pend, pend + take, pend_len - take);
        pend_len -= take;
        have = take;
    }
    if (have < 12) {
        ssize_t n;
        for (;;) {
            n = read(g_in, buf + have, cap - have);
            if (n >= 0) break;
            if (errno == EINTR && !g_stop) continue;
            if ((errno == EAGAIN || errno == EWOULDBLOCK) && !g_stop) {
                if (g_host_reset) return -1;  /* host replugged */
                /* Spurious readable before enable (r105): wait for
                 * real data; ep0 thread keeps control alive. */
                struct pollfd pfd = { .fd = g_in, .events = POLLIN };
                int pr = poll(&pfd, 1, 500);
                if (pr > 0 && (pfd.revents & (POLLHUP | POLLERR)) &&
                    !(pfd.revents & POLLIN))
                    return -1;
                continue;
            }
            return -1;
        }
        if (n == 0 && have == 0) return -1;
        have += (size_t)n;
        if (have < 12) {
            if (!read_all(g_in, buf + have, 12 - have)) return -1;
            have = 12;
        }
    }
    uint32_t total = rd32(buf);
    size_t want = total < cap ? total : cap;
    if (want > have) {
        if (!read_all(g_in, buf + have, want - have)) return -1;
        have = want;
    }
    if (have > total) {
        size_t excess = have - total;
        if (excess > sizeof g_pend) excess = sizeof g_pend;
        memcpy(pend, buf + total, excess);
        pend_len = excess;
        have = total;
    }
    return (ssize_t)have;
}

#undef pend_len

/* Drain a host->device data phase we are refusing, keeping sync. */
static bool drain_data_phase(void) {
    uint8_t hdr[8192];
    ssize_t got = read_container(hdr, sizeof hdr);
    if (got < 12) return false;
    uint32_t total = rd32(hdr);
    if (total < 12) return false;
    uint64_t left = total > (uint32_t)got ? total - (uint32_t)got : 0;
    uint8_t sink[8192];
    while (left) {
        size_t want = left > sizeof sink ? sizeof sink : (size_t)left;
        if (!read_all(g_in, sink, want)) return false;
        left -= want;
    }
    return true;
}

/* ---------- datasets ---------- */
static const uint16_t kOps[] = {
    0x1001, 0x1002, 0x1003, 0x1004, 0x1005, 0x1006, 0x1007, 0x1008,
    0x1009, 0x1014, 0x1015, 0x1016, 0x101B, 0x95C1,
    0x9801, 0x9802, 0x9803, 0x9805, 0x9810,
};
static const uint16_t kProps[] = {
    0xDC01, 0xDC02, 0xDC03, 0xDC04, 0xDC05, 0xDC07, 0xDC08, 0xDC09,
    0xDC0B, 0xDC0D, 0xDC0E, 0xDC41,
};
static void device_info(Buf *b) {
    buf_u16(b, 100);            /* StandardVersion */
    buf_u32(b, 6);              /* VendorExtensionID: Microsoft */
    buf_u16(b, 100);            /* VendorExtensionVersion */
    buf_str(b, "microsoft.com: 1.0;");
    buf_u16(b, 0);              /* FunctionalMode */
    buf_u16_array(b, kOps, sizeof kOps / sizeof kOps[0]);
    /* Android-like event set; an empty list is legal PTP but WPD
     * hosts are built against devices that advertise these (r95). */
    static const uint16_t events[] = { 0x4002, 0x4003, 0x4004, 0x4005, 0x4007, 0x400C };
    buf_u16_array(b, events, sizeof events / sizeof events[0]);
    static const uint16_t devprops[] = { 0xD401, 0xD402 };
    buf_u16_array(b, devprops, 2);
    buf_u16_array(b, NULL, 0);  /* CaptureFormats */
    static const uint16_t play[] = { FMT_MP4, FMT_UNDEFINED, FMT_TEXT, FMT_ASSOCIATION };
    buf_u16_array(b, play, 4);
    buf_str(b, "Caddx");
    buf_str(b, "Ascent Goggles CX10");
    buf_str(b, "fpvOS r111");
    buf_str(b, "CX10-GALLERY-R108"); /* DeviceInfo serial only (not the USB descriptor serial) */
}
static void storage_info(Buf *b) {
    struct statvfs vfs;
    uint64_t cap = 0, freeb = 0;
    if (statvfs(g_gallery, &vfs) == 0) {
        uint64_t unit = vfs.f_frsize ? vfs.f_frsize : vfs.f_bsize;
        cap = (uint64_t)vfs.f_blocks * unit;
        freeb = (uint64_t)vfs.f_bavail * unit;
    }
    if (cap == 0) { cap = 1ull << 30; freeb = cap; } /* never report empty storage */
    buf_u16(b, 0x0004);         /* StorageType: removable RAM */
    buf_u16(b, 0x0002);         /* FilesystemType: generic hierarchical */
    buf_u16(b, 0x0001);         /* AccessCapability: read-only, no deletion */
    buf_u64(b, cap);
    buf_u64(b, freeb);
    buf_u32(b, 0xFFFFFFFF);     /* FreeSpaceInImages: n/a */
    buf_str(b, "Ascent Goggles Gallery");
    buf_str(b, "Gallery");
}
static void object_info(Buf *b, const Object *o) {
    char date[32];
    fmt_date(o->mtime, date, sizeof date);
    buf_u32(b, STORAGE_ID);
    buf_u16(b, o->format);
    buf_u16(b, 0x0001);         /* ProtectionStatus: read-only */
    buf_u32(b, o->size > 0xFFFFFFFFull ? 0xFFFFFFFFu : (uint32_t)o->size);
    buf_u16(b, 0);              /* ThumbFormat (16-bit, PTP ObjectInfo) */
    buf_u32(b, 0);              /* ThumbCompressedSize */
    buf_u32(b, 0);              /* ThumbPixWidth */
    buf_u32(b, 0);              /* ThumbPixHeight */
    buf_u32(b, 0);              /* ImagePixWidth */
    buf_u32(b, 0);              /* ImagePixHeight */
    buf_u32(b, 0);              /* ImageBitDepth */
    buf_u32(b, o->is_folder ? 0 : FOLDER_HANDLE); /* ParentObject @38 */
    buf_u16(b, o->is_folder ? 0x0001 : 0); /* AssociationType @42 */
    buf_u32(b, 0);              /* AssociationDesc @44 */
    buf_u32(b, 0);              /* SequenceNumber @48; filename @52 */
    buf_str(b, o->name);
    buf_str(b, date);
    buf_str(b, date);
    buf_str(b, "");             /* Keywords */
}
static uint16_t prop_datatype(uint16_t prop) {
    switch (prop) {
    case 0xDC01: case 0xDC0B: return 0x0006; /* UINT32 */
    case 0xDC02: case 0xDC03: case 0xDC05: case 0xDC0D: case 0xDC0E: return 0x0004;
    case 0xDC04: return 0x0008;              /* UINT64 */
    case 0xDC07: case 0xDC08: case 0xDC09: return 0xFFFF; /* STR */
    case 0xDC41: return 0x000A;              /* UINT128 */
    default: return 0;
    }
}
static void prop_value(Buf *b, const Object *o, uint16_t prop) {
    char date[32];
    switch (prop) {
    case 0xDC01: buf_u32(b, STORAGE_ID); break;
    case 0xDC02: buf_u16(b, o->format); break;
    case 0xDC03: buf_u16(b, 0x0001); break;
    case 0xDC04: buf_u64(b, o->size); break;
    case 0xDC05: buf_u16(b, o->is_folder ? 0x0001 : 0); break;
    case 0xDC0D: case 0xDC0E: buf_u16(b, 0); break; /* not hidden/system */
    case 0xDC07: buf_str(b, o->name); break;
    case 0xDC08: case 0xDC09:
        fmt_date(o->mtime, date, sizeof date); buf_str(b, date); break;
    case 0xDC0B: buf_u32(b, o->is_folder ? 0 : FOLDER_HANDLE); break;
    case 0xDC41: /* PersistentUniqueObjectIdentifier: stable per name */
        for (int i = 0; i < 4; i++) {
            uint32_t h = 2166136261u ^ (uint32_t)i;
            for (const char *p = o->name; *p; p++) { h ^= (uint8_t)*p; h *= 16777619u; }
            buf_u32(b, h);
        }
        break;
    }
}
static void prop_desc(Buf *b, uint16_t prop) {
    uint16_t dt = prop_datatype(prop);
    buf_u16(b, prop);
    buf_u16(b, dt);
    buf_u8(b, 0);               /* Get/Set: get only */
    /* Default value, encoded per datatype. */
    switch (dt) {
    case 0x0004: buf_u16(b, prop == 0xDC03 ? 1 : 0); break;
    case 0x0006: buf_u32(b, 0); break;
    case 0x0008: buf_u64(b, 0); break;
    case 0x000A: buf_u64(b, 0); buf_u64(b, 0); break;
    case 0xFFFF: buf_str(b, ""); break;
    }
    buf_u32(b, 0);              /* GroupCode */
    buf_u8(b, 0);               /* FormFlag: none */
}

/* Stream a file (or a slice of it) as a data phase. Returns bytes
 * sent, or -1 on transport error. Sets g_cancel if the host cancels. */
static int64_t send_file_data(uint16_t code, uint32_t txn, const Object *o,
                              uint64_t offset, uint64_t max_bytes) {
    char path[PATH_MAX];
    snprintf(path, sizeof path, "%s/%s", g_gallery, o->name);
    int fd = open(path, O_RDONLY | O_NOFOLLOW | O_CLOEXEC);
    if (fd < 0) return -1;
    struct stat st;
    if (fstat(fd, &st) != 0 || !S_ISREG(st.st_mode)) { close(fd); return -1; }
    uint64_t size = (uint64_t)st.st_size;
    /* Dot 19:47: a recording still growing must not make the data
     * phase longer than the size Explorer was enumerated (o->size);
     * clamp to the enumerated size so expected == metadata. If the
     * file shrank, current size wins. */
    uint64_t limit = size < o->size ? size : o->size;
    if (offset > limit) offset = limit;
    uint64_t avail = limit - offset;
    if (max_bytes < avail) avail = max_bytes;
    if (lseek(fd, (off_t)offset, SEEK_SET) < 0) { close(fd); return -1; }
    uint64_t total = 12 + avail;
    uint8_t hdr[12];
    uint32_t len_field = total > 0xFFFFFFFFull ? 0xFFFFFFFFu : (uint32_t)total;
    hdr[0] = len_field; hdr[1] = len_field >> 8; hdr[2] = len_field >> 16; hdr[3] = len_field >> 24;
    hdr[4] = 2; hdr[5] = 0;
    hdr[6] = code; hdr[7] = code >> 8;
    hdr[8] = txn; hdr[9] = txn >> 8; hdr[10] = txn >> 16; hdr[11] = txn >> 24;
    uint8_t *chunk = malloc(BULK_CHUNK);
    if (!chunk) { close(fd); return -1; }
    uint64_t left = avail, sent = 0;
    unsigned writes = 0; size_t max_write = 0;
    g_cancel = false;
    fprintf(stderr, "cx10-gallery-mtp: send op=%04x txn=%u %s offset=%llu "
            "enumerated=%llu current=%llu expected=%llu\n",
            code, txn, o->name, (unsigned long long)offset,
            (unsigned long long)o->size, (unsigned long long)size,
            (unsigned long long)avail);
    bool first = true;
    while (left || first) {
        if (g_cancel || g_stop) break; /* ep0 thread sets g_cancel */
        /* Dot 19:47: if 8 KiB is a total-write cap, the first write
         * must include the 12-byte header in the budget: first data
         * chunk is at most BULK_CHUNK-12, total write <= 8192. */
        size_t cap = first ? (size_t)(BULK_CHUNK - 12) : (size_t)BULK_CHUNK;
        size_t want = left > cap ? cap : (size_t)left;
        ssize_t r = want ? read(fd, chunk + (first ? 12 : 0), want) : 0;
        if (r < 0) {
            fprintf(stderr, "cx10-gallery-mtp: file read failed %s (%s) "
                    "sent=%llu/%llu\n", o->name, strerror(errno),
                    (unsigned long long)sent, (unsigned long long)avail);
            free(chunk); close(fd); return -1;
        }
        if (want && r == 0) break; /* early EOF: handled below, never OK */
        size_t out_len = (size_t)r;
        if (first) { memcpy(chunk, hdr, 12); out_len += 12; first = false; }
        if (!write_all(g_out, chunk, out_len)) {
            fprintf(stderr, "cx10-gallery-mtp: bulk write failed %s "
                    "sent=%llu/%llu writes=%u max_write=%zu (%s)\n", o->name,
                    (unsigned long long)sent, (unsigned long long)avail,
                    writes, max_write, strerror(errno));
            free(chunk); close(fd); return -1;
        }
        writes++; if (out_len > max_write) max_write = out_len;
        sent += (uint64_t)r;
        left -= (uint64_t)r;
        if (r == 0) break;
    }
    fprintf(stderr, "cx10-gallery-mtp: sent op=%04x txn=%u %s "
            "sent=%llu/%llu writes=%u max_write=%zu cancel=%d\n",
            code, txn, o->name, (unsigned long long)sent,
            (unsigned long long)avail, writes, max_write,
            g_cancel ? 1 : 0);
    free(chunk);
    close(fd);
    if (!g_cancel && sent != avail) {
        /* Dot 19:47: never answer OK after sending fewer bytes than
         * the declared container length; the host is still waiting
         * for the rest, so a response would be eaten as file data.
         * Abort the session instead (caller returns false). */
        fprintf(stderr, "cx10-gallery-mtp: short send %s sent=%llu/%llu, "
                "no OK, aborting session\n", o->name,
                (unsigned long long)sent, (unsigned long long)avail);
        return -1;
    }
    if (len_field == 0xFFFFFFFFu && (total % 512) == 0) {
        ssize_t z = write(g_out, "", 0);
        (void)z;
    }
    return (int64_t)sent;
}

/* ---------- operation dispatch ---------- */
static bool handle_op(uint16_t code, uint32_t txn, const uint32_t *par, int npar) {
    (void)npar;
    Buf b = {0};
    uint16_t rc = RC_OK;
    uint32_t resp_par[5] = {0};
    int resp_npar = 0;
    bool have_data = false;

    switch (code) {
    case 0x1001: /* GetDeviceInfo: allowed without a session */
        device_info(&b); have_data = true; break;
    case 0x1002: /* OpenSession: idempotent. WPD's driver and shell
                  * can both try to open; SessionAlreadyOpen (0x201E)
                  * is spec-correct but a host that treats it as a
                  * failed open shows an empty device. Adopt the new
                  * session id and answer OK (uMTP does the same). */
        scan_gallery();
        g_session_open = true;
        g_session_id = par[0] ? par[0] : 1;
        break;
    case 0x1003: /* CloseSession */
        g_session_open = false;
        break;
    default:
        if (!g_session_open) {
            /* PTP allows GetStorageIDs/GetStorageInfo (and WPD
             * queries device properties) before OpenSession;
             * answering SessionNotOpen there can leave Explorer
             * with a device node and no storage. The gallery is
             * read-only and already exposed, so open an implicit
             * session instead of refusing. */
            fprintf(stderr, "cx10-gallery-mtp: op %04x before OpenSession, implicit session\n", code);
            scan_gallery();
            g_session_open = true;
            g_session_id = 1;
        }
        switch (code) {
        case 0x1004: { /* GetStorageIDs */
            uint32_t ids[] = { STORAGE_ID };
            buf_u32_array(&b, ids, 1); have_data = true; break;
        }
        case 0x1005: /* GetStorageInfo */
            if (par[0] != STORAGE_ID && par[0] != 0xFFFFFFFFu && par[0] != 0) rc = RC_INVALID_STORAGE;
            else { storage_info(&b); have_data = true; }
            break;
        case 0x1006: case 0x1007: { /* GetNumObjects / GetObjectHandles */
            scan_gallery();
            /* par: storage, format, parent. Parent 0 = root (folder),
             * FOLDER_HANDLE = files, 0xFFFFFFFF = all. */
            uint32_t handles[MAX_OBJECTS]; int nh = 0;
            for (int i = 0; i < g_nobjects; i++) {
                Object *o = &g_objects[i];
                uint32_t parent = o->is_folder ? 0 : FOLDER_HANDLE;
                uint32_t want_parent = par[2] == STORAGE_ID ? 0 : par[2];
                if (want_parent != 0xFFFFFFFFu && want_parent != parent) continue;
                if (par[1] != 0 && par[1] != 0xFFFFFFFFu && par[1] != o->format) continue;
                handles[nh++] = o->handle;
            }
            if (code == 0x1006) { resp_par[0] = (uint32_t)nh; resp_npar = 1; }
            else { buf_u32_array(&b, handles, nh); have_data = true; }
            break;
        }
        case 0x1008: { /* GetObjectInfo */
            Object *o = find_object(par[0]);
            if (!o) rc = RC_INVALID_HANDLE;
            else { object_info(&b, o); have_data = true; }
            break;
        }
        case 0x1009: { /* GetObject */
            Object *o = find_object(par[0]);
            if (!o || o->is_folder) { rc = RC_INVALID_HANDLE; break; }
            int64_t sent = send_file_data(code, txn, o, 0, UINT64_MAX);
            free(b.p);
            if (sent < 0) return false;
            fprintf(stderr, "cx10-gallery-mtp: response op=%04x txn=%u rc=%04x sent=%lld\n",
                    code, txn, g_cancel ? RC_TXN_CANCELLED : RC_OK, (long long)sent);
            return send_response(g_cancel ? RC_TXN_CANCELLED : RC_OK, txn, NULL, 0);
        }
        case 0x101B:   /* GetPartialObject: handle, offset, maxBytes */
        case 0x95C1: { /* GetPartialObject64: handle, off_lo, off_hi, maxBytes */
            Object *o = find_object(par[0]);
            if (!o || o->is_folder) { rc = RC_INVALID_HANDLE; break; }
            uint64_t off = code == 0x95C1
                ? ((uint64_t)par[2] << 32) | par[1] : par[1];
            uint32_t maxb = code == 0x95C1 ? par[3] : par[2];
            int64_t sent = send_file_data(code, txn, o, off, maxb);
            free(b.p);
            if (sent < 0) return false;
            resp_par[0] = (uint32_t)sent;
            fprintf(stderr, "cx10-gallery-mtp: response op=%04x txn=%u rc=%04x sent=%lld\n",
                    code, txn, g_cancel ? RC_TXN_CANCELLED : RC_OK, (long long)sent);
            return send_response(g_cancel ? RC_TXN_CANCELLED : RC_OK, txn, resp_par, 1);
        }
        case 0x100A: /* GetThumb: none advertised */
            rc = RC_OP_NOT_SUPPORTED; break;
        case 0x1014: /* GetDevicePropDesc: SyncPartner/FriendlyName */
            if (par[0] != 0xD401 && par[0] != 0xD402) rc = RC_INVALID_DEVPROP;
            else {
                const char *cur = par[0] == 0xD401 ? g_sync_partner : g_friendly_name;
                buf_u16(&b, (uint16_t)par[0]); buf_u16(&b, 0xFFFF); buf_u8(&b, 1);
                buf_str(&b, par[0] == 0xD401 ? "" : "Ascent Goggles Gallery");
                buf_str(&b, cur);
                buf_u8(&b, 0); /* FormFlag none */
                have_data = true;
            }
            break;
        case 0x1015: /* GetDevicePropValue */
            if (par[0] != 0xD401 && par[0] != 0xD402) rc = RC_INVALID_DEVPROP;
            else { buf_str(&b, par[0] == 0xD401 ? g_sync_partner : g_friendly_name); have_data = true; }
            break;
        case 0x1016: { /* SetDevicePropValue: WPD sets these on first
                        * connect; accept in-memory (not persisted,
                        * gallery stays read-only) instead of
                        * OpNotSupported, which can abort WPD setup. */
            if (par[0] != 0xD401 && par[0] != 0xD402) {
                if (!drain_data_phase()) { free(b.p); return false; }
                rc = RC_INVALID_DEVPROP; break;
            }
            uint8_t hdr[4096];
            ssize_t got = read_container(hdr, sizeof hdr);
            if (got < 12) { free(b.p); return false; }
            uint32_t total = rd32(hdr);
            if (total < 12 || total > 4096) { free(b.p); return false; }
            uint8_t *payload = hdr + 12;
            /* PTP string: u8 count incl NUL, UTF-16LE units. */
            char *dst = par[0] == 0xD401 ? g_sync_partner : g_friendly_name;
            size_t dn = 0;
            if (total > 12) {
                int units = payload[0];
                for (int i = 0; i < units && dn < 127; i++) {
                    size_t off = 1 + (size_t)i * 2;
                    if (off + 1 >= total - 12) break;
                    uint16_t u = payload[off] | payload[off + 1] << 8;
                    if (!u) break;
                    dst[dn++] = u < 0x80 ? (char)u : '?';
                }
            }
            dst[dn] = 0;
            fprintf(stderr, "cx10-gallery-mtp: set devprop %04x -> %s\n", par[0], dst);
            break;
        }
        case 0x9801: /* GetObjectPropsSupported */
            buf_u16_array(&b, kProps, sizeof kProps / sizeof kProps[0]);
            have_data = true; break;
        case 0x9802: /* GetObjectPropDesc: prop, format */
            if (!prop_datatype((uint16_t)par[0])) rc = RC_INVALID_PROP;
            else { prop_desc(&b, (uint16_t)par[0]); have_data = true; }
            break;
        case 0x9803: { /* GetObjectPropValue: handle, prop */
            Object *o = find_object(par[0]);
            if (!o) rc = RC_INVALID_HANDLE;
            else if (!prop_datatype((uint16_t)par[1])) rc = RC_INVALID_PROP;
            else { prop_value(&b, o, (uint16_t)par[1]); have_data = true; }
            break;
        }
        case 0x9805: { /* GetObjectPropList: handle, format, prop, group, depth */
            scan_gallery();
            Buf entries = {0};
            uint32_t count = 0;
            for (int i = 0; i < g_nobjects; i++) {
                Object *o = &g_objects[i];
                bool target;
                if (par[0] == 0xFFFFFFFFu) target = true;
                else if (par[0] == 0) /* root: depth 0 = folder only,
                                       * depth >=1 / all = + files */
                    target = o->is_folder || par[4] >= 1;
                else if (par[0] == FOLDER_HANDLE)
                    target = o->is_folder || par[4] >= 1;
                else target = o->handle == par[0];
                if (!target) continue;
                if (par[1] != 0 && par[1] != 0xFFFFFFFFu && par[1] != o->format) continue;
                for (size_t k = 0; k < sizeof kProps / sizeof kProps[0]; k++) {
                    uint16_t prop = kProps[k];
                    if (par[2] != 0xFFFFFFFFu && par[2] != prop) continue;
                    buf_u32(&entries, o->handle);
                    buf_u16(&entries, prop);
                    buf_u16(&entries, prop_datatype(prop));
                    prop_value(&entries, o, prop);
                    count++;
                }
            }
            if (par[0] != 0xFFFFFFFFu && par[0] != 0 && !find_object(par[0])) {
                free(entries.p); rc = RC_INVALID_HANDLE; break;
            }
            buf_u32(&b, count);
            buf_put(&b, entries.p, entries.len);
            free(entries.p);
            have_data = true;
            break;
        }
        case 0x9810: /* GetObjectReferences: none */
            buf_u32_array(&b, NULL, 0); have_data = true; break;
        /* Write side: drain any data phase, then refuse. Read-only. */
        case 0x100C: case 0x100D: case 0x9804: case 0x9806: case 0x9808:
            if (!drain_data_phase()) { free(b.p); return false; }
            rc = RC_ACCESS_DENIED;
            break;
        case 0x100B: /* DeleteObject */
        case 0x1010: /* SendObjectInfo is 0x100C; 0x1010 = InitiateCapture */
        case 0x1019: /* MoveObject */
        case 0x101A: /* CopyObject */
        case 0x100F: /* FormatStore */
            rc = RC_ACCESS_DENIED;
            break;
        default:
            rc = RC_OP_NOT_SUPPORTED;
            break;
        }
        break;
    }
    /* Enumeration ops fire per object (224 files = ~1500 lines) and
     * flooded the 20 KB persistent-log tail the test tool fetches,
     * hiding the r98 copy attempt entirely. Log only failures for
     * those; copy/session ops always log. */
    if (rc != RC_OK || (code != 0x9805 && code != 0x1008 && code != 0x9810))
        fprintf(stderr, "cx10-gallery-mtp: op %04x -> rc %04x data=%zu\n",
                code, rc, have_data ? b.len : (size_t)0);
    bool ok = true;
    if (have_data && rc == RC_OK) ok = send_data(code, txn, &b);
    free(b.p);
    if (!ok) return false;
    return send_response(rc, txn, resp_par, resp_npar);
}

static bool serve(void) {
    while (!g_stop) {
        /* r93: the daemon starts before the gadget is bound and the
         * script soft-disconnects/reconnects after bind to force
         * re-enumeration. Both make the bulk endpoints report
         * HUP/ERR or reads fail before any host session exists.
         * r91/r92 exited on that, so the script's verify saw a dead
         * daemon, rolled back, and the menu fell back to OFF.
         * Stay alive until SIGTERM; a lost host only resets the
         * session. (HOST_TEST keeps EOF = exit for the test child.) */
        if (atomic_exchange(&g_host_reset, false)) {
            /* r109 (Dot 21:28): take-and-clear atomically so a
             * reset queued during the clear is not overwritten. */
            fprintf(stderr, "cx10-gallery-mtp: host reset, session cleared\n");
            g_session_open = false;
            g_cancel = false;
            clear_pushback();
        }
        /* r108: poll bulk only; ep0 has its own thread (polling
         * it here without reading caused busy wakeups). */
        struct pollfd pfds[1] = {
            { .fd = g_in, .events = POLLIN, .revents = 0 },
        };
        int nfds = 1;
        int r = g_pend_len >= 12 ? 1 : poll(pfds, nfds, 1000);
        if (r < 0) { if (errno == EINTR) continue; return false; }
        if (g_pend_len < 12 && !(pfds[0].revents & POLLIN)) {
            if (pfds[0].revents & (POLLHUP | POLLERR)) {
#ifdef HOST_TEST
                return true;
#else
                if (g_session_open)
                    fprintf(stderr, "cx10-gallery-mtp: host gone, session reset\n");
                g_session_open = false;
                g_cancel = false;
                clear_pushback();
                poll(NULL, 0, 100);  /* r108: no HUP busy-spin */
                continue;
#endif
            }
            continue;
        }
        uint8_t hdr[512];
        ssize_t got = read_container(hdr, sizeof hdr);
        if (got < 12) {
#ifdef HOST_TEST
            return true;
#else
            fprintf(stderr, "cx10-gallery-mtp: bulk read failed (%s), session reset\n",
                    strerror(errno));
            g_session_open = false;
            g_cancel = false;
            clear_pushback();
            poll(NULL, 0, 100);
            continue;
#endif
        }
        uint32_t total = rd32(hdr);
        uint16_t type = rd16(hdr + 4);
        uint16_t code = rd16(hdr + 6);
        uint32_t txn = rd32(hdr + 8);
        if (type != 1 || total < 12 || total > 32) {
            fprintf(stderr, "cx10-gallery-mtp: bad container type=%u len=%u, session reset\n", type, total);
#ifdef HOST_TEST
            return true;
#else
            g_session_open = false;
            clear_pushback();
            continue;
#endif
        }
        uint32_t par[5] = {0};
        int npar = (int)((total - 12) / 4);
        if (npar > 5) npar = 5;
        for (int i = 0; i < npar; i++) par[i] = rd32(hdr + 12 + i * 4);
        if (code != 0x9805 && code != 0x1008 && code != 0x9810)
            fprintf(stderr, "cx10-gallery-mtp: op %04x txn=%u par=%08x %08x %08x %08x %08x\n",
                    code, txn, par[0], par[1], par[2], par[3], par[4]);
        if (!handle_op(code, txn, par, npar)) {
#ifdef HOST_TEST
            return true;
#else
            fprintf(stderr, "cx10-gallery-mtp: transport failed on op %04x, session reset\n", code);
            g_session_open = false;
            clear_pushback();
            continue;
#endif
        }
    }
    return true;
}

#ifndef HOST_TEST
/* ---------- FunctionFS setup ---------- */
static void handle_setup(const struct usb_ctrlrequest *s) {
    /* MTP class requests, interface recipient. */
    if ((s->bRequestType & 0x60) == 0x20) { /* class */
        if (s->bRequest == 0x64) { /* Cancel: 6-byte data phase */
            uint8_t buf[6];
            uint16_t want = le16toh(s->wLength);
            if (want > sizeof buf) want = sizeof buf;
            if (want) { ssize_t r = read(g_ep0, buf, want); (void)r; }
            g_cancel = true;
            fprintf(stderr, "cx10-gallery-mtp: cancel requested\n");
            return;
        }
        if (s->bRequest == 0x65) { /* GetExtendedEventData: no
                                    * pending events, same 4-byte
                                    * length+code shape as status.
                                    * Stalling this (r91-r97) is one
                                    * more reason for WPD to abandon
                                    * the session before bulk ops. */
            uint16_t want = le16toh(s->wLength);
            uint8_t buf[4];
            size_t n = device_status_reply(buf);
            if (want < n) n = want;
            ssize_t r = write(g_ep0, buf, n);
            fprintf(stderr, "cx10-gallery-mtp: GetExtendedEventData reply "
                    "%zu bytes write=%zd errno=%d\n", n, r, r < 0 ? errno : 0);
            return;
        }
        if (s->bRequest == 0x66) { /* DeviceReset: ack */
            ssize_t r = write(g_ep0, "", 0); (void)r;
            g_session_open = false;
            g_host_reset = true;
            return;
        }
        if (s->bRequest == 0x67) { /* GetDeviceStatus */
            uint16_t want = le16toh(s->wLength);
            uint8_t buf[4];
            size_t n = device_status_reply(buf);
            if (want < n) n = want;
            ssize_t r = write(g_ep0, buf, n);
            fprintf(stderr, "cx10-gallery-mtp: GetDeviceStatus reply "
                    "%zu bytes write=%zd errno=%d\n", n, r, r < 0 ? errno : 0);
            return;
        }
    }
    /* Anything else: stall by an ep0 transfer that does not match the
     * setup direction. FunctionFS turns that into a protocol stall. */
    if (s->bRequestType & 0x80) { ssize_t r = read(g_ep0, NULL, 0); (void)r; }
    else { ssize_t r = write(g_ep0, NULL, 0); (void)r; }
}

static bool write_descriptors(int ep0) {
    /* Interface + bulk IN + bulk OUT + interrupt IN, FS and HS, plus
     * the MS OS extended-compatibility descriptor that makes Windows
     * bind its MTP driver (CompatibleID "MTP"). */
    /* Endpoint layout is the proven MTP one (Android f_mtp.c and
     * uMTP-Responder FunctionFS: bulk IN 0x81, bulk OUT 0x02,
     * interrupt IN 0x83/28/6, distinct endpoint numbers).
     * r92-r97 used bulk OUT 0x01 + interrupt 0x82 on a mistaken
     * Android alignment: Windows enumerated WPD, bound the driver,
     * registered the DeviceInterfaceGUID and (r97) showed an
     * Explorer node, yet the daemon logged ZERO bulk ops across
     * every test -- GetDeviceStatus control requests arrived,
     * GetDeviceInfo never did, and the node opened empty. */
    static const uint8_t fs_desc[] = {
        9, 4, 0, 0, 3, 6, 1, 1, 1,          /* interface: still-image/MTP */
        7, 5, 0x81, 2, 64, 0, 0,              /* bulk IN */
        7, 5, 0x02, 2, 64, 0, 0,              /* bulk OUT */
        7, 5, 0x83, 3, 28, 0, 6,              /* interrupt IN */
    };
    static const uint8_t hs_desc[] = {
        9, 4, 0, 0, 3, 6, 1, 1, 1,
        7, 5, 0x81, 2, 0, 2, 0,               /* bulk IN 512 */
        7, 5, 0x02, 2, 0, 2, 0,               /* bulk OUT 512 */
        7, 5, 0x83, 3, 28, 0, 6,              /* interrupt IN */
    };
    /* usb_os_desc_header + usb_ext_compat_desc, interface 0. */
    uint8_t os_desc[11 + 24] = {0};
    os_desc[0] = 0;                            /* interface */
    uint32_t dwlen = sizeof os_desc;
    memcpy(os_desc + 1, &dwlen, 4);
    os_desc[5] = 1; os_desc[6] = 0;            /* bcdVersion 1 */
    os_desc[7] = 4; os_desc[8] = 0;            /* wIndex: ext compat */
    os_desc[9] = 1;                            /* bCount */
    os_desc[11] = 0;                           /* bFirstInterfaceNumber */
    os_desc[12] = 1;                           /* Reserved1 (spec: 1) */
    memcpy(os_desc + 13, "MTP", 3);            /* CompatibleID */
    /* SubCompatibleID + Reserved stay zero. */

    /* MS OS extended properties (wIndex 5): DeviceInterfaceGUID.
     * r94 log evidence: Windows enumerated PID_0105 status=OK
     * class=WPD yet the daemon received ZERO MTP operations and
     * Explorer showed no device. The WPD shell namespace keys off
     * the portable-device interface GUID; uMTP-Responder (known
     * to show in Explorer) advertises it, we only sent the
     * extended-compatibility descriptor. Added r95, ASCII-fixed r96. */
    Buf prop = {0};
    build_ms_os_ext_prop(&prop);

    Buf b = {0};
    buf_u32(&b, FUNCTIONFS_DESCRIPTORS_MAGIC_V2);
    buf_u32(&b, 0); /* length, patched below */
    buf_u32(&b, FUNCTIONFS_HAS_FS_DESC | FUNCTIONFS_HAS_HS_DESC |
                FUNCTIONFS_HAS_MS_OS_DESC);
    buf_u32(&b, 4); /* fs_count */
    buf_u32(&b, 4); /* hs_count */
    buf_u32(&b, 2); /* os_count: ext compat + ext properties */
    buf_put(&b, fs_desc, sizeof fs_desc);
    buf_put(&b, hs_desc, sizeof hs_desc);
    buf_put(&b, os_desc, sizeof os_desc);
    buf_put(&b, prop.p, prop.len);
    free(prop.p);
    uint32_t len = (uint32_t)b.len;
    memcpy(b.p + 4, &len, 4);
    bool ok = write_all(ep0, b.p, b.len);
    free(b.p);
    if (!ok) return false;

    Buf s = {0};
    buf_u32(&s, FUNCTIONFS_STRINGS_MAGIC);
    buf_u32(&s, 0);
    buf_u32(&s, 1); /* str_count */
    buf_u32(&s, 1); /* lang_count */
    buf_u16(&s, 0x0409);
    buf_put(&s, "MTP", 4);
    len = (uint32_t)s.len;
    memcpy(s.p + 4, &len, 4);
    ok = write_all(ep0, s.p, s.len);
    free(s.p);
    return ok;
}

int cx10_msc_main(int argc, char **argv);
int main(int argc, char **argv) {
    /* r103: one static binary serves both functions (partition
     * headroom cannot hold a second static daemon). --msc runs
     * the mass-storage responder for iPhone Files. */
    if (argc > 1 && !strcmp(argv[1], "--msc")) {
        argv[1] = argv[0];
        return cx10_msc_main(argc - 1, argv + 1);
    }
    const char *ffs_dir = "/run/ffs-mtp";
    const char *ready = "/run/cx10-usb-gallery.ready";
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
        /* Persistent log (r94): /run vanishes on the reboot that is
         * the only escape when OFF fails, taking the evidence with
         * it. Append to /persist when the script asks for it. */
        int lfd = open(logfile, O_WRONLY | O_CREAT | O_APPEND, 0644);
        if (lfd >= 0) { dup2(lfd, 2); close(lfd); setvbuf(stderr, NULL, _IOLBF, 0); }
    }
    fprintf(stderr, "cx10-gallery-mtp: start gallery=%s ffs=%s\n",
            g_gallery, ffs_dir);

    char path[PATH_MAX];
    snprintf(path, sizeof path, "%s/ep0", ffs_dir);
    g_ep0 = open(path, O_RDWR | O_CLOEXEC);
    if (g_ep0 < 0) { perror("open ep0"); return 1; }
    if (!write_descriptors(g_ep0)) { perror("write descriptors"); return 1; }
    fprintf(stderr, "cx10-gallery-mtp: descriptors written\n");
    snprintf(path, sizeof path, "%s/ep1", ffs_dir);
    g_out = open(path, O_RDWR | O_CLOEXEC);
    if (g_out < 0) perror("open ep1 (bulk IN)");
    snprintf(path, sizeof path, "%s/ep2", ffs_dir);
    g_in = open(path, O_RDWR | O_CLOEXEC);
    if (g_in < 0) perror("open ep2 (bulk OUT)");
    snprintf(path, sizeof path, "%s/ep3", ffs_dir);
    int ep_int = open(path, O_RDWR | O_CLOEXEC);
    if (ep_int < 0) perror("open ep3 (interrupt IN)");
    if (g_in < 0 || g_out < 0 || ep_int < 0) return 1;
    /* r106: bulk OUT non-blocking + independent ep0 thread. */
    int fl = fcntl(g_in, F_GETFL, 0);
    if (fl < 0 || fcntl(g_in, F_SETFL, fl | O_NONBLOCK) < 0)
        fprintf(stderr, "cx10-gallery-mtp: WARN O_NONBLOCK bulk OUT failed (%s)\n",
                strerror(errno));
    pthread_t ep0_tid;
    if (pthread_create(&ep0_tid, NULL, ep0_thread, NULL) != 0) {
        /* Dot 20:52: without the ep0 thread GetDeviceStatus is
         * never answered; do not write ready and fake ON. */
        fprintf(stderr, "cx10-gallery-mtp: ep0 thread create failed, exiting before ready\n");
        return 1;
    }
    pthread_detach(ep0_tid);
    fprintf(stderr, "cx10-gallery-mtp: endpoints open in=%d out=%d int=%d\n",
            g_in, g_out, ep_int);
    scan_gallery();
    fprintf(stderr, "cx10-gallery-mtp: serving %s (%d objects) read-only\n",
            g_gallery, g_nobjects);
    /* Tell the gadget script it may link + bind now. */
    int rfd = open(ready, O_WRONLY | O_CREAT | O_TRUNC, 0644);
    if (rfd >= 0) { dprintf(rfd, "%d\n", (int)getpid()); close(rfd); }
    serve();
    return 0;
}
#else
/* ---------- host test ---------- */
static int g_test_fd;
static void test_send(uint16_t code, uint32_t txn, const uint32_t *par, int npar) {
    uint8_t buf[32];
    uint32_t total = 12 + npar * 4;
    buf[0] = total; buf[1] = total >> 8; buf[2] = total >> 16; buf[3] = total >> 24;
    buf[4] = 1; buf[5] = 0; buf[6] = code; buf[7] = code >> 8;
    buf[8] = txn; buf[9] = txn >> 8; buf[10] = txn >> 16; buf[11] = txn >> 24;
    for (int i = 0; i < npar; i++) {
        buf[12 + i * 4] = par[i]; buf[13 + i * 4] = par[i] >> 8;
        buf[14 + i * 4] = par[i] >> 16; buf[15 + i * 4] = par[i] >> 24;
    }
    if (!write_all(g_test_fd, buf, total)) { perror("test_send"); exit(1); }
}
static void test_send_data(uint16_t code, uint32_t txn, const char *payload) {
    size_t n = strlen(payload);
    uint8_t hdr[12];
    uint32_t total = 12 + (uint32_t)n;
    hdr[0] = total; hdr[1] = total >> 8; hdr[2] = total >> 16; hdr[3] = total >> 24;
    hdr[4] = 2; hdr[5] = 0; hdr[6] = code; hdr[7] = code >> 8;
    hdr[8] = txn; hdr[9] = txn >> 8; hdr[10] = txn >> 16; hdr[11] = txn >> 24;
    write_all(g_test_fd, hdr, 12);
    write_all(g_test_fd, payload, n);
}
/* Read one container; returns type, fills code + payload (malloc'd). */
static int test_recv(uint16_t *code, uint8_t **payload, size_t *plen) {
    uint8_t hdr[12];
    if (!read_all(g_test_fd, hdr, 12)) { fprintf(stderr, "test: EOF\n"); exit(1); }
    uint32_t total = rd32(hdr);
    *code = rd16(hdr + 6);
    *plen = total - 12;
    *payload = malloc(*plen ? *plen : 1);
    if (*plen && !read_all(g_test_fd, *payload, *plen)) exit(1);
    return rd16(hdr + 4);
}
static int failures = 0;
#define CHECK(cond, msg) do { if (!(cond)) { printf("FAIL: %s\n", msg); failures++; } \
                              else printf("ok: %s\n", msg); } while (0)
int main(void) {
    setvbuf(stdout, NULL, _IOLBF, 0);
    char tmpl[] = "/tmp/cx10-gallery-mtp-test-XXXXXX";
    char *dir = mkdtemp(tmpl);
    if (!dir) { perror("mkdtemp"); return 1; }
    snprintf(g_gallery, sizeof g_gallery, "%s", dir);
    char path[PATH_MAX];
    const char *video = "FAKE-MP4-CONTENT-0123456789";
    snprintf(path, sizeof path, "%s/fpvOS_0001.mp4", dir);
    FILE *f = fopen(path, "w"); fputs(video, f); fclose(f);
    /* Big file (>8 KiB chunk, >64 KiB old chunk): r98 Explorer
     * copy failed on the first large data phase. */
    snprintf(path, sizeof path, "%s/fpvOS_0002.mp4", dir);
    f = fopen(path, "wb");
    for (int i = 0; i < 200000; i++) fputc(i * 31 + 7, f);
    fclose(f);
    snprintf(path, sizeof path, "%s/fpvOS_0001.mp4.telemetry.jsonl", dir);
    f = fopen(path, "w"); fputs("{}\n", f); fclose(f);
    snprintf(path, sizeof path, "%s/secret.txt", dir);
    f = fopen(path, "w"); fputs("nope", f); fclose(f);
    snprintf(path, sizeof path, "%s/.thumbs", dir); mkdir(path, 0755);
    snprintf(path, sizeof path, "%s/.thumbs/fpvOS_0001.mp4.jpg", dir);
    f = fopen(path, "w"); fputs("jpg", f); fclose(f);
    snprintf(path, sizeof path, "%s/link.mp4", dir);
    symlink("/etc/passwd", path);

    { uint8_t st[4]; size_t sn = device_status_reply(st);
      CHECK(sn == 4 && st[0] == 4 && st[1] == 0 && st[2] == 0x01 && st[3] == 0x20,
            "GetDeviceStatus reply 04 00 01 20"); }
    { Buf pr = {0}; build_ms_os_ext_prop(&pr);
      CHECK(pr.len == 11 + 73 && rd32(pr.p + 1) == pr.len &&
            rd32(pr.p + 11) == 73 && rd16(pr.p + 11 + 8) == 20 &&
            memcmp(pr.p + 11 + 10, "DeviceInterfaceGUID", 20) == 0 &&
            rd32(pr.p + 11 + 30) == 39 &&
            memcmp(pr.p + 11 + 34, "{6AC27878-A6FA-4155-BA85-F98F491D4F33}", 39) == 0,
            "MS OS ext-prop ASCII name/value lengths");
      free(pr.p); }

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
    uint16_t code; uint8_t *pl; size_t plen; int type;

    test_send(0x1001, 0, NULL, 0); /* GetDeviceInfo, no session */
    type = test_recv(&code, &pl, &plen);
    CHECK(type == 2 && plen > 40, "device info data phase");
    free(pl);
    type = test_recv(&code, &pl, &plen);
    CHECK(type == 3 && code == RC_OK, "device info OK");
    free(pl);

    test_send(0x1004, 20, NULL, 0); /* GetStorageIDs before session (WPD) */
    type = test_recv(&code, &pl, &plen);
    CHECK(type == 2 && plen == 8 && rd32(pl + 4) == STORAGE_ID,
          "storage ids before OpenSession (implicit session)");
    free(pl);
    type = test_recv(&code, &pl, &plen);
    CHECK(code == RC_OK, "pre-session storage ids OK");
    free(pl);

    uint32_t one[] = {1};
    test_send(0x1002, 1, one, 1); /* OpenSession */
    type = test_recv(&code, &pl, &plen);
    CHECK(code == RC_OK, "open session");
    free(pl);

    test_send(0x1002, 21, one, 1); /* OpenSession again: idempotent */
    type = test_recv(&code, &pl, &plen);
    CHECK(code == RC_OK, "second OpenSession OK (not SessionAlreadyOpen)");
    free(pl);

    test_send(0x1004, 2, NULL, 0); /* GetStorageIDs */
    type = test_recv(&code, &pl, &plen);
    CHECK(type == 2 && plen == 8 && rd32(pl) == 1 && rd32(pl + 4) == STORAGE_ID,
          "one storage");
    free(pl);
    type = test_recv(&code, &pl, &plen); free(pl);

    uint32_t par_handles[] = {STORAGE_ID, 0, FOLDER_HANDLE};
    test_send(0x1007, 3, par_handles, 3); /* GetObjectHandles in folder */
    type = test_recv(&code, &pl, &plen);
    CHECK(type == 2 && plen == 16 && rd32(pl) == 3,
          "only mp4s+telemetry visible (txt/thumbs/symlink hidden)");
    uint32_t mp4_handle = rd32(pl + 4);
    uint32_t big_handle = rd32(pl + 12); /* sorted: 0001.mp4, telemetry, 0002.mp4 */
    free(pl);
    type = test_recv(&code, &pl, &plen); free(pl);

    test_send(0x1009, 4, &mp4_handle, 1); /* GetObject */
    type = test_recv(&code, &pl, &plen);
    CHECK(type == 2 && plen == strlen(video) && memcmp(pl, video, plen) == 0,
          "object bytes exact");
    free(pl);
    type = test_recv(&code, &pl, &plen);
    CHECK(code == RC_OK, "get object OK");
    free(pl);

    uint32_t par_partial[] = {mp4_handle, 5, 4};
    test_send(0x101B, 5, par_partial, 3); /* GetPartialObject */
    type = test_recv(&code, &pl, &plen);
    CHECK(plen == 4 && memcmp(pl, video + 5, 4) == 0, "partial object");
    free(pl);
    type = test_recv(&code, &pl, &plen);
    CHECK(code == RC_OK && plen == 4 && rd32(pl) == 4, "partial count param");
    free(pl);

    test_send(0x1009, 23, &big_handle, 1); /* GetObject big file */
    type = test_recv(&code, &pl, &plen);
    { bool bytes_ok = type == 2 && plen == 200000;
      if (bytes_ok) for (size_t i = 0; i < plen; i++)
          if (pl[i] != (uint8_t)(i * 31 + 7)) { bytes_ok = false; break; }
      CHECK(bytes_ok, "big object 200000 bytes exact (8 KiB chunks)"); }
    free(pl);
    type = test_recv(&code, &pl, &plen);
    CHECK(code == RC_OK, "big get object OK");
    free(pl);

    uint32_t par_p64[] = {big_handle, 199990, 0, 100};
    test_send(0x95C1, 24, par_p64, 4); /* GetPartialObject64 */
    type = test_recv(&code, &pl, &plen);
    { bool ok64 = type == 2 && plen == 10;
      if (ok64) for (size_t i = 0; i < plen; i++)
          if (pl[i] != (uint8_t)((199990 + i) * 31 + 7)) { ok64 = false; break; }
      CHECK(ok64, "partial object 64 tail bytes"); }
    free(pl);
    type = test_recv(&code, &pl, &plen);
    CHECK(code == RC_OK && plen == 4 && rd32(pl) == 10, "partial64 count param");
    free(pl);

    uint32_t par_list[] = {FOLDER_HANDLE, 0, 0xFFFFFFFFu, 0, 1};
    test_send(0x9805, 6, par_list, 5); /* GetObjectPropList */
    type = test_recv(&code, &pl, &plen);
    CHECK(type == 2 && plen > 4 && rd32(pl) == 4 * 12, "prop list folder+3 files x12 props");
    free(pl);
    type = test_recv(&code, &pl, &plen); free(pl);

    test_send(0x100B, 7, &mp4_handle, 1); /* DeleteObject: refuse */
    type = test_recv(&code, &pl, &plen);
    CHECK(code == RC_ACCESS_DENIED, "delete refused");
    free(pl);
    snprintf(path, sizeof path, "%s/fpvOS_0001.mp4", dir);
    CHECK(access(path, F_OK) == 0, "file still there after delete attempt");

    uint32_t par_send[] = {STORAGE_ID, FOLDER_HANDLE};
    test_send(0x100C, 8, par_send, 2); /* SendObjectInfo: drain + refuse */
    test_send_data(0x100C, 8, "junk-object-info");
    type = test_recv(&code, &pl, &plen);
    CHECK(code == RC_ACCESS_DENIED, "send object info refused, stream in sync");
    free(pl);

    /* GetObjectInfo layout (Dot): ParentObject @38, AssociationType
     * @42, filename string length @52. */
    test_send(0x1008, 11, &mp4_handle, 1);
    type = test_recv(&code, &pl, &plen);
    CHECK(type == 2 && plen > 52 && rd32(pl + 38) == FOLDER_HANDLE &&
          rd16(pl + 42) == 0 && pl[52] == strlen("fpvOS_0001.mp4") + 1,
          "object info offsets parent/assoc/filename");
    free(pl);
    type = test_recv(&code, &pl, &plen); free(pl);
    uint32_t folder[] = {FOLDER_HANDLE};
    test_send(0x1008, 12, folder, 1);
    type = test_recv(&code, &pl, &plen);
    CHECK(type == 2 && plen > 52 && rd32(pl + 38) == 0 &&
          rd16(pl + 42) == 1 && pl[52] == strlen("Gallery") + 1,
          "folder object info association=1");
    free(pl);
    type = test_recv(&code, &pl, &plen); free(pl);

    uint32_t friendly[] = {0xD402};
    test_send(0x1015, 13, friendly, 1); /* GetDevicePropValue */
    type = test_recv(&code, &pl, &plen);
    CHECK(type == 2 && plen > 2, "friendly name device prop");
    free(pl);
    type = test_recv(&code, &pl, &plen);
    CHECK(code == RC_OK, "friendly name OK");
    free(pl);
    uint32_t par_root[] = {0, 0, 0xFFFFFFFFu, 0, 0};
    test_send(0x9805, 14, par_root, 5); /* GetObjectPropList root */
    type = test_recv(&code, &pl, &plen);
    CHECK(type == 2 && plen > 4 && rd32(pl) == 12, "prop list root = folder only");
    free(pl);
    type = test_recv(&code, &pl, &plen); free(pl);

    uint32_t syncp[] = {0xD401};
    test_send(0x1016, 15, syncp, 1); /* SetDevicePropValue SyncPartner */
    {
        uint8_t ds[12 + 1 + 6];
        uint32_t tot = sizeof ds;
        ds[0]=tot; ds[1]=tot>>8; ds[2]=0; ds[3]=0; ds[4]=2; ds[5]=0;
        ds[6]=0x16; ds[7]=0x10; ds[8]=15; ds[9]=0; ds[10]=0; ds[11]=0;
        ds[12]=3; ds[13]='P'; ds[14]=0; ds[15]='C'; ds[16]=0; ds[17]=0; ds[18]=0;
        write_all(g_test_fd, ds, sizeof ds);
    }
    type = test_recv(&code, &pl, &plen);
    CHECK(code == RC_OK, "set sync partner accepted");
    free(pl);
    test_send(0x1015, 16, syncp, 1);
    type = test_recv(&code, &pl, &plen);
    CHECK(type == 2 && plen == 7 && pl[0] == 3 && pl[1] == 'P',
          "sync partner read back");
    free(pl);
    type = test_recv(&code, &pl, &plen); free(pl);

    uint32_t par_root1[] = {0, 0, 0xFFFFFFFFu, 0, 1};
    test_send(0x9805, 22, par_root1, 5); /* root prop list depth 1 */
    type = test_recv(&code, &pl, &plen);
    CHECK(type == 2 && plen > 4 && rd32(pl) == 4 * 12,
          "prop list root depth1 = folder+files");
    free(pl);
    type = test_recv(&code, &pl, &plen); free(pl);

    uint32_t bogus[] = {9999};
    test_send(0x1008, 9, bogus, 1); /* GetObjectInfo bad handle */
    type = test_recv(&code, &pl, &plen);
    CHECK(code == RC_INVALID_HANDLE, "bad handle refused");
    free(pl);

    test_send(0x1003, 10, NULL, 0); /* CloseSession */
    type = test_recv(&code, &pl, &plen);
    CHECK(code == RC_OK, "close session");
    free(pl);
    close(g_test_fd);
    int status;
    waitpid(pid, &status, 0);
    printf(failures ? "HOST TEST FAILED (%d)\n" : "HOST TEST PASS\n", failures);
    return failures ? 1 : 0;
}
#endif
