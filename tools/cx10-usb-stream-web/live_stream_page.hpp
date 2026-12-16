#pragma once
// CX10 r86 web player page, served at GET / on the USB stream port.
// Source of truth: upstream-integration/cx10-usb-stream-web-src/player.html
// (regenerate this header from it; do not edit the copy by hand).
namespace cx10_web_player {
inline constexpr const char kPage[] = R"CX10HTML(<!doctype html>
<html lang="zh-Hant"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1,viewport-fit=cover">
<title>CX10 USB 直播</title>
<style>
*{box-sizing:border-box}
html,body{margin:0;min-height:100%;background:#06202f;color:#fff;
  font:500 15px -apple-system,system-ui,"PingFang TC","Microsoft JhengHei",sans-serif;
  -webkit-text-size-adjust:100%}
header{display:flex;align-items:center;gap:12px;padding:10px 16px;
  padding-top:max(10px,env(safe-area-inset-top));border-bottom:1px solid #ffffff33}
.brand{font-weight:700;font-size:20px}
.pill{margin-left:auto;padding:4px 12px;border-radius:999px;font-weight:700;
  font-size:13px;letter-spacing:.1em;background:#8c9eb3;color:#06202f}
.pill.live{background:#b3ff00}
.pill.wait{background:#ffb300}
.pill.off{background:#ff5252;color:#fff}
main{padding:14px 16px calc(24px + env(safe-area-inset-bottom))}
.frame{position:relative;background:#000;border-radius:10px;overflow:hidden;aspect-ratio:16/9}
.frame video{width:100%;height:100%;object-fit:contain;display:block}
#unmute{position:absolute;left:50%;top:50%;transform:translate(-50%,-50%);
  padding:12px 22px;font:700 15px system-ui;border:0;border-radius:10px;
  background:#b3ff00;color:#06202f;cursor:pointer}
#msg{margin:12px 2px 0;color:#ffd54f;min-height:1.2em}
#stat{margin:6px 2px 0;color:#00e5ff;font-size:13px;word-break:break-all}
#diag{margin:6px 2px 0;color:#8c9eb3;font-size:12px;word-break:break-all}
.note{margin:14px 2px 0;color:#8c9eb3;font-size:13px;line-height:1.6}
code{color:#00e5ff}
</style></head><body>
<header><div class="brand">CX10 USB 直播</div><div class="pill wait" id="badge">CONNECTING</div></header>
<main>
<div class="frame">
<video id="v" muted playsinline></video>
<button id="unmute">點一下開聲音</button>
</div>
<div id="msg"></div>
<div id="stat">連線中…</div>
<div id="diag"></div>
<p class="note">眼鏡需開 SYSTEM &gt; USB 直播、天空端連線有畫面；同時只能一個 viewer
（PC/iPhone app/網頁擇一）。Lite 無麥克風沒聲音屬正常。
其他方式：VLC 開 <code>http://192.168.3.1:8080/stream.ts</code>（影音）或
<code>/stream.h265</code>（純影像）。</p>
</main>
<script>
'use strict';
// CX10 web player (r86): GET /stream.mp4 is fragmented MP4 (H.265 hvc1 +
// AAC-LC 8 kHz mono) muxed on the goggles; this page only appends it to a
// SourceBuffer in 'sequence' mode and chases the live edge. Modelled on
// upstream fpvOS webstream's live player (VRX Pro screen stream), with
// 503 handling for the single-viewer slot and a codec diagnostic line.
// iPhone: ManagedMediaSource (iOS 17.1+); disableRemotePlayback must be
// set or sourceopen never fires. Android/PC Chrome: plain MediaSource,
// HEVC only where the platform hardware-decodes it.
const $ = id => document.getElementById(id);
const v = $('v'), badge = $('badge'), msg = $('msg'), stat = $('stat');
const params = new URLSearchParams(location.search);
const MS = window.ManagedMediaSource || window.MediaSource;
const TARGET = Math.min(2000, Math.max(40,
  parseInt(params.get('buffer') || '350', 10) || 350)) / 1000;
const TYPES = [
  'video/mp4; codecs="hvc1.1.6.L150.B0,mp4a.40.2"',
  'video/mp4; codecs="hvc1.1.6.L120.B0,mp4a.40.2"',
  'video/mp4; codecs="hvc1.1.6.L93.B0,mp4a.40.2"',
  'video/mp4; codecs="hvc1.1.6.L150.B0"',
  'video/mp4; codecs="hvc1.1.6.L120.B0"',
];
const TYPE = MS ? TYPES.find(t => MS.isTypeSupported(t)) : null;
$('diag').textContent =
  (window.ManagedMediaSource ? 'ManagedMediaSource' :
   window.MediaSource ? 'MediaSource' : 'no MediaSource') +
  ' · ' + (TYPE || 'no supported hvc1 type') +
  ' · ' + navigator.userAgent;
const setBadge = (kind, text) => { badge.className = 'pill ' + kind; badge.textContent = text; };
// r86: unmuting while seconds behind live (with catch-up rate >1)
// froze Safari outright. Jump to the live edge at rate 1 first,
// then unmute; the goggles also pad the audio track into A/V sync.
const unmute = () => {
  if (v.buffered.length) {
    const end = v.buffered.end(v.buffered.length - 1);
    if (end - v.currentTime > TARGET + 0.4)
      v.currentTime = Math.max(v.buffered.start(0), end - TARGET);
  }
  v.playbackRate = 1;
  v.muted = false;
  $('unmute').style.display = 'none';
  v.play().catch(() => {});
};
$('unmute').onclick = unmute;
v.onclick = () => {
  if (v.muted) unmute();
  else { v.muted = true; $('unmute').style.display = 'block'; }
};
let session = 0, recoveries = 0, lastErr = '';
const quality = () => {
  const q = v.getVideoPlaybackQuality ? v.getVideoPlaybackQuality() : null;
  return q ? q.totalVideoFrames + ' decoded, ' + q.droppedVideoFrames + ' dropped' : '';
};
function open() {
  const id = ++session, alive = () => id === session;
  const ctl = new AbortController(), ms = new MS();
  let timer = 0, bytes = 0, t0 = performance.now(), busy503 = 0;
  let lastCt = -1, stallTicks = 0, seeks = 0, lagTicks = 0, qBytes = 0;
  const teardown = () => {
    clearInterval(timer); ctl.abort();
    try { v.removeAttribute('src'); v.load(); } catch (e) {}
  };
  const fail = why => {
    if (!alive()) return;
    session++; teardown();
    setBadge('wait', 'RECONNECTING');
    msg.textContent = '重新連線中：' + why;
    recoveries++; lastErr = why;
    setTimeout(open, 600);
  };
  v.onerror = () => {
    const e = v.error;
    fail(e ? 'error ' + e.code + (e.message ? ': ' + e.message : '') : 'error');
  };
  v.disableRemotePlayback = true;
  v.src = URL.createObjectURL(ms);
  ms.addEventListener('sourceopen', async () => {
    if (!alive()) return;
    let sb;
    try { sb = ms.addSourceBuffer(TYPE); }
    catch (e) { fail('addSourceBuffer ' + e.name); return; }
    try { sb.mode = 'sequence'; } catch (e) {}
    const q = [];
    const pump = () => {
      if (!alive() || sb.updating || !q.length || ms.readyState !== 'open') return;
      try {
        // Trim played video aggressively (r85): Safari froze ~10 s in
        // with lag 4.4 s; a large retained buffer plus 120 fragments/s
        // is the suspect, so keep only ~6 s behind the playhead.
        if (v.buffered.length && v.currentTime - v.buffered.start(0) > 8) {
          sb.remove(0, v.currentTime - 6); return;
        }
        let n = 0; for (const c of q) n += c.length;
        const all = new Uint8Array(n); let o = 0;
        for (const c of q) { all.set(c, o); o += c.length; }
        q.length = 0; qBytes = 0;
        sb.appendBuffer(all);
      } catch (e) { fail('append ' + e.name); }
    };
    sb.addEventListener('updateend', pump);
    timer = setInterval(() => {
      if (!alive()) return;
      const dt = (performance.now() - t0) / 1000; t0 = performance.now();
      const mbps = (bytes * 8 / dt / 1e6).toFixed(1); bytes = 0;
      const rec = recoveries ? ' · recovered ' + recoveries + 'x (' + lastErr + ')' : '';
      if (!v.buffered.length) {
        if (!recoveries) setBadge('wait', 'CONNECTING');
        stat.textContent = '等 keyframe… ' + mbps + ' Mbps' + rec;
        return;
      }
      const end = v.buffered.end(v.buffered.length - 1), lag = end - v.currentTime;
      // r85: r84 waited for lag > 4.35 s before seeking and used
      // playbackRate 1.25; on iPhone the picture froze ~10 s in at
      // lag 4.4 s (CATCHING UP). Seek to the live edge much earlier,
      // cap the catch-up rate, and watchdog a frozen playhead.
      if (Math.abs(v.currentTime - lastCt) < 0.01 && !v.paused && lag > 0.8) stallTicks++;
      else stallTicks = 0;
      lastCt = v.currentTime;
      if (stallTicks >= 8) { fail('playhead stalled'); return; }
      // r86: seeking into the middle of a GOP at 864p120 makes the
      // decoder churn through dependent frames and lag regrows;
      // reconnecting starts clean on a fresh keyframe with an empty
      // buffer, bounding delay. Small lag: gentle rate nudge only,
      // never above 1.05 muted / 1.0 with sound, never slow down.
      if (lag > 2.5) lagTicks++; else lagTicks = 0;
      if (lagTicks >= 2 || qBytes > 2e6) {
        fail('lag ' + Math.round(lag * 1000) + 'ms q' + Math.round(qBytes / 1024) + 'KB');
        return;
      }
      if (stallTicks >= 4) {
        v.currentTime = Math.max(v.buffered.start(0), end - TARGET);
        v.playbackRate = 1; seeks++; stallTicks = 0;
      }
      else if (!v.muted) v.playbackRate = 1;
      else if (lag > TARGET + 0.6) v.playbackRate = 1.05;
      else if (lag > TARGET * 1.5) v.playbackRate = 1.02;
      else v.playbackRate = 1;
      if (v.paused) {
        v.play().catch(() => {});
        setBadge('wait', 'PAUSED');
      } else if (lag > TARGET + 0.6) setBadge('wait', 'CATCHING UP');
      else { setBadge('live', 'LIVE'); msg.textContent = ''; }
      stat.textContent = mbps + ' Mbps · 落後 live 約 ' + Math.round(lag * 1000) + ' ms' +
        (v.videoWidth ? ' · ' + v.videoWidth + 'x' + v.videoHeight : '') +
        (v.muted ? ' · 靜音' : ' · 有聲') +
        (seeks ? ' · seek ' + seeks + 'x' : '') +
        ' · q' + Math.round(qBytes / 1024) + 'KB' +
        ' · rs' + v.readyState + ' · ' + quality() + rec;
    }, 500);
    try {
      for (;;) {
        const r = await fetch('/stream.mp4', { cache: 'no-store', signal: ctl.signal });
        if (r.status === 503) {
          // Single viewer slot held (another player, or a stale one the
          // goggles have not preempted yet): wait and retry in place.
          busy503++;
          setBadge('wait', 'BUSY');
          msg.textContent = 'viewer 名額被佔用（503 x' + busy503 +
            '），關掉其他播放器後自動接上…';
          await new Promise(res => setTimeout(res, 1500));
          if (!alive()) return;
          continue;
        }
        if (!r.ok || !r.body) { fail('HTTP ' + r.status); return; }
        busy503 = 0;
        const rd = r.body.getReader();
        for (;;) {
          const { done, value } = await rd.read();
          if (done || !alive()) break;
          bytes += value.length; qBytes += value.length; q.push(value); pump();
        }
        break;
      }
    } catch (e) { if (!alive()) return; }
    fail('stream ended');
  });
}
if (!MS) {
  setBadge('off', 'NO VIDEO');
  msg.textContent = '此瀏覽器沒有 Media Source（iPhone 需 iOS 17.1 以上）。';
  stat.textContent = '';
} else if (!TYPE) {
  setBadge('off', 'NO VIDEO');
  msg.textContent = '此瀏覽器不支援 H.265 (hvc1) MSE，請改用 app 或 VLC。';
  stat.textContent = '';
} else {
  open();
}
</script>
</body></html>
)CX10HTML";
}  // namespace cx10_web_player
