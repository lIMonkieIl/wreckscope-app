package wreckdb

import (
	"math"
	"path/filepath"
	"testing"
	"time"
)

func TestNewTrackSessionCountStartsAtOneNotTwo(t *testing.T) {
	learn := NewLearner(nil)
	learn.SetTrack("fresh", "Never Raced")
	if learn.sessionCount != 0 {
		t.Fatalf("remint want sessionCount 0, got %d", learn.sessionCount)
	}
	learn.NoteRaceEpoch(10)
	if learn.sessionCount != 1 {
		t.Fatalf("first epoch arm want sessionCount 1, got %d", learn.sessionCount)
	}
	// Same epoch must not bump (no false session 2 on brand-new track).
	learn.NoteRaceEpoch(10)
	if learn.sessionCount != 1 {
		t.Fatalf("same epoch re-note want 1, got %d", learn.sessionCount)
	}
	learn.NoteRaceEpoch(11)
	if learn.sessionCount != 2 {
		t.Fatalf("second race epoch want 2, got %d", learn.sessionCount)
	}
}

func TestProgressiveSessionCountAndReload(t *testing.T) {
	dir := t.TempDir()
	PathOverride = filepath.Join(dir, "wreckscope.db")
	t.Cleanup(func() { PathOverride = "" })
	db, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	learn := NewLearner(db)
	learn.rebuildEvery = 0
	learn.SetTrack("prog", "Progressive")
	now := time.Now()
	for i := 0; i < 30; i++ {
		p := float64(i) / 30
		ang := p * 2 * math.Pi
		ts := now.Add(time.Duration(i) * 40 * time.Millisecond)
		learn.Ingest([]Sample{{
			X: 70 * math.Cos(ang), Z: 40 * math.Sin(ang),
			Speed: 40, OnTrack: true, Racing: true,
			Progress: p, HasProgress: true, Slot: 1, Updated: ts,
		}}, ts)
	}
	learn.NoteRaceEpoch(1)
	learn.NoteRaceEpoch(2)
	if learn.sessionCount < 2 {
		t.Fatalf("sessionCount want >=2 got %d", learn.sessionCount)
	}
	if err := learn.Flush(); err != nil {
		t.Fatal(err)
	}
	if err := learn.Close(); err != nil {
		t.Fatal(err)
	}

	db2, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	learn2 := NewLearner(db2)
	defer learn2.Close()
	learn2.SetTrack("prog", "Progressive")
	if learn2.sessionCount < 2 {
		t.Fatalf("sessionCount not persisted: %d", learn2.sessionCount)
	}
	learn2.pushRibbon = true
	if len(learn2.Snapshot().Ribbons) == 0 {
		t.Fatal("expected reloaded ribbons")
	}
}

func TestKeepGeometryAcrossTrackSwitch(t *testing.T) {
	dir := t.TempDir()
	PathOverride = filepath.Join(dir, "wreckscope.db")
	t.Cleanup(func() { PathOverride = "" })
	db, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	learn := NewLearner(db)
	learn.rebuildEvery = 0
	learn.SetTrack("keep", "Keep")
	now := time.Now()
	for i := 0; i < 36; i++ {
		p := float64(i) / 36
		ang := p * 2 * math.Pi
		ts := now.Add(time.Duration(i) * 40 * time.Millisecond)
		learn.Ingest([]Sample{{
			X: 60 * math.Cos(ang), Z: float64(i),
			Speed: 40, OnTrack: true, Racing: true,
			Progress: p, HasProgress: true, Slot: 2, Updated: ts,
		}}, ts)
	}
	if err := learn.Flush(); err != nil {
		t.Fatal(err)
	}
	before := len(learn.ribbons)
	if before < 1 {
		t.Fatal("expected seeded ribbons")
	}
	learn.SetTrack("other", "Other")
	learn.SetTrack("keep", "Keep")
	learn.pushRibbon = true
	if len(learn.Snapshot().Ribbons) == 0 {
		t.Fatal("geometry wiped on reload")
	}
	_ = learn.Close()
}

func TestMinHitsForSessionLadder(t *testing.T) {
	if minHitsForSession(1) != 1 || minHitsForSession(10) != 2 ||
		minHitsForSession(25) != 3 || minHitsForSession(50) != 5 || minHitsForSession(100) != 8 {
		t.Fatal("minHits ladder changed unexpectedly")
	}
}
