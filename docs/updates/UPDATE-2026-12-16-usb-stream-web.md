# USB 直播網頁版達成方式（2026-12-16，查詢，未實作）

問題：不裝 app、不用開發者模式／側載，瀏覽器（iPhone Safari／
Chrome、Android Chrome、PC）能不能直接播眼鏡 USB 直播？

## 結論

能，推薦 **眼鏡直接 serve 播放頁 + fMP4 + MSE**。先前「iPhone
瀏覽器不支援 H.265 MSE」的說法需更正：iPhone 沒有一般
`MediaSource`，但 iOS 17.1+ Safari 有 `ManagedMediaSource`
（Apple 的 MSE 變體），且 Safari 原生硬解 HEVC；卡點是封裝
（裸 H.265／MPEG-TS 瀏覽器都不吃），不是解碼。把串流轉封裝成
fragmented MP4（`hvc1`）餵 SourceBuffer 即可，免安裝、免付費、
免開發者模式，開 `http://192.168.3.1:8080/` 就播。

成功率估計（主觀，未實機）：iPhone Safari（iOS 17.1+）70–85%；
Android Chrome（乙太網路能通的機型）75–85%；PC Chrome/Edge
60–80%（看 GPU 硬解）；Mac Safari 85% 上下。延遲估計約
0.4–1.2 秒（MSE 追 live edge），比原生 app（約 0.1–0.3 秒級）
差、與 PC 一鍵工具實測約 0.5 秒同級。

注意：網頁版救不了 Pad 5。Pad 5 kernel 不建 usb/eth 網路介面
（診斷實證 `ENUM_OK_NCM_NO_NET_IFACE`），瀏覽器根本連不到
192.168.3.1；Pad 仍靠 app 講 NCM。網頁版的價值在 iPhone
（免 7 天重簽／開發者模式）與 PC/Android 免裝工具。

## 各方案比較

### A. MSE／ManagedMediaSource + fMP4（推薦）

- 原理：眼鏡根目錄 serve 單檔播放頁（同源 http，無 CORS 問題），
  JS 用 fetch 串流讀取、轉封裝 fMP4、append 到 SourceBuffer；
  落後就 seek 到 buffered 尾端／playbackRate 微加速追 live edge，
  buffer 定期修剪。自動播放需 muted，點一下開聲音。
- iPhone：`ManagedMediaSource`（iOS 17.1+），必須設
  `video.disableRemotePlayback = true`（或給 AirPlay 替代 source），
  否則 sourceopen 永遠不觸發且無錯誤。HEVC 必須 `hvc1` tag，
  `hev1` 會被 Apple 拒絕；codec 字串由 SPS 組
  （如 `hvc1.1.6.L120.B0`）+ `mp4a.40.2`。
- Android／PC Chrome：一般 `MediaSource`；Chrome 107+ 在有硬體
  HEVC 解碼的平台支援 MSE HEVC，無硬解的 PC 會失敗（無軟體
  fallback），頁面要明示判讀、不要黑屏。
- 轉封裝放哪：(1) JS 端 parse `/stream.ts`（r83 已有 PTS 的
  H.265+AAC）再 mux fMP4，iOS app 的 TS 解封裝邏輯可移植，
  或評估 JMuxer（支援 H265+AAC ADTS，但用一般 MediaSource，
  iPhone 需改 ManagedMediaSource，且時間戳假設要核對）；
  (2) 眼鏡端新增 `/stream.mp4` 直接吐 fMP4 chunk（沿用 DVR
  fMP4 muxer，確認 `hvc1`），JS 只 append。先做 (1) 不用改
  韌體即可驗證瀏覽器支援；成立後再評估 (2) 減 JS 負擔。
- 風險點：AAC 8 kHz mono 進 MSE 是否被 AVFoundation 接受未驗，
  不行就眼鏡端升 48 kHz 編碼或先無聲版；864p120 全餵解碼器、
  由瀏覽器丟到顯示幀率（不能在轉封裝丟 AU，P 幀相依會破圖）；
  ManagedMediaSource 會回收 buffer、依 streaming 事件控流，
  長時間播放要實測；單一 viewer 佔用與重插恢復沿用 r82 機制。

### B. 原生 HLS／LL-HLS（Safari 限定備案）

Safari 原生播 HLS，`<video src="live.m3u8">` 零 JS 轉封裝；
但 HEVC 在 HLS 必須 fMP4 段 + `hvc1`（MPEG-TS 段 AVPlayer
不認 HEVC），眼鏡要維護 playlist／init／segment 環形緩衝與
blocking reload。LL-HLS part hold-back 至少 3×part，延遲
約 2–5 秒，且段邊界受 keyframe 間隔限制。Chrome 無原生 HLS。
只在 MSE 路線被實機否決時才做。

### C. Progressive fMP4 `<video src="/stream.mp4">`

最便宜的試驗：無限長 fMP4 直接給 video 元素。部分瀏覽器能
起播，但緩衝策略不透明、延遲會累積、卡住無法自救，不作正式
方案；可順手實測當對照。

### D. WebCodecs + Canvas（低延遲但被 HTTPS 卡住）

延遲可逼近原生 app，Safari 16.4+／Chrome 都有 HEVC
VideoDecoder；但 WebCodecs 只在 secure context 暴露，
`http://192.168.3.1` 不是 secure context，`VideoDecoder`
直接 undefined。眼鏡上 HTTPS 自簽憑證要 iPhone 裝描述檔信任，
比側載更麻煩；公開 HTTPS 頁 fetch 私有 IP http 串流會被
mixed content／Private Network Access 擋。iPhone 目標下排除。

### E. WebRTC H.265

Chrome 136+／Safari 18+ 支援（硬解限定），延遲最低；但眼鏡
runtime 要長出 DTLS-SRTP／ICE／RTP（RFC 7798）整套 stack，
且 RTCPeerConnection 同樣要 secure context。工程量與收益不符，
排除。

### F. WASM 軟體解碼／眼鏡轉 H.264

libde265 等 WASM 軟解 864p120 不可能（720p60 也是幻燈片級）；
Wave5 解碼再編 H.264 雖可讓所有瀏覽器播，但加延遲、降畫質、
搶 encoder，且目標裝置都有 HEVC 硬解，沒必要。皆排除。

## 建議下一步（先驗證、後實作）

1. 診斷頁先行：單檔 HTML 顯示 `ManagedMediaSource`／
   `MediaSource.isTypeSupported('video/mp4; codecs="hvc1.1.6.L120.B0,mp4a.40.2"')`
   ／`canPlayType`／MediaCapabilities 結果。iPhone Safari 與
   Chrome 各開一次回報，確認判準再寫播放器。
2. 原型：播放頁 fetch `/stream.ts` → JS 轉 fMP4 → MSE/MMS，
   muted 自動播、點擊開聲、live edge 追趕、狀態列判讀
   （不支援 codec／503 佔用／等 keyframe／buffer 秒數）。
3. 驗收：iPhone Safari 出畫面＋聲音、延遲量測（揮手對照）、
   同時錄影、重插恢復、看 5 分鐘不累積延遲；PC Chrome 與
   Android（乙太網路可通機型）對照。Pad 5 不在此範圍。

來源：WebKit Safari 17.1 Managed Media Source 公告
（webkit.org/blog/14735）、MDN VideoDecoder secure context、
Chrome HEVC 硬解支援（107+，平台硬解限定）、Apple HLS
authoring spec（HEVC 需 fMP4 + hvc1）、JMuxer README
（H265+AAC→MSE）。

未驗證：以上皆文件查詢與架構估計，iPhone 實機
ManagedMediaSource + HEVC fMP4 尚未跑過；AAC 8 kHz 進 MSE、
120fps 解碼丟幀、長時間 buffer 行為都要實機判準。

---

# Web-player route for USB live stream (2026-12-16, research only) [English]

Question: can a browser (iPhone Safari/Chrome, Android Chrome, PC)
play the goggles USB live stream with no app install, no developer
mode, no sideloading?

## Conclusion

Yes. Recommended: **the goggles serve a player page + fMP4 + MSE**.
Correction to the earlier claim: iPhone has no plain `MediaSource`,
but iOS 17.1+ Safari ships `ManagedMediaSource` (Apple's MSE
variant) and Safari hardware-decodes HEVC natively; the blocker is
packaging (browsers accept neither bare H.265 nor MPEG-TS), not
decoding. Transmux to fragmented MP4 (`hvc1`) into a SourceBuffer
and `http://192.168.3.1:8080/` just plays: no install, no fee, no
developer mode.

Estimated success (subjective, not device-verified): iPhone Safari
(iOS 17.1+) 70-85%; Android Chrome where Ethernet works 75-85%;
PC Chrome/Edge 60-80% (GPU HEVC dependent); Mac Safari ~85%.
Estimated latency 0.4-1.2 s (MSE live-edge chasing), worse than
the native app (~0.1-0.3 s class), similar to the measured PC
one-click tool (~0.5 s).

Note: the web player does not rescue the Pad 5. Its kernel creates
no usb/eth interface (`ENUM_OK_NCM_NO_NET_IFACE`), so a browser
cannot reach 192.168.3.1 at all; the Pad still needs the app-side
NCM path. The web route's value is iPhone (no 7-day re-signing or
developer mode) and zero-install PC/Android viewing.

## Options compared

### A. MSE / ManagedMediaSource + fMP4 (recommended)

- The goggles serve a single-file player page at `/` (same-origin
  http, no CORS); JS fetch-streams, transmuxes to fMP4, appends to
  a SourceBuffer, chases the live edge (seek to buffered end /
  slight playbackRate), trims buffer. Autoplay must start muted;
  tap to unmute.
- iPhone: `ManagedMediaSource` (iOS 17.1+); must set
  `video.disableRemotePlayback = true` (or provide an AirPlay
  alternative source) or `sourceopen` never fires, silently. HEVC
  must be tagged `hvc1`; Apple rejects `hev1`. Codec string from
  SPS (e.g. `hvc1.1.6.L120.B0`) plus `mp4a.40.2`.
- Android/PC Chrome: plain `MediaSource`; Chrome 107+ supports
  MSE HEVC only where the platform has hardware HEVC decode, with
  no software fallback, so the page must report unsupported
  clearly instead of a black screen.
- Where to transmux: (1) in JS from `/stream.ts` (r83 already has
  PTS-stamped H.265+AAC); the iOS app TS demuxer logic ports over,
  or evaluate JMuxer (H265+AAC ADTS, but plain MediaSource, needs
  ManagedMediaSource patching and timestamp checks). (2) goggles
  serve `/stream.mp4` fMP4 chunks directly (reuse the DVR fMP4
  muxer, verify `hvc1`), JS only appends. Do (1) first: validates
  browser support with zero firmware change.
- Risks: AAC 8 kHz mono into MSE untested against AVFoundation
  (fallback: encode 48 kHz on goggles, or ship muted first);
  feed all 864p120 AUs and let the decoder drop to display rate
  (dropping AUs in the transmuxer breaks P-frame references);
  ManagedMediaSource evicts buffer and gates streaming, needs a
  long-run test; single-viewer and replug behavior reuse r82.

### B. Native HLS / LL-HLS (Safari-only fallback)

Safari plays HLS natively, zero JS transmux; but HEVC in HLS
requires fMP4 segments + `hvc1` (AVPlayer ignores HEVC in MPEG-TS
segments), and the goggles must maintain playlist/init/segment
ring buffers with blocking reload. LL-HLS hold-back is at least
3x part duration, latency ~2-5 s, segment boundaries bound by
keyframe interval. No native HLS in Chrome. Only if MSE is
device-rejected.

### C. Progressive fMP4 `<video src="/stream.mp4">`

Cheapest experiment: endless fMP4 straight into a video element.
Some browsers start, but buffering is opaque, latency accumulates,
stalls cannot self-recover. Not a product route; test as a
control only.

### D. WebCodecs + Canvas (low latency, blocked by HTTPS)

Latency could approach the native app and Safari 16.4+/Chrome
have HEVC VideoDecoder, but WebCodecs is secure-context only:
`http://192.168.3.1` is not a secure context and `VideoDecoder`
is undefined. Self-signed HTTPS on the goggles needs an iPhone
trust profile, worse than sideloading; a public HTTPS page
fetching a private-IP http stream is blocked by mixed content /
Private Network Access. Rejected for the iPhone goal.

### E. WebRTC H.265

Chrome 136+ / Safari 18+ support it (hardware decode gated) with
the lowest latency, but the goggles runtime would need a full
DTLS-SRTP/ICE/RTP (RFC 7798) stack, and RTCPeerConnection is
also secure-context gated. Effort/benefit does not close.
Rejected.

### F. WASM software decode / transcode to H.264 on goggles

WASM libde265 cannot do 864p120 (720p60 slideshow class); Wave5
decode+re-encode to H.264 would play everywhere but adds latency,
loses quality, contends for the encoder, and every target device
already hardware-decodes HEVC. Both rejected.

## Next steps (verify first, then build)

1. Diagnostic page first: single HTML showing
   `ManagedMediaSource` /
   `MediaSource.isTypeSupported('video/mp4; codecs="hvc1.1.6.L120.B0,mp4a.40.2"')`
   / `canPlayType` / MediaCapabilities. Open once in iPhone Safari
   and Chrome and report before writing the player.
2. Prototype: player page fetch `/stream.ts` -> JS transmux fMP4
   -> MSE/MMS, muted autoplay, tap for sound, live-edge chasing,
   status verdicts (unsupported codec / 503 viewer taken /
   waiting keyframe / buffered seconds).
3. Acceptance: iPhone Safari picture + sound, latency by hand-wave
   comparison, simultaneous recording, replug recovery, 5 minutes
   without latency growth; PC Chrome and an Ethernet-capable
   Android as controls. Pad 5 out of scope.

Sources: WebKit Safari 17.1 Managed Media Source announcement
(webkit.org/blog/14735), MDN VideoDecoder secure context, Chrome
HEVC hardware decode (107+, platform gated), Apple HLS authoring
spec (HEVC requires fMP4 + hvc1), JMuxer README (H265+AAC to MSE).

Unverified: documentation research and architecture estimates only;
ManagedMediaSource + HEVC fMP4 has not run on the iPhone yet. AAC
8 kHz into MSE, 120 fps decoder frame dropping, and long-run
buffer behavior all need device evidence.
