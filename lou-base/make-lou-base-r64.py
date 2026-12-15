"""lou-base r64: upstream single-authoritative-copy state model.

User chose skip r63, go straight to upstream model (2026-12-15).
/var/lib/kestrel -> /persist/fpvos/kestrel (internal fpv_data UBIFS);
pairing/settings single copy, SD recordings only. Runtime mirror/merge
removed. S42 mounts with upstream strict checks (MTD name+size
23068672 unique, EC header UBI#, volume name fpv_data via sysfs
mapping - never assume ubi0_0, ro_mode=0), never formats. S46 links
state to internal dir, RAM fallback with explicit status, one-time
seed from SD state only if internal state has no receiver.conf/peer
(then internal authoritative; old SD peer never merged again).
Candidate, not hardware-confirmed. Recovery r63/r59/r58/r23.
"""
import gzip, hashlib, io, json, struct, sys, tempfile, time, zlib
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
WS = ROOT.parent
OUT = ROOT / "analysis/lou-base"
BASE_FWU = OUT / "fpvos-cx10-lou-base-r63.fwu"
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
print(f"r63 base fwu {len(base)} sha256 {sha256(base)}")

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
assert (ab["scan_count"], ab["scan_inr"], ab["round_inr"]) == (3, 0, 0), ab
print("open8030.json auto_band (unchanged):", ab)
assert '"scan_count": 10' in by_name["lib/firmware/bb_config_gnd.json"][7].decode()
runtime = (WS / ".fpvos-build/output/kestrel-runtime/runtime-zh.squashfs").read_bytes()
print(f"r64 runtime {len(runtime)} sha256 {sha256(runtime)}")
assert "etc/init.d/S47cx10-clock" in by_name
pins = (WS / ".fpvos-build/output/kestrel-runtime/runtime-zh.pins").read_text()
assert "ac54934-zh-r64" in pins, pins
assert "etc/init.d/S42cx10-persist" in by_name
assert "r63 late SD mounted" in by_name["etc/init.d/S46kestrel-state"][7].decode()

S42 = b"""#!/bin/sh
# r64: mount internal /persist (fpv_data UBIFS), upstream strict checks
# (fpvOS S46kestrel-state-ubifs model): MTD name+size unique, EC header,
# volume found via sysfs mtd mapping (never assume ubi0_0), ro_mode=0.
# Never format/resize/replace. Failure: log blocker, RAM fallback in S46.
case "${1:-start}" in start) ;; *) exit 0 ;; esac
umask 077
STATE_PARTITION=fpv_data
STATE_SIZE=23068672
STATE_VOLUMES="fpv_data"
[ -r /etc/default/kestrel-state ] && . /etc/default/kestrel-state
mkdir -p /persist /run/kestrel-gnd
status() { printf '%s\\n' "$1" > /run/kestrel-gnd/persist-status 2>/dev/null; echo "cx10-persist: $1"; }
mounted() { awk -v p="$1" '$2 == p { f=1 } END { exit !f }' /proc/mounts; }
if mounted /persist; then
    awk '$2 == "/persist" && $3 == "ubifs" && $4 ~ /(^|,)rw(,|$)/ { ok=1 } END { exit !ok }' /proc/mounts \\
        && { mkdir -p /persist/fpvos; status "PERSIST OK (already mounted)"; exit 0; }
    status "PERSIST NOT MOUNTED (/persist mounted but not rw ubifs)"; exit 0
fi
found=""
for m in /sys/class/mtd/mtd[0-9]*; do
    [ -f "$m/name" ] && [ "$(cat "$m/name")" = "$STATE_PARTITION" ] || continue
    [ -z "$found" ] || { status "PERSIST NOT MOUNTED (duplicate $STATE_PARTITION mtd)"; exit 0; }
    [ "$(cat "$m/size")" = "$STATE_SIZE" ] || { status "PERSIST NOT MOUNTED ($STATE_PARTITION size $(cat "$m/size") != $STATE_SIZE)"; exit 0; }
    found=${m##*mtd}
done
[ -n "$found" ] || { status "PERSIST NOT MOUNTED ($STATE_PARTITION mtd not found)"; exit 0; }
device=""
for u in /sys/class/ubi/ubi[0-9]*; do
    [ -f "$u/mtd_num" ] || continue
    [ "$(cat "$u/mtd_num")" = "$found" ] && device=${u##*/}
done
if [ -z "$device" ]; then
    # Do not let UBI initialize blank storage.
    [ "$(dd if="/dev/mtd$found" bs=4 count=1 2>/dev/null)" = 'UBI#' ] \\
        || { status "PERSIST NOT MOUNTED (no UBI EC header on mtd$found)"; exit 0; }
    ubiattach -m "$found" /dev/ubi_ctrl >/dev/null 2>&1 \\
        || { status "PERSIST NOT MOUNTED (ubiattach mtd$found failed)"; exit 0; }
    echo "$found" > /run/kestrel-state-attached
    for u in /sys/class/ubi/ubi[0-9]*; do
        [ -f "$u/mtd_num" ] || continue
        [ "$(cat "$u/mtd_num")" = "$found" ] && device=${u##*/}
    done
fi
[ -n "$device" ] || { status "PERSIST NOT MOUNTED (no ubi device for mtd$found)"; exit 0; }
[ "$(cat "/sys/class/ubi/$device/ro_mode" 2>/dev/null)" = 0 ] \\
    || { status "PERSIST NOT MOUNTED ($device ro_mode)"; exit 0; }
node=""
for p in /sys/class/ubi/"${device}"_[0-9]*; do
    [ -f "$p/name" ] || continue
    for name in $STATE_VOLUMES; do
        [ "$(cat "$p/name")" = "$name" ] && node="/dev/${p##*/}" && break 2
    done
done
[ -n "$node" ] || { status "PERSIST NOT MOUNTED (volume $STATE_VOLUMES not found on $device)"; exit 0; }
[ ! -L /persist ] || { status "PERSIST NOT MOUNTED (/persist is a symlink)"; exit 0; }
if mount -t ubifs -o rw,nodev,nosuid,noexec "$node" /persist 2>/dev/null; then
    awk -v d="$node" '$1 == d && $2 == "/persist" && $3 == "ubifs" && $4 ~ /(^|,)rw(,|$)/ { ok=1 } END { exit !ok }' /proc/mounts \\
        || { status "PERSIST NOT MOUNTED (mount verify failed $node)"; exit 0; }
    for d in /persist/fpvos /persist/fpvos/kestrel; do
        [ ! -L "$d" ] || { status "PERSIST NOT MOUNTED ($d is a symlink)"; exit 0; }
        [ -d "$d" ] || mkdir -m 0700 "$d" || { status "PERSIST NOT MOUNTED (mkdir $d failed)"; exit 0; }
    done
    sync
    status "PERSIST OK ($STATE_PARTITION mtd$found $node ubifs)"
else
    status "PERSIST NOT MOUNTED (ubifs mount $node failed)"
fi
exit 0
"""

S46 = b"""#!/bin/sh
# r64: upstream single-authoritative-copy state model.
# /var/lib/kestrel -> /persist/fpvos/kestrel (internal UBIFS, S42).
# Pairing/settings do not depend on SD; SD is recordings only
# (persistent marker). Internal unavailable: RAM fallback, explicit.
# One-time seed: internal state empty + SD state present -> copy
# receiver.conf/peer once; afterwards internal authoritative, old
# SD peer is never merged again (no resurrection of unpaired units).
set -eu
[ "${1:-}" = start ] || exit 0
umask 077
ram=/run/kestrel-state
dir=/persist/fpvos/kestrel
mkdir -p "$ram" /var/lib /run/kestrel-gnd
status() { printf '%s\\n' "$1" > /run/kestrel-gnd/persist-status 2>/dev/null; }
if awk '$2 == "/persist" && $3 == "ubifs" && $4 ~ /(^|,)rw(,|$)/ { ok=1 } END { exit !ok }' /proc/mounts \\
   && [ -d "$dir" ] && [ ! -L "$dir" ]; then
    state=$dir
    status "PERSIST OK"
    echo 'Kestrel: settings and pairing saved in internal storage'
    # One-time seed from SD state (only while internal is empty).
    if [ ! -f "$state/receiver.conf" ] && [ ! -f "$state/peer" ] \\
       && mountpoint -q /mnt/sd && [ -d /mnt/sd/fpvos/kestrel ] \\
       && [ ! -L /mnt/sd/fpvos/kestrel ]; then
        for f in receiver.conf peer; do
            [ -f "/mnt/sd/fpvos/kestrel/$f" ] && [ ! -L "/mnt/sd/fpvos/kestrel/$f" ] \\
                && cp "/mnt/sd/fpvos/kestrel/$f" "$state/$f" \\
                && echo "Kestrel: r64 seeded $f from SD state (one-time)"
        done
        sync
    fi
else
    state=$ram
    status "PERSIST NOT MOUNTED"
    echo 'Kestrel: internal storage unavailable; settings and pairing are temporary' >&2
fi
if [ -d /var/lib/kestrel ] && [ ! -L /var/lib/kestrel ]; then
    echo 'Kestrel: /var/lib/kestrel is a real directory; refusing to relink' >&2
    exit 1
fi
ln -sfn "$state" /var/lib/kestrel
[ "$(readlink /var/lib/kestrel)" = "$state" ] || { echo 'Kestrel: state relink verify FAILED' >&2; exit 1; }
mkdir -p "$state/ssh"
if [ -L /etc/dropbear ]; then
    ln -sfn "$state/ssh" /etc/dropbear
fi
# Recording marker only; state itself never moves to SD.
if mountpoint -q /mnt/sd && [ -d /mnt/sd/fpvos ] && [ ! -L /mnt/sd/fpvos ]; then
    touch "$state/persistent" && echo 'Kestrel: recordings on the SD card'
else
    rm -f "$state/persistent"
    echo 'Kestrel: no SD card mounted; recording unavailable'
    # Late SD watcher (2 min): mount card, set recording marker only.
    # State stays internal; no relink, no peer merge.
    ( i=0; while [ $i -lt 24 ]; do sleep 5; i=$((i+1));
        mountpoint -q /mnt/sd || /etc/init.d/S45ar9311-sd start >/dev/null 2>&1;
        if mountpoint -q /mnt/sd && [ -d /mnt/sd/fpvos ]; then
            touch "$state/persistent" 2>/dev/null;
            echo 'Kestrel: r64 late SD mounted, recording marker set' > /dev/console;
            break; fi; done ) >/dev/null 2>&1 &
fi
"""

KSTATE = b"""# Existing NAND partition and UBI volume; never create or format them.
# CX10 fpv_data: size 0x1600000=23068672 (stock inventory), volume
# name fpv_data (device log). Same values as upstream Ascent VRX.
STATE_PARTITION=fpv_data
STATE_SIZE=23068672
STATE_VOLUMES="fpv_data"
"""

replacements = {
    "etc/init.d/S42cx10-persist": S42,
    "etc/init.d/S46kestrel-state": S46,
    "usr/share/kestrel/runtime.squashfs": runtime,
    "usr/share/kestrel/runtime.sha256": f"{sha256(runtime)}  runtime.squashfs\n".encode(),
}
if "etc/default/kestrel-state" in by_name:
    replacements["etc/default/kestrel-state"] = KSTATE
else:
    entries.insert(len(entries)-1, ["etc/default/kestrel-state", 0o100644, 999002, 0, 0, 1, 0, KSTATE])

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
    payload = build_package(images, board, release="lou-base-r64")
out_fwu = OUT / "fpvos-cx10-lou-base-r64.fwu"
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
