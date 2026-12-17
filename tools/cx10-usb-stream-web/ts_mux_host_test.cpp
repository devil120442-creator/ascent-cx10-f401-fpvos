#include "ts_mux.hpp"
#include <cstdio>
#include <cassert>
int main(){
 std::vector<uint8_t> out;
 dvr::TsMuxer mux([&](const uint8_t*p,size_t n){out.insert(out.end(),p,p+n);return true;});
 mux.tables();
 // 5 AUs at 90fps-ish (1000 ticks), first keyframe; AU sizes vary incl. small
 for(int i=0;i<5;i++){
   std::vector<uint8_t> au(100+i*300, 0xAB);
   au[0]=0;au[1]=0;au[2]=0;au[3]=1;au[4]=0x26;
   assert(mux.video(au.data(),au.size(),90000+i*1000,i==0));
   uint8_t adts[7]; dvr::TsMuxer::adts_header(adts,20);
   std::vector<uint8_t> fr(adts,adts+7); fr.insert(fr.end(),20,0x11);
   assert(mux.audio(fr.data(),fr.size(),90000+i*1000));
 }
 assert(out.size()%188==0);
 int pcr=0, rai=0, vstart=0, astart=0;
 for(size_t off=0;off<out.size();off+=188){
   const uint8_t*p=&out[off];
   assert(p[0]==0x47);
   int pid=((p[1]&0x1F)<<8)|p[2]; bool start=p[1]&0x40;
   int afc=(p[3]>>4)&3;
   bool has_pcr=false, has_rai=false;
   if(afc==2||afc==3){ if(p[4]>=1){ has_rai=p[5]&0x40; has_pcr=p[5]&0x10; } }
   if(pid==0x100&&start){ vstart++; assert(has_pcr); if(has_pcr)pcr++; if(has_rai)rai++; }
   if(pid==0x101&&start){ astart++; assert(!has_pcr); }
 }
 printf("packets=%zu video_starts=%d pcr=%d rai=%d audio_starts=%d\n",out.size()/188,vstart,pcr,rai,astart);
 assert(vstart==5&&pcr==5&&rai==1&&astart==5);
 // PCR value of 3rd AU == 92000
 int seen=0;
 for(size_t off=0;off<out.size();off+=188){const uint8_t*p=&out[off];int pid=((p[1]&0x1F)<<8)|p[2];
   if(pid==0x100&&(p[1]&0x40)){ if(++seen==3){ uint64_t base=((uint64_t)p[6]<<25)|((uint64_t)p[7]<<17)|((uint64_t)p[8]<<9)|((uint64_t)p[9]<<1)|(p[10]>>7); printf("pcr3=%llu\n",(unsigned long long)base); assert(base==92000);} }}
 FILE*f=fopen("/tmp/tsmux-test/out.ts","wb"); fwrite(out.data(),1,out.size(),f); fclose(f);
 printf("PASS\n");
}
