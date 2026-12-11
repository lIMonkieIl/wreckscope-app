package wreckdb

import (
	"math"
	"testing"
)

// Benched polyline helpers still unit-tested (used by graph smooth / prior).

func TestRemoveSpikesDropsSawtooth(t *testing.T) {
	pts := []RibbonPoint{
		{X: 0, Z: 0}, {X: 5, Z: 0}, {X: 6, Z: 12}, {X: 10, Z: 0},
		{X: 11, Z: -11}, {X: 15, Z: 0}, {X: 20, Z: 0},
	}
	out := removeSpikes(pts, false)
	var maxAbsZ float64
	for _, p := range out {
		if math.Abs(p.Z) > maxAbsZ {
			maxAbsZ = math.Abs(p.Z)
		}
	}
	if maxAbsZ > 3 {
		t.Fatalf("spikes survived: max|Z|=%.1f pts=%d", maxAbsZ, len(out))
	}
}

func TestSplitTeleportsKeepsAdjacentProgress(t *testing.T) {
	// Adjacent bins with huge spatial jump must stay one segment (figure-8).
	pts := []RibbonPoint{{X: 0, Z: 0}, {X: 80, Z: 0}, {X: 85, Z: 5}}
	idx := []int{10, 11, 12}
	segs := splitTeleports(pts, idx, 20, 5)
	if len(segs) != 1 {
		t.Fatalf("adjacent progress must not teleport-split, got %d", len(segs))
	}
}

func TestSplitTeleportsBreaksEmptyProgress(t *testing.T) {
	pts := []RibbonPoint{{X: 0, Z: 0}, {X: 3, Z: 0}, {X: 6, Z: 0}, {X: 40, Z: 10}, {X: 43, Z: 10}}
	idx := []int{10, 11, 12, 40, 41}
	segs := splitTeleports(pts, idx, 20, 5)
	if len(segs) != 2 {
		t.Fatalf("want 2 segments across empty progress, got %d", len(segs))
	}
}
