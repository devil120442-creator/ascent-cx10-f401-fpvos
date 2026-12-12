/* SPDX-License-Identifier: GPL-2.0-or-later */
/* DRAFT — host-side only, NOT verified on hardware, DO NOT APPLY DIRECTLY.
 * 草稿、主機端、待實機 GPT 驗證、不可直接套用。
 * Upstream reference: fpvOS commit 61f4aaa (~/workspace/fpvOS-upstream, read-only).
 * No U-Boot password bypass, no brute force, no USB RAM/download-mode entry.
 * Do not claim this is flashable or verified until live GPT reads and the
 * three hardware conflicts are settled (see backends/ascent-f401/README.md).
 * 
 * Product strings changed (see README.md). UNCHANGED on purpose: parts[] offsets/sizes, stock_mtd_prefix, GPT layout logic, stock_root() vendor offsets, OTRA/UBI handling. OPEN QUESTIONS, do not paper over: (1) fpvOS model string is board-401/dts/ascent-f401.dts model "Caddx Ascent Goggles F401 V2.0 (CX10)" — must match the DTS actually built. (2) BOARD_TYPE gate is now "Gnd" because CX10 18.21.17 app.version literally says BOARD_TYPE=Gnd (VRX says Gnd485); "Gnd" is a WEAKER discriminator — verify on live hardware that no other Gnd board shares it before trusting this gate. (3) stock_mtd_prefix kept verbatim: CX10 stock DTB bootargs carries no mtdparts string, so whether live /proc/cmdline contains this exact map is UNVERIFIED — needs a live read. (4) The "fpvos,ar9311-partitions" DTB marker check is kept: board-401 DTS declares it. */
/* SPDX-License-Identifier: GPL-2.0-or-later */
/* Gnd401 NAND backend: only kernel, DTB, and the inactive userapp region.
 * The boot chain, GPT, active vendor rootfs and vendor data are never writable
 * through this program. First implementation refuses existing bad blocks.
 */
#define _GNU_SOURCE
#include <dirent.h>
#include <errno.h>
#include <fcntl.h>
#include <mtd/mtd-user.h>
#include <signal.h>
#include <stdarg.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/file.h>
#include <sys/ioctl.h>
#include <sys/stat.h>
#include <sys/statvfs.h>
#include <sys/wait.h>
#include <sys/utsname.h>
#include <unistd.h>
#include "layout.h"
#include "stock-root.h"

#define BLOCK 0x20000U
#define PAGE 2048U
#define DATA_START (2 * BLOCK)
#ifndef WORK
#define WORK "/run/fpvos-update"
#endif
#ifndef ROOT_IMAGES
#define ROOT_IMAGES "/run/fpvos-root"
#endif
#ifndef VERIFY_PROGRAM
/* Verify with this same binary (argv[0] dispatch in main.c), never the
 * installed /usr/libexec/fpvos-update-verify: an uploaded backend may carry
 * a different board profile than the running rootfs (lou A/B: goggles-l.dtb
 * vs ascent-f401.dtb), and the installed verifier then rejects a package
 * this backend's own verify accepted -- install failed before any write
 * on 2026-12-12. The writer and the verifier must be one binary. */
#define VERIFY_PROGRAM "/proc/self/exe"
#endif
struct part {
	const char *name;
	uint32_t offset, size;
	int fd;
	/* Nonzero when the kernel exposes no partition devices and this
	 * part is a range of the whole-flash MTD (CX10 recovery kernel
	 * without the bank-aware partition parser: only mtd0 "spi0.0").
	 * All device offsets add base; bounds stay relative to size. */
	uint32_t base;
};
static struct part parts[] = {
    {"boot-protected", 0, 0xb40000, -1, 0},
    {"kernel", 0xb40000, 0x600000, -1, 0},
    {"dtb", 0x1140000, 0x60000, -1, 0},
    {"fpvos", 0x26a0000, 0x1500000, -1, 0},
};
static unsigned char buffer[BLOCK], comparison[BLOCK];
/* Stock exposes the same physical ranges through cmdline partitions. */
static int stock_runtime;
static unsigned stock_bank;
static const char stock_mtd_prefix[] =
    "mtdparts=spi32766.1:256k@0(spl0),256k(spl1),256k(spl2),256k(spl3),"
    "256k(gpt0),256k(gpt1),512K(vendor),6M(factory),512K(bl31),384K(env0),"
    "384K(env1),1M(uboot0),1M(uboot1),6M(kernel),384K(dtb),21M(userapp0),21M(userapp1),"
    "22M(usr_data0),22M(usr_data1),22M(fpv_data)";
static void progress(unsigned percent, int state, const char *text)
{
	FILE *f = fopen(WORK "/status.new", "w");
	if (!f)
		return;
	fprintf(f, "%u %d %s\n", percent, state, text);
	fflush(f);
	fsync(fileno(f));
	fclose(f);
	rename(WORK "/status.new", WORK "/status");
}
static int exact(int fd, void *data, size_t len, off_t at, int writing)
{
	unsigned char *p = data;
	while (len) {
		ssize_t n = writing ? pwrite(fd, p, len, at) : pread(fd, p, len, at);
		if (n < 0 && errno == EINTR)
			continue;
		if (n <= 0)
			return -1;
		p += n;
		len -= n;
		at += n;
	}
	return 0;
}
static int exact_part(struct part *p, void *data, size_t len, off_t at,
		      int writing)
{
	return exact(p->fd, data, len, (off_t)p->base + at, writing);
}
static int read_text(const char *path, char *out, size_t size)
{
	int fd = open(path, O_RDONLY | O_CLOEXEC);
	if (fd < 0)
		return -1;
	ssize_t n = read(fd, out, size - 1);
	close(fd);
	if (n <= 0)
		return -1;
	out[n] = 0;
	out[strcspn(out, "\n")] = 0;
	return 0;
}
/* CX10 GPT diagnostics (2026-12-12): read-only replay of the exact checks
 * above/below, used ONLY to explain a refusal. It never changes a verdict:
 * layout()/open_part() still fail exactly where they failed before, and no
 * write path is reachable on a GPT that was not confirmed. The first stderr
 * line is capped at 59 chars because the receiver forwards only that much
 * (helper_reason[60]) to the flasher log. Codes (hex unless noted):
 *   O1 s<stock> e<errno>            /sys/class/mtd cannot be opened
 *   O2 s<stock> n<mtd count,dec>    parts[0] name not found
 *   O3 s<stock> m<0|1> [off<hex>]   offset attr unreadable(m0)/mismatch(m1)
 *   O4 s<stock> dup                 duplicate parts[0] name
 *   O5 s<stock> id<n> e<errno>      /dev/mtd<n> open failed
 *   O6 s<stock> id<n> e<errno>      MEMGETINFO ioctl failed
 *   O7 s<stock> t<type> sz er wr o fl   MTD geometry mismatch (actual values)
 *   B  s<slot> at<off> r<ret> e<errno>  bad block (r1) / query error (r-1)
 *   R  s<slot> at<off> n<bytes,dec> e<errno>  GPT record read failed (e0=EOF)
 *   G  v<valid mask> f<all-ff mask> both records invalid and erased (all ff)
 *   D  v0 f0 m<m0>/<m1> c<c0>/<c1> L<last0>/<last1>
 *                                   both records invalid, neither erased
 *   H<slot> v f m<mask> c<crc> x<first bad field> L<last> U<first>/<last usable>
 *                                   one record invalid (non-ff), header fields bad
 *   C<slot> v f c<crc> L<last> g<gen0>/<gen1>
 *                                   one record invalid (non-ff), fields ok, CRC bad
 *   N  v3 g<gen>/<gen> di<entry,dec> equal generation, entries differ
 *   E0 s<sel> i<entry> j<char> b<byte> f<found> a<active>  name high byte set
 *   E1 s<sel> j<name idx> i<entry> r<reason> f a b<begin> e<end> en<0|1> ah<attr>>48>
 *                                   named entry dup/begin/end/disabled (r bits 1/2/4/8)
 *   E2 s<sel> f<found> a<active> g<gen0>/<gen1>  final found/active mismatch
 * Header mask m bits: 1 magic, 2 rev, 4 last-LBA, 8 header-size, 16 my-LBA,
 * 32 alt-LBA, 64 first-usable, 128 last-usable, 256 entries-LBA,
 * 512 entry-count, 1024 entry-size. CRC mask c bits: 1 header CRC ok,
 * 2 entries CRC ok (computed even when header fields fail, for evidence).
 * v/f/found/active are bit masks (found: kernel1 dtb2 userapp0 4 userapp1 8;
 * active: userapp0 1 userapp1 2). LBA values are the low 24 bits, x the low
 * 32 bits (magic: first 4 bytes as hex). */
static char gpt_diag[60];
static void diag_set(const char *fmt, ...)
{
	va_list ap;
	va_start(ap, fmt);
	vsnprintf(gpt_diag, sizeof(gpt_diag), fmt, ap);
	va_end(ap);
}
static unsigned diag_header_mask(const unsigned char *g, unsigned slot,
				 unsigned *crc_ok, unsigned long long *first_bad)
{
	const unsigned char *h = g + 512;
	unsigned long long last = ar9311_gpt_last(g, slot);
	unsigned mask = 0;
	*first_bad = 0;
#define DIAG_FIELD(bit, bad, value) do { if (bad) { \
		if (!mask) { *first_bad = (value); } mask |= (bit); } } while (0)
	DIAG_FIELD(1, memcmp(h, "EFI PART", 8),
		   (unsigned long long)h[0] << 24 | (unsigned long long)h[1] << 16 |
		   (unsigned long long)h[2] << 8 | h[3]);
	DIAG_FIELD(2, fpvos_get_le32(h + 8) != 0x10000, fpvos_get_le32(h + 8));
	DIAG_FIELD(4, last != 0x3f7ffU && last != 0x3ffffU, last);
	DIAG_FIELD(8, fpvos_get_le32(h + 12) != 92, fpvos_get_le32(h + 12));
	DIAG_FIELD(16, fpvos_get_le64(h + 24) != (slot ? last : 1U),
		   fpvos_get_le64(h + 24));
	DIAG_FIELD(32, fpvos_get_le64(h + 32) != (slot ? 1U : last),
		   fpvos_get_le64(h + 32));
	DIAG_FIELD(64, fpvos_get_le64(h + 40) != 0xc00, fpvos_get_le64(h + 40));
	DIAG_FIELD(128, fpvos_get_le64(h + 48) != last - 0x21,
		   fpvos_get_le64(h + 48));
	DIAG_FIELD(256, fpvos_get_le64(h + 72) != 2 &&
		   (!slot || fpvos_get_le64(h + 72) != last - 0x20),
		   fpvos_get_le64(h + 72));
	DIAG_FIELD(512, fpvos_get_le32(h + 80) != 128, fpvos_get_le32(h + 80));
	DIAG_FIELD(1024, fpvos_get_le32(h + 84) != 128, fpvos_get_le32(h + 84));
#undef DIAG_FIELD
	unsigned char copy[92];
	for (unsigned i = 0; i < sizeof(copy); i++) copy[i] = h[i];
	unsigned saved = fpvos_get_le32(copy + 16);
	for (unsigned i = 16; i < 20; i++) copy[i] = 0;
	*crc_ok = (fpvos_crc32(copy, sizeof(copy)) == saved ? 1 : 0) |
		  (fpvos_crc32(g + 1024, 16384) == fpvos_get_le32(h + 88) ? 2 : 0);
	return mask;
}
/* Replay ar9311_stock_bank() after it refused, to name the failing stage.
 * Must stay a faithful mirror: same order, same constants, no side effects. */
static void diag_gpt(const unsigned char records[2][AR9311_GPT_BYTES])
{
	unsigned valid_mask = 0, ff_mask = 0, masks[2], crcs[2];
	unsigned long long first_bad[2];
	for (unsigned slot = 0; slot < 2; slot++) {
		if (ar9311_gpt_valid(records[slot], slot)) valid_mask |= 1U << slot;
		unsigned all_ff = 1;
		for (unsigned i = 0; i < AR9311_GPT_BYTES; i++)
			if (records[slot][i] != 0xff) { all_ff = 0; break; }
		if (all_ff) ff_mask |= 1U << slot;
		masks[slot] = diag_header_mask(records[slot], slot, &crcs[slot],
					       &first_bad[slot]);
	}
	unsigned gen0 = fpvos_get_le32(records[0] + 532);
	unsigned gen1 = fpvos_get_le32(records[1] + 532);
	if (!valid_mask && ff_mask == 3) {
		diag_set("CX10D G v%x f%x", valid_mask, ff_mask);
		return;
	}
	if (!valid_mask && !ff_mask) {
		diag_set("CX10D D v%x f%x m%03x/%03x c%x/%x L%llx/%llx",
			 valid_mask, ff_mask, masks[0], masks[1], crcs[0], crcs[1],
			 ar9311_gpt_last(records[0], 0) & 0xffffff,
			 ar9311_gpt_last(records[1], 1) & 0xffffff);
		return;
	}
	for (unsigned slot = 0; slot < 2; slot++) {
		if ((valid_mask & (1U << slot)) || (ff_mask & (1U << slot)))
			continue;
		/* First invalid, non-erased record: where the original returns. */
		const unsigned char *h = records[slot] + 512;
		if (masks[slot])
			diag_set("CX10D H%u v%x f%x m%03x c%x x%llx L%llx U%llx/%llx",
				 slot, valid_mask, ff_mask, masks[slot], crcs[slot],
				 first_bad[slot] & 0xffffffffULL,
				 ar9311_gpt_last(records[slot], slot) & 0xffffff,
				 fpvos_get_le64(h + 40) & 0xffffff,
				 fpvos_get_le64(h + 48) & 0xffffff);
		else
			diag_set("CX10D C%u v%x f%x c%x L%llx g%x/%x",
				 slot, valid_mask, ff_mask, crcs[slot],
				 ar9311_gpt_last(records[slot], slot) & 0xffffff,
				 gen0, gen1);
		return;
	}
	if (valid_mask == 3 && gen0 == gen1 &&
	    memcmp(records[0] + 1024, records[1] + 1024, 16384)) {
		unsigned di = 0;
		while (di < 128 && !memcmp(records[0] + 1024 + di * 128,
					   records[1] + 1024 + di * 128, 128))
			di++;
		diag_set("CX10D N v%x g%x/%x di%u", valid_mask, gen0, gen1, di);
		return;
	}
	unsigned selected = (valid_mask & 2) &&
		(!(valid_mask & 1) || gen1 > gen0);
	const unsigned char *g = records[selected];
	const char *names[] = {"kernel", "dtb", "userapp0", "userapp1"};
	const unsigned offsets[] = {0xb40000, 0x1140000, 0x11a0000, 0x26a0000};
	const unsigned sizes[] = {0x600000, 0x60000, 0x1500000, 0x1500000};
	unsigned found = 0, active = 0;
	for (unsigned i = 0; i < 128; i++) {
		const unsigned char *e = g + 1024 + i * 128;
		char name[37] = {0};
		for (unsigned j = 0; j < 36; j++) {
			if (e[56 + 2 * j + 1]) {
				diag_set("CX10D E0 s%u i%u j%u b%02x f%x a%x",
					 selected, i, j, e[56 + 2 * j + 1],
					 found, active);
				return;
			}
			name[j] = e[56 + 2 * j];
		}
		for (unsigned j = 0; j < 4; j++) if (!strcmp(name, names[j])) {
			unsigned long long begin = fpvos_get_le64(e + 32);
			unsigned long long end = fpvos_get_le64(e + 40);
			unsigned long long attr = fpvos_get_le64(e + 48);
			unsigned enabled = !!(attr & (1ULL << 47));
			unsigned reason = ((found & (1U << j)) ? 1 : 0) |
				(begin != offsets[j] / 512 ? 2 : 0) |
				(end != (offsets[j] + sizes[j]) / 512 - 1 ? 4 : 0) |
				(j < 2 && !enabled ? 8 : 0);
			if (reason) {
				diag_set("CX10D E1 s%u j%u i%u r%x f%x a%x "
					 "b%llx e%llx en%u ah%llx",
					 selected, j, i, reason, found, active,
					 begin & 0xffffff, end & 0xffffff, enabled,
					 attr >> 48);
				return;
			}
			found |= 1U << j;
			if (j >= 2 && enabled) active |= 1U << (j - 2);
		}
	}
	diag_set("CX10D E2 s%u f%x a%x g%x/%x", selected, found, active, gen0, gen1);
}
static int open_part(struct part *p, int writing)
{
	int diag = p == &parts[0];
	DIR *d = opendir("/sys/class/mtd");
	if (!d) {
		if (diag) diag_set("CX10D O1 s%u e%d", stock_runtime, errno);
		return -1;
	}
	struct dirent *e;
	char path[256], text[128], node[128] = {0};
	unsigned scanned = 0, node_id = 0;
	int whole_flash = 0;
	while ((e = readdir(d))) {
		unsigned id;
		char extra;
		if (sscanf(e->d_name, "mtd%u%c", &id, &extra) != 1)
			continue;
		scanned++;
		snprintf(path, sizeof(path), "/sys/class/mtd/mtd%u/name", id);
		const char *name = stock_runtime && p == &parts[0] ? "spi32766.1"
			: stock_runtime && p == &parts[3] ? (stock_bank ? "userapp0" : "userapp1") : p->name;
		if (read_text(path, text, sizeof(text)) || strcmp(text, name))
			continue;
		if (node[0]) {
			if (diag) diag_set("CX10D O4 s%u dup", stock_runtime);
			closedir(d);
			return -1;
		}
		snprintf(path, sizeof(path), "/sys/class/mtd/mtd%u/offset", id);
		int offset_result = read_text(path, text, sizeof(text));
		/* 4.9 lacks the offset attribute. Only the exact checked cmdline map
		 * may supply offsets there; never fall back on an unknown runtime. */
		if ((offset_result && !stock_runtime) ||
		    (!offset_result && strtoull(text, NULL, 0) != p->offset)) {
			if (diag && offset_result)
				diag_set("CX10D O3 s%u m0", stock_runtime);
			else if (diag)
				diag_set("CX10D O3 s%u m1 off%llx", stock_runtime,
					 strtoull(text, NULL, 0));
			closedir(d);
			return -1;
		}
		node_id = id;
		snprintf(node, sizeof(node), "/dev/mtd%u", id);
	}
	closedir(d);
	if (!node[0] && !stock_runtime) {
		/* Whole-flash fallback (evidence: CX10 recovery diag
		 * 2026-12-12, only mtd0 "spi0.0" 0x8000000, no partition
		 * devices). Accept exactly one MTD device whose name is a
		 * whole-flash name and whose geometry is checked below;
		 * this part then addresses its range by base offset.
		 * GPT/bank checks in layout() are unchanged. */
		d = opendir("/sys/class/mtd");
		if (!d)
			return -1;
		unsigned whole = 0, total = 0;
		while ((e = readdir(d))) {
			unsigned id;
			char extra;
			if (sscanf(e->d_name, "mtd%u%c", &id, &extra) != 1)
				continue;
			total++;
			snprintf(path, sizeof(path), "/sys/class/mtd/mtd%u/name", id);
			if (read_text(path, text, sizeof(text)) ||
			    (strcmp(text, "spi0.0") && strcmp(text, "spi32766.1")))
				continue;
			/* A whole-flash device must start at physical 0. */
			snprintf(path, sizeof(path), "/sys/class/mtd/mtd%u/offset", id);
			if (!read_text(path, text, sizeof(text)) &&
			    strtoull(text, NULL, 0) != 0)
				continue;
			whole++;
			node_id = id;
			snprintf(node, sizeof(node), "/dev/mtd%u", id);
		}
		closedir(d);
		/* Only when it is the sole MTD device: never mix partition
		 * devices with whole-flash addressing in one run. */
		if (whole != 1 || total != 1)
			node[0] = 0;
		else {
			p->base = p->offset;
			whole_flash = 1;
		}
	}
	if (!node[0]) {
		if (diag) diag_set("CX10D O2 s%u n%u", stock_runtime, scanned);
		return -1;
	}
	p->fd = open(node, (writing ? O_RDWR : O_RDONLY) | O_SYNC | O_CLOEXEC);
	if (p->fd < 0) {
		if (diag)
			diag_set("CX10D O5 s%u id%u e%d", stock_runtime, node_id, errno);
		return -1;
	}
	struct mtd_info_user info;
	uint32_t device_size = (stock_runtime && p == &parts[0]) || whole_flash ? 0x8000000 : p->size;
	if (ioctl(p->fd, MEMGETINFO, &info)) {
		if (diag)
			diag_set("CX10D O6 s%u id%u e%d", stock_runtime, node_id, errno);
		return -1;
	}
	if (info.type != MTD_NANDFLASH || info.size != device_size ||
	    info.erasesize != BLOCK || info.writesize != PAGE || info.oobsize != 128 ||
	    (writing && !(info.flags & MTD_WRITEABLE))) {
		if (diag)
			diag_set("CX10D O7 s%u t%u sz%x er%x wr%x o%x fl%x",
				 stock_runtime, info.type, info.size, info.erasesize,
				 info.writesize, info.oobsize, info.flags);
		return -1;
	}
	return 0;
}
/* Check only ranges that an operation actually uses. In particular, boot must
 * not depend on unused tail blocks. Writers still refuse bad blocks instead
 * of silently inventing a remapping incompatible with the installed layout. */
static int good_range(struct part *p, uint32_t start, uint32_t size)
{
	if (start > p->size || size > p->size - start) return -1;
	for (loff_t at = (loff_t)p->base + start - start % BLOCK; at < (loff_t)p->base + start + size; at += BLOCK) {
		if (ioctl(p->fd, MEMGETBADBLOCK, &at)) {
			fprintf(stderr, "%s: bad block/query error at 0x%llx\n", p->name,
				(unsigned long long)at);
			return -1;
		}
	}
	return 0;
}
static int board(void)
{
	char model[128], cmdline[4096], line[256];
	if (read_text("/proc/device-tree/model", model, sizeof(model))) return 0;
	if (!strcmp(model, "Caddx Ascent Goggles F401 V2.0 (CX10)") ||
	    !strcmp(model, "Caddx Goggles L (AR9311)")) return 1; /* lou build DTB model; same CX10 hardware */
	struct utsname uts;
	if (strcmp(model, "Artosyn, Proxima Development Board") || uname(&uts) ||
	    (strcmp(uts.release, "4.9.38") && strncmp(uts.release, "4.9.38-", 7)) ||
	    read_text("/proc/cmdline", cmdline, sizeof(cmdline))) return 0;
	const char *map = strstr(cmdline, stock_mtd_prefix);
	if (!map || (map != cmdline && map[-1] != ' ') ||
	    (map[sizeof(stock_mtd_prefix)-1] != ',' && map[sizeof(stock_mtd_prefix)-1] != ' ' &&
	     map[sizeof(stock_mtd_prefix)-1] != '\0')) return 0;
	FILE *version = fopen("/etc/app.version", "r");
	if (!version) return 0;
	unsigned found = 0;
	while (fgets(line, sizeof(line), version))
		if (!strcmp(line, "BOARD_TYPE=Gnd\n")) found++;
	fclose(version);
	if (found != 1) return 0;
	stock_runtime = 1;
	return 1;
}

int fpvos_stock_runtime_valid(void)
{
	return board() && stock_runtime;
}

static int writable_ubi_detached(void)
{
	DIR *d = opendir("/sys/class/ubi");
	if (!d) return errno == ENOENT ? 0 : -1;
	struct dirent *e;
	int result = 0;
	while ((e = readdir(d))) {
		unsigned id, mtd; char extra, path[256], text[128];
		if (sscanf(e->d_name, "ubi%u%c", &id, &extra) != 1) continue;
		snprintf(path, sizeof(path), "/sys/class/ubi/ubi%u/mtd_num", id);
		if (read_text(path, text, sizeof(text)) || sscanf(text, "%u%c", &mtd, &extra) != 1) { result = -1; break; }
		snprintf(path, sizeof(path), "/sys/class/mtd/mtd%u/name", mtd);
		if (read_text(path, text, sizeof(text))) { result = -1; break; }
		/* OTA preparation unmounts stock data volumes without detaching
		 * their UBI devices. These named ranges are never write targets. */
		int preserved = stock_runtime
			? (!strcmp(text, "userapp0") || !strcmp(text, "factory") || !strcmp(text, "vendor") ||
			   !strcmp(text, "usr_data0") || !strcmp(text, "usr_data1") || !strcmp(text, "fpv_data"))
			: (!strcmp(text, "vendor-rootfs") || !strcmp(text, "vendor-data"));
		if (stock_runtime && !strcmp(text, stock_bank ? "userapp1" : "userapp0")) preserved = 1;
		/* Never allow either an unknown attachment or the destination bank. */
		if (stock_runtime && !strcmp(text, stock_bank ? "userapp0" : "userapp1")) preserved = 0;
		if (!preserved) {
			fprintf(stderr, "unsafe attached UBI device ubi%u on %s; no writes\n", id, text);
			result = -1; break;
		}
	}
	closedir(d);
	return result;
}
static int layout(void)
{
	unsigned char records[2][AR9311_GPT_BYTES];
	for (unsigned slot = 0; slot < 2; slot++) {
		uint32_t start = 0x100000 + slot * 0x40000;
		/* Same range good_range() checked, but quiet: its stderr line
		 * would otherwise precede (and hide) the CX10D diagnostic. */
		for (loff_t at = (loff_t)parts[0].base + start - start % BLOCK;
		     at < (loff_t)parts[0].base + start + (loff_t)sizeof(records[slot]); at += BLOCK) {
			errno = 0;
			int bad = ioctl(parts[0].fd, MEMGETBADBLOCK, &at);
			if (bad) {
				diag_set("CX10D B s%u at%llx r%d e%d", slot,
					 (unsigned long long)at, bad, errno);
				return -1;
			}
		}
		size_t done = 0;
		while (done < sizeof(records[slot])) {
			ssize_t n = pread(parts[0].fd, records[slot] + done,
					  sizeof(records[slot]) - done,
					  (off_t)parts[0].base + start + done);
			if (n < 0 && errno == EINTR)
				continue;
			if (n <= 0) {
				diag_set("CX10D R s%u at%x n%zu e%d", slot, start,
					 done, n < 0 ? errno : 0);
				return -1;
			}
			done += n;
		}
	}
	if (ar9311_stock_bank(records, &stock_bank)) {
		diag_gpt(records);
		return -1;
	}
	parts[3].offset = stock_bank ? 0x11a0000 : 0x26a0000;
	return 0;
}
static int verify(const char *package, const char *directory)
{
	pid_t p = fork();
	int status;
	if (p < 0)
		return -1;
	if (!p) {
		execl(VERIFY_PROGRAM, "fpvos-update-verify", package,
		      directory, (char *)NULL);
		_exit(127);
	}
	while (waitpid(p, &status, 0) < 0)
		if (errno != EINTR)
			return -1;
	return WIFEXITED(status) && WEXITSTATUS(status) == 0 ? 0 : -1;
}
static int export_range(struct part *p, uint32_t start, uint32_t size, const char *file)
{
	if (good_range(p, start, size))
		return -1;
	int out = open(file, O_WRONLY | O_CREAT | O_EXCL | O_CLOEXEC, 0600);
	if (out < 0)
		return -1;
	int result = -1;
	struct mtd_ecc_stats before, after;
	if (ioctl(p->fd, ECCGETSTATS, &before))
		goto done;
	for (uint32_t at = 0; at < size;) {
		size_t n = size - at;
		if (n > BLOCK)
			n = BLOCK;
		if (exact_part(p, buffer, n, start + at, 0) || exact(out, buffer, n, at, 1))
			goto done;
		at += n;
	}
	if (ioctl(p->fd, ECCGETSTATS, &after) || after.failed != before.failed || fsync(out))
		goto done;
	result = 0;
done:
	close(out);
	return result;
}
static int compare_range(struct part *p, uint32_t start, const char *file)
{
	int f = open(file, O_RDONLY | O_NOFOLLOW | O_CLOEXEC);
	struct stat st;
	int result = -1;
	if (f < 0)
		return -1;
	if (fstat(f, &st) || !S_ISREG(st.st_mode) || st.st_size < 0 || start > p->size ||
	    (uint64_t)st.st_size > p->size - start || good_range(p, start, st.st_size))
		goto done;
	struct mtd_ecc_stats before, after;
	if (ioctl(p->fd, ECCGETSTATS, &before))
		goto done;
	for (off_t at = 0; at < st.st_size;) {
		size_t n = st.st_size - at;
		if (n > BLOCK)
			n = BLOCK;
		if (exact(f, buffer, n, at, 0) || exact_part(p, comparison, n, start + at, 0) ||
		    memcmp(buffer, comparison, n))
			goto done;
		at += n;
	}
	if (ioctl(p->fd, ECCGETSTATS, &after) || after.failed != before.failed)
		goto done;
	result = 0;
done:
	close(f);
	return result;
}
static int write_image(struct part *p, uint32_t start, const char *file, int header_last)
{
	int f = open(file, O_RDONLY | O_NOFOLLOW | O_CLOEXEC);
	struct stat st;
	int result = -1;
	if (f < 0)
		return -1;
	if (fstat(f, &st) || !S_ISREG(st.st_mode) || st.st_size <= 0 || start % BLOCK ||
	    p->size % BLOCK || (uint64_t)p->base + p->size > 0x8000000U ||
	    start >= p->size || (uint64_t)st.st_size > p->size - start)
		goto done;
	if (good_range(p, start, p->size - start)) goto done;
	for (uint32_t at = start; at < p->size; at += BLOCK) {
		struct erase_info_user erase = {.start = p->base + at, .length = BLOCK};
		if (ioctl(p->fd, MEMERASE, &erase))
			goto done;
	}
	uint32_t blocks = ((uint64_t)st.st_size + BLOCK - 1) / BLOCK;
	for (uint32_t iteration = 0; iteration < blocks; iteration++) {
		uint32_t block = header_last ? (iteration + 1) % blocks : iteration;
		uint32_t pos = block * BLOCK;
		size_t n = st.st_size - pos;
		if (n > BLOCK)
			n = BLOCK;
		memset(buffer, 0xff, sizeof(buffer));
		if (exact(f, buffer, n, pos, 0))
			goto done;
		for (uint32_t page = 0; page < n; page += PAGE) {
			unsigned i;
			for (i = 0; i < PAGE; i++)
				if (buffer[page + i] != 0xff)
					break;
			if (i == PAGE)
				continue;
			if (exact_part(p, buffer + page, PAGE, start + pos + page, 1))
				goto done;
		}
	}
	result = compare_range(p, start, file);
done:
	close(f);
	return result;
}
static int control_read(uint64_t *sequence, unsigned *mode, int *slot)
{
	if (good_range(&parts[3], 0, DATA_START)) return -2;
	*sequence = 0;
	*mode = 0;
	*slot = -1;
	for (int i = 0; i < 2; i++) {
		unsigned char record[PAGE];
		if (exact_part(&parts[3], record, PAGE, i * BLOCK, 0))
			return -2;
		if (memcmp(record, "FPVOCTL1", 8))
			continue;
		uint32_t saved = fpvos_get_le32(record + 20);
		fpvos_put_le32(record + 20, 0);
		if (fpvos_crc32(record, PAGE) != saved || fpvos_get_le32(record + 16) > 1)
			continue;
		uint64_t seq = fpvos_get_le64(record + 8);
		if (!seq)
			continue;
		if (*slot >= 0 && seq == *sequence)
			return -2;
		if (seq > *sequence) {
			*sequence = seq;
			*mode = fpvos_get_le32(record + 16);
			*slot = i;
		}
	}
	return *slot < 0 ? -1 : 0;
}
static int control_write(unsigned mode)
{
	uint64_t seq;
	unsigned old;
	int slot;
	int read_result = control_read(&seq, &old, &slot);
	/* Only an intact but uninitialized control area may start a sequence.
	 * Read errors or conflicting records must never trigger an erase. */
	if (read_result < -1)
		return -1;
	if (read_result) {
		seq = 0;
		slot = 1;
	}
	if (seq == UINT64_MAX)
		return -1;
	int next = slot ^ 1;
	unsigned char record[PAGE];
	memset(record, 0xff, sizeof(record));
	memcpy(record, "FPVOCTL1", 8);
	fpvos_put_le64(record + 8, seq + 1);
	fpvos_put_le32(record + 16, mode);
	fpvos_put_le32(record + 20, 0);
	fpvos_put_le32(record + 20, fpvos_crc32(record, PAGE));
	struct erase_info_user erase = {.start = parts[3].base + next * BLOCK, .length = BLOCK};
	if (ioctl(parts[3].fd, MEMERASE, &erase) ||
	    exact_part(&parts[3], record, PAGE, next * BLOCK, 1) ||
	    exact_part(&parts[3], comparison, PAGE, next * BLOCK, 0) ||
	    memcmp(record, comparison, PAGE))
		return -1;
	return 0;
}
static int header(const char *path, unsigned char h[512])
{
	int f = open(path, O_RDONLY | O_NOFOLLOW | O_CLOEXEC);
	if (f < 0)
		return -1;
	int r = exact(f, h, 512, 0, 0);
	close(f);
	return r;
}
static int boot(void)
{
	uint64_t sequence;
	unsigned mode;
	int slot;
	if (control_read(&sequence, &mode, &slot))
		return 11;
	if (mode) {
		if (control_write(0))
			fprintf(stderr, "clean flag not consumed; next boot may remain clean\n");
		return 10;
	}
	unsigned char h[512];
	if (good_range(&parts[3], DATA_START, 512) ||
	    exact_part(&parts[3], h, 512, DATA_START, 0) || memcmp(h, "FPVOSUP1", 8) || fpvos_get_le32(h + 88))
		return 11;
	uint32_t len = fpvos_get_le32(h + 16);
	if (len < 512 || len > parts[3].size - DATA_START)
		return 11;
	uint32_t saved = fpvos_get_le32(h + 508);
	fpvos_put_le32(h + 508, 0);
	if (fpvos_crc32(h, 512) != saved)
		return 11;
	if (mkdir(ROOT_IMAGES, 0700))
		return 11;
	if (export_range(&parts[3], DATA_START, len, WORK "/boot.fwu") ||
	    verify(WORK "/boot.fwu", ROOT_IMAGES) ||
	    compare_range(&parts[1], 0, ROOT_IMAGES "/kernel.img") ||
	    compare_range(&parts[2], 0, ROOT_IMAGES "/goggles-l.dtb"))
		return 11;

	unlink(ROOT_IMAGES "/kernel.img");
	unlink(ROOT_IMAGES "/goggles-l.dtb");
	return 0;
}
/* Own a private snapshot before verification. A receiver restart may unlink or
 * replace staging, and another process can still hold a writable staging fd.
 * Opening that fd once alone would not protect against in-place modification.
 * Only this transaction uses the 0400 copy inside its private directory. */
static int snapshot_package(const char *source, const char *copy)
{
	int in = open(source, O_RDONLY | O_NOFOLLOW | O_CLOEXEC | O_NONBLOCK);
	if (in < 0) return -1;
	struct stat st;
	int out = -1, result = -1;
	struct statvfs space;
	if (fstat(in, &st) || !S_ISREG(st.st_mode) || st.st_size < 512 ||
	    (uint64_t)st.st_size > parts[3].size - DATA_START ||
	    statvfs(WORK, &space) ||
	    space.f_bavail * (uint64_t)space.f_frsize < (uint64_t)st.st_size + 32U * 1024 * 1024)
		goto done;
	out = open(copy, O_WRONLY | O_CREAT | O_EXCL | O_NOFOLLOW | O_CLOEXEC, 0600);
	if (out < 0) goto done;
	for (off_t at = 0; at < st.st_size;) {
		size_t n = st.st_size - at;
		if (n > BLOCK) n = BLOCK;
		if (exact(in, buffer, n, at, 0) || exact(out, buffer, n, at, 1)) goto done;
		at += n;
	}
	if (fsync(out) || fchmod(out, 0400)) goto done;
	result = 0;
done:
	if (out >= 0) close(out);
	close(in);
	if (result) unlink(copy);
	return result;
}
static int install(const char *source)
{
	char dir[] = WORK "/install.XXXXXX";
	if (!mkdtemp(dir))
		return -1;
	char package[256], kernel[256], dtb[256], backups[3][256];
	int changed[3] = {0}, result = -1;
	snprintf(package, sizeof(package), "%s/package.fwu", dir);
	snprintf(kernel, sizeof(kernel), "%s/kernel.img", dir);
	snprintf(dtb, sizeof(dtb), "%s/goggles-l.dtb", dir);
	for (unsigned i = 0; i < 3; i++)
		snprintf(backups[i], sizeof(backups[i]), "%s/before-%u", dir, i);
	if (snapshot_package(source, package) || verify(package, dir))
		goto done;
	unsigned char h[512];
	if (header(package, h))
		goto done;
	unsigned kind = fpvos_get_le32(h + 88);
	if (kind > 1)
		goto done;
	/* Legacy fpvOS trees hard-code the opposite bank mapping. Do not install
	 * one on stock bank 1 and strand the device in an incompatible recovery.
	 * The verifier has already checked the complete DTB structure and hash. */
	if (!kind && stock_bank) {
		static const char marker[] = "fpvos,ar9311-partitions";
		struct stat st;
		int f = open(dtb, O_RDONLY | O_NOFOLLOW | O_CLOEXEC);
		unsigned char *data = NULL;
		int compatible = f >= 0 && !fstat(f, &st) && st.st_size > 0 &&
			st.st_size <= parts[2].size && (data = malloc(st.st_size)) &&
			!exact(f, data, st.st_size, 0, 0) && memmem(data, st.st_size, marker, sizeof(marker));
		free(data);
		if (f >= 0) close(f);
		if (!compatible) {
			fprintf(stderr, "stock userapp1 requires a bank-aware fpvOS device tree; no writes\n");
			goto done;
		}
	}
	/* Check every region we will erase before touching any NAND. Restore
	 * packages do not read, erase or program the inactive rootfs/control area. */
	if (good_range(&parts[1], 0, parts[1].size) ||
	    good_range(&parts[2], 0, parts[2].size) ||
	    (!kind && good_range(&parts[3], 0, parts[3].size))) goto done;
	struct statvfs space;
	if (statvfs(WORK, &space) || space.f_bavail * (uint64_t)space.f_frsize < 32U * 1024 * 1024)
		goto done;
	progress(5, 3, "backing up affected NAND regions in RAM");
	if (export_range(&parts[1], 0, parts[1].size, backups[0]) ||
	    export_range(&parts[2], 0, parts[2].size, backups[1]) ||
	    (!kind && export_range(&parts[3], DATA_START, parts[3].size - DATA_START, backups[2])))
		goto done;
	if (!kind) {
		progress(25, 3, "writing fpvOS root bundle");
		changed[2] = 1;
		if (write_image(&parts[3], DATA_START, package, 1))
			goto restore;
	}
	progress(60, 3, "writing device tree");
	changed[1] = 1;
	if (write_image(&parts[2], 0, dtb, 0))
		goto restore;
	progress(75, 3, "writing kernel");
	changed[0] = 1;
	if (write_image(&parts[1], 0, kernel, 0))
		goto restore;
	if (!kind && control_write(0))
		goto restore;
	progress(100, 4,
		 kind ? "vendor kernel restored; reboot required"
		      : "fpvOS installed; reboot required");
	result = 0;
	goto done;
restore:
	progress(0, -1, "write failed; restoring saved regions");
	for (unsigned i = 0; i < 3; i++)
		if (changed[i]) {
			unsigned part = i == 2 ? 3 : i + 1;
			uint32_t start = i == 2 ? DATA_START : 0;
			if (write_image(&parts[part], start, backups[i], i == 2)) {
				progress(0, -2,
					 "restoration failed; KEEP POWER ON; use USB RAM recovery");
				return -2;
			}
		}
	progress(0, -1, "update failed; previous affected regions restored");
done:
	/* Retain evidence only after a write attempt; rejected uploads must not
	 * accumulate private snapshots and extracted images in scarce tmpfs. */
	if (!result || !(changed[0] || changed[1] || changed[2])) {
		for (unsigned i = 0; i < 3; i++)
			unlink(backups[i]);
		unlink(package);
		unlink(kernel);
		unlink(dtb);
		char root[256];
		snprintf(root, sizeof(root), "%s/rootfs.cpio.uboot", dir);
		unlink(root);
		rmdir(dir);
	}
	return result;
}
static int bad_block(int fd, off_t at)
{
	loff_t where = at;
	return ioctl(fd, MEMGETBADBLOCK, &where) != 0;
}
/* stock-root: the SHA-256 of the stock system on the stock bank (fpvOS's
 * read-only vendor-rootfs), printed and kept in WORK/stock-root for the
 * receiver's STOCK_ROOT. */
static int stock_root(void)
{
	struct part vendor = {"vendor-rootfs", stock_bank ? 0x26a0000 : 0x11a0000, 0x1500000, -1, 0};
	if (open_part(&vendor, 0)) {
		fprintf(stderr, "stock bank: vendor-rootfs not found\n");
		return -1;
	}
	const char *squashfs = WORK "/stock-root.sqfs";
	FILE *out = fopen(squashfs, "we");
	int result = out ? ar9311_stock_root(vendor.fd, vendor.base, vendor.size, bad_block, out) : -1;
	if (out)
		fclose(out);
	close(vendor.fd);
	char hex[80] = {0};
	if (!result) {
		FILE *sum = popen("sha256sum " WORK "/stock-root.sqfs", "r");
		if (!sum || !fgets(hex, sizeof(hex), sum) || strspn(hex, "0123456789abcdef") != 64)
			result = -1;
		if (sum)
			pclose(sum);
	}
	unlink(squashfs);
	if (result) {
		fprintf(stderr, "stock bank: could not fingerprint its system\n");
		return -1;
	}
	hex[64] = 0;
	FILE *f = fopen(WORK "/stock-root.new", "we");
	if (!f || fprintf(f, "%s\n", hex) < 0 || fclose(f) || rename(WORK "/stock-root.new", WORK "/stock-root"))
		return -1;
	printf("%s\n", hex);
	return 0;
}
int main(int argc, char **argv)
{
	if (argc < 2 || argc > 3 || !board() || geteuid()) {
		fprintf(stderr, "Gnd401 root-only NAND backend\n");
		return 2;
	}
	int is_install = !strcmp(argv[1], "install");
	int is_boot = !strcmp(argv[1], "boot");
	int is_clean = !strcmp(argv[1], "clean");
	int is_preflight = !strcmp(argv[1], "preflight");
	int is_stock_root = !strcmp(argv[1], "stock-root");
	if ((!is_install && !is_boot && !is_clean && !is_preflight && !is_stock_root) || (is_install != (argc == 3)) ||
	    (stock_runtime && (is_boot || is_clean || is_stock_root)))
		return 2;
	umask(077);
	mkdir(WORK, 0700);
	int lock = open(WORK "/install.lock", O_RDWR | O_CREAT | O_NOFOLLOW | O_CLOEXEC, 0600);
	if (lock < 0 || flock(lock, LOCK_EX | LOCK_NB)) {
		fprintf(stderr, "NAND operation already active\n");
		return 1;
	}
	/* Discover the selected stock bank before opening the inactive destination.
	 * GPT is only ever read through the protected descriptor. */
	if (open_part(&parts[0], 0) || layout()) {
		if (gpt_diag[0])
			fprintf(stderr, "%s\n", gpt_diag);
		fprintf(stderr, "invalid GPT geometry/CRC/generation/bank selection; no writes\n");
		return 1;
	}
	for (unsigned i = 1; i < 4; i++)
		if (open_part(&parts[i], !is_preflight && !is_stock_root && (i == 3 || (is_install && i != 0)))) {
			fprintf(stderr,
				"NAND geometry/name/offset/bad-block preflight failed: %s\n",
				parts[i].name);
			return 1;
		}
	/* stock-root only reads the stock bank: the settings volume fpvOS keeps
	 * attached in normal mode (fpv_data, S46kestrel-state) may stay so. */
	if (!is_stock_root && writable_ubi_detached()) {
		fprintf(stderr, "unsafe UBI attachment; no writes\n");
		return 1;
	}
	int result;
	if (is_preflight) {
		/* Recovery readiness checks identity, layout, geometry and UBI
		 * ownership, not the health of a still-unknown operation's ranges.
		 * Even damaged control/header blocks must not prevent a vendor
		 * restore, which never accesses the fpvOS bank. Boot/clean check
		 * their reads and install checks all erase ranges before writing. */
		printf("Gnd401 %s NAND layout verified; stock=userapp%u fpvOS=userapp%u; no writes\n",
		       stock_runtime ? "stock" : "fpvOS", stock_bank, stock_bank ^ 1);
		result = 0;
	} else if (is_stock_root) {
		result = stock_root();
	} else if (is_install) {
		signal(SIGHUP, SIG_IGN);
		signal(SIGINT, SIG_IGN);
		signal(SIGTERM, SIG_IGN);
		signal(SIGPIPE, SIG_IGN);
		result = install(argv[2]);
	} else if (is_clean)
		result = control_write(1);
	else
		result = boot();
	for (unsigned i = 0; i < 4; i++)
		close(parts[i].fd);
	close(lock);
	if (result < 0) {
		fprintf(stderr, "NAND operation failed\n");
		return 1;
	}
	return result;
}
