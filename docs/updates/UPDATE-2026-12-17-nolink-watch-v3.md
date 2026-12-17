# 連不上/斷電仍錄影監看 v3（2026-12-17，依 Dot 建議修判讀）

候選，未實機確認。唯讀工具，不寫入眼鏡、不動韌體或既有設定；v2 不要再用，判讀有三個漏洞。

## 原因（Dot 核對 v2 `f9dac09e` 指出）

1. 只比較連續兩次 SSH 成功樣本、輸出不含 boot ID：重開期間 SSH 斷掉，恢復後 boot ID 已變也會漏判，只報 USB/SSH 中斷。
2. 錄影大小拿各時間點「最新 MP4」跟第一次比，未核對同名檔：換檔可誤判持續寫入；寫入緩衝也不等於當下有新影格。
3. 把整段期間任一錄影開啟與任一連線訊息當共存：反覆讀 log 尾端可能撈到舊連線事件，摘要不能證明當次重連或錄影因果。

## v3 解法

- 保留最近一次成功樣本跨 SSH 失敗比較：成功→SSH 失敗→不同 boot ID 恢復，仍判整機重開，SSH 中斷另列一行（不再互斥二選一）；每行樣本與事件時間軸都印 boot ID（前 8 碼）與 boot 變化。
- 錄影變大只認同一個檔名連續變大；換檔名另列判讀，不算變大。措辭明示變大只是寫入落盤，不證明當下有新影格。
- link/dvr log 只算監看開始後新出現的行：第一筆樣本的尾端是基準，舊事件不算新 link up、不算新 armed。錄影與連線共存只認新 link up 落在錄影開啟時段內；新 armed 只確認被觸發，不單靠它判欠壓/brownout。
- 新增事件時間軸（SSH 中斷/恢復、boot 變化、kestrel 重啟、錄影開/關/換檔、新 link/dvr 行，皆帶時刻），對照使用者記的實際拔電時刻；用法要求註明拔電時刻、手動 REC 或自動、斷電前是否已 disarm。先手動 REC 拆槳桌測隔離一般續錄，自動觸發分開看。
- 「穩定連不上」改明示排除法判讀，未直接量到圖傳全程未連。

## 檔案

- `cx10-nolink-watch-v3.exe` SHA-256 `ff98b85b64051d0457cf17a86c330535c03bc3582b3710db30fac38ef36b0b19`
- `cx10-nolink-watch-v3-en.exe`（English version）SHA-256 `ccdb950a4b70cb7e34e39995d4476dec1a27c37aa87b544342e54e187baef1cb`
- 原始碼 `upstream-integration/cx10-nolink-watch-v3-pc-src/`（公開庫 `tools/cx10-nolink-watch-v3-pc-src/`，exe 未附比照慣例）

## 驗證（host）

go vet/test 中英 PASS，新增案例：成功→SSH 失敗→不同 boot ID 判重開且 SSH 中斷分列、換到較大新檔不算變大、基準舊 link up/armed 行不算新事件、新 link up 在錄影開啟時段內才算共存。未實機：實際 log 判讀。

## 使用步驟

1. 眼鏡開機 USB 連 PC（現有版本即可，先別刷 r90 混變數），天空端拆槳桌測。
2. 雙擊 v3 監看 3 分鐘：連上→手動 REC→飛機斷電拔電池，記下拔電時刻，等 20 秒看 REC→換電池開機，不要反覆重開，等它自己連並記秒數。
3. log 傳回，註明拔電時刻、手動/自動錄影、斷電前是否已 disarm、畫面現象。

---

# No-link / still-recording watch v3 (2026-12-17, verdict fixes per Dot)

Candidate, not hardware-confirmed. Read-only; writes nothing to the goggles and changes no firmware or settings. Do not use v2; its verdict had three holes.

## Cause (Dot's check of v2 `f9dac09e`)

1. Only consecutive SSH-success samples were compared and boot ID was not printed: a reboot during an SSH gap was missed and reported as USB/SSH loss only.
2. Recording size compared the newest MP4 at each point against the first, without checking it was the same file: a file switch could fake continued writing, and write buffering is not proof of new frames.
3. Any rec-open and any link message in the whole window counted as coexistence: re-reading the log tail can surface old link events, so the summary could not prove that relink or any recording causality.

## v3 fixes

- The last successful sample is kept across SSH failures: success -> SSH fail -> different boot ID still verdicts a whole-goggles reboot, with the SSH loss as its own line (no longer either/or); sample lines and the event timeline print the boot ID (first 8 chars) and boot transitions.
- Growth counts only within the same filename; a name switch gets its own verdict line and is not growth. Wording states growth is flushed writes, not proof of new frames at that instant.
- Link/dvr log lines count only when newly seen after the watch starts: the first sample's tail is the baseline, so old lines are not a new link-up or a new armed trigger. Recording/link coexistence requires the new link-up inside a rec-open window; a new armed line only confirms a trigger, not a brownout.
- New timestamped event timeline (SSH loss/recovery, boot change, kestrel restart, rec open/close/switch, new link/dvr lines) to align against the user's noted power-off time; usage asks for power-off time, manual vs auto recording, and whether disarmed before power-off. Bench-test manual REC with props off first to isolate the plain keep-recording path; auto-trigger separately.
- The stable-no-link verdict now says it is by exclusion; the radio was not directly measured as never linked.

## Files

- `cx10-nolink-watch-v3.exe` SHA-256 `ff98b85b64051d0457cf17a86c330535c03bc3582b3710db30fac38ef36b0b19`
- `cx10-nolink-watch-v3-en.exe` (English version) SHA-256 `ccdb950a4b70cb7e34e39995d4476dec1a27c37aa87b544342e54e187baef1cb`
- Source `upstream-integration/cx10-nolink-watch-v3-pc-src/` (public repo `tools/cx10-nolink-watch-v3-pc-src/`, exe not attached per convention)

## Verification (host)

go vet/test zh/en PASS, new cases: success -> SSH fail -> different boot ID verdicts reboot with SSH loss separate; switching to a bigger new file is not growth; baseline old link-up/armed lines are not new events; coexistence only for a new link-up inside a rec-open window. Not hardware-confirmed: real log verdict.

## Steps

1. Goggles on, USB to PC (current build is fine; do not flash r90 first and mix variables), air unit bench test with props off.
2. Double-click v3 for 3 minutes: link up -> manual REC -> power off / pull the battery, note the power-off time, wait 20 s watching REC -> fresh battery on, do not repeatedly power-cycle, let it link by itself and time it.
3. Send the log back with power-off time, manual/auto recording, disarmed-before-power-off or not, and what the picture did.
