package wreckdb

import (
	"math"
	"path/filepath"
	"testing"
	"time"
)

func TestLearnerPersistsBinsAcrossSetTrack(t *testing.T) {
	dir := t.TempDir()
	PathOverride = filepath.Join(dir, "wreckscope.db")
	t.Cleanup(func() { PathOverride = "" })

	db, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	learn := NewLearner(db)
	learn.SetTrack("t1", "One")
	now := time.Now()
	var samples []Sample
	for i := 0; i < binCount; i++ {
		p := (float64(i) + 0.5) / float64(binCount)
		ang := p * 2 * math.Pi
		samples = append(samples, Sample{
			X: 90 * math.Cos(ang), Y: 0, Z: 55 * math.Sin(ang),
			Speed: 45, OnTrack: true, Racing: true,
			Progress: p, HasProgress: true,
			Slot: i % 10, Updated: now,
		})
	}
	learn.Ingest(samples, now)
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
	info := learn2.Snapshot()
	if len(info.Ribbons) < 1 {
		t.Fatalf("expected loaded ribbon, got %+v", info)
	}
}
