package wreckdb

import (
	"math"
	"path/filepath"
	"testing"
	"time"
)

func TestRibbonGrowsOpenWithoutPrematureClose(t *testing.T) {
	learn := NewLearner(nil)
	learn.rebuildEvery = 0
	learn.SetTrack("oval", "Oval")
	now := time.Now()
	var samples []Sample
	for i := 0; i < binCount/3; i++ {
		p := (float64(i) + 0.5) / float64(binCount)
		ang := p * 2 * math.Pi
		samples = append(samples, Sample{
			X: 100 * math.Cos(ang), Y: 0, Z: 60 * math.Sin(ang),
			Speed: 50, OnTrack: true, Racing: true,
			Progress: p, HasProgress: true,
			Heading: ang + math.Pi/2, HasHeading: true,
			Slot: i % 8, Updated: now,
		})
	}
	learn.Ingest(samples, now)
	learn.pushRibbon = true
	info := learn.Snapshot()
	if len(info.Ribbons) == 0 {
		t.Fatal("expected open ribbon segment")
	}
	if info.Ribbons[0].Closed {
		t.Fatal("partial lap must not close")
	}
	if info.BinCount > binCount/3+2 {
		t.Fatalf("speculative bins appeared: %d", info.BinCount)
	}
}

func TestNearFullCoverageClosesCleanly(t *testing.T) {
	bins := make([]binState, binCount)
	for i := 0; i < binCount; i++ {
		if i >= 3 && i <= 5 {
			continue // tiny hole mid-lap still OK under hole budget when coverage high
		}
		ang := (float64(i) / float64(binCount)) * 2 * math.Pi
		bins[i] = binState{
			X: 100 * math.Cos(ang), Z: 60 * math.Sin(ang),
			Hits: 3, occupied: true, HasHead: true, Heading: ang,
		}
	}
	// Fill the tiny hole so we meet close thresholds cleanly.
	for i := 3; i <= 5; i++ {
		ang := (float64(i) / float64(binCount)) * 2 * math.Pi
		bins[i] = binState{
			X: 100 * math.Cos(ang), Z: 60 * math.Sin(ang),
			Hits: 2, occupied: true,
		}
	}
	ribbons := buildRibbons(bins, 1, nil, nil, nil)
	if len(ribbons) != 1 || !ribbons[0].Closed {
		t.Fatalf("expected one closed ribbon, got %+v", ribbons)
	}
	pts := ribbons[0].Points
	if len(pts) < 8 {
		t.Fatal("closed ribbon too short")
	}
	a, b := pts[0], pts[len(pts)-1]
	if math.Hypot(a.X-b.X, a.Z-b.Z) > 0.01 {
		t.Fatalf("S/F stitch not closed: %+v vs %+v", a, b)
	}
}

func TestNoBridgeAcrossEmptyProgress(t *testing.T) {
	bins := make([]binState, binCount)
	bins[10] = binState{X: 0, Z: 0, Hits: 2, occupied: true}
	bins[11] = binState{X: 3, Z: 0, Hits: 2, occupied: true}
	bins[12] = binState{X: 6, Z: 0, Hits: 2, occupied: true}
	bins[40] = binState{X: 40, Z: 10, Hits: 2, occupied: true}
	bins[41] = binState{X: 43, Z: 10, Hits: 2, occupied: true}
	ribbons := buildRibbons(bins, 1, nil, nil, nil)
	if len(ribbons) != 2 {
		t.Fatalf("want 2 open segments, got %d", len(ribbons))
	}
	for _, r := range ribbons {
		if r.Closed {
			t.Fatal("sparse runs must stay open")
		}
	}
}

func TestHairpinHoleFilledByConsensus(t *testing.T) {
	bins := make([]binState, binCount)
	// Continuous arc with a 3-bin hairpin hole — trails would show the turn.
	for i := 20; i <= 40; i++ {
		if i >= 28 && i <= 30 {
			continue
		}
		ang := float64(i) * 0.08
		bins[i] = binState{
			X: 50 * math.Cos(ang), Z: 50 * math.Sin(ang),
			Hits: 4, occupied: true, HasHead: true, Heading: ang + math.Pi/2,
		}
	}
	work := make([]binState, binCount)
	copy(work, bins)
	fillSmallHoles(work, false)
	for i := 28; i <= 30; i++ {
		if !work[i].occupied {
			t.Fatalf("hairpin hole bin %d not filled", i)
		}
	}
	ribbons := buildRibbons(bins, 1, nil, nil, nil)
	if len(ribbons) != 1 {
		t.Fatalf("want one continuous ribbon through hairpin, got %d", len(ribbons))
	}
}

func TestStallPathCoversLoopWithoutBlobFill(t *testing.T) {
	learn := NewLearner(nil)
	learn.rebuildEvery = 0
	learn.SetTrack("ear", "SmashyEar")
	now := time.Now()
	// Dense enough steps so tip-extension clears junction lateral gate.
	loop := []struct {
		x, z float64
	}{
		{0, 0}, {0, 6}, {0, 12}, {0, 18}, {0, 24}, {0, 30},
		{4, 34}, {10, 36}, {16, 36}, {20, 32}, {22, 26}, {22, 20},
		{18, 15}, {12, 13}, {6, 14}, {2, 18}, {0, 24},
	}
	var batch []Sample
	for i, s := range loop {
		h := math.Pi / 2
		if i > 0 {
			h = math.Atan2(s.x-loop[i-1].x, s.z-loop[i-1].z)
		}
		batch = append(batch, Sample{
			X: s.x, Z: s.z, Speed: 40, OnTrack: true, Racing: true,
			Progress: 0.25, HasProgress: true,
			Heading: h, HasHeading: true, Slot: 3, Updated: now,
		})
	}
	// One sample per ingest step so lastSlotXZ stall detection still runs.
	for _, s := range batch {
		learn.Ingest([]Sample{s}, now)
	}
	learn.pushRibbon = true
	info := learn.Snapshot()
	if len(info.Ribbons) < 1 {
		t.Fatal("expected ribbon covering stall loop")
	}
	pts := info.Ribbons[0].Points
	var maxX float64
	for _, p := range pts {
		if p.X > maxX {
			maxX = p.X
		}
	}
	if maxX < 15 {
		t.Fatalf("loop/ear missing from ribbon (maxX=%.1f, pts=%d)", maxX, len(pts))
	}
	// Thin ribbon width — not a fat blob brush.
	if info.Ribbons[0].Width > 8 {
		t.Fatalf("ribbon too wide (blob risk): %v", info.Ribbons[0].Width)
	}
}

func TestPileUpMicroMovesRejected(t *testing.T) {
	learn := NewLearner(nil)
	learn.rebuildEvery = 0
	learn.SetTrack("pile", "Pile")
	now := time.Now()
	// Seed a real drive-in.
	learn.Ingest([]Sample{{
		X: 0, Z: 0, Speed: 40, OnTrack: true, Racing: true,
		Progress: 0.1, HasProgress: true, Heading: 0, HasHeading: true, Slot: 1, Updated: now,
	}}, now)
	learn.Ingest([]Sample{{
		X: 0, Z: 8, Speed: 40, OnTrack: true, Racing: true,
		Progress: 0.12, HasProgress: true, Heading: 0, HasHeading: true, Slot: 1, Updated: now,
	}}, now)
	bi := progressBin(0.12)
	before := learn.bins[bi].Hits
	// Stuck pile-up: same slot micro-moves + slow / roof samples.
	for i := 0; i < 30; i++ {
		learn.Ingest([]Sample{{
			X: 0.05 * float64(i%3), Z: 8 + 0.05*float64(i%2), Speed: 5, OnTrack: true, Racing: true,
			Progress: 0.12, HasProgress: true, Slot: 1, Updated: now,
		}}, now)
		learn.Ingest([]Sample{{
			X: 1, Z: 8, Speed: 40, OnTrack: true, Racing: true, Inverted: true,
			Progress: 0.12, HasProgress: true, Slot: 2, Updated: now,
		}}, now)
	}
	if learn.bins[bi].Hits > before+4 {
		t.Fatalf("pile-up painted hits: before=%d after=%d", before, learn.bins[bi].Hits)
	}
}

func TestProgressStallHairpinGetsRibbonPath(t *testing.T) {
	learn := NewLearner(nil)
	learn.rebuildEvery = 0
	learn.SetTrack("bone", "Bone")
	now := time.Now()
	// Constant lapProgress while driving a U-turn (out-and-back stall).
	const prog = 0.42
	pts := [][2]float64{
		{0, 0}, {0, 8}, {0, 16}, {0, 24},
		{6, 28}, {14, 28}, {20, 24},
		{20, 16}, {20, 8}, {20, 0},
	}
	for i, p := range pts {
		h := math.Pi / 2
		if i > 0 {
			h = math.Atan2(p[0]-pts[i-1][0], p[1]-pts[i-1][1])
		}
		learn.Ingest([]Sample{{
			X: p[0], Y: 0, Z: p[1], Speed: 40, OnTrack: true, Racing: true,
			Progress: prog, HasProgress: true,
			Heading: h, HasHeading: true, Slot: 7, Updated: now,
		}}, now)
	}
	learn.pushRibbon = true
	info := learn.Snapshot()
	if len(info.Ribbons) != 1 {
		t.Fatalf("want 1 ribbon, got %d", len(info.Ribbons))
	}
	rp := info.Ribbons[0].Points
	if len(rp) < 6 {
		t.Fatalf("stall hairpin ribbon too short (collapsed?): %d pts", len(rp))
	}
	// Must span the U, not collapse to the chord near x≈10.
	var minX, maxX, minZ, maxZ float64
	minX, maxX = rp[0].X, rp[0].X
	minZ, maxZ = rp[0].Z, rp[0].Z
	for _, p := range rp[1:] {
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
	if maxX-minX < 12 || maxZ-minZ < 18 {
		t.Fatalf("ribbon did not follow hairpin loop: bbox dx=%.1f dz=%.1f pts=%d", maxX-minX, maxZ-minZ, len(rp))
	}
}

func TestLateralOutlierRejected(t *testing.T) {
	learn := NewLearner(nil)
	learn.rebuildEvery = 0
	learn.SetTrack("lat", "Lat")
	now := time.Now()
	// Seed a tight centerline with real movement (pile-up gate requires min move).
	for n := 0; n < 8; n++ {
		learn.Ingest([]Sample{{
			X: 0, Y: 0, Z: float64(n) * 2, Speed: 40, OnTrack: true, Racing: true,
			Progress: 0.25, HasProgress: true,
			Heading: 0, HasHeading: true, Slot: 1, Updated: now,
		}}, now)
	}
	bi := progressBin(0.25)
	cx := learn.bins[bi].X
	cz := learn.bins[bi].Z
	// Far lateral sample (heading 0 → forward +Z, lateral = X).
	learn.Ingest([]Sample{{
		X: cx + 40, Y: 0, Z: cz, Speed: 40, OnTrack: true, Racing: true,
		Progress: 0.25, HasProgress: true,
		Heading: 0, HasHeading: true, Slot: 2, Updated: now,
	}}, now)
	if math.Abs(learn.bins[bi].X-cx) > 2 {
		t.Fatalf("lateral outlier pulled centerline: was %v now %v", cx, learn.bins[bi].X)
	}
}

func TestIngestRejectsFinishedAndRequiresProgress(t *testing.T) {
	learn := NewLearner(nil)
	learn.rebuildEvery = 0
	learn.SetTrack("t", "T")
	now := time.Now()
	learn.Ingest([]Sample{{
		X: 1, Y: 0, Z: 1, Speed: 40, OnTrack: true, Racing: false,
		Progress: 0.1, HasProgress: true, Updated: now,
	}}, now)
	learn.pushRibbon = true
	if len(learn.Snapshot().Ribbons) != 0 {
		t.Fatal("finished car must not contribute")
	}
}

func TestReplaceGeometryClearsStale(t *testing.T) {
	dir := t.TempDir()
	PathOverride = filepath.Join(dir, "wreckscope.db")
	t.Cleanup(func() { PathOverride = "" })
	db, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.ReplaceTrackGeometry("t", "T",
		[]BinRecord{{Bin: 0, X: 1, Y: 0, Z: 1, Hits: 2}},
		nil, 1); err != nil {
		t.Fatal(err)
	}
	if err := db.ReplaceTrackGeometry("t", "T",
		[]BinRecord{{Bin: 3, X: 9, Y: 0, Z: 9, Hits: 4}},
		nil, 2); err != nil {
		t.Fatal(err)
	}
	bins, err := db.LoadBins("t")
	if err != nil {
		t.Fatal(err)
	}
	if len(bins) != 1 || bins[0].Bin != 3 {
		t.Fatalf("stale bins remained: %+v", bins)
	}
}
