# CX10 pacing capture one-click tool / 上屏節奏一鍵擷取工具

## What changed and why / 改了什麼、為什麼
The pacing baseline (`UPDATE-2026-12-19-pacing-baseline.md`, Dot option 3)
shipped only `cx10-pacing-analyze.py` plus manual SSH steps per segment.
That breaks the one-click rule, so this adds `cx10-pacing-capture.exe`
(zh) + `cx10-pacing-capture-en.exe` (English) + `cx10-pacing-capture.zip`
(both exes + bilingual readme), source in `cx10-pacing-capture-pc-src/`
(Go, zh default / `en` build tag like the nobeep probe, only
`golang.org/x/crypto/ssh`, no serial dependency). No firmware, bitrate,
DVR or radio change; independent from Refresh Sync #50 and share70.
基線文件（Dot 選項 3）原本只有分析器加手動 SSH，違反一鍵原則，故新增
中文/英文 exe 與 zip（雙 exe＋雙語 readme），原始碼在
`cx10-pacing-capture-pc-src/`。不改韌體/碼率/DVR/圖傳，與 #50、share70 分開。

## How it works / 運作方式
1. Preflight SSH `root@192.168.3.1` (retry x10), evidence into
   `log.txt`: device-tree model, uptime, `ps`, and a `/proc/*/cmdline`
   scan for kestrel / `--trace-dir` (scan shell's own cmdline filtered).
   Native Ascent `ascent_main.cpp` only calls `ltrace::start(dir)` when
   `--trace-dir` is given, and the launch args do not include it, so
   kestrel running without `--trace-dir` is a first-class stop: evidence
   saved, no req written, nothing restarted or flashed. Only an
   inconclusive scan (incomplete output, or no kestrel process matched)
   falls back to a req probe in `/tmp`, guarded by pre-state size/mtime
   so a stale `ltrace.bin` cannot pass as fresh. A trace dir with
   shell-unsafe characters is refused outright.
2. Segments in order 720p60, 864p60, 864p120, 864p120 repeat. Per
   segment: prompt mode + fixed conditions (Max BW 20 MHz, HUD redraw
   10 Hz, USB live/gallery/PC screen OFF, props off, same pan scene),
   Enter, 3 s countdown, record bin size/mtime, write `20` to
   `DIR/ltrace.req`, wait 20 s capture + up to 15 s for req consumed
   and bin changed, download bin over SSH validating byte count against
   remote stat and 56-byte record alignment (retry 3x; SSH truncation
   is recurrent), save `pacing-<mode>-<n>.bin`, run the embedded
   analyzer into `report.txt`, prompt optional block count + note.
3. Failure branches are visible, Enter/q/r prompts only (no YES/y):
   SSH unreachable (USB interlock checklist), req not consumed (own req
   removed, stop, trace-not-enabled reading), bin unchanged, truncated
   download (partial kept as `*.partial.bin`, analysis marked
   untrustworthy, continue/stop choice), empty trace (link check,
   r = redo segment). Read-only on the device except `ltrace.req`.
4. Output: timestamped `cx10-pacing-capture-YYYYMMDD-HHMMSS/` next to
   the exe with `report.txt`, `log.txt`, `pacing-*.bin`; final summary
   printed and in the report; zip the whole folder and send it back.
   `-analyze TRACE.bin` runs the analyzer offline.
1. Preflight 連 SSH（重試 10 次），證據存 `log.txt`：model、uptime、`ps`、
   `/proc/*/cmdline` 掃 kestrel/`--trace-dir`（濾掉掃描 shell 自己）。
   Native Ascent 的 `ascent_main.cpp` 只有給 `--trace-dir` 才啟用 ltrace，
   現行啟動參數沒有它，所以 kestrel 在跑但無 `--trace-dir` 是第一級停止
   條件：存證據、不寫 req、不重啟、不刷機。只有掃描無法確認時才退到
   `/tmp` req 探測，並用擷取前 size/mtime 防舊檔冒充新擷取。trace 目錄
   含 shell 不安全字元直接拒絕。
2. 依序 720p60、864p60、864p120、864p120 重複。每段提示模式＋固定條件
   （20MHz、HUD 10Hz、USB 功能全 OFF、拆槳、同橫掃場景），Enter、倒數
   3 秒、記 bin 狀態、寫 `20` 到 `DIR/ltrace.req`、等 20 秒擷取＋最多
   15 秒等 req 被吃掉且 bin 更新、SSH 下載並以遠端 stat＋56-byte 對齊
   驗證完整性（重試 3 次），存 `pacing-<mode>-<n>.bin`，內建分析寫入
   `report.txt`，再問區塊次數＋主觀備註（可跳過）。
3. 失敗分支都看得見，只用 Enter/q/r（無 YES/y）：SSH 連不上（USB 互鎖
   檢查表）、req 沒被吃掉（移除自己的 req 並停下）、bin 未更新、下載截斷
   （保留 `*.partial.bin`、分析標不可信、選繼續/停止）、空 trace（查連線、
   r 重做本段）。裝置上唯讀，唯一寫入是 `ltrace.req`。
4. 輸出在 exe 旁時間戳資料夾（`report.txt`/`log.txt`/`pacing-*.bin`），
   彙總印出並寫入 report；整個資料夾壓縮傳回。`-analyze` 可離線分析。

## User steps / 使用者步驟
Props off, air unit linked with picture, USB to PC, SYSTEM > USB live /
USB gallery / PC screen OFF, Max BW 20 MHz, HUD redraw 10 Hz, note start
voltage. Double-click `cx10-pacing-capture.exe`, follow the prompts
(set mode, Enter, keep the same pan for 20 s, optional note per segment).
Send back the whole timestamped folder zipped, with start voltage and
any video/link Mbps + MCS seen.
拆槳、天空端有畫面、USB 連 PC、USB 直播/相簿/PC 螢幕 OFF、Max BW
20MHz、HUD 重繪 10Hz、記起始電壓。雙擊中文 exe 照提示做（切模式、
Enter、同樣橫掃 20 秒、每段可打備註）。整個時間戳資料夾壓縮傳回，
附起始電壓與看到的碼率/MCS。

## Verification / 驗證
Host only, candidate, not hardware-confirmed. `build.sh` passes:
gofmt clean, `go vet` + `go test` on both zh and `en` tags, Windows
amd64 builds, zip packed. Tests: synthetic 120 fps trace (flips every
16.67 ms, repeats 0, presented 50.0%), 33.3 ms gap case (repeats 1,
late 1), empty trace, cmdline scan parse (trace-dir present/absent/
`=DIR` form/scan-shell self-match/truncated scan), trace-dir safety,
download size validation, bin-state parse + stale guard. Embedded
analyzer output is byte-identical to `cx10-pacing-analyze.py` on the
synthetic 120 trace and on a jittered trace with holds/halves/drops.
僅主機驗證，候選未實機確認。`build.sh` 通過：gofmt 乾淨、雙 tag
vet/test、Windows amd64 建置、zip 打包。測試含合成 120fps（間隔
16.67ms、重複 0、上屏 50.0%）、33.3ms 間隔（重複 1、late 1）、空 trace、
cmdline 解析（有/無 trace-dir、`=` 形式、掃描 shell 自我命中、截斷掃描）、
目錄安全、下載大小驗證、bin 狀態與舊檔防護。內建分析器與 Python 版在
兩組合成 trace 上輸出逐字相同。

SHA256 / sizes:
- `cx10-pacing-capture.exe` 4,340,736 B
  `9b8c1e49890b24601b767d057c3f9dfe3911469df48862aa738fb16f9c28bd66`
- `cx10-pacing-capture-en.exe` 4,340,736 B
  `430cd04bf6e67bbf055a3f94cce495abcac86298b65c5db725ddca97b736ecc4`
- `cx10-pacing-capture.zip` 3,673,592 B (zh exe + en exe + readme)
  `bfe102024d71032f0edad8ef6a99b68a82a203d6c84c5d55b04d119f4dd09002`

## Limits / blind spots / 未驗證與盲點
- First run will most likely stop at preflight: r117-class builds are
  probably not started with `--trace-dir`, so the run produces only the
  evidence log. That is intended; the next step is a user decision on a
  trace-enabled candidate build (init-script arg), not something this
  tool does or should do silently.
- cmdline scan reliability is unproven on device: process name/argv
  shape assumed from source; if kestrel runs under another name with
  trace enabled elsewhere, the fallback `/tmp` probe may miss it and
  stop as not-enabled. The evidence log is what discriminates.
- `stat -c %Y` mtime and `ps w` assumed on the device userland; mtime
  failure degrades to size-only change detection (logged), which can
  false-negative if two captures produce identical sizes within the
  same second - segments are minutes apart, so risk is low.
- Repeat count inferred from vblank gaps; presented ~50% at 120->60 is
  expected. End-to-end latency still needs a stopwatch photo. Bench
  only; do not fly an unverified pacing candidate.
- 第一次跑很可能停在 preflight：r117 類版本大概沒以 `--trace-dir` 啟動，
  只會產出證據 log。這是預期結果；下一步是否做啟用 trace 的候選版由
  使用者決定，工具不會自行處理。
- cmdline 掃描在實機的可靠度未驗證：程序名/argv 形狀依原始碼假設；若
  kestrel 換名執行且 trace 在別的目錄，`/tmp` 探測可能漏掉並判未啟用。
  靠證據 log 判讀。
- `stat -c %Y`/`ps w` 依裝置 userland 假設；mtime 失敗退化為只比 size
  （有記錄），同秒同大小可能誤判未更新——段與段間隔數分鐘，風險低。
- 重複數由 vblank 間隔推定；120→60 上屏約 50% 正常。端到端延遲仍需
  碼錶同框。僅桌測，未驗候選不實飛。
