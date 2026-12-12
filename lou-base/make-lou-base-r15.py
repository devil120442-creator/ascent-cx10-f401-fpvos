#!/usr/bin/env python3
"""lou-base r15: fix air-unit VIDEO controls unavailable in zh UI.

zh translation had translated control IDs (影像模式 etc.) in
model.cpp tab 0; backend.controls is keyed by English IDs
(Video Mode, Max Bitrate, Rotate, Scene, White Balance,
Saturation, Contrast, Sharpness, Focus Mode, Strips,
Max Exposure, Anti-Flicker), so lookup missed and rows showed
不可用 even with fpvOS air unit linked. IDs restored to English,
display names stay Chinese. EV/3D DNR were unaffected (untranslated).
Based on r14; only zh runtime rebuilt.

Based on r11 rootfs (REC-hold radio switch, display sync; S65
log-watch retired). The zh runtime (r12) now also carries DVR >
Auto Record in the lvgl/ascent path: model row 解鎖自動錄影,
backend control dvr_auto_record, armed-transition trigger in
ascent_main (the r11 legacy-osd patch alone was not compiled
into the ascent binary). Only the kestrel dev runtime is
rebuilt with zh menu strings (hud/lvgl/model.cpp, view.cpp,
hud/osd_menu_rows.cpp, hud/hud_menu.cpp; HUD numbers/units stay
English) and a Noto Sans CJK TC subset (287 chars) baked into the
40px canopy atlas; canvas() falls back to the scaled canopy atlas
for CJK text, English keeps native menu sizes. FontAtlas glyph
limit raised 256 -> 1024. Kernel/DTB/rootfs scripts unchanged.
"""
import gzip, hashlib, io, json, struct, sys, tempfile, time, zlib
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
WS = ROOT.parent
OUT = ROOT / "analysis/lou-base"
BASE_FWU = OUT / "fpvos-cx10-lou-base-r14.fwu"
ZH_RUNTIME = WS / ".fpvos-build/output/kestrel-runtime/runtime-zh.squashfs"
sys.path.insert(0, str(WS / "fpvOS-upstream/tools/fpvos-update"))
from package import build as build_package  # noqa: E402

def sha256(b): return hashlib.sha256(b).hexdigest()

dev = ZH_RUNTIME.read_bytes()
replacements = {
    "usr/share/kestrel/runtime.squashfs": dev,
    "usr/share/kestrel/runtime.sha256": f"{sha256(dev)}  runtime.squashfs\n".encode(),
}
print(f"zh runtime {len(dev)} sha256 {sha256(dev)}")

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
print(f"r11 base fwu {len(base)} sha256 {sha256(base)}")

assert rootfs_raw[:4] == bytes.fromhex("27051956")
cpio = gzip.decompress(rootfs_raw[64:])
out = io.BytesIO()
pos, replaced = 0, set()
while True:
    assert cpio[pos:pos+6] == b"070701"
    fields = [int(cpio[pos+6+i*8:pos+14+i*8], 16) for i in range(13)]
    ino, mode, uid, gid, nlink, mtime, filesize = fields[:7]
    namesize = fields[11]
    name = cpio[pos+110:pos+110+namesize-1].decode()
    data_start = pos + 110 + namesize
    data_start += (-data_start) % 4
    data = cpio[data_start:data_start+filesize]
    if name in replacements:
        data = replacements[name]
        replaced.add(name)
        print(f"replaced {name}: {filesize} -> {len(data)}")
    hdr = b"070701" + b"".join(
        f"{v:08x}".encode() for v in
        [ino, mode, uid, gid, nlink, mtime, len(data), 0, 0, 0, 0, namesize, 0])
    out.write(hdr); out.write(name.encode() + b"\0")
    out.write(b"\0" * (-(110 + namesize) % 4))
    out.write(data); out.write(b"\0" * (-len(data) % 4))
    pos = data_start + filesize
    pos += (-pos) % 4
    if name == "TRAILER!!!":
        break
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
    payload = build_package(images, board, release="lou-base-r15")
out_fwu = OUT / "fpvos-cx10-lou-base-r15.fwu"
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
