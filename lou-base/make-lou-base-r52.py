"""lou-base r52: clock reset on every boot.

Root cause: lou kernel has CONFIG_RTC_CLASS unset (verified in
lou-vmlinux.bin IKCONFIG), so no /dev/rtc0 exists; the r21 menu
clock set runs clock_settime + `hwclock -w 2>/dev/null` which
silently fails, and nothing reads the RTC at boot. DTB rtc@a10c000
(artosyn,ar9301-rtc) is present and okay, driver just absent.
Register map from upstream patch 0046-rtc-artosyn: COUNT +0x00
epoch seconds, LOAD +0x08 write to set, CTRL +0x0c.
Fix (userspace, reversible): S47cx10-clock reads COUNT via devmem
(CONFIG_DEVMEM=y, no STRICT_DEVMEM, busybox devmem present),
restores system time at boot, falls back to saved epoch in
/var/lib/kestrel/clock-epoch (SD persist), and a 60 s loop syncs
system time back to RTC LOAD + saved file (covers menu set,
whose hwclock -w still fails silently). Base r51 (i2c resets
removed, user measured boot ~18 s, i2c at uptime 13.31 s).
Candidate, not hardware-confirmed. Recovery r51/r23.
"""
import gzip, hashlib, io, json, struct, sys, tempfile, time, zlib
from pathlib import Path
ROOT=Path.home()/"workspace/fpvOS-ascent-goggles"; WS=ROOT.parent; OUT=ROOT/"analysis/lou-base"
sys.path.insert(0,str(WS/"fpvOS-upstream/tools/fpvos-update"))
from package import build as build_package
def sha(b): return hashlib.sha256(b).hexdigest()
base=(OUT/"fpvos-cx10-lou-base-r51.fwu").read_bytes()
assert base[:8]==b"FPVOSUP1"
version,board_id,total,count=struct.unpack_from("<IIII",base,8)
assert (version,board_id,total,count)==(1,401,len(base),3)
board=json.loads((ROOT/"upstream-integration/lou-ab-backend/profile.json").read_text())
parts={}; offset=512
for i in range(count):
    name_raw,size,digest_raw,flags=struct.unpack_from("<32sI64sI",base,96+104*i)
    name=name_raw.split(b"\0",1)[0].decode(); blob=base[offset:offset+size]
    assert name==board["names"][i] and digest_raw.split(b"\0",1)[0].decode()==sha(blob)
    parts[name]=blob; offset+=size
kernel,dtb,rootfs_raw=(parts[board["names"][i]] for i in range(3))
print(f"r51 base {len(base)} {sha(base)}")
assert rootfs_raw[:4]==bytes.fromhex("27051956")
cpio=gzip.decompress(rootfs_raw[64:])
entries=[]; pos=0
while True:
    assert cpio[pos:pos+6]==b"070701"
    f=[int(cpio[pos+6+i*8:pos+14+i*8],16) for i in range(13)]
    ino,mode,uid,gid,nlink,mtime,filesize=f[:7]; namesize=f[11]
    name=cpio[pos+110:pos+110+namesize-1].decode()
    ds=pos+110+namesize; ds+=(-ds)%4
    entries.append([name,mode,ino,uid,gid,nlink,mtime,cpio[ds:ds+filesize]])
    pos=ds+filesize; pos+=(-pos)%4
    if name=="TRAILER!!!": break
by_name={e[0]:e for e in entries}
assert "etc/init.d/S47cx10-clock" not in by_name

CLOCK=r'''#!/bin/sh
# r52: restore/sync wall clock. Lou kernel has no RTC_CLASS, so
# /dev/rtc0 does not exist and menu hwclock -w silently fails;
# clock reset every boot. RTC hw at 0xa10c000 (artosyn,ar9301-rtc):
# COUNT +0x00 epoch s, LOAD +0x08 set. Read/write via devmem.
# Fallback: saved epoch on SD persist. 60 s loop syncs system
# time back to RTC + file (covers menu clock set).
case "${1:-start}" in
    start) ;;
    *) exit 0 ;;
esac
log=/run/cx10-boot.log
up() { cut -d' ' -f1 /proc/uptime; }
saved_file=/var/lib/kestrel/clock-epoch
min_epoch=1577836800
max_epoch=4102444800
valid() { [ -n "$1" ] && [ "$1" -gt "$min_epoch" ] 2>/dev/null && [ "$1" -lt "$max_epoch" ] 2>/dev/null; }
rtc_read() {
    v=$(devmem 0xa10c000 32 2>/dev/null) || return 1
    printf '%d' "$v" 2>/dev/null
}
rtc_write() {
    devmem 0xa10c008 32 "$1" >/dev/null 2>&1
    devmem 0xa10c008 32 >/dev/null 2>&1
}
save_epoch() {
    valid "$1" || return 0
    if [ -d /var/lib/kestrel ]; then
        echo "$1" > "$saved_file.tmp" 2>/dev/null && mv "$saved_file.tmp" "$saved_file" 2>/dev/null
    fi
    rtc_write "$1"
}
rtc=$(rtc_read)
saved=$(cat "$saved_file" 2>/dev/null)
echo "cx10-diag boot uptime=$(up) clock rtc=${rtc:-none} saved=${saved:-none} sys=$(date +%s)" >> "$log"
pick=
if valid "$rtc"; then pick=$rtc; src=rtc; fi
if valid "$saved" && { ! valid "$rtc" || [ "$saved" -gt $((rtc + 120)) ]; }; then
    pick=$saved; src=saved
fi
if [ -n "$pick" ]; then
    if date -s "@$pick" >/dev/null 2>&1; then
        echo "cx10-diag boot uptime=$(up) clock restored src=$src epoch=$pick sys=$(date +%s)" >> "$log"
    else
        echo "cx10-diag boot uptime=$(up) clock date-set FAILED epoch=$pick" >> "$log"
    fi
    save_epoch "$pick"
else
    echo "cx10-diag boot uptime=$(up) clock no valid rtc/saved, leaving system time" >> "$log"
fi
(
    while true; do
        sleep 60
        now=$(date +%s)
        if valid "$now"; then save_epoch "$now"; fi
    done
) &
exit 0
'''
ref=by_name["etc/init.d/S66cx10-boot-watch"]
entries.insert(len(entries)-1,["etc/init.d/S47cx10-clock",ref[1],999002,ref[3],ref[4],1,ref[6],CLOCK.encode()])
print(f"inserted S47cx10-clock mode={oct(ref[1])} size={len(CLOCK)}")
out=io.BytesIO()
for name,mode,ino,uid,gid,nlink,mtime,data in entries:
    namesize=len(name)+1
    hdr=b"070701"+b"".join(f"{v:08x}".encode() for v in [ino,mode,uid,gid,nlink,mtime,len(data),0,0,0,0,namesize,0])
    out.write(hdr); out.write(name.encode()+b"\0"); out.write(b"\0"*(-(110+namesize)%4))
    out.write(data); out.write(b"\0"*(-len(data)%4))
gz=gzip.compress(out.getvalue(),compresslevel=9,mtime=0)
hdr=struct.pack(">7I4B32s",0x27051956,0,int(time.time()),len(gz),0,0,zlib.crc32(gz)&0xffffffff,5,22,3,0,b"")
hdr=hdr[:4]+struct.pack(">I",zlib.crc32(hdr)&0xffffffff)+hdr[8:]
rootfs=hdr+gz
print(f"rootfs {len(rootfs)} {sha(rootfs)} limit {board['limits'][2]}")
assert len(rootfs)<=board["limits"][2]
with tempfile.TemporaryDirectory() as tmp:
    im=Path(tmp); (im/"kernel.img").write_bytes(kernel); (im/"goggles-l.dtb").write_bytes(dtb); (im/"rootfs.cpio.uboot").write_bytes(rootfs)
    payload=build_package(im,board,release="lou-base-r52")
out_fwu=OUT/"fpvos-cx10-lou-base-r52.fwu"; out_fwu.write_bytes(payload)
hdr=payload[:512]; v,b,t,c=struct.unpack_from("<IIII",hdr,8); kind=struct.unpack_from("<I",hdr,88)[0]
crc=struct.unpack_from("<I",hdr,508)[0]; ch=bytearray(hdr); struct.pack_into("<I",ch,508,0)
assert (v,b,t,c,kind)==(1,401,len(payload),3,0) and zlib.crc32(ch)==crc
off=512
for i,blob in enumerate([kernel,dtb,rootfs]):
    name_raw,size,digest_raw,flags=struct.unpack_from("<32sI64sI",hdr,96+104*i)
    assert payload[off:off+size]==blob and digest_raw.split(b"\0",1)[0].decode()==sha(blob) and size<=board["limits"][i]
    print(board["names"][i],size,sha(blob)); off+=size
assert off==len(payload)
print(f"fwu {len(payload)} {sha(payload)} -> {out_fwu}")
