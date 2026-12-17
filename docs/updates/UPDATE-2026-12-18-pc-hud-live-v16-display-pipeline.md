# PC HUD 直播 v16：修 v15 卡到無法用（候選，未實機確認）

## 問題原因（實機 log 證實）

使用者 2026-12-18 01:44 回報 v15「卡到無法用」。DUMP log
`cx10-pc-hud-live-20261218-014308.log`：QSV 硬解有出畫面
（首幀 1536x864、首段音訊 PCM 正常），但 `decoder behind:
dropped ~1.18 MB` 每約 5.5 秒一次，55 秒共丟 42.7 MiB，
伴隨 packet corrupt。判讀：v15 的 filter graph 是
`hwdownload,format=nv12,fps=60,format=bgra`，丟幀在下載
之後，120 fps 全部下載 NV12（864p 約 239 MB/s），再轉
864p60 BGRA（管線約 318 MB/s）、HUD 合成、GDI 縮放到
1109x624 視窗。N3450 整體約跑在即時的 93%，佇列填滿就
丟最舊 TS 跳即時邊緣，每次丟棄就是凍結/跳幀。解碼
本身不是瓶頸，顯示端像素管線才是。

## 解法／改了什麼、為什麼

解碼維持原生解析度＋原生幀率，只砍面板顯示不出來的
工作：

1. 丟幀與縮放移到 `hwdownload` 之前。QSV 用
   `vpp_qsv=framerate=<面板Hz>:w=<顯示寬>:h=<顯示高>:format=nv12`
   在 GPU 做幀率轉換＋縮放才下載；D3D11VA/DXVA2 先
   `fps=<面板Hz>` 丟幀（fps filter 可通過硬體幀，v13
   失敗的是 qsv 表面轉 bgra，不是 fps），再下載、縮放、
   轉 BGRA；軟解同樣先丟幀。
2. 下載/轉換/管線/HUD 合成/paint 改用顯示尺寸：來源
   塞進主螢幕、不放大（864p 在使用者 1280x720 螢幕 →
   1280x720，下載 NV12 約 83 MB/s、BGRA 管線約
   221 MB/s，paint 近 1:1 不再每幀 GDI 縮放 864p；
   1920x1080 螢幕上 864p 維持原生 1536x864）。狀態列
   顯示 `NATIVE 1536x864 disp1280x720`，disp 是顯示
   尺寸、不是解碼降級。
3. 狀態列字型快取，不再每幀 paint 重建（Dot v13 指出）。
4. `-filter_threads 4` 讓縮放/轉換用多核。

原生解析度不降、警報預設全關、落後丟 TS 不斷線：
不變。vpp_qsv 若在該驅動不可用，noframe 會走階梯換
D3D11VA，不會卡死在 QSV。

## 驗證

host：build.sh gofmt/vet/test 中英＋Windows 交叉 vet
全過（新增 displaySize 塞螢幕/不放大/狀態列 disp、
三條 HW graph 丟幀在下載前、不得出現
`hwdownload,format=nv12,fps=` 回歸測試）。合成
1536x864@120 intra-refresh HEVC+AAC TS 以新軟解 graph
pipe 餵入，恰好 180 幀 1280x720 BGRA。未實機：N3450
vpp_qsv 是否可用、流暢度/延遲/聲音、dropped 是否消失。

## 測試步驟

1. 眼鏡 r117、天空端 864p120 連線、SYSTEM > USB 直播
   ON 且保持 ON、關其他播放器（單一 viewer）、USB 接 PC。
2. 解壓 DUMP zip 雙擊 `cx10-pc-hud-live-v16.exe`：狀態列
   `NATIVE 1536x864 disp1280x720`、路徑 QSV、fps 約
   60/60、有畫面＋HUD＋聲音，看至少 2 分鐘不卡不跳。
3. 異常截圖狀態列＋log 傳回（`decoders started ...
   display 1280x720`、`decoder behind` 行）；異常退 v15。

---

# PC HUD live viewer v16: fix v15 unusable lag (candidate, not hardware-confirmed)

## Cause (proven by the on-device log)

The user reported v15 "so laggy it is unusable" on
2026-12-18 01:44 Taipei. The DUMP log
`cx10-pc-hud-live-20261218-014308.log` shows QSV HW decode
working (first frame 1536x864, audio PCM flowing) but
`decoder behind: dropped ~1.18 MB` every ~5.5 s, 42.7 MiB
dropped in 55 s with packet-corrupt lines. v15's graph
`hwdownload,format=nv12,fps=60,format=bgra` dropped frames
AFTER downloading all 120 fps as NV12 (~239 MB/s at 864p),
then converted 864p60 to BGRA (~318 MB/s pipe), composited
the HUD and GDI-downscaled to the 1109x624 window. The
N3450 ran at ~93% of realtime; each queue drop was a
freeze/jump. Decode was not the bottleneck; the display
pixel pipeline was.

## Fix / what changed and why

Decode stays native resolution and native rate; only work
the panel cannot show is cut:

1. Frame dropping and scaling move before `hwdownload`.
   QSV uses `vpp_qsv=framerate=<panel Hz>:w=<disp w>:h=<disp h>:format=nv12`
   (GPU framerate conversion + scale, then download);
   D3D11VA/DXVA2/software drop with the fps filter first
   (fps passes hardware frames; v13's failure was qsv
   surface to bgra conversion, not fps), then download,
   scale, convert.
2. Download/convert/pipe/HUD/paint run at display size:
   source fitted into the primary screen, never upscaled
   (864p on the user's 1280x720 screen -> 1280x720,
   ~83 MB/s NV12 download, ~221 MB/s BGRA pipe, paint
   ~1:1; on a 1920x1080 screen 864p stays native). The
   status line shows `NATIVE 1536x864 disp1280x720`;
   disp is display size, not a decode downgrade.
3. Status font cached instead of recreated every paint
   (Dot v13 note). `-filter_threads 4` for scale/convert.

Native resolution, alarms default off, drop-to-live-edge
without reconnect: unchanged. If vpp_qsv is unavailable
on the driver, noframe walks the ladder to D3D11VA.

## Verification

Host: build.sh gofmt/vet/test zh+en and Windows cross-vet
pass (new display-size fit/no-upscale/status-disp tests,
per-path graph tests pinning drop-before-download and
forbidding `hwdownload,format=nv12,fps=`). Synthetic
1536x864@120 intra-refresh HEVC+AAC TS through the new
software graph over a pipe yields exactly 180 frames of
1280x720 BGRA. Not hardware-confirmed: vpp_qsv on the
N3450 driver, smoothness/latency/audio, drops gone.

## Test steps

1. Goggles r117, air unit linked at 864p120, SYSTEM >
   USB Live ON and staying ON, other players closed
   (single viewer), USB to PC.
2. Unzip from DUMP, run `cx10-pc-hud-live-v16.exe`:
   status `NATIVE 1536x864 disp1280x720`, path QSV,
   ~60/60 fps, picture+HUD+sound, watch 2+ minutes.
3. On failure send a status screenshot + log
   (`decoders started ... display 1280x720`,
   `decoder behind` lines); fall back to v15.
