package wreckdb

import (
	"path/filepath"
	"testing"
)

func TestSectorAnchorPersistsAcrossSetTrack(t *testing.T) {
	dir := t.TempDir()
	PathOverride = filepath.Join(dir, "wreckscope.db")
	t.Cleanup(func() { PathOverride = "" })

	db, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	learn := NewLearner(db)
	learn.SetTrack("oval", "Oval")
	storeID := learn.trackID

	learn.mu.Lock()
	learn.sectorHasFinish = true
	learn.sectorFinishX = 10
	learn.sectorFinishZ = 20
	learn.sectorFinishHead = 1.2
	pts := make([]RibbonPoint, 0, 40)
	for i := 0; i <= 16; i++ {
		pts = append(pts, RibbonPoint{X: float64(i) * 10, Z: 0})
	}
	for i := 1; i <= 8; i++ {
		pts = append(pts, RibbonPoint{X: 160, Z: float64(i) * 5})
	}
	for i := 15; i >= 0; i-- {
		pts = append(pts, RibbonPoint{X: float64(i) * 10, Z: 40})
	}
	for i := 7; i >= 1; i-- {
		pts = append(pts, RibbonPoint{X: 0, Z: float64(i) * 5})
	}
	learn.display = []Section{{
		Points: pts,
		Closed: true,
		Width:  12,
		Hits:   16,
	}}
	learn.sections = cloneSections(learn.display)
	learn.maybeLockSectorPathLocked()
	locked := learn.sectorLocked
	learn.mu.Unlock()
	if !locked {
		t.Fatal("expected solid oval path to lock sectors")
	}

	learn2 := NewLearner(db)
	learn2.SetTrack("oval", "Oval")
	info := learn2.Snapshot()
	if info.TrackID != storeID {
		t.Fatalf("store id %q want %q", info.TrackID, storeID)
	}
	if !info.SectorLocked || !info.SectorHasFinish {
		t.Fatalf("expected persisted sector lock, locked=%v finish=%v", info.SectorLocked, info.SectorHasFinish)
	}
	if len(info.SectorPath) < 16 {
		t.Fatalf("persisted path too short: %d", len(info.SectorPath))
	}
	if info.SectorFinishX != 10 || info.SectorFinishZ != 20 {
		t.Fatalf("finish mismatch %+v", info)
	}
}

func TestSolidSectorPathRejectsFragments(t *testing.T) {
	frags := []Section{
		{Points: []RibbonPoint{{X: 0, Z: 0}, {X: 50, Z: 0}, {X: 100, Z: 0}}, Width: 10},
		{Points: []RibbonPoint{{X: 0, Z: 20}, {X: 50, Z: 20}, {X: 100, Z: 20}}, Width: 10},
		{Points: []RibbonPoint{{X: 0, Z: -20}, {X: 40, Z: -20}}, Width: 8},
	}
	if _, _, _, ok := solidSectorPath(frags); ok {
		t.Fatal("3-piece fragment must not be solid")
	}
	loopPts := make([]RibbonPoint, 0, 36)
	for i := 0; i < 18; i++ {
		loopPts = append(loopPts, RibbonPoint{X: float64(i) * 12, Z: 0})
	}
	for i := 0; i < 18; i++ {
		loopPts = append(loopPts, RibbonPoint{X: float64(17-i) * 12, Z: 40})
	}
	loop := []Section{{
		Points: loopPts,
		Closed: true,
		Width:  11,
	}}
	if _, _, closed, ok := solidSectorPath(loop); !ok || !closed {
		t.Fatalf("closed oval must be solid ok=%v closed=%v", ok, closed)
	}
}

func TestNoteRaceEpochKeepsSectorLock(t *testing.T) {
	l := NewLearner(nil)
	l.SetTrack("keep", "Keep")
	l.mu.Lock()
	l.sectorHasFinish = true
	l.sectorFinishX = 1
	l.sectorFinishZ = 2
	l.sectorFinishHead = 0.5
	l.sectorPath = []RibbonPoint{{X: 0, Z: 0}, {X: 50, Z: 0}, {X: 100, Z: 0}, {X: 100, Z: 30}, {X: 0, Z: 30}, {X: 0, Z: 0}}
	l.sectorPathWidth = 10
	l.sectorPathClosed = true
	l.sectorLocked = true
	l.display = []Section{{Points: append([]RibbonPoint(nil), l.sectorPath...), Closed: true, Width: 10, Hits: 10}}
	l.sections = cloneSections(l.display)
	l.ribbons = sectionsToRibbons(l.display)
	l.epochArmed = true
	l.lastRaceEpoch = 1
	l.sessionCount = 2
	l.mu.Unlock()

	l.NoteRaceEpoch(2)
	info := l.Snapshot()
	if !info.SectorLocked {
		t.Fatal("race epoch must not clear durable sector lock")
	}
}
