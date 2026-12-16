package wreckdb

import (
	"math"
	"testing"
	"time"
)

func TestTrimCentrelineDropsEmptyInventSpan(t *testing.T) {
	// Real trail on left + right (≥ graphMinSection); invented mid chord with no pack.
	left := make([]RibbonPoint, 0, 12)
	right := make([]RibbonPoint, 0, 12)
	for i := 0; i < 12; i++ {
		left = append(left, RibbonPoint{X: float64(i) * 3, Z: 0})             // 0..33
		right = append(right, RibbonPoint{X: 80 + float64(i)*3, Z: 0})          // 80..113
	}
	invent := []RibbonPoint{{X: 45, Z: 0}, {X: 52, Z: 0}, {X: 59, Z: 0}, {X: 66, Z: 0}, {X: 73, Z: 0}}
	pts := append(append(append([]RibbonPoint(nil), left...), invent...), right...)
	pack := append(append([]RibbonPoint(nil), left...), right...)
	for i := 0; i < 10; i++ {
		pack = append(pack, left[i%len(left)], right[i%len(right)])
	}
	got := trimCentrelineToPack([]Section{{Points: pts, Width: 8, Hits: 10}}, pack)
	for _, s := range got {
		for _, p := range s.Points {
			// Strict mid void (away from arm tips within trimLat).
			if p.X > 42 && p.X < 70 {
				t.Fatalf("invent mid still present at x=%.0f sections=%d", p.X, len(got))
			}
		}
	}
	if len(got) < 2 {
		t.Fatalf("expected split left/right arcs, got %d", len(got))
	}
}

func TestHugCoversDenseTrailHole(t *testing.T) {
	now := time.Now()
	// Two half-ovals with a driven gap; spine may miss mid — hug must cover.
	mk := func(slot int, a0, a1 float64, n int) *Journey {
		samples := make([]JourneySample, 0, n)
		for i := 0; i < n; i++ {
			tf := float64(i) / float64(n-1)
			ang := a0 + (a1-a0)*tf
			samples = append(samples, JourneySample{
				T: now.Add(time.Duration(i+slot*50) * 40 * time.Millisecond),
				X: 90 * math.Cos(ang), Z: 55 * math.Sin(ang),
				Speed: 50, Progress: ang / (2 * math.Pi), HasProgress: true, OnTrack: true,
			})
		}
		return &Journey{ID: int64(slot), Slot: slot, Samples: samples}
	}
	gap0, gap1 := 0.9, 1.4
	js := []*Journey{
		mk(1, 0, gap0, 36),
		mk(2, 0, gap0, 36),
		mk(3, gap1, 2*math.Pi, 48),
		mk(4, gap1, 2*math.Pi, 48),
		// Longer arc through the hole so trails exist even if spine missed them.
		mk(5, gap0-0.15, gap1+0.15, 40),
		mk(6, gap0-0.1, gap1+0.1, 36),
		mk(7, gap0, gap1, 32),
	}
	secs := corridorRoad(js, 4)
	if len(secs) == 0 {
		t.Fatal("expected corridor")
	}
	mid := (gap0 + gap1) * 0.5
	px, pz := 90*math.Cos(mid), 55*math.Sin(mid)
	if nearestSectionDist(secs, px, pz) > 8 {
		t.Fatalf("dense trail hole still uncovered dist=%.1f", nearestSectionDist(secs, px, pz))
	}
	// Far void stays empty.
	if d := nearestSectionDist(secs, 0, 140); d < 12 {
		t.Fatalf("void invent dist=%.1f", d)
	}
}

func TestHugRejectsAsphaltFarFromPack(t *testing.T) {
	// Section entirely off pack must not survive hug (or falls back only if ALL gone).
	sec := Section{
		Points: []RibbonPoint{
			{X: 200, Z: 200}, {X: 210, Z: 200}, {X: 220, Z: 200},
			{X: 230, Z: 200}, {X: 240, Z: 200}, {X: 250, Z: 200},
			{X: 260, Z: 200}, {X: 270, Z: 200},
		},
		Width: 9, Hits: 5,
	}
	pack := []RibbonPoint{
		{X: 0, Z: 0}, {X: 5, Z: 0}, {X: 10, Z: 0}, {X: 15, Z: 0},
		{X: 20, Z: 0}, {X: 25, Z: 0}, {X: 30, Z: 0}, {X: 35, Z: 0},
	}
	real := Section{
		Points: []RibbonPoint{
			{X: 0, Z: 0}, {X: 5, Z: 0}, {X: 10, Z: 0}, {X: 15, Z: 0},
			{X: 20, Z: 0}, {X: 25, Z: 0}, {X: 30, Z: 0}, {X: 35, Z: 0},
		},
		Width: 8, Hits: 20,
	}
	got := trimCentrelineToPack([]Section{sec, real}, pack)
	for _, s := range got {
		for _, p := range s.Points {
			if p.X >= 190 {
				t.Fatalf("far invent section survived x=%.0f", p.X)
			}
		}
	}
}

func TestOccPaintSkipsJumpChords(t *testing.T) {
	now := time.Now()
	// Journey with a huge teleport — must not paint occupancy across the void.
	samples := make([]JourneySample, 0, 40)
	for i := 0; i < 20; i++ {
		samples = append(samples, JourneySample{
			T: now.Add(time.Duration(i) * 40 * time.Millisecond),
			X: float64(i) * 3, Z: 0, Speed: 40, OnTrack: true,
		})
	}
	for i := 0; i < 20; i++ {
		samples = append(samples, JourneySample{
			T: now.Add(time.Duration(20+i) * 40 * time.Millisecond),
			X: 200 + float64(i)*3, Z: 0, Speed: 40, OnTrack: true,
		})
	}
	cells, _ := buildOccupancy([]*Journey{{ID: 1, Slot: 1, Samples: samples}})
	// Mid void cell around x=100 should be empty.
	k := occKey(100, 0)
	if cells[k] != nil && cells[k].Hits > 0 {
		t.Fatalf("occupancy invented across jump at (100,0) hits=%d", cells[k].Hits)
	}
}
