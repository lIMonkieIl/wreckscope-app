package wreckdb

import (
	"math"
	"testing"
	"time"
)

// ovalArc builds an open elliptical arc (angles in radians).
func ovalArc(rx, rz, lat, a0, a1 float64, n int) []RibbonPoint {
	if n < 2 {
		n = 2
	}
	out := make([]RibbonPoint, 0, n)
	for i := 0; i < n; i++ {
		t := float64(i) / float64(n-1)
		ang := a0 + (a1-a0)*t
		nx, nz := math.Cos(ang+math.Pi/2), math.Sin(ang+math.Pi/2)
		out = append(out, RibbonPoint{
			X: rx*math.Cos(ang) + lat*nx,
			Z: rz*math.Sin(ang) + lat*nz,
		})
	}
	return out
}

func TestAbsorbParallelGhostWideDualOval(t *testing.T) {
	// Residual wipe-smoke class: inbound/outbound packs ~8–9 m apart (thin width).
	inner := Section{Points: ovalArc(100, 60, -4.5, 0, 2*math.Pi*0.92, 72), Width: 6, Hits: 40, Closed: false}
	outer := Section{Points: ovalArc(100, 60, 4.5, 0, 2*math.Pi*0.92, 68), Width: 6, Hits: 28, Closed: false}
	got := absorbParallelGhostSections([]Section{inner, outer})
	if len(got) != 1 {
		t.Fatalf("wide dual oval ghosts should absorb to 1, got %d", len(got))
	}
}

func TestAbsorbParallelGhostPartialOverlapArcs(t *testing.T) {
	// Same asphalt, low mutual cover (racing-line vs outer half-shift).
	a := Section{Points: ovalArc(110, 65, -4.0, 0.05, 2*math.Pi*0.62, 60), Width: 7, Hits: 30, Closed: false}
	b := Section{Points: ovalArc(110, 65, 4.2, 0.55, 2*math.Pi*0.98, 58), Width: 7, Hits: 22, Closed: false}
	got := absorbParallelGhostSections([]Section{a, b})
	if len(got) != 1 {
		t.Fatalf("partial-overlap parallel arcs should absorb to 1, got %d", len(got))
	}
}

func TestBridgeCollinearArmGapsLongStraight(t *testing.T) {
	// Paperclip long arm: ~85 m end gap (above old 70 m const), same heading, mild lateral.
	left := Section{
		Points: []RibbonPoint{{X: 0, Z: 0}, {X: 40, Z: 0}, {X: 80, Z: 0}, {X: 120, Z: 1}},
		Width:  8, Hits: 12, Closed: false,
	}
	right := Section{
		Points: []RibbonPoint{{X: 205, Z: 4}, {X: 240, Z: 4}, {X: 280, Z: 5}, {X: 320, Z: 5}},
		Width:  8, Hits: 10, Closed: false,
	}
	gap := math.Hypot(205-120, 4-1)
	pack := append(append([]RibbonPoint(nil), left.Points...), right.Points...)
	for i := 1; i <= 10; i++ {
		t := float64(i) / 11
		pack = append(pack, RibbonPoint{X: 120*(1-t) + 205*t, Z: 1*(1-t) + 4*t})
	}
	got := bridgeCollinearArmGaps([]Section{left, right}, corridorCollinearGap, pack)
	if len(got) != 1 {
		t.Fatalf("collinear ~%.0fm gap should bridge to 1, got %d (gap const=%.0f)", gap, len(got), corridorCollinearGap)
	}
	if polylineLength(got[0].Points) < 280 {
		t.Fatalf("bridged length too short: %.1f", polylineLength(got[0].Points))
	}
}

func TestStitchContinuousCorridorsNearEnds(t *testing.T) {
	// Half-ovals with ~48 m end gap — beyond old 40 m snap, within hardened snap.
	a := Section{Points: ovalArc(90, 50, 0, -0.2, math.Pi*0.92, 50), Width: 8, Hits: 20, Closed: false}
	b := Section{Points: ovalArc(90, 50, 0, math.Pi*0.92+0.55, 2*math.Pi-0.1, 48), Width: 8, Hits: 18, Closed: false}
	ea := a.Points[len(a.Points)-1]
	hb := b.Points[0]
	gap := math.Hypot(ea.X-hb.X, ea.Z-hb.Z)
	pack := append(append([]RibbonPoint(nil), a.Points...), b.Points...)
	for i := 1; i <= 6; i++ {
		t := float64(i) / 7
		pack = append(pack, RibbonPoint{X: ea.X*(1-t) + hb.X*t, Z: ea.Z*(1-t) + hb.Z*t})
	}
	got := stitchContinuousCorridors([]Section{a, b}, corridorJoinSnap, pack)
	if len(got) != 1 {
		t.Fatalf("near-end half-ovals should stitch to 1, got %d (end gap=%.1f, snap=%.0f)", len(got), gap, corridorJoinSnap)
	}
}

func TestCorridorRoadWideDualPlusGap(t *testing.T) {
	now := time.Now()
	mkHalf := func(slot int, lat float64, a0, a1 float64) *Journey {
		n := 55
		samples := make([]JourneySample, 0, n)
		for i := 0; i < n; i++ {
			tfrac := float64(i) / float64(n-1)
			ang := a0 + (a1-a0)*tfrac
			nx, nz := math.Cos(ang+math.Pi/2), math.Sin(ang+math.Pi/2)
			samples = append(samples, JourneySample{
				T:          now.Add(time.Duration(i+slot*100) * 40 * time.Millisecond),
				X:          100*math.Cos(ang) + lat*nx,
				Z:          58*math.Sin(ang) + lat*nz,
				Speed:      50,
				Progress:   ang / (2 * math.Pi),
				HasProgress: true,
				OnTrack:    true,
			})
		}
		return &Journey{ID: int64(slot), Slot: slot, Samples: samples}
	}
	// Dual packs on each half-oval with a missing arc between halves.
	js := []*Journey{
		mkHalf(1, -3.0, 0.05, math.Pi*0.85),
		mkHalf(2, 3.0, 0.05, math.Pi*0.85),
		mkHalf(3, -3.0, math.Pi*0.85+0.55, 2*math.Pi-0.05),
		mkHalf(4, 3.0, math.Pi*0.85+0.55, 2*math.Pi-0.05),
		mkHalf(5, 0, 0.1, math.Pi*0.8),
	}
	secs := corridorRoad(js, 3)
	if len(secs) != 1 {
		t.Fatalf("wide dual + collinear gap oval should emit 1 continuous strip, got %d", len(secs))
	}
}

func TestAbsorbKeepsCrossingArms(t *testing.T) {
	// Open-X arms must NOT absorb into one ribbon (Bonebreaker class).
	horiz := make([]RibbonPoint, 0, 17)
	vert := make([]RibbonPoint, 0, 17)
	for i := -8; i <= 8; i++ {
		horiz = append(horiz, RibbonPoint{X: float64(i) * 5, Z: 0})
		vert = append(vert, RibbonPoint{X: 0, Z: float64(i) * 5})
	}
	got := absorbParallelGhostSections([]Section{
		{Points: horiz, Width: 8, Hits: 20, Closed: false},
		{Points: vert, Width: 8, Hits: 18, Closed: false},
	})
	if len(got) != 2 {
		t.Fatalf("crossing arms must stay 2 sections, got %d", len(got))
	}
}
