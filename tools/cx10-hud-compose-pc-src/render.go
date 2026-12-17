package main

// Overlay rendering. Canopy panels use the goggles layout ported in
// canopy.go (hud_view.cpp + canopy.hpp perspective). The Betaflight OSD
// grid uses the same glyph atlas and cell geometry as the goggles
// (hud/lvgl/betaflight.cpp: 53x20 cells of 36x54 design px on a 1920x1080
// canvas, x offset 6) but is OFF by default, matching the goggles where
// it is a setting (model bf_osd) the user has off; -bf / the GUI checkbox
// turns it on.

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"sort"
)

// Assets are gzip-embedded (see assets/NOTICE.txt for provenance/hashes).

//go:embed assets/betaflight.kui.gz
var bfAtlasGz []byte

//go:embed assets/canopy-font.kuf.gz
var canopyFontGz []byte

func gunzip(b []byte) ([]byte, error) {
	r, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}

type bfAtlas struct {
	gw, gh int
	pixels []uint32 // 512 glyphs, ARGB8888
}

func loadBF() (*bfAtlas, error) {
	b, err := gunzip(bfAtlasGz)
	if err != nil {
		return nil, err
	}
	if len(b) < 16 || string(b[:4]) != "KBF1" {
		return nil, fmt.Errorf("invalid Betaflight glyph atlas")
	}
	gw := int(binary.LittleEndian.Uint32(b[4:]))
	gh := int(binary.LittleEndian.Uint32(b[8:]))
	count := int(binary.LittleEndian.Uint32(b[12:]))
	if count != 512 || gw < 8 || gw > 72 || gh < 12 || gh > 108 || len(b) != 16+512*gw*gh*4 {
		return nil, fmt.Errorf("invalid Betaflight glyph atlas dimensions")
	}
	a := &bfAtlas{gw: gw, gh: gh, pixels: make([]uint32, 512*gw*gh)}
	for i := range a.pixels {
		a.pixels[i] = binary.LittleEndian.Uint32(b[16+i*4:])
	}
	return a, nil
}

type fontGlyph struct {
	code    uint32
	width   int
	advance int // 1/64 px
	ink     []uint8
}

type fontAtlas struct {
	pixels, cell, baseline int
	glyphs                 []fontGlyph
	kerning                []int16
}

func loadFont() (*fontAtlas, error) {
	b, err := gunzip(canopyFontGz)
	if err != nil {
		return nil, err
	}
	off := 0
	u32 := func() (uint32, error) {
		if off+4 > len(b) {
			return 0, fmt.Errorf("truncated HUD font atlas")
		}
		v := binary.LittleEndian.Uint32(b[off:])
		off += 4
		return v, nil
	}
	magic, err := u32()
	if err != nil || magic != 0x4649554b {
		return nil, fmt.Errorf("unsupported HUD font atlas")
	}
	if v, err := u32(); err != nil || v != 1 {
		return nil, fmt.Errorf("unsupported HUD font atlas version")
	}
	f := &fontAtlas{}
	for _, dst := range []*int{&f.pixels, &f.cell, &f.baseline} {
		v, err := u32()
		if err != nil {
			return nil, err
		}
		*dst = int(v)
	}
	count, err := u32()
	if err != nil || count < 2 || count > 1024 {
		return nil, fmt.Errorf("invalid HUD font glyph count")
	}
	for i := uint32(0); i < count; i++ {
		code, e1 := u32()
		width, e2 := u32()
		advance, e3 := u32()
		if e1 != nil || e2 != nil || e3 != nil || width < 1 || width > 192 {
			return nil, fmt.Errorf("invalid HUD font glyph metrics")
		}
		size := int(width) * f.cell
		if off+size > len(b) {
			return nil, fmt.Errorf("truncated HUD font bitmap")
		}
		ink := make([]uint8, size)
		copy(ink, b[off:off+size])
		off += size
		f.glyphs = append(f.glyphs, fontGlyph{code, int(width), int(advance), ink})
	}
	f.kerning = make([]int16, int(count)*int(count))
	for i := range f.kerning {
		if off+2 > len(b) {
			return nil, fmt.Errorf("truncated HUD font kerning")
		}
		f.kerning[i] = int16(binary.LittleEndian.Uint16(b[off:]))
		off += 2
	}
	return f, nil
}

func (f *fontAtlas) glyph(code uint32) int {
	i := sort.Search(len(f.glyphs), func(i int) bool { return f.glyphs[i].code >= code })
	if i < len(f.glyphs) && f.glyphs[i].code == code {
		return i
	}
	// fallback '?'
	j := sort.Search(len(f.glyphs), func(i int) bool { return f.glyphs[i].code >= '?' })
	if j < len(f.glyphs) {
		return j
	}
	return 0
}

func (f *fontAtlas) indices(text string) []int {
	var out []int
	for _, r := range text {
		out = append(out, f.glyph(uint32(r)))
	}
	return out
}

// advance in font px (unscaled)
func (f *fontAtlas) advance(text string) float64 {
	idx := f.indices(text)
	var w int64
	for i, gi := range idx {
		w += int64(f.glyphs[gi].advance)
		if i+1 < len(idx) {
			w += int64(f.kerning[gi*len(f.glyphs)+idx[i+1]])
		}
	}
	if w < 0 {
		w = 0
	}
	return float64(w) / 64
}

type canvas struct {
	w, h int
	px   []byte // RGBA
}

func newCanvas(w, h int) *canvas { return &canvas{w, h, make([]byte, w*h*4)} }

func (c *canvas) blend(x, y int, r, g, b, a uint8) {
	if x < 0 || y < 0 || x >= c.w || y >= c.h || a == 0 {
		return
	}
	i := (y*c.w + x) * 4
	ia := 255 - int(a)
	c.px[i] = uint8((int(r)*int(a) + int(c.px[i])*ia) / 255)
	c.px[i+1] = uint8((int(g)*int(a) + int(c.px[i+1])*ia) / 255)
	c.px[i+2] = uint8((int(b)*int(a) + int(c.px[i+2])*ia) / 255)
	c.px[i+3] = uint8(int(a) + int(c.px[i+3])*ia/255)
}

func (c *canvas) drawBF(a *bfAtlas, grid *[53 * 20]uint16) {
	cellW := float64(c.w) * 36 / 1920
	cellH := float64(c.h) * 54 / 1080
	for row := 0; row < 20; row++ {
		for col := 0; col < 53; col++ {
			glyph := grid[row*53+col]
			if glyph == 0 || glyph == 32 || int(glyph) >= 512 {
				continue
			}
			x0 := (6 + float64(col)*36) * float64(c.w) / 1920
			y0 := float64(row) * 54 * float64(c.h) / 1080
			dw, dh := int(math.Ceil(cellW)), int(math.Ceil(cellH))
			base := int(glyph) * a.gw * a.gh
			for dy := 0; dy < dh; dy++ {
				sy := dy * a.gh / dh
				for dx := 0; dx < dw; dx++ {
					sx := dx * a.gw / dw
					p := a.pixels[base+sy*a.gw+sx]
					alpha := uint8(p >> 24)
					if alpha == 0 {
						continue
					}
					c.blend(int(x0)+dx, int(y0)+dy, uint8(p>>16), uint8(p>>8), uint8(p), alpha)
				}
			}
		}
	}
}

type renderer struct {
	bf     *bfAtlas
	font   *fontAtlas
	wedges map[[3]int]*wedgeMask
}

func newRenderer() (*renderer, error) {
	bf, err := loadBF()
	if err != nil {
		return nil, err
	}
	font, err := loadFont()
	if err != nil {
		return nil, err
	}
	return &renderer{bf: bf, font: font}, nil
}

// render draws one overlay frame for a telemetry sample (hud may be nil),
// in the goggles layout: canopy panels (hud_view.cpp), status, clock
// (view.cpp: 24px at 36/1080), and - only when enabled, matching the
// goggles' Betaflight OSD setting which is off by default here - the
// Betaflight OSD grid.
func (r *renderer) render(w, h int, s *sample, hud *hudData, frameUs uint64) []byte {
	c := newCanvas(w, h)
	if s == nil {
		return c.px
	}
	textScale := 1.0
	theme := 0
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
		r.drawCanopyPanel(c, hud, true, textScale)
		r.drawCanopyPanel(c, hud, false, textScale)
		if hud.showStatus {
			title := "KESTREL"
			r.canvasText(c, title, (float64(w)-r.canvasAdvance(title, 48, textScale))/2,
				float64(h)*0.39, 48*float64(h)/1080, th.text, 0.9, textScale)
			r.canvasText(c, hud.status, (float64(w)-r.canvasAdvance(hud.status, 20, textScale))/2,
				float64(h)*0.44, 20*float64(h)/1080, th.quiet, 1, textScale)
		}
	}
	if clock := s.text["clock"]; clock != "" {
		size := 24 * float64(h) / 1080
		r.canvasText(c, clock, (float64(w)-r.canvasAdvance(clock, size, textScale))/2,
			36*float64(h)/1080, size, th.text, 0.9, textScale)
	}
	r.drawTricks(c, s, frameUs, textScale)
	if *flagBFOSD && s.values["osd.fresh"] != 0 {
		c.drawBF(r.bf, &s.grid)
	}
	return c.px
}
