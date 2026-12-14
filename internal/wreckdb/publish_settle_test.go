package wreckdb

import "testing"

func TestPublishClearlyBetterHoldsWorseEarly(t *testing.T) {
	good := []Section{{
		Points: []RibbonPoint{{X: 0, Z: 0}, {X: 100, Z: 0}, {X: 200, Z: 5}, {X: 0, Z: 5}},
		Closed: true,
		Width:  10,
		Hits:   20,
	}}
	// Dual parallel fragments — lower quality.
	worse := []Section{
		{
			Points: []RibbonPoint{{X: 0, Z: 0}, {X: 100, Z: 0}, {X: 200, Z: 0}},
			Width:  10,
			Hits:   8,
		},
		{
			Points: []RibbonPoint{{X: 0, Z: 12}, {X: 100, Z: 12}, {X: 200, Z: 12}},
			Width:  10,
			Hits:   8,
		},
		{
			Points: []RibbonPoint{{X: 0, Z: -12}, {X: 80, Z: -12}},
			Width:  8,
			Hits:   4,
		},
	}
	if publishClearlyBetter(good, worse, 3) {
		t.Fatal("early sessions must still hold last-good when candidate is clearly worse")
	}
	if !publishClearlyBetter(worse, good, 3) {
		t.Fatal("early sessions must promote a clearly better silhouette")
	}
}

func TestPublishClearlyBetterSettledRequiresLift(t *testing.T) {
	base := []Section{{
		Points: []RibbonPoint{{X: 0, Z: 0}, {X: 120, Z: 0}, {X: 240, Z: 4}, {X: 0, Z: 4}},
		Closed: true,
		Width:  11,
		Hits:   24,
	}}
	nudge := []Section{{
		Points: []RibbonPoint{{X: 2, Z: 1}, {X: 122, Z: 1}, {X: 242, Z: 5}, {X: 2, Z: 5}},
		Closed: true,
		Width:  11,
		Hits:   24,
	}}
	// Similar quality after settle — do not thrash.
	if publishClearlyBetter(base, nudge, settleSessionFloor) {
		t.Fatal("settled map must not promote near-equal rewrite")
	}
	better := []Section{{
		Points: []RibbonPoint{
			{X: 0, Z: 0}, {X: 150, Z: 0}, {X: 300, Z: 6}, {X: 150, Z: 12}, {X: 0, Z: 6},
		},
		Closed: true,
		Width:  12,
		Hits:   40,
	}}
	if !publishClearlyBetter(base, better, settleSessionFloor) {
		t.Fatal("settled map must promote clearly better coverage")
	}
}

func TestApplyBuiltSectionsHoldsWorseDisplay(t *testing.T) {
	l := NewLearner(nil)
	good := []Section{{
		Points: []RibbonPoint{{X: 0, Z: 0}, {X: 100, Z: 0}, {X: 200, Z: 5}, {X: 0, Z: 5}},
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
	if len(l.ribbons) != 1 {
		t.Fatalf("ribbons should stay last-good single loop, got %d", len(l.ribbons))
	}
}
