package wreckdb

import (
	"math"
	"testing"
	"time"
)

func TestAbsorbNeverMergesCrossingArms(t *testing.T) {
	// Open X: horizontal + vertical through origin.
	horiz := make([]RibbonPoint, 0, 21)
	vert := make([]RibbonPoint, 0, 21)
	for i := -10; i <= 10; i++ {
		horiz = append(horiz, RibbonPoint{X: float64(i) * 5, Z: 0})
		vert = append(vert, RibbonPoint{X: 0, Z: float64(i) * 5})
	}
	got := absorbParallelGhostSections([]Section{
		{Points: horiz, Width: 8, Hits: 20, Closed: false},
		{Points: vert, Width: 8, Hits: 18, Closed: false},
	})
	if len(got) != 2 {
		t.Fatalf("crossing arms must stay 2, got %d", len(got))
	}
	if !sectionsAreCrossingArms(horiz, vert) {
		t.Fatal("detector must flag open X")
	}
}

func TestAbsorbKeepsOppositeFigure8Lobes(t *testing.T) {
	// Left and right lobes meet only at a neck — must not absorb into one blob.
	left := Section{Points: ovalArc(40, 28, 0, 0, 2*math.Pi, 48), Width: 8, Hits: 20, Closed: false}
	for i := range left.Points {
		left.Points[i].X -= 45
	}
	right := Section{Points: ovalArc(40, 28, 0, 0, 2*math.Pi, 48), Width: 8, Hits: 18, Closed: false}
	for i := range right.Points {
		right.Points[i].X += 45
	}
	if sectionsAreParallelGhost(left, right) {
		t.Fatal("opposite lobes must not classify as parallel ghosts")
	}
	got := absorbParallelGhostSections([]Section{left, right})
	if len(got) != 2 {
		t.Fatalf("opposite lobes must stay 2, got %d", len(got))
	}
}

func TestExplodeSelfCrossingOpensBowTie(t *testing.T) {
	// Closed Gerono figure-8 as one self-crossing ribbon → open arcs.
	n := 120
	pts := make([]RibbonPoint, 0, n)
	for i := 0; i < n; i++ {
		ang := float64(i) / float64(n) * 2 * math.Pi
		pts = append(pts, RibbonPoint{
			X: 80 * math.Sin(ang),
			Z: 40 * math.Sin(ang) * math.Cos(ang),
		})
	}
	// Close the ring.
	pts = append(pts, pts[0])
	in := []Section{{Points: pts, Width: 9, Hits: 30, Closed: true}}
	out := explodeSelfCrossingSections(in)
	if len(out) < 2 {
		t.Fatalf("bow-tie must explode to ≥2 open arcs, got %d", len(out))
	}
	for _, s := range out {
		if s.Closed && corridorHasCrossover(s.Points) {
			t.Fatal("closed self-cross must not remain")
		}
	}
}

func TestCorridorRoadFigure8NotSingleClosedBlob(t *testing.T) {
	now := time.Now()
	n := 160
	samples := make([]JourneySample, 0, n)
	for i := 0; i < n; i++ {
		p := float64(i) / float64(n)
		ang := p * 2 * math.Pi
		samples = append(samples, JourneySample{
			T: now.Add(time.Duration(i) * 40 * time.Millisecond),
			X: 80 * math.Sin(ang),
			Z: 40 * math.Sin(ang) * math.Cos(ang),
			Speed: 55, Progress: p, HasProgress: true, OnTrack: true,
		})
	}
	// Second pack slightly offset — denser occupancy.
	samples2 := make([]JourneySample, 0, n)
	for i := 0; i < n; i++ {
		p := float64(i) / float64(n)
		ang := p * 2 * math.Pi
		samples2 = append(samples2, JourneySample{
			T: now.Add(time.Duration(i+200) * 40 * time.Millisecond),
			X: 80*math.Sin(ang) + 1.2*math.Cos(ang),
			Z: 40*math.Sin(ang)*math.Cos(ang) + 0.8*math.Sin(ang),
			Speed: 52, Progress: p, HasProgress: true, OnTrack: true,
		})
	}
	secs := corridorRoad([]*Journey{
		{ID: 1, Slot: 1, Samples: samples},
		{ID: 2, Slot: 2, Samples: samples2},
	}, 2)
	if len(secs) < 1 {
		t.Fatal("expected figure-8 corridor")
	}
	for _, s := range secs {
		if s.Closed && corridorHasCrossover(s.Points) {
			t.Fatal("must not emit closed self-crossing blob")
		}
	}
	// Invent-tighten still: no asphalt far off the lemniscate (empty bounding voids).
	for _, p := range []RibbonPoint{{X: 0, Z: 55}, {X: 0, Z: -55}} {
		if nearestSectionDist(secs, p.X, p.Z) < 8 {
			t.Fatalf("empty void filled at (%.0f,%.0f)", p.X, p.Z)
		}
	}
}

func TestPublishPromotesMultiLobeGrowth(t *testing.T) {
	// One closed left lobe stuck as last-good; candidate adds right lobe (more fragments).
	left := Section{Points: ovalArc(25, 25, 0, 0, 2*math.Pi, 40), Width: 8, Hits: 20, Closed: true}
	for i := range left.Points {
		left.Points[i].X -= 40
	}
	right := Section{Points: ovalArc(25, 25, 0, 0, 2*math.Pi, 40), Width: 8, Hits: 18, Closed: true}
	for i := range right.Points {
		right.Points[i].X += 40
	}
	prev := []Section{left}
	next := []Section{left, right}
	if !multiLobeCoverageUpgrade(prev, next) {
		t.Fatal("opposite-lobe growth must count as multi-lobe upgrade")
	}
	if !publishClearlyBetter(prev, next, 1) {
		t.Fatal("publish must promote figure-8 second lobe despite fragment count")
	}
}

func TestElevLayersStayDistinct(t *testing.T) {
	// ≥ graphMinSection points so absorb does not drop short stubs.
	groundPts := make([]RibbonPoint, 0, 12)
	overPts := make([]RibbonPoint, 0, 12)
	for i := 0; i < 12; i++ {
		x := float64(i) * 8
		groundPts = append(groundPts, RibbonPoint{X: x, Y: 0, Z: 0})
		overPts = append(overPts, RibbonPoint{X: x, Y: 6, Z: 0})
	}
	ground := Section{Points: groundPts, Width: 8, Hits: 10}
	over := Section{Points: overPts, Width: 8, Hits: 10}
	if !elevLayerDistinct(ground.Points, over.Points) {
		t.Fatal("ΔY≥elevSep must be distinct layers")
	}
	// Absorb skips elev-distinct pairs even when XZ paths would look like ghosts.
	got := absorbParallelGhostSections([]Section{ground, over})
	if len(got) != 2 {
		t.Fatalf("elev bands must not absorb, got %d", len(got))
	}
}
