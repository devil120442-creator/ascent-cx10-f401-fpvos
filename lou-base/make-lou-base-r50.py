"""lou-base r50: userspace deferred i2c probe trigger.

r49 DTB bootargs param never reached kernel: U-Boot overwrites
chosen/bootargs (verified /proc/cmdline, no param; i2c still
23.64 s). Options assessed: (a) write U-Boot env from Linux -
rejected, no fw_printenv in rootfs, hand-writing NAND env
(env0/env1) risks corrupt env -> default env -> unbootable,
not safely reversible without UART shell; (b) kernel built-in
cmdline - lou kernel is binary, no source to rebuild, patching
compressed kernel unsafe; (c) userspace trigger - chosen:
S44cx10-i2c-probe tries sysfs deferred_probe_timeout param and
writes 1202000.i2c/1208000.i2c to drivers_probe every 0.5 s
until adapters appear (25 s budget, background). Safe and
reversible by flashing back r49. Candidate.

Original r49 notes:

r48 watcher log (2026-12-14) located the boot gap: /dev/i2c-1 and
/dev/i2c-4 both appear at uptime 23.66 s, ~10.1 s after rcS ends
(13.56 s); panel ADC unavailable from 14.51 s, keys cannot respond
before then (wall ~27 s). lsmod shows no i2c module (built-in),
dmesg has no adapter/deferred lines, debugfs was not mounted so
devices_deferred could not be read. Most likely deferred probe
timeout: a shared dependency (clock/regulator/pinctrl/reset
phandle) never probes, the whole batch is force-probed at the
~10 s timeout. mdev-late-node not 100% excluded (watcher only
checked /dev nodes).
r49 is based on the r48 fwu:
- DTB chosen/bootargs += deferred_probe_timeout=1 (single-variable
  test; if i2c appears ~10 s earlier this both confirms the cause
  and is a usable fix until the DTB dependency is rooted out).
- S66 watcher also timestamps /sys/bus/i2c/devices/i2c-1 and i2c-4
  (sysfs = adapter probed) separately from /dev nodes, to split
  probe-late vs node-late.
- Runtime rebuilt (ac54934-zh-r49): panel ADC retry open 1 s ->
  200 ms (retry_tick 50 -> 10 at 20 ms poll; log cadence kept
  ~10 s), saving up to ~0.8 s after the node appears.
Otherwise r48 base: peer rotation 1 s + last peer first,
auto_band 3/0/0, diag log, r42 audio default off, kernel same.
Candidate, not hardware-confirmed. Recovery r48/r46/r23.
"""
import gzip, hashlib, io, json, struct, sys, tempfile, time, zlib
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
WS = ROOT.parent
OUT = ROOT / "analysis/lou-base"
BASE_FWU = OUT / "fpvos-cx10-lou-base-r49.fwu"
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
print(f"r49 base fwu {len(base)} sha256 {sha256(base)}")

# --- DTB: append deferred_probe_timeout=1 to chosen/bootargs ---
def patch_bootargs(dtb, extra):
    (magic, totalsize, off_struct, off_strings, off_rsvmap, ver,
     last_comp, boot_cpuid, size_strings, size_struct) = struct.unpack_from(">10I", dtb, 0)
    assert magic == 0xD00DFEED and totalsize == len(dtb)
    strings = dtb[off_strings:off_strings + size_strings]
    def sname(off):
        return strings[off:strings.index(b"\0", off)].decode()
    pos, depth, in_chosen, found = off_struct, 0, False, None
    while True:
        token, = struct.unpack_from(">I", dtb, pos)
        if token == 1:  # BEGIN_NODE
            end = dtb.index(b"\0", pos + 4)
            name = dtb[pos + 4:end].decode()
            depth += 1
            if depth == 2 and name == "chosen":
                in_chosen = True
            pos = (end + 4) & ~3
        elif token == 2:  # END_NODE
            if depth == 2:
                in_chosen = False
            depth -= 1
            pos += 4
        elif token == 3:  # PROP
            length, nameoff = struct.unpack_from(">II", dtb, pos + 4)
            if in_chosen and sname(nameoff) == "bootargs":
                found = (pos, length)
            pos += 12 + ((length + 3) & ~3)
        elif token == 4:  # NOP
            pos += 4
        elif token == 9:  # END
            break
        else:
            raise AssertionError(f"bad FDT token {token} at {pos}")
    assert found, "chosen/bootargs not found"
    pos, length = found
    old = dtb[pos + 12:pos + 12 + length]
    assert old.endswith(b"\0") and b"deferred_probe_timeout" not in old
    new = old[:-1] + b" " + extra.encode() + b"\0"
    print(f"bootargs: {old.decode()!r} -> {new.decode()!r}")
    delta = ((len(new) + 3) & ~3) - ((length + 3) & ~3)
    out = bytearray(dtb[:pos + 12] + new + b"\0" * (-len(new) % 4) +
                    dtb[pos + 12 + ((length + 3) & ~3):])
    struct.pack_into(">I", out, pos + 4, len(new))
    struct.pack_into(">I", out, 4, totalsize + delta)
    struct.pack_into(">I", out, 36, size_struct + delta)
    if off_strings > off_struct:
        struct.pack_into(">I", out, 12, off_strings + delta)
    if off_rsvmap > off_struct:
        struct.pack_into(">I", out, 16, off_rsvmap + delta)
    assert len(out) == totalsize + delta
    return bytes(out)

print("dtb kept from r49 (bootargs param present but U-Boot overrides chosen/bootargs)")
print(f"dtb {len(dtb)} sha256 {sha256(dtb)} limit {board['limits'][1]}")
assert len(dtb) <= board["limits"][1]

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

WATCH = """#!/bin/sh
# r49 boot watcher: like r48, plus sysfs adapter timestamps so
# probe-late (/sys/bus/i2c/devices/i2c-N) splits from node-late
# (/dev/i2c-N). Appends to /run/cx10-boot.log. Diagnostic only.
case "${1:-start}" in
    start) ;;
    *) exit 0 ;;
esac
(
    log=/run/cx10-boot.log
    up() { cut -d' ' -f1 /proc/uptime; }
    echo "cx10-diag boot uptime=$(up) watch start" >> "$log"
    seen_i2c1=; seen_i2c4=; seen_sys1=; seen_sys4=; seen_klog=; seen_panel=; seen_diag=
    i=0
    while [ "$i" -lt 300 ]; do
        i=$((i + 1))
        if [ -z "$seen_sys1" ] && [ -e /sys/bus/i2c/devices/i2c-1 ]; then
            seen_sys1=1; echo "cx10-diag boot uptime=$(up) watch sysfs i2c-1 present" >> "$log"
        fi
        if [ -z "$seen_sys4" ] && [ -e /sys/bus/i2c/devices/i2c-4 ]; then
            seen_sys4=1; echo "cx10-diag boot uptime=$(up) watch sysfs i2c-4 present" >> "$log"
        fi
        if [ -z "$seen_i2c1" ] && [ -c /dev/i2c-1 ]; then
            seen_i2c1=1; echo "cx10-diag boot uptime=$(up) watch i2c-1 present" >> "$log"
        fi
        if [ -z "$seen_i2c4" ] && [ -c /dev/i2c-4 ]; then
            seen_i2c4=1; echo "cx10-diag boot uptime=$(up) watch i2c-4 present" >> "$log"
        fi
        klog=/run/kestrel-gnd/current.log
        if [ -z "$seen_klog" ] && [ -s "$klog" ]; then
            seen_klog=1; echo "cx10-diag boot uptime=$(up) watch kestrel log present" >> "$log"
        fi
        if [ -z "$seen_panel" ] && [ -f "$klog" ]; then
            line=$(grep -m1 'panel: ADC=' "$klog" 2>/dev/null)
            if [ -n "$line" ]; then
                seen_panel=1
                echo "cx10-diag boot uptime=$(up) watch panel line: $line" >> "$log"
            fi
        fi
        if [ -z "$seen_diag" ] && [ -f "$klog" ] && grep -q 'ar8030: diag' "$klog" 2>/dev/null; then
            seen_diag=1; echo "cx10-diag boot uptime=$(up) watch first ar8030 diag" >> "$log"
        fi
        if [ -n "$seen_panel" ] && [ -n "$seen_i2c1" ] && [ -n "$seen_diag" ]; then
            echo "cx10-diag boot uptime=$(up) watch done" >> "$log"
            exit 0
        fi
        if [ $((i % 10)) -eq 0 ]; then
            echo "cx10-diag boot uptime=$(up) watch heartbeat i2c1=${seen_i2c1:-0} i2c4=${seen_i2c4:-0} sys1=${seen_sys1:-0} sys4=${seen_sys4:-0} klog=${seen_klog:-0} panel=${seen_panel:-0} diag=${seen_diag:-0}" >> "$log"
        fi
        sleep 0.2
    done
    echo "cx10-diag boot uptime=$(up) watch timeout 60s" >> "$log"
) &
exit 0
"""

PROBE = """#!/bin/sh
# r50: trigger deferred i2c probe from userspace (safe, reversible).
# U-Boot overwrites DTB chosen/bootargs, so deferred_probe_timeout=1
# in DTB never reaches kernel (verified /proc/cmdline 2026-12-14).
# Writing U-Boot env from Linux was rejected: no fw_printenv in
# rootfs, hand-writing NAND env risks unbootable default env.
# Instead: try sysfs deferred_probe_timeout param if present, and
# repeatedly write device names to drivers_probe until adapters
# appear or 25 s budget ends. Background, never blocks rcS.
case "${1:-start}" in
    start) ;;
    *) exit 0 ;;
esac
(
    log=/run/cx10-boot.log
    up() { cut -d' ' -f1 /proc/uptime; }
    echo "cx10-diag boot uptime=$(up) i2c-probe start cmdline=$(cat /proc/cmdline)" >> "$log"
    param=/sys/module/kernel/parameters/deferred_probe_timeout
    if [ -e "$param" ]; then
        echo "cx10-diag boot uptime=$(up) i2c-probe param before=$(cat $param 2>&1)" >> "$log"
        echo 1 > "$param" 2>>"$log"
        echo "cx10-diag boot uptime=$(up) i2c-probe param after=$(cat $param 2>&1)" >> "$log"
    else
        echo "cx10-diag boot uptime=$(up) i2c-probe param absent" >> "$log"
    fi
    i=0
    while [ "$i" -lt 50 ]; do
        i=$((i + 1))
        if [ -e /sys/bus/i2c/devices/i2c-1 ] && [ -e /sys/bus/i2c/devices/i2c-4 ]; then
            echo "cx10-diag boot uptime=$(up) i2c-probe done adapters present tries=$i" >> "$log"
            exit 0
        fi
        for dev in 1202000.i2c 1208000.i2c; do
            echo "$dev" > /sys/bus/platform/drivers_probe 2>>"$log"
        done
        if [ $((i % 4)) -eq 1 ]; then
            echo "cx10-diag boot uptime=$(up) i2c-probe try=$i sys1=$([ -e /sys/bus/i2c/devices/i2c-1 ] && echo 1 || echo 0) sys4=$([ -e /sys/bus/i2c/devices/i2c-4 ] && echo 1 || echo 0)" >> "$log"
        fi
        sleep 0.5
    done
    echo "cx10-diag boot uptime=$(up) i2c-probe timeout budget" >> "$log"
) &
exit 0
"""
assert "etc/init.d/S44cx10-i2c-probe" not in by_name
# insert new entry before TRAILER, clone mode/uid/gid from S66 watcher
ref = by_name["etc/init.d/S66cx10-boot-watch"]
new_entry = ["etc/init.d/S44cx10-i2c-probe", ref[1], 999001, ref[3], ref[4], 1, ref[6], PROBE.encode()]
entries.insert(len(entries) - 1, new_entry)
print(f"inserted etc/init.d/S44cx10-i2c-probe mode={oct(ref[1])} size={len(PROBE)}")

replacements = {}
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
    payload = build_package(images, board, release="lou-base-r50")
out_fwu = OUT / "fpvos-cx10-lou-base-r50.fwu"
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
