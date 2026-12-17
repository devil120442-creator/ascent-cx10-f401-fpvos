# 斷電仍錄影與連不上圖傳是否相關（程式碼查核 + 監看 v2，未實機）

## 回報

使用者 2026-12-17 r89 室外：有幾次連不上圖傳，天空端反覆重開
兩三次才連上；有時候飛機斷電了眼鏡仍顯示錄影。先查兩者
是否相關，不先改行為。

## 查核結果（r90 runtime 源碼，host 查核）

### 斷電仍錄影：設計如此，不是卡死

- Record on Arm（`ui/record_on_arm.hpp`）：錄影只在收到 disarm
  後 3 秒停止；鏈路安靜（arm = -1，飛控 2 秒無訊息）明確
  「stops nothing」，理由是墜機時要續錄。飛機斷電不會送
  disarm，所以自動錄影會一直開著、HUD 一直顯示 REC，
  直到手動停或卡滿。手動 REC 同樣沒有鏈路消失自動停。
- 例外假說（未證實）：若斷電前已 disarm、錄影本來沒開，
  斷電 brownout 送假 armed 會觸發 Record on Arm 新開錄影
  （r59 曾修過同型問題，Rebase 後上游版無該 guard），之後
  arm 安靜永不停。分辨法：log 有沒有 `dvr: armed - recording`
  且時間在斷電之後、之前有沒有 `disarmed 3 s ... stopped`。

### 與連不上：程式碼上錄影不擋連線

- peer 搜尋/輪替（`try_next_peer`）、link state 處理、handshake
  重送（video silent check）都不看錄影狀態；錄影 sink 只是
  多一個 video sink。沒影像時錄影不佔 radio pool（r87 的
  pool 壓力只在有幀進來時）。
- 所以「錄影開著 → 連不上」在程式碼上沒有直接路徑。兩者
  更像同一個時序的兩面：電池更換/天空端重開期間鏈路消失
  （錄影照設計不停），天空端回來要走 peer 搜尋 + handshake，
  配對清單多台時輪替更久；反覆重開天空端每次都重置它的
  開機與搜尋時序，反而可能更慢。未證實，需 log 對照：
  link state 變化時間、peer 輪替、錄影檔是否增長。

## 監看工具 v2

`cx10-nolink-watch-v2.exe`（中文）/ `-v2-en.exe`（English
version）：v1 全部欄位外，加錄影檔（名稱/大小）、kestrel
開著的 mp4 fd 數、`dvr:` log 尾段、rec_on_arm 設定。
判讀新增三類：錄影檔還在變大但無 link up（仍有幀進來）、
錄影開著沒變大也無 link up（符合設計，不證明擋連線）、
錄影開著且期間 link up（兩者可並存）。

- `cx10-nolink-watch-v2.exe` SHA-256 `db79fb2ed62e8f7a793241458050ae10fde7af6d1fc0ad798b998bb497e064b8`
- `cx10-nolink-watch-v2-en.exe`（English version）SHA-256 `d615ffa2734a6d887dd6cb20a0ea33427af05fef25055aa442e2232bb083e782`
- host：go vet/test 中英 PASS（含錄影判讀新測試）。未實機。

## 測試步驟（一次分清）

1. 眼鏡 USB 連 PC，雙擊 v2（監看 3 分鐘）。
2. 期間依序做：天空端開機連上 → arm 錄影（或手動 REC）→
   飛機斷電（拔電池）等 20 秒看 REC 是否還在 → 換電池開機，
   不要反覆重開，等它自己連（記秒數）。
3. log 傳回，註明 REC 是自動還是手動、斷電前是否已 disarm。
   判讀：檔沒變大 + dvr log 無新 armed = 設計續錄；
   斷電後才 armed = brownout 假觸發；link state 有回來但
   無畫面 = handshake/搜尋問題，與錄影分開修。

行為要不要改（例如鏈路消失 N 秒自動停錄影）等 log 回來
再決定；注意飛行中 link loss 續錄是刻意的墜機保護，
不能直接拿掉。

---

# Still recording after power-off vs no-link: related? (code check + watch v2, not on hardware)

## Report

User, 2026-12-17, r89 outdoors: sometimes no link to the air
unit until it was rebooted two or three times; sometimes the
aircraft is powered off yet the goggles still show recording.
Check whether the two are related before changing behaviour.

## Findings (r90 runtime source, host check)

### Still recording: by design, not a hang

- Record on Arm (`ui/record_on_arm.hpp`) stops only 3 s after a
  disarm word; a quiet link (arm = -1, no FC word for 2 s)
  explicitly stops nothing, so a crash keeps recording.
  Power-off sends no disarm, so auto recording stays open and
  REC stays on the HUD until stopped manually or the card
  fills. Manual REC likewise has no link-loss auto-stop.
- Unproven alternative: if already disarmed with no recording
  before power-off, a brownout false-armed word can start
  Record on Arm (r59 fixed this shape pre-Rebase; the upstream
  version has no such guard), then quiet arm never stops it.
  Tell apart by the log: `dvr: armed - recording` after the
  power-off, with or without a prior `disarmed 3 s` stop line.

### Relation to no-link: recording does not gate linking in code

- Peer search/rotation (`try_next_peer`), link-state handling
  and handshake resend (video-silent check) never look at
  recording state; the recording sink is just another video
  sink. With no frames it holds no radio pool (r87 pool
  pressure needs frames arriving).
- So "recording open, therefore no link" has no direct code
  path. Both look like two sides of one sequence: link gone
  during a battery swap / air-unit reboot (recording stays by
  design), then peer search + handshake on return, slower with
  many paired units; rebooting the air unit repeatedly resets
  its boot/search timing and can make it slower. Unproven
  without a log: link-state times, peer rotation, whether the
  recording file grows.

## Watch tool v2

`cx10-nolink-watch-v2.exe` (Chinese) / `-v2-en.exe` (English
version): everything v1 sampled, plus recording file
name/size, open mp4 fd count of kestrel, `dvr:` log tail and
the rec_on_arm setting. Three new verdicts: file growing with
no link-up (frames still arriving), open but not growing with
no link-up (matches design, does not prove blocking), open
with a link-up meanwhile (they coexist).

- `cx10-nolink-watch-v2.exe` SHA-256 `db79fb2ed62e8f7a793241458050ae10fde7af6d1fc0ad798b998bb497e064b8`
- `cx10-nolink-watch-v2-en.exe` (English version) SHA-256 `d615ffa2734a6d887dd6cb20a0ea33427af05fef25055aa442e2232bb083e782`
- Host: go vet/test pass zh/en (incl. new recording verdict
  tests). Not on hardware yet.

## Test steps (settle it in one run)

1. Goggles USB to PC, double-click v2 (3-minute watch).
2. In order: air unit on and linked, arm to record (or manual
   REC), power the aircraft off (pull the battery), wait 20 s
   and note whether REC stays, then fresh battery on and let
   it link by itself without rebooting it again (time it).
3. Send the log back; say whether REC was auto or manual and
   whether it was already disarmed before power-off. Reading:
   file not growing + no new armed line = designed keep-
   recording; armed only after power-off = brownout false
   trigger; link state returns but no picture = handshake /
   search issue, fixed separately from recording.

Whether behaviour should change (e.g. auto-stop after N s of
no link) waits for that log; in-flight link-loss recording is
deliberate crash protection and must not simply be removed.
