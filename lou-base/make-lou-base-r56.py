"""lou-base r56: PCF8563 clock write fix. r55 field log
(cx10-link-diag-20261215-003126): probe ack=yes chip present,
raw=0x08 0xc0 0xc9 0xd2 0xd5 0xe8 0xcb 0x50 0x00, vl=1,
sync pcf=busy-or-fail every time -- flock -n /dev/i2c-1 never
acquired because kestrel panel holds flock on the device long
term, so PCF8563 write never happened and VL never cleared.
Fix: drop flock, direct i2ctransfer (kernel i2c core serializes
transactions per adapter; PCF8563 0x51 vs keys ADC 0x54 are
different slaves, panel reads are single transactions, so
interleaving is transaction-granular and safe). Write then
readback-verify VL=0 and chip tod within 3 s of system; log
pcf=ok-skip / ok-write / fail-write rc+err / fail-verify
distinctly. Early write after probe when VL=1 and tod restored.
Skip write when chip already valid and in sync (less bus traffic,
seconds divider not reset every 5 s). Base r55. Candidate, not
hardware-confirmed. Recovery r55/r51/r23.
"""
import gzip, hashlib, io, json, struct, sys, tempfile, time, zlib
from pathlib import Path
ROOT=Path.home()/"workspace/fpvOS-ascent-goggles"; WS=ROOT.parent; OUT=ROOT/"analysis/lou-base"
sys.path.insert(0,str(WS/"fpvOS-upstream/tools/fpvos-update"))
from package import build as build_package
def sha(b): return hashlib.sha256(b).hexdigest()
base=(OUT/"fpvos-cx10-lou-base-r55.fwu").read_bytes()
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
print(f"r55 base {len(base)} {sha(base)}")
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
# r56: PCF8563 clock write fix. r55 field log: probe ack=yes
# (chip present on i2c-1 0x51), vl=1, raw regs retained an old
# date/time, but every sync logged pcf=busy-or-fail -- the
# flock -n /dev/i2c-1 in r55 never acquired because kestrel
# panel holds flock on /dev/i2c-1 long term, so the write
# never happened and VL never cleared.
# r56 drops flock: direct i2ctransfer. Kernel i2c core
# serializes transactions per adapter, PCF8563 (0x51) and
# front-panel keys ADC (0x54) are different slaves and panel
# reads are single transactions, so interleaving is safe at
# transaction granularity. Write is readback-verified (VL=0,
# chip tod within 3 s of system); log distinguishes ok-skip /
# ok-write / fail-write (rc+stderr) / fail-verify. When chip
# already valid and in sync, write is skipped (less bus
# traffic, seconds divider not reset every sync). Early write
# right after probe if VL=1 and tod was restored. tod file
# fallback unchanged.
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
valid() { [ -n "$1" ] && [ "$1" -gt "$min_epoch" ] 2>/dev/null && [ "$1" -lt "$max_epoch" ] 2>/dev/null; }
num() { v=$(printf '%s' "$1" | sed 's/^0*//'); echo "${v:-0}"; }
tod_now() { date +%H:%M:%S; }
tod_secs() {
    h=$(num "$(date +%H)"); m=$(num "$(date +%M)"); s=$(num "$(date +%S)")
    echo $((h*3600+m*60+s))
}
bcd2dec() { echo $(( (($1 >> 4) * 10) + ($1 & 15) )); }
dec2bcd() { v=$(num "$1"); printf '0x%02x' $(( (v / 10) * 16 + (v % 10) )); }
pcf_read_raw() {
    i2ctransfer -y 1 w1@0x51 0x00 r9 2>/dev/null
}
# Parse raw regs into p_* globals; return 1 if malformed.
pcf_parse() {
    set -- $1
    [ $# -ge 9 ] || return 1
    sec_b=$(($3)); p_vl=$((sec_b >> 7))
    p_sec=$(bcd2dec $((sec_b & 0x7f)))
    p_min=$(bcd2dec $(($(($4)) & 0x7f)))
    p_hour=$(bcd2dec $(($(($5)) & 0x3f)))
    p_day=$(bcd2dec $(($(($6)) & 0x3f)))
    p_mon=$(bcd2dec $(($(($8)) & 0x1f)))
    p_yr=$(bcd2dec $(($9)))
    p_sane=1
    [ "$p_sec" -le 59 ] && [ "$p_min" -le 59 ] && [ "$p_hour" -le 23 ] || p_sane=0
    [ "$p_day" -ge 1 ] && [ "$p_day" -le 31 ] && [ "$p_mon" -ge 1 ] && [ "$p_mon" -le 12 ] || p_sane=0
    p_todsecs=$((p_hour*3600+p_min*60+p_sec))
    return 0
}
tod_diff() {
    d=$(($1 - $2)); [ "$d" -lt 0 ] && d=$((-d))
    [ "$d" -gt 43200 ] && d=$((86400 - d))
    echo "$d"
}
pcf_write() {
    y=$(num "$(date +%Y)"); mo=$(date +%m); d=$(date +%d)
    h=$(date +%H); mi=$(date +%M); s=$(date +%S); wd=$(date +%w)
    [ "$y" -ge 2000 ] && y=$((y - 2000))
    pcf_err=$(i2ctransfer -y 1 w10@0x51 0x00 0x00 0x00 \
        "$(dec2bcd "$s")" "$(dec2bcd "$mi")" "$(dec2bcd "$h")" \
        "$(dec2bcd "$d")" "$(dec2bcd "$wd")" "$(dec2bcd "$mo")" \
        "$(dec2bcd "$y")" 2>&1 >/dev/null)
    pcf_rc=$?
    [ "$pcf_rc" = 0 ]
}
# Sync chip to system time; sets pcf_detail, returns 0 on ok.
pcf_sync() {
    raw=$(pcf_read_raw)
    if [ -n "$raw" ] && pcf_parse "$raw" && [ "$p_vl" = 0 ] && [ "$p_sane" = 1 ]; then
        diff=$(tod_diff "$p_todsecs" "$(tod_secs)")
        sys_yr=$(num "$(date +%y)"); sys_mon=$(num "$(date +%m)"); sys_day=$(num "$(date +%d)")
        if [ "$diff" -le 2 ] && [ "$p_yr" = "$sys_yr" ] && [ "$p_mon" = "$sys_mon" ] && [ "$p_day" = "$sys_day" ]; then
            pcf_detail="ok-skip vl=0 diff=$diff"
            return 0
        fi
    fi
    if ! pcf_write; then
        pcf_detail="fail-write rc=$pcf_rc err=$(printf '%s' "$pcf_err" | tr ' 
' '__')"
        return 1
    fi
    sleep 1
    raw=$(pcf_read_raw)
    if [ -z "$raw" ] || ! pcf_parse "$raw"; then
        pcf_detail="fail-verify raw=${raw:-none}"
        return 1
    fi
    diff=$(tod_diff "$p_todsecs" "$(tod_secs)")
    if [ "$p_vl" = 0 ] && [ "$p_sane" = 1 ] && [ "$diff" -le 3 ]; then
        pcf_detail="ok-write vl=0 diff=$diff"
        return 0
    fi
    pcf_detail="fail-verify vl=$p_vl sane=$p_sane diff=$diff raw=$(printf '%s' "$raw" | tr ' ' '_')"
    return 1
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
    now=$(date +%s); tod=$(tod_now); ok=1; i=0
    write_file "$tod_file" "$tod" || ok=0
    if valid "$now"; then
        write_file "$epoch_file" "$now" || ok=0
    fi
    pcf_detail=fail-write_rc=none
    while [ $i -lt 3 ]; do
        pcf_sync && break
        i=$((i + 1)); sleep 0.3
    done
    echo "cx10-diag boot uptime=$(up) clock saved tod=$tod epoch=$now ok=$ok pcf=$pcf_detail dir=$(readlink $dir 2>/dev/null || echo $dir)" >> "$log"
    return $((1-ok))
}
saved_tod=$(cat "$tod_file" 2>/dev/null)
restored=0
if [ -n "$saved_tod" ]; then
    if date -s "2026-01-01 $saved_tod" >/dev/null 2>&1 || date -s "$saved_tod" >/dev/null 2>&1; then
        restored=1
        echo "cx10-diag boot uptime=$(up) clock restored src=tod tod=$(tod_now)" >> "$log"
    fi
fi
if [ "$restored" = 0 ]; then
    echo "cx10-diag boot uptime=$(up) clock no tod, waiting pcf8563" >> "$log"
fi
(
    # Wait for i2c-1 (r51: appears ~uptime 13.31), probe PCF8563.
    n=0
    while [ ! -c /dev/i2c-1 ] && [ $n -lt 75 ]; do sleep 0.2; n=$((n + 1)); done
    raw=; i=0
    while [ $i -lt 25 ]; do
        raw=$(pcf_read_raw) && [ -n "$raw" ] && break
        raw=; i=$((i + 1)); sleep 0.2
    done
    chip_ok=0
    if [ -z "$raw" ]; then
        echo "cx10-diag boot uptime=$(up) clock pcf probe ack=no raw=none" >> "$log"
    else
        echo "cx10-diag boot uptime=$(up) clock pcf probe ack=yes raw=$raw" >> "$log"
        if pcf_parse "$raw"; then
            if [ "$p_vl" = 0 ] && [ "$p_sane" = 1 ]; then
                stamp=$(printf '20%02d-%02d-%02d %02d:%02d:%02d' "$p_yr" "$p_mon" "$p_day" "$p_hour" "$p_min" "$p_sec")
                if date -s "$stamp" >/dev/null 2>&1; then
                    restored=1; chip_ok=1
                    echo "cx10-diag boot uptime=$(up) clock restored src=pcf8563 stamp=$stamp tod=$(tod_now)" >> "$log"
                fi
            else
                echo "cx10-diag boot uptime=$(up) clock pcf invalid vl=$p_vl sane=$p_sane yr=$p_yr mon=$p_mon day=$p_day hour=$p_hour min=$p_min sec=$p_sec keeping tod" >> "$log"
                # VL set: chip time untrusted. If tod restored a
                # plausible time, write it now to clear VL and
                # start the oscillator, verify by readback.
                if [ "$restored" = 1 ]; then
                    if pcf_sync; then chip_ok=1; fi
                    echo "cx10-diag boot uptime=$(up) clock pcf early-write pcf=$pcf_detail" >> "$log"
                fi
            fi
        fi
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
    payload=build_package(im,board,release="lou-base-r56")
out_fwu=OUT/"fpvos-cx10-lou-base-r56.fwu"; out_fwu.write_bytes(payload)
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
