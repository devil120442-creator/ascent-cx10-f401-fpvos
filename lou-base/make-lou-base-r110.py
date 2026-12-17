"""lou-base r110: r109 + Pad 5 disk fix candidate 3 (unique 8.3).

r109 hardware (user 2026-12-17 21:47 Taipei): Pad 5 still no
disk. Log test-v18 21:46 proves the Pad DID enumerate and read
(TEST UNIT/INQUIRY/READ CAPACITY/MODE SENSE + ~1000 CBWs), so
read-but-not-mounted, not enumeration. Root-cause candidate:
FAT 8.3 short-name aliases collapsed -- 223 recordings shared
9 aliases (FPVOS_~1 x111) because the alias scheme truncated
"~<idx>" to 2 chars. Windows/iOS browse by LFN and tolerate
duplicates; Android vold runs fsck_msdos -p -f -y first, which
treats duplicate short names as corruption, tries to repair,
gets DATA PROTECT (read-only), and vold marks the volume
unmountable. r110: unique aliases (2 chars + ~ + 5-digit
index), conventional reserved signature sectors 2/8, 1024
free clusters (was 16, near-full), per-session CBW logging
with session/monotonic time (Dot 21:40), MODE SENSE
unsupported-page log, persistent-log rotation only while
gallery fully off (Dot 21:40: daemons hold the FD).
Identity PID 0x0114 / CX10-GALLERY-R110 / bcdDevice 0x0110
(valid BCD). Candidate, not hardware-confirmed. Fallback
r109/r108 (replug fixed) / r107 / r102 / r90 / r67.
"""
import gzip, hashlib, io, json, struct, sys, tempfile, time, zlib
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
WS = ROOT.parent
OUT = ROOT / "analysis/lou-base"
BASE_FWU = OUT / "fpvos-cx10-lou-base-r109.fwu"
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
print(f"r109 base fwu {len(base)} sha256 {sha256(base)}")
assert sha256(base) == "fa77b286b81e398378e6b90afc8b0a86b5aac62a81d3e494f2b625cb01d79b80"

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

# --- r110: replace only the gallery daemon + switch script ---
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
    assert by_name[name][7] != data, f"{name} unchanged from r109"
assert replacements["usr/sbin/cx10-gallery-mtp"][:4] == b"\x7fELF"
assert replacements["usr/sbin/cx10-usb-gallery"].startswith(b"#!/bin/sh")
assert b"soft_connect" in replacements["usr/sbin/cx10-usb-gallery"]
assert b"fpvOS r110" in replacements["usr/sbin/cx10-gallery-mtp"]
assert b"cx10-gallery-msc" in replacements["usr/sbin/cx10-gallery-mtp"]
assert b"OFF always works" in replacements["usr/sbin/cx10-usb-gallery"]
assert b"0x0114" in replacements["usr/sbin/cx10-usb-gallery"]
assert b"ffs.msc" in replacements["usr/sbin/cx10-usb-gallery"]
assert b"gallery watcher" in replacements["usr/sbin/cx10-usb-gallery"]
assert b"suspended" in replacements["usr/sbin/cx10-usb-gallery"]
assert b"UNIT ATTENTION" in replacements["usr/sbin/cx10-gallery-mtp"]
assert b"--msc" in replacements["usr/sbin/cx10-usb-gallery"]
assert b"echo 0x0110 > \"$g/bcdDevice\"" in replacements["usr/sbin/cx10-usb-gallery"]
assert b"0x010b" not in replacements["usr/sbin/cx10-usb-gallery"]
assert b"CX10-GALLERY-R110" in replacements["usr/sbin/cx10-usb-gallery"]
assert b"ep0 thread create failed, exiting before ready" in replacements["usr/sbin/cx10-gallery-mtp"]
assert b"CX10-GALLERY-R110" in replacements["usr/sbin/cx10-gallery-mtp"]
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
    payload = build_package(images, board, release="lou-base-r110")
out_fwu = OUT / "fpvos-cx10-lou-base-r110.fwu"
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
