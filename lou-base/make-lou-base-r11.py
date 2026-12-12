#!/usr/bin/env python3
"""lou-base r11: user toggle for arm auto-record.

r10 auto-record (S65) could only be disabled via persist flag
/persist/fpvos/auto-record (PC/SSH). r11 adds an on-device switch:
hold ESC 3 seconds to toggle the flag (S65 reads it on every armed
transition, so it takes effect immediately, no reboot). Implemented
inside the existing S64 panel poller (single i2c-1 reader; REC 3s
still toggles radio firmware + reboot). ESC=600mV on panel ADC.
Kernel/DTB/rootfs otherwise identical to r10.
"""
import gzip, hashlib, io, json, struct, sys, time, zlib
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
WS = ROOT.parent
OUT = ROOT / "analysis/lou-base"
BASE_FWU = OUT / "fpvos-cx10-lou-base-r10.fwu"
sys.path.insert(0, str(WS / "fpvOS-upstream/tools/fpvos-update"))
from package import build as build_package  # noqa: E402

def sha256(b): return hashlib.sha256(b).hexdigest()

S64 = b"""#!/bin/sh
# CX10 key-combo switches: menu VRX Radio Firmware item is disabled
# on native SDIO boards, so hold REC 3s to toggle radio firmware
# (r9, reboot to apply). r11: hold ESC 3s to toggle arm auto-record
# on/off via /persist/fpvos/auto-record (S65 reads it on every
# armed transition, immediate effect, no reboot).
# Panel ADC: i2c-1 slave 0x54 reg 0, 2 bytes BE,
# mV = ((raw>>4)&0xff)*12.9 ; REC=400mV, ESC=600mV. i2cget word
# read returns byte-swapped value, swap back before computing.
case "${1:-start}" in
    start) ;;
    *) exit 0 ;;
esac
(
    n=0; while [ ! -e /dev/i2c-1 ] && [ $n -lt 60 ]; do sleep 1; n=$((n+1)); done
    if grep -q open8030 /etc/default/ar9311-radio 2>/dev/null; then loaded=open8030; else loaded=stock; fi
    ar=$(cat /persist/fpvos/auto-record 2>/dev/null)
    [ "$ar" = 0 ] && ar=off || ar=on
    echo "cx10-radio-key: loaded=$loaded, hold REC 3s toggle radio; auto-record=$ar, hold ESC 3s toggle"
    held_rec=0; held_esc=0; esc_latched=0
    while :; do
        sleep 0.3
        v=$(i2cget -y 1 0x54 0x00 w 2>/dev/null) || { held_rec=0; held_esc=0; continue; }
        raw=$(( ((v & 0xff) << 8) | ((v >> 8) & 0xff) ))
        mv=$(( ((raw >> 4) & 0xff) * 129 / 10 ))
        if [ "$mv" -gt 311 ] && [ "$mv" -lt 489 ]; then
            held_rec=$((held_rec+1)); held_esc=0; esc_latched=0
        elif [ "$mv" -gt 511 ] && [ "$mv" -lt 689 ]; then
            held_esc=$((held_esc+1)); held_rec=0
        else
            held_rec=0; held_esc=0; esc_latched=0
        fi
        if [ "$held_esc" -ge 10 ] && [ "$esc_latched" = 0 ]; then
            esc_latched=1; held_esc=0
            mkdir -p /persist/fpvos 2>/dev/null
            if [ "$(cat /persist/fpvos/auto-record 2>/dev/null)" = 0 ]; then
                printf '1\n' > /persist/fpvos/auto-record
                echo "cx10-auto-record: ESC long-press, auto-record ON"
            else
                printf '0\n' > /persist/fpvos/auto-record
                echo "cx10-auto-record: ESC long-press, auto-record OFF"
            fi
            sync
        fi
        if [ "$held_rec" -ge 10 ]; then
            if [ "$loaded" = open8030 ]; then want=stock; val=0; else want=open8030; val=1; fi
            echo "cx10-radio-key: REC long-press, switching $loaded -> $want, rebooting"
            conf=/var/lib/kestrel/receiver.conf
            if [ -f "$conf" ]; then
                tmp=/tmp/.cx10-receiver.conf.$$
                grep -v '^ar8030_firmware:' "$conf" > "$tmp" 2>/dev/null
                printf 'ar8030_firmware: %s\n' "$val" >> "$tmp"
                cat "$tmp" > "$conf"
                rm -f "$tmp"
            fi
            mkdir -p /persist/fpvos 2>/dev/null
            printf '%s\n' "$want" > /persist/fpvos/radio-fw 2>/dev/null
            sync
            reboot
            exit 0
        fi
    done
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
print(f"r10 fwu {len(base)} sha256 {sha256(base)}")

assert rootfs_raw[:4] == bytes.fromhex("27051956")
cpio = gzip.decompress(rootfs_raw[64:])
out = io.BytesIO()
pos, replaced, saw_s65 = 0, False, False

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
    if name == "etc/init.d/S64cx10-radio-key":
        data = S64
        replaced = True
        print(f"replaced S64cx10-radio-key ({len(S64)} bytes)")
    if name == "etc/init.d/S65cx10-auto-record":
        saw_s65 = True
        assert b"auto-record" in data
    write_entry(out, ino, mode, mtime, name.encode() + b"\0", data)
    pos = data_start + filesize
    pos += (-pos) % 4
    if name == "TRAILER!!!":
        break
assert replaced and saw_s65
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
    payload = build_package(images, board, release="lou-base-r11")
out_fwu = OUT / "fpvos-cx10-lou-base-r11.fwu"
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
