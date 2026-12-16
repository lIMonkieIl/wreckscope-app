package wreckdb

import (
	"math"
	"testing"
	"time"
)

func TestChordHasDrivenEvidence(t *testing.T) {
	a := RibbonPoint{X: 0, Z: 0}
	b := RibbonPoint{X: 40, Z: 0}
	if chordHasDrivenEvidence(a, b, nil) {
		t.Fatal("empty pack must veto long chord")
	}
	// Hits only at ends — interior empty (Bonebreaker void class).
	endsOnly := []RibbonPoint{{X: 0, Z: 0}, {X: 40, Z: 0}}
	if chordHasDrivenEvidence(a, b, endsOnly) {
		t.Fatal("end-only samples must not count as chord evidence")
	}
	driven := []RibbonPoint{
		{X: 0, Z: 0}, {X: 8, Z: 0.5}, {X: 16, Z: -0.5}, {X: 24, Z: 0}, {X: 32, Z: 0}, {X: 40, Z: 0},
	}
	if !chordHasDrivenEvidence(a, b, driven) {
		t.Fatal("driven pack along chord must pass")
	}
	if !chordHasDrivenEvidence(a, RibbonPoint{X: 1, Z: 0}, nil) {
		t.Fatal("trivial touch must pass without invent")
	}
}

func TestJoinNearestEndsVetoesEmptyChord(t *testing.T) {
	// Two horizontal arms whose ends face across empty space (BB fake connector).
	left := []RibbonPoint{{X: 0, Z: 40}, {X: 30, Z: 40}, {X: 60, Z: 40}}
	right := []RibbonPoint{{X: 100, Z: 40}, {X: 130, Z: 40}, {X: 160, Z: 40}}
	endsOnly := append(append([]RibbonPoint(nil), left...), right...)
	if _, ok := joinNearestEndsWithBridge(left, right, 50, endsOnly); ok {
		t.Fatal("empty mid chord must not join")
	}
	driven := append([]RibbonPoint(nil), endsOnly...)
	for x := 65.0; x <= 95; x += 5 {
		driven = append(driven, RibbonPoint{X: x, Z: 40})
	}
	if _, ok := joinNearestEndsWithBridge(left, right, 50, driven); !ok {
		t.Fatal("driven mid chord must join")
	}
}

func TestBridgeNearEndGapsKeepsEmptyArmsSeparate(t *testing.T) {
	// Top/bottom straights with ends near in X but void between (±30 Z).
	top := Section{
		Points: []RibbonPoint{{X: -80, Z: 30}, {X: -20, Z: 30}, {X: 20, Z: 30}, {X: 80, Z: 30}},
		Width:  7, Hits: 10, Closed: false,
	}
	bot := Section{
		Points: []RibbonPoint{{X: -80, Z: -30}, {X: -20, Z: -30}, {X: 20, Z: -30}, {X: 80, Z: -30}},
		Width:  7, Hits: 10, Closed: false,
	}
	pack := append(append([]RibbonPoint(nil), top.Points...), bot.Points...)
	got := bridgeNearEndGaps([]Section{top, bot}, corridorJoinSnap, pack)
	if len(got) != 2 {
		t.Fatalf("empty void between arms must stay 2 sections, got %d", len(got))
	}
}

func TestCorridorRoadNoEmptyFigure8Bypass(t *testing.T) {
	// Left + right lobes sharing a neck — cars never drive top/bottom bounding voids.
	now := time.Now()
	js := []*Journey{
		ovalLobeJourney(1, -1, now),
		ovalLobeJourney(2, -1, now),
		ovalLobeJourney(3, 1, now),
		ovalLobeJourney(4, 1, now),
		ovalLobeJourney(5, 0, now),
	}
	secs := corridorRoad(js, 2)
	if len(secs) == 0 {
		t.Fatal("expected some corridor")
	}
	for _, p := range []RibbonPoint{{X: 0, Z: 55}, {X: 0, Z: -55}} {
		d := nearestSectionDist(secs, p.X, p.Z)
		if d < 8 {
			t.Fatalf("invented asphalt near empty probe (%.0f,%.0f) dist=%.1f sections=%d", p.X, p.Z, d, len(secs))
		}
	}
}

func ovalLobeJourney(slot int, side float64, now time.Time) *Journey {
	n := 55
	samples := make([]JourneySample, 0, n)
	cx := 45 * side
	rx, rz := 40.0, 28.0
	if side == 0 {
		cx = 0
		rx, rz = 18, 12
	}
	for i := 0; i < n; i++ {
		p := float64(i) / float64(n)
		ang := p * 2 * math.Pi
		samples = append(samples, JourneySample{
			T: now.Add(time.Duration(i+slot*70) * 40 * time.Millisecond),
			X: cx + rx*math.Cos(ang),
			Z: rz * math.Sin(ang),
			Speed: 48, Progress: p, HasProgress: true, OnTrack: true,
		})
	}
	return &Journey{ID: int64(slot), Slot: slot, Samples: samples}
}
