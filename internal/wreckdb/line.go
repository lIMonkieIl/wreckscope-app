package wreckdb

import "math"

const (
	binCount = 192
	// Close when nearly complete — small wrap gaps OK; no mid-lap speculative bridges.
	closeMinCoverage = 0.88
	closeMaxWrapGap  = 6
)

type binState struct {
	X, Y, Z  float64
	Heading  float64
	Hits     int
	LastHit  int64
	HasHead  bool
	occupied bool
}

// RibbonPoint is a world-space centerline sample.
type RibbonPoint struct {
	X, Y, Z float64
}

// RibbonPath is one grow-as-driven centerline (open or closed at S/F).
type RibbonPath struct {
	Points []RibbonPoint
	Closed bool
	Width  float64 // full ribbon width in world units
}

func ribbonWidthWorld(sessions int) float64 {
	return ribbonHalfWidthWorld(sessions) * 2
}

func ribbonHalfWidthWorld(sessions int) float64 {
	switch {
	case sessions >= 100:
		return 12
	case sessions >= 50:
		return 10
	case sessions >= 25:
		return 8
	case sessions >= 10:
		return 6
	default:
		return 4.5
	}
}

func progressBin(progress float64) int {
	if progress < 0 {
		progress = 0
	}
	if progress > 1 {
		progress = 1
	}
	b := int(progress * float64(binCount))
	if b >= binCount {
		b = binCount - 1
	}
	if b < 0 {
		b = 0
	}
	return b
}

func angleDelta(a, b float64) float64 {
	d := a - b
	for d > math.Pi {
		d -= 2 * math.Pi
	}
	for d < -math.Pi {
		d += 2 * math.Pi
	}
	if d < 0 {
		return -d
	}
	return d
}

func blendHeading(cur float64, has bool, sample float64, w float64) (float64, bool) {
	if !has {
		return sample, true
	}
	x := math.Cos(cur) + math.Cos(sample)*w
	z := math.Sin(cur) + math.Sin(sample)*w
	if x == 0 && z == 0 {
		return cur, true
	}
	return math.Atan2(z, x), true
}

func occupiedCount(bins []binState) int {
	n := 0
	for _, b := range bins {
		if b.occupied && b.Hits > 0 {
			n++
		}
	}
	return n
}

func smoothBins(bins []binState, rounds int, closed bool) {
	if len(bins) != binCount || rounds < 1 {
		return
	}
	for r := 0; r < rounds; r++ {
		next := make([]binState, binCount)
		copy(next, bins)
		for i := 0; i < binCount; i++ {
			if !bins[i].occupied {
				continue
			}
			var sx, sy, sz, wsum float64
			var hx, hz float64
			for d := -2; d <= 2; d++ {
				j := i + d
				if closed {
					j = (i + d + binCount) % binCount
				} else if j < 0 || j >= binCount {
					continue
				}
				if !bins[j].occupied {
					continue
				}
				w := 3.0 - math.Abs(float64(d))
				sx += bins[j].X * w
				sy += bins[j].Y * w
				sz += bins[j].Z * w
				wsum += w
				if bins[j].HasHead {
					hx += math.Cos(bins[j].Heading) * w
					hz += math.Sin(bins[j].Heading) * w
				}
			}
			if wsum < 1 {
				continue
			}
			next[i] = bins[i]
			next[i].X = sx / wsum
			next[i].Y = sy / wsum
			next[i].Z = sz / wsum
			if hx != 0 || hz != 0 {
				next[i].Heading = math.Atan2(hz, hx)
				next[i].HasHead = true
			}
		}
		copy(bins, next)
	}
}

func linearRuns(bins []binState) [][]int {
	var runs [][]int
	var cur []int
	for i := 0; i < binCount; i++ {
		if bins[i].occupied && bins[i].Hits > 0 {
			cur = append(cur, i)
			continue
		}
		if len(cur) >= 2 {
			runs = append(runs, cur)
		}
		cur = nil
	}
	if len(cur) >= 2 {
		runs = append(runs, cur)
	}
	return runs
}

func shouldCloseLap(bins []binState, runs [][]int) bool {
	occ := occupiedCount(bins)
	if occ == binCount {
		return true
	}
	if float64(occ)/float64(binCount) < closeMinCoverage {
		return false
	}
	if len(runs) == 0 {
		return false
	}
	first, last := runs[0], runs[len(runs)-1]
	if first[0] != 0 || last[len(last)-1] != binCount-1 {
		if !bins[0].occupied || !bins[binCount-1].occupied {
			return false
		}
	}
	wrapGap := 0
	if !(bins[0].occupied && bins[binCount-1].occupied) {
		for i := binCount - 1; i >= 0 && !bins[i].occupied; i-- {
			wrapGap++
		}
		for i := 0; i < binCount && !bins[i].occupied; i++ {
			wrapGap++
		}
	}
	if wrapGap > closeMaxWrapGap {
		return false
	}
	holeBins := binCount - occ - wrapGap
	if holeBins < 0 {
		holeBins = 0
	}
	return holeBins <= closeMaxWrapGap
}

func hitRuns(bins []binState) (runs [][]int, closed bool) {
	runs = linearRuns(bins)
	if shouldCloseLap(bins, runs) {
		circ := make([]int, 0, occupiedCount(bins))
		for i := 0; i < binCount; i++ {
			if bins[i].occupied && bins[i].Hits > 0 {
				circ = append(circ, i)
			}
		}
		if len(circ) >= 8 {
			return [][]int{circ}, true
		}
	}
	return runs, false
}

// densifyCenter inserts points along long segments so Chaikin/stroke stays smooth on curves.
func densifyCenter(pts []RibbonPoint, maxStep float64) []RibbonPoint {
	if len(pts) < 2 || maxStep < 1 {
		return pts
	}
	out := make([]RibbonPoint, 0, len(pts)*2)
	for i := 0; i < len(pts)-1; i++ {
		a, b := pts[i], pts[i+1]
		out = append(out, a)
		dist := math.Hypot(b.X-a.X, b.Z-a.Z)
		steps := int(dist / maxStep)
		for s := 1; s < steps; s++ {
			t := float64(s) / float64(steps)
			out = append(out, RibbonPoint{
				X: a.X*(1-t) + b.X*t,
				Y: a.Y*(1-t) + b.Y*t,
				Z: a.Z*(1-t) + b.Z*t,
			})
		}
	}
	out = append(out, pts[len(pts)-1])
	return out
}

// stitchClosed snaps the seam at S/F so the loop joins cleanly (no jagged overlap).
func stitchClosed(pts []RibbonPoint) []RibbonPoint {
	if len(pts) < 3 {
		return pts
	}
	first, last := pts[0], pts[len(pts)-1]
	stitch := RibbonPoint{
		X: (first.X + last.X) / 2,
		Y: (first.Y + last.Y) / 2,
		Z: (first.Z + last.Z) / 2,
	}
	out := make([]RibbonPoint, len(pts)+1)
	copy(out, pts)
	out[0] = stitch
	out[len(pts)-1] = stitch
	out[len(pts)] = stitch // explicit close for stroke path
	return out
}

// buildRibbons returns solid centerline paths (open grow-as-driven, or closed at S/F).
func buildRibbons(bins []binState, sessions int) []RibbonPath {
	work := make([]binState, binCount)
	copy(work, bins)

	prelim := linearRuns(work)
	wantClose := shouldCloseLap(work, prelim)
	smoothBins(work, 2, wantClose)

	runs, closed := hitRuns(work)
	width := ribbonWidthWorld(sessions)
	out := make([]RibbonPath, 0, len(runs))

	for _, run := range runs {
		center := make([]RibbonPoint, 0, len(run))
		for _, bi := range run {
			b := work[bi]
			center = append(center, RibbonPoint{X: b.X, Y: b.Y, Z: b.Z})
		}
		if len(center) < 2 {
			continue
		}
		center = densifyCenter(center, 4)
		runClosed := closed
		if runClosed {
			center = stitchClosed(center)
		}
		out = append(out, RibbonPath{Points: center, Closed: runClosed, Width: width})
	}
	return out
}
