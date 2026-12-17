# Android v15 平板錄影（2026-12-17）

使用者要求：安卓新增錄影功能。v14 以前平板只能看直播，
要留檔只能靠眼鏡錄影或 PC。

## 改了什麼、為什麼改

1. **控制列新增「● 錄影」按鈕，錄成 MP4 存 Movies/CX10。**
   點左上膠囊開控制列，按錄影待命、按 ■ 停止存檔，
   檔名 `CX10_yyyyMMdd_HHmmss.mp4`，出現在系統相簿的
   Movies/CX10。錄影中膠囊顯示 `●REC m:ss`、按鈕顯示
   計時，除錯面板有錄影狀態/秒數/大小。為什麼存相簿：
   觀眾平板錄完就能直接分享，不用再接電腦撈檔。
2. **不重新編碼，直接封裝收到的 H.265 + AAC。**
   眼鏡送來的 access unit 與 AAC 幀原樣進 MediaMuxer，
   平板只做檔案 I/O，不燒 HUD（同眼鏡規則：FPV 原畫面，
   HUD 是即時 overlay；要 HUD 合成走眼鏡錄影 + PC 工具）。
   為什麼：Pad 5 解碼已接近上限（v11/v12 佇列溢位史），
   再加編碼器必拖垮直播；封裝幾乎零負載，畫質與串流
   完全相同、全幀率（直播 render 捨幀不影響錄影檔，
   錄影在捨層/丟幀邏輯之前就拿到每一幀）。
3. **時間軸規則（RecordTimeline，host 測試）。**
   只從 keyframe 開始錄（MP4 開頭可解碼）；TS PTS 以
   第一個 keyframe 為 0 重新對齊，音訊保留相對偏移
   （音訊 PTS 改由 TS audio PES 取得，不再猜）；每軌
   時間戳強制單調（MediaMuxer 不接受倒退，微小抖動
   往後推 1µs 不整段失敗）。寬高直接解析 SPS，不等
   解碼器回報格式，避免錯過第一個 keyframe 後等一整個
   長 GOP。
4. **音軌等待上限 2 秒。** 按錄影時若還沒收到麥克風
   AAC，先等最多 2 秒讓音軌進 MP4；等不到就錄無聲
   （Lite 無麥克風不能讓錄影永遠待命），狀態列明示
   「含聲音/無聲」。錄影中音訊格式才出現/變更會分段
   新檔，不寫壞時間軸。
5. **斷線/重連/模式變更自動分段。** PTS 倒退超過 1 秒
   （重連、拔插、epoch 重置）或參數集/解析度變更時，
   目前檔案先存好、下一 keyframe 開新檔續錄
   （`_2`、`_3`…），錄影保持待命不用重按。
6. **直播優先，錄影失敗可見。** 寫檔在獨立 writer
   執行緒、佇列上限 16MB；儲存跟不上就停錄影並在
   狀態列說原因，絕不卡解碼執行緒拖垮直播（v11/v12
   教訓）。存檔失敗/無樣本會刪掉半成品並明示，不留
   壞檔在相簿。切到背景（surface 銷毀）自動存檔收尾，
   避免程序被殺留下損壞 MP4。Android 10+ 走 MediaStore
   免儲存權限；舊版存 app 外部 Movies/CX10 並掃描進相簿。

## 檔案與狀態

- Android v15 APK：`cx10-usb-stream-android-v15.apk`，
  291,519 bytes，versionCode 15，SHA-256
  `8d2046dd22956cb6169be13fcc7479312d51c82a7ef692e5f063815ed442c556`。
  Android 檔直接交付，不放 DUMP。
- 眼鏡韌體不用更新：錄影用既有 `/stream.ts`（聲音需
  r83+ 與 Lite+ 麥克風；裸 `/stream.h265` 舊韌體錄無聲）。

## 驗證

Host 測試全過：新增 `RecordTimelineTest`（16 項：
keyframe 起錄、PTS rebase、音訊偏移/鉗制、單調 nudging、
重啟偵測、分段 rebase）與 `HevcSpsTest`（8 項：
864p/1080p/720p、conformance crop、壞 SPS 拒絕）；
既有 AnnexB/NCM/TS 音訊/捨層/HUD 封包測試照常全過；
APK 簽名驗證通過，badging versionCode 15。
未實機確認：Pad 5 錄影開始/停止、MP4 在相簿播放與
影音同步、長時間錄影直播是否退步、重連分段、儲存
空間不足行為。MediaMuxer 吃 Annex-B HEVC 樣本為 AOSP
行為，Pad 5 上若拒絕，狀態列會顯示「錄影失敗」原因，
請截圖回報，退 v14。

## 測試步驟

1. Pad 5 安裝 v15（覆蓋 v14）。眼鏡 USB 直播 ON、
   天空端連線有畫面（Lite+ 麥克風），USB-C 直連開 app，
   先確認影音/HUD 同 v14。
2. 點左上膠囊開控制列，按「● 錄影」：膠囊應變
   `●REC 0:00` 計時、狀態「錄影中 …（含聲音）」；
   若顯示待命，等下一個 keyframe（畫面模式切換或
   重連會觸發）。
3. 錄至少 1 分鐘（說話/敲擊對同步、做技巧），期間
   直播畫面不應變卡、佇列/session 不應退步；按 ■
   停止，狀態應顯示「錄影已存 Movies/CX10/…」。
4. 開系統相簿 Movies/CX10 播放：畫面全幀率、聲音
   同步、無 HUD（預期）；分享/複製到 PC 用 VLC 再看一次。
5. 錄影中拔插 USB 或關開 USB 直播：應自動分段存檔
   並在重連後續錄新檔，不用重按錄影。
6. 異常退 v14，截圖狀態列（含錄影行）回報。

---

# Android v15 tablet recording (2026-12-17)

User request: add recording to the Android app. Before v15
the tablet could only watch; keeping a file meant goggles
recording or a PC.

## What changed and why

1. **REC button in the control bar, MP4 to Movies/CX10.**
   Tap the status pill, tap record to arm, tap stop to save;
   files are `CX10_yyyyMMdd_HHmmss.mp4` in the system
   gallery under Movies/CX10. While recording the pill shows
   `●REC m:ss`, the button shows elapsed time, and the debug
   panel shows recording state/seconds/size. Gallery storage
   means a spectator can share the clip right away.
2. **No re-encode: mux the received H.265 + AAC as-is.**
   Access units and AAC frames go straight into MediaMuxer;
   the tablet only does file I/O and HUD is not burned in
   (same rule as the goggles: raw FPV picture, HUD stays a
   live overlay; HUD composition remains goggles recording
   plus the PC tool). Why: Pad 5 decode is already near its
   limit (v11/v12 queue-overflow history), an encoder would
   sink the live view; muxing is near-zero load, quality is
   identical to the stream, and the file keeps full frame
   rate because recording taps every AU before temporal
   shedding / decoder-busy drops.
3. **Timeline rules (RecordTimeline, host-tested).**
   Recording starts only at a keyframe (decodable MP4 head);
   TS PTS is rebased to that keyframe, audio keeps its
   offset (audio PTS now comes from the TS audio PES instead
   of guessing); per-track timestamps are forced monotonic
   (MediaMuxer rejects going backwards; small jitter nudges
   1 us instead of failing the segment). Width/height come
   from parsing the SPS, not from waiting for decoder output
   format, so the first keyframe is not missed into a long
   GOP wait.
4. **Audio track wait capped at 2 s.** If no microphone AAC
   has arrived when recording arms, wait up to 2 s so the
   MP4 gets sound; then record video-only (a Lite has no
   microphone and must not block recording forever), stated
   in the status line. Audio appearing/changing mid-segment
   rolls to a new file instead of corrupting the timeline.
5. **Reconnect/mode change rolls segments.** PTS jumping
   back over 1 s (reconnect, replug, epoch reset) or a
   parameter-set/resolution change finalizes the current
   file and starts a new segment (`_2`, `_3`, ...) at the
   next keyframe, recording staying armed.
6. **Live view wins; failures are visible.** Writing runs on
   its own thread with a 16 MB queue cap; if storage falls
   behind, recording stops with the reason in the status
   line and never stalls the decoder thread (v11/v12
   lesson). Failed/empty saves delete the partial file and
   say so. Backgrounding finalizes the file instead of
   risking a corrupt MP4. Android 10+ uses MediaStore (no
   storage permission); older versions use the app external
   Movies/CX10 folder plus a media scan.

## Files and status

- Android v15 APK: `cx10-usb-stream-android-v15.apk`,
  291,519 bytes, versionCode 15, SHA-256
  `8d2046dd22956cb6169be13fcc7479312d51c82a7ef692e5f063815ed442c556`.
  Android files are delivered directly, not via DUMP.
- No goggles firmware change: recording uses the existing
  `/stream.ts` (sound needs r83+ and a Lite+ microphone;
  raw `/stream.h265` from old firmware records video-only).

## Verification

All host tests pass: new `RecordTimelineTest` (16 checks:
keyframe start, PTS rebase, audio offset/clamp, monotonic
nudging, restart detection, segment rebase) and
`HevcSpsTest` (8 checks: 864p/1080p/720p, conformance crop,
bad SPS rejected); existing AnnexB/NCM/TS-audio/shedding/
HUD-packet tests still pass; APK signature verified,
badging versionCode 15. Not hardware-confirmed: Pad 5
record start/stop, MP4 gallery playback and A/V sync,
long-recording live-view regression, reconnect segment
rollover, low-storage behaviour. MediaMuxer accepting
Annex-B HEVC samples is AOSP behaviour; if the Pad 5
rejects it the status line shows the recording failure
reason, screenshot it and fall back to v14.

## Test steps

1. Install v15 on the Pad 5 over v14. Goggles USB live ON,
   air unit linked with picture (Lite+ microphone), USB-C
   direct, open the app, confirm video/audio/HUD as v14.
2. Tap the pill for the control bar, tap record: the pill
   should show `●REC 0:00` counting and status recording
   with sound; if it stays armed, it is waiting for the
   next keyframe (a mode switch or reconnect triggers one).
3. Record at least 1 minute (talk/tap for sync, do tricks);
   live picture must not get laggier and queue/session must
   not regress; tap stop, status should say the file was
   saved to Movies/CX10.
4. Play it from the gallery Movies/CX10: full frame rate,
   synced sound, no HUD (expected); share/copy to a PC and
   check in VLC too.
5. While recording, replug USB or toggle USB live: it
   should finalize a segment and keep recording into a new
   file after reconnect without pressing record again.
6. On trouble fall back to v14 and screenshot the status
   line including the recording row.
