"""lou-base r55: PCF8563 clock. r54 field log: all five SoC RTC
write variants failed, COUNT stays 0 -- CX10 SoC RTC 32k domain
does not run. Stock ar_ldy_gnd contains rtc_pcf8563.c;
fpv_rtc_time_init always starts Fxn_rtc_pcf8563_thread; CX10
(prj_type 1, board 401) opens /dev/i2c-1 slave 0x51 (keys ADC
0x54 shares bus), standard PCF8563, backup battery on board.
Fix: S47 tod restore fallback, background probe PCF8563 regs
0x00-0x08 raw log, ACK+VL=0+BCD sane restores full date/time;
sync loop writes PCF8563 (Control1=0 clears STOP) under flock -n
retries, tod file fallback unchanged. Base r54. Candidate, not
hardware-confirmed. Recovery r54/r51/r23.
"""
import gzip, hashlib, io, json, struct, sys, tempfile, time, zlib
from pathlib import Path
ROOT=Path.home()/"workspace/fpvOS-ascent-goggles"; WS=ROOT.parent; OUT=ROOT/"analysis/lou-base"
sys.path.insert(0,str(WS/"fpvOS-upstream/tools/fpvos-update"))
from package import build as build_package
def sha(b): return hashlib.sha256(b).hexdigest()
base=(OUT/"fpvos-cx10-lou-base-r54.fwu").read_bytes()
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
print(f"r54 base {len(base)} {sha(base)}")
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
# r55: PCF8563 clock. r54 field log: all five SoC RTC write
# variants failed, COUNT stays 0 (LOAD writes stick in LOAD reg
# only) -- CX10 SoC RTC 32k domain does not run. Stock analysis:
# ar_ldy_gnd contains rtc_pcf8563.c, fpv_rtc_time_init always
# starts Fxn_rtc_pcf8563_thread; CX10 (prj_type 1, board 401)
# opens /dev/i2c-1, slave 0x51 (front-panel keys ADC 0x54 shares
# the bus), standard PCF8563 protocol, backup battery on board.
# r55: tod restore immediately as fallback, then background waits
# for /dev/i2c-1, probes PCF8563 regs 0x00-0x08 (raw log), and
# if ACK + VL=0 + BCD sane, restores full date/time from chip.
# Sync loop saves tod and writes PCF8563 (Control1=0 clears STOP,
# starts oscillator) under flock -n with retries so panel key
# reads are never blocked; tod file stays as fallback.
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
    flock -n /dev/i2c-1 i2ctransfer -y 1 w1@0x51 0x00 r9 2>/dev/null
}
pcf_write() {
    y=$(num "$(date +%Y)"); mo=$(date +%m); d=$(date +%d)
    h=$(date +%H); mi=$(date +%M); s=$(date +%S); wd=$(date +%w)
    [ "$y" -ge 2000 ] && y=$((y - 2000))
    flock -n /dev/i2c-1 i2ctransfer -y 1 w10@0x51 0x00 0x00 0x00 \
        "$(dec2bcd "$s")" "$(dec2bcd "$mi")" "$(dec2bcd "$h")" \
        "$(dec2bcd "$d")" "$(dec2bcd "$wd")" "$(dec2bcd "$mo")" \
        "$(dec2bcd "$y")" >/dev/null 2>&1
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
    now=$(date +%s); tod=$(tod_now); ok=1; pcf=fail; i=0
    write_file "$tod_file" "$tod" || ok=0
    if valid "$now"; then
        write_file "$epoch_file" "$now" || ok=0
    fi
    while [ $i -lt 5 ]; do
        if pcf_write; then pcf=ok; break; fi
        i=$((i + 1)); sleep 0.3
    done
    [ "$pcf" = ok ] || pcf=busy-or-fail
    echo "cx10-diag boot uptime=$(up) clock saved tod=$tod epoch=$now ok=$ok pcf=$pcf dir=$(readlink $dir 2>/dev/null || echo $dir)" >> "$log"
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
    if [ -z "$raw" ]; then
        echo "cx10-diag boot uptime=$(up) clock pcf probe ack=no raw=none" >> "$log"
    else
        echo "cx10-diag boot uptime=$(up) clock pcf probe ack=yes raw=$raw" >> "$log"
        set -- $raw
        if [ $# -ge 9 ]; then
            sec_b=$(($3)); vl=$((sec_b >> 7))
            sec=$(bcd2dec $((sec_b & 0x7f)))
            min=$(bcd2dec $(($(($4)) & 0x7f)))
            hour=$(bcd2dec $(($(($5)) & 0x3f)))
            day=$(bcd2dec $(($(($6)) & 0x3f)))
            mon=$(bcd2dec $(($(($8)) & 0x1f)))
            yr=$(bcd2dec $(($9)))
            sane=1
            [ "$sec" -le 59 ] && [ "$min" -le 59 ] && [ "$hour" -le 23 ] || sane=0
            [ "$day" -ge 1 ] && [ "$day" -le 31 ] && [ "$mon" -ge 1 ] && [ "$mon" -le 12 ] || sane=0
            if [ "$vl" = 0 ] && [ "$sane" = 1 ]; then
                stamp=$(printf '20%02d-%02d-%02d %02d:%02d:%02d' "$yr" "$mon" "$day" "$hour" "$min" "$sec")
                if date -s "$stamp" >/dev/null 2>&1; then
                    restored=1
                    echo "cx10-diag boot uptime=$(up) clock restored src=pcf8563 stamp=$stamp tod=$(tod_now)" >> "$log"
                fi
            else
                echo "cx10-diag boot uptime=$(up) clock pcf invalid vl=$vl sane=$sane yr=$yr mon=$mon day=$day hour=$hour min=$min sec=$sec keeping tod" >> "$log"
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
    payload=build_package(im,board,release="lou-base-r55")
out_fwu=OUT/"fpvos-cx10-lou-base-r55.fwu"; out_fwu.write_bytes(payload)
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
