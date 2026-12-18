CX10 120->60 pacing one-click capture / 上屏節奏一鍵擷取
(candidate, host-tested only, not hardware-confirmed / 候選，僅主機測試，未實機確認)

Files / 檔案
- cx10-pacing-capture.exe     Chinese version / 中文版（自己用這個）
- cx10-pacing-capture-en.exe  English version / 英文版（給 GitHub 其他人）

Why / 為什麼
864p120 live feels less smooth than replay and 720p60. Before any pacing
change, measure arrival/decode/present timing (Dot option 3 baseline).
This tool replaces manual SSH per segment: it guides 4 segments, triggers
kestrel ltrace, downloads each trace with completeness validation, and
analyzes it on the spot.
864p120 即時不順、回放順。改 pacing 前先量到幀/解碼/上屏節奏（Dot 選項 3
基線）。本工具免手動 SSH：引導 4 段、觸發 ltrace、下載並驗證完整性、
當場分析。

IMPORTANT first-run expectation / 第一次跑的重要預期
ltrace only runs if kestrel-gnd was started with --trace-dir DIR. The
current r117-class build likely was NOT, so the first run will probably
stop after preflight with an evidence log (model/ps/cmdline) and capture
nothing. That is the intended stop condition, not a failure: send the
folder back, then decide whether to build a trace-enabled candidate.
The tool never restarts the app, flashes, or changes settings; the only
device write is DIR/ltrace.req, removed again if not consumed.
ltrace 只有 kestrel-gnd 以 --trace-dir DIR 啟動才會跑。現行 r117 類版本
很可能沒啟用，所以第一次跑大概會在 preflight 後停下、只存證據 log
（model/ps/cmdline）、抓不到 trace。那是預期停止條件，不是故障：把資料夾
傳回，再決定是否做啟用 trace 的候選版。工具不重啟 app、不刷機、不改設定；
唯一寫入是 DIR/ltrace.req，沒被吃掉會移除。

Steps / 步驟
1. Goggles on, air unit linked with picture, USB cable to PC. Props off.
   眼鏡開機、天空端有畫面、USB 連 PC、拆槳。
2. SYSTEM > USB live / USB gallery / PC screen all OFF (interlock pauses
   USB networking; SSH 192.168.3.1 would not connect).
   SYSTEM 內 USB 直播/USB 相簿/PC 螢幕全 OFF（互鎖停 USB 網路，SSH 連不上）。
3. Fixed conditions, unchanged throughout: Max BW 20 MHz, HUD redraw
   10 Hz, same recording state, same horizontal pan scene. Note start
   voltage and report it with the results.
   固定條件全程不變：Max BW 20MHz、HUD 重繪 10Hz、錄影狀態一致、同一
   橫掃場景。記起始電壓，連同結果回報。
4. Double-click the exe. It connects SSH, captures evidence, checks
   --trace-dir, then guides: 720p60, 864p60, 864p120, 864p120 repeat.
   Per segment: set the mode, confirm conditions, press Enter, 3 s
   countdown, then 20 s capture - keep the same pan motion, do not
   switch modes or open menus. After each segment you may type block
   count + subjective feel (Enter to skip). q + Enter stops anytime.
   雙擊 exe。工具連 SSH、存證據、查 --trace-dir，然後依序引導 720p60、
   864p60、864p120、864p120 重複。每段切模式、確認條件、按 Enter、
   倒數 3 秒、擷取 20 秒，期間保持同樣橫掃、不要切模式/開選單。每段後
   可打區塊次數+主觀感受（Enter 跳過）。q+Enter 隨時結束。
5. Results land in a timestamped cx10-pacing-capture-YYYYMMDD-HHMMSS
   folder next to the exe: report.txt (analysis + notes), log.txt
   (evidence), pacing-<mode>-<n>.bin per segment. Zip the whole folder
   and send it back, with start voltage, video/link Mbps and MCS if seen.
   結果在 exe 旁的時間戳資料夾：report.txt（分析+備註）、log.txt（證據）、
   每段 pacing-<mode>-<n>.bin。整個資料夾壓縮傳回，附起始電壓與看到的
   碼率/MCS。

Reading / 判讀
- Present intervals mostly 16.7 ms, repeats ~0: presentation regular;
  stutter is judder/arrival/decode, not repeats.
- Many 33 ms intervals / repeats at 120 but not 60: presentation misses
  vblanks - pacing candidate justified.
- Arrival/decode p95 spikes at 120: load/arrival jitter first.
  Presented ~50% at 120->60 is expected, not a fault.
- 間隔多為 16.7ms、重複約0：上屏規律，卡頓屬 judder/到幀/解碼。
- 120 多個 33ms 間隔而 60 沒有：上屏錯過 vblank，pacing 候選成立。
- 到幀/解碼 p95 尖峰：先處理負荷/抖動。120->60 上屏約50%屬正常。

Failure branches / 失敗分支
- SSH unreachable: check power/boot wait, USB cable, USB features OFF.
- No --trace-dir in cmdline: stop with evidence (see above).
- req not consumed / bin unchanged: trace not enabled; req removed, stop.
- Download incomplete after 3 tries (known SSH truncation): partial file
  kept as *.partial.bin, analysis marked untrustworthy, Enter/q choice.
- Empty trace: air unit not linked / no picture; r redoes the segment.
- SSH 連不上：查供電/開機等待、USB 線、USB 功能全 OFF。
- cmdline 無 --trace-dir：存證據停下（見上）。
- req 沒被吃掉/bin 未更新：trace 未啟用；移除 req 停下。
- 下載 3 次仍不完整（已知 SSH 截斷）：保留 *.partial.bin，分析標不可信。
- 空 trace：天空端未連線/無畫面；r 重做本段。

Offline analyze / 離線分析
cx10-pacing-capture.exe -analyze TRACE.bin   (same numbers as
cx10-pacing-analyze.py; panel 60 Hz default, -panel-hz to change)

Limits / 限制
Analyzer validated on synthetic traces only; no hardware trace yet.
Repeat count is inferred from vblank gaps. End-to-end latency needs a
stopwatch photo; trace gives goggles-side stages only. Bench only.
分析器僅合成驗證；尚無實機 trace。重複數由 vblank 間隔推定；端到端延遲
需碼錶同框；僅桌測。
