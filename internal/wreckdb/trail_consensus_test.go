package wreckdb

import (
	"math"
	"testing"
	"time"
)

func TestTrailConsensusCoversFullOval(t *testing.T) {
	now := time.Now()
	mk := func(slot int, startFrac float64) *Journey {
		n := 96
		samples := make([]JourneySample, 0, n)
		for i := 0; i < n; i++ {
			p := math.Mod(startFrac+float64(i)/float64(n), 1)
			ang := p * 2 * math.Pi
			samples = append(samples, JourneySample{
				T: now.Add(time.Duration(i) * 40 * time.Millisecond),
				X: 90 * math.Cos(ang), Z: 55 * math.Sin(ang),
				Speed: 50, Progress: p, HasProgress: true, OnTrack: true,
			})
		}
		return &Journey{ID: int64(slot), Slot: slot, Samples: samples}
	}
	// Partial scaffolds that together cover the ring — must not leave a Sector-2-style hole.
	secs := trailConsensusRoad([]*Journey{
		mk(1, 0.0), mk(2, 0.35), mk(3, 0.7),
	}, 2)
	if len(secs) < 1 {
		t.Fatal("expected trail-consensus section")
	}
	span := pathSpanXZ(secs[0].Points)
	if span < 150 {
		t.Fatalf("coverage too small (hole?): span=%.1f", span)
	}
}

func TestTrailConsensusNeckNotDoubleStrip(t *testing.T) {
	now := time.Now()
	mk := func(slot int, lat float64) *Journey {
		n := 72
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
	secs := trailConsensusRoad([]*Journey{mk(1, -4), mk(2, 0), mk(3, 4), mk(4, -2)}, 2)
	if len(secs) != 1 {
		t.Fatalf("parallel trails must merge to 1 corridor, got %d", len(secs))
	}
}

func TestTrailConsensusBowTieNotSingleClosedBlob(t *testing.T) {
	now := time.Now()
	n := 120
	samples := make([]JourneySample, 0, n)
	for i := 0; i < n; i++ {
		p := (float64(i) + 0.5) / float64(n)
		var x, z float64
		if p < 0.5 {
			ang := p * 2 * 2 * math.Pi
			x, z = -40+40*math.Cos(ang), 25*math.Sin(ang)
		} else {
			ang := (p - 0.5) * 2 * 2 * math.Pi
			x, z = 40+40*math.Cos(ang), 25*math.Sin(ang)
		}
		samples = append(samples, JourneySample{
			T: now.Add(time.Duration(i) * 40 * time.Millisecond),
			X: x, Z: z, Speed: 45, Progress: p, HasProgress: true, OnTrack: true,
		})
	}
	j := &Journey{ID: 1, Slot: 1, Samples: samples}
	secs := trailConsensusRoad([]*Journey{j, j}, 2)
	if len(secs) < 1 {
		t.Fatal("expected bow-tie geometry")
	}
	// Union span across arcs (crossover split yields per-lobe ribbons).
	minX, maxX := math.MaxFloat64, -math.MaxFloat64
	minZ, maxZ := math.MaxFloat64, -math.MaxFloat64
	for _, s := range secs {
		for _, p := range s.Points {
			if p.X < minX {
				minX = p.X
			}
			if p.X > maxX {
				maxX = p.X
			}
			if p.Z < minZ {
				minZ = p.Z
			}
			if p.Z > maxZ {
				maxZ = p.Z
			}
		}
	}
	span := math.Hypot(maxX-minX, maxZ-minZ)
	if span < 90 {
		t.Fatalf("lost a lobe: union span=%.1f secs=%d", span, len(secs))
	}
	// Must not be one closed self-crossing blob.
	if len(secs) == 1 && secs[0].Closed {
		t.Fatal("single closed bow-tie ribbon = crossover blob")
	}
}

func TestSpliceTrailCoverageFillsHole(t *testing.T) {
	// Scaffold missing the right semicircle; trail has full oval.
	scaffold := make([]RibbonPoint, 0, 40)
	for i := 0; i < 40; i++ {
		ang := math.Pi * float64(i) / 39 // left half
		scaffold = append(scaffold, RibbonPoint{X: 80 * math.Cos(ang+math.Pi/2), Z: 50 * math.Sin(ang+math.Pi/2)})
	}
	trail := make([]RibbonPoint, 0, 64)
	for i := 0; i < 64; i++ {
		ang := 2 * math.Pi * float64(i) / 63
		trail = append(trail, RibbonPoint{X: 80 * math.Cos(ang), Z: 50 * math.Sin(ang)})
	}
	filled := spliceTrailCoverage(scaffold, trail)
	if pathSpanXZ(filled) < pathSpanXZ(scaffold)*1.2 {
		t.Fatalf("splice should cover hole: before=%.1f after=%.1f", pathSpanXZ(scaffold), pathSpanXZ(filled))
	}
}
