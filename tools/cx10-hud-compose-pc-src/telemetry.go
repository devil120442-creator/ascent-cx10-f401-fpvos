package main

// Telemetry sidecar (<video>.mp4.telemetry.jsonl), format kestrel.telemetry v1
// (kestrel-gnd dvr/telemetry_track.cpp): header line, then snapshot/update
// lines {"t_us":...,"type":"snapshot"|"update","data":{...}} where data may
// carry values/text maps, a full 53x20 OSD "grid", "grid_updates" cells and
// "hud_v1" (hex of hud_ipc::encode(HudData), see hud.go).

import (
	"bufio"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"sort"
)

type sample struct {
	us     uint64
	values map[string]float64
	text   map[string]string
	grid   [53 * 20]uint16
	hud    []byte
}

type telemLine struct {
	TUs  uint64          `json:"t_us"`
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

type telemData struct {
	Values      map[string]*float64 `json:"values"`
	Text        map[string]*string  `json:"text"`
	Grid        []int               `json:"grid"`
	GridUpdates [][2]int            `json:"grid_updates"`
	HudV1       *string             `json:"hud_v1"`
}

// loadTelemetry parses the whole sidecar into time-ordered samples.
// A truncated final line (power loss) is ignored, like the goggles reader.
func loadTelemetry(path string) ([]sample, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	if !sc.Scan() {
		return nil, fmt.Errorf("empty telemetry")
	}
	var header struct {
		Format   string `json:"format"`
		Version  int    `json:"version"`
		Timebase string `json:"timebase"`
		HudCodec int    `json:"hud_codec"`
	}
	if err := json.Unmarshal(sc.Bytes(), &header); err != nil ||
		header.Format != "kestrel.telemetry" || header.Version != 1 ||
		header.Timebase != "mp4_microseconds" || header.HudCodec != 1 {
		return nil, fmt.Errorf("unsupported telemetry format")
	}
	var out []sample
	var cur sample
	have := false
	for sc.Scan() {
		var line telemLine
		if err := json.Unmarshal(sc.Bytes(), &line); err != nil {
			break // partial tail
		}
		var data telemData
		if err := json.Unmarshal(line.Data, &data); err != nil {
			break
		}
		full := line.Type == "snapshot"
		if !have && !full {
			return nil, fmt.Errorf("telemetry requires a snapshot first")
		}
		if full {
			cur = sample{values: map[string]float64{}, text: map[string]string{}}
		}
		for k, v := range data.Values {
			if v == nil {
				delete(cur.values, k)
			} else {
				cur.values[k] = *v
			}
		}
		for k, v := range data.Text {
			if v == nil {
				delete(cur.text, k)
			} else {
				cur.text[k] = *v
			}
		}
		if data.Grid != nil {
			if len(data.Grid) != len(cur.grid) {
				return nil, fmt.Errorf("invalid OSD grid size %d", len(data.Grid))
			}
			for i, g := range data.Grid {
				if g < 0 || g > 65535 {
					return nil, fmt.Errorf("invalid OSD glyph %d", g)
				}
				cur.grid[i] = uint16(g)
			}
		}
		for _, u := range data.GridUpdates {
			if u[0] < 0 || u[0] >= len(cur.grid) || u[1] < 0 || u[1] > 65535 {
				return nil, fmt.Errorf("invalid OSD grid update")
			}
			cur.grid[u[0]] = uint16(u[1])
		}
		if data.HudV1 != nil {
			b, err := hex.DecodeString(*data.HudV1)
			if err != nil {
				return nil, fmt.Errorf("invalid hud_v1 encoding")
			}
			cur.hud = b
		}
		cur.us = line.TUs
		// Copy maps/grid so later updates do not mutate stored samples.
		snap := cur
		snap.values = make(map[string]float64, len(cur.values))
		for k, v := range cur.values {
			snap.values[k] = v
		}
		snap.text = make(map[string]string, len(cur.text))
		for k, v := range cur.text {
			snap.text[k] = v
		}
		out = append(out, snap)
		have = true
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no telemetry samples")
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].us < out[j].us })
	return out, nil
}

// sampleAt returns the latest sample at or before us, or nil when none is
// fresh enough (goggles reader: 2.5 s). Empty-hud snapshots keep the last
// good HUD, mirroring ascent_export.cpp hud_sample.
func sampleAt(samples []sample, us uint64) *sample {
	i := sort.Search(len(samples), func(i int) bool { return samples[i].us > us }) - 1
	if i < 0 || us-samples[i].us > 2500000 {
		return nil
	}
	return &samples[i]
}
