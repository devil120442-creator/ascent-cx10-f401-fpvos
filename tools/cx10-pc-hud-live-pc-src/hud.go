package main

// Live HUD packet (r113, TS private PID 0x102): CX10HUD1 frame around
// the existing hud_v1 payload (hud_ipc::encode(HudData)), the 53x20
// Betaflight grid and the clock text. Same layout the Android v13 app
// parses (mobile-usb-stream HudData.java); current hud_v1 layout first,
// pre-rebase legacy layout as fallback. Little-endian throughout:
// flag = 1 byte, fraction = f32 in [0,1], text = u16 length + UTF-8.

import (
	"fmt"
	"math"
	"strings"
	"time"
)

type panel struct {
	visible, picked, fresh, armed        bool
	primaryBlinkDim, detail1Quiet        bool
	shade, rule, block, dim, railDim     float32
	upperLevel, lowerLevel, stateOpacity float32
	primary, primaryUnit                 string
	secondary, secondaryUnit             string
	state, stateOld                      string
	upperLabel, lowerLabel               string
	detail1, detail2                     string
	detail1Tail, detail2Tail             string
	recording, recDot, wifi, debug       bool
	recordingText, recFailed             string
	armFront                             float32
	detail1Alert, detail2Alert           int
	lowerAlert, supplyAlert              int
	primaryAlert, upperAlert, stateAlert int
}

type metric struct {
	id             int
	valid, metered bool
	level          float32
	label          string
	value          string
	unit           string
	scale          []string
}

type arenaSpan struct {
	text    string
	r, g, b float32
}

type arenaPart struct {
	value   float32
	r, g, b float32
}

type arenaBar struct {
	y, height float32
	parts     []arenaPart
}

type arenaRow struct {
	y, size    float32
	text, lead arenaSpan
}

type arenaPanel struct {
	bars []arenaBar
	rows []arenaRow
}

type hudData struct {
	enabled, details, showStatus bool
	theme                        int
	status                       string
	panels                       [2]panel
	simulated                    bool
	metrics                      []metric
	textScale                    int
	arenaStyle                   int // 0 canopy, 1 ARENA, 2 ARENA FULL
	arenaPanels                  [2]arenaPanel
}

// hudPacket is one decoded CX10HUD1 packet.
type hudPacket struct {
	sequence  uint32
	captureUs uint64
	ptsUs     int64 // TS PTS on the video timeline, -1 if none
	received  time.Time
	osdFresh  bool
	bfEnabled bool // Betaflight OSD on in the goggles
	clock     string
	grid      *[53 * 20]uint16
	hud       *hudData
}

type hudReader struct {
	b  []byte
	at int
}

func (r *hudReader) u(n int) (uint64, error) {
	if r.at+n > len(r.b) {
		return 0, fmt.Errorf("truncated HUD packet")
	}
	var v uint64
	for i := 0; i < n; i++ {
		v |= uint64(r.b[r.at+i]) << (8 * i)
	}
	r.at += n
	return v, nil
}

func (r *hudReader) flag() (bool, error) {
	v, err := r.u(1)
	if err != nil || v > 1 {
		return false, fmt.Errorf("invalid HUD flag")
	}
	return v == 1, nil
}

func (r *hudReader) fraction() (float32, error) {
	v, err := r.u(4)
	if err != nil {
		return 0, err
	}
	f := math.Float32frombits(uint32(v))
	if math.IsNaN(float64(f)) || f < 0 || f > 1 {
		return 0, fmt.Errorf("invalid HUD fraction")
	}
	return f, nil
}

func (r *hudReader) text() (string, error) {
	n, err := r.u(2)
	if err != nil || n > 128 || r.at+int(n) > len(r.b) {
		return "", fmt.Errorf("invalid HUD text length")
	}
	s := string(r.b[r.at : r.at+int(n)])
	r.at += int(n)
	if strings.IndexByte(s, 0) >= 0 {
		return "", fmt.Errorf("invalid HUD text")
	}
	return s, nil
}

func (r *hudReader) alert() (int, error) {
	v, err := r.u(1)
	if err != nil || v > 2 {
		return 0, fmt.Errorf("invalid HUD alert")
	}
	return int(v), nil
}

func leN(b []byte, off, n int) uint64 {
	var v uint64
	for i := 0; i < n; i++ {
		v |= uint64(b[off+i]) << (8 * i)
	}
	return v
}

// parseHudPacket parses one PES payload (CX10HUD1 header included).
func parseHudPacket(data []byte, ptsUs int64) (*hudPacket, error) {
	if len(data) < 36 {
		return nil, fmt.Errorf("short HUD packet")
	}
	if string(data[:8]) != "CX10HUD1" {
		return nil, fmt.Errorf("bad HUD magic")
	}
	// v1 (r113/r114) and v2 (r115, adds a trick-score section
	// after the clock; length at bytes 34-35, flags bit3). This
	// viewer does not draw trick effects yet, but must keep
	// drawing the HUD on r115 instead of rejecting every packet.
	if data[8] != 1 && data[8] != 2 {
		return nil, fmt.Errorf("unsupported HUD version %d", data[8])
	}
	flags := data[9]
	hudLen := int(leN(data, 24, 4))
	gridLen := int(leN(data, 28, 4))
	clockLen := int(leN(data, 32, 2))
	trickLen := 0
	if data[8] == 2 {
		trickLen = int(leN(data, 34, 2))
	}
	if hudLen <= 0 || hudLen > 8192 ||
		(gridLen != 0 && gridLen != 53*20*2) ||
		clockLen > 64 || trickLen > 4096 ||
		36+hudLen+gridLen+clockLen+trickLen != len(data) {
		return nil, fmt.Errorf("bad HUD lengths")
	}
	p := &hudPacket{
		sequence:  uint32(leN(data, 12, 4)),
		captureUs: leN(data, 16, 8),
		ptsUs:     ptsUs,
		received:  time.Now(),
		osdFresh:  flags&1 != 0,
		bfEnabled: flags&2 != 0,
	}
	hud, err := decodeHud(data[36 : 36+hudLen])
	if err != nil {
		return nil, err
	}
	p.hud = hud
	at := 36 + hudLen
	if gridLen > 0 {
		p.grid = &[53 * 20]uint16{}
		for i := range p.grid {
			p.grid[i] = uint16(data[at+2*i]) | uint16(data[at+2*i+1])<<8
		}
		at += gridLen
	}
	if clockLen > 0 {
		p.clock = string(data[at : at+clockLen])
	}
	return p, nil
}

func decodeHud(b []byte) (*hudData, error) {
	if d, err := decodeHudLayout(b, false); err == nil {
		return d, nil
	}
	// Pre-rebase layout; live packets from a current runtime never
	// take this path.
	return decodeHudLayout(b, true)
}

func decodeHudLayout(b []byte, legacy bool) (*hudData, error) {
	r := &hudReader{b: b}
	d := &hudData{textScale: 10}
	var err error
	if d.enabled, err = r.flag(); err != nil {
		return nil, err
	}
	if d.details, err = r.flag(); err != nil {
		return nil, err
	}
	if d.showStatus, err = r.flag(); err != nil {
		return nil, err
	}
	theme, err := r.u(4)
	if err != nil || theme > 255 {
		return nil, fmt.Errorf("invalid HUD theme")
	}
	d.theme = int(theme)
	if d.status, err = r.text(); err != nil {
		return nil, err
	}
	for i := range d.panels {
		p := &d.panels[i]
		var fifth bool
		for _, dst := range []*bool{&p.visible, &p.picked, &p.fresh, &p.armed, &fifth} {
			if *dst, err = r.flag(); err != nil {
				return nil, err
			}
		}
		p.primaryBlinkDim = !legacy && fifth
		p.detail1Quiet = legacy && fifth
		for _, dst := range []*float32{&p.shade, &p.rule, &p.block, &p.dim, &p.railDim, &p.upperLevel, &p.lowerLevel, &p.stateOpacity} {
			if *dst, err = r.fraction(); err != nil {
				return nil, err
			}
		}
		for _, dst := range []*string{&p.primary, &p.primaryUnit, &p.secondary, &p.secondaryUnit, &p.state, &p.upperLabel, &p.lowerLabel, &p.detail1, &p.detail2} {
			if *dst, err = r.text(); err != nil {
				return nil, err
			}
		}
	}
	if d.simulated, err = r.flag(); err != nil {
		return nil, err
	}
	count, err := r.u(2)
	if err != nil || count > 24 {
		return nil, fmt.Errorf("invalid HUD metric count")
	}
	seen := 0
	for i := uint64(0); i < count; i++ {
		var m metric
		id, err := r.u(2)
		if err != nil || id == 0 || id > 20 || seen&(1<<id) != 0 {
			return nil, fmt.Errorf("invalid HUD metric id")
		}
		seen |= 1 << id
		m.id = int(id)
		if m.valid, err = r.flag(); err != nil {
			return nil, err
		}
		if m.metered, err = r.flag(); err != nil {
			return nil, err
		}
		if m.level, err = r.fraction(); err != nil {
			return nil, err
		}
		for _, dst := range []*string{&m.label, &m.value, &m.unit} {
			if *dst, err = r.text(); err != nil {
				return nil, err
			}
		}
		labels, err := r.u(1)
		if err != nil || labels > 6 {
			return nil, fmt.Errorf("invalid HUD scale labels")
		}
		for j := uint64(0); j < labels; j++ {
			s, err := r.text()
			if err != nil {
				return nil, err
			}
			m.scale = append(m.scale, s)
		}
		d.metrics = append(d.metrics, m)
	}
	scale, err := r.u(1)
	if err != nil || scale < 5 || scale > 20 {
		return nil, fmt.Errorf("invalid HUD text scale")
	}
	d.textScale = int(scale)
	for i := range d.panels {
		p := &d.panels[i]
		if p.detail1Tail, err = r.text(); err != nil {
			return nil, err
		}
		if p.detail2Tail, err = r.text(); err != nil {
			return nil, err
		}
		if legacy {
			if p.recordingText, err = r.text(); err != nil {
				return nil, err
			}
			p.recording = p.recordingText != ""
			p.recDot = p.recording
			for _, dst := range []*int{&p.detail1Alert, &p.detail2Alert, &p.lowerAlert, &p.supplyAlert} {
				if *dst, err = r.alert(); err != nil {
					return nil, err
				}
			}
			continue
		}
		if p.recFailed, err = r.text(); err != nil {
			return nil, err
		}
		if p.stateOld, err = r.text(); err != nil {
			return nil, err
		}
		for _, dst := range []*bool{&p.recording, &p.recDot, &p.wifi, &p.debug} {
			if *dst, err = r.flag(); err != nil {
				return nil, err
			}
		}
		if p.recording {
			p.recordingText = "REC"
		}
		if p.armFront, err = r.fraction(); err != nil {
			return nil, err
		}
		for _, dst := range []*int{&p.detail1Alert, &p.detail2Alert, &p.lowerAlert, &p.supplyAlert, &p.primaryAlert, &p.upperAlert, &p.stateAlert} {
			if *dst, err = r.alert(); err != nil {
				return nil, err
			}
		}
	}
	if !legacy && r.at < len(r.b) {
		style, err := r.u(1)
		if err != nil || style > 2 {
			return nil, fmt.Errorf("invalid arena style")
		}
		d.arenaStyle = int(style)
		if d.arenaStyle != 0 {
			for i := range d.arenaPanels {
				ap := &d.arenaPanels[i]
				bars, err := r.u(1)
				if err != nil || bars > 4 {
					return nil, fmt.Errorf("too many arena bars")
				}
				for j := uint64(0); j < bars; j++ {
					var bar arenaBar
					if bar.y, err = r.fraction(); err != nil {
						return nil, err
					}
					if bar.height, err = r.fraction(); err != nil {
						return nil, err
					}
					parts, err := r.u(1)
					if err != nil || parts > 6 {
						return nil, fmt.Errorf("too many arena bar parts")
					}
					for k := uint64(0); k < parts; k++ {
						var part arenaPart
						for _, dst := range []*float32{&part.value, &part.r, &part.g, &part.b} {
							if *dst, err = r.fraction(); err != nil {
								return nil, err
							}
						}
						bar.parts = append(bar.parts, part)
					}
					ap.bars = append(ap.bars, bar)
				}
				rows, err := r.u(1)
				if err != nil || rows > 8 {
					return nil, fmt.Errorf("too many arena rows")
				}
				for j := uint64(0); j < rows; j++ {
					var row arenaRow
					if row.y, err = r.fraction(); err != nil {
						return nil, err
					}
					if row.size, err = r.fraction(); err != nil {
						return nil, err
					}
					if row.text, err = readSpan(r); err != nil {
						return nil, err
					}
					if row.lead, err = readSpan(r); err != nil {
						return nil, err
					}
					ap.rows = append(ap.rows, row)
				}
			}
		}
	}
	if r.at != len(r.b) {
		return nil, fmt.Errorf("trailing HUD fields")
	}
	return d, nil
}

func readSpan(r *hudReader) (arenaSpan, error) {
	var s arenaSpan
	var err error
	if s.text, err = r.text(); err != nil {
		return s, err
	}
	for _, dst := range []*float32{&s.r, &s.g, &s.b} {
		if *dst, err = r.fraction(); err != nil {
			return s, err
		}
	}
	return s, nil
}
