#define _GNU_SOURCE
#include <dlfcn.h>
#include <fcntl.h>
#include <sys/ioctl.h>
#include <mtd/mtd-user.h>
#include <stdarg.h>
#include <stdlib.h>
#include <string.h>
#include <sys/stat.h>
#include <unistd.h>
static int (*real_open)(const char *, int, ...);
static int (*real_ioctl)(int, unsigned long, ...);
int open(const char *path, int flags, ...) {
    mode_t mode = 0;
    if (flags & (O_CREAT | O_TMPFILE)) { va_list ap; va_start(ap, flags); mode = va_arg(ap, mode_t); va_end(ap); }
    if (!real_open) real_open = dlsym(RTLD_NEXT, "open");
    const char *model = getenv("MOCK_MODEL");
    if (model && !strcmp(path, "/proc/device-tree/model")) path = model;
    return real_open(path, flags, mode);
}
int ioctl(int fd, unsigned long req, ...) {
    va_list ap; va_start(ap, req); void *arg = va_arg(ap, void *); va_end(ap);
    if (!real_ioctl) real_ioctl = dlsym(RTLD_NEXT, "ioctl");
    if (req == MEMGETINFO) {
        struct mtd_info_user *info = arg; struct stat st;
        if (fstat(fd, &st)) return -1;
        memset(info, 0, sizeof(*info));
        info->type = MTD_NANDFLASH; info->flags = MTD_WRITEABLE;
        info->size = (unsigned)st.st_size; info->erasesize = 0x20000;
        info->writesize = 2048; info->oobsize = 128;
        return 0;
    }
    if (req == MEMGETBADBLOCK) return 0;
    if (req == ECCGETSTATS) { memset(arg, 0, sizeof(struct mtd_ecc_stats)); return 0; }
    if (req == MEMERASE) {
        struct erase_info_user *e = arg;
        static unsigned char ff[0x20000];
        memset(ff, 0xff, sizeof(ff));
        unsigned done = 0;
        while (done < e->length) {
            unsigned n = e->length - done; if (n > sizeof(ff)) n = sizeof(ff);
            if (pwrite(fd, ff, n, e->start + done) != (ssize_t)n) return -1;
            done += n;
        }
        return 0;
    }
    return real_ioctl(fd, req, arg);
}
