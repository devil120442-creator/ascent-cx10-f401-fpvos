package main

// hud_v1 payload: hud_ipc::encode(HudData) (kestrel-gnd
// hud/lvgl/hud_protocol.cpp). Little-endian; flag=1 byte, fraction=f32 in
// [0,1], text=u16 length + bytes.

import (
	"fmt"
	"math"
)

type panel struct {
	visible, picked, fresh, armed, detail1Quiet         bool
	shade, rule, block, dim, railDim                    float32
	upperLevel, lowerLevel, stateOpacity                float32
	primary, primaryUnit, secondary, secondaryUnit      string
	state, upperLabel, lowerLabel, detail1, detail2     string
	detail1Tail, detail2Tail, recording                 string
	detail1Alert, detail2Alert, lowerAlert, supplyAlert int
}

type metric struct {
	id                 int
	valid, metered     bool
	level              float32
	label, value, unit string
	scale              []string
}

type hudData struct {
	enabled, details, showStatus bool
	theme                        int
	status                       string
	panels                       [2]panel
	simulated                    bool
	metrics                      []metric
	textScale                    int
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
	return s, nil
}

func decodeHud(b []byte) (*hudData, error) {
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
		for _, dst := range []*bool{&p.visible, &p.picked, &p.fresh, &p.armed, &p.detail1Quiet} {
			if *dst, err = r.flag(); err != nil {
				return nil, err
			}
		}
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
	for i := uint64(0); i < count; i++ {
		var m metric
		id, err := r.u(2)
		if err != nil || id == 0 || id > 20 {
			return nil, fmt.Errorf("invalid HUD metric id")
		}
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
		for _, dst := range []*string{&p.detail1Tail, &p.detail2Tail, &p.recording} {
			if *dst, err = r.text(); err != nil {
				return nil, err
			}
		}
		for _, dst := range []*int{&p.detail1Alert, &p.detail2Alert, &p.lowerAlert, &p.supplyAlert} {
			v, err := r.u(1)
			if err != nil || v > 2 {
				return nil, fmt.Errorf("invalid HUD alert")
			}
			*dst = int(v)
		}
	}
	if r.at != len(r.b) {
		return nil, fmt.Errorf("trailing HUD fields")
	}
	return d, nil
}
