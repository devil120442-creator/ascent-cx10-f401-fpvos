#!/usr/bin/env python3
"""lou-base r5: force Open8030 radio firmware + stored-settings migration.

Root cause (link-diag 20261212-225546): menu shows Open8030 but dmesg
shows bb_demo_gnd_3v3.img uploaded. S44ar9311-radio defaults to
open8030.img/open8030.json, but lou rootfs /etc/default/ar9311-radio
hardcodes firmware=bb_demo_gnd_3v3.img config=bb_config_gnd.json, and
nothing rewrites that file from the menu setting. Air unit (fpvOS,
Open8030) + goggles (stock bb_demo) = linked, handshake OK, no video.

Fix: /etc/default/ar9311-radio -> open8030.img/open8030.json.
Plus S59cx10-settings-migrate (before S60): back up receiver.conf /
peer files on SD state, rewrite stored 1920x1080@60 camera cfg tokens
to 1536x864@120 and air power 25 -> 150 where they appear as plain
key=value / token text; log what changed. Pairing files untouched
except same token rewrite. Kernel/DTB byte-identical from r4.
"""
import gzip, hashlib, io, json, struct, sys, time, zlib
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
WS = ROOT.parent
OUT = ROOT / "analysis/lou-base"
R4_FWU = OUT / "fpvos-cx10-lou-base-r4.fwu"
sys.path.insert(0, str(WS / "fpvOS-upstream/tools/fpvos-update"))
from package import build as build_package  # noqa: E402

def sha256(b): return hashlib.sha256(b).hexdigest()

RADIO_DEFAULT = b"firmware=open8030.img\nconfig=open8030.json\n"

S59 = b"""#!/bin/sh
# CX10 stored-settings migration (r5): stock-era camera cfg 1920x1080@60
# and air power 25mW are invalid for fpvOS Lite+ air (864p120, >=150mW).
# Back up once, rewrite plain-text tokens, log changes. Runs before S60.
case "${1:-start}" in
    start) ;;
    *) exit 0 ;;
esac
for f in /var/lib/kestrel/receiver.conf /var/lib/kestrel/peer; do
    [ -f "$f" ] || continue
    if grep -qE '1920x1080|power[^0-9]*25([^0-9]|$)' "$f" 2>/dev/null; then
        [ -f "$f.bak-r5" ] || cp -a "$f" "$f.bak-r5"
        sed -i -e 's/1920x1080@60/1536x864@120/g' -e 's/1920x1080/1536x864/g' "$f"
        echo "cx10-settings-migrate: $f camera cfg -> 1536x864@120 (backup .bak-r5)"
    fi
done
# air power: only clear key=value forms
f=/var/lib/kestrel/receiver.conf
if [ -f "$f" ] && grep -qE '(power|mw)[^0-9=]*=[[:space:]]*25([^0-9]|$)' "$f" 2>/dev/null; then
    [ -f "$f.bak-r5" ] || cp -a "$f" "$f.bak-r5"
    sed -i -E 's/((power|mw)[^0-9=]*=[[:space:]]*)25([^0-9]|$)/\\1150\\3/g' "$f"
    echo "cx10-settings-migrate: air power 25 -> 150 mW"
fi
echo "cx10-settings-migrate: done"
exit 0
"""

r4 = R4_FWU.read_bytes()
header = r4[:512]
assert header[:8] == b"FPVOSUP1"
version, board_id, total, count = struct.unpack_from("<IIII", header, 8)
assert (version, board_id, total, count) == (1, 401, len(r4), 3)
board = json.loads((ROOT / "upstream-integration/lou-ab-backend/profile.json").read_text())
parts, offset = {}, 512
for i in range(count):
    name_raw, size, digest_raw, flags = struct.unpack_from("<32sI64sI", header, 96 + 104 * i)
    name = name_raw.split(b"\0", 1)[0].decode()
    digest = digest_raw.split(b"\0", 1)[0].decode()
    blob = r4[offset:offset + size]
    assert name == board["names"][i] and flags == 0 and digest == sha256(blob)
    parts[name] = blob
    offset += size
assert offset == len(r4)
kernel, dtb, rootfs_raw = (parts[board["names"][i]] for i in range(3))
print(f"r4 fwu {len(r4)} sha256 {sha256(r4)}")

assert rootfs_raw[:4] == bytes.fromhex("27051956")
cpio = gzip.decompress(rootfs_raw[64:])
out = io.BytesIO()
pos, inserted, replaced = 0, False, False

def write_entry(out, ino, mode, mtime, name_b, data):
    hdr = b"070701" + b"".join(
        f"{v:08x}".encode() for v in
        [ino, mode, 0, 0, 1, mtime, len(data), 0, 0, 0, 0, len(name_b), 0])
    out.write(hdr); out.write(name_b)
    out.write(b"\0" * (-(110 + len(name_b)) % 4))
    out.write(data); out.write(b"\0" * (-len(data) % 4))

while True:
    assert cpio[pos:pos+6] == b"070701"
    fields = [int(cpio[pos+6+i*8:pos+14+i*8], 16) for i in range(13)]
    ino, mode, uid, gid, nlink, mtime, filesize = fields[:7]
    namesize = fields[11]
    name = cpio[pos+110:pos+110+namesize-1].decode()
    data_start = pos + 110 + namesize
    data_start += (-data_start) % 4
    data = cpio[data_start:data_start+filesize]
    if name == "etc/default/ar9311-radio":
        assert b"bb_demo" in data, data
        data = RADIO_DEFAULT
        replaced = True
        print("replaced etc/default/ar9311-radio -> open8030")
    if name == "TRAILER!!!" and not inserted:
        write_entry(out, 999998, 0o100755, int(time.time()),
                    b"etc/init.d/S59cx10-settings-migrate\0", S59)
        inserted = True
        print(f"inserted S59cx10-settings-migrate ({len(S59)} bytes)")
    write_entry(out, ino, mode, mtime, name.encode() + b"\0", data)
    pos = data_start + filesize
    pos += (-pos) % 4
    if name == "TRAILER!!!":
        break
assert inserted and replaced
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
    payload = build_package(images, board, release="lou-base-r5")
out_fwu = OUT / "fpvos-cx10-lou-base-r5.fwu"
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
