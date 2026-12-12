#!/usr/bin/env python3
"""lou-base r1: lou kernel + lou rootfs + our DTB (lou identity shim)
plus strap hogs (105=0/106=0/108=1, fix upside-down) and lou adc-keys
node (key path identical to lou's full build). Our DTB keeps radio
vqmmc (GPIO35) and other CX10 hardware nodes.

Source/licence: kernel/rootfs from carabidulebabat (lou) fpvos-goggles-l.fwu,
fpvOS is GPLv3; DTB derived from our board-401 work + lou hog/adc-keys nodes.
"""
import hashlib, json, os, shutil, struct, subprocess, sys, tempfile, zlib
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
WS = ROOT.parent
LOU = ROOT / "analysis/lou-fwu/unpacked"
SHIM_DTS = ROOT / "analysis/bisect/shim/bisect1-our-dtb-lou-identity.dts"
OUT = ROOT / "analysis/lou-base"
DTC = Path(os.environ.get("DTC", WS / ".fpvos-build/output/ascent-f401/host/bin/dtc"))
sys.path.insert(0, str(WS / "fpvOS-upstream/tools/fpvos-update"))
from package import build as build_package  # noqa: E402

def sha256(b): return hashlib.sha256(b).hexdigest()

def replace_once(text, old, new):
    if text.count(old) != 1:
        raise ValueError(f"expected one {old!r}, found {text.count(old)}")
    return text.replace(old, new, 1)

dts = SHIM_DTS.read_text()

# 1. adc phandle (0x16 unused; max existing 0x15) for adc-keys io-channels
dts = replace_once(dts, """		samp-count = <0x04>;
		status = "okay";
	};

	cpus {""", """		samp-count = <0x04>;
		status = "okay";
		phandle = <0x16>;
	};

	cpus {""")

# 2. strap hogs after usb-debug-hog (values/names identical to lou DTB)
dts = replace_once(dts, """			usb-debug-hog {
				gpio-hog;
				gpios = <0x0a 0x00>;
				output-low;
				line-name = "usb-debug-select";
			};
		};""", """			usb-debug-hog {
				gpio-hog;
				gpios = <0x0a 0x00>;
				output-low;
				line-name = "usb-debug-select";
			};

			lcd-updn-hog {
				gpio-hog;
				gpios = <0x69 0x00>;
				output-low;
				line-name = "lcd-updn";
			};

			lcd-shlr-hog {
				gpio-hog;
				gpios = <0x6a 0x00>;
				output-low;
				line-name = "lcd-shlr";
			};

			lcd-rom-hog {
				gpio-hog;
				gpios = <0x6c 0x00>;
				output-high;
				line-name = "lcd-rom";
			};
		};""")

# 3. adc-keys node (thresholds/codes identical to lou DTB) before final };
adc_keys = """
	adc-keys {
		compatible = "adc-keys";
		label = "goggles-l-adc-keys";
		io-channels = <0x16 0x00>;
		io-channel-names = "buttons";
		keyup-threshold-microvolt = <0x1b7740>;
		poll-interval = <0x14>;

		button-rec {
			label = "REC";
			linux,code = <0xa7>;
			press-threshold-microvolt = <0x46cd0>;
		};

		button-esc {
			label = "BACK / ESC";
			linux,code = <0x01>;
			press-threshold-microvolt = <0x7a120>;
		};

		button-up {
			label = "JOY UP";
			linux,code = <0x67>;
			press-threshold-microvolt = <0xac1e8>;
		};

		button-left {
			label = "JOY LEFT";
			linux,code = <0x69>;
			press-threshold-microvolt = <0xdf638>;
		};

		button-right {
			label = "JOY RIGHT";
			linux,code = <0x6a>;
			press-threshold-microvolt = <0x111700>;
		};

		button-ok {
			label = "JOY OK";
			linux,code = <0x1c>;
			press-threshold-microvolt = <0x142440>;
		};

		button-down {
			label = "JOY DOWN";
			linux,code = <0x6c>;
			press-threshold-microvolt = <0x174508>;
		};

		button-match {
			label = "LINK / MATCH";
			linux,code = <0x211>;
			press-threshold-microvolt = <0x1a5248>;
		};
	};
};
"""
assert dts.rstrip().endswith("};")
dts = dts.rstrip()[:-2].rstrip() + "\n" + adc_keys

(OUT / "lou-base-r1.dts").write_text(dts)
dtb = subprocess.check_output([str(DTC), "-I", "dts", "-O", "dtb", "-o", "-", "-"],
                              input=dts.encode())
(OUT / "lou-base-r1.dtb").write_bytes(dtb)

# round-trip checks
rt = subprocess.check_output([str(DTC), "-I", "dtb", "-O", "dts", "-"], input=dtb).decode()
for needle in ['line-name = "lcd-updn"', 'line-name = "lcd-shlr"',
               'line-name = "lcd-rom"', 'label = "goggles-l-adc-keys"',
               'regulator-name = "radio-vqmmc"',
               'model = "Caddx Goggles L (AR9311)"']:
    assert rt.count(needle) == 1, needle

board = json.loads((ROOT / "upstream-integration/lou-ab-backend/profile.json").read_text())
kernel, rootfs = LOU / "kernel.img", LOU / "rootfs.cpio.uboot"
with tempfile.TemporaryDirectory() as tmp:
    images = Path(tmp)
    shutil.copyfile(kernel, images / "kernel.img")
    (images / "goggles-l.dtb").write_bytes(dtb)
    shutil.copyfile(rootfs, images / "rootfs.cpio.uboot")
    payload = build_package(images, board, release="lou-base-r1")
out = OUT / "fpvos-cx10-lou-base-r1.fwu"
out.write_bytes(payload)

# validate header/entries/hashes/limits (same checks as make-bisect.py)
header = payload[:512]
assert header[:8] == b"FPVOSUP1"
version, board_id, total, count = struct.unpack_from("<IIII", header, 8)
kind = struct.unpack_from("<I", header, 88)[0]
saved_crc = struct.unpack_from("<I", header, 508)[0]
crc_header = bytearray(header); struct.pack_into("<I", crc_header, 508, 0)
assert (version, board_id, total, count, kind) == (1, 401, len(payload), 3, 0)
assert zlib.crc32(crc_header) == saved_crc
offset = 512
for i, want in enumerate([kernel.read_bytes(), dtb, rootfs.read_bytes()]):
    name_raw, size, digest_raw, flags = struct.unpack_from("<32sI64sI", header, 96 + 104 * i)
    name = name_raw.split(b"\0", 1)[0].decode()
    digest = digest_raw.split(b"\0", 1)[0].decode()
    assert name == board["names"][i] and flags == 0
    assert payload[offset:offset + size] == want and digest == sha256(want)
    assert size <= board["limits"][i], (name, size)
    print(f"{name} {size} sha256 {digest}")
    offset += size
assert offset == len(payload)
print(f"dtb {len(dtb)} sha256 {sha256(dtb)}")
print(f"fwu {len(payload)} sha256 {sha256(payload)} -> {out}")
