package wreckdb

import (
	"testing"
	"time"
)

func TestSectionsGeomStableRefiningHeld(t *testing.T) {
	base := []Section{{
		Points: []RibbonPoint{
			{X: 0, Z: 0}, {X: 10, Z: 0}, {X: 20, Z: 1}, {X: 30, Z: 1},
		},
		Width: 10,
	}}
	// ~3m mean drift + 1m width — used to bump every rebuildEvery; must stay stable now.
	refine := []Section{{
		Points: []RibbonPoint{
			{X: 2, Z: 1}, {X: 12, Z: 1}, {X: 22, Z: 2}, {X: 32, Z: 2},
		},
		Width: 11,
	}}
	if !sectionsGeomStable(base, refine) {
		t.Fatal("refining geom should be held (no revision bump)")
	}
	big := []Section{{
		Points: []RibbonPoint{
			{X: 40, Z: 40}, {X: 50, Z: 40}, {X: 60, Z: 41}, {X: 70, Z: 41},
		},
		Width: 10,
	}}
	if sectionsGeomStable(base, big) {
		t.Fatal("large spine move should not be stable")
	}
}

func TestApplyBuiltSectionsAlwaysPublishes(t *testing.T) {
	l := NewLearner(nil)
	a := []Section{{
		Points: []RibbonPoint{{X: 0, Z: 0}, {X: 50, Z: 0}, {X: 100, Z: 5}},
		Width:  10,
		Hits:   10,
	}}
	// Clearly better early-session coverage (longer closed loop).
	b := []Section{{
		Points: []RibbonPoint{
			{X: 0, Z: 0}, {X: 80, Z: 0}, {X: 160, Z: 0}, {X: 160, Z: 40},
			{X: 0, Z: 40}, {X: 0, Z: 1},
		},
		Closed: true,
		Width:  11,
		Hits:   18,
	}}
	if !l.applyBuiltSectionsLocked(a) || !l.pushRibbon || l.revision != 1 {
		t.Fatalf("first paint must publish rev=%d push=%v", l.revision, l.pushRibbon)
	}
	l.pushRibbon = false
	if !l.applyBuiltSectionsLocked(b) || !l.pushRibbon || l.revision != 2 {
		t.Fatalf("better geom must publish (no 8s gate) rev=%d push=%v", l.revision, l.pushRibbon)
	}
}

func TestNoteRaceEpochMarksDirtyWithoutHoldingComputeWhenWorkerOn(t *testing.T) {
	l := NewLearner(nil)
	l.rebuildEvery = time.Hour // worker would wait; we only check dirty flag
	l.SetTrack("epoch", "Epoch")
	l.sections = []Section{{
		Points: []RibbonPoint{{X: 0, Z: 0}, {X: 20, Z: 0}, {X: 40, Z: 2}},
		Hits:   8,
		Width:  10,
	}}
	l.ribbons = sectionsToRibbons(l.sections)
	l.epochArmed = true
	l.lastRaceEpoch = 1
	l.sessionCount = 1 // already counted first race
	// Pretend production worker owns rebuilds.
	l.workerStarted.Store(true)
	beforeRev := l.revision
	l.NoteRaceEpoch(2)
	if !l.geomDirty {
		t.Fatal("epoch must mark geomDirty for worker rebuild")
	}
	if l.revision != beforeRev {
		t.Fatal("epoch must not push decayed ribbons onto display")
	}
	if l.sessionCount != 2 {
		t.Fatalf("second epoch want sessionCount 2, got %d", l.sessionCount)
	}
}

func TestSnapshotOmitsRibbonsAfterAck(t *testing.T) {
	l := NewLearner(nil)
	built := []Section{{
		Points: []RibbonPoint{{X: 0, Z: 0}, {X: 40, Z: 0}, {X: 80, Z: 4}},
		Width:  10,
		Hits:   8,
	}}
	if !l.applyBuiltSectionsLocked(built) {
		t.Fatal("expected first publish")
	}
	first := l.Snapshot()
	if first.Revision == 0 || len(first.Ribbons) == 0 {
		t.Fatalf("unacked snapshot must carry ribbons rev=%d n=%d", first.Revision, len(first.Ribbons))
	}
	l.AckRevision(first.Revision)
	second := l.Snapshot()
	if second.Revision != first.Revision {
		t.Fatalf("revision drifted %d → %d", first.Revision, second.Revision)
	}
	if len(second.Ribbons) != 0 {
		t.Fatalf("acked revision must omit ribbons, got %d", len(second.Ribbons))
	}
	// Clearly better geom → new revision → ribbons again until ack.
	next := []Section{{
		Points: ovalPoints(0, 0, 110, 36, 20),
		Closed: true,
		Width:  12,
		Hits:   20,
	}}
	if !l.applyBuiltSectionsLocked(next) {
		t.Fatal("expected better geom publish")
	}
	third := l.Snapshot()
	if third.Revision <= first.Revision || len(third.Ribbons) == 0 {
		t.Fatalf("new rev must push ribbons again rev=%d n=%d", third.Revision, len(third.Ribbons))
	}
}
