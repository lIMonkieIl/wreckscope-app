package wreckdb

import (
	"math"
	"testing"
	"time"
)

func TestBridgeNearEndGapsSealsOvalCurve(t *testing.T) {
	// Two half-ovals with ~28 m end gaps on a curve (collinear cos often shy).
	a := Section{Points: ovalArc(90, 55, 0, 0.05, math.Pi*0.92, 48), Width: 7, Hits: 20, Closed: false}
	b := Section{Points: ovalArc(90, 55, 0, math.Pi*0.92+0.42, 2*math.Pi-0.08, 48), Width: 7, Hits: 18, Closed: false}
	ea := a.Points[len(a.Points)-1]
	hb := b.Points[0]
	gap := math.Hypot(ea.X-hb.X, ea.Z-hb.Z)
	if gap < 8 || gap > corridorJoinSnap*1.25 {
		t.Fatalf("fixture end gap %.1f out of expected curve-gap band", gap)
	}
	// Driven pack along both arcs + the gap (oval seal must survive invent-tighten).
	var pack []RibbonPoint
	for _, sec := range []Section{a, b} {
		pack = append(pack, sec.Points...)
	}
	// Fill the curve gap with synthetic driven hits.
	for i := 1; i <= 8; i++ {
		t := float64(i) / 9
		pack = append(pack, RibbonPoint{
			X: ea.X*(1-t) + hb.X*t,
			Z: ea.Z*(1-t) + hb.Z*t,
		})
	}
	got := bridgeNearEndGaps([]Section{a, b}, corridorJoinSnap, pack)
	if len(got) != 1 {
		t.Fatalf("curve end gap should seal to 1 section, got %d (gap=%.1f)", len(got), gap)
	}
}

func TestCorridorRoadSealsOvalMissingArc(t *testing.T) {
	now := time.Now()
	// Dense pack on most of the oval; one short arc only covered by 1–2 journeys
	// (smoke class: bots drive the hole while spine left a gap).
	mk := func(slot int, lat float64, a0, a1 float64, n int) *Journey {
		samples := make([]JourneySample, 0, n)
		for i := 0; i < n; i++ {
			tfrac := float64(i) / float64(n-1)
			ang := a0 + (a1-a0)*tfrac
			nx, nz := math.Cos(ang+math.Pi/2), math.Sin(ang+math.Pi/2)
			samples = append(samples, JourneySample{
				T: now.Add(time.Duration(i+slot*80) * 40 * time.Millisecond),
				X: 100*math.Cos(ang) + lat*nx,
				Z: 60*math.Sin(ang) + lat*nz,
				Speed: 50, Progress: ang / (2 * math.Pi), HasProgress: true, OnTrack: true,
			})
		}
		return &Journey{ID: int64(slot), Slot: slot, Samples: samples}
	}
	gap0, gap1 := 1.05, 1.55 // radians — missing spine sector
	js := []*Journey{
		mk(1, -2, 0.0, gap0, 40),
		mk(2, 0, 0.0, gap0, 40),
		mk(3, 2, 0.0, gap0, 40),
		mk(4, -2, gap1, 2*math.Pi, 50),
		mk(5, 0, gap1, 2*math.Pi, 50),
		mk(6, 2, gap1, 2*math.Pi, 50),
		// Orphan drivers through the hole.
		mk(7, 0, gap0-0.05, gap1+0.05, 24),
		mk(8, 1, gap0, gap1, 20),
	}
	secs := corridorRoad(js, 3)
	if len(secs) != 1 {
		t.Fatalf("oval with driven gap arc should emit 1 continuous strip, got %d", len(secs))
	}
	// Probe mid-gap angle should sit under fill.
	mid := (gap0 + gap1) * 0.5
	px, pz := 100*math.Cos(mid), 60*math.Sin(mid)
	if nearestSectionDist(secs, px, pz) > secs[0].Width*0.65+2 {
		t.Fatalf("gap arc still uncovered dist=%.1f width=%.1f", nearestSectionDist(secs, px, pz), secs[0].Width)
	}
}

func TestAbsorbStillKillsDualAfterNearEndBridge(t *testing.T) {
	inner := Section{Points: ovalArc(100, 60, -3.5, 0, 2*math.Pi*0.9, 60), Width: 7, Hits: 30, Closed: false}
	outer := Section{Points: ovalArc(100, 60, 3.5, 0, 2*math.Pi*0.9, 58), Width: 7, Hits: 22, Closed: false}
	// Near-end bridge must not create a second lasting strip after absorb.
	pack := append(append([]RibbonPoint(nil), inner.Points...), outer.Points...)
	joined := bridgeNearEndGaps([]Section{inner, outer}, corridorJoinSnap, pack)
	got := absorbParallelGhostSections(joined)
	if len(got) != 1 {
		t.Fatalf("dual parallel must still absorb to 1 after near-end pass, got %d", len(got))
	}
}
