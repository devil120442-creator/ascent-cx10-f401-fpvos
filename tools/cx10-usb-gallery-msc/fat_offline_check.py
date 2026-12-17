#!/usr/bin/env python3
"""Read-only offline FAT32 check for the CX10 virtual gallery disk.

Dot 2026-12-17 22:02: compare the same file set before/after a
format change (Gallery/.. cluster 2 vs 0) without flashing.
This is a structural checker, not fsck: it never writes, and a
pass here does not prove Android vold/fsck_msdos will mount.

Usage: fat_offline_check.py IMAGE [IMAGE...]
Exit 0 only if every image has zero errors.
"""
import mmap
import struct
import sys
from pathlib import Path

SECTOR = 512


def u16(b, o):
    return struct.unpack_from("<H", b, o)[0]


def u32(b, o):
    return struct.unpack_from("<I", b, o)[0]


def lfn_checksum(alias):
    s = 0
    for c in alias:
        s = (((s & 1) << 7) + (s >> 1) + c) & 0xFF
    return s


class Checker:
    def __init__(self, path):
        self.path = path
        self.errors = []
        self.notes = []
        self.data = None

    def err(self, msg):
        self.errors.append(msg)

    def sector(self, lba):
        off = lba * SECTOR
        return self.data[off:off + SECTOR]

    def run(self):
        size = Path(self.path).stat().st_size
        if size % SECTOR or size < SECTOR * 4096:
            self.err(f"image size {size} not a plausible disk")
            return
        with open(self.path, "rb") as f:
            self.data = mmap.mmap(f.fileno(), 0, access=mmap.ACCESS_READ)
        total_sectors = size // SECTOR

        mbr = self.sector(0)
        if mbr[510:512] != b"\x55\xaa":
            self.err("MBR signature missing")
        part = mbr[446:462]
        ptype, pstart, psize = part[4], u32(part, 8), u32(part, 12)
        if ptype != 0x0C:
            self.err(f"partition type {ptype:#04x}, want 0x0c")
        if pstart == 0 or pstart + psize > total_sectors:
            self.err(f"partition start={pstart} size={psize} outside disk {total_sectors}")
            return
        for i in range(1, 4):
            e = mbr[446 + 16 * i:462 + 16 * i]
            if any(e):
                self.err(f"MBR partition {i + 1} unexpectedly present")

        bs = self.sector(pstart)
        if bs[510:512] != b"\x55\xaa":
            self.err("boot sector signature missing")
        if self.sector(pstart + 6) != bs:
            self.err("backup boot sector differs")
        bps, spc = u16(bs, 11), bs[13]
        reserved, nfats = u16(bs, 14), bs[16]
        hidden, vol_sectors = u32(bs, 28), u32(bs, 32)
        fat_sectors, root_cluster = u32(bs, 36), u32(bs, 44)
        if bps != SECTOR:
            self.err(f"bytes/sector {bps}")
        if spc == 0 or spc & (spc - 1):
            self.err(f"sectors/cluster {spc} not power of two")
            return
        if hidden != pstart:
            self.err(f"hidden sectors {hidden} != partition start {pstart}")
        if vol_sectors != psize:
            self.err(f"BPB total {vol_sectors} != partition size {psize}")
        if bs[82:87] != b"FAT32":
            self.err("FAT32 type string missing")
        data_start = pstart + reserved + nfats * fat_sectors
        data_sectors = vol_sectors - reserved - nfats * fat_sectors
        total_clusters = data_sectors // spc
        if total_clusters < 65525:
            self.err(f"cluster count {total_clusters} below FAT32 floor")
        self.notes.append(
            f"partition start={pstart} sectors={psize} spc={spc} "
            f"clusters={total_clusters} root_cluster={root_cluster}")

        # FSInfo
        fsinfo = self.sector(pstart + 1)
        if u32(fsinfo, 0) != 0x41615252 or u32(fsinfo, 484) != 0x61417272 \
                or u32(fsinfo, 508) != 0xAA550000:
            self.err("FSInfo signatures wrong")
        free_fsinfo = u32(fsinfo, 488)

        # FAT copies identical; parse entries.
        fat_bytes = fat_sectors * SECTOR
        fats = [bytes(self.data[(pstart + reserved + i * fat_sectors) * SECTOR:
                                 (pstart + reserved + (i + 1) * fat_sectors) * SECTOR])
                for i in range(nfats)]
        for i in range(1, nfats):
            if fats[i] != fats[0]:
                self.err(f"FAT copy {i} differs from FAT 0")
        fat = [u32(fats[0], 4 * i) & 0x0FFFFFFF
               for i in range(min(total_clusters + 2, fat_bytes // 4))]
        if len(fat) < total_clusters + 2:
            self.err("FAT too small for cluster count")
            return
        if fat[0] & 0xFF != 0xF8 or fat[1] != 0x0FFFFFFF:
            self.err(f"FAT[0]={fat[0]:#x} FAT[1]={fat[1]:#x}")
        free = sum(1 for c in range(2, total_clusters + 2) if fat[c] == 0)
        if free != free_fsinfo:
            self.err(f"FSInfo free {free_fsinfo} != FAT free {free}")

        def cluster_bytes(cluster):
            lba = data_start + (cluster - 2) * spc
            return bytes(self.data[lba * SECTOR:(lba + spc) * SECTOR])

        claimed = {}

        def chain(first, owner):
            out, seen, c = [], set(), first
            while True:
                if c < 2 or c >= total_clusters + 2:
                    self.err(f"{owner}: cluster {c} out of range")
                    return out
                if c in seen:
                    self.err(f"{owner}: FAT loop at cluster {c}")
                    return out
                if c in claimed:
                    self.err(f"{owner}: cluster {c} cross-linked with {claimed[c]}")
                    return out
                seen.add(c)
                claimed[c] = owner
                out.append(c)
                nxt = fat[c]
                if nxt >= 0x0FFFFFF8:
                    return out
                if nxt == 0:
                    self.err(f"{owner}: chain ends in free cluster {c}")
                    return out
                c = nxt

        def parse_dir(first, owner):
            entries, lfn_parts = [], []
            blob = b"".join(cluster_bytes(c) for c in chain(first, owner))
            for off in range(0, len(blob), 32):
                e = blob[off:off + 32]
                if e[0] == 0x00:
                    break
                if e[0] == 0xE5:
                    self.err(f"{owner}: deleted entry at {off}")
                    lfn_parts = []
                    continue
                if e[11] == 0x0F:
                    seq = e[0] & 0x1F
                    chars = []
                    for slot in (1, 3, 5, 7, 9, 14, 16, 18, 20, 22, 24, 28, 30):
                        chars.append(u16(e, slot))
                    lfn_parts.append((seq, bool(e[0] & 0x40), e[13], chars))
                    continue
                alias = bytes(e[0:11])
                cluster = (u16(e, 20) << 16) | u16(e, 26)
                name = None
                if lfn_parts:
                    seqs = [p[0] for p in lfn_parts]
                    if seqs != list(range(len(lfn_parts), 0, -1)):
                        self.err(f"{owner}: LFN sequence {seqs} for {alias!r}")
                    if not lfn_parts[0][1]:
                        self.err(f"{owner}: LFN last-entry flag missing for {alias!r}")
                    want = lfn_checksum(alias)
                    for _, _, csum, _ in lfn_parts:
                        if csum != want:
                            self.err(f"{owner}: LFN checksum {csum:#x} != {want:#x} for {alias!r}")
                    units = []
                    for _, _, _, chars in reversed(lfn_parts):
                        units.extend(chars)
                    text = []
                    for unit in units:
                        if unit == 0:
                            break
                        if unit == 0xFFFF:
                            self.err(f"{owner}: LFN padding before terminator for {alias!r}")
                            break
                        text.append(unit)
                    try:
                        name = bytes(struct.pack("<%dH" % len(text), *text)).decode("utf-16-le")
                    except Exception as exc:  # noqa: BLE001
                        self.err(f"{owner}: LFN decode failed for {alias!r}: {exc}")
                    lfn_parts = []
                entries.append({
                    "alias": alias, "attr": e[11], "cluster": cluster,
                    "size": u32(e, 28), "name": name,
                })
            if lfn_parts:
                self.err(f"{owner}: dangling LFN entries at end of directory")
            return entries

        root = parse_dir(root_cluster, "root")
        labels = [e for e in root if e["attr"] & 0x08]
        if len(labels) != 1 or labels[0]["alias"] != b"CX10GALLERY":
            self.err(f"root volume label entries: {[e['alias'] for e in labels]}")
        dirs = [e for e in root if e["attr"] & 0x10]
        if len(dirs) != 1 or dirs[0]["name"] != "Gallery":
            self.err(f"root directories: {[(e['name'], e['alias']) for e in dirs]}")
            return
        gallery_cluster = dirs[0]["cluster"]
        gallery = parse_dir(gallery_cluster, "Gallery")
        if len(gallery) < 2:
            self.err("Gallery missing . / .. entries")
            return
        dot, dotdot = gallery[0], gallery[1]
        if dot["alias"] != b".          " or dot["cluster"] != gallery_cluster:
            self.err(f"Gallery/. alias={dot['alias']!r} cluster={dot['cluster']}, "
                      f"want own cluster {gallery_cluster}")
        # Microsoft FAT spec: .. pointing at the root directory
        # stores 0, not the root cluster number.
        if dotdot["alias"] != b"..         " or dotdot["cluster"] != 0:
            self.err(f"Gallery/.. alias={dotdot['alias']!r} cluster={dotdot['cluster']}, "
                      f"want 0 (parent is root)")
        files = gallery[2:]
        aliases = [e["alias"] for e in files]
        if len(set(aliases)) != len(aliases):
            dup = sorted({a for a in aliases if aliases.count(a) > 1})
            self.err(f"duplicate 8.3 aliases: {dup[:5]} ({len(dup)} duplicated)")
        cluster_bytes_len = spc * SECTOR
        for e in files:
            label = e["name"] or repr(e["alias"])
            if e["attr"] & 0x10:
                self.err(f"{label}: unexpected subdirectory")
                continue
            want_clusters = (e["size"] + cluster_bytes_len - 1) // cluster_bytes_len
            if e["size"] == 0:
                if e["cluster"] != 0:
                    self.err(f"{label}: empty file first cluster {e['cluster']}")
                continue
            got = chain(e["cluster"], label)
            if len(got) != want_clusters:
                self.err(f"{label}: size {e['size']} needs {want_clusters} clusters, "
                          f"chain has {len(got)}")
        allocated = {c for c in range(2, total_clusters + 2) if fat[c] != 0}
        unclaimed = allocated - set(claimed)
        if unclaimed:
            self.err(f"{len(unclaimed)} allocated clusters unclaimed, e.g. {sorted(unclaimed)[:5]}")
        self.notes.append(
            f"files={len(files)} free_clusters={free} claimed={len(claimed)} "
            f"dot={dot['cluster']} dotdot={dotdot['cluster']}")


def main(argv):
    if len(argv) < 2:
        print(__doc__)
        return 2
    failed = False
    for path in argv[1:]:
        c = Checker(path)
        c.run()
        for note in c.notes:
            print(f"{path}: {note}")
        if c.errors:
            failed = True
            for e in c.errors:
                print(f"{path}: ERROR: {e}")
            print(f"{path}: FAIL ({len(c.errors)} errors)")
        else:
            print(f"{path}: PASS")
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
