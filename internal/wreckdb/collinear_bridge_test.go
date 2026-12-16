package wreckdb

import (
	"math"
	"testing"
)

func TestBridgeCollinearArmGaps(t *testing.T) {
	// Two open fragments on the same straight with a mid gap (paperclip arm).
	a := Section{
		Points: []RibbonPoint{{X: 0, Z: 0}, {X: 40, Z: 0}, {X: 80, Z: 0}},
		Width:  10, Hits: 8,
	}
	b := Section{
		Points: []RibbonPoint{{X: 130, Z: 0}, {X: 170, Z: 0}, {X: 210, Z: 0}},
		Width:  10, Hits: 8,
	}
	pack := []RibbonPoint{
		{X: 0, Z: 0}, {X: 40, Z: 0}, {X: 80, Z: 0},
		{X: 100, Z: 0}, {X: 115, Z: 0},
		{X: 130, Z: 0}, {X: 170, Z: 0}, {X: 210, Z: 0},
	}
	out := bridgeCollinearArmGaps([]Section{a, b}, corridorCollinearGap, pack)
	if len(out) != 1 {
		t.Fatalf("collinear arm gap should merge to 1, got %d", len(out))
	}
	if polylineLength(out[0].Points) < 200 {
		t.Fatalf("merged length too short: %.1f", polylineLength(out[0].Points))
	}
	// Opposite parallel (same X range, offset in Z) must NOT merge.
	opp := Section{
		Points: []RibbonPoint{{X: 210, Z: 18}, {X: 170, Z: 18}, {X: 130, Z: 18}},
		Width:  10, Hits: 8,
	}
	out2 := bridgeCollinearArmGaps([]Section{a, opp}, corridorCollinearGap, pack)
	if len(out2) != 2 {
		t.Fatalf("opposite parallel must stay 2 sections, got %d", len(out2))
	}
}

func TestBridgeOrphanDrivenRunsFillsMissingArc(t *testing.T) {
	// Main section covers left/bottom of a loop; journey also drove the far-right arc.
	main := Section{
		Points: []RibbonPoint{
			{X: 0, Z: 0}, {X: 40, Z: 0}, {X: 80, Z: 0},
			{X: 80, Z: 40}, {X: 40, Z: 40}, {X: 0, Z: 40}, {X: 0, Z: 0},
		},
		Width: 10, Hits: 12, Closed: true,
	}
	// Orphan run: top-right lobe far from the box (x=140..180, z=60..100).
	var samples []JourneySample
	for i := 0; i <= 20; i++ {
		t := float64(i) / 20
		samples = append(samples, JourneySample{
			X: 140 + 40*t, Z: 60 + 40*math.Sin(t*math.Pi), Speed: 40, OnTrack: true,
		})
	}
	// Also include samples on the main box so the journey is "usable".
	for i := 0; i <= 10; i++ {
		samples = append(samples, JourneySample{
			X: float64(i) * 8, Z: 0, Speed: 40, OnTrack: true,
		})
	}
	j := &Journey{ID: 1, Slot: 1, Samples: samples}
	out := bridgeOrphanDrivenRuns([]Section{main}, []*Journey{j}, 3)
	if drivenCoverFraction(out, samplesFromJourneys([]*Journey{j})) <=
		drivenCoverFraction([]Section{main}, samplesFromJourneys([]*Journey{j}))+0.02 {
		t.Fatalf("orphan run should raise driven cover: sections=%d", len(out))
	}
	far := RibbonPoint{X: 160, Z: 80}
	if nearestSectionDist(out, far.X, far.Z) > 14 {
		t.Fatalf("top-right orphan still uncovered dist=%.1f sections=%d", nearestSectionDist(out, far.X, far.Z), len(out))
	}
}

func TestNearestArcPrefersTravelHeading(t *testing.T) {
	// Paperclip-ish: left going +Z, right going -Z.
	pts := []RibbonPoint{
		{X: 0, Z: 0}, {X: 0, Z: 50}, {X: 0, Z: 100}, // left up
		{X: 20, Z: 100}, {X: 20, Z: 50}, {X: 20, Z: 0}, // right down
	}
	// Finish on left traveling +Z; naive nearest might pick right (x=20).
	finishX, finishZ := 1.0, 48.0
	headingUp := 0.0 // atan2(0,1) travel +Z
	arc := nearestArcOnPathHeading(pts, false, finishX, finishZ, headingUp, true)
	// Arc along left to z~48 should be ~48, not ~150+ on the right.
	if arc < 30 || arc > 70 {
		t.Fatalf("heading-aware arc want ~48 on left, got %.1f", arc)
	}
	_ = math.Pi
}
