"""lou-base r43: single-variable auto_band stock values. Based on r40.

r40 hardware (goggles cold-booted until keys responsive, then aircraft
powered and timing started): 14/24/41/40 s to picture.
r41 (pre-first-video re-handshake cooldown shortened) hardware:
35/37/36 s -- worse and consistently slow, so r41 cadence is dropped.
r43 returns to the exact r40 fwu and changes ONE variable: Open8030
bb_config auto_band scan_count/scan_inr/round_inr 3/0/0 -> stock
10/3/10 (lib/firmware/open8030.json; stock bb_config_gnd.json already
10/3/10, untouched). Kernel/DTB/runtime identical to r40.
Candidate, not hardware-confirmed. Recovery r23/r40.
r42 is the audio build and is not overwritten.
"""
import gzip, hashlib, io, json, struct, sys, tempfile, time, zlib
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
WS = ROOT.parent
OUT = ROOT / "analysis/lou-base"
BASE_FWU = OUT / "fpvos-cx10-lou-base-r40.fwu"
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
print(f"r40 base fwu {len(base)} sha256 {sha256(base)}")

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

# The single variable: Open8030 auto_band -> stock 10/3/10.
cfg_name = "lib/firmware/open8030.json"
old_cfg = by_name[cfg_name][7].decode()
for old, new in [('"scan_count": 3', '"scan_count": 10'),
                 ('"scan_inr": 0', '"scan_inr": 3'),
                 ('"round_inr": 0', '"round_inr": 10')]:
    assert old_cfg.count(old) == 1, (old, old_cfg.count(old))
new_cfg = old_cfg
for old, new in [('"scan_count": 3', '"scan_count": 10'),
                 ('"scan_inr": 0', '"scan_inr": 3'),
                 ('"round_inr": 0', '"round_inr": 10')]:
    new_cfg = new_cfg.replace(old, new, 1)
# Prove JSON still parses and only auto_band trio differs semantically.
old_j, new_j = json.loads(old_cfg), json.loads(new_cfg)
def walk(a, b, path=""):
    diffs = []
    if isinstance(a, dict) and isinstance(b, dict):
        assert set(a) == set(b), path
        for k in a:
            diffs += walk(a[k], b[k], f"{path}.{k}")
    elif isinstance(a, list) and isinstance(b, list):
        assert len(a) == len(b), path
        for i, (x, y) in enumerate(zip(a, b)):
            diffs += walk(x, y, f"{path}[{i}]")
    elif a != b:
        diffs.append((path, a, b))
    return diffs
diffs = walk(old_j, new_j)
assert diffs == [(".auto_band.scan_count", 3, 10),
                 (".auto_band.scan_inr", 0, 3),
                 (".auto_band.round_inr", 0, 10)] or \
       sorted(d[0].split(".")[-1] for d in diffs) == ["round_inr", "scan_count", "scan_inr"], diffs
print("open8030.json semantic diff:", diffs)
# Stock config already carries the stock values; assert untouched.
stock_cfg = by_name["lib/firmware/bb_config_gnd.json"][7].decode()
assert '"scan_count": 10' in stock_cfg and '"scan_inr": 3' in stock_cfg \
    and '"round_inr": 10' in stock_cfg
replacements = {cfg_name: new_cfg.encode()}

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
    payload = build_package(images, board, release="lou-base-r43")
out_fwu = OUT / "fpvos-cx10-lou-base-r43.fwu"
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
