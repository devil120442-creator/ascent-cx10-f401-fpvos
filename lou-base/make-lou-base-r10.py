#!/usr/bin/env python3
"""lou-base r8: stored-settings follow radio firmware selection.

r6 switch to STOCK loaded bb_demo correctly but stock air would not
link: S59 (r5) unconditionally rewrote stored camera cfg to
1536x864@120 + air power 150 on every boot, values a stock air unit
does not accept (r4 stock link worked with 1920x1080@60 / 25mW).
r7 replaces S59 with a bidirectional version keyed on
/etc/default/ar9311-radio (written by S43): open8030 -> 864p120/150,
stock -> 1080p60/25. Kernel/DTB byte-identical from r6.

r5 forced Open8030 via /etc/default/ar9311-radio, which breaks pairing
with a stock air unit. The goggles menu (RADIO > VRX Radio Firmware)
saves ar8030_firmware (0 stock, 1 Open8030, default 1) in
/var/lib/kestrel/receiver.conf ("key: value" lines), but on native
SDIO boards nothing applies it: kestrel restart_with() returns early
and S44 loads whatever /etc/default/ar9311-radio says at boot.

r6 adds S43cx10-radio-fw (before S44ar9311-radio): brings SD state up
early (S45ar9311-sd + S46kestrel-state, both idempotent; rcS reruns
them harmlessly), reads ar8030_firmware from receiver.conf, falls
back to persist flag /persist/fpvos/radio-fw (stock|open8030), else
Open8030, and writes /etc/default/ar9311-radio accordingly.
Menu switch + reboot takes effect. cx10-radio-switch.exe is the PC
backup (writes both receiver.conf key and persist flag + reboot).
Kernel/DTB byte-identical from r5; S59 migration kept.
"""
import gzip, hashlib, io, json, struct, sys, time, zlib
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
WS = ROOT.parent
OUT = ROOT / "analysis/lou-base"
R5_FWU = OUT / "fpvos-cx10-lou-base-r9.fwu"
sys.path.insert(0, str(WS / "fpvOS-upstream/tools/fpvos-update"))
from package import build as build_package  # noqa: E402

def sha256(b): return hashlib.sha256(b).hexdigest()

S43 = b"""#!/bin/sh
# CX10 radio firmware select (r6): menu RADIO > VRX Radio Firmware
# saves ar8030_firmware (0 stock, 1 Open8030) in receiver.conf, but
# native SDIO has no live-apply path; S44 loads /etc/default/
# ar9311-radio at boot. Read the menu setting here (before S44) so
# menu switch + reboot takes effect. Fallback: persist flag
# /persist/fpvos/radio-fw (stock|open8030, PC switch tool), else
# Open8030 (the setting's own default).
case "${1:-start}" in
    start) ;;
    *) exit 0 ;;
esac
# receiver.conf lives on SD state, normally mounted at S45/S46 --
# after S44. Bring it up early; both scripts are idempotent and rcS
# rerunning them is harmless.
[ -x /etc/init.d/S45ar9311-sd ] && /etc/init.d/S45ar9311-sd start
[ -x /etc/init.d/S46kestrel-state ] && /etc/init.d/S46kestrel-state start
sel=""
conf=/var/lib/kestrel/receiver.conf
if [ -f "$conf" ]; then
    val=$(sed -n 's/^ar8030_firmware:[[:space:]]*//p' "$conf" | tail -n 1 | tr -d ' \\t\\r')
    case "$val" in
        0) sel=stock ;;
        1) sel=open8030 ;;
    esac
    [ -n "$sel" ] && echo "cx10-radio-fw: menu setting ar8030_firmware=$val"
fi
if [ -z "$sel" ]; then
    flag=$(cat /persist/fpvos/radio-fw 2>/dev/null | tr -d ' \\t\\r\\n')
    case "$flag" in
        stock|open8030) sel=$flag; echo "cx10-radio-fw: persist flag $flag" ;;
    esac
fi
case "$sel" in
    stock)
        printf 'firmware=bb_demo_gnd_3v3.img\\nconfig=bb_config_gnd.json\\n' \\
            > /etc/default/ar9311-radio
        echo "cx10-radio-fw: stock (bb_demo_gnd_3v3.img / bb_config_gnd.json)"
        ;;
    *)
        printf 'firmware=open8030.img\\nconfig=open8030.json\\n' \\
            > /etc/default/ar9311-radio
        echo "cx10-radio-fw: open8030 (open8030.img / open8030.json)"
        ;;
esac
# r10 display sync: menu shows ar8030_firmware from receiver.conf;
# REC-key/PC switches can leave it stale (display still OPEN8030
# after switching to stock). Write the actually-loaded selection
# back, symlink-safe (cat > follows the SD-state symlink; sed -i
# would replace it with a tmpfs file and lose the edit on reboot).
case "$sel" in stock) sval=0 ;; *) sval=1 ;; esac
if [ -f "$conf" ]; then
    tmp=/tmp/.cx10-receiver.conf.$$
    grep -v '^ar8030_firmware:' "$conf" > "$tmp" 2>/dev/null
    printf 'ar8030_firmware: %s\n' "$sval" >> "$tmp"
    cat "$tmp" > "$conf" && echo "cx10-radio-fw: display sync ar8030_firmware=$sval"
    rm -f "$tmp"
fi
mkdir -p /persist/fpvos 2>/dev/null
printf '%s\n' "$sel" > /persist/fpvos/radio-fw 2>/dev/null
exit 0
"""

S59 = b"""#!/bin/sh
# CX10 stored-settings follow radio selection (r7): S43 writes
# /etc/default/ar9311-radio from the menu setting. Stored camera cfg /
# air power must match the air unit family: fpvOS air (Open8030)
# wants 1536x864@120 + >=150mW; stock air wants 1920x1080@60 + 25mW
# (r4 known-good). r5 S59 forced the fpvOS values every boot, which
# broke stock-air linking after switching to STOCK. Bidirectional now.
case "${1:-start}" in
    start) ;;
    *) exit 0 ;;
esac
if grep -q open8030 /etc/default/ar9311-radio 2>/dev/null; then
    mode=open8030; from=1920x1080@60; to=1536x864@120; pfrom=25; pto=150
else
    mode=stock; from=1536x864@120; to=1920x1080@60; pfrom=150; pto=25
fi
echo "cx10-settings-migrate: mode=$mode camera cfg -> $to, air power -> ${pto}mW"
for f in /var/lib/kestrel/receiver.conf /var/lib/kestrel/peer; do
    [ -f "$f" ] || continue
    if grep -q "$from" "$f" 2>/dev/null; then
        [ -f "$f.bak-r7" ] || cp -a "$f" "$f.bak-r7"
        sed -i "s/$from/$to/g" "$f"
        echo "cx10-settings-migrate: $f camera cfg $from -> $to (backup .bak-r7)"
    fi
done
f=/var/lib/kestrel/receiver.conf
if [ -f "$f" ] && grep -qE "(power|mw)[^0-9=]*=[[:space:]]*$pfrom([^0-9]|$)" "$f" 2>/dev/null; then
    [ -f "$f.bak-r7" ] || cp -a "$f" "$f.bak-r7"
    sed -i -E "s/((power|mw)[^0-9=]*=[[:space:]]*)$pfrom([^0-9]|$)/\\1$pto\\3/g" "$f"
    echo "cx10-settings-migrate: air power $pfrom -> $pto mW"
fi
echo "cx10-settings-migrate: done"
exit 0
"""

S63 = b"""#!/bin/sh
# CX10 menu radio-switch watcher (r8): menu RADIO > VRX Radio
# Firmware (OK -> Up/Down -> OK) saves ar8030_firmware in
# receiver.conf, but native SDIO live-apply is an empty path
# (kestrel restart_with returns early), so the menu looked dead and
# only took effect after a manual reboot -- if the user knew to.
# Watch the saved setting; when it differs from the firmware loaded
# this boot (/etc/default/ar9311-radio, written by S43), persist the
# choice, sync, and reboot so S43+S59 apply it. No PC needed.
case "${1:-start}" in
    start) ;;
    *) exit 0 ;;
esac
(
    conf=/var/lib/kestrel/receiver.conf
    if grep -q open8030 /etc/default/ar9311-radio 2>/dev/null; then
        loaded=open8030
    else
        loaded=stock
    fi
    echo "cx10-radio-watch: loaded=$loaded, watching menu setting"
    while :; do
        sleep 2
        [ -f "$conf" ] || continue
        val=$(sed -n 's/^ar8030_firmware:[[:space:]]*//p' "$conf" | tail -n 1 | tr -d ' \\t\\r')
        case "$val" in
            0) want=stock ;;
            1) want=open8030 ;;
            *) continue ;;
        esac
        [ "$want" = "$loaded" ] && continue
        # Require the new value to be stable across two reads so a
        # half-written conf or a user still toggling does not reboot.
        sleep 3
        val2=$(sed -n 's/^ar8030_firmware:[[:space:]]*//p' "$conf" | tail -n 1 | tr -d ' \\t\\r')
        [ "$val2" = "$val" ] || continue
        echo "cx10-radio-watch: menu switched $loaded -> $want, rebooting to apply"
        mkdir -p /persist/fpvos 2>/dev/null
        printf '%s\\n' "$want" > /persist/fpvos/radio-fw 2>/dev/null
        sync
        reboot
        exit 0
    done
) &
exit 0
"""

S64 = b"""#!/bin/sh
# CX10 key-combo radio switch (r9): menu VRX Radio Firmware item is
# disabled on native SDIO boards (OK shows no option list, confirmed
# on device), so toggle by holding REC for 3 seconds instead.
# Panel ADC: i2c-1 slave 0x54 reg 0, 2 bytes BE,
# mV = ((raw>>4)&0xff)*12.9 ; REC=400mV. i2cget word read returns
# byte-swapped value, swap back before computing.
case "${1:-start}" in
    start) ;;
    *) exit 0 ;;
esac
(
    # wait for panel bus
    n=0; while [ ! -e /dev/i2c-1 ] && [ $n -lt 60 ]; do sleep 1; n=$((n+1)); done
    if grep -q open8030 /etc/default/ar9311-radio 2>/dev/null; then loaded=open8030; else loaded=stock; fi
    echo "cx10-radio-key: loaded=$loaded, hold REC 3s to toggle radio firmware"
    held=0
    while :; do
        sleep 0.3
        v=$(i2cget -y 1 0x54 0x00 w 2>/dev/null) || { held=0; continue; }
        raw=$(( ((v & 0xff) << 8) | ((v >> 8) & 0xff) ))
        mv=$(( ((raw >> 4) & 0xff) * 129 / 10 ))
        if [ "$mv" -gt 311 ] && [ "$mv" -lt 489 ]; then
            held=$((held+1))
        else
            held=0
        fi
        if [ "$held" -ge 10 ]; then
            if [ "$loaded" = open8030 ]; then want=stock; val=0; else want=open8030; val=1; fi
            echo "cx10-radio-key: REC long-press, switching $loaded -> $want, rebooting"
            conf=/var/lib/kestrel/receiver.conf
            if [ -f "$conf" ]; then
                # symlink-safe edit (sed -i breaks SD-state symlink)
                tmp=/tmp/.cx10-receiver.conf.$$
                grep -v '^ar8030_firmware:' "$conf" > "$tmp" 2>/dev/null
                printf 'ar8030_firmware: %s\n' "$val" >> "$tmp"
                cat "$tmp" > "$conf"
                rm -f "$tmp"
            fi
            mkdir -p /persist/fpvos 2>/dev/null
            printf '%s\n' "$want" > /persist/fpvos/radio-fw 2>/dev/null
            sync
            reboot
            exit 0
        fi
    done
) &
exit 0
"""

S65 = b"""#!/bin/sh
# CX10 arm auto-record prototype (r10): kestrel has no arm-record
# feature, but MSP telemetry is logged (msp: ... armed=0/1, -1 =
# unknown) to /run/kestrel-gnd/current.log, and the runtime control
# socket accepts key names incl. "record" (key table up/down/left/
# right/enter/back/quit/record; --send-key help omits record).
# Watch armed transitions: 0->1 send record (start), 1->0 send
# record (stop). Disable: echo 0 > /persist/fpvos/auto-record
# Keep recording after disarm: echo 0 > /persist/fpvos/auto-record-stop
case "${1:-start}" in
    start) ;;
    *) exit 0 ;;
esac
(
    log=/run/kestrel-gnd/current.log
    ctl=/run/kestrel-gnd/control
    bin=/opt/kestrel/bin/kestrel-gnd
    echo "cx10-auto-record: watching armed state in $log"
    prev=""
    while :; do
        if [ ! -f "$log" ]; then sleep 2; continue; fi
        tail -n 0 -F "$log" 2>/dev/null | while IFS= read -r line; do
            case "$line" in
                *" armed="*) ;;
                *) continue ;;
            esac
            armed=$(printf '%s' "$line" | grep -o 'armed=-*[0-9]*' | tail -n 1 | cut -d= -f2)
            case "$armed" in 0|1) ;; *) continue ;; esac
            [ "$armed" = "$prev" ] && continue
            first=0; [ -z "$prev" ] && first=1
            prev=$armed
            [ "$first" = 1 ] && continue
            if [ "$(cat /persist/fpvos/auto-record 2>/dev/null)" = 0 ]; then
                echo "cx10-auto-record: disabled, armed=$armed ignored"
                continue
            fi
            if [ "$armed" = 0 ] && [ "$(cat /persist/fpvos/auto-record-stop 2>/dev/null)" = 0 ]; then
                echo "cx10-auto-record: disarmed, keeping recording (auto-record-stop=0)"
                continue
            fi
            echo "cx10-auto-record: armed=$armed, sending record key"
            "$bin" --control "$ctl" --send-key record 2>&1 | sed 's/^/cx10-auto-record: send-key: /'
        done
        sleep 2
    done
) &
exit 0
"""


r5 = R5_FWU.read_bytes()
header = r5[:512]
assert header[:8] == b"FPVOSUP1"
version, board_id, total, count = struct.unpack_from("<IIII", header, 8)
assert (version, board_id, total, count) == (1, 401, len(r5), 3)
board = json.loads((ROOT / "upstream-integration/lou-ab-backend/profile.json").read_text())
parts, offset = {}, 512
for i in range(count):
    name_raw, size, digest_raw, flags = struct.unpack_from("<32sI64sI", header, 96 + 104 * i)
    name = name_raw.split(b"\0", 1)[0].decode()
    digest = digest_raw.split(b"\0", 1)[0].decode()
    blob = r5[offset:offset + size]
    assert name == board["names"][i] and flags == 0 and digest == sha256(blob)
    parts[name] = blob
    offset += size
assert offset == len(r5)
kernel, dtb, rootfs_raw = (parts[board["names"][i]] for i in range(3))
print(f"r7 fwu {len(r5)} sha256 {sha256(r5)}")

assert rootfs_raw[:4] == bytes.fromhex("27051956")
cpio = gzip.decompress(rootfs_raw[64:])
out = io.BytesIO()
pos, inserted, saw_default, saw_s59 = 0, False, False, False

def write_entry(out, ino, mode, mtime, name_b, data):
    hdr = b"070701" + b"".join(
        f"{v:08x}".encode() for v in
        [ino, mode, 0, 0, 1, mtime, len(data), 0, 0, 0, 0, len(name_b), 0])
    out.write(hdr); out.write(name_b)
    out.write(b"\0" * (-(110 + len(name_b)) % 4))
    out.write(data); out.write(b"\0" * (-len(data) % 4))

while True:
    assert cpio[pos:pos+6] == b"070701"
    fields = [int(cpio[pos+6+i*8:pos+14+i*8], 16) for i in range(13)]
    ino, mode, uid, gid, nlink, mtime, filesize = fields[:7]
    namesize = fields[11]
    name = cpio[pos+110:pos+110+namesize-1].decode()
    data_start = pos + 110 + namesize
    data_start += (-data_start) % 4
    data = cpio[data_start:data_start+filesize]
    if name == "etc/init.d/S43cx10-radio-fw":
        inserted = True
        data = S43  # r10 display-sync version
        print(f"replaced S43cx10-radio-fw ({len(S43)} bytes)")
    if name == "etc/init.d/S64cx10-radio-key":
        data = S64  # r10 symlink-safe conf edit
        print(f"replaced S64cx10-radio-key ({len(S64)} bytes)")
    if name == "etc/default/ar9311-radio":
        assert b"open8030" in data, data
        saw_default = True
    if name == "etc/init.d/S59cx10-settings-migrate":
        saw_s59 = True
    if name == "TRAILER!!!":
        write_entry(out, 999998, 0o100755, mtime,
                    b"etc/init.d/S65cx10-auto-record\0", S65)
        print(f"inserted S65cx10-auto-record ({len(S65)} bytes)")
    write_entry(out, ino, mode, mtime, name.encode() + b"\0", data)
    pos = data_start + filesize
    pos += (-pos) % 4
    if name == "TRAILER!!!":
        break
assert inserted and saw_default and saw_s59
gz = gzip.compress(out.getvalue(), compresslevel=9, mtime=0)
hdr = struct.pack(">7I4B32s", 0x27051956, 0, int(time.time()), len(gz),
                  0, 0, zlib.crc32(gz) & 0xffffffff, 5, 22, 3, 0, b"")
hdr = hdr[:4] + struct.pack(">I", zlib.crc32(hdr) & 0xffffffff) + hdr[8:]
rootfs = hdr + gz
print(f"rootfs {len(rootfs)} sha256 {sha256(rootfs)}")

import tempfile
with tempfile.TemporaryDirectory() as tmp:
    images = Path(tmp)
    (images / "kernel.img").write_bytes(kernel)
    (images / "goggles-l.dtb").write_bytes(dtb)
    (images / "rootfs.cpio.uboot").write_bytes(rootfs)
    payload = build_package(images, board, release="lou-base-r10")
out_fwu = OUT / "fpvos-cx10-lou-base-r10.fwu"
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
