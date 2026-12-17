"""lou-base r98: r97 + proven MTP endpoint layout (bulk OUT 0x02,
interrupt 0x83) + bulk/session robustness + fresh identity 0108.

r97 hardware (2026-12-17 19:22 Taipei, test-v6 log): PID_0107
WPD, DeviceInterfaceGUIDs in registry, Explorer node appeared
but opened empty; daemon still zero bulk MTP ops (only
GetDeviceStatus control). GUID/identity proven, bulk path not.
r92-r97 bulk OUT 0x01 + interrupt 0x82 was mistaken Android
alignment; Android f_mtp / uMTP use 0x81/0x02/0x83. r98 daemon:
that endpoint layout, one-read command containers with pushback,
implicit session for pre-OpenSession storage/device-prop
queries, idempotent OpenSession, GetExtendedEventData reply,
root prop-list depth, per-op rc log. Script: PID 0x0108 /
CX10-GALLERY-R98 / bcdDevice 0x0108 (avoid cached empty r97 WPD
instance), ON verify gates serial+bcdDevice readback, OFF
restore verifies readback and keeps backup on mismatch (Dot
19:10). Candidate, not hardware-confirmed. Fallback
r97/r96/r95/r94/r90/r67.

r97 was: r96 + fresh USB identity for MTP gallery.

r96 hardware (2026-12-17 19:05 Taipei, test-v5 log): PID_0106
enumerated status=OK class=WPD (WUDFWpdMtp, ProblemCode 0),
GetDeviceStatus reply wrote 4 bytes OK, OFF restored network,
yet still zero MTP ops and no Explorer device. PID 0106 first
enumerated under r95, whose DeviceInterfaceGUID ext-prop was
garbled (UTF-16); Windows caches MS OS descriptor results per
VID/PID/bcdDevice/serial and does not re-query a seen device,
so the r96 GUID fix may never have been read. r97 switches the
MTP gadget to a never-seen identity (PID 0x0107, serial
CX10-GALLERY-R97, bcdDevice 0x0107; originals saved/restored on
OFF) to force a fresh MS OS descriptor query. Dot 19:04
verified the r96 0x67 fix; acceptance stays split (0x67 write,
first GetDeviceInfo, Explorer copy, read-only, OFF SSH).
r97 keeps r96 runtime/kernel/DTB/MAC, only daemon version
strings + switch script identity. Candidate, not
hardware-confirmed. Fallback r96/r95/r94/r90/r67.
"""

import gzip, hashlib, io, json, struct, sys, tempfile, time, zlib
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
WS = ROOT.parent
OUT = ROOT / "analysis/lou-base"
BASE_FWU = OUT / "fpvos-cx10-lou-base-r97.fwu"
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
print(f"r97 base fwu {len(base)} sha256 {sha256(base)}")
assert sha256(base) == "b59286d2061a9916864a2e28596fe5d769ae14910f4816cf82ef44e7748def6c"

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

# --- r98: replace only the gallery daemon + switch script ---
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
    assert by_name[name][7] != data, f"{name} unchanged from r97"
assert replacements["usr/sbin/cx10-gallery-mtp"][:4] == b"\x7fELF"
assert replacements["usr/sbin/cx10-usb-gallery"].startswith(b"#!/bin/sh")
assert b"soft_connect" in replacements["usr/sbin/cx10-usb-gallery"]
assert b"fpvOS r98" in replacements["usr/sbin/cx10-gallery-mtp"]
assert b"OFF always works" in replacements["usr/sbin/cx10-usb-gallery"]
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
    payload = build_package(images, board, release="lou-base-r98")
out_fwu = OUT / "fpvos-cx10-lou-base-r98.fwu"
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
