"""lou-base r61: upstream unified peer search (kestrel e397a5b) port.

Based on r60, runtime only, kernel/DTB/radio unchanged. Connect pushes
all paired peers as BB_SET_CANDIDATES; radio accepting (rc=0) stops the
r46 1 s turns. CX10 safety net: no link 8 s after list taken falls back
to 1 s turns; refused list retries each turn. Audio/zh/clock/record
logic from r60 kept. Candidate, not hardware-confirmed. Recovery r60/r58/r23.
"""
import gzip, hashlib, io, json, struct, sys, tempfile, time, zlib
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
WS = ROOT.parent
OUT = ROOT / "analysis/lou-base"
BASE_FWU = OUT / "fpvos-cx10-lou-base-r60.fwu"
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
print(f"r60 base fwu {len(base)} sha256 {sha256(base)}")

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

# r61: assert auto_band stays 3/0/0 and r56 clock script present; runtime only.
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
print(f"r61 runtime {len(runtime)} sha256 {sha256(runtime)}")
assert "etc/init.d/S47cx10-clock" in by_name  # r56 clock kept
pins = (WS / ".fpvos-build/output/kestrel-runtime/runtime-zh.pins").read_text()
assert "ac54934-zh-r61" in pins, pins
# r61: S46 late-SD watcher. r60 field log: SD not mounted at boot, state
# fell back to tmp, paired list empty (count=0), link scanned with no
# peer. If the card mounts late / is inserted within 2 min, mount it and
# relink state; runtime reload (r61) adopts the paired list live.
s46 = by_name["etc/init.d/S46kestrel-state"][7].decode()
assert "no writable SD" in s46 and "r61" not in s46
s46 = s46.replace(
    "    echo 'Kestrel: no writable SD; settings are temporary, recording unavailable'",
    "    echo 'Kestrel: no writable SD; settings are temporary, recording unavailable'\n"
    "    # r61 late-SD watcher (2 min): mount a slow/inserted card, relink state.\n"
    "    ( i=0; while [ $i -lt 24 ]; do sleep 5; i=$((i+1));\n"
    "        mountpoint -q /mnt/sd || /etc/init.d/S45ar9311-sd start >/dev/null 2>&1;\n"
    "        if mountpoint -q /mnt/sd && mkdir -p /mnt/sd/fpvos/kestrel; then\n"
    "            ln -sfn /mnt/sd/fpvos/kestrel /var/lib/kestrel;\n"
    "            echo 'Kestrel: r61 late SD mounted, state relinked' > /dev/console;\n"
    "            break; fi; done ) >/dev/null 2>&1 &")
assert "r61 late-SD watcher" in s46
replacements = {
    "usr/share/kestrel/runtime.squashfs": runtime,
    "usr/share/kestrel/runtime.sha256": f"{sha256(runtime)}  runtime.squashfs\n".encode(),
    "etc/init.d/S46kestrel-state": s46.encode(),
}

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
    payload = build_package(images, board, release="lou-base-r61")
out_fwu = OUT / "fpvos-cx10-lou-base-r61.fwu"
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
