#!/usr/bin/env python3
"""CX10 120->60 pacing baseline analyzer for kestrel ltrace.bin.
Usage: cx10-pacing-analyze.py TRACE.bin [panel_hz=60]
Reports arrival/decode/present stages, presented-frame intervals,
inferred repeats (vblank gaps), dropped pts, late frames. Read-only."""
import struct, sys, statistics
HDR,AU,DECPUT,DECOUT,RENDER,FLIP,HALVES,HOLD,CAP=2,4,5,6,7,8,12,13,14
def load(p):
 b=open(p,'rb').read(); r=[]
 for i in range(0,len(b)-55,56):
  t,ev,n,_,a,bb=struct.unpack_from('<QBBHIQ',b,i); r.append((t,ev,a,bb))
 return sorted(r)
def pct(v):
 if not v: return "n=0"
 v=sorted(v); q=lambda f:v[min(len(v)-1,int(f*len(v)))]
 return f"n={len(v)} med={q(.5):.2f} p90={q(.9):.2f} p95={q(.95):.2f} p99={q(.99):.2f} max={v[-1]:.2f} ms"
def main():
 hz=float(sys.argv[2]) if len(sys.argv)>2 else 60.0; frame=1000.0/hz
 recs=load(sys.argv[1]); pics={}; order=[]; renders={}; flips=[]; holds=0; halves={}
 cap=None; cur=None
 for t,ev,a,b in recs:
  if ev==HDR: cap=b
  elif ev==CAP: pics.setdefault(a,{})['cap']=b; pics[a]['first']=t; order.append(a)
  elif ev==AU: pics.setdefault(a,{}); 
  elif ev==DECPUT and a in pics: pics[a]['put']=b
  elif ev==DECOUT and a in pics: pics[a]['out']=t
  elif ev==RENDER: pics.setdefault(a,{})['render']=t; renders[b]=a
  elif ev==FLIP:
   flips.append(b/1000.0)
   if a in renders: pics[renders.pop(a)]['flip']=b
  elif ev==HOLD: holds+=1
  elif ev==HALVES: halves[a]=halves.get(a,0)+1
 P=[pics[p] for p in dict.fromkeys(order)] or list(pics.values())
 print(f"events={len(recs)} pictures={len(P)} flips={len(flips)} holds={holds} halves_events={sum(halves.values())}")
 for name,x,y in [('arrival->decoder','first','put'),('decode','put','out'),('decoded->render','out','render'),('render->vblank','render','flip'),('arrival->vblank','first','flip')]:
  print(f"{name:20}",pct([(p[y]-p[x])/1000 for p in P if x in p and y in p]))
 iv=[flips[i+1]-flips[i] for i in range(len(flips)-1)]
 print(f"{'present interval':20}",pct(iv))
 if iv:
  buckets={}
  for v in iv:
   k=round(v/frame); buckets[k]=buckets.get(k,0)+1
  print("interval buckets (x panel frame):",dict(sorted(buckets.items())))
  repeats=sum(max(0,round(v/frame)-1) for v in iv)
  print(f"inferred repeat presentations={repeats} repeat_rate={repeats/max(1,len(iv)+repeats):.1%}")
  print(f"late intervals >1.5 frame: {sum(v>1.5*frame for v in iv)}/{len(iv)}")
 pts=[p for p in dict.fromkeys(order)]
 gaps=[pts[i+1]-pts[i] for i in range(len(pts)-1)]
 if gaps: print(f"pts step med={statistics.median(gaps)} max={max(gaps)} nonuniform={sum(g!=statistics.median(gaps) for g in gaps)}/{len(gaps)}")
 presented=[p for p in P if 'flip' in p]
 print(f"presented {len(presented)}/{len(P)} ({len(presented)/max(1,len(P)):.1%}); unpresented are dropped/superseded, expected ~50% at 120->60")
if __name__=='__main__': main()
