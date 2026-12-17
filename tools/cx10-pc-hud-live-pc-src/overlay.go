package main

// Live overlay rendering at the decoded frame size (1280x720
// default since v7, 1920x1080 after R). Layout scales from the 1920x1080
// design size, so HUD size/font/shadow match the goggles at 1080p.
// Canopy panels reuse the goggles layout ported in canopy.go (same
// code as the PC HUD compose tool, so size/font/shadow match the
// goggles); ARENA bars/rows are drawn flat at the panel sides.
// The result is RGBA; sparsePixels compacts it so compositing a
// 60 fps frame only touches non-transparent pixels.

import "math"

// renderLive draws one HUD overlay. pkt may be nil (waiting for HUD);
// statusLine is drawn at the bottom when non-empty.
func (r *renderer) renderLive(w, h int, pkt *hudPacket, showBF bool, statusLine string) []byte {
	return r.renderLiveAlarm(w, h, pkt, showBF, statusLine, "", nil, true)
}

// renderLiveAlarm additionally draws the low-value alarm banner
// (flashing red strip, top centre) and, when settingsLines is
// non-nil, the A-key alarm settings panel.
func (r *renderer) renderLiveAlarm(w, h int, pkt *hudPacket, showBF bool, statusLine, alarmBanner string, settingsLines []string, flashOn bool) []byte {
	c := r.canvas(w, h)
	textScale := 1.0
	theme := 0
	var hud *hudData
	if pkt != nil {
		hud = pkt.hud
	}
	if hud != nil {
		if hud.textScale > 0 {
			textScale = float64(hud.textScale) / 10
		}
		if hud.theme >= 0 && hud.theme < len(hudThemes) {
			theme = hud.theme
		}
	}
	th := hudThemes[theme]
	if hud != nil && hud.enabled {
		if hud.arenaStyle != 0 {
			r.drawArenaPanel(c, hud, true, textScale)
			r.drawArenaPanel(c, hud, false, textScale)
		} else {
			r.drawCanopyPanel(c, hud, true, textScale)
			r.drawCanopyPanel(c, hud, false, textScale)
		}
		if hud.showStatus {
			title := "KESTREL"
			r.canvasText(c, title, (float64(w)-r.canvasAdvance(title, 48, textScale))/2,
				float64(h)*0.39, 48*float64(h)/1080, th.text, 0.9, textScale)
			r.canvasText(c, hud.status, (float64(w)-r.canvasAdvance(hud.status, 20, textScale))/2,
				float64(h)*0.44, 20*float64(h)/1080, th.quiet, 1, textScale)
		}
	}
	if pkt != nil && pkt.clock != "" {
		size := 24 * float64(h) / 1080
		r.canvasText(c, pkt.clock, (float64(w)-r.canvasAdvance(pkt.clock, size, textScale))/2,
			36*float64(h)/1080, size, th.text, 0.9, textScale)
	}
	if showBF && pkt != nil && pkt.osdFresh && pkt.grid != nil {
		c.drawBF(r.bf, pkt.grid)
	}
	if alarmBanner != "" {
		size := 34 * float64(h) / 1080
		alpha := 235
		if !flashOn {
			alpha = 110
		}
		y0 := int(64 * float64(h) / 1080)
		y1 := y0 + int(size*1.7)
		for y := y0; y < y1 && y < h; y++ {
			for x := 0; x < w; x++ {
				c.blend(x, y, 176, 0, 32, uint8(alpha))
			}
		}
		r.canvasText(c, alarmBanner,
			(float64(w)-r.canvasAdvance(alarmBanner, size, 1))/2,
			float64(y0)+size*1.25, size, rgb{1, 1, 1}, 1, 1)
	}
	if settingsLines != nil {
		size := 26 * float64(h) / 1080
		lineH := size * 1.45
		boxW := float64(w) * 0.72
		boxH := lineH*float64(len(settingsLines)) + size
		x0 := (float64(w) - boxW) / 2
		y0 := (float64(h) - boxH) / 2
		for y := int(y0); y < int(y0+boxH) && y < h; y++ {
			for x := int(x0); x < int(x0+boxW) && x < w; x++ {
				c.blend(x, y, 4, 18, 32, 225)
			}
		}
		for i, line := range settingsLines {
			col := th.text
			if i == 0 {
				col = rgb{1, 0.45, 0.45}
			}
			r.canvasText(c, line, x0+size*0.7,
				y0+size+lineH*float64(i), size, col, 1, 1)
		}
	}
	if statusLine != "" {
		size := 20 * float64(h) / 1080
		// Dark backing strip so the line stays readable over video.
		for y := h - int(size*1.9); y < h; y++ {
			for x := 0; x < w; x++ {
				c.blend(x, y, 0, 0, 0, 140)
			}
		}
		r.canvasText(c, statusLine, 12*float64(w)/1920,
			float64(h)-size*0.55, size, th.text, 1, 1)
	}
	return c.px
}

// drawArenaPanel draws ARENA/ARENA FULL bars and rows flat along one
// side. Arena y/size are world units; map them onto the lower half
// like the Android overlay does.
func (r *renderer) drawArenaPanel(c *canvas, hud *hudData, left bool, textScale float64) {
	idx := 1
	if left {
		idx = 0
	}
	ap := &hud.arenaPanels[idx]
	w, h := float64(c.w), float64(c.h)
	panelW := w * 0.24
	x0 := 0.0
	if !left {
		x0 = w - panelW
	}
	for _, bar := range ap.bars {
		y := h*0.55 + float64(bar.y)*h*0.3
		bh := math.Max(3, float64(bar.height)*h*0.3)
		x := x0
		for _, part := range bar.parts {
			pw := float64(part.value) * panelW
			col := rgb{float64(part.r), float64(part.g), float64(part.b)}
			for yy := int(y); yy < int(y+bh); yy++ {
				for xx := int(x); xx < int(x+pw); xx++ {
					c.blendA(xx, yy, col, 0.85)
				}
			}
			x += pw
		}
	}
	for _, row := range ap.rows {
		y := h*0.55 + float64(row.y)*h*0.3
		size := math.Max(10, float64(row.size)*h)
		lead := row.lead
		text := row.text
		x := x0 + 8
		if lead.text != "" {
			col := rgb{float64(lead.r), float64(lead.g), float64(lead.b)}
			r.canvasText(c, lead.text, x, y, size, col, 1, textScale)
			x += r.canvasAdvance(lead.text, size, textScale) + 6
		}
		if text.text != "" {
			col := rgb{float64(text.r), float64(text.g), float64(text.b)}
			r.canvasText(c, text.text, x, y, size, col, 1, textScale)
		}
	}
}

// sparsePixel is one non-transparent overlay pixel (BGRA frame order
// is applied at composite time).
type sparsePixel struct {
	idx     int // pixel index in the frame
	r, g, b uint8
	a       uint8
}

func sparsePixels(rgba []byte) []sparsePixel {
	return sparsePixelsInto(rgba, nil)
}

// sparsePixelsInto reuses dst's capacity: at the 10 Hz HUD rate
// a fresh slice + canvas per render was tens of MB/s of
// allocation and GC pauses on the N3450 (v7 stutter fix).
func sparsePixelsInto(rgba []byte, dst []sparsePixel) []sparsePixel {
	out := dst[:0]
	for i := 0; i+3 < len(rgba); i += 4 {
		if rgba[i+3] == 0 {
			continue
		}
		out = append(out, sparsePixel{i / 4, rgba[i], rgba[i+1], rgba[i+2], rgba[i+3]})
	}
	return out
}

// compositeBGRA alpha-blends the sparse overlay over a BGRA frame
// in place.
func compositeBGRA(frame []byte, overlay []sparsePixel) {
	for _, p := range overlay {
		i := p.idx * 4
		if i+3 >= len(frame) {
			continue
		}
		a := int(p.a)
		ia := 255 - a
		frame[i] = uint8((int(p.b)*a + int(frame[i])*ia) / 255)
		frame[i+1] = uint8((int(p.g)*a + int(frame[i+1])*ia) / 255)
		frame[i+2] = uint8((int(p.r)*a + int(frame[i+2])*ia) / 255)
		frame[i+3] = 255
	}
}

// letterboxRect fits a fw x fh frame into a cw x ch client area,
// centred. Pure for tests; the Windows paint path uses it so a
// wrong rectangle cannot silently draw off-window.
func letterboxRect(cw, ch, fw, fh int) (dx, dy, dw, dh int) {
	if cw <= 0 || ch <= 0 || fw <= 0 || fh <= 0 {
		return 0, 0, 0, 0
	}
	dw, dh = cw, cw*fh/fw
	if dh > ch {
		dh = ch
		dw = ch * fw / fh
	}
	if dw <= 0 {
		dw = 1
	}
	if dh <= 0 {
		dh = 1
	}
	return (cw - dw) / 2, (ch - dh) / 2, dw, dh
}
