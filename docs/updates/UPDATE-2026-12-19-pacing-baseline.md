# CX10 120→60 pacing baseline (bench) / 上屏節奏基線桌測

## Why / 為什麼
864p120 live feels less smooth than replay and 720p60. Dot proposed measuring
arrival/decode/present timing before any pacing change. No firmware, bitrate,
DVR or radio change; independent from Refresh Sync #50 and share70.
864p120 即時不順、回放順。先量到幀/解碼/上屏節奏，不改韌體/碼率/DVR/圖傳，
與 #50、share70 分開。

## Tool / 工具
Existing kestrel `ltrace` records arrival (kCap), decoder put/out, render
submit and kernel vblank flip times. `cx10-pacing-analyze.py TRACE.bin`
reports stage med/p90/p95/p99/max, present-interval distribution, inferred
repeats, late intervals, pts gaps, presented ratio.
既有 ltrace 記錄到幀、解碼、render、vblank；分析器輸出各階段延遲、
上屏間隔分布、推定重複影格、晚到、pts 間隔、上屏比例。

Capture (goggles SSH, if trace dir enabled in running build):
`echo 20 > /tmp/ltrace.req`, wait, copy `/tmp/ltrace.bin` per segment.
If no file appears, the running build was not started with `--trace-dir`;
stop and report — do not flash a candidate just for this.
若無 ltrace.bin 代表現行版未啟用 trace-dir，停下回報，不要為此刷候選版。

## Bench sheet / 桌測表
Fixed: Max BW 20 MHz, strategy/profile unchanged, panel 60 Hz, HUD redraw
10 Hz, recording state identical, USB live/gallery/PC screen OFF, same
horizontal pan scene, props off, start voltage noted.
Segments (20 s trace each): 720p60, 864p60, 864p120; repeat 864p120 once.
Record per segment: mode, video/link Mbps, MCS, block count, subjective
smoothness, trace filename.
固定 20MHz、面板60Hz、HUD 10Hz、錄影狀態一致、USB 功能全關、同橫掃場景、
拆槳、記起始電壓。每段 20 秒：720p60、864p60、864p120，864p120 重複一次。
記模式、碼率、MCS、區塊次數、主觀順暢、trace 檔名。

## Reading / 判讀
- Present intervals mostly 1x frame (16.7 ms), repeats ~0: presentation is
  regular; stutter is judder/arrival/decode, not repeats.
- Many 2x intervals / repeats at 120 but not 60: presentation misses
  vblanks — pacing candidate justified.
- Arrival/decode p95 spikes at 120: load/arrival jitter first; pacing alone
  will not fix. Presented ~50% at 120->60 is expected, not a fault.
- 間隔多為 16.7ms、重複約0：上屏規律，卡頓屬 judder/到幀/解碼。
- 120 出現多個 33ms 間隔而 60 沒有：上屏錯過 vblank，pacing 候選成立。
- 到幀/解碼 p95 尖峰：先處理負荷/抖動。120→60 上屏約50%屬正常。

## Limits / 未驗證
Analyzer validated on synthetic trace only; no hardware trace yet. Repeat
count is inferred from vblank gaps. End-to-end latency needs stopwatch
photo; trace gives goggles-side stages only. Bench only, do not fly an
unverified pacing candidate.
分析器僅合成驗證；重複數由 vblank 間隔推定；端到端延遲需碼錶同框。
僅桌測，未驗候選不實飛。
