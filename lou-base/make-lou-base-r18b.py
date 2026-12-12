#!/usr/bin/env python3
"""lou-base r18b calibration fix: black screen on r18-calib.

Diagnosis: DTB was NOT broken -- decompiled r18-calib DTS still has
aliases i2c1/i2c4 and i2c@1208000 status okay, diff vs r16 = exactly
the two vin lines. The "WARN /dev/i2c-4 not present" at S45 also
appears in working r15/r17 logs (deferred probe timing); S62
panel-fix normally recovers bias+keys later. On r18-calib the
recovery apparently did not complete (black screen), so strengthen
S62: wait up to 120s for i2c nodes, log adapter list, force bias
0x14, and restart kestrel if bias had to be set late OR panel ADC
unavailable. Kernel/DTB byte-identical from r18-calib .fwu
(vin-channel=1, ratio=1000 calibration); rootfs = r18-calib rootfs
with S62 replaced only.
"""
import gzip, hashlib, io, json, struct, subprocess, sys, tempfile, time, zlib
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
WS = ROOT.parent
OUT = ROOT / "analysis/lou-base"
BASE_FWU = OUT / "fpvos-cx10-lou-base-r18-calib.fwu"
sys.path.insert(0, str(WS / "fpvOS-upstream/tools/fpvos-update"))
from package import build as build_package  # noqa: E402

def sha256(b): return hashlib.sha256(b).hexdigest()

S62 = b"""#!/bin/sh
# CX10 panel fix v2 (r18b): i2c adapter /dev nodes appear after rcS
# (deferred probe); S45 bias writes miss /dev/i2c-4 and kestrel
# panel opens /dev/i2c-1 once at S60 without retry. Wait longer,
# force bias, restart kestrel if bias was late or ADC unavailable.
case "${1:-start}" in
    start) ;;
    *) exit 0 ;;
esac
(
    i=0
    while [ ! -c /dev/i2c-1 ] || [ ! -c /dev/i2c-4 ]; do
        i=$((i + 1))
        if [ "$i" -gt 240 ]; then
            echo "cx10-panel-fix: i2c nodes still missing after 120s"
            ls /dev/i2c-* 2>/dev/null
            ls /sys/bus/i2c/devices/ 2>/dev/null
            exit 0
        fi
        sleep 0.5
    done
    echo "cx10-panel-fix: /dev/i2c-1 and /dev/i2c-4 present after $((i / 2))s"
    late=0
    for reg in 0x00 0x01; do
        cur=$(i2cget -y 4 0x3e "$reg" 2>/dev/null || echo "")
        if [ "$cur" != "0x14" ]; then
            late=1
            i2cset -y 4 0x3e "$reg" 0x14 2>/dev/null &&
                echo "cx10-panel-fix: bias reg $reg set 0x14 (was $cur)" ||
                echo "cx10-panel-fix: bias reg $reg write failed (was $cur)"
        else
            echo "cx10-panel-fix: bias reg $reg already 0x14"
        fi
    done
    sleep 2
    if [ "$late" = 1 ] || grep -q "panel: ADC=unavailable" /run/kestrel-gnd/current.log 2>/dev/null; then
        echo "cx10-panel-fix: restarting kestrel (late=$late)"
        /etc/init.d/S60kestrel-gnd restart
        sleep 3
        grep "panel:" /run/kestrel-gnd/current.log 2>/dev/null ||
            echo "cx10-panel-fix: no panel line after restart"
    else
        echo "cx10-panel-fix: panel already ready, no restart needed"
    fi
) &
exit 0
"""

base = BASE_FWU.read_bytes()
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
kernel, dtb, rootfs_raw = (parts[board["names"][i]] for i in range(3))
print(f"r18-calib base {len(base)} sha256 {sha256(base)}")
print(f"kernel {len(kernel)} dtb {len(dtb)} sha256 {sha256(dtb)} (reused)")

# verify DTB: aliases + i2c4 okay + vin props
with tempfile.TemporaryDirectory() as tmp:
    p = Path(tmp) / "dtb"
    p.write_bytes(dtb)
    def fdtget(*a):
        return subprocess.run(["fdtget", *a], check=True,
                              capture_output=True, text=True).stdout.strip()
    assert fdtget("-t", "s", str(p), "/aliases", "i2c4") == "/soc/i2c@1208000"
    assert fdtget("-t", "s", str(p), "/aliases", "i2c1") == "/soc/i2c@1202000"
    assert fdtget("-t", "s", str(p), "/soc/i2c@1208000", "status") == "okay"
    assert fdtget("-t", "i", str(p), "/soc/temperature@a108000",
                  "artosyn,vin-channel") == "1"
    assert fdtget("-t", "i", str(p), "/soc/temperature@a108000",
                  "artosyn,vin-ratio-permille") == "1000"
print("DTB verified: i2c1/i2c4 aliases, i2c4 okay, vin ch1 ratio1000")

# rootfs: replace S62
assert rootfs_raw[:4] == bytes.fromhex("27051956")
cpio = gzip.decompress(rootfs_raw[64:])
out = io.BytesIO()
pos, replaced = 0, False
while True:
    assert cpio[pos:pos+6] == b"070701", (pos, cpio[pos:pos+6])
    fields = [int(cpio[pos+6+i*8:pos+14+i*8], 16) for i in range(13)]
    ino, mode, uid, gid, nlink, mtime, filesize = fields[:7]
    devmaj, devmin, rdevmaj, rdevmin, namesize, check = fields[7:]
    name = cpio[pos+110:pos+110+namesize-1].decode()
    data_start = pos + 110 + namesize
    data_start += (-data_start) % 4
    data = cpio[data_start:data_start+filesize]
    if name == "etc/init.d/S62cx10-panel-fix":
        data = S62
        replaced = True
        print(f"replaced S62 ({len(S62)} bytes)")
    hdr = b"070701" + b"".join(
        f"{v:08x}".encode() for v in
        [ino, mode, uid, gid, nlink, mtime, len(data),
         devmaj, devmin, rdevmaj, rdevmin, namesize, check])
    out.write(hdr)
    out.write(name.encode() + b"\0")
    out.write(b"\0" * (-(110 + namesize) % 4))
    out.write(data)
    out.write(b"\0" * (-len(data) % 4))
    pos = data_start + filesize
    pos += (-pos) % 4
    if name == "TRAILER!!!":
        break
assert replaced
gz = gzip.compress(out.getvalue(), compresslevel=9, mtime=0)
hdr = struct.pack(">7I4B32s", 0x27051956, 0, int(time.time()), len(gz),
                  0, 0, zlib.crc32(gz) & 0xffffffff, 5, 22, 3, 0, b"")
hdr = hdr[:4] + struct.pack(">I", zlib.crc32(hdr) & 0xffffffff) + hdr[8:]
rootfs = hdr + gz
print(f"rootfs {len(rootfs)} sha256 {sha256(rootfs)}")

with tempfile.TemporaryDirectory() as tmp:
    images = Path(tmp)
    (images / "kernel.img").write_bytes(kernel)
    (images / "goggles-l.dtb").write_bytes(dtb)
    (images / "rootfs.cpio.uboot").write_bytes(rootfs)
    payload = build_package(images, board, release="lou-base-r18-calib")
out_fwu = OUT / "fpvos-cx10-lou-base-r18-calib.fwu"
out_fwu.write_bytes(payload)
print(f"fwu {len(payload)} sha256 {sha256(payload)} -> {out_fwu}")
