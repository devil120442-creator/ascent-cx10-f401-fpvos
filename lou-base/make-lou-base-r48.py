"""lou-base r48: boot diagnostic (kestrel startup segment).

r47 measured ~27 s boot to keys responsive (user, 2026-12-14);
its rcS log shows rcS starts at uptime 9.46 s, all init ends
13.26 s, kestrel starts 13.16 s -- so ~14 s sits between kestrel
start and keys responsive, and S40/S50 together cost ~0.1 s.
r48 is based on the r47 fwu, runtime/kernel/DTB unchanged:
- S66cx10-boot-watch: background watcher appending timestamped
  transitions to /run/cx10-boot.log (i2c-1/i2c-4 nodes, kestrel
  log, panel ADC line, first ar8030 diag, 2 s heartbeat until
  panel ready) to locate the 14 s.
- Non-display services moved after kestrel: S40network ->
  S70network, S50crond -> S71crond, S50dropbear -> S72dropbear
  (SSH a little later). S40ar9311-usb stays: S61 bridge mode and
  the fetch tool depend on the gadget, and it costs ~0.05 s.
Candidate, not hardware-confirmed. Recovery r47/r46/r23.
"""
import gzip, hashlib, io, json, struct, sys, tempfile, time, zlib
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
WS = ROOT.parent
OUT = ROOT / "analysis/lou-base"
BASE_FWU = OUT / "fpvos-cx10-lou-base-r47.fwu"
sys.path.insert(0, str(WS / "fpvOS-upstream/tools/fpvos-update"))
from package import build as build_package  # noqa: E402

def sha256(b): return hashlib.sha256(b).hexdigest()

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
print(f"r47 base fwu {len(base)} sha256 {sha256(base)}")

assert rootfs_raw[:4] == bytes.fromhex("27051956")
cpio = gzip.decompress(rootfs_raw[64:])

entries = []
pos = 0
while True:
    assert cpio[pos:pos+6] == b"070701"
    fields = [int(cpio[pos+6+i*8:pos+14+i*8], 16) for i in range(13)]
    ino, mode, uid, gid, nlink, mtime, filesize = fields[:7]
    namesize = fields[11]
    name = cpio[pos+110:pos+110+namesize-1].decode()
    data_start = pos + 110 + namesize
    data_start += (-data_start) % 4
    data = cpio[data_start:data_start+filesize]
    entries.append([name, mode, ino, uid, gid, nlink, mtime, data])
    pos = data_start + filesize
    pos += (-pos) % 4
    if name == "TRAILER!!!":
        break
by_name = {e[0]: e for e in entries}
runtime = by_name["usr/share/kestrel/runtime.squashfs"][7]
print(f"r47 runtime kept {len(runtime)} sha256 {sha256(runtime)}")

WATCH = """#!/bin/sh
# r48 boot watcher: timestamp when i2c nodes / kestrel log / panel
# ADC become ready, to locate the ~14 s between kestrel start
# (uptime ~13.2) and keys responsive (~27 s). Appends to the same
# /run/cx10-boot.log the fetch tool captures. Diagnostic only.
case "${1:-start}" in
    start) ;;
    *) exit 0 ;;
esac
(
    log=/run/cx10-boot.log
    up() { cut -d' ' -f1 /proc/uptime; }
    echo "cx10-diag boot uptime=$(up) watch start" >> "$log"
    seen_i2c1=; seen_i2c4=; seen_klog=; seen_panel=; seen_diag=
    i=0
    while [ "$i" -lt 300 ]; do
        i=$((i + 1))
        if [ -z "$seen_i2c1" ] && [ -c /dev/i2c-1 ]; then
            seen_i2c1=1; echo "cx10-diag boot uptime=$(up) watch i2c-1 present" >> "$log"
        fi
        if [ -z "$seen_i2c4" ] && [ -c /dev/i2c-4 ]; then
            seen_i2c4=1; echo "cx10-diag boot uptime=$(up) watch i2c-4 present" >> "$log"
        fi
        klog=/run/kestrel-gnd/current.log
        if [ -z "$seen_klog" ] && [ -s "$klog" ]; then
            seen_klog=1; echo "cx10-diag boot uptime=$(up) watch kestrel log present" >> "$log"
        fi
        if [ -z "$seen_panel" ] && [ -f "$klog" ]; then
            line=$(grep -m1 'panel: ADC=' "$klog" 2>/dev/null)
            if [ -n "$line" ]; then
                seen_panel=1
                echo "cx10-diag boot uptime=$(up) watch panel line: $line" >> "$log"
            fi
        fi
        if [ -z "$seen_diag" ] && [ -f "$klog" ] && grep -q 'ar8030: diag' "$klog" 2>/dev/null; then
            seen_diag=1; echo "cx10-diag boot uptime=$(up) watch first ar8030 diag" >> "$log"
        fi
        if [ -n "$seen_panel" ] && [ -n "$seen_i2c1" ] && [ -n "$seen_diag" ]; then
            echo "cx10-diag boot uptime=$(up) watch done" >> "$log"
            exit 0
        fi
        if [ $((i % 10)) -eq 0 ]; then
            echo "cx10-diag boot uptime=$(up) watch heartbeat i2c1=${seen_i2c1:-0} i2c4=${seen_i2c4:-0} klog=${seen_klog:-0} panel=${seen_panel:-0} diag=${seen_diag:-0}" >> "$log"
        fi
        sleep 0.2
    done
    echo "cx10-diag boot uptime=$(up) watch timeout 60s" >> "$log"
) &
exit 0
"""

renames = {
    "etc/init.d/S40network": "etc/init.d/S70network",
    "etc/init.d/S50crond": "etc/init.d/S71crond",
    "etc/init.d/S50dropbear": "etc/init.d/S72dropbear",
}
for old in renames:
    assert old in by_name, old
assert "etc/init.d/S66cx10-boot-watch" not in by_name
# insert watcher before TRAILER, mode from S62 (executable script)
ref = by_name["etc/init.d/S62cx10-panel-fix"]
watcher = ["etc/init.d/S66cx10-boot-watch", ref[1], max(e[2] for e in entries) + 1,
           0, 0, 1, int(time.time()), WATCH.encode()]
entries.insert(len(entries) - 1, watcher)

out = io.BytesIO()
renamed = set()
for name, mode, ino, uid, gid, nlink, mtime, data in entries:
    if name in renames:
        print(f"renamed {name} -> {renames[name]}")
        renamed.add(name)
        name = renames[name]
    namesize = len(name) + 1
    hdr = b"070701" + b"".join(
        f"{v:08x}".encode() for v in
        [ino, mode, uid, gid, nlink, mtime, len(data), 0, 0, 0, 0, namesize, 0])
    out.write(hdr); out.write(name.encode() + b"\0")
    out.write(b"\0" * (-(110 + namesize) % 4))
    out.write(data); out.write(b"\0" * (-len(data) % 4))
assert renamed == set(renames)
gz = gzip.compress(out.getvalue(), compresslevel=9, mtime=0)
hdr = struct.pack(">7I4B32s", 0x27051956, 0, int(time.time()), len(gz),
                  0, 0, zlib.crc32(gz) & 0xffffffff, 5, 22, 3, 0, b"")
hdr = hdr[:4] + struct.pack(">I", zlib.crc32(hdr) & 0xffffffff) + hdr[8:]
rootfs = hdr + gz
print(f"rootfs {len(rootfs)} sha256 {sha256(rootfs)} limit {board['limits'][2]}")
assert len(rootfs) <= board["limits"][2]

with tempfile.TemporaryDirectory() as tmp:
    images = Path(tmp)
    (images / "kernel.img").write_bytes(kernel)
    (images / "goggles-l.dtb").write_bytes(dtb)
    (images / "rootfs.cpio.uboot").write_bytes(rootfs)
    payload = build_package(images, board, release="lou-base-r48")
out_fwu = OUT / "fpvos-cx10-lou-base-r48.fwu"
out_fwu.write_bytes(payload)

header = payload[:512]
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
