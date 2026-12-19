# Android v26 — TCP first, backlog cap (2026-12-19)

Candidate, not hardware-confirmed. Direct APK delivery, not DUMP.

## Field log (v25, Pad 5)
Encoder fallback worked (`no-low-latency(repeat+vbr)`,
OMX.qcom.video.encoder.hevc 1280x720@30). First session connected
but sent bytes stuck at 91KB while backlog grew to 195KB; later
attempts SYN-retried (rx=1-2, handshake never completed) while the
encoder kept queueing to 1463KB / 98 dropped. Goggles receiver
(pc_screen.cpp) serves one sender, listen backlog 1, idle timeout
10 s — a previous session still draining blocks new handshakes.

## Changes
- MainActivity: complete ARP+TCP handshake (awaitReady, 12 s)
  BEFORE starting capture/encoder. Timeout message tells the user
  to wait 10 s or toggle PC screen OFF/ON.
- ScreenStreamer: backlog drop threshold 1.2MB -> 256KB; units
  dropped while sink not ready; fresh keyframe drops queued stale
  units first.
- UsbNcmLink.send refuses to queue before established; describe()
  now shows queued/unacked/window/in-flight/ACK age.
- TcpClient: SYN offers MSS + Window Scale (shift 2); peer scale
  applied only when offered (RFC 7323); SYN retry 500 ms x20;
  RTO retransmits only the first unacked segment with
  500->2000 ms backoff (v25 resent the whole tail).

## Test
Install v26, goggles PC screen ON (USB live/gallery OFF), tap
screen button, allow capture. Expect "等待 TCP 連線完成" then
encoder start only after connected. If a previous session is
stuck, wait 10 s or toggle PC screen OFF/ON, then retry. Copy
diag log if it stalls; window/in-flight/ACK-age lines show
whether the receiver window closed or ACKs stopped.
