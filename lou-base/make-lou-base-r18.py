#!/usr/bin/env python3
"""lou-base r18 calibration: enable HUD RX SUPPLY (vin) via DTB.

Based on r16 (current version; r17 HUD changes cancelled). Kernel and
rootfs payloads are taken byte-identical from the r16 .fwu; the only
change is two properties on the DTB temperature node
(/soc/temperature@a108000, compatible artosyn,protemp, status okay):

  artosyn,vin-channel = <1>;          battery ADC ch1 (stock
                                      ar_hal_adc_get_millivolt(1))
  artosyn,vin-ratio-permille = <1000>; calibration build: ratio 1.0,
                                      so hwmon in0_input shows the
                                      raw ADC pin mV, NOT the supply
                                      voltage. HUD RX SUPPLY will read
                                      low until calibrated.

lou's ar9311_temp.ko supports artosyn,vin-channel /
vin-ratio-permille / vin-fit (strings-verified); kestrel reads
/sys/class/hwmon ar9311_temp in0_input for RX SUPPLY. The CX10
divider ratio is unknown and stock has no fit table, so it must be
measured on this hardware -- do NOT copy VRX/P1 values.

Calibration flow: flash this calibration build, measure the real
supply voltage with a multimeter, run cx10-vin-calib.exe (reads
in0_input over SSH, asks for the meter voltage, computes
vin-ratio-permille = supply_mV / pin_mV * 1000), report the ratio,
then rebuild the formal r18 with that ratio:

  python3 make-lou-base-r18.py            # calibration (ratio 1000)
  python3 make-lou-base-r18.py <ratio>    # formal r18 with ratio

DTB patch via fdtput (same approach as r3 aliases: nothing else in
the DTB changes), verified by dtc decompiled-DTS diff = exactly the
two vin lines.
"""
import difflib, hashlib, json, struct, subprocess, sys, tempfile, zlib
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
WS = ROOT.parent
OUT = ROOT / "analysis/lou-base"
BASE_FWU = OUT / "fpvos-cx10-lou-base-r16.fwu"
BASE_FWU_SHA256 = "72883b126f235666879b84c9a28026c78b4a775fbd4e2a06d7fceab55bbcf9a7"
TEMP_NODE = "/soc/temperature@a108000"
VIN_CHANNEL = 1
ratio = int(sys.argv[1]) if len(sys.argv) > 1 else 1000
assert 100 <= ratio <= 20000, ratio
calib = ratio == 1000
release = "lou-base-r18-calib" if calib else "lou-base-r18"
out_name = ("fpvos-cx10-lou-base-r18-calib.fwu" if calib
            else "fpvos-cx10-lou-base-r18.fwu")
sys.path.insert(0, str(WS / "fpvOS-upstream/tools/fpvos-update"))
from package import build as build_package  # noqa: E402

def sha256(b): return hashlib.sha256(b).hexdigest()

def run(*args):
    return subprocess.run(args, check=True, capture_output=True, text=True).stdout

# --- unpack r16 .fwu: kernel/rootfs reused byte-identical ---
base = BASE_FWU.read_bytes()
assert sha256(base) == BASE_FWU_SHA256, sha256(base)
header = base[:512]
assert header[:8] == b"FPVOSUP1"
version, board_id, total, count = struct.unpack_from("<IIII", header, 8)
assert (version, board_id, total, count) == (1, 401, len(base), 3)
board = json.loads((ROOT / "upstream-integration/lou-ab-backend/profile.json").read_text())
parts, offset = {}, 512
for i in range(count):
    name_raw, size, digest_raw, flags = struct.unpack_from("<32sI64sI", header, 96 + 104 * i)
    name = name_raw.split(b"\0", 1)[0].decode()
    digest = digest_raw.split(b"\0", 1)[0].decode()
    blob = base[offset:offset + size]
    assert name == board["names"][i] and flags == 0 and digest == sha256(blob)
    parts[name] = blob
    offset += size
assert offset == len(base)
kernel, base_dtb, rootfs = (parts[board["names"][i]] for i in range(3))
print(f"r16 base fwu {len(base)} sha256 {sha256(base)}")
print(f"kernel {len(kernel)} sha256 {sha256(kernel)} (reused)")
print(f"rootfs {len(rootfs)} sha256 {sha256(rootfs)} (reused)")
print(f"r16 dtb {len(base_dtb)} sha256 {sha256(base_dtb)}")

with tempfile.TemporaryDirectory() as tmp:
    tmp = Path(tmp)
    base_dtb_path = tmp / "r16.dtb"
    base_dtb_path.write_bytes(base_dtb)

    # sanity: temperature node present/enabled, no vin props yet
    compat = run("fdtget", "-t", "s", str(base_dtb_path), TEMP_NODE, "compatible").strip()
    status = run("fdtget", "-t", "s", str(base_dtb_path), TEMP_NODE, "status").strip()
    assert compat == "artosyn,protemp" and status == "okay", (compat, status)
    for prop in ("artosyn,vin-channel", "artosyn,vin-ratio-permille", "artosyn,vin-fit"):
        p = subprocess.run(["fdtget", "-t", "i", str(base_dtb_path), TEMP_NODE, prop],
                           capture_output=True, text=True)
        assert p.returncode != 0, f"r16 already has {prop}={p.stdout!r}"

    # patch: exactly the two vin properties
    dtb_path = tmp / "r18.dtb"
    dtb_path.write_bytes(base_dtb)
    run("fdtput", "-t", "i", str(dtb_path), TEMP_NODE,
        "artosyn,vin-channel", str(VIN_CHANNEL))
    run("fdtput", "-t", "i", str(dtb_path), TEMP_NODE,
        "artosyn,vin-ratio-permille", str(ratio))
    got_ch = int(run("fdtget", "-t", "i", str(dtb_path), TEMP_NODE,
                     "artosyn,vin-channel").strip())
    got_ratio = int(run("fdtget", "-t", "i", str(dtb_path), TEMP_NODE,
                        "artosyn,vin-ratio-permille").strip())
    assert (got_ch, got_ratio) == (VIN_CHANNEL, ratio), (got_ch, got_ratio)

    # dtc decompiled diff r16 vs r18 must be exactly the two vin lines
    def decompile(p):
        return run("dtc", "-I", "dtb", "-O", "dts", str(p)).splitlines()
    diff = [l for l in difflib.unified_diff(decompile(base_dtb_path),
                                            decompile(dtb_path),
                                            lineterm="", n=0)
            if l[:1] in "+-" and not l.startswith(("+++", "---"))]
    want = sorted([
        f"+\t\t\tartosyn,vin-channel = <{VIN_CHANNEL:#04x}>;",
        f"+\t\t\tartosyn,vin-ratio-permille = <{ratio:#04x}>;",
    ])
    assert sorted(diff) == want, diff
    dtb = dtb_path.read_bytes()
    dts_name = "lou-base-r18-calib.dts" if calib else "lou-base-r18.dts"
    (OUT / dts_name).write_text("\n".join(decompile(dtb_path)) + "\n")
    print(f"dtb {len(dtb)} sha256 {sha256(dtb)} "
          f"(vin-channel={VIN_CHANNEL} vin-ratio-permille={ratio}; "
          f"dtc diff = 2 vin lines only)")

    images = tmp / "images"
    images.mkdir()
    (images / "kernel.img").write_bytes(kernel)
    (images / "goggles-l.dtb").write_bytes(dtb)
    (images / "rootfs.cpio.uboot").write_bytes(rootfs)
    payload = build_package(images, board, release=release)

out_fwu = OUT / out_name
out_fwu.write_bytes(payload)

header = payload[:512]
assert header[:8] == b"FPVOSUP1"
version, board_id, total, count = struct.unpack_from("<IIII", header, 8)
kind = struct.unpack_from("<I", header, 88)[0]
saved_crc = struct.unpack_from("<I", header, 508)[0]
crc_header = bytearray(header); struct.pack_into("<I", crc_header, 508, 0)
assert (version, board_id, total, count, kind) == (1, 401, len(payload), 3, 0)
assert zlib.crc32(crc_header) == saved_crc
offset = 512
for i, want_blob in enumerate([kernel, dtb, rootfs]):
    name_raw, size, digest_raw, flags = struct.unpack_from("<32sI64sI", header, 96 + 104 * i)
    name = name_raw.split(b"\0", 1)[0].decode()
    digest = digest_raw.split(b"\0", 1)[0].decode()
    assert name == board["names"][i] and flags == 0
    assert payload[offset:offset + size] == want_blob and digest == sha256(want_blob)
    assert size <= board["limits"][i], (name, size)
    print(f"{name} {size} sha256 {digest}")
    offset += size
assert offset == len(payload)
print(f"release {release} ratio {ratio}")
print(f"fwu {len(payload)} sha256 {sha256(payload)} -> {out_fwu}")
