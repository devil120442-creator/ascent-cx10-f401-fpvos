package main

// Embedded port of cx10-pacing-analyze.py (same event IDs, stage
// definitions, percentile picks, bucket rounding and output lines),
// so a captured segment is judged on the spot and the numbers match
// the standalone analyzer. ltrace record: 56 bytes, little-endian
// t u64 (CLOCK_MONOTONIC us), ev u8, n u8, pad u16, a u32, b u64,
// d[32]. See kestrel base/ltrace.hpp.

import (
	"encoding/binary"
	"fmt"
	"math"
	"sort"
	"strings"
)

const (
	recSize  = 56
	evHdr    = 2  // a: air frame counter, b: air capture stamp
	evAu     = 4  // a: pts
	evDecPut = 5  // a: pts, b: decode_put_packet returned (us)
	evDecOut = 6  // a: pts, t: picture out
	evRender = 7  // a: pts, b: fb id, t: flip submitted
	evFlip   = 8  // a: fb id, b: kernel vblank time (us)
	evHalves = 12 // a: pts on the video plane
	evHold   = 13 // nothing put up at a deadline
	evCap    = 14 // a: pts, b: capture stamp, t: first slice here
)

type traceRec struct {
	t  uint64
	ev uint8
	a  uint32
	b  uint64
}

func parseTrace(data []byte) []traceRec {
	var recs []traceRec
	for i := 0; i+recSize <= len(data); i += recSize {
		recs = append(recs, traceRec{
			t:  binary.LittleEndian.Uint64(data[i:]),
			ev: data[i+8],
			a:  binary.LittleEndian.Uint32(data[i+12:]),
			b:  binary.LittleEndian.Uint64(data[i+16:]),
		})
	}
	sort.SliceStable(recs, func(i, j int) bool {
		if recs[i].t != recs[j].t {
			return recs[i].t < recs[j].t
		}
		if recs[i].ev != recs[j].ev {
			return recs[i].ev < recs[j].ev
		}
		if recs[i].a != recs[j].a {
			return recs[i].a < recs[j].a
		}
		return recs[i].b < recs[j].b
	})
	return recs
}

type pic struct {
	first, put, out, render, flip       uint64
	hasFirst, hasPut, hasOut, hasRender bool
	hasFlip                             bool
}

type analysis struct {
	Events, Pictures, Flips, Holds, Halves int
	Intervals, Repeats, Late, Presented    int
	RepeatRate, PresentedRatio             float64
	Text                                   string
}

// pctStr mirrors the Python pct(): same index picks, ms values.
func pctStr(v []float64) string {
	if len(v) == 0 {
		return "n=0"
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	q := func(f float64) float64 {
		i := int(f * float64(len(s)))
		if i > len(s)-1 {
			i = len(s) - 1
		}
		return s[i]
	}
	return fmt.Sprintf("n=%d med=%.2f p90=%.2f p95=%.2f p99=%.2f max=%.2f ms",
		len(s), q(.5), q(.9), q(.95), q(.99), s[len(s)-1])
}

func analyzeTrace(data []byte, panelHz float64) analysis {
	if panelHz <= 0 {
		panelHz = 60
	}
	frame := 1000.0 / panelHz
	recs := parseTrace(data)
	pics := map[uint32]*pic{}
	var order []uint32
	renders := map[uint32]uint32{} // fb id -> pts
	var flips []float64            // vblank times, ms
	holds := 0
	halves := map[uint32]int{}
	get := func(a uint32) *pic {
		p, ok := pics[a]
		if !ok {
			p = &pic{}
			pics[a] = p
		}
		return p
	}
	for _, r := range recs {
		switch r.ev {
		case evHdr:
			// air capture stamp; not used by the baseline report
		case evCap:
			p := get(r.a)
			p.first, p.hasFirst = r.t, true
			order = append(order, r.a)
		case evAu:
			get(r.a)
		case evDecPut:
			if p, ok := pics[r.a]; ok {
				p.put, p.hasPut = r.b, true
			}
		case evDecOut:
			if p, ok := pics[r.a]; ok {
				p.out, p.hasOut = r.t, true
			}
		case evRender:
			p := get(r.a)
			p.render, p.hasRender = r.t, true
			renders[uint32(r.b)] = r.a
		case evFlip:
			flips = append(flips, float64(r.b)/1000.0)
			if pts, ok := renders[r.a]; ok {
				delete(renders, r.a)
				p := pics[pts]
				p.flip, p.hasFlip = r.b, true
			}
		case evHold:
			holds++
		case evHalves:
			halves[r.a]++
		}
	}
	// Pictures in capture order, de-duplicated; fall back to every
	// picture seen if no kCap events were recorded (Python parity).
	var P []*pic
	var ptsList []uint32
	seen := map[uint32]bool{}
	for _, a := range order {
		if !seen[a] {
			seen[a] = true
			ptsList = append(ptsList, a)
			P = append(P, pics[a])
		}
	}
	if len(P) == 0 {
		for _, p := range pics {
			P = append(P, p)
		}
	}
	halvesTotal := 0
	for _, n := range halves {
		halvesTotal += n
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "events=%d pictures=%d flips=%d holds=%d halves_events=%d\n",
		len(recs), len(P), len(flips), holds, halvesTotal)
	stages := []struct {
		name string
		get  func(*pic) (uint64, uint64, bool)
	}{
		{"arrival->decoder", func(p *pic) (uint64, uint64, bool) { return p.first, p.put, p.hasFirst && p.hasPut }},
		{"decode", func(p *pic) (uint64, uint64, bool) { return p.put, p.out, p.hasPut && p.hasOut }},
		{"decoded->render", func(p *pic) (uint64, uint64, bool) { return p.out, p.render, p.hasOut && p.hasRender }},
		{"render->vblank", func(p *pic) (uint64, uint64, bool) { return p.render, p.flip, p.hasRender && p.hasFlip }},
		{"arrival->vblank", func(p *pic) (uint64, uint64, bool) { return p.first, p.flip, p.hasFirst && p.hasFlip }},
	}
	for _, st := range stages {
		var vals []float64
		for _, p := range P {
			if x, y, ok := st.get(p); ok {
				vals = append(vals, (float64(y)-float64(x))/1000.0)
			}
		}
		fmt.Fprintf(&sb, "%-20s %s\n", st.name, pctStr(vals))
	}

	res := analysis{Events: len(recs), Pictures: len(P), Flips: len(flips),
		Holds: holds, Halves: halvesTotal}
	var iv []float64
	for i := 0; i+1 < len(flips); i++ {
		iv = append(iv, flips[i+1]-flips[i])
	}
	fmt.Fprintf(&sb, "%-20s %s\n", "present interval", pctStr(iv))
	if len(iv) > 0 {
		buckets := map[int]int{}
		repeats, late := 0, 0
		for _, v := range iv {
			// Python round() is half-to-even; match it.
			k := int(math.RoundToEven(v / frame))
			buckets[k]++
			if k-1 > 0 {
				repeats += k - 1
			}
			if v > 1.5*frame {
				late++
			}
		}
		keys := make([]int, 0, len(buckets))
		for k := range buckets {
			keys = append(keys, k)
		}
		sort.Ints(keys)
		parts := make([]string, len(keys))
		for i, k := range keys {
			parts[i] = fmt.Sprintf("%d: %d", k, buckets[k])
		}
		fmt.Fprintf(&sb, "interval buckets (x panel frame): {%s}\n", strings.Join(parts, ", "))
		denom := len(iv) + repeats
		if denom < 1 {
			denom = 1
		}
		res.Intervals, res.Repeats, res.Late = len(iv), repeats, late
		res.RepeatRate = float64(repeats) / float64(denom)
		fmt.Fprintf(&sb, "inferred repeat presentations=%d repeat_rate=%.1f%%\n",
			repeats, res.RepeatRate*100)
		fmt.Fprintf(&sb, "late intervals >1.5 frame: %d/%d\n", late, len(iv))
	}
	if len(ptsList) > 1 {
		var gaps []int64
		for i := 0; i+1 < len(ptsList); i++ {
			gaps = append(gaps, int64(ptsList[i+1])-int64(ptsList[i]))
		}
		sorted := append([]int64(nil), gaps...)
		sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
		var med float64
		if len(sorted)%2 == 1 {
			med = float64(sorted[len(sorted)/2])
		} else {
			med = float64(sorted[len(sorted)/2-1]+sorted[len(sorted)/2]) / 2
		}
		nonuniform := 0
		for _, g := range gaps {
			if float64(g) != med {
				nonuniform++
			}
		}
		medStr := fmt.Sprintf("%g", med)
		fmt.Fprintf(&sb, "pts step med=%s max=%d nonuniform=%d/%d\n",
			medStr, sorted[len(sorted)-1], nonuniform, len(gaps))
	}
	presented := 0
	for _, p := range P {
		if p.hasFlip {
			presented++
		}
	}
	denom := len(P)
	if denom < 1 {
		denom = 1
	}
	res.Presented = presented
	res.PresentedRatio = float64(presented) / float64(denom)
	fmt.Fprintf(&sb, "presented %d/%d (%.1f%%); unpresented are dropped/superseded, expected ~50%% at 120->60\n",
		presented, len(P), res.PresentedRatio*100)
	res.Text = sb.String()
	return res
}
