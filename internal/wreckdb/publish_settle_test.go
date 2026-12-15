package wreckdb

import (
	"math"
	"testing"
)

func TestPublishClearlyBetterHoldsWorse(t *testing.T) {
	good := []Section{{
		Points: []RibbonPoint{{X: 0, Z: 0}, {X: 100, Z: 0}, {X: 200, Z: 5}, {X: 0, Z: 5}},
		Closed: true,
		Width:  10,
		Hits:   20,
	}}
	worse := []Section{
		{Points: []RibbonPoint{{X: 0, Z: 0}, {X: 100, Z: 0}, {X: 200, Z: 0}}, Width: 10, Hits: 8},
		{Points: []RibbonPoint{{X: 0, Z: 12}, {X: 100, Z: 12}, {X: 200, Z: 12}}, Width: 10, Hits: 8},
		{Points: []RibbonPoint{{X: 0, Z: -12}, {X: 80, Z: -12}}, Width: 8, Hits: 4},
	}
	if publishClearlyBetter(good, worse, 3) {
		t.Fatal("must hold last-good when candidate is clearly worse")
	}
	if !publishClearlyBetter(worse, good, 3) {
		t.Fatal("must promote better ASAP")
	}
}

func TestPublishNeverPromotesGappedOverContinuous(t *testing.T) {
	continuous := []Section{{
		Points: ovalPoints(0, 0, 120, 40, 24),
		Closed: true,
		Width:  12,
		Hits:   30,
	}}
	// Same oval but with a missing arc (racing-line hole).
	gapped := []Section{{
		Points: ovalPoints(0, 0, 120, 40, 24)[:18],
		Closed: false,
		Width:  12,
		Hits:   28,
	}}
	if publishClearlyBetter(continuous, gapped, 18) {
		t.Fatal("must never promote gapped over continuous")
	}
	if !publishClearlyBetter(gapped, continuous, 7) {
		t.Fatal("must promote continuous over gapped ASAP")
	}
}

func TestPublishPromotesBetterImmediately(t *testing.T) {
	short := []Section{{
		Points: []RibbonPoint{{X: 0, Z: 0}, {X: 40, Z: 0}, {X: 80, Z: 2}},
		Width:  9,
		Hits:   6,
	}}
	full := []Section{{
		Points: ovalPoints(0, 0, 100, 35, 20),
		Closed: true,
		Width:  12,
		Hits:   20,
	}}
	if !publishClearlyBetter(short, full, 2) {
		t.Fatal("better map must promote immediately (no sess-8 wait)")
	}
}

func TestApplyBuiltSectionsHoldsWorseDisplay(t *testing.T) {
	l := NewLearner(nil)
	good := []Section{{
		Points: ovalPoints(0, 0, 100, 30, 20),
		Closed: true,
		Width:  10,
		Hits:   20,
	}}
	if !l.applyBuiltSectionsLocked(good) {
		t.Fatal("first paint must promote")
	}
	rev := l.revision
	worse := []Section{
		{Points: []RibbonPoint{{X: 0, Z: 0}, {X: 90, Z: 0}, {X: 180, Z: 0}}, Width: 9, Hits: 6},
		{Points: []RibbonPoint{{X: 0, Z: 14}, {X: 90, Z: 14}, {X: 180, Z: 14}}, Width: 9, Hits: 6},
		{Points: []RibbonPoint{{X: 0, Z: -14}, {X: 70, Z: -14}}, Width: 8, Hits: 3},
	}
	if l.applyBuiltSectionsLocked(worse) {
		t.Fatal("worse candidate must not replace last-good display")
	}
	if l.revision != rev {
		t.Fatalf("held display must not bump revision got %d want %d", l.revision, rev)
	}
}

func TestNoteRaceEpochDoesNotPushDecayedDisplay(t *testing.T) {
	l := NewLearner(nil)
	l.SetTrack("epoch-hold", "EpochHold")
	loop := []Section{{
		Points: ovalPoints(0, 0, 90, 28, 18),
		Closed: true,
		Width:  11,
		Hits:   16,
	}}
	if !l.applyBuiltSectionsLocked(loop) {
		t.Fatal("first paint")
	}
	rev := l.revision
	l.epochArmed = true
	l.lastRaceEpoch = 1
	l.sessionCount = 6
	l.workerStarted.Store(true) // skip sync rebuild; only check epoch display path
	l.NoteRaceEpoch(2)
	if l.revision != rev {
		t.Fatalf("epoch must not rewrite display ribbons rev %d → %d", rev, l.revision)
	}
	if len(l.display) != 1 {
		t.Fatalf("display must stay last-good, got %d sections", len(l.display))
	}
}

func ovalPoints(cx, cz, rx, rz float64, n int) []RibbonPoint {
	if n < 8 {
		n = 8
	}
	out := make([]RibbonPoint, 0, n)
	for i := 0; i < n; i++ {
		ang := float64(i) / float64(n) * 2 * math.Pi
		out = append(out, RibbonPoint{
			X: cx + rx*math.Cos(ang),
			Z: cz + rz*math.Sin(ang),
		})
	}
	return out
}
