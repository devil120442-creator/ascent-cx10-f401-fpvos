"""Verify every char in UI string literals against baked canopy atlas."""
import re, struct, sys
from pathlib import Path
from collections import Counter, defaultdict
root=Path.home()/"workspace/.fpvos-build/output/kestrel-runtime/work-rebase/kestrel-gnd"
atlas_path=sys.argv[1]
def load(p):
    d=Path(p).read_bytes(); magic,ver,pixels,cell,baseline,count=struct.unpack_from("<4s5I",d,0)
    off=24; glyphs={}
    for i in range(count):
        code,width,adv=struct.unpack_from("<IIi",d,off); off+=12
        glyphs[code]=(width,adv,d[off:off+width*cell]); off+=width*cell
    print("atlas",p,"pixels",pixels,"cell",cell,"glyphs",count)
    return glyphs
atlas=load(atlas_path)
zh=set((root/"tools/zh_chars.txt").read_text(encoding="utf-8"))-{'\n'}

def decode_literal(s):
    # C++ escapes: \xNN are bytes; collect bytes then utf-8 decode
    out=bytearray(); i=0
    while i<len(s):
        if s[i]=='\\' and i+1<len(s):
            n=s[i+1]
            if n=='x':
                j=i+2; hexd=''
                while j<len(s) and s[j] in '0123456789abcdefABCDEF' and len(hexd)<2:
                    hexd+=s[j]; j+=1
                out.append(int(hexd,16)); i=j; continue
            if n=='u':
                out.extend(chr(int(s[i+2:i+6],16)).encode()); i+=6; continue
            if n in 'nrt0\\"\'': out.extend({'n':b'\n','r':b'\r','t':b'\t','0':b'\0','\\':b'\\','"':b'"',"'":b"'"}[n]); i+=2; continue
            out.extend(n.encode()); i+=2; continue
        out.extend(s[i].encode()); i+=1
    return out.decode('utf-8',errors='replace')

str_re=re.compile(r'R"([A-Za-z0-9_]*)\((.*?)\)\1"|"((?:\\.|[^"\\])*)"',re.S)
chars=Counter(); examples=defaultdict(list)
skip_dirs={"third_party","web","build"}
for p in root.rglob("*"):
    if p.suffix not in (".cpp",".hpp",".h",".c",".cc"): continue
    rel=p.relative_to(root)
    if any(part in skip_dirs for part in rel.parts): continue
    if "test" in p.name: continue
    text=p.read_text(encoding="utf-8",errors="ignore")
    # strip // and /* */ comments (rough; URLs in strings may break, acceptable for char scan)
    text=re.sub(r'/\*.*?\*/','',text,flags=re.S)
    for m in str_re.finditer(text):
        raw=m.group(2) if m.group(2) is not None else m.group(3)
        if raw is None: continue
        s=decode_literal(raw)
        for ch in s:
            if ord(ch)<32: continue
            chars[ch]+=1
            if ord(ch)>=128 and len(examples[ch])<2: examples[ch].append((str(rel),s[:60]))
print("distinct literal chars",len(chars),"non-ascii",sum(1 for c in chars if ord(c)>=128))
missing=[c for c in chars if ord(c) not in atlas]
print("MISSING:",[(c,hex(ord(c)),chars[c],examples.get(c)) for c in sorted(missing,key=ord)])
# glyph sanity for all atlas entries
icon_bmps={atlas[c][2] for c in (0xE000,0xE001,0xE002)}
bad=[]
for code,(w,adv,bmp) in sorted(atlas.items()):
    ink=sum(1 for b in bmp if b>32)
    if code not in (0xE000,0xE001,0xE002) and bmp in icon_bmps: bad.append((hex(code),chr(code) if code<0x10000 else '',"icon bitmap"))
    if code!=0x20 and ink==0: bad.append((hex(code),"","zero ink"))
    if code not in (0xE000,0xE001,0xE002) and adv/64>45: bad.append((hex(code),chr(code) if code<0x10000 else '',f"adv {adv/64}"))
print("BAD glyphs:",bad)
# duplicate bitmaps among non-ascii (legit lookalikes possible, list)
groups=defaultdict(list)
for code,(w,adv,bmp) in atlas.items():
    if code>=128: groups[bmp].append(code)
print("duplicate non-ascii bitmaps:",[[hex(c)+chr(c) for c in v] for v in groups.values() if len(v)>1])
for ch in "：（）」，、。？；！「」Åô’çé—…·～・":
    code=ord(ch); w,adv,bmp=atlas[code]
    xs=[i%w for i,b in enumerate(bmp) if b>32]; ys=[i//w for i,b in enumerate(bmp) if b>32]
    print(ch,hex(code),"adv",adv/64,"ink",sum(1 for b in bmp if b>32),"bbox",(min(xs),max(xs),min(ys),max(ys)))
print("zh_chars",len(zh),"unused in literals","".join(sorted(c for c in zh if c not in chars)))
print("literal non-ascii not in zh_chars (atlas builtins ok):",
      [(c,hex(ord(c))) for c in sorted(chars,key=ord) if ord(c)>=128 and c not in zh])
