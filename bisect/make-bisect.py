#!/usr/bin/env python3
"""Rebuild colour-bisect bundles with kernel/recovery identity shims.

The kernel image contains the recovery initramfs and its NAND backend.
That backend accepts exactly one DTB model and package DTB entry name, and
the kernel display code selects its profile/panel driver by name.  Mixing a
kernel with the other build's DTB therefore needs those identity strings
aligned with the kernel.  Hardware properties in the DTB are not changed.

Root compatible keeps the rootfs identity first and adds the other build's
identity second; the package verifier and OF matching search the whole
compatible list.  Panel compatible puts the kernel's driver identity first.
"""
import hashlib
import json
import os
from pathlib import Path
import shutil
import struct
import subprocess
import sys
import tempfile
import zlib

ROOT = Path(__file__).resolve().parents[2]
WORKSPACE = ROOT.parent
LOU = ROOT / "analysis/lou-fwu/unpacked"
OURS = ROOT / "analysis/lou-fwu/r24-unpacked"
OUT = ROOT / "analysis/bisect"
SHIM = OUT / "shim"
DTC = Path(os.environ.get(
    "DTC",
    WORKSPACE / ".fpvos-build/output/ascent-f401/host/bin/dtc",
))

sys.path.insert(0, str(WORKSPACE / "fpvOS-upstream/tools/fpvos-update"))
from package import build as build_package  # noqa: E402


def sha256(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def replace_once(text: str, old: str, new: str) -> str:
    count = text.count(old)
    if count != 1:
        raise ValueError(f"expected one occurrence of {old!r}, found {count}")
    return text.replace(old, new, 1)


def shim_dtb(source: Path, stem: str, replacements: list[tuple[str, str]]) -> bytes:
    SHIM.mkdir(parents=True, exist_ok=True)
    base_dts = subprocess.check_output(
        [str(DTC), "-I", "dtb", "-O", "dts", str(source)], text=True
    )
    shim_dts = base_dts
    for old, new in replacements:
        shim_dts = replace_once(shim_dts, old, new)

    (SHIM / f"{stem}-base.dts").write_text(base_dts)
    (SHIM / f"{stem}.dts").write_text(shim_dts)
    dtb = subprocess.check_output(
        [str(DTC), "-I", "dts", "-O", "dtb", "-o", "-", "-"],
        input=shim_dts.encode(),
    )
    (SHIM / f"{stem}.dtb").write_bytes(dtb)

    # Decompile the result and require the same four identity-only changes.
    roundtrip = subprocess.check_output(
        [str(DTC), "-I", "dtb", "-O", "dts", "-"], input=dtb
    ).decode()
    for _, new in replacements:
        if roundtrip.count(new) != 1:
            raise ValueError(f"round-trip DTB missing {new!r}")
    return dtb


def profile(path: Path) -> dict:
    return json.loads(path.read_text())


def make_bundle(
    output: Path,
    board: dict,
    release: str,
    kernel: Path,
    dtb_name: str,
    dtb: bytes,
    rootfs: Path,
) -> bytes:
    with tempfile.TemporaryDirectory(prefix="cx10-bisect-") as tmp:
        images = Path(tmp)
        shutil.copyfile(kernel, images / "kernel.img")
        (images / dtb_name).write_bytes(dtb)
        shutil.copyfile(rootfs, images / "rootfs.cpio.uboot")
        payload = build_package(images, board, release=release)
    output.write_bytes(payload)
    validate_bundle(output, board, kernel, dtb, rootfs)
    return payload


def validate_bundle(
    path: Path, board: dict, kernel: Path, dtb: bytes, rootfs: Path
) -> None:
    payload = path.read_bytes()
    header = payload[:512]
    if header[:8] != b"FPVOSUP1":
        raise ValueError(f"{path}: bad magic")
    version, board_id, total, count = struct.unpack_from("<IIII", header, 8)
    kind = struct.unpack_from("<I", header, 88)[0]
    saved_crc = struct.unpack_from("<I", header, 508)[0]
    crc_header = bytearray(header)
    struct.pack_into("<I", crc_header, 508, 0)
    if (version, board_id, total, count, kind) != (1, 401, len(payload), 3, 0):
        raise ValueError(f"{path}: bad header fields")
    if zlib.crc32(crc_header) != saved_crc:
        raise ValueError(f"{path}: bad header CRC")

    expected = [kernel.read_bytes(), dtb, rootfs.read_bytes()]
    offset = 512
    for index, want in enumerate(expected):
        name_raw, size, digest_raw, flags = struct.unpack_from(
            "<32sI64sI", header, 96 + 104 * index
        )
        name = name_raw.split(b"\0", 1)[0].decode()
        digest = digest_raw.split(b"\0", 1)[0].decode()
        component = payload[offset:offset + size]
        if name != board["names"][index] or flags != 0:
            raise ValueError(f"{path}: bad entry {index}: {name!r} flags={flags}")
        if component != want or digest != sha256(want):
            raise ValueError(f"{path}: component {name} mismatch")
        if size > board["limits"][index]:
            raise ValueError(f"{path}: component {name} exceeds limit")
        offset += size
    if offset != len(payload):
        raise ValueError(f"{path}: trailing bytes")


def main() -> None:
    if not DTC.is_file():
        raise SystemExit(f"dtc not found: {DTC}")

    lou_profile = profile(ROOT / "upstream-integration/lou-ab-backend/profile.json")
    our_profile = profile(
        ROOT / "upstream-integration/patches/backends/ascent-f401/profile.json"
    )

    # Group 1: lou kernel + our DTB hardware + our rootfs.  Identity must
    # satisfy lou's embedded recovery backend and display driver.
    dtb1 = shim_dtb(
        OURS / "ascent-f401.dtb",
        "bisect1-our-dtb-lou-identity",
        [
            (
                'model = "Caddx Ascent Goggles F401 V2.0 (CX10)";',
                'model = "Caddx Goggles L (AR9311)";',
            ),
            (
                'compatible = "caddx,ascent-f401", "artosyn,proxima-9311";',
                'compatible = "caddx,ascent-f401", "caddx,goggles-l", "artosyn,proxima-9311";',
            ),
            (
                'artosyn,display-profile = "ascent-f401-bt1120";',
                'artosyn,display-profile = "goggles-l-bt1120";',
            ),
            (
                'compatible = "caddx,ascent-f401-bt1120";',
                'compatible = "caddx,goggles-l-bt1120", "caddx,ascent-f401-bt1120";',
            ),
        ],
    )
    bundle1 = make_bundle(
        OUT / "bisect1b-lou-kernel.fwu",
        lou_profile,
        "bisect1b-lou-kernel",
        LOU / "kernel.img",
        "goggles-l.dtb",
        dtb1,
        OURS / "rootfs.cpio.uboot",
    )

    # Group 2: our kernel + lou DTB hardware + our rootfs.  Identity must
    # satisfy our embedded recovery backend and display driver.
    dtb2 = shim_dtb(
        LOU / "goggles-l.dtb",
        "bisect2-lou-dtb-our-identity",
        [
            (
                'model = "Caddx Goggles L (AR9311)";',
                'model = "Caddx Ascent Goggles F401 V2.0 (CX10)";',
            ),
            (
                'compatible = "caddx,goggles-l", "artosyn,proxima-9311";',
                'compatible = "caddx,ascent-f401", "caddx,goggles-l", "artosyn,proxima-9311";',
            ),
            (
                'artosyn,display-profile = "goggles-l-bt1120";',
                'artosyn,display-profile = "ascent-f401-bt1120";',
            ),
            (
                'compatible = "caddx,goggles-l-bt1120";',
                'compatible = "caddx,ascent-f401-bt1120", "caddx,goggles-l-bt1120";',
            ),
        ],
    )
    bundle2 = make_bundle(
        OUT / "bisect2b-lou-dtb.fwu",
        our_profile,
        "bisect2b-lou-dtb",
        OURS / "kernel.img",
        "ascent-f401.dtb",
        dtb2,
        OURS / "rootfs.cpio.uboot",
    )

    # Group 4 (r28 follow-up): lou kernel + our DTB hardware (lou identity
    # shim, same DTB as 1b) + lou rootfs.  Kernel and rootfs modules are
    # lou's matched pair, so the only variable vs lou's working build is
    # our DTB hardware content.  Normal => DTB innocent, culprit in
    # kernel/rootfs; garbled => our DTB hardware content is the culprit.
    bundle4 = make_bundle(
        OUT / "bisect4-lou-kernel-rootfs.fwu",
        lou_profile,
        "bisect4-lou-kernel-rootfs",
        LOU / "kernel.img",
        "goggles-l.dtb",
        dtb1,
        LOU / "rootfs.cpio.uboot",
    )

    for label, dtb, bundle in (
        ("bisect1b", dtb1, bundle1),
        ("bisect2b", dtb2, bundle2),
        ("bisect4", dtb1, bundle4),
    ):
        print(f"{label} dtb {len(dtb)} sha256 {sha256(dtb)}")
        print(f"{label} fwu {len(bundle)} sha256 {sha256(bundle)}")


if __name__ == "__main__":
    main()
