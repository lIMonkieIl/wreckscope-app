package wreckdb

import "math"

const (
	binCount = 192
	// Close when nearly complete — small wrap gaps OK when ends are spatially near.
	closeMinCoverage = 0.82
	closeMaxWrapGap  = 10
	// Bridge empty progress holes only when bookends are near (trail consensus).
	maxHoleBridge      = 5
	maxHoleBridgeScale = 1.65 // × median step
	// Out-and-back hairpins stall lapProgress: many metres share one bin.
	// Keep a path of waypoints so the ribbon follows the loop, not the chord.
	stallPathStep = 5.5
	maxStallPath  = 28
)

type binState struct {
	X, Y, Z  float64
	Heading  float64
	Hits     int
	LastHit  int64
	HasHead  bool
	occupied bool
	// Path is ordered drive-through geometry when progress stalls inside this bin.
	Path []RibbonPoint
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
	// Thin stroke ribbon — fat paint reads as ear/crossover blobs.
	switch {
	case sessions >= 100:
		return 4.5
	case sessions >= 50:
		return 4
	case sessions >= 25:
		return 3.5
	case sessions >= 10:
		return 3
	default:
		return 2.0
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

// lateralOffset is distance from bin center perpendicular to heading (XZ).
// Heading uses atan2(dx, dz): forward = (sin h, cos h).
func lateralOffset(binX, binZ, heading, x, z float64) float64 {
	fx, fz := math.Sin(heading), math.Cos(heading)
	nx, nz := -fz, fx
	return math.Abs((x-binX)*nx + (z-binZ)*nz)
}

func maxLateralForHits(hits int) float64 {
	switch {
	case hits >= 40:
		return 7
	case hits >= 16:
		return 10
	case hits >= 6:
		return 14
	default:
		return 20
	}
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

func medianAdjacentStep(bins []binState) float64 {
	var steps []float64
	for i := 0; i < binCount-1; i++ {
		if !bins[i].occupied || !bins[i+1].occupied {
			continue
		}
		steps = append(steps, math.Hypot(bins[i+1].X-bins[i].X, bins[i+1].Z-bins[i].Z))
	}
	if bins[0].occupied && bins[binCount-1].occupied {
		steps = append(steps, math.Hypot(bins[0].X-bins[binCount-1].X, bins[0].Z-bins[binCount-1].Z))
	}
	if len(steps) == 0 {
		return 8
	}
	// Partial sort for median.
	for i := 1; i < len(steps); i++ {
		v := steps[i]
		j := i
		for j > 0 && steps[j-1] > v {
			steps[j] = steps[j-1]
			j--
		}
		steps[j] = v
	}
	return steps[len(steps)/2]
}

// fillSmallHoles interpolates empty progress bins between near bookends (trail consensus).
// Operates on a working copy — does not invent long bridges across undriven sections.
func fillSmallHoles(bins []binState, closedHint bool) {
	med := medianAdjacentStep(bins)
	if med < 1 {
		med = 8
	}
	maxDist := med * maxHoleBridgeScale

	tryFill := func(lo, hi int) {
		gap := hi - lo - 1
		if gap < 1 || gap > maxHoleBridge {
			return
		}
		a, b := bins[lo], bins[hi]
		if !a.occupied || !b.occupied {
			return
		}
		dist := math.Hypot(b.X-a.X, b.Z-a.Z)
		if dist > maxDist*float64(gap+1) {
			return
		}
		for k := 1; k <= gap; k++ {
			i := lo + k
			if bins[i].occupied {
				continue
			}
			t := float64(k) / float64(gap+1)
			hits := (a.Hits + b.Hits) / (2 * (gap + 1))
			if hits < 1 {
				hits = 1
			}
			h := a.Heading
			has := a.HasHead
			if a.HasHead && b.HasHead {
				h, has = blendHeading(a.Heading, true, b.Heading, 1)
			} else if b.HasHead {
				h, has = b.Heading, true
			}
			bins[i] = binState{
				X: a.X*(1-t) + b.X*t,
				Y: a.Y*(1-t) + b.Y*t,
				Z: a.Z*(1-t) + b.Z*t,
				Heading: h, HasHead: has,
				Hits: hits, LastHit: maxInt64(a.LastHit, b.LastHit),
				occupied: true,
			}
		}
	}

	for i := 0; i < binCount; {
		if bins[i].occupied {
			i++
			continue
		}
		lo := i - 1
		j := i
		for j < binCount && !bins[j].occupied {
			j++
		}
		hi := j
		if lo >= 0 && hi < binCount {
			tryFill(lo, hi)
		}
		i = j
	}

	// Wrap gap near S/F when nearly a full lap.
	if closedHint || float64(occupiedCount(bins))/float64(binCount) >= closeMinCoverage*0.9 {
		if bins[0].occupied && bins[binCount-1].occupied {
			return
		}
		// Find last occupied and first occupied across wrap.
		first, last := -1, -1
		for i := 0; i < binCount; i++ {
			if bins[i].occupied {
				if first < 0 {
					first = i
				}
				last = i
			}
		}
		if first < 0 || last < 0 || first == 0 && last == binCount-1 {
			return
		}
		// Empty prefix [0..first) and suffix (last..end] form the wrap hole.
		wrapGap := first + (binCount - 1 - last)
		if wrapGap < 1 || wrapGap > maxHoleBridge {
			return
		}
		a, b := bins[last], bins[first]
		dist := math.Hypot(b.X-a.X, b.Z-a.Z)
		if dist > maxDist*float64(wrapGap+1) {
			return
		}
		for k := 1; k <= wrapGap; k++ {
			i := (last + k) % binCount
			if bins[i].occupied {
				continue
			}
			t := float64(k) / float64(wrapGap+1)
			hits := (a.Hits + b.Hits) / (2 * (wrapGap + 1))
			if hits < 1 {
				hits = 1
			}
			h := a.Heading
			has := a.HasHead
			if a.HasHead && b.HasHead {
				h, has = blendHeading(a.Heading, true, b.Heading, 1)
			} else if b.HasHead {
				h, has = b.Heading, true
			}
			bins[i] = binState{
				X: a.X*(1-t) + b.X*t,
				Y: a.Y*(1-t) + b.Y*t,
				Z: a.Z*(1-t) + b.Z*t,
				Heading: h, HasHead: has,
				Hits: hits, LastHit: maxInt64(a.LastHit, b.LastHit),
				occupied: true,
			}
		}
	}
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

// smoothBins blends occupied neighbours. High-curvature bins use a tighter kernel
// so hairpins keep shape while straights calm down.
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
			// Local curvature from neighbour headings / positions.
			curve := 0.0
			prev, nxt := i-1, i+1
			if closed {
				prev = (i - 1 + binCount) % binCount
				nxt = (i + 1) % binCount
			}
			if prev >= 0 && nxt < binCount && bins[prev].occupied && bins[nxt].occupied {
				if bins[prev].HasHead && bins[nxt].HasHead {
					curve = angleDelta(bins[prev].Heading, bins[nxt].Heading)
				} else {
					d1 := math.Atan2(bins[i].X-bins[prev].X, bins[i].Z-bins[prev].Z)
					d2 := math.Atan2(bins[nxt].X-bins[i].X, bins[nxt].Z-bins[i].Z)
					curve = angleDelta(d1, d2)
				}
			}
			radius := 2
			if curve > 0.55 { // ~31° — hairpin / sharp
				radius = 1
			}
			var sx, sy, sz, wsum float64
			var hx, hz float64
			for d := -radius; d <= radius; d++ {
				j := i + d
				if closed {
					j = (i + d + binCount) % binCount
				} else if j < 0 || j >= binCount {
					continue
				}
				if !bins[j].occupied {
					continue
				}
				w := float64(radius+1) - math.Abs(float64(d))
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

func runWorthy(bins []binState, idxs []int) bool {
	if len(idxs) >= 2 {
		return true
	}
	// One progress bin can still hold a full hairpin via stall-path waypoints.
	if len(idxs) == 1 && len(bins[idxs[0]].Path) >= 2 {
		return true
	}
	return false
}

func linearRuns(bins []binState) [][]int {
	var runs [][]int
	var cur []int
	for i := 0; i < binCount; i++ {
		if bins[i].occupied && bins[i].Hits > 0 {
			cur = append(cur, i)
			continue
		}
		if runWorthy(bins, cur) {
			runs = append(runs, cur)
		}
		cur = nil
	}
	if runWorthy(bins, cur) {
		runs = append(runs, cur)
	}
	return runs
}

func wrapGapSize(bins []binState) int {
	if bins[0].occupied && bins[binCount-1].occupied {
		return 0
	}
	wrapGap := 0
	for i := binCount - 1; i >= 0 && !bins[i].occupied; i-- {
		wrapGap++
	}
	for i := 0; i < binCount && !bins[i].occupied; i++ {
		wrapGap++
	}
	return wrapGap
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
	wrapGap := wrapGapSize(bins)
	if wrapGap > closeMaxWrapGap {
		return false
	}
	// Spatial stitch check: ends near S/F must be close enough to join cleanly.
	if bins[0].occupied && bins[binCount-1].occupied {
		med := medianAdjacentStep(bins)
		dist := math.Hypot(bins[0].X-bins[binCount-1].X, bins[0].Z-bins[binCount-1].Z)
		if dist > med*maxHoleBridgeScale*2 {
			return false
		}
	} else if wrapGap == 0 {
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

// densifyCenter inserts points along segments; sharper bends get denser samples.
func densifyCenter(pts []RibbonPoint, baseStep float64) []RibbonPoint {
	if len(pts) < 2 || baseStep < 1 {
		return pts
	}
	out := make([]RibbonPoint, 0, len(pts)*2)
	for i := 0; i < len(pts)-1; i++ {
		a, b := pts[i], pts[i+1]
		out = append(out, a)
		dist := math.Hypot(b.X-a.X, b.Z-a.Z)
		step := baseStep
		if i > 0 && i+1 < len(pts)-1 {
			c := pts[i+1]
			d0 := math.Atan2(a.X-pts[i-1].X, a.Z-pts[i-1].Z)
			d1 := math.Atan2(c.X-a.X, c.Z-a.Z)
			if angleDelta(d0, d1) > 0.4 {
				step = baseStep * 0.45
			}
		} else if i+1 < len(pts)-1 {
			c := pts[i+1]
			d0 := math.Atan2(b.X-a.X, b.Z-a.Z)
			d1 := math.Atan2(c.X-b.X, c.Z-b.Z)
			if angleDelta(d0, d1) > 0.4 {
				step = baseStep * 0.45
			}
		}
		steps := int(dist / step)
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

func cloneBins(bins []binState) []binState {
	work := make([]binState, len(bins))
	for i, b := range bins {
		work[i] = b
		if len(b.Path) > 0 {
			work[i].Path = append([]RibbonPoint(nil), b.Path...)
		}
	}
	return work
}

// buildRibbons returns solid centerline paths (open grow-as-driven, or closed at S/F).
// Progress orders when unique; stall paths + spatial trail consensus cover loops/ears/crossovers.
func buildRibbons(
	bins []binState,
	sessions int,
	trail map[cellKey]*trailCell,
	edges map[edgeKey]int,
	prior []RibbonPoint,
) []RibbonPath {
	work := cloneBins(bins)

	prelim := linearRuns(work)
	wantClose := shouldCloseLap(work, prelim)
	fillSmallHoles(work, wantClose)
	// Re-evaluate after consensus fill — hairpin holes often unlock a clean close.
	prelim = linearRuns(work)
	wantClose = shouldCloseLap(work, prelim)
	smoothBins(work, 1, wantClose) // one cheap pass — was 3× on the hot path

	runs, closed := hitRuns(work)
	width := ribbonWidthWorld(sessions)
	out := make([]RibbonPath, 0, len(runs))

	_ = trail
	_ = edges

	// Prefer PNG skeleton activated by telemetry — clean thin stroke, no pile-up blobs.
	if len(prior) >= 24 {
		driven := worldSamplesFromBins(work)
		if act := activatePriorRibbon(prior, driven); len(act) >= 8 {
			if closed {
				act = stitchClosed(act)
			}
			return []RibbonPath{{Points: densifyCenter(act, 5), Closed: closed, Width: width}}
		}
	}

	for _, run := range runs {
		center := make([]RibbonPoint, 0, len(run)*2)
		var prev RibbonPoint
		hasPrev := false
		for _, bi := range run {
			b := work[bi]
			if len(b.Path) >= 2 {
				clusters := splitPathClusters(b.Path)
				ordered := orderClusters(prev, hasPrev, clusters)
				if len(ordered) > 0 {
					center = append(center, ordered...)
					prev = ordered[len(ordered)-1]
					hasPrev = true
					continue
				}
			}
			pt := RibbonPoint{X: b.X, Y: b.Y, Z: b.Z}
			center = append(center, pt)
			prev = pt
			hasPrev = true
		}
		if len(center) < 2 {
			continue
		}
		center = snapRibbonToPrior(center, prior)
		center = densifyCenter(center, 4)
		runClosed := closed
		if runClosed {
			center = stitchClosed(center)
		}
		out = append(out, RibbonPath{Points: center, Closed: runClosed, Width: width})
	}
	return out
}

// appendStallPath records drive-through waypoints when lapProgress stalls inside a bin.
func appendStallPath(b *binState, x, y, z float64) {
	pt := RibbonPoint{X: x, Y: y, Z: z}
	if len(b.Path) == 0 {
		// Seed with the bin centre (entry) then this sample so the ribbon has span.
		b.Path = []RibbonPoint{{X: b.X, Y: b.Y, Z: b.Z}, pt}
		return
	}
	// Reinforce nearest existing node when pack overlaps.
	bestI, bestD := -1, math.MaxFloat64
	for i, p := range b.Path {
		d := math.Hypot(p.X-x, p.Z-z)
		if d < bestD {
			bestD, bestI = d, i
		}
	}
	if bestI >= 0 && bestD < stallPathStep*0.5 {
		p := b.Path[bestI]
		b.Path[bestI] = RibbonPoint{
			X: (p.X + x) * 0.5,
			Y: (p.Y + y) * 0.5,
			Z: (p.Z + z) * 0.5,
		}
		return
	}
	last := b.Path[len(b.Path)-1]
	gapFromLast := math.Hypot(last.X-x, last.Z-z)
	// Far jump inside same progress bin → new spatial cluster (crossover / re-entry).
	if gapFromLast > clusterSepWorld && bestD > clusterSepWorld*0.75 {
		b.Path = append(b.Path, pt) // splitPathClusters separates on emit
		if len(b.Path) >= maxStallPath {
			decimateStallPath(b)
		}
		return
	}
	if gapFromLast < stallPathStep*0.85 {
		return
	}
	if len(b.Path) >= maxStallPath {
		decimateStallPath(b)
	}
	b.Path = append(b.Path, pt)
}

func decimateStallPath(b *binState) {
	if len(b.Path) < 4 {
		return
	}
	// Keep ends + every other interior point.
	out := make([]RibbonPoint, 0, len(b.Path)/2+2)
	out = append(out, b.Path[0])
	for i := 1; i < len(b.Path)-1; i += 2 {
		out = append(out, b.Path[i])
	}
	out = append(out, b.Path[len(b.Path)-1])
	b.Path = out
}
