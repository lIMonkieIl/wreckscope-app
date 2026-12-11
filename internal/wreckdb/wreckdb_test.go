package wreckdb

import (
	"math"
	"path/filepath"
	"testing"
	"time"
)

func TestLearnerPersistsSectionsAcrossSetTrack(t *testing.T) {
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
	for i := 0; i < 64; i++ {
		p := (float64(i) + 0.5) / 64
		ang := p * 2 * math.Pi
		ts := now.Add(time.Duration(i) * 40 * time.Millisecond)
		learn.Ingest([]Sample{{
			X: 90 * math.Cos(ang), Z: 55 * math.Sin(ang),
			Speed: 45, OnTrack: true, Racing: true,
			Progress: p, HasProgress: true, Slot: 1, Updated: ts,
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
		t.Fatalf("expected loaded ribbon, got %+v", info)
	}
}
