package main

// Selectable low-value HUD alarms (v6): the PC twin of Android
// v17's HudAlarm.java -- same items, thresholds and hysteresis
// so both spectator screens warn identically. Values come from
// hud_v1 metrics (ids from hud_data.hpp: 1 Voltage, 3 Rc,
// 4 Mcs, 6 ReceiverVoltage, 13 Altitude); only valid metrics
// are evaluated, so a disconnected air unit never false-alarms.
// Battery: the metric label is CELL or PACK depending on the
// goggles setting; a cell-scale threshold (<= 5.5 V) against a
// PACK reading is scaled by the learned cell count, a
// pack-scale threshold is compared directly.
//
// Keys: A opens/closes the settings panel; in the panel
// Up/Down select, Left/Right adjust the threshold, Space
// toggles the item, S toggles the beep. Settings persist in
// cx10-hud-alarms.json next to the working directory (same
// place as the log). While an alarm is active a flashing red
// banner is drawn and the PC beeps every 2 s (if sound on).

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"time"
)

type alarmItem struct {
	key, name, unit      string
	metricID             int
	step, min, max, hyst float64
	decimals             int
	enabled              bool
	threshold            float64
	active               bool
	haveValue            bool
	value                float64
	valueLabel           string
}

func (it *alarmItem) format(v float64) string {
	return fmt.Sprintf("%.*f%s", it.decimals, v, it.unit)
}

func (it *alarmItem) adjust(dir int) {
	t := it.threshold + float64(dir)*it.step
	t = math.Round(t*100) / 100
	if t < it.min {
		t = it.min
	}
	if t > it.max {
		t = it.max
	}
	it.threshold = t
}

type hudAlarms struct {
	items        []*alarmItem
	sound        bool
	learnedCells int
	banner       string
	lastBeep     time.Time
}

func newHudAlarms() *hudAlarms {
	return &hudAlarms{
		sound: true,
		items: []*alarmItem{
			{key: "battery", name: "BATTERY", unit: "V", metricID: 1,
				step: 0.05, min: 3.0, max: 26.0, hyst: 0.05,
				decimals: 2, enabled: false, threshold: 3.50},
			{key: "rc", name: "RC", unit: "%", metricID: 3,
				step: 5, min: 0, max: 100, hyst: 5,
				enabled: false, threshold: 30},
			{key: "mcs", name: "VIDEO MCS", metricID: 4,
				step: 1, min: -2, max: 10, hyst: 1,
				threshold: 2},
			{key: "goggles", name: "GOGGLES", unit: "V", metricID: 6,
				step: 0.1, min: 5.0, max: 13.0, hyst: 0.1,
				decimals: 1, threshold: 7.0},
			{key: "altitude", name: "ALTITUDE", unit: "m", metricID: 13,
				step: 1, min: 0, max: 100, hyst: 1,
				threshold: 10},
		},
	}
}

func (a *hudAlarms) byKey(key string) *alarmItem {
	for _, it := range a.items {
		if it.key == key {
			return it
		}
	}
	return nil
}

func (a *hudAlarms) effectiveThreshold(it *alarmItem, value float64, label string) float64 {
	if it.key == "battery" && label == "PACK" && it.threshold <= 5.5 && value > 6.0 {
		cells := int(value/3.9 + 0.5)
		if cells < 2 {
			cells = 2
		}
		if cells > 8 {
			cells = 8
		}
		if cells > a.learnedCells {
			a.learnedCells = cells
		}
		if a.learnedCells > 0 {
			return it.threshold * float64(a.learnedCells)
		}
	}
	return it.threshold
}

// evaluate runs one HUD packet (nil clears) and returns the
// active-alarm banner, "" when none. Hysteresis: trip below
// the threshold, clear above threshold+hysteresis.
func (a *hudAlarms) evaluate(pkt *hudPacket) string {
	if pkt == nil || pkt.hud == nil {
		for _, it := range a.items {
			it.active = false
			it.haveValue = false
		}
		a.banner = ""
		return ""
	}
	var parts []string
	for _, it := range a.items {
		var m *metric
		for i := range pkt.hud.metrics {
			if pkt.hud.metrics[i].id == it.metricID {
				m = &pkt.hud.metrics[i]
				break
			}
		}
		v, ok := 0.0, false
		if m != nil && m.valid {
			if parsed, err := strconv.ParseFloat(strings.TrimSpace(m.value), 64); err == nil {
				v, ok = parsed, true
			}
		}
		if !ok {
			it.haveValue = false
			it.active = false
			continue
		}
		it.haveValue = true
		it.value = v
		it.valueLabel = m.label
		thr := a.effectiveThreshold(it, v, m.label)
		switch {
		case !it.enabled:
			it.active = false
		case it.active:
			if v >= thr+it.hyst {
				it.active = false
			}
		case v < thr:
			it.active = true
		}
		if it.active {
			parts = append(parts, fmt.Sprintf("! %s %s < %s",
				it.name, it.format(v), it.format(thr)))
		}
	}
	a.banner = strings.Join(parts, "   ")
	return a.banner
}

// settingsLines renders the A-key panel as text lines for the
// overlay (latin only: the canopy font has no CJK alarm glyphs).
func (a *hudAlarms) settingsLines(selected int) []string {
	lines := []string{msgAlarmTitle}
	for i, it := range a.items {
		mark := "  "
		if i == selected {
			mark = "> "
		}
		on := "[ ]"
		if it.enabled {
			on = "[x]"
		}
		cur := "--"
		if it.haveValue {
			cur = it.format(it.value)
			if it.key == "battery" && it.valueLabel != "" {
				cur += " " + it.valueLabel
			}
		}
		lines = append(lines, fmt.Sprintf("%s%s %-10s now %-10s low < %s",
			mark, on, it.name, cur, it.format(it.threshold)))
	}
	sound := "off"
	if a.sound {
		sound = "on"
	}
	lines = append(lines, msgAlarmKeys+"  sound="+sound)
	return lines
}

type alarmConfig struct {
	Sound bool `json:"sound"`
	Items map[string]struct {
		Enabled   bool    `json:"enabled"`
		Threshold float64 `json:"threshold"`
	} `json:"items"`
}

const alarmConfigFile = "cx10-hud-alarms.json"

func (a *hudAlarms) load() {
	data, err := os.ReadFile(alarmConfigFile)
	if err != nil {
		return
	}
	var cfg alarmConfig
	if json.Unmarshal(data, &cfg) != nil {
		logf("alarm config %s unreadable, using defaults", alarmConfigFile)
		return
	}
	a.sound = cfg.Sound
	for key, saved := range cfg.Items {
		if it := a.byKey(key); it != nil {
			it.enabled = saved.Enabled
			it.threshold = saved.Threshold
			it.adjust(0) // clamp into range
		}
	}
}

func (a *hudAlarms) save() {
	cfg := alarmConfig{Sound: a.sound, Items: map[string]struct {
		Enabled   bool    `json:"enabled"`
		Threshold float64 `json:"threshold"`
	}{}}
	for _, it := range a.items {
		cfg.Items[it.key] = struct {
			Enabled   bool    `json:"enabled"`
			Threshold float64 `json:"threshold"`
		}{it.enabled, it.threshold}
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err == nil {
		err = os.WriteFile(alarmConfigFile, data, 0o644)
	}
	if err != nil {
		logf("alarm config save failed: %v", err)
	}
}
