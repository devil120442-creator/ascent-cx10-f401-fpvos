#!/usr/bin/env python3
"""lou-base r6: switchable radio firmware (stock bb_demo / Open8030).

r5 forced Open8030 via /etc/default/ar9311-radio, which breaks pairing
with a stock air unit. The goggles menu (RADIO > VRX Radio Firmware)
saves ar8030_firmware (0 stock, 1 Open8030, default 1) in
/var/lib/kestrel/receiver.conf ("key: value" lines), but on native
SDIO boards nothing applies it: kestrel restart_with() returns early
and S44 loads whatever /etc/default/ar9311-radio says at boot.

r6 adds S43cx10-radio-fw (before S44ar9311-radio): brings SD state up
early (S45ar9311-sd + S46kestrel-state, both idempotent; rcS reruns
them harmlessly), reads ar8030_firmware from receiver.conf, falls
back to persist flag /persist/fpvos/radio-fw (stock|open8030), else
Open8030, and writes /etc/default/ar9311-radio accordingly.
Menu switch + reboot takes effect. cx10-radio-switch.exe is the PC
backup (writes both receiver.conf key and persist flag + reboot).
Kernel/DTB byte-identical from r5; S59 migration kept.
"""
import gzip, hashlib, io, json, struct, sys, time, zlib
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
WS = ROOT.parent
OUT = ROOT / "analysis/lou-base"
R5_FWU = OUT / "fpvos-cx10-lou-base-r5.fwu"
sys.path.insert(0, str(WS / "fpvOS-upstream/tools/fpvos-update"))
from package import build as build_package  # noqa: E402

def sha256(b): return hashlib.sha256(b).hexdigest()

S43 = b"""#!/bin/sh
# CX10 radio firmware select (r6): menu RADIO > VRX Radio Firmware
# saves ar8030_firmware (0 stock, 1 Open8030) in receiver.conf, but
# native SDIO has no live-apply path; S44 loads /etc/default/
# ar9311-radio at boot. Read the menu setting here (before S44) so
# menu switch + reboot takes effect. Fallback: persist flag
# /persist/fpvos/radio-fw (stock|open8030, PC switch tool), else
# Open8030 (the setting's own default).
case "${1:-start}" in
    start) ;;
    *) exit 0 ;;
esac
# receiver.conf lives on SD state, normally mounted at S45/S46 --
# after S44. Bring it up early; both scripts are idempotent and rcS
# rerunning them is harmless.
[ -x /etc/init.d/S45ar9311-sd ] && /etc/init.d/S45ar9311-sd start
[ -x /etc/init.d/S46kestrel-state ] && /etc/init.d/S46kestrel-state start
sel=""
conf=/var/lib/kestrel/receiver.conf
if [ -f "$conf" ]; then
    val=$(sed -n 's/^ar8030_firmware:[[:space:]]*//p' "$conf" | tail -n 1 | tr -d ' \\t\\r')
    case "$val" in
        0) sel=stock ;;
        1) sel=open8030 ;;
    esac
    [ -n "$sel" ] && echo "cx10-radio-fw: menu setting ar8030_firmware=$val"
fi
if [ -z "$sel" ]; then
    flag=$(cat /persist/fpvos/radio-fw 2>/dev/null | tr -d ' \\t\\r\\n')
    case "$flag" in
        stock|open8030) sel=$flag; echo "cx10-radio-fw: persist flag $flag" ;;
    esac
fi
case "$sel" in
    stock)
        printf 'firmware=bb_demo_gnd_3v3.img\\nconfig=bb_config_gnd.json\\n' \\
            > /etc/default/ar9311-radio
        echo "cx10-radio-fw: stock (bb_demo_gnd_3v3.img / bb_config_gnd.json)"
        ;;
    *)
        printf 'firmware=open8030.img\\nconfig=open8030.json\\n' \\
            > /etc/default/ar9311-radio
        echo "cx10-radio-fw: open8030 (open8030.img / open8030.json)"
        ;;
esac
exit 0
"""

r5 = R5_FWU.read_bytes()
header = r5[:512]
assert header[:8] == b"FPVOSUP1"
version, board_id, total, count = struct.unpack_from("<IIII", header, 8)
assert (version, board_id, total, count) == (1, 401, len(r5), 3)
board = json.loads((ROOT / "upstream-integration/lou-ab-backend/profile.json").read_text())
parts, offset = {}, 512
for i in range(count):
    name_raw, size, digest_raw, flags = struct.unpack_from("<32sI64sI", header, 96 + 104 * i)
    name = name_raw.split(b"\0", 1)[0].decode()
    digest = digest_raw.split(b"\0", 1)[0].decode()
    blob = r5[offset:offset + size]
    assert name == board["names"][i] and flags == 0 and digest == sha256(blob)
    parts[name] = blob
    offset += size
assert offset == len(r5)
kernel, dtb, rootfs_raw = (parts[board["names"][i]] for i in range(3))
print(f"r5 fwu {len(r5)} sha256 {sha256(r5)}")

assert rootfs_raw[:4] == bytes.fromhex("27051956")
cpio = gzip.decompress(rootfs_raw[64:])
out = io.BytesIO()
pos, inserted, saw_default, saw_s59 = 0, False, False, False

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
    assert name != "etc/init.d/S43cx10-radio-fw", "S43 already present"
    if name == "etc/default/ar9311-radio":
        assert b"open8030" in data, data
        saw_default = True
    if name == "etc/init.d/S59cx10-settings-migrate":
        saw_s59 = True
    if name == "TRAILER!!!" and not inserted:
        write_entry(out, 999997, 0o100755, int(time.time()),
                    b"etc/init.d/S43cx10-radio-fw\0", S43)
        inserted = True
        print(f"inserted S43cx10-radio-fw ({len(S43)} bytes)")
    write_entry(out, ino, mode, mtime, name.encode() + b"\0", data)
    pos = data_start + filesize
    pos += (-pos) % 4
    if name == "TRAILER!!!":
        break
assert inserted and saw_default and saw_s59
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
    payload = build_package(images, board, release="lou-base-r6")
out_fwu = OUT / "fpvos-cx10-lou-base-r6.fwu"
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
