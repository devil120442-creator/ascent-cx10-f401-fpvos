"""lou-base r63: actually mount /persist (fpv_data UBIFS).

r62 field test (no SD card): bind, power off, reboot -> no reconnect,
count=0. Root cause: lou-base never mounted /persist (no ubiattach/
ubifs in rootfs), so the r62 mirror wrote into the ramdisk root and
vanished, silently. r63 adds S42cx10-persist mounting fpv_data UBIFS
by MTD name before S43, runtime logs mirror failure errno/mount state
and Bind menu row shows PERSIST NOT MOUNTED / PEER MIRROR FAILED.
S46 watcher relink now verified before claiming success.
Candidate, not hardware-confirmed. Recovery r62/r59/r58/r23.
"""
import gzip, hashlib, io, json, struct, sys, tempfile, time, zlib
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
WS = ROOT.parent
OUT = ROOT / "analysis/lou-base"
BASE_FWU = OUT / "fpvos-cx10-lou-base-r62.fwu"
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
print(f"r62 base fwu {len(base)} sha256 {sha256(base)}")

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

# r63: assert auto_band stays 3/0/0 and r56 clock script present; runtime only.
cfg_name = "lib/firmware/open8030.json"
cfg = json.loads(by_name[cfg_name][7].decode())
def find_auto_band(o):
    if isinstance(o, dict):
        if "auto_band" in o: return o["auto_band"]
        for v in o.values():
            r = find_auto_band(v)
            if r is not None: return r
    if isinstance(o, list):
        for v in o:
            r = find_auto_band(v)
            if r is not None: return r
ab = find_auto_band(cfg)
assert ab == {"scan_count": 3, "scan_inr": 0, "round_inr": 0} or \
    (ab["scan_count"], ab["scan_inr"], ab["round_inr"]) == (3, 0, 0), ab
print("open8030.json auto_band (unchanged):", ab)
stock_cfg = by_name["lib/firmware/bb_config_gnd.json"][7].decode()
assert '"scan_count": 10' in stock_cfg
runtime = (WS / ".fpvos-build/output/kestrel-runtime/runtime-zh.squashfs").read_bytes()
print(f"r63 runtime {len(runtime)} sha256 {sha256(runtime)}")
assert "etc/init.d/S47cx10-clock" in by_name  # r56 clock kept
pins = (WS / ".fpvos-build/output/kestrel-runtime/runtime-zh.pins").read_text()
assert "ac54934-zh-r63" in pins, pins
# r63: S46 watcher relink must be verified (Dot reproduced false success).
s46_old = by_name["etc/init.d/S46kestrel-state"][7].decode()
assert "r61 late-SD watcher" in s46_old
s46_new = s46_old.replace(
    "ln -sfn /mnt/sd/fpvos/kestrel /var/lib/kestrel;\n            echo 'Kestrel: r61 late SD mounted, state relinked' > /dev/console;",
    "ln -sfn /mnt/sd/fpvos/kestrel /var/lib/kestrel && [ \"$(readlink /var/lib/kestrel)\" = /mnt/sd/fpvos/kestrel ] || continue;\n            echo 'Kestrel: r63 late SD mounted, state relinked verified' > /dev/console;")
assert s46_new != s46_old
S42 = b"""#!/bin/sh
# r63: mount internal /persist (fpv_data UBIFS) before S43/S46.
# lou-base never mounted it: /persist/fpvos/* writes (radio-fw flag,
# r62 peer mirror) landed in the ramdisk root and vanished on reboot.
# Never format: if attach/mount fails, log the blocker and continue.
case "${1:-start}" in start) ;; *) exit 0 ;; esac
mkdir -p /persist /run/kestrel-gnd
status() { printf '%s\\n' "$1" > /run/kestrel-gnd/persist-status 2>/dev/null; echo "cx10-persist: $1"; }
if mountpoint -q /persist; then status "PERSIST OK (already mounted)"; exit 0; fi
mtd=""
for d in /sys/class/mtd/mtd*; do
    [ "$(cat "$d/name" 2>/dev/null)" = fpv_data ] && mtd=${d##*mtd} && break
done
if [ -z "$mtd" ]; then status "PERSIST NOT MOUNTED (fpv_data mtd not found)"; exit 0; fi
if [ ! -e /dev/ubi0 ]; then
    ubiattach -m "$mtd" -d 0 >/dev/null 2>&1 || { status "PERSIST NOT MOUNTED (ubiattach mtd$mtd failed)"; exit 0; }
fi
if mount -t ubifs /dev/ubi0_0 /persist 2>/dev/null; then
    mkdir -p /persist/fpvos
    status "PERSIST OK (fpv_data mtd$mtd ubifs)"
else
    status "PERSIST NOT MOUNTED (ubifs mount /dev/ubi0_0 failed)"
fi
exit 0
"""
assert "etc/init.d/S42cx10-persist" not in by_name
replacements = {
    "etc/init.d/S46kestrel-state": s46_new.encode(),
    "usr/share/kestrel/runtime.squashfs": runtime,
    "usr/share/kestrel/runtime.sha256": f"{sha256(runtime)}  runtime.squashfs\n".encode(),
}

entries.insert(len(entries)-1, ["etc/init.d/S42cx10-persist", 0o100755, 999001, 0, 0, 1, 0, S42])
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
assert replaced == set(replacements)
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
    payload = build_package(images, board, release="lou-base-r63")
out_fwu = OUT / "fpvos-cx10-lou-base-r63.fwu"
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
