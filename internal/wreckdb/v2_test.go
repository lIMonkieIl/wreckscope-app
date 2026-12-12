package wreckdb

import (
	"math"
	"path/filepath"
	"testing"
	"time"
)

func ingestOval(learn *Learner, now time.Time, n int, closedFrac float64) {
	learn.rebuildEvery = 0
	for i := 0; i < n; i++ {
		p := (float64(i) + 0.5) / float64(n)
		if p > closedFrac {
			break
		}
		ang := p * 2 * math.Pi
		learn.Ingest([]Sample{{
			X: 100 * math.Cos(ang), Y: 0, Z: 60 * math.Sin(ang),
			Speed: 50, OnTrack: true, Racing: true,
			Progress: p, HasProgress: true,
			Heading: ang + math.Pi/2, HasHeading: true,
			Slot: 1, Updated: now.Add(time.Duration(i) * 40 * time.Millisecond),
		}}, now.Add(time.Duration(i)*40*time.Millisecond))
	}
}

func TestV2OvalGrowsOpenThenCloses(t *testing.T) {
	learn := NewLearner(nil)
	learn.SetTrack("oval", "Oval")
	now := time.Now()
	ingestOval(learn, now, 96, 0.35)
	learn.pushRibbon = true
	info := learn.Snapshot()
	if len(info.Ribbons) == 0 {
		t.Fatal("expected open ribbon from partial oval journeys")
	}
	if info.Ribbons[0].Closed {
		t.Fatal("partial oval must not close")
	}

	ingestOval(learn, now.Add(time.Second), 192, 1.0)
	// Second full lap same slot continues journey
	for lap := 0; lap < 2; lap++ {
		for i := 0; i < 192; i++ {
			p := (float64(i) + 0.5) / 192
			ang := p * 2 * math.Pi
			ts := now.Add(time.Duration(2+lap)*time.Second + time.Duration(i)*40*time.Millisecond)
			learn.Ingest([]Sample{{
				X: 100 * math.Cos(ang), Z: 60 * math.Sin(ang),
				Speed: 50, OnTrack: true, Racing: true,
				Progress: p, HasProgress: true,
				Heading: ang + math.Pi/2, HasHeading: true,
				Slot: 1, Updated: ts,
			}}, ts)
		}
	}
	learn.pushRibbon = true
	info = learn.Snapshot()
	if len(info.Ribbons) == 0 {
		t.Fatal("expected oval ribbon")
	}
	span := pathSpanXZ(info.Ribbons[0].Points)
	if span < 80 {
		t.Fatalf("oval too small: span=%.1f", span)
	}
}

func TestV2BowTieBothLobesFromJourneys(t *testing.T) {
	learn := NewLearner(nil)
	learn.rebuildEvery = 0
	learn.SetTrack("bone", "Bonebreaker")
	now := time.Now()
	// Drive the bow-tie: left lobe then right lobe in one continuous journey.
	n := 120
	for i := 0; i < n; i++ {
		p := (float64(i) + 0.5) / float64(n)
		var x, z float64
		if p < 0.5 {
			ang := p * 2 * 2 * math.Pi
			x = -40 + 25*math.Cos(ang)
			z = 25 * math.Sin(ang)
		} else {
			ang := (p - 0.5) * 2 * 2 * math.Pi
			x = 40 + 25*math.Cos(ang)
			z = 25 * math.Sin(ang)
		}
		// Crossover step between lobes is large spatially but continuous in time/progress.
		ts := now.Add(time.Duration(i) * 50 * time.Millisecond)
		learn.Ingest([]Sample{{
			X: x, Z: z, Speed: 45, OnTrack: true, Racing: true,
			Progress: p, HasProgress: true,
			Heading: 0, HasHeading: true,
			Slot: 3, Updated: ts,
		}}, ts)
	}
	// Reinforce with a second car.
	for i := 0; i < n; i++ {
		p := (float64(i) + 0.5) / float64(n)
		var x, z float64
		if p < 0.5 {
			ang := p * 2 * 2 * math.Pi
			x = -40 + 25*math.Cos(ang)
			z = 25 * math.Sin(ang)
		} else {
			ang := (p - 0.5) * 2 * 2 * math.Pi
			x = 40 + 25*math.Cos(ang)
			z = 25 * math.Sin(ang)
		}
		ts := now.Add(time.Duration(i) * 50 * time.Millisecond)
		learn.Ingest([]Sample{{
			X: x, Z: z, Speed: 45, OnTrack: true, Racing: true,
			Progress: p, HasProgress: true,
			Slot: 7, Updated: ts,
		}}, ts)
	}
	learn.pushRibbon = true
	info := learn.Snapshot()
	if len(info.Ribbons) == 0 {
		t.Fatal("expected bow-tie ribbon")
	}
	var minX, maxX float64
	minX, maxX = info.Ribbons[0].Points[0].X, info.Ribbons[0].Points[0].X
	for _, r := range info.Ribbons {
		for _, p := range r.Points {
			if p.X < minX {
				minX = p.X
			}
			if p.X > maxX {
				maxX = p.X
			}
		}
	}
	if maxX-minX < 90 {
		t.Fatalf("bow-tie lost a lobe: dx=%.1f ribbons=%d", maxX-minX, len(info.Ribbons))
	}
}

func TestV2TeleportStartsNewJourney(t *testing.T) {
	learn := NewLearner(nil)
	learn.rebuildEvery = 0
	learn.SetTrack("tp", "Teleport")
	now := time.Now()
	learn.Ingest([]Sample{{
		X: 0, Z: 0, Speed: 40, OnTrack: true, Racing: true,
		Progress: 0.1, HasProgress: true, Slot: 1, Updated: now,
	}}, now)
	learn.Ingest([]Sample{{
		X: 5, Z: 0, Speed: 40, OnTrack: true, Racing: true,
		Progress: 0.11, HasProgress: true, Slot: 1, Updated: now.Add(50 * time.Millisecond),
	}}, now.Add(50*time.Millisecond))
	// Teleport far with no progress change — must split.
	learn.Ingest([]Sample{{
		X: 200, Z: 200, Speed: 40, OnTrack: true, Racing: true,
		Progress: 0.11, HasProgress: true, Slot: 1, Updated: now.Add(100 * time.Millisecond),
	}}, now.Add(100*time.Millisecond))
	if len(learn.journeys) < 1 {
		t.Fatal("expected closed journey after teleport")
	}
	if learn.active[1] == nil || len(learn.active[1].Samples) < 1 {
		t.Fatal("expected new active journey after teleport")
	}
}

func TestV2SectionsPersistAcrossSetTrack(t *testing.T) {
	dir := t.TempDir()
	PathOverride = filepath.Join(dir, "wreckscope.db")
	t.Cleanup(func() { PathOverride = "" })
	db, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	learn := NewLearner(db)
	learn.rebuildEvery = 0
	learn.SetTrack("t1", "One")
	now := time.Now()
	for i := 0; i < 40; i++ {
		p := float64(i) / 40
		ang := p * 2 * math.Pi
		ts := now.Add(time.Duration(i) * 40 * time.Millisecond)
		learn.Ingest([]Sample{{
			X: 80 * math.Cos(ang), Z: 50 * math.Sin(ang),
			Speed: 40, OnTrack: true, Racing: true,
			Progress: p, HasProgress: true, Slot: 2, Updated: ts,
		}}, ts)
	}
	if err := learn.Flush(); err != nil {
		t.Fatal(err)
	}
	_ = learn.Close()

	db2, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	learn2 := NewLearner(db2)
	defer learn2.Close()
	learn2.SetTrack("t1", "One")
	learn2.pushRibbon = true
	info := learn2.Snapshot()
	if len(info.Ribbons) < 1 {
		t.Fatalf("expected loaded section ribbon, got %+v", info)
	}
}

func TestV2RejectFinishedAndPileUp(t *testing.T) {
	learn := NewLearner(nil)
	learn.rebuildEvery = 0
	learn.SetTrack("t", "T")
	now := time.Now()
	learn.Ingest([]Sample{{
		X: 1, Z: 1, Speed: 40, OnTrack: true, Racing: false,
		Progress: 0.1, HasProgress: true, Updated: now,
	}}, now)
	learn.pushRibbon = true
	if len(learn.Snapshot().Ribbons) != 0 {
		t.Fatal("finished car must not contribute")
	}
}

func TestShouldSplitJourney(t *testing.T) {
	prev := JourneySample{T: time.Now(), X: 0, Z: 0, Progress: 0.2, HasProgress: true}
	now := time.Now()
	// Continuous figure-8 style jump with progress advance — do not split.
	if shouldSplitJourney(prev, Sample{
		X: 50, Z: 0, Progress: 0.22, HasProgress: true, Updated: now.Add(100 * time.Millisecond),
	}, now) {
		t.Fatal("should not split on-route spatial step with progress advance")
	}
	// Teleport same progress — split.
	if !shouldSplitJourney(prev, Sample{
		X: 200, Z: 200, Progress: 0.2, HasProgress: true, Updated: now.Add(100 * time.Millisecond),
	}, now) {
		t.Fatal("should split teleport")
	}
}

func TestV2JourneysPersistAcrossSetTrack(t *testing.T) {
	dir := t.TempDir()
	PathOverride = filepath.Join(dir, "wreckscope.db")
	t.Cleanup(func() { PathOverride = "" })
	db, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	learn := NewLearner(db)
	learn.rebuildEvery = 0
	learn.SetTrack("persist-j", "PersistJ")
	now := time.Now()
	ingestOval(learn, now, 64, 1.0)
	if err := learn.Flush(); err != nil {
		t.Fatal(err)
	}
	_ = learn.Close()

	db2, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	storeID := LearnStoreID("persist-j", "PersistJ")
	js, err := db2.LoadJourneys(storeID)
	if err != nil {
		t.Fatal(err)
	}
	if len(js) < 1 {
		t.Fatalf("expected persisted journeys in SQLite under %q", storeID)
	}
	if len(js[0].Samples) < 8 {
		t.Fatalf("journey samples missing: n=%d", len(js[0].Samples))
	}

	learn2 := NewLearner(db2)
	defer learn2.Close()
	learn2.SetTrack("persist-j", "PersistJ")
	if len(learn2.journeys) < 1 {
		t.Fatal("SetTrack must reload journeys into learner")
	}
	learn2.pushRibbon = true
	if len(learn2.Snapshot().Ribbons) < 1 {
		t.Fatal("rebuild from persisted journeys must yield ribbons")
	}
}

func TestConsensusCollapsesParallelCorridor(t *testing.T) {
	now := time.Now()
	// True geometric normal offset on the ellipse (parametric ±lat ≠ metres).
	mk := func(slot int, lat float64) *Journey {
		n := 80
		samples := make([]JourneySample, 0, n)
		for i := 0; i < n; i++ {
			p := (float64(i) + 0.5) / float64(n)
			ang := p * 2 * math.Pi
			x, z := 100*math.Cos(ang), 60*math.Sin(ang)
			gx, gz := x/(100*100), z/(60*60)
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
	// Two cars on same oval, ~6m lateral offset — must collapse to one section.
	secs := consensusRoad([]*Journey{mk(1, -3), mk(2, 3), mk(3, 0)}, 2)
	if len(secs) != 1 {
		t.Fatalf("parallel corridor must be one section, got %d", len(secs))
	}
	// Adaptive pack extents (~±3m laterals) — must cover pack, stay under paint cap.
	if secs[0].Width < 3.5 || secs[0].Width > corridorMaxWidth {
		t.Fatalf("width out of adaptive pack range: %.2f", secs[0].Width)
	}
	if pathSpanXZ(secs[0].Points) < 80 {
		t.Fatalf("collapsed centreline too small: span=%.1f", pathSpanXZ(secs[0].Points))
	}
}

func TestCollapseAntiParallelRemovesCorridorRevisit(t *testing.T) {
	// Outbound then reverse inbound along same oval (slight lateral) — classic double strand.
	n := 60
	var pts []RibbonPoint
	for i := 0; i < n; i++ {
		p := (float64(i) + 0.5) / float64(n)
		ang := p * 2 * math.Pi
		pts = append(pts, RibbonPoint{
			X: 100 * math.Cos(ang),
			Z: 60 * math.Sin(ang),
		})
	}
	for i := n - 1; i >= 0; i-- {
		p := (float64(i) + 0.5) / float64(n)
		ang := p * 2 * math.Pi
		lat := 4.0
		pts = append(pts, RibbonPoint{
			X: 100*math.Cos(ang) + lat*math.Cos(ang+math.Pi/2),
			Z: 60*math.Sin(ang) + lat*math.Sin(ang+math.Pi/2),
		})
	}
	before := len(pts)
	out := collapseAntiParallelCorridors(pts, parallelCollapseDist)
	if len(out) >= before*3/4 {
		t.Fatalf("expected corridor revisit collapse: before=%d after=%d", before, len(out))
	}
	if pathSpanXZ(out) < 80 {
		t.Fatalf("collapse destroyed oval span: %.1f", pathSpanXZ(out))
	}
}

func TestSoftenSharpCornersBevelsKink(t *testing.T) {
	// Forward then almost reverse — true sharp kink at (10,0).
	pts := []RibbonPoint{
		{X: 0, Z: 0},
		{X: 10, Z: 0},
		{X: 0, Z: 0.5},
		{X: -5, Z: 1},
	}
	out := softenSharpCorners(pts, false)
	if len(out) <= len(pts) {
		t.Fatalf("expected bevel insert at kink, got %d pts (was %d)", len(out), len(pts))
	}
}

func TestConsensusBowTieSurvivesStrongerCollapse(t *testing.T) {
	now := time.Now()
	mk := func(slot int) *Journey {
		n := 120
		samples := make([]JourneySample, 0, n)
		for i := 0; i < n; i++ {
			p := (float64(i) + 0.5) / float64(n)
			var x, z float64
			if p < 0.5 {
				ang := p * 2 * 2 * math.Pi
				x = -40 + 25*math.Cos(ang)
				z = 25 * math.Sin(ang)
			} else {
				ang := (p - 0.5) * 2 * 2 * math.Pi
				x = 40 + 25*math.Cos(ang)
				z = 25 * math.Sin(ang)
			}
			samples = append(samples, JourneySample{
				T: now.Add(time.Duration(i) * 50 * time.Millisecond),
				X: x, Z: z, Speed: 45, Progress: p, HasProgress: true, OnTrack: true,
			})
		}
		return &Journey{ID: int64(slot), Slot: slot, Samples: samples}
	}
	secs := consensusRoad([]*Journey{mk(1), mk(2), mk(3)}, 2)
	if len(secs) < 1 {
		t.Fatal("expected bow-tie section")
	}
	var minX, maxX float64
	minX, maxX = secs[0].Points[0].X, secs[0].Points[0].X
	for _, s := range secs {
		for _, p := range s.Points {
			if p.X < minX {
				minX = p.X
			}
			if p.X > maxX {
				maxX = p.X
			}
		}
	}
	if maxX-minX < 90 {
		t.Fatalf("stronger collapse must keep both lobes: dx=%.1f", maxX-minX)
	}
}
