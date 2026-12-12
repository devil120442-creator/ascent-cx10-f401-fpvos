#!/usr/bin/env python3
import os, struct, sys, zlib
W = "/tmp/cx10-restore-fix"
parts = [("boot-protected",0,0xb40000),("kernel",0xb40000,0x600000),
         ("dtb",0x1140000,0x60000),("fpvos",0x26a0000,0x1500000)]
def gpt_record(slot):
    last = 0x3f7ff
    rec = bytearray(b"\xff"*0x4400)
    entries = bytearray(16384)
    names = [("kernel",0xb40000,0x600000,1),("dtb",0x1140000,0x60000,1),
             ("userapp0",0x11a0000,0x1500000,1),("userapp1",0x26a0000,0x1500000,0)]
    for i,(name,off,size,en) in enumerate(names):
        e = bytearray(128)
        struct.pack_into("<Q", e, 32, off//512)
        struct.pack_into("<Q", e, 40, (off+size)//512-1)
        struct.pack_into("<Q", e, 48, (1<<47) if en else 0)
        nb = name.encode("utf-16-le"); e[56:56+len(nb)] = nb
        entries[i*128:(i+1)*128] = e
    rec[1024:1024+16384] = entries
    h = bytearray(92)
    h[0:8] = b"EFI PART"
    struct.pack_into("<I", h, 8, 0x10000)
    struct.pack_into("<I", h, 12, 92)
    struct.pack_into("<Q", h, 24, last if slot else 1)
    struct.pack_into("<Q", h, 32, 1 if slot else last)
    struct.pack_into("<Q", h, 40, 0xc00)
    struct.pack_into("<Q", h, 48, last-0x21)
    struct.pack_into("<Q", h, 72, 2)
    struct.pack_into("<I", h, 80, 128)
    struct.pack_into("<I", h, 84, 128)
    struct.pack_into("<I", h, 88, zlib.crc32(bytes(entries)) & 0xffffffff)
    # generation at record+532 == h+20 (inside disk GUID field in this scheme)
    struct.pack_into("<I", h, 20, 1)
    struct.pack_into("<I", h, 16, zlib.crc32(bytes(h)) & 0xffffffff)
    rec[512:512+92] = h
    return bytes(rec)
os.makedirs(f"{W}/nand", exist_ok=True)
os.makedirs(f"{W}/sys-mtd", exist_ok=True)
for i,(name,off,size) in enumerate(parts):
    data = bytearray([0xa0+i])*size if i else bytearray(b"\xff"*size)
    if i == 0:
        data[0x100000:0x100000+0x4400] = gpt_record(0)
        data[0x140000:0x140000+0x4400] = gpt_record(1)
    if i == 3:
        data = bytearray(b"\xff"*size)
    open(f"{W}/nand/mtd{i}.bin","wb").write(data)
    d = f"{W}/sys-mtd/mtd{i}"; os.makedirs(d, exist_ok=True)
    open(f"{d}/name","w").write(name+"\n")
    open(f"{d}/offset","w").write(str(off)+"\n")
open(f"{W}/model","wb").write(b"Caddx Ascent Goggles F401 V2.0 (CX10)\x00")
print("mock setup done")
