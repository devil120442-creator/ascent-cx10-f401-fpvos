"""lou-base r42: DVR audio recording candidate (route A). Based on r41.

r42: stock air unit + stock radio (bb_demo) + lou-base goggles. DVR tab
gains an audio-record switch (default off; off = single-track file
unchanged). On: at recording start the goggles send sky cmd 43 decimal
(SG_MSG_ID_SET_AUDIO_SEND_EN, payload {0,1}; en=0 at stop) through the
reliable settings queue, and take the air unit's microphone packets
from both entrances stock uses - port 2 com-msg type 6 and port 3 PS
frames type 2 - logging counts by port (audio: port2_pkts/port3_pkts)
so the first hardware test says which one a Lite+ uses. G.726 8 kHz
mono (fmt 3) is decoded (ITU-T G.726), upsampled x2 and encoded
AAC-LC 16 kHz mono 32 kbit/s (vo-aacenc 0.1.3, Apache-2.0) into a
second MP4 track, aligned by packet pts_ms against the first
picture's capture stamp; fmt 2 (AAC 8 kHz) packets are counted and
dropped in r42. minimp4 fragment state is per track; recovery
finalizes both tracks (empty audio track dropped); gallery HUD
export passes the audio through unchanged. Kernel/DTB/radio
unchanged. Candidate, not hardware-confirmed. Recovery r41/r23.

r41 was: faster pre-first-video re-handshake cadence. Based on r40.

r41: r40 hardware ~20 s to picture. Handshake itself is 10 frames at
250 ms PA spacing (~2.5 s, kept). If that handshake is lost (e.g. AUTO
channel move right after it), video_silent_check waited 5 s to call
video gone plus 6 s cooldown before re-sending. r41, pre-first-video
only (last_data_ms==0): gone 2.5 s, cooldown 3 s; once video flowed,
original cadence. First-video timing log added. auto_band unchanged.
Candidate, not hardware-confirmed. Recovery r23/r40.

r40 was: aggressive pre-link scan. Based on r39.

r40: bb_config auto_band is load-time only (cfg_name at arlink load;
no runtime setter in bb_client/bb_ioctl), so scan pace cannot be
switched in the chip after link-up without reloading it (dropping the
link). Instead kestrel polls aggressively before link-up (channel
scan 200 ms vs 2 s, link-state 400 ms vs 5 s safety net on ar_libre)
and restores the original periods once linked; log line
"ar8030: scan pace aggressive/normal". Kernel/DTB/radio config
unchanged. Recovery: r23 exe.

r39 was: gallery font glyphs + HUD export replaces original. Based on r37.

r40 cancels SCREEN real-time recording (user direction): DVR source is
fixed to FPV full-resolution stream recording, a saved SCREEN choice is
migrated back to FPV at startup, and decoded frames are no longer
tapped/pinned for recording. HUD video comes from the pre-existing
offline gallery export (FPV recordings carry the recorded-HUD telemetry
track): export availability no longer latches the startup encoder probe
(pre-r30 the Wave5 encoder node did not exist, so export was permanently
unavailable; r30 DTB opt-in registered it), the export worker CPU-
composes only (GE2D silently produced no HUD on CX10, r21), exported
video is capped at 60 fps (120 fps sources stride compose/encode, all
packets still decoded), and the gallery gains multi-select export
(OK check, MENU select-all, REC start) plus a select-all action, queued
one by one through the single ExportJob. SCREEN/_hud clips are refused
with a clear message (no telemetry track). Kernel/DTB/radio unchanged
from r30-r36. Recovery: r23 exe.

r36 was: SCREEN recording + live stutter fix from r35 log. SCREEN recording + live stutter fix from r35 log. Based on r35.

r35 hardware log (cx10-record-force-v2-20261213-231042.log): 1536x864
SCREEN encoded 9-12 fps, compose wall 71-96 / CPU 48-63 ms, encode
~10 ms (Wave5 fine), hud_px ~140k, busy_dropped +90-130/s (120 fps
source), auto-record video link lost repeatedly, saved 196 frames /
19.3 s. FPV mode completely normal. Causes found in code: (1) latest_
kept a second reference to the frame being composed, so frame.reset()
before the encode wait returned nothing -- one of only 3 decoder
buffers stayed pinned through compose+encode (~90 ms), and between
kept frames latest_ pinned a buffer continuously; (2) full-size
compose moved ~4 MB/frame through uncached memory (2 MB decoder read
+ 2 MB dumb write) at nice 0 on the dual-core A53, over half a core;
(3) HUD rebuild (8.3 MB overlay snapshot inside mutex_ + full scan)
ran while a decoder buffer was pinned and was folded into compose_ms.
r36: feed pacing at 15 fps (early frames dropped on the decode thread
without pinning), wait_frame moves latest_ out, compose split into
copy-in / release / blend / write-out, half-size recording when the
source is large (1536x864 -> 768x432, 1920x1080 -> 960x540; FPV source
keeps full quality), HUD rebuild before taking a frame at output
resolution sampling only needed overlay rows, nice 5, 55 ms duty cycle
with busy held while sleeping, split timing log (copy/blend/write/
rebuild_ms + paced_dropped). GE2D stays off (r21: no HUD).
Kernel/DTB/radio unchanged. Recovery: r23 exe.

r34 was: HUD rebuild 4 Hz + decoder mapping cache + per-thread nice.
Based on r33.

r33 hardware: SCREEN recording still stuttered and the live picture
stuttered with it; FPV mode was completely normal. Cause was the CPU
compose path, not the A53 (decode/encode/display are hardware; FPV
normal proves radio/decode/display/storage fine): (1) the HUD damages
at display rate, so overlay_version_ changed nearly every encoded
frame and each rebuild copied the whole 1920x1080 overlay (~8.3 MB)
inside mutex_ -- shared with the UI thread's overlay_damage() and the
decode feed() -- on the nice-10 recorder thread (priority inversion),
plus a w*h rescan with a 64-bit division per pixel; (2) cpu_compose
mmap/munmap'ed the decoder picture every frame (munmap TLB shootdown
IPIs disturb other cores) on top of the YUV copy into the uncached
dumb buffer. r35: HUD snapshot+rebuild throttled to 4 Hz (first frame
immediate; recorded HUD updates at 4 Hz), precomputed x-mapping,
session-lifetime decoder mapping cache keyed by (buf_epoch, prime_fd)
with dup'ed fds (munmap only at session end / epoch change), dma-buf
sync ioctls kept per frame, and the recorder nice set explicitly by
tid (verified: PRIO_PROCESS who=0 already meant only the calling
thread, so the process was never downgraded). Per-second diagnostic
log kept, now with hud_rebuild count. GE2D stays off (r21: no HUD).
Kernel/DTB/radio unchanged from r33 (DTB same as r30-r33).

r33 was: SCREEN recording ~1 frame per 1-2 s fix. Based on r32.

r32 hardware: SCREEN recorded, but only about one frame every 1-2 s.
dec_end_ts is proven CLOCK_MONOTONIC microseconds on both live paths
(v4l2 now_us(), wave5 strips get_time_us() via done_us), so the r32
30 fps throttle unit was right; the session loop itself was the
bottleneck. Every encoded frame copied the HUD overlay into a DRM dumb
(uncached/write-combining) surface and cpu_compose then scanned that
whole surface back pixel by pixel -- megabytes of uncached reads per
frame on a nice-10 thread. r33 lists the non-transparent HUD pixels
once per overlay change from cached RAM and blends sparsely
(cpu_compose_yuv_hud_sparse), and logs per second
fed/dropped/encoded plus compose/encode wall vs thread-CPU ms and the
raw dec_end_ts delta, so any remaining stage cost is readable from log.
GE2D compose stays off (r21: produced files without HUD on CX10).
Kernel/DTB/radio unchanged from r32.

r32 was: SCREEN recording pts-is-picture-number fix. Based on r31.

r31 was: arm-instant recording + VRX temperature. Based on r30.

r30 hardware report: arming showed recording, but the gallery clip was
only the arm instant; HUD left VRX temperature never showed.

Recording: the runtime now (a) debounces a transient disarm word for
2 s before auto-record stops (Record Delay applies after that), with
arm transitions logged; (b) SCREEN waits for the decoded size to hold
400 ms before creating the file, so the arm-time mode renegotiation
cannot make a one-instant clip whose restart then fails; (c) a stalled
SCREEN feed logs fed/dropped/encoded every 3 s and the saved line
carries frame counts, so a short clip says why in the log; (d) an
early SCREEN death no longer clears auto-record before the FPV
fallback starts. First-frame duration no longer uses absolute pts.

VRX temperature: the original feature exists (HUD left "VRX nnC" from
ar9311_temp hwmon temp1_input; VRX/P1 inittab modprobes ar9311_temp).
CX10 DTB already has temperature@a108000 status okay and lou rootfs
ships updates/ar9311_temp.ko, but nothing ever loaded it, so hwmon
never appeared and the HUD showed VRX --C. ar9311-media-start now
modprobes it (non-fatal, logged); no vin-channel is added (that path
black-screened before; supply stays userspace scheme B). Runtime logs
vrx-temp: once, or unavailable every 60 s.

r30 was: DTB artosyn,enable-encoder (Wave5 HEVC encoder opt-in) +
SCREEN no-encoder FPV fallback. Based on r29.

r29 was: r24 recording fix rebuilt with proper aarch64 gcc (r24 zig build broke video link). Based on r23.
DVR Source FPV/SCREEN, playback long-press seek).

Based on r15 fwu (kernel/DTB unchanged, r18d recovery kept); rootfs cpio
changes only:
- usr/share/kestrel/runtime.squashfs (+ .sha256): clean cross-build-zh.sh
  runtime with: export whitelist generalised (even <=1920x1080) + baked
  1536x864 UI profile + nearest-profile HUD fallback; DVR Source menu
  FPV/SCREEN (SCREEN = GE2D compose decoded video + HUD overlay ->
  Wave5 encoder, max 60 fps); playback Left/Right long-press seek steps
  5 -> 15 -> 30 s and forward seek past the last keyframe lands on it.
  Voltage offset is the pre-existing HUD-tab "voltage_offset" choice
  (unchanged, not reimplemented).
- lib/modules/6.18.36-fpvos-ar9311/updates/ar9311_ge2d.ko added (vermagic
  matches lou kernel; DTB ge2d node already present; lou rootfs
  ar9311-media-start already runs `modprobe ar9311_ge2d`, only the ko was
  missing). modules.dep/.bin, modules.alias/.bin, modules.symbols/.bin
  regenerated with host depmod over the extracted module tree, and
  ar9311-media-start gains an insmod fallback if modprobe still fails.
  Colour risk: GE2D was absent in every colour-normal lou-base build;
  loading it is required for export/SCREEN but must be verified on
  hardware (normal colours + /dev/ar9311-ge2d present). If colours break,
  fall back to r18d-hud.
"""
import gzip, hashlib, io, json, struct, subprocess, sys, tempfile, time, zlib
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
WS = ROOT.parent
OUT = ROOT / "analysis/lou-base"
BASE_FWU = OUT / "fpvos-cx10-lou-base-r15.fwu"
ZH_RUNTIME = WS / ".fpvos-build/output/kestrel-runtime/runtime-zh.squashfs"
GE2D_KO = (WS / ".fpvos-build/output/ascent-f401/target/lib/modules"
           "/6.18.36-fpvos-ar9311/updates/ar9311_ge2d.ko")
KVER = "6.18.36-fpvos-ar9311"
MODDIR = f"lib/modules/{KVER}"
sys.path.insert(0, str(WS / "fpvOS-upstream/tools/fpvos-update"))
from package import build as build_package  # noqa: E402

def sha256(b): return hashlib.sha256(b).hexdigest()

dev = ZH_RUNTIME.read_bytes()
ko = GE2D_KO.read_bytes()
assert b"vermagic=" + KVER.encode() in ko, "GE2D ko vermagic mismatch"
replacements = {
    "usr/share/kestrel/runtime.squashfs": dev,
    "usr/share/kestrel/runtime.sha256": f"{sha256(dev)}  runtime.squashfs\n".encode(),
}
print(f"zh runtime {len(dev)} sha256 {sha256(dev)}")
print(f"ge2d ko {len(ko)} sha256 {sha256(ko)}")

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

# r31: enable the Wave5 HEVC encoder. lou wave5.ko registers the encoder
# device only when the video-codec DT node carries the opt-in property
# artosyn,enable-encoder (kernel patch 0013; the VRX dts sets it, the CX10
# DTB never did), so find_hevc_encoder() found no node and every SCREEN
# recording start was refused. Add exactly that property; assert the
# decompiled diff is that one line and nothing else.
with tempfile.TemporaryDirectory() as tmp:
    dtb_path = Path(tmp) / "goggles-l.dtb"
    dtb_path.write_bytes(dtb)
    node = "/soc/video-codec@a080000"
    before = subprocess.run(["fdtdump", str(dtb_path)], check=True,
                            capture_output=True, text=True).stdout
    assert "artosyn,enable-encoder" not in before
    subprocess.run(["fdtput", "-t", "s", str(dtb_path), node,
                    "artosyn,enable-encoder"], check=True)
    after = subprocess.run(["fdtdump", str(dtb_path)], check=True,
                           capture_output=True, text=True).stdout
    body = lambda t: [l for l in t.splitlines() if not l.startswith("//")]
    added = [l for l in body(after) if l not in body(before)]
    removed = [l for l in body(before) if l not in body(after)]
    assert removed == [] and len(added) == 1 and \
        "artosyn,enable-encoder" in added[0], (added, removed)
    dtb = dtb_path.read_bytes()
print(f"dtb r42 {len(dtb)} sha256 {sha256(dtb)} (+artosyn,enable-encoder)")
print(f"r15 base fwu {len(base)} sha256 {sha256(base)}")

assert rootfs_raw[:4] == bytes.fromhex("27051956")
cpio = gzip.decompress(rootfs_raw[64:])

# Parse cpio entries, keep order/mode/ino for untouched files.
entries = []  # [name, mode, ino, uid, gid, nlink, mtime, data]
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
assert f"{MODDIR}/updates/ar9311_ge2d.ko" not in by_name

# Regenerate module metadata with depmod over the extracted tree + new ko.
with tempfile.TemporaryDirectory() as tmp:
    tree = Path(tmp)
    for name, mode, ino, uid, gid, nlink, mtime, data in entries:
        if name.startswith(MODDIR + "/") and data:
            p = tree / name
            p.parent.mkdir(parents=True, exist_ok=True)
            p.write_bytes(data)
    ko_path = tree / MODDIR / "updates/ar9311_ge2d.ko"
    ko_path.write_bytes(ko)
    subprocess.run(["depmod", "-b", str(tree), KVER], check=True)
    dep = (tree / MODDIR / "modules.dep").read_text()
    assert "updates/ar9311_ge2d.ko:" in dep
    for meta in ("modules.dep", "modules.dep.bin", "modules.alias",
                 "modules.alias.bin", "modules.symbols", "modules.symbols.bin"):
        replacements[f"{MODDIR}/{meta}"] = (tree / MODDIR / meta).read_bytes()
    # Prove host modprobe resolves it from the regenerated metadata.
    out = subprocess.run(["modprobe", "-d", str(tree), "-S", KVER,
                          "--show-depends", "ar9311_ge2d"],
                         check=True, capture_output=True, text=True).stdout
    assert "ar9311_ge2d.ko" in out, out
    print("depmod + modprobe --show-depends OK:", out.strip())

# ar9311-media-start: insmod fallback behind the existing modprobe.
media = by_name["usr/sbin/ar9311-media-start"][7].decode()
old = """if ! modprobe ar9311_ge2d; then
\techo "Media: HUD export compositor unavailable" >&2
fi"""
new = f"""if modprobe ar9311_ge2d || insmod /{MODDIR}/updates/ar9311_ge2d.ko; then
\techo "Media: GE2D compositor loaded"
\tls -l /dev/ar9311-ge2d 2>&1
else
\techo "Media: HUD export compositor unavailable (CPU compose fallback)" >&2
fi"""
assert old in media
media = media.replace(old, new)
# r31 VRX temperature: DT node (temperature@a108000, status okay) and
# updates/ar9311_temp.ko both ship, but nothing loaded the module (VRX/P1
# do it from inittab), so the ar9311_temp hwmon never appeared and HUD
# left showed VRX --C. Load it here, non-fatal; no vin-channel (supply
# stays userspace scheme B).
old_wave5 = "modprobe wave5\n"
assert old_wave5 in media
media = media.replace(old_wave5, old_wave5 + """# SoC temperature for HUD VRX nnC (hwmon ar9311_temp/temp1_input).
if modprobe ar9311_temp; then
\techo "Media: ar9311_temp loaded"
\tfor h in /sys/class/hwmon/hwmon*; do
\t\t[ "$(cat $h/name 2>/dev/null)" = ar9311_temp ] && echo "Media: VRX temp $(cat $h/temp1_input 2>/dev/null) mC"
\tdone
else
\techo "Media: ar9311_temp unavailable, VRX temperature will not show" >&2
fi
""", 1)
assert "modprobe ar9311_temp" in media
replacements["usr/sbin/ar9311-media-start"] = media.encode()

# r29 recording storage: S45 refused to mount when the card had more than
# one supported filesystem (count != 1) -- a card with e.g. a stock exFAT
# partition plus another vfat/ext4 partition never mounted, so recordings
# fell back to no-sd and REC always failed. Pick the largest supported
# partition instead of refusing.
s45 = by_name["etc/init.d/S45ar9311-sd"][7].decode()
# Largest supported partition wins (size from sysfs, sectors).
s45 = s45.replace("\tcount=0\n", "\tcount=0\n\tbest=0\n", 1)
old_sel = "\t\t\t\tselected=$device\n\t\t\t\tfs=$type\n\t\t\t\tcount=$((count + 1))"
new_sel = ("\t\t\t\tcount=$((count + 1))\n"
           "\t\t\t\tsize=$(cat \"/sys/class/block/${device##*/}/size\" 2>/dev/null || echo 0)\n"
           "\t\t\t\tif [ \"$size\" -ge \"$best\" ]; then best=$size; selected=$device; fs=$type; fi")
assert old_sel in s45, "S45 select pattern"
s45 = s45.replace(old_sel, new_sel, 1)
old_chk = 'if [ "$count" -ne 1 ]; then'
assert old_chk in s45
s45 = s45.replace(old_chk, 'if [ "$count" -eq 0 ]; then', 1)
s45 = s45.replace('echo "SD: found $count supported filesystems; mount the desired one manually"',
                  'echo "SD: no supported filesystem found"', 1)
assert "best=0" in s45 and "-eq 0" in s45
replacements["etc/init.d/S45ar9311-sd"] = s45.encode()

# r29: kestrel-gnd-run decided recordings once at start; if SD mounted
# late (or S45 raced card detection) it stayed no-sd until reboot.
# Retry S45 once here, fall back to /mnt/sd/recordings, and log the choice.
run = by_name["usr/bin/kestrel-gnd-run"][7].decode()
oldrun = """if awk '$2 == "/mnt/sd" && $4 ~ /(^|,)rw(,|$)/ { found=1 } END { exit !found }' /proc/mounts; then
    if on_card /mnt/sd/fpvos && on_card /mnt/sd/fpvos/recordings &&
       mkdir -p /mnt/sd/fpvos/recordings && on_card /mnt/sd/fpvos/recordings; then
        recordings=/mnt/sd/fpvos/recordings
    else
        echo 'Kestrel: recording directory unavailable; continuing without recording' >&2
    fi
fi"""
newrun = """sd_rw() { awk '$2 == "/mnt/sd" && $4 ~ /(^|,)rw(,|$)/ { found=1 } END { exit !found }' /proc/mounts; }
if ! sd_rw; then
    # Card may have appeared after S45 ran; one retry before giving up.
    /etc/init.d/S45ar9311-sd start || true
fi
if sd_rw; then
    if on_card /mnt/sd/fpvos && on_card /mnt/sd/fpvos/recordings &&
       mkdir -p /mnt/sd/fpvos/recordings && on_card /mnt/sd/fpvos/recordings; then
        recordings=/mnt/sd/fpvos/recordings
    elif on_card /mnt/sd/recordings && mkdir -p /mnt/sd/recordings && on_card /mnt/sd/recordings; then
        recordings=/mnt/sd/recordings
    else
        echo 'Kestrel: recording directory unavailable; continuing without recording' >&2
    fi
fi
echo "Kestrel: recordings directory: $recordings" >&2"""
assert oldrun in run, "kestrel-gnd-run pattern"
replacements["usr/bin/kestrel-gnd-run"] = run.replace(oldrun, newrun).encode()



# r29: S62 restarted kestrel when the panel ADC was unavailable at S60.
# Since r28 the panel retries the ADC open itself, so the restart is
# unnecessary -- and harmful: if the old kestrel does not die cleanly
# (S60 stop incomplete), the new instance can never flock /dev/i2c-1 and
# every front-panel key incl. REC stays dead for the session, silently.
# Keep the bias fix, drop the restart, log the panel state instead.
s62 = by_name["etc/init.d/S62cx10-panel-fix"][7].decode()
old62 = """    if grep -q "panel: ADC=unavailable" /run/kestrel-gnd/current.log 2>/dev/null; then
        echo "cx10-panel-fix: panel ADC unavailable, restarting kestrel"
        /etc/init.d/S60kestrel-gnd restart
        sleep 3
        grep "panel:" /run/kestrel-gnd/current.log 2>/dev/null ||
            echo "cx10-panel-fix: no panel line after restart"
    else
        echo "cx10-panel-fix: panel already ready, no restart needed"
    fi"""
new62 = """    # r29: no kestrel restart -- the panel retries the ADC open itself
    # (r28) and logs why it is still unavailable (r29). A restart whose
    # stop is incomplete leaves the old instance holding the ADC flock
    # and kills every key for the session.
    sleep 2
    grep "panel:" /run/kestrel-gnd/current.log 2>/dev/null ||
        echo "cx10-panel-fix: no panel line in kestrel log yet\""""
assert old62 in s62, "S62 pattern"
s62 = s62.replace(old62, new62, 1)
assert "restarting kestrel" not in s62
replacements["etc/init.d/S62cx10-panel-fix"] = s62.encode()

# Insert the ko right after the other updates/ modules.
max_ino = max(e[2] for e in entries)
ko_entry = [f"{MODDIR}/updates/ar9311_ge2d.ko", 0o100644, max_ino + 1, 0, 0, 1,
            by_name[f"{MODDIR}/updates/arlink.ko"][6], ko]
idx = max(i for i, e in enumerate(entries)
          if e[0].startswith(f"{MODDIR}/updates/") and e[0].endswith(".ko"))
entries.insert(idx + 1, ko_entry)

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
assert replaced == set(replacements), replaced ^ set(replacements)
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
    payload = build_package(images, board, release="lou-base-r42")
out_fwu = OUT / "fpvos-cx10-lou-base-r42.fwu"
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
