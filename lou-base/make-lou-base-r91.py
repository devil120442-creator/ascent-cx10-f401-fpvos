"""lou-base r91: r90 + USB gallery (MTP, gallery folder only).

SYSTEM > USB gallery (default OFF, session-only) switches the USB
gadget from NCM+ACM to MTP-only and exposes ONLY the recordings
folder, read-only: no other SD folder, no write, no delete. The
lou kernel has FunctionFS but no mass-storage function, and mass
storage would expose the whole card anyway, so the MTP responder
is a small daemon (cx10-gallery-mtp, host-tested) enforcing the
scope itself. OFF restores the USB network; the replug watchdog
skips rebinding while the gallery marker exists. Kernel/DTB/MAC
unchanged from r90. Candidate, not yet hardware-confirmed.
Fallback r90/r89/r67.
"""


import gzip, hashlib, io, json, struct, sys, tempfile, time, zlib
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
WS = ROOT.parent
OUT = ROOT / "analysis/lou-base"
BASE_FWU = OUT / "fpvos-cx10-lou-base-r90.fwu"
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
print(f"r90 base fwu {len(base)} sha256 {sha256(base)}")
assert sha256(base) == "6d612b055f16c50b2c1e38ed0534781b7aa7d7493ece845bdaf4a286bb3c4cc2"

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

# --- r91: r90 base + USB gallery runtime/rootfs ---
cfg_name="lib/firmware/open8030.json"
cfg=json.loads(by_name[cfg_name][7].decode())
assert cfg["baseband"]["basic"]["dev"]["mcs"]["slot"]["bw_auto"]["enable"] is True
assert b"USB_HOST_MAC=00:93:11:00:00:02" in by_name["etc/default/ar9311-usb"][7]
runtime=(WS/".fpvos-build/output/kestrel-runtime/runtime-rebase-r91.squashfs").read_bytes()
pins=(WS/".fpvos-build/output/kestrel-runtime/runtime-rebase-r91.pins").read_text()
assert "73a812c-rebase-r80" in pins, pins
print(f"r91 runtime {len(runtime)} sha256 {sha256(runtime)}")
replacements = {"usr/share/kestrel/runtime.squashfs": runtime, "usr/share/kestrel/runtime.sha256": f"{sha256(runtime)}  runtime.squashfs\n".encode()}
# r91: watchdog learns to skip rebinding while the MTP gallery
# marker exists (usb0 carrier is gone by design in that mode).
watchdog = (ROOT / "upstream-integration/cx10-usb-watch-src/S41cx10-usb-watch").read_bytes()
assert b"cx10-usb-gallery.on" in watchdog
replacements["etc/init.d/S41cx10-usb-watch"] = watchdog
# r91 additions: MTP daemon + gadget switch script.
gallery_src = ROOT / "upstream-integration/cx10-usb-gallery-mtp-src"
additions = {
    "usr/sbin/cx10-gallery-mtp": (gallery_src / "cx10-gallery-mtp").read_bytes(),
    "usr/sbin/cx10-usb-gallery": (gallery_src / "cx10-usb-gallery").read_bytes(),
}
assert additions["usr/sbin/cx10-gallery-mtp"][:4] == b"\x7fELF"
assert additions["usr/sbin/cx10-usb-gallery"].startswith(b"#!/bin/sh")
for name in additions:
    assert name not in by_name, name
print(f"gallery daemon {len(additions['usr/sbin/cx10-gallery-mtp'])} bytes, "
      f"script {len(additions['usr/sbin/cx10-usb-gallery'])} bytes")
# Insert additions before TRAILER!!! with fresh inode numbers.
max_ino = max(e[2] for e in entries)
for name, data in additions.items():
    max_ino += 1
    entries.insert(-1, [name, 0o100755, max_ino, 0, 0, 1, 0, data])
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
    payload = build_package(images, board, release="lou-base-r91")
out_fwu = OUT / "fpvos-cx10-lou-base-r91.fwu"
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
assert len(payload) <= 21_600_000, len(payload)
print(f"partition usable {PARTITION_USABLE} headroom {PARTITION_USABLE-len(payload)}")
print(f"fwu {len(payload)} sha256 {sha256(payload)} -> {out_fwu}")
