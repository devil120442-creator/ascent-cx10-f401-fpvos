"""lou-base r44: link diagnostic build. Based on r40 fwu.

Hardware: r40 14/24/41/40, r41 35/37/36, r43 cold 25/37/35 and
warm (goggles on, aircraft restarted) 43/39/44. auto_band and
re-handshake cadence are excluded. r44 returns to r40 cadence and
auto_band 3/0/0 and adds timestamped diag log only (1 Hz heartbeat
while unlinked/stale, peer rotation, link transitions, handshake
start/end, silent-check blocked reason, first video bytes, reopen,
scan pace, rcS boot segments). Runtime rebuilt from the current
tree, so it also carries r42 audio recording (default off); that is
a known difference from r40, not a fix claim. Diagnostic candidate,
not hardware-confirmed. Recovery r40/r23.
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

# r44: assert auto_band stays r40 3/0/0; replace runtime + rcS diag.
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
print("open8030.json auto_band (r40, unchanged):", ab)
stock_cfg = by_name["lib/firmware/bb_config_gnd.json"][7].decode()
assert '"scan_count": 10' in stock_cfg
runtime = (WS / ".fpvos-build/output/kestrel-runtime/runtime-zh.squashfs").read_bytes()
print(f"r44 runtime {len(runtime)} sha256 {sha256(runtime)}")
rcs = by_name["etc/init.d/rcS"][7].decode()
assert "cx10-diag" not in rcs
rcs_new = rcs.replace("     case \"$i\" in",
    '     echo "cx10-diag boot uptime=$(cut -d' ' -f1 /proc/uptime) start $i"\n     case "$i" in', 1)
rcs_new = rcs_new.replace("    esac\ndone",
    '    esac\n     echo "cx10-diag boot uptime=$(cut -d' ' -f1 /proc/uptime) end $i"\ndone', 1)
assert rcs_new != rcs and rcs_new.count("cx10-diag") == 2
replacements = {
    "usr/share/kestrel/runtime.squashfs": runtime,
    "usr/share/kestrel/runtime.sha256": f"{sha256(runtime)}  runtime.squashfs\n".encode(),
    "etc/init.d/rcS": rcs_new.encode(),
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
    payload = build_package(images, board, release="lou-base-r44")
out_fwu = OUT / "fpvos-cx10-lou-base-r44.fwu"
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
