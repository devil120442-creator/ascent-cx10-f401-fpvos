"""lou-base r65: bw_auto automatic width, upstream VRX Pro model.

User directed 2026-12-15: follow fpvOS upstream directly. Upstream
gnd-config.py sets slot bw_auto.enable=True (range low5/high20
unchanged; SET 22 cap raises to 40) for VRX Pro / SteadyDigital.
CX10 Open8030 mode loads lib/firmware/open8030.json (S43/S44), so
r65 flips only that one flag vs r64. Stock bb_config_gnd.json,
kernel, DTB, runtime unchanged (single variable). Menu Max
Bandwidth stays the cap (40, not AUTO); radio widens/narrows by
SNR. Candidate, not hardware-confirmed. Recovery r64/r59/r58/r23.
"""
import gzip, hashlib, io, json, struct, sys, tempfile, time, zlib
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
WS = ROOT.parent
OUT = ROOT / "analysis/lou-base"
BASE_FWU = OUT / "fpvos-cx10-lou-base-r64.fwu"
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
print(f"r64 base fwu {len(base)} sha256 {sha256(base)}")
assert sha256(base) == "4315b0f2a804b65847bed067a766685df59e86983a1df96034df330f33399953"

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

# --- the single r65 change: open8030.json bw_auto.enable false->true ---
cfg_name = "lib/firmware/open8030.json"
old = by_name[cfg_name][7]
old_cfg = json.loads(old.decode())
slot = old_cfg["baseband"]["basic"]["dev"]["mcs"]["slot"]
assert slot["bw_auto"] == {"enable": False,
                           "range": {"low": "5", "high": "20"},
                           "threshold": {"low": 0, "high": 0}}, slot["bw_auto"]
needle = b'"bw_auto": {\n       "enable": false,'
assert old.count(needle) == 1, old.count(needle)
new = old.replace(needle, b'"bw_auto": {\n       "enable": true, ')
# keep byte length identical: "false," -> "true, " (trailing space is JSON ws)
assert len(new) == len(old)
new_cfg = json.loads(new.decode())
slot2 = new_cfg["baseband"]["basic"]["dev"]["mcs"]["slot"]
assert slot2["bw_auto"]["enable"] is True
assert slot2["bw_auto"]["range"] == {"low": "5", "high": "20"}
# prove nothing else in the config changed
slot["bw_auto"]["enable"] = True
assert old_cfg == new_cfg
print("open8030.json bw_auto:", slot2["bw_auto"])
# stock config untouched
stock = by_name["lib/firmware/bb_config_gnd.json"][7].decode()
assert '"enable":false' in stock.replace(" ", "") or '"enable": false' in stock
print("bb_config_gnd.json (stock, unchanged) sha256", sha256(stock.encode()))

replacements = {cfg_name: new}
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
    payload = build_package(images, board, release="lou-base-r65")
out_fwu = OUT / "fpvos-cx10-lou-base-r65.fwu"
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
