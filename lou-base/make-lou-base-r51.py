"""lou-base r51: remove i2c resets to match stock.

r50 userspace drivers_probe trigger failed (23 tries, i2c still
23.4 s, param absent): dependency really not ready. DTB check:
lou i2c@1202000/1208000 carry resets=<reset-controller 0x11/0x14>
that stock DTB does not have (stock: clocks only). Single-variable
test A: remove both resets props, rest r50 base unchanged
(kernel/rootfs byte-identical). Verify panel bias/colors and
keys. Candidate, not hardware-confirmed. Recovery r50/r23.
"""
import hashlib, json, struct, sys, tempfile, zlib
from pathlib import Path
ROOT=Path.home()/"workspace/fpvOS-ascent-goggles"; WS=ROOT.parent; OUT=ROOT/"analysis/lou-base"
sys.path.insert(0,str(WS/"fpvOS-upstream/tools/fpvos-update"))
from package import build as build_package
def sha(b): return hashlib.sha256(b).hexdigest()
base=(OUT/"fpvos-cx10-lou-base-r50.fwu").read_bytes()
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
kernel,dtb,rootfs=(parts[board["names"][i]] for i in range(3))
print(f"r50 base {len(base)} {sha(base)}")

def remove_resets(dtb):
    magic,totalsize,off_struct,off_strings,off_rsvmap,ver,last_comp,boot_cpuid,size_strings,size_struct=struct.unpack_from(">10I",dtb,0)
    assert magic==0xD00DFEED and totalsize==len(dtb)
    strings=dtb[off_strings:off_strings+size_strings]
    def sname(o): return strings[o:strings.index(b"\0",o)].decode()
    # walk struct, record spans to delete
    pos=off_struct; stack=[]; deletions=[]
    while True:
        token,=struct.unpack_from(">I",dtb,pos)
        if token==1:
            end=dtb.index(b"\0",pos+4); name=dtb[pos+4:end].decode(); stack.append(name); pos=(end+4)&~3
        elif token==2:
            stack.pop(); pos+=4
        elif token==3:
            length,nameoff=struct.unpack_from(">II",dtb,pos+4)
            span=12+((length+3)&~3)
            if stack and stack[-1] in ("i2c@1202000","i2c@1208000") and sname(nameoff)=="resets":
                val=dtb[pos+12:pos+12+length]
                print(f"remove {stack[-1]} resets {val.hex()}")
                deletions.append((pos,span))
            pos+=span
        elif token==4: pos+=4
        elif token==9: break
        else: raise AssertionError(token)
    assert len(deletions)==2, deletions
    out=bytearray(); last=0
    for p,span in deletions:
        out+=dtb[last:p]; last=p+span
    out+=dtb[last:]
    delta=sum(s for _,s in deletions)
    struct.pack_into(">I",out,4,totalsize-delta)
    struct.pack_into(">I",out,36,size_struct-delta)
    if off_strings>off_struct: struct.pack_into(">I",out,12,off_strings-delta)
    if off_rsvmap>off_struct: struct.pack_into(">I",out,16,off_rsvmap-delta)
    assert len(out)==totalsize-delta
    return bytes(out)

dtb2=remove_resets(dtb)
print(f"dtb {len(dtb)}->{len(dtb2)} {sha(dtb2)} limit {board['limits'][1]}")
assert len(dtb2)<=board["limits"][1]
with tempfile.TemporaryDirectory() as tmp:
    im=Path(tmp); (im/"kernel.img").write_bytes(kernel); (im/"goggles-l.dtb").write_bytes(dtb2); (im/"rootfs.cpio.uboot").write_bytes(rootfs)
    payload=build_package(im,board,release="lou-base-r51")
out=OUT/"fpvos-cx10-lou-base-r51.fwu"; out.write_bytes(payload)
# verify
hdr=payload[:512]; v,b,t,c=struct.unpack_from("<IIII",hdr,8); kind=struct.unpack_from("<I",hdr,88)[0]
crc=struct.unpack_from("<I",hdr,508)[0]; ch=bytearray(hdr); struct.pack_into("<I",ch,508,0)
assert (v,b,t,c,kind)==(1,401,len(payload),3,0) and zlib.crc32(ch)==crc
off=512
for i,blob in enumerate([kernel,dtb2,rootfs]):
    name_raw,size,digest_raw,flags=struct.unpack_from("<32sI64sI",hdr,96+104*i)
    assert payload[off:off+size]==blob and digest_raw.split(b"\0",1)[0].decode()==sha(blob) and size<=board["limits"][i]
    print(board["names"][i],size,sha(blob)); off+=size
assert off==len(payload)
print(f"fwu {len(payload)} {sha(payload)} -> {out}")
