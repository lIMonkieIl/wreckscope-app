package wreckdb

import (
	"math"
	"testing"
	"time"
)

func TestCorridorCoversAllDrivenSamples(t *testing.T) {
	now := time.Now()
	mk := func(slot int, lat float64) *Journey {
		n := 80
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
	// Dense pack ±3m — hug that core; centreline must track pack so outer trails sit under fill.
	js := []*Journey{mk(1, -3), mk(2, 0), mk(3, 3), mk(4, -1.5), mk(5, 1.5)}
	secs := corridorRoad(js, 2)
	if len(secs) < 1 {
		t.Fatal("expected corridor section")
	}
	if secs[0].Width > 9.0 {
		t.Fatalf("width not hugging pack: %.1f want ≤9", secs[0].Width)
	}
	outside := 0
	n := 0
	for _, j := range js {
		for _, s := range j.Samples {
			n++
			best := math.MaxFloat64
			half := 0.0
			for _, sec := range secs {
				_, d := nearestPriorOnSegment(sec.Points, s.X, s.Z)
				if d < best {
					best = d
					half = sec.Width * 0.5
				}
			}
			if best > half+1.25 {
				outside++
			}
		}
	}
	if outside > n/5 {
		t.Fatalf("dense pack outside fill: %d/%d width=%.2f", outside, n, secs[0].Width)
	}
}

func TestCorridorNoHoleOnPartialJourneys(t *testing.T) {
	now := time.Now()
	mk := func(slot int, start, end float64) *Journey {
		n := 48
		samples := make([]JourneySample, 0, n)
		for i := 0; i < n; i++ {
			p := start + (end-start)*float64(i)/float64(n-1)
			ang := p * 2 * math.Pi
			samples = append(samples, JourneySample{
				T: now.Add(time.Duration(i) * 40 * time.Millisecond),
				X: 80 * math.Cos(ang), Z: 50 * math.Sin(ang),
				Speed: 45, Progress: p, HasProgress: true, OnTrack: true,
			})
		}
		return &Journey{ID: int64(slot), Slot: slot, Samples: samples}
	}
	secs := corridorRoad([]*Journey{
		mk(1, 0.0, 0.4), mk(2, 0.35, 0.75), mk(3, 0.7, 1.05),
	}, 1)
	if len(secs) < 1 {
		t.Fatal("expected corridor")
	}
	span := 0.0
	for _, sec := range secs {
		if s := pathSpanXZ(sec.Points); s > span {
			span = s
		}
	}
	if span < 130 {
		t.Fatalf("partial journeys left a hole: span=%.1f sections=%d", span, len(secs))
	}
}

func TestEnsureDrivenCoverAfterWarp(t *testing.T) {
	now := time.Now()
	n := 64
	samples := make([]JourneySample, 0, n)
	for i := 0; i < n; i++ {
		p := (float64(i) + 0.5) / float64(n)
		ang := p * 2 * math.Pi
		samples = append(samples, JourneySample{
			T: now.Add(time.Duration(i) * 40 * time.Millisecond),
			X: 80 * math.Cos(ang), Z: 50 * math.Sin(ang),
			Speed: 45, Progress: p, HasProgress: true, OnTrack: true,
		})
	}
	j := &Journey{ID: 1, Slot: 1, Samples: samples}
	secs := corridorRoad([]*Journey{j}, 1)
	if len(secs) < 1 {
		t.Fatal("expected section")
	}
	// Simulate prior/blend warping the centreline inward, leaving skinny width.
	secs[0].Width = 6
	for i := range secs[0].Points {
		secs[0].Points[i].X *= 0.92
		secs[0].Points[i].Z *= 0.92
	}
	secs = ensureDrivenCover(secs, []*Journey{j})
	outside := 0
	for _, s := range samples {
		best := math.MaxFloat64
		half := 0.0
		for _, sec := range secs {
			_, d := nearestPriorOnSegment(sec.Points, s.X, s.Z)
			if d < best {
				best = d
				half = sec.Width * 0.5
			}
		}
		if best > half+1.5 {
			outside++
		}
	}
	// Asphalt strip: dense-core restore, not full runoff cover after warp.
	if outside > len(samples)/2 {
		t.Fatalf("after warp, %d/%d samples outside fill w=%.2f", outside, len(samples), secs[0].Width)
	}
	if secs[0].Width > corridorMaxWidth+0.01 {
		t.Fatalf("warp cover bloated width: %.1f", secs[0].Width)
	}
}

func TestCorridorFigure8CoversBothLobesAndStraights(t *testing.T) {
	now := time.Now()
	mk := func(slot int, phase float64) *Journey {
		n := 140
		samples := make([]JourneySample, 0, n)
		for i := 0; i < n; i++ {
			p := (float64(i)+phase)/float64(n)
			ang := p * 2 * math.Pi
			// Lemniscate of Gerono — top/bottom arcs sit ~within neckMergeDist of each other.
			samples = append(samples, JourneySample{
				T: now.Add(time.Duration(i) * 40 * time.Millisecond),
				X: 80 * math.Sin(ang),
				Z: 40 * math.Sin(ang) * math.Cos(ang),
				Speed: 55, Progress: p, HasProgress: true, OnTrack: true,
			})
		}
		return &Journey{ID: int64(slot), Slot: slot, Samples: samples}
	}
	js := []*Journey{mk(1, 0), mk(2, 0.08), mk(3, 0.16), mk(4, 0.24), mk(5, 0.4)}
	secs := corridorRoad(js, 2)
	if len(secs) < 1 {
		t.Fatal("expected corridor on figure-8")
	}
	// Every driven sample must sit under some section fill (no trail-only gaps).
	outside := 0
	var worst float64
	for _, j := range js {
		for _, s := range j.Samples {
			best := math.MaxFloat64
			half := 0.0
			for _, sec := range secs {
				_, d := nearestPriorOnSegment(sec.Points, s.X, s.Z)
				if d < best {
					best = d
					half = sec.Width * 0.5
				}
			}
			if best > half+1.0 {
				outside++
				if best-half > worst {
					worst = best - half
				}
			}
		}
	}
	// Allow a small fringe after crossover split; pack must still be covered.
	n := 0
	for _, j := range js {
		n += len(j.Samples)
	}
	if outside > n/10 {
		t.Fatalf("figure-8 corridor left %d/%d driven samples outside fill (worst slack=%.1f); sections=%d", outside, n, worst, len(secs))
	}
	for _, sec := range secs {
		if sec.Width > corridorMaxWidth+0.01 {
			t.Fatalf("figure-8 width hit bloat wall: w=%.1f max=%.1f", sec.Width, corridorMaxWidth)
		}
	}
	// X-split yields per-lobe arcs; union bbox must still cover the full figure-8.
	minX, maxX := math.MaxFloat64, -math.MaxFloat64
	minZ, maxZ := math.MaxFloat64, -math.MaxFloat64
	for _, sec := range secs {
		for _, p := range sec.Points {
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
	if span < 120 {
		t.Fatalf("figure-8 corridor span too small (holes/collapse): %.1f sections=%d", span, len(secs))
	}
}

func TestCorridorWidthHugsTrailPack(t *testing.T) {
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
	// Dense pack ±2.5m + sparse runoff at 6–8m must not wall-bloat (reject 5.5).
	js := []*Journey{mk(1, -2.5), mk(2, 0), mk(3, 2.5), mk(4, 6), mk(5, 8), mk(6, 18)}
	secs := corridorRoad(js, 2)
	if len(secs) < 1 {
		t.Fatal("expected corridor")
	}
	// Asphalt strip: denser-core width toward minimap, not runoff/fence cover.
	if secs[0].Width > 8.0 {
		t.Fatalf("runoff bloated asphalt width: got %.1f want ≤8.0", secs[0].Width)
	}
	if secs[0].Width > corridorMaxWidth {
		t.Fatalf("width exceeded max: %.1f", secs[0].Width)
	}
	if secs[0].Width < 3.0 {
		t.Fatalf("dense pack width too skinny: %.1f", secs[0].Width)
	}
}

func TestAsphaltStripWidthBelowFenceBlob(t *testing.T) {
	now := time.Now()
	mk := func(slot int, lat float64) *Journey {
		n := 80
		samples := make([]JourneySample, 0, n)
		for i := 0; i < n; i++ {
			p := (float64(i) + 0.5) / float64(n)
			ang := p * 2 * math.Pi
			samples = append(samples, JourneySample{
				T: now.Add(time.Duration(i) * 40 * time.Millisecond),
				X: 95*math.Cos(ang) + lat*math.Cos(ang+math.Pi/2),
				Z: 55*math.Sin(ang) + lat*math.Sin(ang+math.Pi/2),
				Speed: 50, Progress: p, HasProgress: true, OnTrack: true,
			})
		}
		return &Journey{ID: int64(slot), Slot: slot, Samples: samples}
	}
	// Racing core ±2m plus grass/fence probes at 7–12m (OnTrack-like NORMAL).
	js := []*Journey{mk(1, -2), mk(2, 0), mk(3, 2), mk(4, 7), mk(5, 12)}
	secs := corridorRoad(js, 4)
	if len(secs) < 1 {
		t.Fatal("expected corridor")
	}
	if secs[0].Width > 7.5 {
		t.Fatalf("want minimap-like strip, got fence-ish width %.1f", secs[0].Width)
	}
	// Dense pack must still sit under fill (not paper-thin).
	if secs[0].Width < 3.5 {
		t.Fatalf("strip too thin for ±2m pack: %.1f", secs[0].Width)
	}
}

func TestSurfaceRacingLikeGates(t *testing.T) {
	if !surfaceRacingLike(0x2) || !surfaceRacingLike(0x5) { // TARMAC / DIRT
		t.Fatal("racing surfaces must pass")
	}
	if surfaceRacingLike(0xe) || surfaceRacingLike(0xf) || surfaceRacingLike(0x1) {
		t.Fatal("foliage/slowdown/nocontact must fail")
	}
}

func TestAsphaltLatPercentilePromotesWithSessions(t *testing.T) {
	p1 := asphaltLatPercentile(1)
	p5 := asphaltLatPercentile(5)
	p10 := asphaltLatPercentile(10)
	if !(p1 < p5 && p5 <= p10 && p10 <= corridorLatPercentileHi+0.001) {
		t.Fatalf("percentile promote broken: 1=%.3f 5=%.3f 10=%.3f", p1, p5, p10)
	}
	if p10 > 0.90 {
		t.Fatalf("must stay below fence cover: %.3f", p10)
	}
}

func TestExplodeSelfCrossingOpensFigure8(t *testing.T) {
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
	secs := corridorRoad([]*Journey{{ID: 1, Slot: 1, Samples: samples}}, 2)
	if len(secs) < 1 {
		t.Fatal("expected figure-8 corridor")
	}
	// Phase C: no closed self-crossing ribbon left after explode-in-pipeline.
	for _, s := range secs {
		if s.Closed && corridorHasCrossover(s.Points) {
			t.Fatal("closed self-cross must not remain after Phase C explode")
		}
	}
}

func TestCorridorSpineOnPackMedian(t *testing.T) {
	now := time.Now()
	mk := func(slot int, lat float64) *Journey {
		n := 80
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
	// Asymmetric pack: more samples at +2 than -1 → median ~+1; spine must sit there.
	js := []*Journey{mk(1, -1), mk(2, 2), mk(3, 2), mk(4, 2), mk(5, 0)}
	secs := corridorRoad(js, 2)
	if len(secs) < 1 {
		t.Fatal("expected corridor")
	}
	// Sample mid-arc centreline vs expected oval at lat≈+1.
	mid := secs[0].Points[len(secs[0].Points)/2]
	ang := math.Atan2(mid.Z, mid.X)
	expX := 90*math.Cos(ang) + 1*math.Cos(ang+math.Pi/2)
	expZ := 55*math.Sin(ang) + 1*math.Sin(ang+math.Pi/2)
	d := math.Hypot(mid.X-expX, mid.Z-expZ)
	if d > 4.0 {
		t.Fatalf("spine not on pack median: mid=(%.1f,%.1f) want≈(%.1f,%.1f) d=%.1f", mid.X, mid.Z, expX, expZ, d)
	}
}

func TestCorridorSingleComponentNotShattered(t *testing.T) {
	now := time.Now()
	n := 100
	samples := make([]JourneySample, 0, n)
	for i := 0; i < n; i++ {
		p := (float64(i) + 0.5) / float64(n)
		ang := p * 2 * math.Pi
		samples = append(samples, JourneySample{
			T: now.Add(time.Duration(i) * 40 * time.Millisecond),
			X: 100 * math.Cos(ang), Z: 60 * math.Sin(ang),
			Speed: 50, Progress: p, HasProgress: true, OnTrack: true,
		})
	}
	secs := corridorRoad([]*Journey{{ID: 1, Slot: 1, Samples: samples}}, 2)
	if len(secs) != 1 {
		t.Fatalf("simple oval corridor should be 1 continuous section, got %d", len(secs))
	}
}

func TestCorridorAbsorbsDualParallelStrips(t *testing.T) {
	now := time.Now()
	mk := func(slot int, lat float64) *Journey {
		n := 90
		samples := make([]JourneySample, 0, n)
		for i := 0; i < n; i++ {
			p := (float64(i) + 0.5) / float64(n)
			ang := p * 2 * math.Pi
			samples = append(samples, JourneySample{
				T: now.Add(time.Duration(i) * 40 * time.Millisecond),
				X: 95*math.Cos(ang) + lat*math.Cos(ang+math.Pi/2),
				Z: 55*math.Sin(ang) + lat*math.Sin(ang+math.Pi/2),
				Speed: 50, Progress: p, HasProgress: true, OnTrack: true,
			})
		}
		return &Journey{ID: int64(slot), Slot: slot, Samples: samples}
	}
	// Two tight parallel packs (dual ghost strips) must collapse to one paint ribbon.
	js := []*Journey{mk(1, -1.2), mk(2, -1.0), mk(3, 1.0), mk(4, 1.2), mk(5, 0)}
	secs := corridorRoad(js, 3)
	if len(secs) != 1 {
		t.Fatalf("dual parallel oval strips should absorb to 1 section, got %d", len(secs))
	}
}

