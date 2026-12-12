#!/usr/bin/env python3
"""lou-base r3: r2 + DTB i2c aliases (key fix).

Root cause (r2 install log 20261212-215452): our DTB aliases only had
serial0, so the three enabled i2c adapters (1202000 keys, 1206000,
1208000 LCD bias) got dynamic bus numbers 0/1/2 and /dev/i2c-1 was
1206000 -- the wrong bus. dev runtime gnd401 reads front-panel keys
via /dev/i2c-1 slave 0x54 (keys live on 1202000), and lou's panel
script WARNed "/dev/i2c-4 not present". lou's DTB pins the numbers
with aliases i2c1="/soc/i2c@1202000", i2c4="/soc/i2c@1208000".

r3 adds exactly those two aliases to the r1 DTB via fdtput (nothing
else in the DTB changes; verified by decompiled-DTS diff). Kernel and
rootfs payloads are taken byte-identical from the r2 .fwu, so the
only variable vs r2 is the DTB aliases.

Source/licence: kernel/rootfs from lou fpvos-goggles-l.fwu (GPLv3),
runtime inside rootfs from our dev build of fpvOS kestrel (GPLv3).
"""
import difflib, hashlib, json, shutil, struct, subprocess, sys, tempfile, zlib
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
WS = ROOT.parent
OUT = ROOT / "analysis/lou-base"
R2_FWU = OUT / "fpvos-cx10-lou-base-r2.fwu"
R2_FWU_SHA256 = "1e87c2c0d9d69cc0e3f324b9b2a5043a07ad5701b9dcfbc9a2fe0c5ca5c25a0b"
ALIASES = {"i2c1": "/soc/i2c@1202000", "i2c4": "/soc/i2c@1208000"}
sys.path.insert(0, str(WS / "fpvOS-upstream/tools/fpvos-update"))
from package import build as build_package  # noqa: E402

def sha256(b): return hashlib.sha256(b).hexdigest()

def run(*args):
    return subprocess.run(args, check=True, capture_output=True, text=True).stdout

# --- sanity: alias targets exist and are enabled in r1 DTB ---
r1_dtb = OUT / "lou-base-r1.dtb"
for alias, path in ALIASES.items():
    status = run("fdtget", "-t", "s", str(r1_dtb), path, "status").strip()
    assert status == "okay", (alias, path, status)
# r1 must not already carry i2c aliases (that is the bug)
for alias in ALIASES:
    p = subprocess.run(["fdtget", "-t", "s", str(r1_dtb), "/aliases", alias],
                       capture_output=True, text=True)
    assert p.returncode != 0, f"r1 already has {alias}={p.stdout!r}"

# --- r3 DTB: r1 DTB + two alias properties, nothing else ---
r3_dtb_path = OUT / "lou-base-r3.dtb"
shutil.copyfile(r1_dtb, r3_dtb_path)
for alias, path in ALIASES.items():
    run("fdtput", "-t", "s", str(r3_dtb_path), "/aliases", alias, path)
    got = run("fdtget", "-t", "s", str(r3_dtb_path), "/aliases", alias).strip()
    assert got == path, (alias, got)
serial0 = run("fdtget", "-t", "s", str(r3_dtb_path), "/aliases", "serial0").strip()
assert serial0 == "/soc/serial@1500000", serial0

# decompiled diff r1 vs r3 must be exactly the two alias lines
def decompile(p):
    return run("dtc", "-I", "dtb", "-O", "dts", str(p)).splitlines()
diff = [l for l in difflib.unified_diff(decompile(r1_dtb), decompile(r3_dtb_path),
                                         lineterm="", n=0)
        if l[:1] in "+-" and not l.startswith(("+++", "---"))]
want = sorted(f"+\t\t{k} = \"{v}\";" for k, v in ALIASES.items())
assert sorted(diff) == want, diff
(OUT / "lou-base-r3.dts").write_text("\n".join(decompile(r3_dtb_path)) + "\n")
dtb = r3_dtb_path.read_bytes()
print(f"dtb {len(dtb)} sha256 {sha256(dtb)} (r1 {len(r1_dtb.read_bytes())} "
      f"sha256 {sha256(r1_dtb.read_bytes())}; diff = 2 alias lines only)")

# --- kernel + rootfs byte-identical from r2 .fwu ---
r2 = R2_FWU.read_bytes()
assert sha256(r2) == R2_FWU_SHA256, sha256(r2)
header = r2[:512]
assert header[:8] == b"FPVOSUP1"
version, board_id, total, count = struct.unpack_from("<IIII", header, 8)
assert (version, board_id, total, count) == (1, 401, len(r2), 3)
board = json.loads((ROOT / "upstream-integration/lou-ab-backend/profile.json").read_text())
parts, offset = {}, 512
for i in range(count):
    name_raw, size, digest_raw, flags = struct.unpack_from("<32sI64sI", header, 96 + 104 * i)
    name = name_raw.split(b"\0", 1)[0].decode()
    digest = digest_raw.split(b"\0", 1)[0].decode()
    blob = r2[offset:offset + size]
    assert name == board["names"][i] and flags == 0 and digest == sha256(blob)
    parts[name] = blob
    offset += size
assert offset == len(r2)
kernel, rootfs = parts[board["names"][0]], parts[board["names"][2]]
print(f"kernel/rootfs reused from r2: {sha256(kernel)} / {sha256(rootfs)}")

with tempfile.TemporaryDirectory() as tmp:
    images = Path(tmp)
    (images / "kernel.img").write_bytes(kernel)
    (images / "goggles-l.dtb").write_bytes(dtb)
    (images / "rootfs.cpio.uboot").write_bytes(rootfs)
    payload = build_package(images, board, release="lou-base-r3")
out_fwu = OUT / "fpvos-cx10-lou-base-r3.fwu"
out_fwu.write_bytes(payload)

header = payload[:512]
assert header[:8] == b"FPVOSUP1"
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
