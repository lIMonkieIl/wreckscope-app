package wreckdb

import (
	"math"
	"testing"
	"time"
)

func TestLapIncreaseSplitsJourney(t *testing.T) {
	prev := JourneySample{T: time.Now(), X: 0, Z: 0, Lap: 1, HasLap: true, HasProgress: true, Progress: 0.95}
	now := time.Now()
	if !shouldSplitJourney(prev, Sample{
		X: 2, Z: 0, Lap: 2, HasLap: true, Progress: 0.02, HasProgress: true,
		Updated: now.Add(100 * time.Millisecond),
	}, now) {
		t.Fatal("lap increase must split journey")
	}
	if shouldSplitJourney(prev, Sample{
		X: 2, Z: 0, Lap: 1, HasLap: true, Progress: 0.96, HasProgress: true,
		Updated: now.Add(100 * time.Millisecond),
	}, now) {
		t.Fatal("same lap must not split on small move")
	}
}

func TestPacketLossTimeGapSplitsJourney(t *testing.T) {
	prev := JourneySample{T: time.Now(), X: 0, Z: 0, HasProgress: true, Progress: 0.2}
	now := time.Now()
	if !shouldSplitJourney(prev, Sample{
		X: 3, Z: 0, Progress: 0.21, HasProgress: true,
		Updated: now.Add(3 * time.Second),
	}, now) {
		t.Fatal("time gap > journeyMaxGap must split (packet loss)")
	}
}

func TestOpposingTrafficCollapsesToOneSection(t *testing.T) {
	now := time.Now()
	mk := func(slot int, reverse bool) *Journey {
		n := 72
		samples := make([]JourneySample, 0, n)
		for i := 0; i < n; i++ {
			idx := i
			if reverse {
				idx = n - 1 - i
			}
			p := (float64(idx) + 0.5) / float64(n)
			ang := p * 2 * math.Pi
			samples = append(samples, JourneySample{
				T: now.Add(time.Duration(i) * 40 * time.Millisecond),
				X: 90 * math.Cos(ang), Z: 55 * math.Sin(ang),
				Speed: 50, Progress: p, HasProgress: true, OnTrack: true,
			})
		}
		return &Journey{ID: int64(slot), Slot: slot, Samples: samples}
	}
	secs := consensusRoad([]*Journey{mk(1, false), mk(2, true), mk(3, false)}, 2)
	if len(secs) != 1 {
		t.Fatalf("opposing on same oval asphalt → one section, got %d", len(secs))
	}
}

func TestElevAlternateEmitsSeparateSection(t *testing.T) {
	now := time.Now()
	mk := func(slot int, y float64) *Journey {
		n := 64
		samples := make([]JourneySample, 0, n)
		for i := 0; i < n; i++ {
			p := (float64(i) + 0.5) / float64(n)
			ang := p * 2 * math.Pi
			samples = append(samples, JourneySample{
				T: now.Add(time.Duration(i) * 40 * time.Millisecond),
				X: 80 * math.Cos(ang), Y: y, Z: 50 * math.Sin(ang),
				Speed: 45, Progress: p, HasProgress: true, OnTrack: true,
			})
		}
		return &Journey{ID: int64(slot), Slot: slot, Samples: samples}
	}
	// Ground oval + elevated copy (overpass-style) sharing XZ.
	secs := consensusRoad([]*Journey{
		mk(1, 0), mk(2, 0), mk(3, 0),
		mk(4, 8), mk(5, 8),
	}, 2)
	if len(secs) < 2 {
		t.Fatalf("elev-separated journeys should yield ≥2 sections, got %d", len(secs))
	}
	found := false
	for i := 0; i < len(secs); i++ {
		for j := i + 1; j < len(secs); j++ {
			if elevLayerDistinct(secs[i].Points, secs[j].Points) {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("elev sections must include a pair that differs in median Y")
	}
}

func TestMultiRouteFarLeftoverKept(t *testing.T) {
	now := time.Now()
	oval := func(slot int, ox, oz, rx, rz float64) *Journey {
		n := 64
		samples := make([]JourneySample, 0, n)
		for i := 0; i < n; i++ {
			p := (float64(i) + 0.5) / float64(n)
			ang := p * 2 * math.Pi
			samples = append(samples, JourneySample{
				T: now.Add(time.Duration(i) * 40 * time.Millisecond),
				X: ox + rx*math.Cos(ang), Z: oz + rz*math.Sin(ang),
				Speed: 45, Progress: p, HasProgress: true, OnTrack: true,
			})
		}
		return &Journey{ID: int64(slot), Slot: slot, Samples: samples}
	}
	// Two disjoint ovals — multi-route / suicide-style secondary loop.
	secs := consensusRoad([]*Journey{
		oval(1, 0, 0, 70, 40),
		oval(2, 0, 0, 70, 40),
		oval(3, 200, 0, 50, 30),
		oval(4, 200, 0, 50, 30),
	}, 2)
	if len(secs) < 2 {
		t.Fatalf("spatially disjoint routes should keep ≥2 sections, got %d", len(secs))
	}
}

func TestSnapSectionJunctionsMergesNearbyEnds(t *testing.T) {
	secs := []Section{
		{Points: []RibbonPoint{{X: 0, Z: 0}, {X: 10, Z: 0}, {X: 20, Z: 0}}, Closed: false, Hits: 4, Width: 6},
		{Points: []RibbonPoint{{X: 21, Z: 1}, {X: 30, Z: 0}, {X: 40, Z: 0}}, Closed: false, Hits: 4, Width: 6},
	}
	out := unionSectionJunctions(secs, junctionSnapMetres)
	a := out[0].Points[len(out[0].Points)-1]
	b := out[1].Points[0]
	if math.Hypot(a.X-b.X, a.Z-b.Z) > 0.01 {
		t.Fatalf("junction ends not snapped: %+v vs %+v", a, b)
	}
}

func TestCorridorAbsorbKillsNearParallelStrip(t *testing.T) {
	now := time.Now()
	mk := func(slot int, lat float64) *Journey {
		n := 64
		samples := make([]JourneySample, 0, n)
		for i := 0; i < n; i++ {
			p := (float64(i) + 0.5) / float64(n)
			ang := p * 2 * math.Pi
			samples = append(samples, JourneySample{
				T: now.Add(time.Duration(i) * 40 * time.Millisecond),
				X: 90*math.Cos(ang) + lat*math.Cos(ang+math.Pi/2),
				Z: 55*math.Sin(ang) + lat*math.Sin(ang+math.Pi/2),
				Speed: 50, Progress: p, HasProgress: true, OnTrack: true,
			})
		}
		return &Journey{ID: int64(slot), Slot: slot, Samples: samples}
	}
	// Mid-race style: several parallel ovals — must paint as one corridor.
	secs := consensusRoad([]*Journey{mk(1, -5), mk(2, 0), mk(3, 5), mk(4, -2), mk(5, 3)}, 1)
	if len(secs) != 1 {
		t.Fatalf("mid-race parallel strips must collapse to 1 section, got %d", len(secs))
	}
}

func TestFillSpineGapsInsertsCoveredArc(t *testing.T) {
	// Spine missing the right side of an oval; journeys cover full oval.
	spine := make([]RibbonPoint, 0, 40)
	for i := 0; i < 40; i++ {
		p := float64(i) / 39
		ang := p * math.Pi // only left semicircle
		spine = append(spine, RibbonPoint{X: 80 * math.Cos(ang+math.Pi/2), Z: 50 * math.Sin(ang+math.Pi/2)})
	}
	now := time.Now()
	samples := make([]JourneySample, 0, 64)
	for i := 0; i < 64; i++ {
		p := (float64(i) + 0.5) / 64
		ang := p * 2 * math.Pi
		samples = append(samples, JourneySample{
			T: now.Add(time.Duration(i) * 40 * time.Millisecond),
			X: 80 * math.Cos(ang), Z: 50 * math.Sin(ang),
			Speed: 45, Progress: p, HasProgress: true, OnTrack: true,
		})
	}
	j := &Journey{ID: 1, Slot: 1, Samples: samples}
	filled := fillSpineGaps(spine, []*Journey{j})
	if pathSpanXZ(filled) < pathSpanXZ(spine)*1.15 {
		t.Fatalf("gap fill should expand spine coverage: before=%.1f after=%.1f", pathSpanXZ(spine), pathSpanXZ(filled))
	}
}

func TestTJunctionSnapsEndOntoBody(t *testing.T) {
	secs := []Section{
		{Points: []RibbonPoint{{X: 0, Z: 0}, {X: 20, Z: 0}, {X: 40, Z: 0}}, Closed: false, Hits: 5, Width: 6},
		{Points: []RibbonPoint{{X: 20, Z: 12}, {X: 20, Z: 6}, {X: 20, Z: 1}}, Closed: false, Hits: 4, Width: 6},
	}
	out := unionSectionJunctions(secs, junctionSnapMetres)
	end := out[1].Points[len(out[1].Points)-1]
	if math.Hypot(end.X-20, end.Z-0) > 0.5 {
		t.Fatalf("T-junction end should snap onto main body, got %+v", end)
	}
}

func TestProgressiveDecayHalvesAndPrunes(t *testing.T) {
	learn := NewLearner(nil)
	learn.rebuildEvery = 0
	learn.SetTrack("decay", "Decay")
	learn.sections = []Section{
		{Points: []RibbonPoint{{X: 0, Z: 0}, {X: 10, Z: 0}, {X: 20, Z: 0}}, Hits: 8, Width: 6},
		{Points: []RibbonPoint{{X: 0, Z: 5}, {X: 10, Z: 5}}, Hits: 1, Width: 6},
	}
	learn.epochArmed = true
	learn.lastRaceEpoch = 1
	learn.NoteRaceEpoch(2)
	// Hits 8→4 kept; hits 1→0 pruned (floor for session 2 is still low but 0 fails >= floor after /2... wait 1/2=0, floor=1)
	if len(learn.sections) != 1 {
		t.Fatalf("weak section should prune, got %d sections", len(learn.sections))
	}
	if learn.sections[0].Hits != 4 {
		t.Fatalf("hits want 4 after halve, got %d", learn.sections[0].Hits)
	}
}
