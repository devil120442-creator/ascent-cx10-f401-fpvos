"""lou-base r81: r80 + Android USB Ethernet host MAC fix.

Pad 5 did not detect Ethernet. Linux usbnet names a CDC link usbX when
the host MAC is locally administered (02:...), ethX otherwise; older
Android EthernetTracker only tracks ethX. Clear only the locally
administered bit in USB_HOST_MAC (02:93:11:00:00:02 -> 00:93:11:00:00:02).
Device MAC, gadget functions, runtime, kernel and DTB are unchanged.
Candidate, not hardware-confirmed. Fallback r80/r67.
"""
import gzip, hashlib, io, json, struct, sys, tempfile, time, zlib
from pathlib import Path
ROOT=Path(__file__).resolve().parents[2]; WS=ROOT.parent; OUT=ROOT/"analysis/lou-base"
BASE=OUT/"fpvos-cx10-lou-base-r80.fwu"
sys.path.insert(0,str(WS/"fpvOS-upstream/tools/fpvos-update"))
from package import build as build_package
def sha(b): return hashlib.sha256(b).hexdigest()
base=BASE.read_bytes(); assert sha(base)=="5d29b51ba5d31963371ff1850f07ad8205a097e9ca6549bee4a10da4919f27f5"
header=base[:512]; assert header[:8]==b"FPVOSUP1"
version,board_id,total,count=struct.unpack_from("<IIII",header,8)
assert (version,board_id,total,count)==(1,401,len(base),3)
board=json.loads((ROOT/"upstream-integration/lou-ab-backend/profile.json").read_text())
parts={}; offset=512
for i in range(count):
 name_raw,size,digest_raw,flags=struct.unpack_from("<32sI64sI",header,96+104*i)
 name=name_raw.split(b"\0",1)[0].decode(); digest=digest_raw.split(b"\0",1)[0].decode()
 blob=base[offset:offset+size]
 assert name==board["names"][i] and flags==0 and digest==sha(blob)
 parts[name]=blob; offset+=size
assert offset==len(base)
kernel,dtb,rootfs_raw=(parts[board["names"][i]] for i in range(3))
assert rootfs_raw[:4]==bytes.fromhex("27051956")
cpio=gzip.decompress(rootfs_raw[64:])
entries=[]; pos=0
while True:
 assert cpio[pos:pos+6]==b"070701"
 f=[int(cpio[pos+6+i*8:pos+14+i*8],16) for i in range(13)]
 ino,mode,uid,gid,nlink,mtime,filesize=f[:7]; namesize=f[11]
 name=cpio[pos+110:pos+110+namesize-1].decode()
 ds=pos+110+namesize; ds+=(-ds)%4
 data=cpio[ds:ds+filesize]
 entries.append([name,mode,ino,uid,gid,nlink,mtime,data])
 pos=ds+filesize; pos+=(-pos)%4
 if name=="TRAILER!!!": break
by={e[0]:e for e in entries}
cfg_name="etc/default/ar9311-usb"
old=by[cfg_name][7]
assert b"USB_DEVICE_MAC=02:93:11:00:00:01" in old
assert old.count(b"USB_HOST_MAC=02:93:11:00:00:02")==1
new=old.replace(b"USB_HOST_MAC=02:93:11:00:00:02",b"USB_HOST_MAC=00:93:11:00:00:02")
assert len(new)==len(old) and sum(a!=b for a,b in zip(old,new))==1
print(old.decode()); print("-> USB_HOST_MAC=00:93:11:00:00:02 (one byte)")
out=io.BytesIO(); replaced=0
for name,mode,ino,uid,gid,nlink,mtime,data in entries:
 if name==cfg_name: data=new; replaced+=1
 namesize=len(name)+1
 hdr=b"070701"+b"".join(f"{v:08x}".encode() for v in [ino,mode,uid,gid,nlink,mtime,len(data),0,0,0,0,namesize,0])
 out.write(hdr); out.write(name.encode()+b"\0"); out.write(b"\0"* (-(110+namesize)%4))
 out.write(data); out.write(b"\0"* (-len(data)%4))
assert replaced==1
gz=gzip.compress(out.getvalue(),compresslevel=9,mtime=0)
hdr=struct.pack(">7I4B32s",0x27051956,0,int(time.time()),len(gz),0,0,zlib.crc32(gz)&0xffffffff,5,22,3,0,b"")
hdr=hdr[:4]+struct.pack(">I",zlib.crc32(hdr)&0xffffffff)+hdr[8:]
rootfs=hdr+gz
assert len(rootfs)<=board["limits"][2]
with tempfile.TemporaryDirectory() as tmp:
 images=Path(tmp)
 (images/"kernel.img").write_bytes(kernel); (images/"goggles-l.dtb").write_bytes(dtb); (images/"rootfs.cpio.uboot").write_bytes(rootfs)
 payload=build_package(images,board,release="lou-base-r81")
out_fwu=OUT/"fpvos-cx10-lou-base-r81.fwu"; out_fwu.write_bytes(payload)
# verify package
header=payload[:512]; version,board_id,total,count=struct.unpack_from("<IIII",header,8)
kind=struct.unpack_from("<I",header,88)[0]; saved=struct.unpack_from("<I",header,508)[0]
hc=bytearray(header); struct.pack_into("<I",hc,508,0)
assert (version,board_id,total,count,kind)==(1,401,len(payload),3,0) and zlib.crc32(hc)==saved
offset=512
for i,want in enumerate([kernel,dtb,rootfs]):
 name_raw,size,digest_raw,flags=struct.unpack_from("<32sI64sI",header,96+104*i)
 name=name_raw.split(b"\0",1)[0].decode(); digest=digest_raw.split(b"\0",1)[0].decode()
 assert name==board["names"][i] and flags==0 and payload[offset:offset+size]==want and digest==sha(want) and size<=board["limits"][i]
 print(name,size,digest); offset+=size
assert offset==len(payload)
usable=0x1500000-256*1024; assert len(payload)<=usable
print(f"fwu {len(payload)} sha256 {sha(payload)} headroom {usable-len(payload)} -> {out_fwu}")
