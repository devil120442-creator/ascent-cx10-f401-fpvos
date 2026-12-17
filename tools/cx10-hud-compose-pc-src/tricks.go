package main

// Trick Score replay: recordings from r113 carry trick.* in the telemetry
// sidecar (state + event ages at snapshot time). This redraws the score
// band, the landed-trick popup, the combo call-out and the flight card at
// the frame's position, following the goggles timeline (view_tricks.cpp:
// land 440 ms, hold to 1150, fly 300; call-out 2200; card 10 s).

import (
	"fmt"
	"math"
)

type trickState struct {
	on, flying, haveLast, summary, newBest bool
	score, best, tricks                    int
	comboN, comboMult, comboPoints         int
	comboMs, comboLeftMs                   float64
	lastName                               string
	lastPoints, lastKind, lastTurns        int
	lastAgeMs                              float64 // at sample time, -1 none
	bankedPoints, bankedN, bankedMult      int
	scoreBefore                            int
	bankedAgeMs                            float64
	summaryAgeMs, summaryForMs             float64
	endedScore, endedTricks, endedBest     int
	bestTrick                              string
}

func trickFromSample(s *sample) (trickState, bool) {
	var t trickState
	if s == nil {
		return t, false
	}
	v := func(k string) float64 { return s.values[k] }
	if _, ok := s.values["trick.on"]; !ok {
		return t, false
	}
	t.on = v("trick.on") != 0
	t.flying = v("trick.flying") != 0
	t.haveLast = v("trick.have_last") != 0
	t.summary = v("trick.summary") != 0
	t.newBest = v("trick.new_best") != 0
	t.score, t.best, t.tricks = int(v("trick.score")), int(v("trick.best")), int(v("trick.tricks"))
	t.comboN, t.comboMult, t.comboPoints = int(v("trick.combo_n")), int(v("trick.combo_mult")), int(v("trick.combo_points"))
	t.comboMs, t.comboLeftMs = v("trick.combo_ms"), v("trick.combo_left_ms")
	if t.comboMs <= 0 {
		t.comboMs = 2500
	}
	if t.comboMult < 1 {
		t.comboMult = 1
	}
	t.lastName = s.text["trick.last_name"]
	t.lastPoints, t.lastKind, t.lastTurns = int(v("trick.last_points")), int(v("trick.last_kind")), int(v("trick.last_turns"))
	t.lastAgeMs = -1
	if t.haveLast {
		if a, ok := s.values["trick.last_age_ms"]; ok {
			t.lastAgeMs = a
		}
	}
	t.bankedPoints, t.bankedN, t.bankedMult = int(v("trick.banked_points")), int(v("trick.banked_n")), int(v("trick.banked_mult"))
	t.scoreBefore = int(v("trick.score_before"))
	t.bankedAgeMs = -1
	if a, ok := s.values["trick.banked_age_ms"]; ok {
		t.bankedAgeMs = a
	}
	t.summaryAgeMs = -1
	if a, ok := s.values["trick.summary_age_ms"]; ok {
		t.summaryAgeMs = a
	}
	t.summaryForMs = v("trick.summary_for_ms")
	if t.summaryForMs <= 0 {
		t.summaryForMs = 10000
	}
	t.endedScore, t.endedTricks, t.endedBest = int(v("trick.ended_score")), int(v("trick.ended_tricks")), int(v("trick.ended_best_combo"))
	t.bestTrick = s.text["trick.best_trick"]
	return t, true
}

var (
	trickLime  = rgb{0.70, 1.00, 0.00}
	trickCyan  = rgb{0.00, 0.90, 1.00}
	trickGold  = rgb{1.00, 0.69, 0.13}
	trickWhite = rgb{1.00, 1.00, 1.00}
	trickDark  = rgb{0.00, 0.03, 0.055}
)

func trickTierColour(points int) rgb {
	switch {
	case points >= 900:
		return trickGold
	case points >= 300:
		return trickCyan
	case points >= 150:
		return trickLime
	}
	return trickWhite
}

func commas(v int) string {
	if v < 0 {
		v = 0
	}
	s := fmt.Sprint(v)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// drawTricks renders at frame position frameUs; ages advance from the
// sample's own timestamp so animation phase matches the video.
func (r *renderer) drawTricks(c *canvas, s *sample, frameUs uint64, textScale float64) {
	t, ok := trickFromSample(s)
	if !ok || !t.on {
		return
	}
	adv := float64(int64(frameUs)-int64(s.us)) / 1000 // ms since sample
	age := func(a float64) float64 {
		if a < 0 {
			return 1e9
		}
		return a + adv
	}
	lastAge, bankedAge, summaryAge := age(t.lastAgeMs), age(t.bankedAgeMs), age(t.summaryAgeMs)
	comboLeft := t.comboLeftMs - adv
	u := float64(c.h) / 1080
	cx := float64(c.w) / 2
	center := func(text string, baseline, px float64, col rgb, alpha float64) {
		// dark outline first, like the goggles
		for _, d := range [][2]float64{{-2, 0}, {2, 0}, {0, -2}, {0, 2}} {
			r.canvasText(c, text, cx-r.canvasAdvance(text, px, textScale)/2+d[0]*u,
				baseline+d[1]*u, px, trickDark, alpha*0.8, textScale)
		}
		r.canvasText(c, text, cx-r.canvasAdvance(text, px, textScale)/2, baseline, px, col, alpha, textScale)
	}

	// Score band + combo, once the flight has scored.
	if t.flying && (t.tricks > 0 || t.comboN > 0) {
		shown := t.score
		if bankedAge < 700 && t.bankedPoints > 0 { // count up from before the bank
			shown = t.scoreBefore + int(float64(t.score-t.scoreBefore)*bankedAge/700)
		}
		center("SCORE", 52*u, 20*u, trickWhite, 0.85)
		center(commas(shown), 108*u, 54*u, trickWhite, 1)
		if t.comboN >= 1 && comboLeft > 0 {
			center(fmt.Sprintf("COMBO x%d  %s", t.comboMult, commas(t.comboPoints)), 150*u, 30*u, trickLime, 1)
			// time-left bar, amber then red as it runs out
			frac := math.Max(0, math.Min(1, comboLeft/t.comboMs))
			col := trickLime
			if frac < 0.25 {
				col = rgb{1, 0.30, 0.25}
			} else if frac < 0.5 {
				col = trickGold
			}
			bw, bh := 320*u, 8*u
			for x := 0; x < int(bw*frac); x++ {
				for y := 0; y < int(bh); y++ {
					c.blendA(int(cx-bw/2)+x, int(162*u)+y, col, 0.95)
				}
			}
		}
	}

	popY := float64(c.h) * 0.30
	callout := []string{"", "", "NICE!", "SICK!", "HUGE!", "INSANE!"}
	if t.bankedN >= 2 && bankedAge < 2200 {
		mult := t.bankedMult
		if mult > 5 {
			mult = 5
		}
		a := 1.0
		if bankedAge > 1700 {
			a = (2200 - bankedAge) / 500
		}
		center(callout[mult], popY, 104*u, trickLime, a)
		center(fmt.Sprintf("x%d  -  %s", mult, commas(t.bankedPoints)), popY+84*u, 44*u, trickWhite, a)
	} else if t.haveLast && t.lastName != "" && lastAge < 1450 {
		// Land (440 ms, ease-out drop), hold, then fly up into the combo.
		dy, a := 0.0, 1.0
		if lastAge < 440 {
			k := 1 - lastAge/440
			dy = -90 * u * k * k
			a = lastAge / 200
			if a > 1 {
				a = 1
			}
		} else if lastAge > 1150 {
			k := (lastAge - 1150) / 300
			dy = -140 * u * k
			a = 1 - k
		}
		col := trickTierColour(t.lastPoints)
		center(t.lastName, popY+dy, 72*u, col, a)
		center(fmt.Sprintf("+%d", t.lastPoints), popY+64*u+dy, 38*u, trickLime, a)
	}

	// Flight card on disarm.
	if t.summary && summaryAge < t.summaryForMs {
		a := 1.0
		if summaryAge < 250 {
			a = summaryAge / 250
		} else if t.summaryForMs-summaryAge < 600 {
			a = (t.summaryForMs - summaryAge) / 600
		}
		shown := t.endedScore
		if summaryAge < 700 {
			shown = int(float64(t.endedScore) * summaryAge / 700)
		}
		y := popY - 40*u
		center("FLIGHT SCORE", y, 24*u, trickWhite, 0.9*a)
		center(commas(shown), y+76*u, 72*u, trickWhite, a)
		center(fmt.Sprintf("%d TRICKS   BEST COMBO x%d", t.endedTricks, max(1, t.endedBest)), y+122*u, 28*u, trickWhite, a)
		if t.bestTrick != "" {
			center("BEST  "+t.bestTrick, y+162*u, 28*u, trickCyan, a)
		}
		if t.newBest {
			center("NEW BEST!", y+206*u, 36*u, trickGold, a)
		}
	}
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// trickAnimating: a popup/call-out/card/combo is mid-animation at frameUs,
// so the overlay must be redrawn even if the sample did not change.
func trickAnimating(s *sample, frameUs uint64) bool {
	t, ok := trickFromSample(s)
	if !ok || !t.on {
		return false
	}
	adv := float64(int64(frameUs)-int64(s.us)) / 1000
	if t.haveLast && t.lastAgeMs >= 0 && t.lastAgeMs+adv < 1450 {
		return true
	}
	if t.bankedAgeMs >= 0 && t.bankedAgeMs+adv < 2200 {
		return true
	}
	if t.summary && t.summaryAgeMs >= 0 && t.summaryAgeMs+adv < t.summaryForMs {
		return true
	}
	return t.comboN >= 1 && t.comboLeftMs-adv > 0
}
