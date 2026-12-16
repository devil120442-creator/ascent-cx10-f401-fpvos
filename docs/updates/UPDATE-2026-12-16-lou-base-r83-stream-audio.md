# USB 直播聲音：lou-base r83 + iOS app v1.0.3 + PC 一鍵 v4（2026-12-16）

實機回報：iPhone 直播正常、同時錄影正常（錄影聲音未測），
使用者要求直播輸出聲音。

原因：r80–r82 的 `/stream.h265` 是裸 H.265，沒有音訊軌也沒有
時間戳，播放器只能猜幀率。天空端麥克風音訊（fmt3 G.726LE /
fmt2 AAC）先前只進錄影檔，且 sky cmd43 只在錄影時才請求。

解法（r83，r82 基底，kernel/DTB/MAC 不變，只換 runtime）：
- 新增 `GET /stream.ts`：MPEG-TS 影音合流，H.265 影像 +
  AAC-LC 8 kHz mono 聲音，兩軌都有 PTS（到達時間基準）。
  fmt3 G.726LE 解碼後 AAC 編碼（沿用錄影路徑的解碼器/編碼器），
  fmt2 AAC 直通（ADTS 去頭後重包）。PAT/PMT 在 keyframe 與
  每 500 ms 重送；音訊解碼在 server thread，radio thread 只排隊。
- sky cmd43 音訊請求改為「錄影有音軌 OR TS viewer 在線」，
  直播不用先開錄影就有聲音；同時錄影與直播共用同一份音訊。
- `/stream.h265` 不變，舊 client（Android app、舊一鍵工具）
  照常可用，只是沒聲音。
- iOS app v1.0.3 (4)：改連 `/stream.ts`，TS 解封裝
  （TSDemuxer，只認 video 0x100 / audio 0x101 PID），AAC 用
  AVSampleBufferAudioRenderer 播放，狀態列顯示音訊幀數；
  落後 flush 重同步。需 r83，眼鏡舊版無此路徑會連不上。
- PC 一鍵工具 v4：改開 `/stream.ts`，TS 有 PTS 不再量測/猜
  幀率；順修 v3 ffplay `-hwaccel` 缺值（改 `-hwaccel auto`）。

檔案：
- `cx10-install-lou-base-r83.exe` SHA-256
  `5b034ecb138c7cc6d41b19e63ff6ab7b9f15b2b4dce8810bcc719590b3c145f5`
- `cx10-install-lou-base-r83-en.exe`（English version）SHA-256
  `838ae9772847e1c9d7b87fb8babd2b49283d84b81511df929fe786383c6c3c25`
- `.fwu` 21,236,206 bytes SHA-256
  `d80eeaba48539e122548d983fd5e8b542bb0c0f51bb42fce08608fbd301c8e91`
  （分區餘裕 521,746）；runtime 8,048,640 bytes SHA-256
  `8947aaacebbe22307b6b6f7adf845c649f171c12c020d4abf59f1a273124f68d`
- `cx10-usb-stream-v4.exe` SHA-256
  `1f218f2dc0d395431fd7d723ae904964600567ca7d6a7b2aac23374186b1243e`
- `cx10-usb-stream-v4-en.exe`（English version）SHA-256
  `fe8aa0627e68afb65f394699bce1ca4cffd5c7eeb6c298204a8a63cc058277b0`
- iOS IPA 由 CI 建置後補雜湊（Sideloadly 同 Apple ID 覆蓋安裝）。

驗證（host）：TS muxer 產出檔案 ffprobe 見 hevc + aac
8000 Hz mono、ffmpeg 全解碼通過；TS 解封裝邏輯鏡像測試還原
H.265/ADTS 並 ffprobe 通過；runtime 交叉建置成功、squashfs
內含 stream.ts 字串；r83 打包斷言 r82 基底雜湊、MAC 保留、
CRC/分區上限通過；安裝器與 PC 工具 go vet/test 中英 PASS。
未實機確認，不宣稱已有聲音。Android app 尚未改 TS（仍連
stream.h265 無聲），待 Pad 5 NCM 路徑完成後再接。

測試步驟：
1. 刷 r83（雙擊安裝器），先接 PC 確認 USB 網路正常。
2. 天空端連線有畫面（Lite+ 有麥克風；Lite 無麥克風沒聲音屬
   正常）、SYSTEM > USB 直播 ON、關其他播放器（單一 viewer）。
3. PC 雙擊 `cx10-usb-stream-v4.exe`，或 VLC 開
   `http://192.168.3.1:8080/stream.ts`，對天空端說話/敲擊
   確認有聲、影音延遲與同步。
4. iPhone 用 Sideloadly 覆蓋裝 v1.0.3，USB-C 直連開 app，
   確認畫面 + 聲音、狀態列音訊幀數有增加；同時錄影再測
   一次並確認錄影聲音。
5. 異常退 r82/r81/r67，回報播放器/app 狀態與有無聲音。

---

# USB stream audio: lou-base r83 + iOS app v1.0.3 + PC one-click v4 (2026-12-16) [English]

Hardware report: iPhone streaming and simultaneous recording work;
the user asked for sound on the live stream.

Cause: `/stream.h265` (r80-r82) is bare H.265 with no audio track
and no timestamps. Air-unit microphone audio (fmt3 G.726LE /
fmt2 AAC) only went into recordings, and sky cmd43 was only
requested while recording.

Fix (r83, r82 base, kernel/DTB/MAC unchanged, runtime only):
- New `GET /stream.ts`: MPEG-TS, H.265 video + AAC-LC 8 kHz mono
  audio, PTS on both tracks (arrival-based). fmt3 is decoded and
  AAC-encoded with the recording path's codec; fmt2 AAC passes
  through. PAT/PMT repeat on keyframes and every 500 ms; decoding
  runs on the server thread, the radio thread only queues.
- Sky cmd43 audio send now follows "recording with audio track OR
  TS viewer connected", so streaming has sound without recording;
  simultaneous recording shares the same audio.
- `/stream.h265` unchanged for old clients (video only).
- iOS app v1.0.3 (4): connects to `/stream.ts`, demuxes TS
  (video PID 0x100 / audio PID 0x101), plays AAC via
  AVSampleBufferAudioRenderer, shows audio frame count. Needs r83.
- PC one-click v4: opens `/stream.ts`; TS PTS removes fps
  measuring/guessing; also fixes v3's valueless ffplay `-hwaccel`
  (now `-hwaccel auto`).

Verification (host): muxed file ffprobes as hevc + aac 8000 Hz
mono and fully decodes in ffmpeg; demux mirror test recovers
H.265/ADTS; runtime cross-builds; packaging assertions pass;
installer and PC tool go vet/test pass (zh/en). Not
hardware-confirmed. Android app still uses stream.h265 (no
sound) until the Pad 5 NCM path lands.

Test: flash r83, link the air unit (Lite+ has the microphone;
Lite has none), USB stream ON, single viewer; PC one-click v4 or
VLC on `http://192.168.3.1:8080/stream.ts`; iPhone sideload
v1.0.3 over the old install and check picture + sound + audio
frame count; fall back to r82/r81/r67 on trouble.
