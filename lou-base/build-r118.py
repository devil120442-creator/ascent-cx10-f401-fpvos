#!/usr/bin/env python3
"""Reproducible lou-base r118 packer (public, parameterised).

Historical script: make-lou-base-r118.py (kept unchanged as the work
record). That script hard-coded private workspace paths
(analysis/lou-base/, .fpvos-build/, fpvOS-upstream/tools/...), so a
fresh clone could not run it. This version takes every input as an
argument, verifies hashes/markers before writing anything, needs no
network and no private directory, and packages the .fwu itself
(format: 512-byte FPVOSUP1 header + kernel/dtb/rootfs, as produced
by upstream tools/fpvos-update/package.py).

Inputs you must supply (see docs/BUILDING.md for where they come
from and why they are not committed to this repo):
  --base-fwu   fpvos-cx10-lou-base-r117.fwu
               sha256 fe0999cee109691abecc1c60e36e2f53a46b95de2de2c56da8f71a26155651df
  --runtime    runtime-rebase-r118.squashfs (kestrel-gnd 73a812c
               rebase line, CX10 patches applied; see BUILDING.md)

r118 change vs r117: runtime only. USB live / PC screen / USB
gallery all default OFF at every boot (session-only). Kernel, DTB,
open8030.json, gallery daemon and USB identity are inherited from
the r117 base unchanged and are asserted below.

Reproducibility: gzip mtime is 0 and the uImage timestamp comes
from --timestamp / SOURCE_DATE_EPOCH (default 0), so identical
inputs give a byte-identical .fwu. The historical r118 build used
the wall clock for the uImage timestamp, so its hash differs from
a default run of this script even with identical inputs; pass the
original timestamp via --timestamp if you need to match it.

This script only packs a file. It does not flash anything, does
not contact a device, and contains no stock-to-fpvOS bootstrap.
The public installer path requires the goggles to already run
fpvOS (SSH on 192.168.3.1); stock first-install is not public.
"""
import argparse
import gzip
import hashlib
import io
import json
import os
import struct
import sys
import zlib
from pathlib import Path

EXPECTED_BASE_SHA256 = (
    "fe0999cee109691abecc1c60e36e2f53a46b95de2de2c56da8f71a26155651df"
)
PARTITION_USABLE = 0x1500000 - 256 * 1024  # 21,757,952


def sha256(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def parse_fwu(data: bytes, board: dict) -> dict:
    if len(data) < 512 or data[:8] != b"FPVOSUP1":
        raise SystemExit("base fwu: bad magic (not an FPVOSUP1 bundle)")
    version, board_id, total, count = struct.unpack_from("<IIII", data, 8)
    if (version, board_id, total, count) != (1, board["board_id"], len(data), 3):
        raise SystemExit(
            f"base fwu: header mismatch version={version} board={board_id} "
            f"total={total} count={count} file={len(data)}"
        )
    parts, offset = {}, 512
    for i in range(count):
        name_raw, size, digest_raw, flags = struct.unpack_from(
            "<32sI64sI", data, 96 + 104 * i
        )
        name = name_raw.split(b"\0", 1)[0].decode()
        digest = digest_raw.split(b"\0", 1)[0].decode()
        blob = data[offset:offset + size]
        if name != board["names"][i] or flags != 0 or digest != sha256(blob):
            raise SystemExit(f"base fwu: part {i} ({name}) failed verification")
        if size > board["limits"][i]:
            raise SystemExit(f"base fwu: part {name} exceeds limit")
        parts[name] = blob
        offset += size
    if offset != len(data):
        raise SystemExit("base fwu: trailing bytes")
    return parts


def parse_cpio(cpio: bytes) -> list:
    entries, pos = [], 0
    while True:
        if cpio[pos:pos + 6] != b"070701":
            raise SystemExit(f"rootfs cpio: bad magic at {pos}")
        fields = [int(cpio[pos + 6 + i * 8:pos + 14 + i * 8], 16) for i in range(13)]
        ino, mode, uid, gid, nlink, mtime, filesize = fields[:7]
        namesize = fields[11]
        name = cpio[pos + 110:pos + 110 + namesize - 1].decode()
        start = pos + 110 + namesize
        start += (-start) % 4
        entries.append([name, mode, ino, uid, gid, nlink, mtime,
                        cpio[start:start + filesize]])
        pos = start + filesize
        pos += (-pos) % 4
        if name == "TRAILER!!!":
            return entries


def build_cpio(entries: list) -> bytes:
    out = io.BytesIO()
    for name, mode, ino, uid, gid, nlink, mtime, data in entries:
        namesize = len(name) + 1
        out.write(b"070701" + b"".join(
            f"{v:08x}".encode() for v in
            [ino, mode, uid, gid, nlink, mtime, len(data), 0, 0, 0, 0, namesize, 0]))
        out.write(name.encode() + b"\0")
        out.write(b"\0" * (-(110 + namesize) % 4))
        out.write(data)
        out.write(b"\0" * (-len(data) % 4))
    return out.getvalue()


def pack_fwu(images: list, board: dict, release: str) -> bytes:
    label = release.encode("ascii")
    if not 0 < len(label) < 64:
        raise SystemExit("release label must be 1..63 ASCII bytes")
    header = bytearray(512)
    header[:8] = b"FPVOSUP1"
    for i, (name, payload) in enumerate(zip(board["names"], images)):
        if not 0 < len(payload) <= board["limits"][i]:
            raise SystemExit(f"{name}: {len(payload)} exceeds limit {board['limits'][i]}")
        struct.pack_into("<32sI64sI", header, 96 + 104 * i, name.encode(),
                         len(payload), sha256(payload).encode(), 0)
    total = 512 + sum(len(p) for p in images)
    if total > board["bundle_limits"][0] or total > PARTITION_USABLE:
        raise SystemExit(f"bundle {total} exceeds usable partition {PARTITION_USABLE}")
    struct.pack_into("<IIII64s", header, 8, 1, board["board_id"], total,
                     len(images), label)
    struct.pack_into("<I", header, 88, 0)
    struct.pack_into("<I", header, 508, zlib.crc32(header))
    return bytes(header) + b"".join(images)


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--base-fwu", type=Path, required=True,
                    help="fpvos-cx10-lou-base-r117.fwu (hash-verified)")
    ap.add_argument("--runtime", type=Path, required=True,
                    help="runtime-rebase-r118.squashfs")
    ap.add_argument("--profile", type=Path,
                    default=Path(__file__).resolve().parent.parent
                    / "lou-ab-backend" / "profile.json",
                    help="board profile.json (default: in-repo lou-ab-backend)")
    ap.add_argument("--out", type=Path, default=Path("fpvos-cx10-lou-base-r118.fwu"))
    ap.add_argument("--release", default="lou-base-r118")
    ap.add_argument("--timestamp", type=int,
                    default=int(os.environ.get("SOURCE_DATE_EPOCH", "0")),
                    help="uImage timestamp (default SOURCE_DATE_EPOCH or 0)")
    ap.add_argument("--allow-different-base", action="store_true",
                    help="skip the pinned r117 base hash check (not r118 then)")
    args = ap.parse_args()

    board = json.loads(args.profile.read_text())
    base = args.base_fwu.read_bytes()
    print(f"base fwu {len(base)} sha256 {sha256(base)}")
    if sha256(base) != EXPECTED_BASE_SHA256 and not args.allow_different_base:
        raise SystemExit("base fwu hash != pinned r117; refusing "
                         "(use --allow-different-base only for experiments)")
    parts = parse_fwu(base, board)
    kernel, dtb, rootfs_raw = (parts[board["names"][i]] for i in range(3))

    if rootfs_raw[:4] != bytes.fromhex("27051956"):
        raise SystemExit("rootfs: not a uImage")
    entries = parse_cpio(gzip.decompress(rootfs_raw[64:]))
    by_name = {e[0]: e for e in entries}

    # Inherited-from-r117 invariants: fail loudly if the base is not
    # the expected CX10 lou-base tree.
    cfg = json.loads(by_name["lib/firmware/open8030.json"][7].decode())
    assert cfg["baseband"]["basic"]["dev"]["mcs"]["slot"]["bw_auto"]["enable"] is True
    assert b"USB_HOST_MAC=00:93:11:00:00:02" in by_name["etc/default/ar9311-usb"][7]
    assert b"CX10-GALLERY-R111" in by_name["usr/sbin/cx10-usb-gallery"][7]

    runtime = args.runtime.read_bytes()
    if runtime[:4] != b"hsqs":
        raise SystemExit("runtime: not a squashfs image (missing hsqs magic)")
    print(f"runtime {len(runtime)} sha256 {sha256(runtime)}")

    replacements = {
        "usr/share/kestrel/runtime.squashfs": runtime,
        "usr/share/kestrel/runtime.sha256":
            f"{sha256(runtime)}  runtime.squashfs\n".encode(),
    }
    for name, data in replacements.items():
        if name not in by_name:
            raise SystemExit(f"rootfs: missing {name}")
        if by_name[name][7] == data:
            raise SystemExit(f"rootfs: {name} unchanged from base; wrong runtime?")
    for entry in entries:
        if entry[0] in replacements:
            entry[7] = replacements[entry[0]]
            print(f"replaced {entry[0]} -> {len(entry[7])}")

    gz = gzip.compress(build_cpio(entries), compresslevel=9, mtime=0)
    hdr = struct.pack(">7I4B32s", 0x27051956, 0, args.timestamp, len(gz),
                      0, 0, zlib.crc32(gz) & 0xFFFFFFFF, 5, 22, 3, 0, b"")
    hdr = hdr[:4] + struct.pack(">I", zlib.crc32(hdr) & 0xFFFFFFFF) + hdr[8:]
    rootfs = hdr + gz
    print(f"rootfs {len(rootfs)} sha256 {sha256(rootfs)} limit {board['limits'][2]}")

    payload = pack_fwu([kernel, dtb, rootfs], board, args.release)

    # Self-verify the exact bytes we are about to write.
    check = parse_fwu(payload, board)
    assert check[board["names"][0]] == kernel
    assert check[board["names"][1]] == dtb
    assert check[board["names"][2]] == rootfs
    saved_crc = struct.unpack_from("<I", payload, 508)[0]
    crc_header = bytearray(payload[:512])
    struct.pack_into("<I", crc_header, 508, 0)
    assert zlib.crc32(crc_header) == saved_crc

    args.out.write_bytes(payload)
    print(f"fwu {len(payload)} sha256 {sha256(payload)} -> {args.out}")
    print(f"partition usable {PARTITION_USABLE} "
          f"headroom {PARTITION_USABLE - len(payload)}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
