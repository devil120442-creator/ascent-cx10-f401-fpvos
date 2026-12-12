#!/usr/bin/env python3
"""lou-base r2: r1 (lou kernel+rootfs + our DTB shim/hog/adc-keys) with
kestrel runtime replaced by dev runtime (gnd401 namespace: front-panel
keys via /dev/i2c-1 slave 0x54). adc-keys/SoC-ADC path is dead code in
stock firmware, so lou's key path never worked on CX10; r1 confirmed
display normal, keys dead.

Root compatible first entry is caddx,ascent-f401, so dev runtime
dispatches to gnd401. r28 proved runtime swap does not affect colors
(in our build); lou rootfs S60 mounts runtime.squashfs generically.

Source/licence: kernel/rootfs from lou fpvos-goggles-l.fwu (GPLv3),
runtime from our dev build of fpvOS kestrel (GPLv3).
"""
import gzip, hashlib, io, json, shutil, struct, subprocess, sys, tempfile, time, zlib
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
WS = ROOT.parent
LOU = ROOT / "analysis/lou-fwu/unpacked"
OUT = ROOT / "analysis/lou-base"
DEV_RUNTIME = WS / ".fpvos-build/output/kestrel-runtime/runtime-ascent.squashfs"
sys.path.insert(0, str(WS / "fpvOS-upstream/tools/fpvos-update"))
from package import build as build_package  # noqa: E402

def sha256(b): return hashlib.sha256(b).hexdigest()

dev = DEV_RUNTIME.read_bytes()
assert sha256(dev) == "1dcac6e8443c43bcd95da924c5b8ab1545b71da59d6255e41fe2789f830a9d0d", sha256(dev)
replacements = {
    "usr/share/kestrel/runtime.squashfs": dev,
    "usr/share/kestrel/runtime.sha256": f"{sha256(dev)}  runtime.squashfs\n".encode(),
}

# --- unpack lou rootfs: uboot header + gzip + newc cpio ---
raw = (LOU / "rootfs.cpio.uboot").read_bytes()
assert raw[:4] == bytes.fromhex("27051956")
cpio = gzip.decompress(raw[64:])

out = io.BytesIO()
pos, replaced = 0, set()
while True:
    assert cpio[pos:pos+6] == b"070701", (pos, cpio[pos:pos+6])
    fields = [int(cpio[pos+6+i*8:pos+14+i*8], 16) for i in range(13)]
    ino, mode, uid, gid, nlink, mtime, filesize, devmaj, devmin, rdevmaj, rdevmin, namesize, check = fields
    name = cpio[pos+110:pos+110+namesize-1].decode()
    data_start = pos + 110 + namesize
    data_start += (-data_start) % 4
    data = cpio[data_start:data_start+filesize]
    if name in replacements:
        data = replacements[name]
        replaced.add(name)
        print(f"replaced {name}: {filesize} -> {len(data)}")
    hdr = b"070701" + b"".join(
        f"{v:08x}".encode() for v in
        [ino, mode, uid, gid, nlink, mtime, len(data), devmaj, devmin, rdevmaj, rdevmin, namesize, check])
    out.write(hdr)
    out.write(name.encode() + b"\0")
    out.write(b"\0" * (-(110 + namesize) % 4))
    out.write(data)
    out.write(b"\0" * (-len(data) % 4))
    pos = data_start + filesize
    pos += (-pos) % 4
    if name == "TRAILER!!!":
        break
assert replaced == set(replacements), replaced
new_cpio = out.getvalue()
gz = gzip.compress(new_cpio, compresslevel=9, mtime=0)

# --- uboot legacy header (replicate lou fields: arm64 ramdisk, no comp) ---
hdr = struct.pack(">7I4B32s", 0x27051956, 0, int(time.time()), len(gz),
                  0, 0, zlib.crc32(gz) & 0xffffffff, 5, 22, 3, 0, b"")
hdr = hdr[:4] + struct.pack(">I", zlib.crc32(hdr) & 0xffffffff) + hdr[8:]
rootfs = hdr + gz
print(f"rootfs {len(rootfs)} sha256 {sha256(rootfs)}")

# verify round-trip
chk = gzip.decompress(rootfs[64:])
assert b"gnd401" not in chk  # runtime is squashfs, opaque
assert dev[:64] in chk

board = json.loads((ROOT / "upstream-integration/lou-ab-backend/profile.json").read_text())
kernel = LOU / "kernel.img"
dtb = (OUT / "lou-base-r1.dtb").read_bytes()
with tempfile.TemporaryDirectory() as tmp:
    images = Path(tmp)
    shutil.copyfile(kernel, images / "kernel.img")
    (images / "goggles-l.dtb").write_bytes(dtb)
    (images / "rootfs.cpio.uboot").write_bytes(rootfs)
    payload = build_package(images, board, release="lou-base-r2")
out_fwu = OUT / "fpvos-cx10-lou-base-r2.fwu"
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
for i, want in enumerate([kernel.read_bytes(), dtb, rootfs]):
    name_raw, size, digest_raw, flags = struct.unpack_from("<32sI64sI", header, 96 + 104 * i)
    name = name_raw.split(b"\0", 1)[0].decode()
    digest = digest_raw.split(b"\0", 1)[0].decode()
    assert name == board["names"][i] and flags == 0
    assert payload[offset:offset + size] == want and digest == sha256(want)
    assert size <= board["limits"][i], (name, size)
    print(f"{name} {size} sha256 {digest}")
    offset += size
assert offset == len(payload)
print(f"fwu {len(payload)} sha256 {sha256(payload)} -> {out_fwu}")
