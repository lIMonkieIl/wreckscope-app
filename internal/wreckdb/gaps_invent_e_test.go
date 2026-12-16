package wreckdb

import (
	"math"
	"testing"
	"time"
)

func TestPackPolylineBetweenFollowsCurveNotVoid(t *testing.T) {
	a := RibbonPoint{X: 0, Z: 0}
	b := RibbonPoint{X: 40, Z: 0}
	// Empty mid — invent-tighten class.
	endsOnly := []RibbonPoint{{X: 0, Z: 0}, {X: 40, Z: 0}, {X: -5, Z: 0}, {X: 45, Z: 0},
		{X: 0, Z: 1}, {X: 40, Z: 1}, {X: 0, Z: -1}, {X: 40, Z: -1}}
	if _, ok := packPolylineBetween(a, b, endsOnly); ok {
		t.Fatal("empty void must not pack-seal")
	}
	// Arc bulge above the chord — live trail through the gap.
	var arc []RibbonPoint
	for i := 0; i <= 20; i++ {
		tfrac := float64(i) / 20
		x := 40 * tfrac
		z := 12 * math.Sin(tfrac*math.Pi) // peak ~12 m off chord
		arc = append(arc, RibbonPoint{X: x, Z: z})
	}
	mid, ok := packPolylineBetween(a, b, arc)
	if !ok || len(mid) < 3 {
		t.Fatalf("driven arc must pack-seal, ok=%v n=%d", ok, len(mid))
	}
	// Mid path should sit near the arc peak, not on the empty chord.
	peak := mid[len(mid)/2]
	if math.Abs(peak.Z) < 4 {
		t.Fatalf("pack seal should follow arc bulge, mid Z=%.1f", peak.Z)
	}
}

func TestCloseNearOpenRingsVetoesEmptyChord(t *testing.T) {
	// U-shape: ends at top-left / top-right — closing paints across empty sky.
	pts := make([]RibbonPoint, 0, 40)
	for i := 0; i <= 12; i++ {
		pts = append(pts, RibbonPoint{X: -20, Z: 20 - float64(i)*4}) // down left
	}
	for i := 1; i <= 10; i++ {
		pts = append(pts, RibbonPoint{X: -20 + float64(i)*4, Z: -28}) // along bottom
	}
	for i := 1; i <= 12; i++ {
		pts = append(pts, RibbonPoint{X: 20, Z: -28 + float64(i)*4}) // up right
	}
	sec := Section{Points: pts, Width: 8, Hits: 20, Closed: false}
	a, b := pts[0], pts[len(pts)-1]
	gap := math.Hypot(a.X-b.X, a.Z-b.Z)
	if gap < 20 || gap > corridorJoinSnap {
		t.Fatalf("fixture gap %.1f not in close band", gap)
	}
	endsOnly := append([]RibbonPoint(nil), pts...)
	if chordHasDrivenEvidence(a, b, endsOnly) {
		t.Fatal("U-shape top chord must be empty")
	}
	got := closeNearOpenRings([]Section{sec}, corridorJoinSnap, endsOnly)
	if got[0].Closed {
		t.Fatal("empty end→start must not close (invent chord)")
	}
	// Trail along the top closes honestly.
	pack := append([]RibbonPoint(nil), pts...)
	for x := -35.0; x <= 35; x += 5 {
		pack = append(pack, RibbonPoint{X: x, Z: 30})
	}
	got = closeNearOpenRings([]Section{sec}, corridorJoinSnap, pack)
	if !got[0].Closed {
		t.Fatal("driven top trail should close")
	}
}

func TestJoinUsesPackSealWhenChordEmpty(t *testing.T) {
	// Horizontal arms; straight mid empty; curved trail below connects ends.
	left := []RibbonPoint{{X: 0, Z: 0}, {X: 20, Z: 0}, {X: 40, Z: 0}}
	right := []RibbonPoint{{X: 80, Z: 0}, {X: 100, Z: 0}, {X: 120, Z: 0}}
	ea, hb := left[len(left)-1], right[0]
	endsOnly := append(append([]RibbonPoint(nil), left...), right...)
	for i := 0; i < 6; i++ {
		endsOnly = append(endsOnly, left[i%3], right[i%3])
	}
	if chordHasDrivenEvidence(ea, hb, endsOnly) {
		t.Fatal("fixture chord should be empty without gap pack")
	}
	if _, ok := joinNearestEndsWithBridge(left, right, 50, endsOnly); ok {
		t.Fatal("empty pack must still veto")
	}
	// Curved trail under the gap (bulge off chord).
	pack := append([]RibbonPoint(nil), endsOnly...)
	for i := 0; i <= 16; i++ {
		tf := float64(i) / 16
		x := 40 + 40*tf
		z := -14 * math.Sin(tf*math.Pi)
		pack = append(pack, RibbonPoint{X: x, Z: z})
	}
	joined, ok := joinNearestEndsWithBridge(left, right, 50, pack)
	if !ok {
		t.Fatal("trail pack through curve gap must seal")
	}
	if polylineLength(joined) < 100 {
		t.Fatalf("joined too short len=%.1f", polylineLength(joined))
	}
}

func TestCorridorRoadSealsDrivenGapKeepsVoidEmpty(t *testing.T) {
	now := time.Now()
	// Oval with driven gap arc + empty probes off-track (same spirit as invent + C).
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
	gap0, gap1 := 1.05, 1.55
	js := []*Journey{
		mk(1, -2, 0.0, gap0, 40),
		mk(2, 0, 0.0, gap0, 40),
		mk(3, 2, 0.0, gap0, 40),
		mk(4, -2, gap1, 2*math.Pi, 50),
		mk(5, 0, gap1, 2*math.Pi, 50),
		mk(6, 2, gap1, 2*math.Pi, 50),
		mk(7, 0, gap0-0.05, gap1+0.05, 24),
		mk(8, 1, gap0, gap1, 20),
	}
	secs := corridorRoad(js, 3)
	if len(secs) == 0 {
		t.Fatal("expected corridor")
	}
	mid := (gap0 + gap1) * 0.5
	px, pz := 100*math.Cos(mid), 60*math.Sin(mid)
	if nearestSectionDist(secs, px, pz) > 10 {
		t.Fatalf("driven gap still open dist=%.1f", nearestSectionDist(secs, px, pz))
	}
	// Off-track void must stay empty.
	if nearestSectionDist(secs, 0, 0) < 25 {
		// oval surrounds origin — pick outside
	}
	if d := nearestSectionDist(secs, 0, 120); d < 10 {
		t.Fatalf("invented asphalt in void dist=%.1f", d)
	}
}

func TestGeomCodeIsE2(t *testing.T) {
	if CurrentGeomCode != "e2" {
		t.Fatalf("want e2 got %s", CurrentGeomCode)
	}
}
