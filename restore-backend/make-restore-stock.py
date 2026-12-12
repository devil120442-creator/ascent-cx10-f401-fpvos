#!/usr/bin/env python3
"""CX10 vendor-restore package: stock kernel+dtb full partitions.

kind=1 package for the restore backend (counts [3,2]). Backend
install writes only dtb+kernel, never the userapp banks, so the
preserved stock rootfs in userapp0 boots again. Payloads are the
extracted stock 18.21.17 partition images (OTRA kernel, stock dtb
compatible artosyn,proxima-9311), byte-identical.
"""
import hashlib, json, struct, sys, tempfile, zlib
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
WS = ROOT.parent
OUT = ROOT / "analysis/restore-stock"
sys.path.insert(0, str(WS / "fpvOS-upstream/tools/fpvos-update"))
from package import build as build_package  # noqa: E402

def sha256(b): return hashlib.sha256(b).hexdigest()

kernel = (ROOT / "analysis/kernel.bin").read_bytes()
dtb = (ROOT / "analysis/dtb.bin").read_bytes()
assert len(kernel) == 6291456 and kernel[:4] == b"OTRA"
assert struct.unpack_from("<I", kernel, 12)[0] == 0x200A0000
assert len(dtb) == 393216 and dtb[:4] == bytes.fromhex("d00dfeed")
assert b"artosyn,proxima-9311" in dtb
print(f"kernel {len(kernel)} sha256 {sha256(kernel)}")
print(f"dtb {len(dtb)} sha256 {sha256(dtb)}")

board = json.loads((ROOT / "upstream-integration/restore-backend/profile.json").read_text())
assert board["counts"] == [3, 2]
with tempfile.TemporaryDirectory() as tmp:
    images = Path(tmp)
    (images / "kernel.bin").write_bytes(kernel)
    (images / "dtb.bin").write_bytes(dtb)
    payload = build_package(images, board, release="cx10-stock-restore-18.21.17",
                            vendor_restore=True)
out_fwu = OUT / "fpvos-cx10-stock-restore.fwu"
out_fwu.write_bytes(payload)

header = payload[:512]
version, board_id, total, count = struct.unpack_from("<IIII", header, 8)
kind = struct.unpack_from("<I", header, 88)[0]
saved_crc = struct.unpack_from("<I", header, 508)[0]
crc_header = bytearray(header); struct.pack_into("<I", crc_header, 508, 0)
assert (version, board_id, total, count, kind) == (1, 401, len(payload), 2, 1)
assert zlib.crc32(crc_header) == saved_crc
offset = 512
for i, want in enumerate([kernel, dtb]):
    name_raw, size, digest_raw, flags = struct.unpack_from("<32sI64sI", header, 96 + 104 * i)
    name = name_raw.split(b"\0", 1)[0].decode()
    digest = digest_raw.split(b"\0", 1)[0].decode()
    assert name == board["names"][i] and flags == 0
    assert payload[offset:offset + size] == want and digest == sha256(want)
    print(f"{name} {size} sha256 {digest}")
    offset += size
assert offset == len(payload)
print(f"fwu {len(payload)} sha256 {sha256(payload)} -> {out_fwu}")
