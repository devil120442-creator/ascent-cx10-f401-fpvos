#include "ts_mux.hpp"
#include "live_hud.hpp"
#include <cstdio>
#include <cassert>
#include <cstring>
#include <string>
int main(){
 std::vector<uint8_t> out;
 dvr::TsMuxer mux([&](const uint8_t*p,size_t n){out.insert(out.end(),p,p+n);return true;});
 mux.tables();
 // r113 HUD packet: builder + private-data PES on PID 0x102.
 {
   std::vector<uint8_t> hud(300, 0x5A);
   std::array<uint16_t, dvr::kLiveHudGridCells> grid{};
   grid[0]='A'; grid[53*20-1]=0x1234;
   auto pkt=dvr::build_live_hud_packet(7,123456789,hud,&grid,"12:34",true,false);
   assert(pkt.size()==dvr::kLiveHudHeaderBytes+300+2120+5);
   assert(std::string((const char*)pkt.data(),8)=="CX10HUD1");
   assert(pkt[8]==1 && pkt[9]==(dvr::kLiveHudFlagOsdFresh|dvr::kLiveHudFlagGridPresent));
   assert(pkt[12]==7 && pkt[24]==(300&0xFF));
   assert(dvr::build_live_hud_packet(1,0,{},nullptr,"",false,false).empty());
   assert(pkt[34]==0 && pkt[35]==0);  // v1 trick_len stays 0
   assert(mux.hud(pkt.data(),pkt.size(),90000));
 }
 // r115 HUD packet v2: trick section after the clock, ages capped.
 {
   std::vector<uint8_t> hud(120, 0xA5);
   dvr::LiveHudTrick t;
   t.on=true; t.flying=true; t.summary=true; t.new_best=true;
   t.have_last=true; t.stats_page=true; t.combo_mult=3; t.banked_mult=2;
   t.score=12345; t.best=20000; t.tricks=17; t.combo_n=4;
   t.combo_points=900; t.combo_ms=2500; t.combo_until_ms=101800;
   t.last_points=450; t.last_kind=2; t.last_turns=2; t.last_dir=-1;
   t.banked_points=1800; t.banked_n=3; t.score_before=10545;
   t.ended_score=12345; t.ended_tricks=17; t.ended_best_combo=1800;
   t.now_ms=100000; t.last_ms=99500;      // age 500
   t.banked_ms=1000;                       // age capped at 15000
   t.summary_ms=99000; t.summary_for_ms=10000;  // age 1000
   t.last_name="Double Roll"; t.best_trick="後空翻 x2";
   auto pkt=dvr::build_live_hud_packet(8,222,hud,nullptr,"23:59",false,true,&t);
   const size_t trick_len=dvr::kLiveHudTrickFixedBytes+t.last_name.size()+t.best_trick.size();
   assert(pkt.size()==dvr::kLiveHudHeaderBytes+120+5+trick_len);
   assert(pkt[8]==2);
   assert(pkt[9]==(dvr::kLiveHudFlagBfEnabled|dvr::kLiveHudFlagTrickPresent));
   assert((pkt[34]|(pkt[35]<<8))==(int)trick_len);
   // Sequential parse, exactly as Android v14 must.
   size_t at=dvr::kLiveHudHeaderBytes+120+5;
   const std::vector<uint8_t>* cur=&pkt;
   auto u8=[&]{return (*cur)[at++];};
   auto i32=[&]{const auto& q=*cur;int32_t v=(int32_t)(q[at]|(q[at+1]<<8)|(q[at+2]<<16)|((uint32_t)q[at+3]<<24));at+=4;return v;};
   auto u16=[&]{int v=(*cur)[at]|((*cur)[at+1]<<8);at+=2;return v;};
   assert(u8()==1&&u8()==1&&u8()==1&&u8()==1&&u8()==1&&u8()==1);
   assert(u8()==3&&u8()==2);
   assert(i32()==12345&&i32()==20000&&i32()==17&&i32()==4&&i32()==900);
   assert(i32()==2500&&i32()==1800);  // combo_ms, combo_left_ms
   assert(i32()==450&&i32()==2&&i32()==2&&i32()==-1&&i32()==500);
   assert(i32()==1800&&i32()==3&&i32()==10545&&i32()==15000);
   assert(i32()==1000&&i32()==10000);
   assert(i32()==12345&&i32()==17&&i32()==1800);
   int ln=u16(); assert(std::string((const char*)&pkt[at],ln)=="Double Roll"); at+=ln;
   int bn=u16(); assert(std::string((const char*)&pkt[at],bn)=="後空翻 x2"); at+=bn;
   assert(at==pkt.size());
   // No events: ages -1, combo_left clamped to combo_ms, mult clamped.
   dvr::LiveHudTrick e; e.now_ms=5000; e.combo_ms=2500;
   e.combo_until_ms=5000+99999; e.combo_mult=300;
   auto p2=dvr::build_live_hud_packet(9,333,hud,nullptr,"",false,false,&e);
   cur=&p2;
   at=dvr::kLiveHudHeaderBytes+120;
   assert(p2[8]==2 && (p2[34]|(p2[35]<<8))==(int)dvr::kLiveHudTrickFixedBytes);
   at+=6; assert(u8()==255&&u8()==1);
   at+=4*5; assert(i32()==2500&&i32()==2500);
   at+=4*4; assert(i32()==-1);        // last_age (have_last false)
   at+=4*3; assert(i32()==-1);        // banked_age (never banked)
   assert(i32()==-1);                  // summary_age (no summary)
   // Overlong names truncate on a UTF-8 boundary, packet stays valid.
   dvr::LiveHudTrick big; big.last_name=std::string(200,'x');
   big.best_trick=std::string(127,'y')+"後";  // 130 bytes, cut before 後
   auto p3=dvr::build_live_hud_packet(10,444,hud,nullptr,"",false,false,&big);
   assert(p3.size()==dvr::kLiveHudHeaderBytes+120+
          dvr::kLiveHudTrickFixedBytes+128+127);
   assert(mux.hud(pkt.data(),pkt.size(),91000));
 }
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
 int pcr=0, rai=0, vstart=0, astart=0, hstart=0, hpackets=0, pmt_hud=0;
 for(size_t off=0;off<out.size();off+=188){
   const uint8_t*p=&out[off];
   assert(p[0]==0x47);
   int pid=((p[1]&0x1F)<<8)|p[2]; bool start=p[1]&0x40;
   int afc=(p[3]>>4)&3;
   bool has_pcr=false, has_rai=false;
   if(afc==2||afc==3){ if(p[4]>=1){ has_rai=p[5]&0x40; has_pcr=p[5]&0x10; } }
   if(pid==0x100&&start){ vstart++; assert(has_pcr); if(has_pcr)pcr++; if(has_rai)rai++; }
   if(pid==0x101&&start){ astart++; assert(!has_pcr); }
   if(pid==0x102){ hpackets++; if(start){ hstart++; assert(!has_pcr); } }
   if(pid==0x1000){ for(int i=0;i+4<188;i++) if(p[i]==0x06&&p[i+1]==0xE1&&p[i+2]==0x02) pmt_hud++; }
 }
 printf("packets=%zu video_starts=%d pcr=%d rai=%d audio_starts=%d hud_starts=%d hud_packets=%d pmt_hud=%d\n",out.size()/188,vstart,pcr,rai,astart,hstart,hpackets,pmt_hud);
 assert(vstart==5&&pcr==5&&rai==1&&astart==5&&hstart==2&&hpackets>10&&pmt_hud>=1);
 // PCR value of 3rd AU == 92000
 int seen=0;
 for(size_t off=0;off<out.size();off+=188){const uint8_t*p=&out[off];int pid=((p[1]&0x1F)<<8)|p[2];
   if(pid==0x100&&(p[1]&0x40)){ if(++seen==3){ uint64_t base=((uint64_t)p[6]<<25)|((uint64_t)p[7]<<17)|((uint64_t)p[8]<<9)|((uint64_t)p[9]<<1)|(p[10]>>7); printf("pcr3=%llu\n",(unsigned long long)base); assert(base==92000);} }}
 FILE*f=fopen("/tmp/tsmux-test/out.ts","wb"); fwrite(out.data(),1,out.size(),f); fclose(f);
 printf("PASS\n");
}
