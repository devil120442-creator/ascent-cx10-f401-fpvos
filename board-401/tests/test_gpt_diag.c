/* SPDX-License-Identifier: GPL-2.0-or-later */
/* Host unit test for the CX10 GPT diagnostic replay in the ascent-f401
 * backend (upstream-integration/patches/backends/ascent-f401/nand.c).
 * Synthetic GPT records only; no hardware, no writes. Verifies that
 * diag_gpt() names the same stage ar9311_stock_bank() refuses at, that
 * valid records still pass, and that every diagnostic fits the 59-char
 * receiver helper_reason limit.
 *
 * Build & run (from the fpvOS-ascent-goggles directory):
 *   gcc -Wall -Wextra -Werror \
 *     -I$HOME/workspace/.fpvos-build/br-external/package/fpvos-update/src \
 *     board-401/tests/test_gpt_diag.c -o /tmp/test_gpt_diag && /tmp/test_gpt_diag
 * The -I path supplies fpvos-bytes.h / ar9311-gpt.h, exactly as the
 * Buildroot backend.mk compiles nand.c. Diagnostics exist only in the
 * ascent-f401 backend; the shared layout.h verdict logic is unchanged,
 * so the upstream tools/fpvos-update/tests sim (ascent-vrx) does not
 * cover this code — this test does. */
#define main fpvos_nand_main
#include "../../upstream-integration/patches/backends/ascent-f401/nand.c"
#undef main
#include <assert.h>

static unsigned char records[2][AR9311_GPT_BYTES];
static int checks;

static void fix_crc(unsigned char *g)
{
	unsigned char *h = g + 512;
	fpvos_put_le32(h + 88, fpvos_crc32(g + 1024, 16384));
	fpvos_put_le32(h + 16, 0);
	fpvos_put_le32(h + 16, fpvos_crc32(h, 92));
}

static void make_record(unsigned slot, unsigned gen, unsigned active,
			unsigned long long last)
{
	unsigned char *g = records[slot];
	unsigned char *h = g + 512;
	static const char *names[] = {"kernel", "dtb", "userapp0", "userapp1"};
	static const unsigned offsets[] = {0xb40000, 0x1140000, 0x11a0000, 0x26a0000};
	static const unsigned sizes[] = {0x600000, 0x60000, 0x1500000, 0x1500000};
	memset(g, 0, AR9311_GPT_BYTES);
	memcpy(h, "EFI PART", 8);
	fpvos_put_le32(h + 8, 0x10000);
	fpvos_put_le32(h + 12, 92);
	fpvos_put_le32(h + 20, gen); /* vendor generation field */
	fpvos_put_le64(h + 24, slot ? last : 1);
	fpvos_put_le64(h + 32, slot ? 1 : last);
	fpvos_put_le64(h + 40, 0xc00);
	fpvos_put_le64(h + 48, last - 0x21);
	fpvos_put_le64(h + 72, 2);
	fpvos_put_le32(h + 80, 128);
	fpvos_put_le32(h + 84, 128);
	for (unsigned j = 0; j < 4; j++) {
		unsigned char *e = g + 1024 + j * 128;
		fpvos_put_le64(e + 32, offsets[j] / 512);
		fpvos_put_le64(e + 40, (offsets[j] + sizes[j]) / 512 - 1);
		if (j < 2 || j - 2 == active)
			fpvos_put_le64(e + 48, 1ULL << 47);
		for (unsigned k = 0; names[j][k]; k++)
			e[56 + 2 * k] = names[j][k];
	}
	fix_crc(g);
}

static void both_valid(unsigned gen0, unsigned gen1, unsigned active)
{
	make_record(0, gen0, active, 0x3f7ff);
	make_record(1, gen1, active, 0x3f7ff);
}

static void expect_ok(unsigned want_bank, const char *what)
{
	unsigned bank = 99;
	assert(ar9311_stock_bank(records, &bank) == 0);
	assert(bank == want_bank);
	printf("PASS ok   %s (bank %u)\n", what, bank);
	checks++;
}

static void expect_diag(const char *prefix, const char *what)
{
	unsigned bank = 99;
	assert(ar9311_stock_bank(records, &bank) != 0);
	assert(bank == 99); /* untouched on failure */
	gpt_diag[0] = 0;
	diag_gpt(records);
	assert(strlen(gpt_diag) <= 59);
	if (strncmp(gpt_diag, prefix, strlen(prefix))) {
		fprintf(stderr, "FAIL %s: diag '%s', want prefix '%s'\n",
			what, gpt_diag, prefix);
		exit(1);
	}
	printf("PASS diag %s -> %s\n", what, gpt_diag);
	checks++;
}

int main(void)
{
	/* Valid baselines: verdicts the diagnostic must never disturb. */
	both_valid(5, 5, 0);
	expect_ok(0, "both valid, equal gen, userapp0 active");
	both_valid(5, 6, 1);
	expect_ok(1, "slot1 newer gen, userapp1 active");
	make_record(0, 5, 0, 0x3f7ff);
	memset(records[1], 0xff, AR9311_GPT_BYTES);
	expect_ok(0, "slot1 erased (all ff)");
	make_record(0, 5, 0, 0x3ffff);
	make_record(1, 5, 0, 0x3ffff);
	expect_ok(0, "last LBA 0x3ffff geometry");

	/* Erased / garbage records. */
	memset(records, 0xff, sizeof(records));
	expect_diag("CX10D G v0 f3", "both erased");
	memset(records, 0, sizeof(records));
	expect_diag("CX10D D v0 f0", "both zeroed");

	/* Header field failure with CRCs repaired: geometry, not corruption. */
	make_record(0, 5, 0, 0x3f7ff);
	fpvos_put_le64(records[0] + 512 + 40, 0x800); /* first usable */
	fix_crc(records[0]);
	memset(records[1], 0xff, AR9311_GPT_BYTES);
	expect_diag("CX10D H0 v0 f2 m040 c3 x800", "first-usable mismatch");

	/* Magic failure in slot0 refuses even though slot1 is valid. */
	both_valid(5, 5, 0);
	records[0][512] = 'X';
	fix_crc(records[0]);
	expect_diag("CX10D H0 v2 f0 m001 c3", "slot0 magic bad, slot1 valid");

	/* CRC failures, fields otherwise exact. */
	make_record(0, 5, 0, 0x3f7ff);
	records[0][1024 + 10 * 128 + 56] = 'z'; /* unused entry: entries CRC */
	memset(records[1], 0xff, AR9311_GPT_BYTES);
	expect_diag("CX10D C0 v0 f2 c1", "entries CRC bad");
	make_record(0, 5, 0, 0x3f7ff);
	fpvos_put_le32(records[0] + 512 + 20, 6); /* gen without CRC repair */
	memset(records[1], 0xff, AR9311_GPT_BYTES);
	expect_diag("CX10D C0 v0 f2 c2", "header CRC bad");

	/* Equal generation, entries disagree on the active bank. */
	make_record(0, 5, 0, 0x3f7ff);
	make_record(1, 5, 1, 0x3f7ff);
	expect_diag("CX10D N v3 g5/5 di2", "generation conflict");

	/* Entry-stage failures on the selected record. */
	make_record(0, 5, 0, 0x3f7ff);
	fpvos_put_le64(records[0] + 1024 + 32, 0xb40000 / 512 + 1);
	fix_crc(records[0]);
	memset(records[1], 0xff, AR9311_GPT_BYTES);
	expect_diag("CX10D E1 s0 j0 i0 r2", "kernel begin mismatch");

	make_record(0, 5, 0, 0x3f7ff);
	fpvos_put_le64(records[0] + 1024 + 48, 0); /* kernel disabled */
	fix_crc(records[0]);
	memset(records[1], 0xff, AR9311_GPT_BYTES);
	expect_diag("CX10D E1 s0 j0 i0 r8", "kernel disabled");

	make_record(0, 5, 0, 0x3f7ff);
	memcpy(records[0] + 1024 + 4 * 128, records[0] + 1024, 128);
	fix_crc(records[0]);
	memset(records[1], 0xff, AR9311_GPT_BYTES);
	expect_diag("CX10D E1 s0 j0 i4 r1", "duplicate kernel entry");

	make_record(0, 5, 0, 0x3f7ff);
	records[0][1024 + 128 + 56] = 'x'; /* dtb -> xtb */
	fix_crc(records[0]);
	memset(records[1], 0xff, AR9311_GPT_BYTES);
	expect_diag("CX10D E2 s0 fd a1", "dtb missing");

	make_record(0, 5, 0, 0x3f7ff);
	fpvos_put_le64(records[0] + 1024 + 3 * 128 + 48, 1ULL << 47);
	fix_crc(records[0]);
	memset(records[1], 0xff, AR9311_GPT_BYTES);
	expect_diag("CX10D E2 s0 ff a3", "both userapp enabled");

	make_record(0, 5, 0, 0x3f7ff);
	fpvos_put_le64(records[0] + 1024 + 2 * 128 + 48, 0);
	fix_crc(records[0]);
	memset(records[1], 0xff, AR9311_GPT_BYTES);
	expect_diag("CX10D E2 s0 ff a0", "no userapp enabled");

	make_record(0, 5, 0, 0x3f7ff);
	records[0][1024 + 57] = 1; /* name high byte */
	fix_crc(records[0]);
	memset(records[1], 0xff, AR9311_GPT_BYTES);
	expect_diag("CX10D E0 s0 i0 j0 b01", "name high byte set");

	/* Newer slot1 selected; its entry error is the reported one. */
	both_valid(5, 6, 0);
	records[1][1024 + 128 + 56] = 'x';
	fix_crc(records[1]);
	expect_diag("CX10D E2 s1 fd a1", "slot1 selected, dtb missing");

	printf("gpt-diag: %d checks PASS\n", checks);
	return 0;
}
