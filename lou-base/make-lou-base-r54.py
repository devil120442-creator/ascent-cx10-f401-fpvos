"""lou-base r54: RTC LOAD writes never stick (r53 log rtc_now=0
on every save, tod restore works, power-off time does not advance).
Host checks: busybox devmem prints 0x%0*llX and busybox printf %d
parses base 0 (busybox 1.37 source), so r53 read conversion was
not the bug; register map/sequence matches vendor driver patch
0046 (COUNT+0 ALARM+4 LOAD+8 CTRL+c INIT bit2, LOAD+readback).
lou kernel 6.18.36 no RTC_CLASS; DTB rtc@a10c000 okay, fixed 32k.
Fix/probe: log raw registers, try write variants in background
(LOAD, INIT+LOAD, COUNT direct, CTRL=0+LOAD, MASK+LOAD) checked
after 2s, sync loop uses working method; tod fallback unchanged.
Base r53. Candidate, not hardware-confirmed. Recovery r53/r51/r23.
"""
import gzip, hashlib, io, json, struct, sys, tempfile, time, zlib
from pathlib import Path
ROOT=Path.home()/"workspace/fpvOS-ascent-goggles"; WS=ROOT.parent; OUT=ROOT/"analysis/lou-base"
sys.path.insert(0,str(WS/"fpvOS-upstream/tools/fpvos-update"))
from package import build as build_package
def sha(b): return hashlib.sha256(b).hexdigest()
base=(OUT/"fpvos-cx10-lou-base-r53.fwu").read_bytes()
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
print(f"r53 base {len(base)} {sha(base)}")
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
assert "etc/init.d/S47cx10-clock" in by_name

CLOCK=r'''#!/bin/sh
# r54: RTC write probe/fix. r53 field log: tod restore works, but
# rtc_now=0 on every 5s save, so LOAD writes never stick in COUNT
# and power-off time does not advance. Host checks: busybox devmem
# prints 0x%0*llX and busybox printf %d parses base 0, so r53
# conversion was not the bug; register map/sequence matches vendor
# driver (patch 0046: COUNT+0 ALARM+4 LOAD+8 CTRL+c INIT bit2,
# set_time writel LOAD + readback). lou kernel 6.18.36 has no
# RTC_CLASS, DTB rtc@a10c000 status okay, clocks=fixed 32k.
# r54 logs raw registers and tries write variants in background
# (LOAD / INIT+LOAD / COUNT direct / CTRL=0+LOAD / MASK+LOAD),
# each checked after 2s; sync loop then uses the working method.
# tod save/restore fallback unchanged from r53.
case "${1:-start}" in
    start) ;;
    *) exit 0 ;;
esac
log=/run/cx10-boot.log
up() { cut -d' ' -f1 /proc/uptime; }
dir=/var/lib/kestrel
epoch_file=$dir/clock-epoch
tod_file=$dir/clock-tod
min_epoch=1577836800
max_epoch=4102444800
base_epoch=1767225600
valid() { [ -n "$1" ] && [ "$1" -gt "$min_epoch" ] 2>/dev/null && [ "$1" -lt "$max_epoch" ] 2>/dev/null; }
num() { v=$(printf '%s' "$1" | sed 's/^0*//'); echo "${v:-0}"; }
tod_now() { date +%H:%M:%S; }
tod_secs() {
    h=$(num "$(date +%H)"); m=$(num "$(date +%M)"); s=$(num "$(date +%S)")
    echo $((h*3600+m*60+s))
}
tz_secs() {
    z=$(date +%z 2>/dev/null)
    case "$z" in
        +*) sign=1; z=${z#+} ;;
        -*) sign=-1; z=${z#-} ;;
        *) echo 0; return ;;
    esac
    zh=$(num "$(printf '%s' "$z" | cut -c1-2)"); zm=$(num "$(printf '%s' "$z" | cut -c3-4)")
    echo $((sign*(zh*3600+zm*60)))
}
raw() { devmem "$1" 32 2>/dev/null; }
dec() { v=$(raw "$1"); [ -n "$v" ] && echo $((v)); }
rtc_read() { dec 0xa10c000; }
ctrl_read() { dec 0xa10c00c; }
target_epoch() {
    now=$(date +%s)
    if valid "$now"; then echo "$now"; else echo $((base_epoch - $(tz_secs) + $(tod_secs))); fi
}
method=load
rtc_write() {
    if [ "$method" = count ]; then
        devmem 0xa10c000 32 "$1" >/dev/null 2>&1
    else
        devmem 0xa10c008 32 "$1" >/dev/null 2>&1
        devmem 0xa10c008 32 >/dev/null 2>&1
    fi
}
write_file() {
    mkdir -p "$dir" 2>/dev/null
    if echo "$2" > "$1.tmp" 2>/dev/null && mv "$1.tmp" "$1" 2>/dev/null; then
        sync
        return 0
    fi
    return 1
}
save_all() {
    now=$(date +%s); tod=$(tod_now); ok=1
    write_file "$tod_file" "$tod" || ok=0
    if valid "$now"; then
        write_file "$epoch_file" "$now" || ok=0
    fi
    rtc_write "$(target_epoch)"
    echo "cx10-diag boot uptime=$(up) clock saved tod=$tod epoch=$now ok=$ok method=$method rtc_raw=$(raw 0xa10c000) rtc_now=$(rtc_read) dir=$(readlink $dir 2>/dev/null || echo $dir)" >> "$log"
    return $((1-ok))
}
echo "cx10-diag boot uptime=$(up) clock regs count=$(raw 0xa10c000) alarm=$(raw 0xa10c004) load=$(raw 0xa10c008) ctrl=$(raw 0xa10c00c) stat=$(raw 0xa10c010) r14=$(raw 0xa10c014) irqclr=$(raw 0xa10c018) r1c=$(raw 0xa10c01c) rtc0=$([ -e /dev/rtc0 ] && echo yes || echo no)" >> "$log"
ctrl_before=$(ctrl_read)
devmem 0xa10c00c 32 4 >/dev/null 2>&1
rtc=$(rtc_read)
saved=$(cat "$epoch_file" 2>/dev/null)
saved_tod=$(cat "$tod_file" 2>/dev/null)
echo "cx10-diag boot uptime=$(up) clock rtc=${rtc:-none} rtc_raw=$(raw 0xa10c000) saved=${saved:-none} tod=${saved_tod:-none} sys=$(date +%s) ctrl=${ctrl_before:-none}->$(ctrl_read) ctrl_raw=$(raw 0xa10c00c) dir=$(readlink $dir 2>/dev/null || echo $dir)" >> "$log"
pick=; src=
if valid "$rtc"; then pick=$rtc; src=rtc; fi
if valid "$saved" && { ! valid "$rtc" || [ "$saved" -gt $((rtc + 120)) ]; }; then
    pick=$saved; src=saved
fi
restored=0
if [ -n "$pick" ]; then
    if date -s "@$pick" >/dev/null 2>&1; then
        restored=1
        echo "cx10-diag boot uptime=$(up) clock restored src=$src epoch=$pick tod=$(tod_now)" >> "$log"
    fi
elif [ -n "$saved_tod" ]; then
    if date -s "$saved_tod" >/dev/null 2>&1; then
        restored=1
        echo "cx10-diag boot uptime=$(up) clock restored src=tod tod=$(tod_now)" >> "$log"
    fi
fi
if [ "$restored" = 0 ]; then
    echo "cx10-diag boot uptime=$(up) clock no valid rtc/saved/tod, leaving system time" >> "$log"
fi
(
    # Probe write variants; only when time is known (restored or
    # valid epoch), else writing a wrong epoch could poison RTC.
    if [ "$restored" = 1 ] || valid "$(date +%s)"; then
        probe() {
            name=$1; t=$(target_epoch)
            case "$name" in
                load) devmem 0xa10c008 32 "$t" >/dev/null 2>&1; devmem 0xa10c008 32 >/dev/null 2>&1 ;;
                init-load) devmem 0xa10c00c 32 4 >/dev/null 2>&1; devmem 0xa10c008 32 "$t" >/dev/null 2>&1; devmem 0xa10c008 32 >/dev/null 2>&1 ;;
                count) devmem 0xa10c000 32 "$t" >/dev/null 2>&1 ;;
                ctrl0-load) devmem 0xa10c00c 32 0 >/dev/null 2>&1; devmem 0xa10c008 32 "$t" >/dev/null 2>&1; devmem 0xa10c008 32 >/dev/null 2>&1 ;;
                mask-load) devmem 0xa10c00c 32 2 >/dev/null 2>&1; devmem 0xa10c008 32 "$t" >/dev/null 2>&1; devmem 0xa10c008 32 >/dev/null 2>&1 ;;
            esac
            sleep 2
            c=$(rtc_read); d=$((c - t)); [ "$d" -lt 0 ] && d=$((-d))
            echo "cx10-diag boot uptime=$(up) clock probe $name target=$t count_raw=$(raw 0xa10c000) count=$c load_raw=$(raw 0xa10c008) ctrl_raw=$(raw 0xa10c00c) diff=$d" >> "$log"
            [ "$d" -le 5 ]
        }
        method=none
        for m in load init-load count ctrl0-load mask-load; do
            if probe "$m"; then
                case "$m" in count) method=count ;; *) method=load ;; esac
                break
            fi
        done
        echo "cx10-diag boot uptime=$(up) clock probe result method=$method" >> "$log"
    else
        echo "cx10-diag boot uptime=$(up) clock probe skipped time unknown" >> "$log"
    fi
    armed=$restored
    prev=$(tod_secs); prev_up=$(num "$(cut -d. -f1 /proc/uptime)")
    while true; do
        sleep 5
        now=$(date +%s); cur=$(tod_secs)
        cur_up=$(num "$(cut -d. -f1 /proc/uptime)")
        expect=$((prev + cur_up - prev_up))
        diff=$((cur - expect)); [ "$diff" -lt 0 ] && diff=$((-diff))
        if [ "$diff" -gt 10 ] && [ "$diff" -lt 86390 ]; then armed=1; fi
        if valid "$now" || [ "$armed" = 1 ]; then save_all; fi
        prev=$cur; prev_up=$cur_up
    done
) &
exit 0
'''
by_name["etc/init.d/S47cx10-clock"][7]=CLOCK.encode()
print(f"replaced S47cx10-clock size={len(CLOCK)}")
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
    payload=build_package(im,board,release="lou-base-r54")
out_fwu=OUT/"fpvos-cx10-lou-base-r54.fwu"; out_fwu.write_bytes(payload)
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
