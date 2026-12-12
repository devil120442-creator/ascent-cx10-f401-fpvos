// SPDX-License-Identifier: GPL-2.0
/*
 * GM8827C TTL/BT.1120-to-LVDS bridge I2C configuration driver
 * (CX10 / F401 board 401, DRAFT, host-verified build only).
 *
 * The CX10 display path is 16-bit BT.1120 parallel VO -> GM8827C ->
 * LVDS LCD; the SoC MIPI-DSI host is not used (stock boot log
 * vo_init_bt1120). This driver is therefore NOT a DRM bridge and
 * does not attach to DSI: it is a standalone I2C client that only
 * performs the stock bridge register configuration. Scanout is
 * owned by artosyn_vo (profile ascent-f401-bt1120) plus the
 * fixed-mode panel driver; LCD rails/bias/backlight/PDWN timing is
 * replayed by userspace (S45ascent-f401-panel, stock run.sh order).
 *
 * Evidence: board-401/gm8827c-init.json (detect reg 0x0000 = 0x4401,
 * pre-sequence, 15-entry table, final 2-byte write 00 08, from
 * stock 18.21.17 libmpp_service.so). The table below is GENERATED
 * by gen-gm8827c-table.py; do not hand-edit it.
 *
 * D1 UNVERIFIED -- bus/address: the DT node sits at the candidate
 * i2c4/0x39 (stock i2cdetect shows 0x39 next to the known 0x3e LCD
 * bias IC; identity unproven). Safety strategy, by design:
 *   1. Probe first READS detect register 0x0000 (2-byte pointer).
 *   2. The init table is sent ONLY if the read returns 0x4401.
 *   3. Any error/mismatch logs a warning and probe still returns
 *      success: a wrong candidate receives no table writes and
 *      boot/display bring-up is never blocked by this driver.
 * Residual risk: the detect read itself is issued to whatever
 * answers at 0x39; if the real bridge lives elsewhere it stays
 * unconfigured (strap defaults may or may not suffice -- unknown).
 * Confirm with a logic analyser on i2c4 (watch for the 15-entry
 * table at boot) before treating 0x39 as fact.
 *
 * D2 UNVERIFIED -- PDWN: GPIO20 primary (stock run.sh normal boot),
 * GPIO68 conflict (clean-mode script) recorded in the DTS. This
 * driver never drives PDWN; the DTS hog + S45 script own it.
 *
 * Wire format (stock): 4-byte big-endian [reg_hi, reg_lo, val_hi,
 * val_lo] writes, readback-compare after every write, final raw
 * 2-byte write 00 08. Regmap is 16/16-bit, no cache. Endianness
 * assumption is from stock code analysis, UNVERIFIED on hardware.
 *
 * Compatible "corpro,gm8827c" is tentative (CORPRO silkscreen);
 * no DT bindings document exists yet -- add one with D1 results.
 */
#include <linux/errno.h>
#include <linux/i2c.h>
#include <linux/kernel.h>
#include <linux/module.h>
#include <linux/regmap.h>

struct gm8827c_reg {
	u16 reg;
	u16 val;
};

/* BEGIN GENERATED GM8827C INIT TABLE (do not hand-edit; run gen-gm8827c-table.py) */
/* Detect: read reg 0x0000 (2 bytes, big-endian) must return 0x4401. */
#define GM8827C_DETECT_REG		0x0000
#define GM8827C_DETECT_VALUE		0x4401

/* Pre-sequence: reg 0x0002 = 0x0010, then = 0x0000. */
static const struct gm8827c_reg gm8827c_pre_sequence[] = {
	{ 0x0002, 0x0010 },
	{ 0x0002, 0x0000 },
};

/* Init table: 15 entries, each written then read back and compared. */
#define GM8827C_INIT_TABLE_SIZE		ARRAY_SIZE(gm8827c_init_table)
static const struct gm8827c_reg gm8827c_init_table[] = {
	{ 0x0002, 0x0001 },	/*  0 */
	{ 0x0002, 0x0000 },	/*  1 */
	{ 0x0016, 0x50af },	/*  2 */
	{ 0x0018, 0x0a13 },	/*  3 */
	{ 0x0020, 0x002a },	/*  4 */
	{ 0x000c, 0x0101 },	/*  5 */
	{ 0x0022, 0x0840 },	/*  6 */
	{ 0x0004, 0x0047 },	/*  7 */
	{ 0x0008, 0x0000 },	/*  8 */
	{ 0x0006, 0x0062 },	/*  9 */
	{ 0x0060, 0x8009 },	/* 10 */
	{ 0x000e, 0xfff0 },	/* 11 */
	{ 0x0010, 0x0000 },	/* 12 */
	{ 0x0014, 0x0006 },	/* 13 */
	{ 0x0066, 0x00ff },	/* 14 */
};

/* Post-sequence: final 2-byte I2C write 00 08 (meaning not decoded). */
static const u8 gm8827c_post_sequence[] = { 0x00, 0x08 };
/* END GENERATED GM8827C INIT TABLE */

struct gm8827c {
	struct device *dev;
	struct i2c_client *client;
	struct regmap *regmap;
	bool configured;
};

static const struct regmap_config gm8827c_regmap_config = {
	.reg_bits = 16,
	.val_bits = 16,
	.max_register = 0xffff,
	.cache_type = REGCACHE_NONE,
};

/* Write one register, then read it back and compare (stock behaviour). */
static int gm8827c_write_checked(struct gm8827c *gm, u16 reg, u16 val)
{
	unsigned int readback;
	int ret;

	ret = regmap_write(gm->regmap, reg, val);
	if (ret)
		return ret;
	ret = regmap_read(gm->regmap, reg, &readback);
	if (ret)
		return ret;
	if (readback != val) {
		dev_err(gm->dev, "reg 0x%04x readback 0x%04x != 0x%04x\n",
			reg, readback, val);
		return -EIO;
	}
	return 0;
}

static int gm8827c_init_sequence(struct gm8827c *gm)
{
	unsigned int i;
	int ret;

	for (i = 0; i < ARRAY_SIZE(gm8827c_pre_sequence); i++) {
		ret = gm8827c_write_checked(gm, gm8827c_pre_sequence[i].reg,
					    gm8827c_pre_sequence[i].val);
		if (ret)
			return ret;
	}
	for (i = 0; i < ARRAY_SIZE(gm8827c_init_table); i++) {
		ret = gm8827c_write_checked(gm, gm8827c_init_table[i].reg,
					    gm8827c_init_table[i].val);
		if (ret) {
			dev_err(gm->dev, "init table entry %u (reg 0x%04x) failed: %d\n",
				i, gm8827c_init_table[i].reg, ret);
			return ret;
		}
	}
	ret = i2c_master_send(gm->client, gm8827c_post_sequence,
			      ARRAY_SIZE(gm8827c_post_sequence));
	if (ret < 0)
		return ret;
	if (ret != (int)ARRAY_SIZE(gm8827c_post_sequence))
		return -EIO;
	return 0;
}

static int gm8827c_probe(struct i2c_client *client)
{
	struct device *dev = &client->dev;
	struct gm8827c *gm;
	unsigned int id;
	int ret;

	gm = devm_kzalloc(dev, sizeof(*gm), GFP_KERNEL);
	if (!gm)
		return -ENOMEM;
	gm->dev = dev;
	gm->client = client;
	i2c_set_clientdata(client, gm);

	if (!i2c_check_functionality(client->adapter, I2C_FUNC_I2C)) {
		dev_warn(dev, "adapter lacks raw I2C; bridge left unconfigured\n");
		return 0;
	}

	gm->regmap = devm_regmap_init_i2c(client, &gm8827c_regmap_config);
	if (IS_ERR(gm->regmap)) {
		dev_warn(dev, "regmap init failed (%ld); bridge left unconfigured\n",
			 PTR_ERR(gm->regmap));
		return 0;
	}

	/*
	 * D1 candidate gate: read the detect register first. Only an
	 * exact 0x4401 ID authorises the init table; anything else
	 * (NACK, wrong ID, bus error) leaves the device untouched and
	 * must not block boot, so probe still succeeds.
	 */
	ret = regmap_read(gm->regmap, GM8827C_DETECT_REG, &id);
	if (ret) {
		dev_warn(dev, "no GM8827C at candidate 0x%02x (detect read %d); "
			 "D1 unverified, continuing without bridge config\n",
			 client->addr, ret);
		return 0;
	}
	if (id != GM8827C_DETECT_VALUE) {
		dev_warn(dev, "candidate 0x%02x ID 0x%04x != 0x4401; not a GM8827C, "
			 "no init table sent (D1 unverified)\n", client->addr, id);
		return 0;
	}

	dev_info(dev, "GM8827C detected at 0x%02x (ID 0x4401), sending init table\n",
		 client->addr);
	ret = gm8827c_init_sequence(gm);
	if (ret) {
		dev_warn(dev, "GM8827C init failed (%d); continuing, display may stay dark\n",
			 ret);
		return 0;
	}
	gm->configured = true;
	dev_info(dev, "GM8827C init table applied (15 entries, readback-verified)\n");
	return 0;
}

static const struct i2c_device_id gm8827c_id[] = {
	{ "gm8827c" },
	{ /* sentinel */ }
};
MODULE_DEVICE_TABLE(i2c, gm8827c_id);

static const struct of_device_id gm8827c_match_table[] = {
	{ .compatible = "corpro,gm8827c" },
	{ /* sentinel */ }
};
MODULE_DEVICE_TABLE(of, gm8827c_match_table);

static struct i2c_driver gm8827c_driver = {
	.driver = {
		.name = "gm8827c",
		.of_match_table = gm8827c_match_table,
	},
	.probe = gm8827c_probe,
	.id_table = gm8827c_id,
};
module_i2c_driver(gm8827c_driver);

MODULE_DESCRIPTION("GM8827C TTL/BT.1120-to-LVDS bridge I2C config (CX10 draft, D1 unverified)");
MODULE_LICENSE("GPL");
