package wreckdb

import "testing"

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
	b := []Section{{
		Points: []RibbonPoint{{X: 30, Z: 30}, {X: 80, Z: 30}, {X: 130, Z: 35}},
		Width:  10,
		Hits:   10,
	}}
	if !l.applyBuiltSectionsLocked(a) || !l.pushRibbon || l.revision != 1 {
		t.Fatalf("first paint must publish rev=%d push=%v", l.revision, l.pushRibbon)
	}
	l.pushRibbon = false
	if !l.applyBuiltSectionsLocked(b) || !l.pushRibbon || l.revision != 2 {
		t.Fatalf("geom change must publish immediately (no 8s gate) rev=%d push=%v", l.revision, l.pushRibbon)
	}
}
