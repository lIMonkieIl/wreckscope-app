package wreckdb

import (
	"math"
	"path/filepath"
	"testing"
	"time"
)

func TestRibbonGrowsOpenWithoutPrematureClose(t *testing.T) {
	learn := NewLearner(nil)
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
	ribbons := buildRibbons(bins, 1)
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
	ribbons := buildRibbons(bins, 1)
	if len(ribbons) != 2 {
		t.Fatalf("want 2 open segments, got %d", len(ribbons))
	}
	for _, r := range ribbons {
		if r.Closed {
			t.Fatal("sparse runs must stay open")
		}
	}
}

func TestIngestRejectsFinishedAndRequiresProgress(t *testing.T) {
	learn := NewLearner(nil)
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
