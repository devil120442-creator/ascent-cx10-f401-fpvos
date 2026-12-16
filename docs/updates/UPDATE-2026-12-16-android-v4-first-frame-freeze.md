# Android 直播 app v4：修 v3 卡第一幀（聲音正常）

2026-12-16 使用者實機回報：Android app v3（Pad 5，app 講
NCM，連 `/stream.ts`）聲音正常，但影像卡在第一幀。v2 裸
H.265 路徑先前已實機確認可播、延遲正常。

## 原因（研判，未實機證實）

聲音正常證明 USB NCM / TCP / TS 解封裝 / AAC 路徑都通，問題
在影像餵幀：

1. v3 的 `TSDemuxer` 每個約 184-byte TS payload 就呼叫一次
   `AnnexBParser.feed`，parser 每次把整個待組 access unit
   複製並從頭重掃；120 fps 下接收執行緒被解析拖慢，AU 成串
   抵達解碼器。
2. `feedCodec` 用零等待 `dequeueInputBuffer(0)`，且同一接收
   chunk 內餵多張 AU 前不 drain 解碼器輸出，input buffer
   被佔滿就丟幀。
3. 丟幀後 app 等下一個 keyframe 才再餵（避免相依幀破圖），
   但等待無上限；編碼 GOP 長時畫面就凍在最後一幀，聲音
   （獨立路徑）照常播放——與實機現象吻合。

## 解法 v4（versionCode 4，覆蓋安裝 v3）

- `TSDemuxer`：同一次 `feed()` 內同 PID payload 合併成一次
  交付（PID 切換或 feed 結束時 flush，順序不變）。
- `feedCodec`：餵幀前先 drain 解碼器輸出回收 buffer，非
  keyframe 短等 4 ms 取 input buffer，取不到再 drain 重試
  一次才丟幀。
- 等 keyframe 有上限：已開始直播後丟幀、1.5 秒內等不到
  keyframe 就自動重連，眼鏡對新 viewer 從新 keyframe 開始
  送，不再無限凍結。狀態列明示「等 keyframe（已丟棄
  N 幀）」/「解碼器忙碌丟幀，等 keyframe」，下次若再卡
  可由狀態列分辨是等 keyframe 還是 AU 沒進來。
- 聲音路徑不變（AAC + 低延遲 AudioTrack）；舊韌體 404
  退回無聲 H.265 行為不變。

## 檔案

- `cx10-usb-stream-android-v4.apk`（debug 簽名，公開庫未附
  APK，比照慣例）

## 驗證

- Host：`TsAudioTest` 新增合併交付（多 packet 一次呼叫、
  payload 完整）與 TS→Annex-B 鏈（IDR+2 相依幀出 3 AU、
  僅首幀 keyframe）全 PASS；既有 AnnexB / NcmTcp 測試
  PASS；APK 簽名驗證與 badging（versionCode 4）通過。
- 未實機確認：Pad 5 影像是否恢復連續、影音同步、重連
  恢復是否觸發、長時間穩定性。

## 測試步驟

1. APK 傳 Pad 5 覆蓋安裝 v4。
2. 眼鏡 r84/r83（聲音需 r83+）、天空端連線有畫面（Lite+
   有麥克風）、SYSTEM > USB 直播 ON（預設 OFF）。
3. 關 PC/iPhone 播放器（單一 viewer）。
4. USB-C 資料線直連 Pad 5，開 app 允許 USB 權限，揮手
   對照畫面與聲音，看至少 1 分鐘。
5. 預期狀態列「直播中」+ 顯示 fps 持續、聲音正常；若仍
   卡，截圖狀態列（看 AU fps / 顯示 fps / 丟棄 / 等
   keyframe 判讀）回報。異常可退回 v2（無聲但畫面正常）。

---

# Android viewer v4: fix v3 first-frame freeze (audio OK)

User hardware report 2026-12-16: Android app v3 (Pad 5,
app-speaks-NCM, `/stream.ts`) had normal audio but the picture
froze on the first frame. The v2 raw-H.265 path was previously
hardware-confirmed playing with normal latency.

## Cause (assessed, not hardware-proven)

Working audio proves USB NCM / TCP / TS demux / AAC are fine;
the fault is video feeding:

1. v3 `TSDemuxer` delivered every ~184-byte TS payload
   separately, and `AnnexBParser` recopied and rescanned the
   whole pending access unit per packet, stalling the receive
   thread at 120 fps so AUs reached the decoder in bursts.
2. `feedCodec` used a zero-timeout `dequeueInputBuffer(0)` and
   never drained decoder output between AUs inside one receive
   chunk, so a full input queue dropped frames.
3. After a drop the app waited for the next keyframe with no
   bound; with a long encoder GOP the picture froze on the
   last frame while audio (separate path) kept playing,
   matching the report.

## Fix v4 (versionCode 4, installs over v3)

- `TSDemuxer` coalesces same-PID payload within one `feed()`
  into one delivery (flushed on PID switch / feed end, order
  preserved).
- `feedCodec` drains decoder output before feeding, waits
  briefly (4 ms) for an input buffer, drains and retries once
  before dropping.
- Bounded keyframe wait: after streaming has started, if no
  keyframe arrives within 1.5 s of a drop the app reconnects;
  the goggles start the new viewer on a fresh keyframe. The
  status line shows the waiting state and dropped count so a
  recurrence is diagnosable from a screenshot.
- Audio path and the pre-r83 404 video-only fallback are
  unchanged.

## Verification

Host: new `TsAudioTest` cases (coalesced delivery, TS to
Annex-B AU chain) pass, existing AnnexB / NcmTcp tests pass,
APK signature and badging (versionCode 4) verified. Not yet
hardware-confirmed on the Pad 5.

Test: install v4 over v3, goggles r84/r83 with USB live ON,
single viewer, USB-C direct to the Pad 5, allow USB
permission, watch at least a minute; screenshot the status
line if it still freezes. Fallback is v2 (video, no audio).
