"""lou-base r73: r71 + fixed cx10-f401 calibration profile + pacing newest A/B.

CX10 panel has no EDID ID, so upstream saved_sync() always read AUTO
and the menu never saved (OFF jumped back to AUTO). Fix: fixed
cx10-f401 settings key, CX10 default OFF. Port pre-rebase r21/r22
cx10_pacing (trim held 0, 120->60 in-order held queue) into
ar9311_screen; pacing stands down under LEAD/AUTO.

r68b reached the HD Ready main screen but no key responded: upstream
73a812c has no gnd401 panel definition, so board_is only matched
gnd485/steadydigital and the CX10 compatible caddx,ascent-f401 fell
into "no front panel known for this board". Fix: transplant the
minimal key path from work-zh into work-rebase, keeping upstream's
BoxBeeper structure (bsp/ascent_panel.hpp gnd401 namespace with the
stock 8-key ADC table on /dev/i2c-1, platform/ascent_panel.cpp
open_gnd401 + ADC retry-open + per-board decode; no LINK GPIO, the
1800 mV MATCH key is Link, 600 mV ESC is Back). Diff saved as
r73-gnd401-panel.patch beside this script.

Slimmed base as r68b: runtime without ui/1280x720 assets, based on
r67 fwu (persist+bw_auto+Open8030 v0.3.0 rootfs kept), only
runtime.squashfs replaced. Whole package must stay
<= 21,757,952 (fpvos partition usable) and <= 21,600,000.
Candidate, not hardware-confirmed. Fallback r67 (user-confirmed);
r68b keys are dead, do not fall back to it for key testing.
"""

import gzip, hashlib, io, json, struct, sys, tempfile, time, zlib
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
WS = ROOT.parent
OUT = ROOT / "analysis/lou-base"
BASE_FWU = OUT / "fpvos-cx10-lou-base-r67.fwu"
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
print(f"r67 base fwu {len(base)} sha256 {sha256(base)}")
assert sha256(base) == "9f0b96587f7adf262f5564dde69bb52b01c91bc9cc9b14808f466f9cf3e7994a"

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

# --- r73: rebase runtime + gnd401 keys (bw_auto already true in r67 base) ---
cfg_name="lib/firmware/open8030.json"
cfg=json.loads(by_name[cfg_name][7].decode())
assert cfg["baseband"]["basic"]["dev"]["mcs"]["slot"]["bw_auto"]["enable"] is True
runtime=(WS/".fpvos-build/output/kestrel-runtime/runtime-rebase-r73.squashfs").read_bytes()
pins=(WS/".fpvos-build/output/kestrel-runtime/runtime-rebase-r73.pins").read_text()
assert "73a812c-rebase-r73" in pins, pins
print(f"r73 runtime {len(runtime)} sha256 {sha256(runtime)}")
replacements = {"usr/share/kestrel/runtime.squashfs": runtime, "usr/share/kestrel/runtime.sha256": f"{sha256(runtime)}  runtime.squashfs\n".encode()}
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
    payload = build_package(images, board, release="lou-base-r73")
out_fwu = OUT / "fpvos-cx10-lou-base-r73.fwu"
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
