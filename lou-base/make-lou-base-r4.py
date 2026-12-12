#!/usr/bin/env python3
"""lou-base r4: r3 + S62 panel-fix watcher (key fix).

Evidence (key-diag v2 20261212-221959 + r3 boot log):
- dev runtime correct, gnd401 dispatched, panel: ADC=unavailable.
- No process holds /dev/i2c-1; hardware reads fine later (OK=1354mV).
- r3 boot log: S45 panel WARN "/dev/i2c-4 not present" -- i2c adapter
  devtmpfs nodes do not exist yet during rcS, although i2c-dev and
  DesignWare are builtin. Nodes appear sometime after boot.
- Panel opens /dev/i2c-1 once at kestrel start (S60) and never retries,
  so keys are dead for the whole session. Bias IC also never got its
  0x14 writes at S45 (display still normal: bias retained/default).

Fix: new etc/init.d/S62cx10-panel-fix. In background it waits up to
60 s for /dev/i2c-1 and /dev/i2c-4, then (a) writes LCD bias regs
0x00/0x01 = 0x14 if needed, (b) if kestrel current.log shows
ADC=unavailable, restarts S60 once so panel reopens with nodes present.
Console logging with uptime stamps for verification.

Kernel/DTB byte-identical from r3 .fwu; rootfs = r3 rootfs + S62 only.
Source/licence: lou kernel/rootfs GPLv3, dev runtime GPLv3.
"""
import gzip, hashlib, io, json, struct, sys, time, zlib
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
WS = ROOT.parent
OUT = ROOT / "analysis/lou-base"
R3_FWU = OUT / "fpvos-cx10-lou-base-r3.fwu"
sys.path.insert(0, str(WS / "fpvOS-upstream/tools/fpvos-update"))
from package import build as build_package  # noqa: E402

def sha256(b): return hashlib.sha256(b).hexdigest()

S62 = b"""#!/bin/sh
# CX10 panel fix: i2c adapter /dev nodes appear after rcS (deferred
# probe), but kestrel panel opens /dev/i2c-1 once at S60 and never
# retries -> keys dead; S45 bias writes also missed /dev/i2c-4.
# Wait for the nodes, set bias, restart kestrel once if needed.
case "${1:-start}" in
    start) ;;
    *) exit 0 ;;
esac
(
    i=0
    while [ ! -c /dev/i2c-1 ] || [ ! -c /dev/i2c-4 ]; do
        i=$((i + 1))
        if [ "$i" -gt 120 ]; then
            echo "cx10-panel-fix: i2c nodes still missing after 60s, giving up"
            exit 0
        fi
        sleep 0.5
    done
    echo "cx10-panel-fix: /dev/i2c-1 and /dev/i2c-4 present after $((i / 2))s"
    for reg in 0x00 0x01; do
        cur=$(i2cget -y 4 0x3e "$reg" 2>/dev/null || echo "")
        if [ "$cur" != "0x14" ]; then
            i2cset -y 4 0x3e "$reg" 0x14 2>/dev/null &&
                echo "cx10-panel-fix: bias reg $reg set 0x14 (was $cur)" ||
                echo "cx10-panel-fix: bias reg $reg write failed (was $cur)"
        else
            echo "cx10-panel-fix: bias reg $reg already 0x14"
        fi
    done
    # give kestrel a moment to finish starting before judging its log
    sleep 2
    if grep -q "panel: ADC=unavailable" /run/kestrel-gnd/current.log 2>/dev/null; then
        echo "cx10-panel-fix: panel ADC unavailable, restarting kestrel"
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

# --- split r3 .fwu ---
r3 = R3_FWU.read_bytes()
header = r3[:512]
assert header[:8] == b"FPVOSUP1"
version, board_id, total, count = struct.unpack_from("<IIII", header, 8)
assert (version, board_id, total, count) == (1, 401, len(r3), 3)
board = json.loads((ROOT / "upstream-integration/lou-ab-backend/profile.json").read_text())
parts, offset = {}, 512
for i in range(count):
    name_raw, size, digest_raw, flags = struct.unpack_from("<32sI64sI", header, 96 + 104 * i)
    name = name_raw.split(b"\0", 1)[0].decode()
    digest = digest_raw.split(b"\0", 1)[0].decode()
    blob = r3[offset:offset + size]
    assert name == board["names"][i] and flags == 0 and digest == sha256(blob)
    parts[name] = blob
    offset += size
assert offset == len(r3)
kernel, dtb, rootfs_raw = (parts[board["names"][i]] for i in range(3))
print(f"r3 fwu {len(r3)} sha256 {sha256(r3)}")

# --- rootfs: insert S62 before TRAILER ---
assert rootfs_raw[:4] == bytes.fromhex("27051956")
cpio = gzip.decompress(rootfs_raw[64:])
out = io.BytesIO()
pos, inserted = 0, False
while True:
    assert cpio[pos:pos+6] == b"070701", (pos, cpio[pos:pos+6])
    fields = [int(cpio[pos+6+i*8:pos+14+i*8], 16) for i in range(13)]
    ino, mode, uid, gid, nlink, mtime, filesize, devmaj, devmin, rdevmaj, rdevmin, namesize, check = fields
    name = cpio[pos+110:pos+110+namesize-1].decode()
    data_start = pos + 110 + namesize
    data_start += (-data_start) % 4
    data = cpio[data_start:data_start+filesize]
    assert name != "etc/init.d/S62cx10-panel-fix", "S62 already present"
    if name == "TRAILER!!!" and not inserted:
        sname = b"etc/init.d/S62cx10-panel-fix\0"
        hdr = b"070701" + b"".join(
            f"{v:08x}".encode() for v in
            [999999, 0o100755, 0, 0, 1, int(time.time()), len(S62),
             0, 0, 0, 0, len(sname), 0])
        out.write(hdr)
        out.write(sname)
        out.write(b"\0" * (-(110 + len(sname)) % 4))
        out.write(S62)
        out.write(b"\0" * (-len(S62) % 4))
        inserted = True
        print(f"inserted etc/init.d/S62cx10-panel-fix ({len(S62)} bytes, mode 755)")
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
assert inserted
gz = gzip.compress(out.getvalue(), compresslevel=9, mtime=0)
hdr = struct.pack(">7I4B32s", 0x27051956, 0, int(time.time()), len(gz),
                  0, 0, zlib.crc32(gz) & 0xffffffff, 5, 22, 3, 0, b"")
hdr = hdr[:4] + struct.pack(">I", zlib.crc32(hdr) & 0xffffffff) + hdr[8:]
rootfs = hdr + gz
print(f"rootfs {len(rootfs)} sha256 {sha256(rootfs)}")

import tempfile
with tempfile.TemporaryDirectory() as tmp:
    images = Path(tmp)
    (images / "kernel.img").write_bytes(kernel)
    (images / "goggles-l.dtb").write_bytes(dtb)
    (images / "rootfs.cpio.uboot").write_bytes(rootfs)
    payload = build_package(images, board, release="lou-base-r4")
out_fwu = OUT / "fpvos-cx10-lou-base-r4.fwu"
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
print(f"fwu {len(payload)} sha256 {sha256(payload)} -> {out_fwu}")
