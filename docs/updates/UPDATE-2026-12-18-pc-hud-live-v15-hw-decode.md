# PC HUD live v15: own-program hardware decode (candidate)

## Problem
- v14 relayed the TS over loopback HTTP to an external VLC and overlaid a transparent HUD window. User report 2026-12-18 01:37 Taipei: completely unusable, VLC shows no picture.
- v13 decoded in-process but its QSV graph was bare `-hwaccel qsv` + `fps=60,format=bgra` with no `-hwaccel_output_format` and no `hwdownload`: ffmpeg could not convert qsv surfaces to bgra ("Impossible to convert between the formats"), produced 0 frames, the ladder walked D3D11VA/DXVA2/software, and a decoder behind realtime filled the tee queue and tore the session down (disconnect/reconnect loop, SW ~41 fps).

## Fix (user direction: make a program using hardware decode)
- No external player, no relay, no overlay window: embedded ffmpeg HW-decodes in-process, own window, HUD composited in-process (v13 architecture).
- Each HW path pins `-hwaccel_output_format` (qsv/d3d11/dxva2_vld) and downloads explicitly: `hwdownload,format=nv12,fps=<panelHz>,format=bgra`. NV12 download (864p120 ~239 MB/s) instead of BGRA (~637 MB/s); bgra conversion only at panel rate. Decode stays native resolution/rate.
- GPU path auto-detect (`ffmpeg -hwaccels`), ladder QSV -> D3D11VA -> DXVA2 -> software; a path producing no frames walks to the next.
- Lag never ends the session: tee queue over 1.5 MiB drops oldest TS to 384 KiB low-water and jumps to the live edge (audio queue trimmed too). Only nodata / noframe / frames-stopped watchdog reconnects.
- Native resolution, alarms default OFF, crisp GDI status line (unchanged from v13).

## Verify
- Host: gofmt/vet/test zh+en, Windows cross-vet PASS; new tests pin HW graph per path and enqueue drop-to-live-edge never failing. Synthetic tests are software decode on host; which HW path works on the N3450 is NOT yet hardware-confirmed.
- Test: goggles r117, air linked (864p120 ok), USB Live ON, single viewer, run exe; status should show NATIVE src1536x864, path QSV (or D3D11VA/DXVA2, not SW), picture+HUD+sound, 2 min no reconnect loop. Screenshot status + log on failure.

---

# PC HUD 直播 v15：程式自己硬解（候選版）

## 問題原因
- v14 把 TS 經本機 HTTP 轉送外部 VLC＋透明 HUD 疊窗；使用者 2026-12-18 01:37 回報完全不可用、VLC 無畫面。
- v13 程式內解碼但 QSV graph 錯誤：裸 `-hwaccel qsv`＋`fps=60,format=bgra`，沒指定輸出格式、沒 hwdownload，ffmpeg 無法轉換 qsv 畫面，0 幀，階梯掉到軟解，落後又斷線重連。

## 解法
- 不經外部播放器：內嵌 ffmpeg 程式內硬解、自有視窗、HUD 程式內合成。
- 每條路徑固定 `-hwaccel_output_format` 並明確 `hwdownload,format=nv12,fps=<面板Hz>,format=bgra`；自動偵測 QSV→D3D11VA→DXVA2→軟解，不出畫面自動換下一條。
- 落後丟最舊 TS 跳回即時邊緣，不斷線重連；原生解析度、警報預設全關、狀態列清晰。

## 驗證
- Host 測試全過；N3450 哪條硬解通未實機確認。測試步驟同上英文版。
