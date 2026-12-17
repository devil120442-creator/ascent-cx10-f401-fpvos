"""lou-base r102: r101 + USB gallery auto-OFF root fix.

Hardware 2026-12-17 20:03 Taipei: r101 still switched ON then
fell back OFF. The r100 test-v8 log (19:58) shows why:
"FAIL: bcdDevice write", verify readback bcdDevice=0x0618
(original untouched). bcdDevice must be valid BCD (every
nibble 0-9); the kernel refuses 0x010A/0x010B. r101 fixed only
the idProduct case compare. r102: PID 0x010C, serial
CX10-GALLERY-R102, bcdDevice 0x0102 (valid BCD). Daemon only
version strings; copy logic unchanged. Candidate, not
hardware-confirmed. Fallback r101/r100/r99/r98/r97/r96/r95/
r94/r90/r67. DOT-STATUS f16ff72b (Dot 19:55) read first.
"""
import gzip, hashlib, io, json, struct, sys, tempfile, time, zlib
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
WS = ROOT.parent
OUT = ROOT / "analysis/lou-base"
BASE_FWU = OUT / "fpvos-cx10-lou-base-r101.fwu"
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
print(f"r101 base fwu {len(base)} sha256 {sha256(base)}")
assert sha256(base) == "d447ef41583b7df710fda2145581244205b5c5f05adc100f8dd688d92702b9ec"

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

# --- r102: replace only the gallery daemon + switch script ---
cfg_name = "lib/firmware/open8030.json"
cfg = json.loads(by_name[cfg_name][7].decode())
assert cfg["baseband"]["basic"]["dev"]["mcs"]["slot"]["bw_auto"]["enable"] is True
assert b"USB_HOST_MAC=00:93:11:00:00:02" in by_name["etc/default/ar9311-usb"][7]
assert b"cx10-usb-gallery.on" in by_name["etc/init.d/S41cx10-usb-watch"][7]
gallery_src = ROOT / "upstream-integration/cx10-usb-gallery-mtp-src"
replacements = {
    "usr/sbin/cx10-gallery-mtp": (gallery_src / "cx10-gallery-mtp").read_bytes(),
    "usr/sbin/cx10-usb-gallery": (gallery_src / "cx10-usb-gallery").read_bytes(),
}
for name, data in replacements.items():
    assert name in by_name, name
    assert by_name[name][7] != data, f"{name} unchanged from r101"
assert replacements["usr/sbin/cx10-gallery-mtp"][:4] == b"\x7fELF"
assert replacements["usr/sbin/cx10-usb-gallery"].startswith(b"#!/bin/sh")
assert b"soft_connect" in replacements["usr/sbin/cx10-usb-gallery"]
assert b"fpvOS r102" in replacements["usr/sbin/cx10-gallery-mtp"]
assert b"OFF always works" in replacements["usr/sbin/cx10-usb-gallery"]
assert b"0x010c" in replacements["usr/sbin/cx10-usb-gallery"]
assert b"echo 0x0102 > \"$g/bcdDevice\"" in replacements["usr/sbin/cx10-usb-gallery"]
assert b"0x010b" not in replacements["usr/sbin/cx10-usb-gallery"]
assert b"case \"$pid\" in *010A*" not in replacements["usr/sbin/cx10-usb-gallery"]
print(f"gallery daemon {len(replacements['usr/sbin/cx10-gallery-mtp'])} bytes "
      f"sha256 {sha256(replacements['usr/sbin/cx10-gallery-mtp'])}, "
      f"script {len(replacements['usr/sbin/cx10-usb-gallery'])} bytes")

out = io.BytesIO()
replaced = set()
for name, mode, ino, uid, gid, nlink, mtime, data in entries:
    if name in replacements:
        data = replacements[name]
        replaced.add(name)
        print(f"replaced {name}: -> {len(data)}")
    namesize = len(name) + 1
    hdr = b"070701" + b"".join(
        f"{v:08x}".encode() for v in
        [ino, mode, uid, gid, nlink, mtime, len(data), 0, 0, 0, 0, namesize, 0])
    out.write(hdr); out.write(name.encode() + b"\0")
    out.write(b"\0" * (-(110 + namesize) % 4))
    out.write(data); out.write(b"\0" * (-len(data) % 4))
assert replaced == set(replacements), replaced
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
    payload = build_package(images, board, release="lou-base-r102")
out_fwu = OUT / "fpvos-cx10-lou-base-r102.fwu"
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
PARTITION_USABLE = 0x1500000 - 256*1024
assert len(payload) <= PARTITION_USABLE, (len(payload), PARTITION_USABLE)
print(f"partition usable {PARTITION_USABLE} headroom {PARTITION_USABLE-len(payload)}")
print(f"fwu {len(payload)} sha256 {sha256(payload)} -> {out_fwu}")
