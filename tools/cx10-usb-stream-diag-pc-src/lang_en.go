//go:build en

package main

const (
	msgTitle       = " CX10 USB stream diagnostic one-click tool (read-only, not hardware-confirmed)"
	msgIntro       = " Prerequisites: r80, goggles on USB to PC, SYSTEM > USB stream ON, air unit linked with picture. Probes 192.168.3.1:22/:8080 and /stream.h265 bytes from the PC, then SSH-checks sockets/settings/log on the goggles; writes nothing. The stream fetch briefly takes the single viewer slot, then disconnects"
	msgPressEnter  = "Press Enter to close..."
	msgSummary     = "Verdict"
	msgDone        = "Done, send this log back:"
	msgWorksUsePlayer = "Stream works: /stream.h265 delivers bytes with an IDR keyframe. A browser cannot play raw Annex-B H.265, so a blank page is expected; open http://192.168.3.1:8080/stream.h265 in ffplay or VLC"
	msgNoKeyframe  = "Root page answers but the stream sends headers and no bytes: no keyframe. Confirm the air unit is linked and the goggles show picture; close any earlier ffplay/VLC/browser tab (single viewer slot held), then retry"
	msgStreamNoHeader = "Root page answers but /stream.h265 sends no header at all: server stuck or viewer slot held. Close all players/tabs, toggle USB stream OFF then ON, rerun this tool, send the log back"
	msgNotListening = "SSH works but :8080 does not: the stream server is not listening. Confirm SYSTEM > USB stream is really ON; if it is, the server may be silently retrying bind() on 192.168.3.1 (r80 logs no bind error). See the netstat and kestrel log sections, send the log back"
	msgPCNotOnUSBNet = "PC has no 192.168.3.x address and cannot reach the goggles: the PC is not on the USB network. Try another USB cable/port (data cable), check the Windows USB network adapter appears and gets a 192.168.3.x address, turn VPN off"
	msgGogglesUnreachable = "PC has a 192.168.3.x address but goggles :22/:8080 are unreachable: goggles off, USB gadget not up, or another network owns 192.168.3.0/24. Replug USB, reboot the goggles, rerun"
	msgInconclusive = "Inconclusive: not enough evidence to classify; send the log back, do not rerun repeatedly"
)
