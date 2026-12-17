# lou-base r112：USB 直播 PC 延遲/無聲修復候選（2026-12-17）

實機回報：PC 直播（v4 一鍵、VLC 開 `/stream.ts`）延遲約 3 秒且
無聲音；iPhone 安裝版 app 無延遲但無聲（該版連裸 `/stream.h265`，
本來就沒音軌，屬預期）；iPhone 網頁版（fMP4）延遲幾秒且卡住。

原因判讀：眼鏡端 TS muxer 的 PCR 只在 keyframe 出現。PCR 是播放器
恢復時鐘、做影音同步的依據，規格要求至少每 40 ms 一次；keyframe
間隔遠大於此，VLC 在 GOP 之間時鐘恢復不足，會先緩衝再播、音訊
同步失敗（延遲 + 無聲）。另外音訊 PTS 用取樣數累進（每幀 128 ms），
只在落後時往前跳、超前牆鐘時無上限；天空端取樣時鐘偏差或突發
送達會讓音訊時間軸跑在影像前面，播放器只能緩衝影像等同步。

改了什麼、為什麼改（r112，r111 基底，只換 runtime；kernel/DTB/MAC
與相簿 daemon/身分 PID 0115 不變）：

1. PCR 改為每一幀（access unit）第一個 TS 封包都送，值 = 該幀 PTS；
   keyframe 另外設 random_access_indicator。為什麼：讓 VLC/ffplay
   時鐘恢復與影音同步有連續依據，不必等下一個 keyframe。
2. 音訊 PTS 超前牆鐘超過 256 ms 時丟棄音訊幀追回（不推進音訊
   時間軸，PTS 保持單調）。為什麼：把影音時間差 bound 在約
   256 ms 內，播放器不用為了同步累積數秒緩衝。

檔案：

- `cx10-install-lou-base-r112.exe` SHA-256
  `890b601287b95351165f204693415b7330077ec585fb0441f6bd8e7791cea91a`
- `cx10-install-lou-base-r112-en.exe`（English version）SHA-256
  `a14a1d0406fa095af6e874aa6aca2fd015dbb20bd4274b62c66518aa4c117af2`
- `.fwu` 21,608,367 bytes，SHA-256
  `84f1b0fbf763edd84b1342196f5ce42902df7e327d5a094e4504e2eeef71819e`，
  分區餘裕 149,585；runtime 8,065,024 bytes，SHA-256
  `48c227b357f48c4f49f2d1058b8507719e991489f1005c620f44d5468696b0e5`
- zip 內含 r112 中文安裝器 + PC 直播一鍵 v4（工具不變，隔離變因）
  + readme；不含 Android 檔。

驗證（host）：TS muxer 主機測試 PASS（5 幀全有 PCR、keyframe 有
random-access、音訊無 PCR、PCR 值正確），產出 TS 經 ffprobe 見
hevc + aac；runtime 交叉建置成功；打包斷言 r111 基底雜湊、MAC
保留、CRC/分區上限通過；安裝器 go vet/test 中英 PASS。未實機
確認，不宣稱已修好。

測試步驟：

1. 解壓 DUMP 的 zip，雙擊 `cx10-install-lou-base-r112.exe` 刷機，
   確認開機/按鍵/連線（USB 直播/相簿預設 OFF）。
2. 天空端連線有畫面（Lite+ 有麥克風；Lite 無麥克風沒聲音屬正常）、
   SYSTEM > USB 直播 ON、關其他播放器（單一 viewer）。
3. PC 雙擊 `cx10-usb-stream-v4.exe`（VLC）：量延遲（對天空端揮手/
   敲擊，看畫面與聲音落後多久）、確認有聲且影音同步；看至少
   2 分鐘確認延遲不持續長大。
4. iPhone 網頁版再開一次看是否還卡；iPhone app 無聲是裸串流
   預期行為，不算回歸。
5. 相簿回歸：切 USB 相簿 ON，Windows/iPhone/Pad 各看一次。
   異常退 r111/r110/r102/r90/r67，log 傳回。

---

# lou-base r112: USB live PC latency/audio fix candidate [English]

Hardware report: PC live stream (v4 one-click, VLC on `/stream.ts`)
lags ~3 s with no audio; the installed iPhone app has no latency and
no audio (it connects to bare `/stream.h265`, which has no audio
track by design); the iPhone web player (fMP4) lags seconds and
stalls.

Cause: the goggles TS muxer emitted PCR only on keyframes. PCR is
what players use for clock recovery and A/V sync, and the spec wants
it at least every 40 ms; GOP spacing starves VLC between keyframes,
so it buffers and audio sync fails. Audio PTS also advanced purely
by sample count with no bound when ahead of wall clock, so clock
skew or burst delivery could put audio ahead of video and force
players to buffer video to sync.

What changed and why (r112, r111 base, runtime only; kernel/DTB/MAC
and gallery daemon/identity PID 0115 unchanged):

1. PCR on the first TS packet of every access unit (= frame PTS);
   keyframes also set random_access_indicator.
2. Drop audio frames while audio PTS runs >256 ms ahead of wall
   clock (audio timeline does not advance, PTS stays monotonic).

Verification (host): TS muxer test passes (PCR on all 5 frames,
random-access on keyframe, no PCR on audio, correct PCR values),
ffprobe sees hevc + aac; runtime cross-builds; packaging assertions
pass; installer go vet/test pass (zh/en). Not hardware-confirmed.

Test: flash r112, link the air unit (Lite+ microphone; Lite has
none), USB live ON, single viewer; PC one-click v4 (VLC), measure
latency and check audio/sync for at least 2 minutes; re-check the
iPhone web player; gallery regression on Windows/iPhone/Pad. Fall
back to r111/r110/r102/r90/r67 on trouble.
