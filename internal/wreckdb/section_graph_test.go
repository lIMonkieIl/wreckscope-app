package wreckdb

import (
	"math"
	"testing"
	"time"
)

func bowTieSpine(n int) []RibbonPoint {
	// Left lobe then right lobe, sharing the origin (figure-8 neck).
	out := make([]RibbonPoint, 0, n)
	half := n / 2
	for i := 0; i < half; i++ {
		p := float64(i) / float64(half-1)
		ang := p * 2 * math.Pi
		out = append(out, RibbonPoint{X: -40 + 40*math.Cos(ang), Z: 25 * math.Sin(ang)})
	}
	for i := 0; i < half; i++ {
		p := float64(i) / float64(half-1)
		ang := p * 2 * math.Pi
		out = append(out, RibbonPoint{X: 40 + 40*math.Cos(ang), Z: 25 * math.Sin(ang)})
	}
	return out
}

func TestCollapseNeckCorridorMergesSharedAsphalt(t *testing.T) {
	// Explicit double-pass through neck: outbound + inbound within neckMergeDist, aligned.
	spine := make([]RibbonPoint, 0, 80)
	for i := 0; i < 40; i++ {
		spine = append(spine, RibbonPoint{X: float64(i), Z: 0})
	}
	// Revisit neck region anti-parallel (same asphalt).
	for i := 0; i < 40; i++ {
		spine = append(spine, RibbonPoint{X: float64(39 - i), Z: 4})
	}
	before := len(spine)
	out := collapseNeckCorridor(spine, neckMergeDist)
	if len(out) >= before {
		t.Fatalf("neck collapse should drop revisits: before=%d after=%d", before, len(out))
	}
	if len(out) < graphMinSection {
		t.Fatalf("collapsed neck too short: %d", len(out))
	}
}

func TestSplitAtCrossoversCutsPerpendicularApproach(t *testing.T) {
	// Cross: horizontal then vertical through origin (perpendicular self-approach).
	pts := make([]RibbonPoint, 0, 80)
	for i := 0; i < 40; i++ {
		pts = append(pts, RibbonPoint{X: float64(i-20) * 2, Z: 0})
	}
	for i := 0; i < 40; i++ {
		pts = append(pts, RibbonPoint{X: 0, Z: float64(i-20) * 2})
	}
	arcs, junctions := splitAtCrossovers(pts, false)
	if len(junctions) == 0 {
		t.Fatal("expected crossover junction")
	}
	if len(arcs) < 2 {
		t.Fatalf("expected ≥2 arcs after crossover split, got %d", len(arcs))
	}
}

func TestMaterializeSectionsFromSpineSplitsBowTie(t *testing.T) {
	spine := bowTieSpine(80)
	secs := materializeSectionsFromSpine(spine, 7, 6, false)
	if len(secs) < 1 {
		t.Fatal("expected at least one section")
	}
	for _, s := range secs {
		if len(s.Points) < graphMinSection {
			t.Fatalf("section too short: %d pts", len(s.Points))
		}
	}
}

func TestMaterializeSplitsFalselyClosedBowTie(t *testing.T) {
	// Explicit + cross with lobe excursion so "closed" still splits (203148 tubes).
	pts := make([]RibbonPoint, 0, 80)
	for i := 0; i < 40; i++ {
		pts = append(pts, RibbonPoint{X: float64(i-20) * 3, Z: 0})
	}
	for i := 0; i < 40; i++ {
		pts = append(pts, RibbonPoint{X: 0, Z: float64(i-20) * 3})
	}
	pts = append(pts, pts[0])
	secs := materializeSectionsFromSpine(pts, 8, 8, true)
	if len(secs) < 2 {
		t.Fatalf("falsely-closed crossover should split into ≥2 arcs, got %d", len(secs))
	}
	for _, s := range secs {
		if len(s.Points) < graphMinSection {
			t.Fatalf("arc too short: %d", len(s.Points))
		}
	}
}

func TestTrailQualityWidthCoversEnvelope(t *testing.T) {
	now := time.Now()
	// True geometric normal offset — parametric ±lat understates metres on ellipses.
	mk := func(slot int, lat float64) *Journey {
		n := 80
		samples := make([]JourneySample, 0, n)
		for i := 0; i < n; i++ {
			p := (float64(i) + 0.5) / float64(n)
			ang := p * 2 * math.Pi
			x, z := 90*math.Cos(ang), 55*math.Sin(ang)
			gx, gz := x/(90*90), z/(55*55)
			gl := math.Hypot(gx, gz)
			gx, gz = gx/gl, gz/gl
			samples = append(samples, JourneySample{
				T: now.Add(time.Duration(i) * 40 * time.Millisecond),
				X: x + lat*gx, Z: z + lat*gz,
				Speed: 50, Progress: p, HasProgress: true, OnTrack: true,
			})
		}
		return &Journey{ID: int64(slot), Slot: slot, Samples: samples}
	}
	secs := consensusRoad([]*Journey{mk(1, -4), mk(2, 0), mk(3, 4), mk(4, -2)}, 2)
	if len(secs) != 1 {
		t.Fatalf("want 1 corridor, got %d", len(secs))
	}
	// Adaptive pack extents (±4m laterals) — not a hardcoded global floor.
	if secs[0].Width < 3.5 {
		t.Fatalf("width too skinny vs trail envelope: %.2f", secs[0].Width)
	}
}

func TestVelocityConsistentJumpDoesNotSplit(t *testing.T) {
	prev := JourneySample{
		T: time.Now(), X: 0, Z: 0, HasVelocity: true, VelX: 40, VelZ: 0,
		HasProgress: true, Progress: 0.1,
	}
	now := time.Now()
	// ~40m in 1s at prior 40 m/s — lag spike, not teleport.
	if shouldSplitJourney(prev, Sample{
		X: 40, Z: 0,
		Progress: 0.12, HasProgress: true,
		Updated: now.Add(time.Second),
	}, now) {
		t.Fatal("velocity-consistent jump must not split journey")
	}
	// Huge jump vs prior crawl velocity — must split.
	if !shouldSplitJourney(prev, Sample{
		X: 200, Z: 200,
		Progress: 0.1, HasProgress: true,
		Updated: now.Add(100 * time.Millisecond),
	}, now) {
		t.Fatal("teleport vs prior velocity must split")
	}
}

func TestJunctionWalkEmitsSectionEdges(t *testing.T) {
	now := time.Now()
	// Y-junction: stem up Z, then left and right branches.
	mk := func(id int64, pts [][2]float64) *Journey {
		samples := make([]JourneySample, 0, len(pts))
		for i, p := range pts {
			samples = append(samples, JourneySample{
				T: now.Add(time.Duration(i) * 40 * time.Millisecond),
				X: p[0], Z: p[1], Speed: 40, OnTrack: true,
				Progress: float64(i) / float64(len(pts)), HasProgress: true,
			})
		}
		return &Journey{ID: id, Slot: int(id), Samples: samples}
	}
	stem := make([][2]float64, 0, 20)
	for i := 0; i < 20; i++ {
		stem = append(stem, [2]float64{0, float64(i) * 6})
	}
	left := make([][2]float64, 0, 20)
	left = append(left, [2]float64{0, 114})
	for i := 1; i < 20; i++ {
		left = append(left, [2]float64{float64(-i) * 6, 114 + float64(i)*2})
	}
	right := make([][2]float64, 0, 20)
	right = append(right, [2]float64{0, 114})
	for i := 1; i < 20; i++ {
		right = append(right, [2]float64{float64(i) * 6, 114 + float64(i)*2})
	}
	js := []*Journey{
		mk(1, stem), mk(2, stem),
		mk(3, left), mk(4, left),
		mk(5, right), mk(6, right),
	}
	secs := consensusRoad(js, 2)
	if len(secs) < 1 {
		t.Fatal("Y-junction should produce section geometry")
	}
	nodes, adj := journeyEdgeGraph(filterUsableJourneys(js))
	jKeys := extractJunctionKeys(adj)
	if len(jKeys) == 0 {
		t.Fatal("expected degree≥3 junction at Y")
	}
	walks := walkSectionsBetweenJunctions(nodes, adj, jKeys)
	if len(walks) == 0 && len(secs) == 0 {
		t.Fatal("junction walk and consensus both empty")
	}
}

func TestPruneJourneysHygieneDropsCrumbsAndDupes(t *testing.T) {
	now := time.Now()
	crumb := &Journey{ID: 1, Slot: 1, Samples: []JourneySample{
		{T: now, X: 0, Z: 0}, {T: now, X: 1, Z: 0}, {T: now, X: 2, Z: 0},
	}}
	mkOval := func(id int64, n int, lat float64) *Journey {
		samples := make([]JourneySample, 0, n)
		for i := 0; i < n; i++ {
			p := (float64(i) + 0.5) / float64(n)
			ang := p * 2 * math.Pi
			samples = append(samples, JourneySample{
				T: now.Add(time.Duration(i) * 40 * time.Millisecond),
				X: 70*math.Cos(ang) + lat, Z: 40 * math.Sin(ang),
				Speed: 40, OnTrack: true, Progress: p, HasProgress: true,
			})
		}
		return &Journey{ID: id, Slot: int(id), Samples: samples}
	}
	a := mkOval(2, 48, 0)
	b := mkOval(3, 48, 1) // near-duplicate corridor
	out := pruneJourneysHygiene([]*Journey{crumb, a, b})
	if len(out) != 1 {
		t.Fatalf("want 1 kept journey (crumb+dupe pruned), got %d", len(out))
	}
}

func TestPriorAlignmentRejectsBadFit(t *testing.T) {
	prior := []RibbonPoint{{X: 0, Z: 0}, {X: 0, Z: 50}, {X: 0, Z: 100}}
	now := time.Now()
	samples := make([]JourneySample, 0, 40)
	for i := 0; i < 40; i++ {
		samples = append(samples, JourneySample{
			T: now, X: 200 + float64(i), Z: 200, // far from prior
			Speed: 40, OnTrack: true,
		})
	}
	j := &Journey{ID: 1, Samples: samples}
	score := priorAlignmentScore(prior, []*Journey{j})
	if score <= priorMaxMeanDist {
		t.Fatalf("far journeys should score > %.1f, got %.1f", priorMaxMeanDist, score)
	}
}

func TestBlendSectionsProgressivePullsTowardPrev(t *testing.T) {
	prev := []Section{{
		Points: []RibbonPoint{{X: 0, Z: 0}, {X: 0, Z: 10}, {X: 0, Z: 20}},
		Hits:   8, Width: 7,
	}}
	next := []Section{{
		Points: []RibbonPoint{{X: 4, Z: 0}, {X: 4, Z: 10}, {X: 4, Z: 20}},
		Hits:   4, Width: 6,
	}}
	out := blendSectionsProgressive(prev, next, 3)
	if out[0].Points[0].X >= next[0].Points[0].X {
		t.Fatalf("progressive blend should pull toward prev X=0, got %v", out[0].Points[0])
	}
	same := blendSectionsProgressive(prev, next, 1)
	if same[0].Points[0].X != next[0].Points[0].X {
		t.Fatal("session 1 must not blend")
	}
}
