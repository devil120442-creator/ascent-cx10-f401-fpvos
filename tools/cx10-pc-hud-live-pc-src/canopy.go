package main

// Goggles canopy layout, ported 1:1 from kestrel-gnd so the PC composite
// matches what the goggles show (and what the in-goggles gallery export
// burns in):
//   - render/software/canopy.hpp: frame/project/text_quad geometry
//     (1200x620 mockup, 0.26 rad panel yaw, 3.4 degree slant)
//   - hud/lvgl/hud_view.cpp: panel composition (wedge ground, rails,
//     segmented tracks, primary/secondary/state/detail rows)
//   - hud/lvgl/perspective_text.cpp + render/software/projective.hpp:
//     glyph strip rasterize + exact homography warp
//   - hud/lvgl/assetgen.cpp: wedge alpha mask bake
//   - hud/hud_theme.cpp: theme colours (index from hud_v1)
// The previous flat bottom-corner panels overlapped each other and the
// Betaflight grid; they were not the goggles layout.

import (
	"math"
)

type rgb [3]float64

var hudThemes = []struct{ text, data, accent, ground, quiet rgb }{
	{rgb{1, 1, 1}, rgb{0, 0.90, 1}, rgb{0.70, 1, 0}, rgb{0.024, 0.125, 0.200}, rgb{0.55, 0.62, 0.70}},             // KESTREL
	{rgb{1, 0.96, 0.90}, rgb{1, 0.69, 0.13}, rgb{1, 0.42, 0.10}, rgb{0.102, 0.055, 0.024}, rgb{0.70, 0.63, 0.56}}, // EMBER
	{rgb{1, 1, 1}, rgb{0.56, 0.83, 1}, rgb{0, 0.90, 1}, rgb{0.024, 0.094, 0.169}, rgb{0.58, 0.66, 0.74}},          // ICE
	{rgb{1, 1, 1}, rgb{0.81, 0.85, 0.87}, rgb{1, 1, 1}, rgb{0.063, 0.075, 0.078}, rgb{0.50, 0.54, 0.56}},          // MONO
	{rgb{1, 1, 1}, rgb{0.49, 0.77, 1}, rgb{0.83, 0.42, 1}, rgb{0.090, 0.031, 0.169}, rgb{0.62, 0.58, 0.72}},       // VIOLET
}

const (
	kBleed     = 60.0
	kSlantRad  = 0.05934
	kDrop      = 12.0
	kTextBig   = 0.185
	kTextUnit  = 0.082
	kTextSmall = 0.055
	kTextRow   = 0.058
	kTextLabel = 0.040
	kTextState = 0.125
	kFontPx    = 40.0
	kCellH     = 64.0
	kBaseline  = 48.0
)

var (
	kWedgeX   = []float64{-kBleed, 156, 252, 300}
	kWedgeTop = []float64{462, 462, 462, 526}
	kWedgeBot = []float64{590, 590, 590, 526}
	kWedgeA   = []float64{0.66, 0.34, 0.11, 0}
)

type canopyFrame struct{ sd, UX, U, LX, RX, BY float64 }

func (f canopyFrame) my(y float64) float64  { return f.BY + (620-kDrop-y)*f.U }
func (f canopyFrame) lxo(x float64) float64 { return f.LX + x*f.UX }
func (f canopyFrame) rxo(x float64) float64 { return f.RX - x*f.UX }

func makeCanopyFrame(frustumW, frustumH, overscan, s, depth float64) canopyFrame {
	const kTilt = 0.26
	ct, st := math.Cos(kTilt), math.Sin(kTilt)
	targetX := frustumW - overscan
	ex := targetX * depth / (ct*depth + targetX*st)
	mag := depth / (depth - st*ex)
	base := frustumH * 2 / 620
	return canopyFrame{
		sd: s,
		UX: frustumW * 2 / 1200 * s / mag,
		U:  base * s / mag,
		LX: -ex, RX: ex,
		BY: (-frustumH + overscan) / mag,
	}
}

func screenFrame(w, h int) canopyFrame {
	fh := math.Tan(0.785/2) * 3.2
	return makeCanopyFrame(fh*float64(w)/float64(h), fh, 0.02, 1, 3.2)
}

type point struct{ x, y float64 }

func projectWorld(w, h int, left bool, x, y float64) point {
	const depth = 3.2
	fh := math.Tan(0.785/2) * depth
	fw := fh * float64(w) / float64(h)
	f := makeCanopyFrame(fw, fh, 0.02, 1, depth)
	var px float64
	if left {
		px = f.lxo(56)
	} else {
		px = f.rxo(56)
	}
	py := f.my(502)
	angle := kSlantRad
	if !left {
		angle = -kSlantRad
	}
	dx, dy := x-px, y-py
	sx := px + dx*math.Cos(angle) - dy*math.Sin(angle)
	sy := py + dx*math.Sin(angle) + dy*math.Cos(angle)
	yaw := 0.26
	if !left {
		yaw = -0.26
	}
	mag := depth / (depth + sx*math.Sin(yaw))
	return point{
		float64(w) * (0.5 + sx*math.Cos(yaw)*mag/(2*fw)),
		float64(h) * (0.5 - sy*mag/(2*fh)),
	}
}

func project(w, h int, left bool, x, y float64) point {
	f := screenFrame(w, h)
	if left {
		return projectWorld(w, h, left, f.lxo(x), f.my(y))
	}
	return projectWorld(w, h, left, f.rxo(x), f.my(y))
}

// textQuad: TL, TR, BR, BL (canopy::text_quad).
func textQuad(w, h int, left bool, x, y, scale, bitmapWidth, advance float64, rightAlign bool) [4]point {
	f := screenFrame(w, h)
	var wx float64
	if left {
		wx = f.lxo(x)
	} else {
		wx = f.rxo(x)
	}
	if rightAlign {
		wx -= advance * scale / kCellH
	}
	wy := f.my(y)
	ww := bitmapWidth * scale / kCellH
	return [4]point{
		projectWorld(w, h, left, wx, wy+scale),
		projectWorld(w, h, left, wx+ww, wy+scale),
		projectWorld(w, h, left, wx+ww, wy),
		projectWorld(w, h, left, wx, wy),
	}
}

// --- canvas primitives (alpha 0..1) ---

func (c *canvas) blendA(x, y int, col rgb, alpha float64) {
	if alpha <= 0 {
		return
	}
	if alpha > 1 {
		alpha = 1
	}
	c.blend(x, y,
		uint8(math.Round(col[0]*255)),
		uint8(math.Round(col[1]*255)),
		uint8(math.Round(col[2]*255)),
		uint8(math.Round(alpha*255)))
}

func (c *canvas) fillTri(p0, p1, p2 point, col rgb, alpha float64) {
	minX := int(math.Floor(math.Min(p0.x, math.Min(p1.x, p2.x))))
	maxX := int(math.Ceil(math.Max(p0.x, math.Max(p1.x, p2.x))))
	minY := int(math.Floor(math.Min(p0.y, math.Min(p1.y, p2.y))))
	maxY := int(math.Ceil(math.Max(p0.y, math.Max(p1.y, p2.y))))
	det := (p1.y-p2.y)*(p0.x-p2.x) + (p2.x-p1.x)*(p0.y-p2.y)
	if math.Abs(det) < 1e-9 {
		return
	}
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			u := ((p1.y-p2.y)*(px-p2.x) + (p2.x-p1.x)*(py-p2.y)) / det
			v := ((p2.y-p0.y)*(px-p2.x) + (p0.x-p2.x)*(py-p2.y)) / det
			if u < 0 || v < 0 || u+v > 1 {
				continue
			}
			c.blendA(x, y, col, alpha)
		}
	}
}

func (c *canvas) drawLine(p1, p2 point, width float64, col rgb, alpha float64) {
	minX := int(math.Floor(math.Min(p1.x, p2.x) - width))
	maxX := int(math.Ceil(math.Max(p1.x, p2.x) + width))
	minY := int(math.Floor(math.Min(p1.y, p2.y) - width))
	maxY := int(math.Ceil(math.Max(p1.y, p2.y) + width))
	dx, dy := p2.x-p1.x, p2.y-p1.y
	len2 := dx*dx + dy*dy
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			t := 0.0
			if len2 > 0 {
				t = math.Max(0, math.Min(1, ((px-p1.x)*dx+(py-p1.y)*dy)/len2))
			}
			ex, ey := p1.x+t*dx-px, p1.y+t*dy-py
			if ex*ex+ey*ey <= width*width/4 {
				c.blendA(x, y, col, alpha)
			}
		}
	}
}

// --- text: rasterize strip + homography warp (projective.hpp) ---

func (f *fontAtlas) rasterize(text string) (int, int, []uint8) {
	idx := f.indices(text)
	width := (int(math.Ceil(f.advance(text)+6)) + 15) &^ 15
	if width < 1 {
		width = 16
	}
	out := make([]uint8, width*f.cell)
	var cursor int64
	for i, gi := range idx {
		gl := f.glyphs[gi]
		pos := float64(cursor) / 64
		x0 := int(math.Floor(pos))
		frac := pos - float64(x0)
		for y := 0; y < f.cell; y++ {
			for x := 0; x < gl.width; x++ {
				a := int(gl.ink[y*gl.width+x])
				if a == 0 {
					continue
				}
				for d := 0; d < 2; d++ {
					dest := x0 + x + d
					if dest < 0 || dest >= width {
						continue
					}
					w := 1 - frac
					if d == 1 {
						w = frac
					}
					p := &out[y*width+dest]
					v := int(*p) + int(math.Round(float64(a)*w))
					if v > 255 {
						v = 255
					}
					*p = uint8(v)
				}
			}
		}
		cursor += int64(gl.advance)
		if i+1 < len(idx) {
			cursor += int64(f.kerning[gi*len(f.glyphs)+idx[i+1]])
		}
	}
	return width, f.cell, out
}

func (c *canvas) warpText(quad [4]point, sw, sh int, src []uint8, col rgb, alpha float64) {
	if alpha <= 0 || sw <= 0 || sh <= 0 {
		return
	}
	q := quad
	dx1, dx2 := q[1].x-q[2].x, q[3].x-q[2].x
	dy1, dy2 := q[1].y-q[2].y, q[3].y-q[2].y
	dx3 := q[0].x - q[1].x + q[2].x - q[3].x
	dy3 := q[0].y - q[1].y + q[2].y - q[3].y
	det := dx1*dy2 - dx2*dy1
	if math.Abs(det) < 1e-12 {
		return
	}
	g := (dx3*dy2 - dx2*dy3) / det
	hh := (dx1*dy3 - dx3*dy1) / det
	m := [9]float64{
		q[1].x - q[0].x + g*q[1].x, q[3].x - q[0].x + hh*q[3].x, q[0].x,
		q[1].y - q[0].y + g*q[1].y, q[3].y - q[0].y + hh*q[3].y, q[0].y,
		g, hh, 1,
	}
	inv := [9]float64{
		m[4]*m[8] - m[5]*m[7], m[2]*m[7] - m[1]*m[8], m[1]*m[5] - m[2]*m[4],
		m[5]*m[6] - m[3]*m[8], m[0]*m[8] - m[2]*m[6], m[2]*m[3] - m[0]*m[5],
		m[3]*m[7] - m[4]*m[6], m[1]*m[6] - m[0]*m[7], m[0]*m[4] - m[1]*m[3],
	}
	minX, maxX := q[0].x, q[0].x
	minY, maxY := q[0].y, q[0].y
	for _, p := range q {
		minX, maxX = math.Min(minX, p.x), math.Max(maxX, p.x)
		minY, maxY = math.Min(minY, p.y), math.Max(maxY, p.y)
	}
	x0 := int(math.Floor(math.Max(0, minX)))
	y0 := int(math.Floor(math.Max(0, minY)))
	x1 := int(math.Ceil(math.Min(float64(c.w), maxX)))
	y1 := int(math.Ceil(math.Min(float64(c.h), maxY)))
	at := func(x, y int) float64 {
		if x < 0 || y < 0 || x >= sw || y >= sh {
			return 0
		}
		return float64(src[y*sw+x])
	}
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			den := inv[6]*px + inv[7]*py + inv[8]
			if math.Abs(den) < 1e-12 {
				continue
			}
			u := (inv[0]*px + inv[1]*py + inv[2]) / den
			v := (inv[3]*px + inv[4]*py + inv[5]) / den
			if u < 0 || u > 1 || v < 0 || v > 1 {
				continue
			}
			sx, sy := u*float64(sw)-0.5, v*float64(sh)-0.5
			ix, iy := int(math.Floor(sx)), int(math.Floor(sy))
			fx, fy := sx-float64(ix), sy-float64(iy)
			a := (at(ix, iy)*(1-fx)+at(ix+1, iy)*fx)*(1-fy) +
				(at(ix, iy+1)*(1-fx)+at(ix+1, iy+1)*fx)*fy
			if a > 0 {
				c.blendA(x, y, col, alpha*a/255)
			}
		}
	}
}

// panelText mirrors PerspectiveText::panel (design coords, mockup px).
func (r *renderer) panelText(c *canvas, text string, left bool, x, y, size float64,
	rightAlign bool, col rgb, alpha, textScale float64) {
	if text == "" || alpha <= 0 {
		return
	}
	size *= textScale
	bitmapWidth := float64((int(math.Ceil(r.font.advance(text)+6)) + 15) &^ 15)
	quad := textQuad(c.w, c.h, left, x, y, size, bitmapWidth, r.font.advance(text), rightAlign)
	sw, sh, src := r.font.rasterize(text)
	c.warpText(quad, sw, sh, src, col, alpha)
}

func (r *renderer) designAdvance(c *canvas, text string, size, textScale float64) float64 {
	return r.font.advance(text) * size * textScale / (kCellH * screenFrame(c.w, c.h).UX)
}

// canvasText mirrors PerspectiveText::canvas (flat, pixel size at 1080p).
func (r *renderer) canvasText(c *canvas, text string, x, baseline, pixels float64,
	col rgb, alpha, textScale float64) {
	if text == "" || alpha <= 0 {
		return
	}
	pixels *= textScale
	pf := pixels / kFontPx
	w := float64((int(math.Ceil(r.font.advance(text)+6))+15)&^15) * pf
	top := baseline - kBaseline*pf
	h := kCellH * pf
	quad := [4]point{{x, top}, {x + w, top}, {x + w, top + h}, {x, top + h}}
	sw, sh, src := r.font.rasterize(text)
	c.warpText(quad, sw, sh, src, col, alpha)
}

func (r *renderer) canvasAdvance(text string, pixels, textScale float64) float64 {
	return r.font.advance(text) * pixels * textScale / kFontPx
}

// --- wedge ground mask (assetgen bake, cached per size/side) ---

type wedgeMask struct {
	x0, y0, w, h int
	mask         []uint8
}

func bakeWedge(w, h int, left bool) *wedgeMask {
	type vertex struct {
		p     point
		alpha float64
	}
	var top, bottom [4]vertex
	minX, minY := float64(w), float64(h)
	maxX, maxY := 0.0, 0.0
	for i := 0; i < 4; i++ {
		top[i] = vertex{project(w, h, left, kWedgeX[i], kWedgeTop[i]), kWedgeA[i]}
		bottom[i] = vertex{project(w, h, left, kWedgeX[i], kWedgeBot[i]), kWedgeA[i]}
		for _, v := range []vertex{top[i], bottom[i]} {
			minX, maxX = math.Min(minX, v.p.x), math.Max(maxX, v.p.x)
			minY, maxY = math.Min(minY, v.p.y), math.Max(maxY, v.p.y)
		}
	}
	x0 := int(math.Max(0, math.Floor(minX)-1))
	y0 := int(math.Max(0, math.Floor(minY)-1))
	mw := int(math.Min(float64(w), math.Ceil(maxX)+1)) - x0
	mh := int(math.Min(float64(h), math.Ceil(maxY)+1)) - y0
	if mw <= 0 || mh <= 0 {
		return &wedgeMask{}
	}
	sample := func(a, b, cc vertex, x, y float64) float64 {
		det := (b.p.y-cc.p.y)*(a.p.x-cc.p.x) + (cc.p.x-b.p.x)*(a.p.y-cc.p.y)
		if math.Abs(det) < 0.0001 {
			return 0
		}
		u := ((b.p.y-cc.p.y)*(x-cc.p.x) + (cc.p.x-b.p.x)*(y-cc.p.y)) / det
		v := ((cc.p.y-a.p.y)*(x-cc.p.x) + (a.p.x-cc.p.x)*(y-cc.p.y)) / det
		ww := 1 - u - v
		if u < 0 || v < 0 || ww < 0 {
			return 0
		}
		return u*a.alpha + v*b.alpha + ww*cc.alpha
	}
	mask := make([]uint8, mw*mh)
	for y := 0; y < mh; y++ {
		for x := 0; x < mw; x++ {
			alpha := 0.0
			for _, dy := range []float64{0.25, 0.75} {
				for _, dx := range []float64{0.25, 0.75} {
					a := 0.0
					for i := 0; i < 3; i++ {
						a = math.Max(a, sample(top[i], bottom[i], top[i+1], float64(x0+x)+dx, float64(y0+y)+dy))
						a = math.Max(a, sample(bottom[i], bottom[i+1], top[i+1], float64(x0+x)+dx, float64(y0+y)+dy))
					}
					alpha += a / 4
				}
			}
			mask[y*mw+x] = uint8(math.Max(0, math.Min(255, alpha*255)))
		}
	}
	return &wedgeMask{x0, y0, mw, mh, mask}
}

func (r *renderer) wedge(w, h int, left bool) *wedgeMask {
	if r.wedges == nil {
		r.wedges = map[[3]int]*wedgeMask{}
	}
	key := [3]int{w, h, 0}
	if left {
		key[2] = 1
	}
	if m, ok := r.wedges[key]; ok {
		return m
	}
	m := bakeWedge(w, h, left)
	r.wedges[key] = m
	return m
}

// --- panel composition (hud_view.cpp HudView::panel/track) ---

func (r *renderer) track(c *canvas, left bool, start, end, y, height float64,
	segments int, level float64, col rgb, alpha, block float64) {
	pitch := (end - start) / (float64(segments) * (1 - 0.32/2))
	cursor := start
	shown := int(math.Max(0, math.Min(float64(segments), math.Floor(level*float64(segments)+0.5))))
	revealed := int(math.Max(0, math.Min(float64(segments), math.Floor(block*float64(segments)+0.5))))
	for i := 0; i < segments && i < revealed; i++ {
		factor := 1 - 0.32*float64(i)/math.Max(1, float64(segments-1))
		step := pitch * factor
		width := step * 10 / 13
		p0 := project(c.w, c.h, left, cursor, y-height*factor)
		p1 := project(c.w, c.h, left, cursor+width, y-height*factor)
		p2 := project(c.w, c.h, left, cursor+width, y)
		p3 := project(c.w, c.h, left, cursor, y)
		a := 0.12
		if i < shown {
			a = 0.7 + 0.3*(1-float64(i)/float64(segments))
		}
		c.fillTri(p0, p1, p2, col, a*alpha)
		c.fillTri(p0, p2, p3, col, a*alpha)
		cursor += step
	}
}

func (r *renderer) drawCanopyPanel(c *canvas, hud *hudData, left bool, textScale float64) {
	p := &hud.panels[0]
	if !left {
		p = &hud.panels[1]
	}
	if !p.visible {
		return
	}
	theme := hud.theme
	if theme < 0 || theme >= len(hudThemes) {
		theme = 0
	}
	th := hudThemes[theme]
	// Wedge ground.
	m := r.wedge(c.w, c.h, left)
	groundAlpha := float64(p.dim * p.shade)
	for y := 0; y < m.h; y++ {
		for x := 0; x < m.w; x++ {
			a := float64(m.mask[y*m.w+x]) / 255 * groundAlpha
			if a > 0 {
				c.blendA(m.x0+x, m.y0+y, th.ground, a)
			}
		}
	}
	frame := screenFrame(c.w, c.h)
	content := float64(p.dim * p.block)
	if left && !p.fresh {
		content *= 0.75
	}
	digitsWidth := func(value string, size float64) float64 {
		b := []byte(value)
		for i, ch := range b {
			if ch >= '0' && ch <= '9' {
				b[i] = '0'
			}
		}
		return r.designAdvance(c, string(b), size, textScale)
	}
	baseline := func(size float64) float64 { return 512 - (kTextBig-size)*0.25/frame.U }
	stateX := 150.0
	if left {
		stateX = 60
		primaryCol := th.text
		if p.primaryUnit == "" {
			primaryCol = th.quiet
		}
		r.panelText(c, p.primary, true, 14, 512, kTextBig, false, primaryCol, content, textScale)
		x := 14 + digitsWidth(p.primary, kTextBig)
		if p.primaryUnit != "" {
			r.panelText(c, p.primaryUnit, true, x, baseline(kTextUnit), kTextUnit, false, th.text, content*0.72, textScale)
			x += r.designAdvance(c, p.primaryUnit, kTextUnit, textScale)
		}
		if p.secondary != "" {
			x += 10 * frame.U / frame.UX
			r.panelText(c, "•", true, x, baseline(kTextUnit), kTextUnit, false, th.quiet, content, textScale)
			x += r.designAdvance(c, "•", kTextUnit, textScale) + 10*frame.U/frame.UX
			stateX = x
			r.panelText(c, p.secondary, true, x, baseline(kTextUnit), kTextUnit, false, th.text, content*0.82, textScale)
			x += digitsWidth(p.secondary, kTextUnit)
			r.panelText(c, p.secondaryUnit, true, x, baseline(kTextSmall), kTextSmall, false, th.text, content*0.72, textScale)
		}
	} else if p.primaryUnit != "" {
		r.panelText(c, p.primaryUnit, false, 14, baseline(kTextSmall), kTextSmall, true, th.text, content*0.72, textScale)
		r.panelText(c, p.primary, false, 14+r.designAdvance(c, p.primaryUnit, kTextSmall, textScale), 512, kTextBig, true, th.text, content, textScale)
	} else {
		r.panelText(c, p.primary, false, 14, 512, kTextBig, true, th.quiet, content, textScale)
	}
	if !left && p.secondary != "" {
		x := 14 + digitsWidth(p.primary, kTextBig) + r.designAdvance(c, p.primaryUnit, kTextSmall, textScale) + 10*frame.U/frame.UX
		r.panelText(c, "•", false, x, baseline(kTextUnit), kTextUnit, true, th.quiet, content, textScale)
		x += r.designAdvance(c, "•", kTextUnit, textScale) + 10*frame.U/frame.UX
		r.panelText(c, p.secondaryUnit, false, x, baseline(kTextSmall), kTextSmall, true, th.text, content*0.72, textScale)
		x += r.designAdvance(c, p.secondaryUnit, kTextSmall, textScale)
		r.panelText(c, p.secondary, false, x, baseline(kTextUnit), kTextUnit, true, th.text, content*0.82, textScale)
	}
	amber := rgb{1, 0.72, 0.15}
	red := rgb{1, 0.30, 0.25}
	alertColor := func(alert int, normal rgb) rgb {
		if alert == 2 {
			return red
		}
		if alert == 1 {
			return amber
		}
		return normal
	}
	if left && p.recordingText != "" {
		at := project(c.w, c.h, true, 14, 440)
		size := math.Max(4, float64(c.h)/120)
		for yy := int(at.y - size); yy < int(at.y); yy++ {
			for xx := int(at.x); xx < int(at.x+size); xx++ {
				c.blendA(xx, yy, red, 1)
			}
		}
		r.panelText(c, p.recordingText, true, 30, 442, kTextRow, false, red, 1, textScale)
	}
	stateWidth := r.designAdvance(c, p.state, kTextState, textScale)
	rest := rgb{0.663, 0.706, 0.741}
	for _, y := range []float64{456, 596} {
		reach := 252.0
		if !p.picked {
			reach = 252 * float64(p.rule)
		}
		for i := 0; i < 32; i++ {
			x0 := -kBleed + (252+kBleed)*float64(i)/32
			x1 := math.Min(reach, -kBleed+(252+kBleed)*float64(i+1)/32)
			if x1 <= x0 {
				continue
			}
			spans := [][2]float64{{x0, x1}}
			if p.state != "" && y == 456 {
				spans = [][2]float64{{x0, math.Min(x1, stateX-8)}, {math.Max(x0, stateX+stateWidth+10), x1}}
			}
			for _, span := range spans {
				if span[1] <= span[0] {
					continue
				}
				a := project(c.w, c.h, left, span[0], y)
				b := project(c.w, c.h, left, span[1], y)
				width := math.Max(1, float64(c.h)/360)
				col := rest
				alpha := 0.8 * float64(p.railDim)
				if p.picked {
					width = math.Max(2, float64(c.h)/270)
					alpha = 1
				}
				if p.picked || p.armed {
					col = th.accent
				}
				taper := math.Max(0, math.Min(1, (span[0]-126)/126))
				c.drawLine(a, b, width, col, (1-taper*taper)*alpha)
			}
		}
	}
	labelWidth := r.designAdvance(c, p.upperLabel, kTextLabel, textScale)
	if !left {
		labelWidth = math.Max(labelWidth, r.designAdvance(c, p.lowerLabel, kTextLabel, textScale))
	}
	start := 14 + labelWidth + 12
	r.panelText(c, p.upperLabel, left, 14, 527, kTextLabel, !left, th.text, content, textScale)
	r.panelText(c, p.lowerLabel, left, 14, 537, kTextLabel, !left, th.accent, content, textScale)
	r.track(c, left, start, 271, 525, 9, 20, float64(p.upperLevel), th.data, content, float64(p.block))
	lowerSegs := 7
	if left {
		lowerSegs = 20
	}
	r.track(c, left, start, 271, 534, 4, lowerSegs, float64(p.lowerLevel),
		alertColor(p.lowerAlert, th.accent), content, float64(p.block))
	if p.state != "" {
		col := th.quiet
		alpha := float64(p.stateOpacity)
		if left {
			if p.armed {
				col = th.accent
			}
			alpha = content * float64(p.stateOpacity)
		}
		r.panelText(c, p.state, left, stateX, 456+kTextState/frame.U/2, kTextState, !left, col, alpha, textScale)
	}
	if !hud.details {
		return
	}
	row := func(body, tail string, y float64, bodyCol, tailCol rgb) {
		if left {
			r.panelText(c, body, true, 14, y, kTextRow, false, bodyCol, content, textScale)
			r.panelText(c, tail, true, 14+r.designAdvance(c, body, kTextRow, textScale), y, kTextRow, false, tailCol, content, textScale)
		} else {
			r.panelText(c, tail, false, 14, y, kTextRow, true, tailCol, content, textScale)
			r.panelText(c, body, false, 14+r.designAdvance(c, tail, kTextRow, textScale), y, kTextRow, true, bodyCol, content, textScale)
		}
	}
	detail1Col := th.text
	if p.detail1Quiet {
		detail1Col = th.quiet
	}
	row(p.detail1, p.detail1Tail, 560, detail1Col, alertColor(p.detail1Alert, th.text))
	row(p.detail2, p.detail2Tail, 584, alertColor(p.detail2Alert, th.text), alertColor(p.supplyAlert, th.text))
}
