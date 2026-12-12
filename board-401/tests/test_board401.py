#!/usr/bin/env python3
"""Host-side checks for the ascent-f401 board skeleton.

No hardware, no Buildroot, no dtc needed: stdlib only. Run from the
board-401 directory:

    python3 tests/test_board401.py

Checks are deliberately negative as well as positive: the skeleton must
not contain VRX/P1 values that were never verified for CX10 (LT9611,
Gnd485, VRX radio reset, VRX/P1 decoder hashes).
"""
import json
import re
import subprocess
import sys
from pathlib import Path

BOARD = Path(__file__).resolve().parent.parent
FAILURES = []


def check(name, ok, detail=""):
    print(f"{'PASS' if ok else 'FAIL'}  {name}" + (f" — {detail}" if detail and not ok else ""))
    if not ok:
        FAILURES.append(name)


def strip_c_comments(text):
    return re.sub(r"/\*.*?\*/", "", text, flags=re.S)


def strip_hash_comments(text):
    return "\n".join(
        line for line in text.splitlines()
        if not line.lstrip().startswith("#"))


def balanced(text, name):
    # Comments carry arrows and prose; only code structure is checked.
    code = strip_c_comments(text)
    depth = 0
    for ch in code:
        if ch == "{":
            depth += 1
        elif ch == "}":
            depth -= 1
            if depth < 0:
                return False
    if depth != 0:
        return False
    return code.count("<") == code.count(">")


def main():
    dts = (BOARD / "dts/ascent-f401.dts").read_text()
    dts_code = strip_c_comments(dts)
    check("dts: braces balanced", balanced(dts, "dts"))
    check("dts: model", 'model = "Caddx Ascent Goggles F401 V2.0 (CX10)"' in dts)
    check("dts: compatible", '"caddx,ascent-f401", "artosyn,proxima-9311"' in dts)
    # r14 black-screen fix: sequenced pins must NOT be hogged or
    # S45's sysfs export fails EBUSY. r24: straps 105/106/108 also
    # unhogged; S45 drives them from persist flags (JEIDA/VESA
    # mapping experiment), defaults stock 0/0/1.
    for gpio in (105, 106, 108):
        check(f"dts r24: LCD strap GPIO {gpio} NOT hogged (S45 flag-driven)",
              f"gpios = <{gpio} GPIO_ACTIVE_HIGH>" not in dts_code
              and f"strap{gpio}" in dts)
    for gpio in (17, 19, 20, 68, 107, 109):
        check(f"dts: sequenced GPIO {gpio} NOT hogged (S45 drives it)",
              f"gpios = <{gpio} GPIO_ACTIVE_HIGH>" not in dts_code)
    check("dts: display profile is BT.1120 (not DSI/HDMI/P1)",
          '"ascent-f401-bt1120"' in dts_code and '"ascent-hdmi"' not in dts_code
          and '"p1-goggle-1080p"' not in dts_code
          and '"ascent-f401-1080p"' not in dts_code)
    check("dts: dsi disabled, no vo->dsi endpoint",
          re.search(r"&dsi\s*\{\s*status = \"disabled\";\s*\};", dts_code) is not None
          and "dsi_in" not in dts_code and "remote-endpoint = <&panel_in>" in dts_code)
    check("dts: panel node direct on vo",
          'compatible = "caddx,ascent-f401-bt1120"' in dts_code)
    check("dts: PDWN GPIO20 primary, GPIO68 conflict recorded, neither hogged",
          "gpios = <20" not in dts_code
          and "gpios = <68" not in dts_code and "GPIO68" in dts
          and "cx10_pdwn=68" in dts)
    # r20: bridge@39 removed (0x39 excluded by r18 force-init;
    # fork+stock have no bridge node; r19 probed 0x39 twice/boot
    # and stayed posterized).
    check("dts r20: no bridge@39 node, removal documented",
          'compatible = "corpro,gm8827c"' not in dts_code
          and "bridge@39" in dts and "0x39 is not" in dts)
    check("dts: pll syscon for BT.1120 clock",
          "artosyn,pll-syscon = <&mipi_tx_pll>" in dts_code
          and "syscon@8850000" in dts_code)
    check("dts: backlight pwm channel 5", "pwms = <&pwm0 5 20000>" in dts)
    check("dts: i2c4 okay", re.search(r"&i2c4\s*\{\s*status = \"okay\"", dts) is not None)
    check("dts: i2c4 node defined locally (not in shared dtsi)",
          "i2c4: i2c@1208000" in dts and "0x01208000" in dts)
    check("dts: NAND kernel/dtb/userapp offsets",
          "0xb40000 0x600000" in dts and "0x1140000 0x60000" in dts
          and "0x11a0000 0x1500000" in dts and "0x26a0000 0x1500000" in dts)
    check("dts: ATF reservation kept",
          "0x23400000" in dts and "0x00c00000" in dts)
    check("dts: no LT9611", "lt9611" not in dts_code.lower())
    check("dts: no Gnd485", "Gnd485" not in dts_code and "gnd485" not in dts_code)
    check("dts: radio reset GPIO3 (confirmed by stock run.sh/sdio_cfg.sh)",
          "reset-gpios = <&gpio 3 GPIO_ACTIVE_LOW>" in dts_code)
    check("dts: radio 3V3 enable GPIO12",
          "gpio = <&gpio 12 GPIO_ACTIVE_HIGH>" in dts_code)
    # r19: mmc0 SDIO init failed -84/-110 with no vqmmc; stock DTB
    # regulator-vqmmc-sdmmc0 = GPIO35 (3.3V state 1), VRX/fork agree.
    check("dts: radio vqmmc GPIO35 regulator-gpio (r19, stock DTB)",
          "radio_vqmmc: regulator-radio-vqmmc" in dts_code
          and "gpios = <&gpio 35 GPIO_ACTIVE_HIGH>" in dts_code
          and re.search(r"radio_vqmmc: regulator-radio-vqmmc \{[^}]*"
                        r"gpios-states = <1>;[^}]*states = <3300000 1>;",
                        dts_code) is not None)
    mmc0 = re.search(r"&mmc0\s*\{([^}]*)\}", dts_code)
    check("dts: mmc0 vqmmc-supply wired, no-1-8-v kept (r19)",
          mmc0 is not None
          and "vqmmc-supply = <&radio_vqmmc>;" in mmc0.group(1)
          and "vmmc-supply = <&radio_vmmc>;" in mmc0.group(1)
          and "no-1-8-v;" in mmc0.group(1))
    # r22: GPIO41 always-on regulator A/B (fork drives it, we did not;
    # only physical pin difference left vs fork). Two-stage fork shape.
    check("dts: GPIO41 radio-power regulator always-on (r22 A/B)",
          "gpio = <&gpio 41 GPIO_ACTIVE_HIGH>" in dts_code
          and "vin-supply = <&radio_power>;" in dts_code
          and "radio_vmmc: regulator-radio-vmmc" in dts_code)
    check("dts: SD regulators GPIO14/36",
          "gpio = <&gpio 14 GPIO_ACTIVE_HIGH>" in dts_code
          and "gpios = <&gpio 36 GPIO_ACTIVE_HIGH>" in dts_code)
    check("dts: USB hogs GPIO9/10",
          "gpios = <9 GPIO_ACTIVE_HIGH>" in dts_code
          and "gpios = <10 GPIO_ACTIVE_HIGH>" in dts_code)
    check("dts: no P1 radio reset GPIO23",
          "reset-gpios = <&gpio 23" not in dts_code)
    check("dts: no adc-keys (SoC ADC key path is dead code)",
          "adc-keys" not in dts_code)
    # DTS final check vs stock DTB + upstream (2026-12-11).
    soc_temp = re.search(r"&soc_temp\s*\{([^}]*)\}", dts_code)
    check("dts: soc_temp carries no supply channel (P1 pattern)",
          soc_temp is not None and "vin-channel" not in soc_temp.group(1)
          and "vin-fit" not in soc_temp.group(1))
    check("dts: no stale 'radio reset not in evidence' claim",
          "not in the evidence yet" not in dts)
    upstream_dtsi = Path.home() / "workspace/fpvOS-upstream/br-external/board/common/ar9311/dts/ar9311.dtsi"
    stock_dts = Path.home() / "workspace/fpvOS-ascent-goggles/analysis/stock-cx10.dts"
    if upstream_dtsi.is_file() and stock_dts.is_file():
        dtsi_text = upstream_dtsi.read_text()
        stock_text = stock_dts.read_text()
        check("dts: pwm0 == stock pwmchip0 (dtsi reg 0x01000000 == stock pwm reg 0x1000000)",
              re.search(r"pwm0:\s*pwm@1000000\s*\{[^}]*reg = <0 0x01000000", dtsi_text) is not None
              and "reg = <0x1000000 0x2000>" in stock_text)

    profile = json.loads((BOARD / "profile.json").read_text())
    check("profile: board_id 401", profile["board_id"] == 401)
    check("profile: hardware Gnd401", profile["hardware"] == "Gnd401")
    check("profile: names", profile["names"] == ["kernel.img", "ascent-f401.dtb", "rootfs.cpio.uboot"])
    check("profile: limits match pack_f401.py",
          profile["limits"] == [0x600000, 0x60000, 0x1000000])
    check("profile: bundle_limits match pack_f401.py",
          profile["bundle_limits"] == [512 + 0x600000 + 0x60000 + 0x1000000, 512])
    check("profile: no Gnd485", "Gnd485" not in json.dumps(profile))

    pinmux = json.loads((BOARD / "radio-pinmux.json").read_text())
    comparison = json.loads(Path.home().joinpath(
        "workspace/ascent-cx10-f401-fpvos/downloads/extracted/radio-comparison.json").read_text())
    stock_pins = comparison["goggles"]["stock_pin_mux_selectors"]
    vrx_pins = comparison["vrx"]["stock_pin_mux_selectors"]
    pins_ok = True
    for pin, vals in pinmux["pins"].items():
        if vals["goggles"] != stock_pins.get(pin) or vals["vrx"] != vrx_pins.get(pin):
            pins_ok = False
    check("pinmux: matches radio-comparison.json (29 pins)", pins_ok)
    check("pinmux: 10 changed pins",
          pinmux["changed_pins"] == ["A0", "A1", "A2", "A3", "B2", "C0", "C3", "C4", "D11", "D12"])
    check("pinmux: bb_config hashes match comparison",
          pinmux["stock_files_18_21_10"]["bb_config_gnd.json"]["goggles"]["sha256"]
          == comparison["goggles"]["files"]["/fpv/boot_ar8030/bb_config_gnd.json"]["sha256"])

    media_start = (BOARD / "rootfs-overlay/usr/sbin/ar9311-media-start").read_text()
    media_code = strip_hash_comments(media_start)
    check("media-start: no P1 decoder hash copied", "308b9635" not in media_code)
    check("media-start: refuses without a recorded hash",
          "F401_CHAGALL_SHA256" in media_start)
    check("media-start r26: GE2D not loaded (lou build has none)",
          "modprobe ar9311_ge2d" not in media_code
          and "GE2D load skipped (r26" in media_start)
    inittab = (BOARD / "rootfs-overlay/etc/inittab").read_text()
    check("inittab r31: 3s panel->wave5 delay before media-start",
          "wave5 delay 3s (r31" in inittab
          and inittab.index("S45ascent-f401-panel start") < inittab.index("wave5 delay")
          and inittab.index("wave5 delay") < inittab.index("ar9311-media-start"))
    import hashlib as _hashlib
    chagall = Path.home() / "workspace/fpvOS-ascent-goggles/analysis/stock-userapp/chagall.bin"
    media_conf = (BOARD / "rootfs-overlay/etc/default/ar9311-media").read_text()
    check("media config: hash matches extracted CX10 chagall.bin",
          chagall.is_file() and _hashlib.sha256(chagall.read_bytes()).hexdigest() in media_conf)

    defconfig = (BOARD / "ascentf401_defconfig").read_text()
    defconfig_code = strip_hash_comments(defconfig)
    check("defconfig: F401 profile", 'BR2_PACKAGE_OPEN8030_PROFILE="ascent-f401.c"' in defconfig)
    check("defconfig: no VRX profile selected", '"ascent-vrx.c"' not in defconfig_code)
    check("defconfig: no VRX firmware package",
          "AR9311_FIRMWARE_ASCENT_17_5_15" not in defconfig_code)

    fragment = (BOARD / "linux.fragment").read_text()
    fragment_code = strip_hash_comments(fragment)
    check("linux.fragment: no LT9611 driver",
          "CONFIG_DRM_LONTIUM_LT9611" not in fragment_code)
    check("linux.fragment: GPIO_SYSFS for S45 panel sequencing (r15)",
          "CONFIG_GPIO_SYSFS=y" in fragment_code)

    radio = (BOARD / "radio.md").read_text()
    display = (BOARD / "display.md").read_text()
    check("docs: display lists all LCD GPIOs",
          all(str(g) in display for g in (17, 19, 20, 68, 105, 106, 107, 108, 109)))
    check("docs: radio lists changed paths count",
          "40" in radio)

    proc = subprocess.run([sys.executable, str(BOARD / "tools/derive_radio_json.py"),
                           "--self-test"], capture_output=True, text=True)
    check("derive_radio_json.py --self-test", proc.returncode == 0,
          proc.stdout.strip().splitlines()[-1] if proc.stdout else proc.stderr.strip()[:200])

    radio_json = BOARD / "radio.json"
    check("radio.json: generated from CX10 18.21.17 bb_config", radio_json.is_file())
    if radio_json.is_file():
        import tempfile
        with tempfile.TemporaryDirectory() as td:
            out = Path(td) / "radio.json"
            proc = subprocess.run(
                [sys.executable, str(BOARD / "tools/derive_radio_json.py"),
                 "--stock-bb-config",
                 str(Path.home() / "workspace/fpvOS-ascent-goggles/analysis/stock-usrdata/fpv/boot_ar8030/bb_config_gnd.json"),
                 "--out", str(out)],
                capture_output=True, text=True)
            check("radio.json: reproduces from the stock file",
                  proc.returncode == 0 and out.read_text() == radio_json.read_text(),
                  proc.stderr.strip()[:200])
        cfg = json.loads(radio_json.read_text())
        vrx_cfg = json.loads((Path.home() / "workspace/fpvOS-upstream/br-external/board/ascent-vrx/radio.json").read_text())
        check("radio.json: differs from VRX where the comparison says so",
              cfg["baseband"]["basic"]["power"]["pwr_range"] != vrx_cfg["baseband"]["basic"]["power"]["pwr_range"]
              and cfg["sync_config"]["enable"] != vrx_cfg["sync_config"]["enable"])

    # --- GM8827C bridge init -----------------------------------------
    gm_path = BOARD / "gm8827c-init.json"
    check("gm8827c-init.json: exists", gm_path.is_file())
    if gm_path.is_file():
        import struct as _struct
        gm = json.loads(gm_path.read_text())
        lib = Path.home() / "workspace/fpvOS-ascent-goggles/analysis/stock-userapp/libmpp_service.so"
        check("gm8827c: stock lib present for verification", lib.is_file())
        if lib.is_file():
            data = lib.read_bytes()
            # .rodata VA 0x28ae40 maps to file offset 0x28ae40 (identity-mapped).
            table_off = 0x2c8190
            raw = data[table_off:table_off + 60]
            vals = _struct.unpack("<30H", raw)
            table = [{"reg": f"0x{vals[i]:04x}", "val": f"0x{vals[i + 1]:04x}"}
                     for i in range(0, 30, 2)]
            check("gm8827c: init table matches stock .rodata",
                  table == gm["init_table"])
            timing_off = 0x3166c4
            t = _struct.unpack("<8I", data[timing_off:timing_off + 32])
            fps = _struct.unpack_from("<f", data, timing_off + 0x20)[0]
            timing = gm["panel_timing_1080p60"]
            check("gm8827c: 1080p60 timing matches stock table",
                  t[0] == timing["hactive"] and t[1] == timing["htotal"]
                  and t[4] == timing["vactive"] and t[5] == timing["vtotal"]
                  and fps == timing["fps"]
                  and t[2] - t[0] == timing["hfront_porch"]
                  and t[3] - t[2] == timing["hsync_width"]
                  and t[6] - t[4] == timing["vfront_porch"]
                  and t[7] - t[6] == timing["vsync_width"])

    # --- Keys --------------------------------------------------------
    keys_path = BOARD / "keys.json"
    check("keys.json: exists", keys_path.is_file())
    if keys_path.is_file():
        import struct as _struct2
        keys = json.loads(keys_path.read_text())
        ldy = Path.home() / "workspace/fpvOS-ascent-goggles/analysis/stock-usrdata/fpv/ar_ldy_gnd"
        check("keys: stock ar_ldy_gnd present for verification", ldy.is_file())
        if ldy.is_file():
            import struct as _s
            _data = ldy.read_bytes()

            def _read_va(va, size):
                # Minimal ELF VA -> file-offset reader (stdlib only).
                (e_shoff,) = _s.unpack_from("<Q", _data, 0x28)
                e_shentsize, e_shnum, e_shstrndx = _s.unpack_from("<HHH", _data, 0x3A)
                secs = []
                for _i in range(e_shnum):
                    _off = e_shoff + _i * e_shentsize
                    _name, _typ, _flags, _addr, _offset, _size = _s.unpack_from("<IIQQQQ", _data, _off)
                    secs.append((_addr, _offset, _size))
                for _addr, _offset, _size in secs:
                    if _addr <= va < _addr + _size:
                        _o = _offset + (va - _addr)
                        return _data[_o:_o + size]
                return b""

            # I2C table: 8 entries x 24 bytes at VA 0x5d5088.
            raw = _read_va(0x5d5088, 192)
            table = []
            for i in range(8):
                code, volt = _struct2.unpack_from("<II", raw, i * 24)
                name = raw[i * 24 + 8:i * 24 + 16].rstrip(b"\x00").decode()
                table.append({"code": code, "voltage_mv": volt, "name": name})
            check("keys: I2C table matches stock .rodata",
                  table == keys["i2c"]["table"])
            check("keys: I2C bus is 1 (not VRX i2c-3)",
                  keys["i2c"]["bus"] == 1)
            # ADC table (dead path): 8 entries x 16 bytes at VA 0x5d4fd8.
            raw = _read_va(0x5d4fd8, 128)
            adc = []
            for i in range(8):
                code, volt = _struct2.unpack_from("<II", raw, i * 16)
                adc.append({"code": code, "voltage_mv": volt})
            check("keys: ADC table voltages match stock .rodata",
                  [e["voltage_mv"] for e in adc]
                  == [e["voltage_mv"] for e in keys["dead_adc_path"]["table"]])

    # --- BT.1120 display patch + panel script -------------------------
    patches = BOARD.parent / "upstream-integration/patches"
    ar_patch = (patches / "ar-display-f401.patch").read_text()
    check("patch0049: BT.1120 raster 2200/Hpw280/Vpw45",
          "2200, 1920, 2200" in ar_patch and "0x42328438" in ar_patch
          and "ascent-f401-bt1120" in ar_patch)
    # r25: lou .fwu kernel VO output-format set (CSC off, DVP/DPI/PLL);
    # fork values 0x00110211/0x002c0181 only remain in comments.
    check("patch0049 r25: lou VO values (CSC off, DPI/DVP, PLL seq), dither kept",
          "VO_BT1120_DPI_CTRL 0x00110200" in ar_patch
          and "VO_BT1120_DVP_CTRL 0x0000a189" in ar_patch
          and "writel(0, vo->regs + VO_OUT_CSC_ENABLE)" in ar_patch
          and "ar_vo_out_csc_709_limited[]" not in ar_patch
          and "AR_PLL_R004" in ar_patch and "0x002468ac" in ar_patch
          and "udelay(100)" in ar_patch and "0x3189c0" in ar_patch
          and "0x6e4ca280" in ar_patch
          and "VO_1080P60_DPI_FORMAT 5" in ar_patch)
    pll_seq = [ar_patch.find(x) for x in (
        "regmap_write(vo->pll, AR_PLL_R004, 0x00000001)", "regmap_write(vo->pll, AR_PLL_PHY_RSTZ, 0x00000000)",
        "regmap_write(vo->pll, AR_PLL_DIV, AR_PLL_DIV_594M)", "regmap_write(vo->pll, AR_PLL_CTRL, 0x0410b016)",
        "regmap_write(vo->pll, AR_PLL_R2C8, AR_PLL_R2C8_VAL)", "regmap_write(vo->pll, AR_PLL_RANGE, 0x00011400)",
        "regmap_write(vo->pll, AR_PLL_PHY_RSTZ, 0x0000000d)", "regmap_write(vo->pll, AR_PLL_PHY_RSTZ, 0x0000000f)",
        "+			udelay(100)")]
    check("patch0049 r25: PLL write sequence order matches lou binary",
          all(x >= 0 for x in pll_seq) and pll_seq == sorted(pll_seq))
    check("patch0049 r19: VO format register readback log (DPI/DVP/CSC_EN/dither)",
          "f401 bt1120: DPI_CTRL=" in ar_patch
          and "VO_OUT_CSC_ENABLE" in ar_patch and "0x1f20" in ar_patch
          and "dev_info(vo->drm.dev" in ar_patch)
    gm_c = (patches / "gm8827c.c").read_text()
    check("gm8827c: ID gate before table, failure does not block boot",
          "GM8827C_DETECT_VALUE" in gm_c and "continuing without" in gm_c
          and "mipi_dsi" not in gm_c and "drm_bridge" not in gm_c)
    s45 = BOARD / "rootfs-overlay/etc/init.d/S45ascent-f401-panel"
    s45_text = s45.read_text() if s45.is_file() else ""
    # r19: fork author's CX10 confirmed normal display; fork+stock
    # both end S45 with PDWN GPIO20=1, ours never drove GPIO20 in
    # the posterized boots (r14/r17/r18, GPIO68 readback 0).
    check("S45 panel script: fork shape, PDWN GPIO20 default (r21), bias 0x3e",
          s45.is_file() and "PDWN_GPIO=20" in s45_text
          and "default-r21-gpio20-fork-shape" in s45_text
          and "0x3e" in s45_text)
    check("S45 r24: straps 105/106/108 flag-driven before sequence, defaults 0/0/1",
          "strap_set 105 0 UPDN" in s45_text and "strap_set 106 0 SHLR" in s45_text
          and "strap_set 108 1 ROM" in s45_text
          and "/persist/fpvos/strap$1" in s45_text
          and s45_text.find("strap_set 105") < s45_text.find("gpio_set 109 0 RST"))
    check("S45: panel log, bias readback, backlight fallback, PDWN experiment, gm8827c opt-in",
          "/tmp/cx10-panel.log" in s45_text and "readback" in s45_text
          and "/sys/class/backlight" in s45_text and "duty_cycle" in s45_text
          and "19000" in s45_text and "cx10_pdwn=68" in s45_text
          and "/persist/fpvos/pdwn-gpio" in s45_text
          and "gm8827c" in s45_text and "force-bridge-init" in s45_text)
    # r21: fork shape exactly. Lows first (PDWN included), no
    # initial 0.2 s sleep, VCC +0.1, VS +0.1, bias AFTER VS_EN
    # (r15 bias with rails low = ERR; r16 bias before sequence +
    # extra 0.2 s, PDWN low ~0.8 s, no picture), RST +0.1,
    # STBYB +0.3, backlight, PDWN=1 (PDWN low ~0.6 s).
    start_body = s45_text[s45_text.find("start)"):]
    sb = start_body.split("stop)")[0]
    order = [sb.find(x) for x in (
        "gpio_set 109 0", "gpio_set 107 0", "gpio_set 17 0",
        "gpio_set 19 0", 'gpio_set "$PDWN_GPIO" 0',
        "gpio_set 19 1", "gpio_set 17 1", "configure_bias",
        "gpio_set 109 1", "gpio_set 107 1", "set_backlight",
        'gpio_set "$PDWN_GPIO" 1 PDWN')]
    check("S45 r21: fork shape order, bias after VS_EN, PDWN low then release",
          all(x >= 0 for x in order) and order == sorted(order)
          and "sleep 0.2" not in sb
          and "i2cget -y -f" in s45_text and "i2cset -y -f" in s45_text
          and "GPIO68 state" in s45_text
          and "r21 fork shape" in s45_text)
    # r18 EXPERIMENT: ID gate still reads 0x0000 at i2c4/0x39 and the
    # picture is posterized, so S45 force-sends the full stock table
    # to the unverified 0x39 after PDWN release + reprobe, logging
    # every write/readback; persist flag disables it; boot never
    # blocks on it. Table must match gm8827c-init.json exactly, in
    # order (2 pre-writes + 15 entries), then the final 00 08 write.
    gm_entries = []
    if gm_path.is_file():
        gm_entries = [f"{p['write_bytes_hex'][:4]}:{p['write_bytes_hex'][4:]}"
                      for p in gm["pre_sequence"]] + \
                     [f"{e['reg'][2:]}:{e['val'][2:]}" for e in gm["init_table"]]
    # Sequential search: 0002:0000 appears twice (pre-write + table).
    pos, cursor = [], 0
    for e in gm_entries:
        p = s45_text.find(e, cursor)
        pos.append(p)
        cursor = p + len(e) if p >= 0 else cursor
    check("S45 r18: force-init table matches gm8827c-init.json in order",
          len(gm_entries) == 17 and all(p >= 0 for p in pos))
    # r19: r18 force-init proved 0x39 excluded (17/17 ACK, readback
    # all 0, no change); default OFF, opt-in persist flag only.
    check("S45 r19: force-init default off, opt-in flag, ID gate, final 00 08",
          "EXPERIMENT: forcing GM8827C init table to 0x39 despite ID" in s45_text
          and "/persist/fpvos/no-force-bridge-init" in s45_text
          and 'if [ ! -f /persist/fpvos/force-bridge-init ]' in s45_text
          and "skipped by default (r18: 0x39 excluded" in s45_text
          and 'if [ "$id" = "0x4401" ]' in s45_text
          and "w4@0x39" in s45_text and "w2@0x39 0x00 0x08" in s45_text
          and "readback=$rb" in s45_text
          and "continuing boot regardless" in s45_text)
    # r20: reprobe dropped with the bridge@39 node; force-init
    # (opt-in only) still runs in start after PDWN release.
    check("S45 r20: no reprobe call, force-init after PDWN release",
          "reprobe_gm8827c\n" not in start_body
          and 0 <= start_body.find('gpio_set "$PDWN_GPIO" 1 PDWN')
          < start_body.find("force_gm8827c_init ||")
          and "no bridge@39 node (r20)" in s45_text)
    # r14: inittab must actually call S45, after S46, before S60.
    inittab = (BOARD / "rootfs-overlay/etc/inittab").read_text()
    i_s46 = inittab.find("S46kestrel-state start")
    i_s45 = inittab.find("S45ascent-f401-panel start")
    i_s60 = inittab.find("S60kestrel-gnd start")
    check("inittab: S45 panel called after S46, before S60kestrel-gnd",
          0 <= i_s46 < i_s45 < i_s60)
    check("defconfig: i2c-tools packaged for bias writes",
          "BR2_PACKAGE_I2C_TOOLS=y" in defconfig_code)
    check("linux.fragment: pwm-backlight enabled (backlight class device)",
          "CONFIG_BACKLIGHT_CLASS_DEVICE=y" in fragment_code
          and "CONFIG_BACKLIGHT_PWM=y" in fragment_code)
    check("dts: backlight default brightness max (stock duty)",
          "default-brightness-level = <10>" in dts_code)
    frag = (BOARD / "linux.fragment").read_text()
    check("linux.fragment: panel + gm8827c built in",
          "CONFIG_DRM_PANEL_ASCENT_F401_BT1120=y" in frag
          and "CONFIG_DRM_GM8827C=y" in frag)
    check("linux.fragment: ADC builtin (r29 lou probe side-effect test)",
          "CONFIG_IIO=y" in frag and "CONFIG_ARTOSYN_ADC=y" in frag)
    check("linux.fragment: MMC builtin (r30 lou early-probe test)",
          all(s in frag for s in ("CONFIG_MMC=y", "CONFIG_MMC_BLOCK=y",
                                  "CONFIG_MMC_DW=y", "CONFIG_MMC_DW_PLTFM=y",
                                  "CONFIG_PWRSEQ_EMMC=y",
                                  "CONFIG_PWRSEQ_SIMPLE=y")))

    print()
    if FAILURES:
        print(f"{len(FAILURES)} check(s) failed: {', '.join(FAILURES)}")
        return 1
    print("board-401 skeleton checks OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
