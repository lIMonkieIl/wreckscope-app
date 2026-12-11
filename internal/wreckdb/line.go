package wreckdb

import "math"

const (
	binCount = 192
	// Close only when nearly complete AND spatially continuous (no bone-chord).
	closeMinCoverage = 0.90
	closeMaxWrapGap  = 6
	// Bridge empty progress holes only when bookends are near (trail consensus).
	maxHoleBridge      = 5
	maxHoleBridgeScale = 1.65 // × median step
	// Out-and-back hairpins stall lapProgress: many metres share one bin.
	// Keep a path of waypoints so the ribbon follows the loop, not the chord.
	stallPathStep = 5.5
	maxStallPath  = 28
	// Grow-as-driven: never stroke across a gap larger than this × median step.
	jumpBreakScale = 2.4
	// Drop vertices that reverse sharply (sawtooth / dual-rail crosstalk).
	spikeTurnMin = 1.85 // ~106°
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
	// Baseline half-width; corridorRoad widens to cover the driven envelope.
	switch {
	case sessions >= 100:
		return 7.0
	case sessions >= 50:
		return 6.5
	case sessions >= 25:
		return 6.0
	case sessions >= 10:
		return 5.5
	default:
		return 5.0
	}
}

// minHitsForSession raises the draw floor with progressive confidence.
// Weak / unreforced bins stay in the DB for later reinforce but don't warp the ribbon.
func minHitsForSession(sessions int) int {
	switch {
	case sessions >= 100:
		return 8
	case sessions >= 50:
		return 5
	case sessions >= 25:
		return 3
	case sessions >= 10:
		return 2
	default:
		return 1
	}
}

// applyHitFloor blanks sub-floor bins on a working copy (source bins untouched).
func applyHitFloor(bins []binState, sessions int) {
	floor := minHitsForSession(sessions)
	for i := range bins {
		if bins[i].occupied && bins[i].Hits < floor {
			bins[i].occupied = false
		}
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
	med := medianAdjacentStep(bins)
	maxJump := med * jumpBreakScale
	if maxJump < stallPathStep*3 {
		maxJump = stallPathStep * 3
	}
	if maxJump > stallPathStep*5 {
		maxJump = stallPathStep * 5
	}
	// Spatial stitch check: ends near S/F must be close enough to join cleanly.
	if bins[0].occupied && bins[binCount-1].occupied {
		dist := math.Hypot(bins[0].X-bins[binCount-1].X, bins[0].Z-bins[binCount-1].Z)
		if dist > maxJump {
			return false
		}
	} else if wrapGap == 0 {
		return false
	}
	holeBins := binCount - occ - wrapGap
	if holeBins < 0 {
		holeBins = 0
	}
	if holeBins > closeMaxWrapGap {
		return false
	}
	// Do NOT refuse close on adjacent-bin spatial jumps — figure-8 crossovers are far
	// in XZ but consecutive in lapProgress. Length/bbox tripwire (earnedClose) catches stubs.
	return true
}

// binsBBoxDiagonal is the driven extent from occupied bins (Spotmind-style corroboration).
func binsBBoxDiagonal(bins []binState) float64 {
	var minX, maxX, minZ, maxZ float64
	n := 0
	for i := range bins {
		if !bins[i].occupied || bins[i].Hits < 1 {
			continue
		}
		if n == 0 {
			minX, maxX = bins[i].X, bins[i].X
			minZ, maxZ = bins[i].Z, bins[i].Z
		} else {
			if bins[i].X < minX {
				minX = bins[i].X
			}
			if bins[i].X > maxX {
				maxX = bins[i].X
			}
			if bins[i].Z < minZ {
				minZ = bins[i].Z
			}
			if bins[i].Z > maxZ {
				maxZ = bins[i].Z
			}
		}
		n++
	}
	if n < 2 {
		return 0
	}
	return math.Hypot(maxX-minX, maxZ-minZ)
}

// earnedClose: coverage hint plus length/bbox tripwire — never close a corridor crumb into a fake oval.
func earnedClose(pts []RibbonPoint, bins []binState, coverageOK bool) bool {
	if !coverageOK || len(pts) < 24 {
		return false
	}
	d := math.Hypot(pts[0].X-pts[len(pts)-1].X, pts[0].Z-pts[len(pts)-1].Z)
	med := medianPolylineStep(pts)
	maxEnd := med * jumpBreakScale
	if maxEnd < stallPathStep*3 {
		maxEnd = stallPathStep * 3
	}
	if d > maxEnd {
		return false
	}
	driven := binsBBoxDiagonal(bins)
	ribSpan := pathSpanXZ(pts)
	ribLen := polylineLength(pts)
	if driven < stallPathStep*4 {
		return true // tiny tracks / unit tests
	}
	// Stub oval: ribbon much smaller than driven pack extent.
	if ribSpan < driven*0.55 {
		return false
	}
	if ribLen < driven*1.15 {
		return false
	}
	return true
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

// smoothCenterline kills lateral micro-wiggles that scallop a stroked ribbon.
func smoothCenterline(pts []RibbonPoint, passes int, closed bool) []RibbonPoint {
	if len(pts) < 3 || passes < 1 {
		return pts
	}
	out := append([]RibbonPoint(nil), pts...)
	n := len(out)
	for p := 0; p < passes; p++ {
		next := make([]RibbonPoint, n)
		for i := 0; i < n; i++ {
			if !closed && (i == 0 || i == n-1) {
				next[i] = out[i]
				continue
			}
			prev := out[(i-1+n)%n]
			cur := out[i]
			nxt := out[(i+1)%n]
			next[i] = RibbonPoint{
				X: 0.25*prev.X + 0.5*cur.X + 0.25*nxt.X,
				Y: cur.Y,
				Z: 0.25*prev.Z + 0.5*cur.Z + 0.25*nxt.Z,
			}
		}
		out = next
	}
	return out
}

// decimateRibbon drops points closer than minDist (always keeps both endpoints).
func decimateRibbon(pts []RibbonPoint, minDist float64) []RibbonPoint {
	if len(pts) < 3 || minDist < 1 {
		return pts
	}
	out := make([]RibbonPoint, 0, len(pts))
	out = append(out, pts[0])
	for i := 1; i < len(pts)-1; i++ {
		prev := out[len(out)-1]
		if math.Hypot(pts[i].X-prev.X, pts[i].Z-prev.Z) >= minDist {
			out = append(out, pts[i])
		}
	}
	last := pts[len(pts)-1]
	if math.Hypot(last.X-out[len(out)-1].X, last.Z-out[len(out)-1].Z) >= minDist*0.35 {
		out = append(out, last)
	} else if len(out) == 1 {
		// Short grow segment after bin-smooth — never collapse to a single point.
		out = append(out, last)
	} else {
		out[len(out)-1] = last
	}
	return out
}

// pathSpanXZ is the diagonal of a stall-path bbox — large ⇒ real hairpin, not noise.
func pathSpanXZ(path []RibbonPoint) float64 {
	if len(path) < 2 {
		return 0
	}
	minX, maxX := path[0].X, path[0].X
	minZ, maxZ := path[0].Z, path[0].Z
	for _, p := range path[1:] {
		if p.X < minX {
			minX = p.X
		}
		if p.X > maxX {
			maxX = p.X
		}
		if p.Z < minZ {
			minZ = p.Z
		}
		if p.Z > maxZ {
			maxZ = p.Z
		}
	}
	return math.Hypot(maxX-minX, maxZ-minZ)
}

// hairpinPathUseful: only expand stall waypoints when progress truly stalls on a loop.
// Short Path noise on simple layouts zigzagged the centerline → bubbly edges.
func hairpinPathUseful(b binState) bool {
	return len(b.Path) >= 4 && pathSpanXZ(b.Path) >= stallPathStep*2.5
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

// medianPolylineStep is the median segment length of a centerline.
func medianPolylineStep(pts []RibbonPoint) float64 {
	if len(pts) < 2 {
		return stallPathStep
	}
	steps := make([]float64, 0, len(pts)-1)
	for i := 1; i < len(pts); i++ {
		steps = append(steps, math.Hypot(pts[i].X-pts[i-1].X, pts[i].Z-pts[i-1].Z))
	}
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

// removeSpikes drops vertices that reverse sharply (progress-bin dual-rail / crosstalk).
func removeSpikes(pts []RibbonPoint, closed bool) []RibbonPoint {
	if len(pts) < 4 {
		return pts
	}
	out := append([]RibbonPoint(nil), pts...)
	changed := true
	for pass := 0; pass < 4 && changed; pass++ {
		changed = false
		n := len(out)
		if n < 4 {
			break
		}
		next := make([]RibbonPoint, 0, n)
		for i := 0; i < n; i++ {
			if !closed && (i == 0 || i == n-1) {
				next = append(next, out[i])
				continue
			}
			prev := out[(i-1+n)%n]
			cur := out[i]
			nxt := out[(i+1)%n]
			d0 := math.Atan2(cur.X-prev.X, cur.Z-prev.Z)
			d1 := math.Atan2(nxt.X-cur.X, nxt.Z-cur.Z)
			legA := math.Hypot(cur.X-prev.X, cur.Z-prev.Z)
			legB := math.Hypot(nxt.X-cur.X, nxt.Z-cur.Z)
			// Sharp reverse on short legs → sawtooth tooth; drop the peak.
			if angleDelta(d0, d1) >= spikeTurnMin && legA < stallPathStep*3 && legB < stallPathStep*3 {
				changed = true
				continue
			}
			next = append(next, cur)
		}
		if len(next) < 2 {
			break
		}
		out = next
	}
	return out
}

// splitOnJumps breaks a polyline into grow-as-driven segments (no long chords).
func splitOnJumps(pts []RibbonPoint, maxJump float64) [][]RibbonPoint {
	if len(pts) < 2 {
		if len(pts) == 1 {
			return [][]RibbonPoint{pts}
		}
		return nil
	}
	if maxJump < stallPathStep*2 {
		maxJump = stallPathStep * 2
	}
	var segs [][]RibbonPoint
	cur := []RibbonPoint{pts[0]}
	for i := 1; i < len(pts); i++ {
		d := math.Hypot(pts[i].X-pts[i-1].X, pts[i].Z-pts[i-1].Z)
		if d > maxJump {
			if len(cur) >= 2 {
				segs = append(segs, cur)
			}
			cur = []RibbonPoint{pts[i]}
			continue
		}
		cur = append(cur, pts[i])
	}
	if len(cur) >= 2 {
		segs = append(segs, cur)
	}
	return segs
}

func polylineLength(pts []RibbonPoint) float64 {
	n := 0.0
	for i := 1; i < len(pts); i++ {
		n += math.Hypot(pts[i].X-pts[i-1].X, pts[i].Z-pts[i-1].Z)
	}
	return n
}

// dropTinySegments drops empty/degenerate jump-split crumbs.
func dropTinySegments(segs [][]RibbonPoint) [][]RibbonPoint {
	if len(segs) == 0 {
		return segs
	}
	out := make([][]RibbonPoint, 0, len(segs))
	for _, s := range segs {
		if len(s) >= 2 {
			out = append(out, s)
		}
	}
	return out
}

func finishCenterline(pts []RibbonPoint, closed bool) []RibbonPoint {
	if len(pts) < 2 {
		return pts
	}
	span := pathSpanXZ(pts)
	chord := math.Hypot(pts[len(pts)-1].X-pts[0].X, pts[len(pts)-1].Z-pts[0].Z)
	// Loopy / hairpin geometry: light smooth so tips aren't collapsed into the chord.
	if !closed && span > chord*1.35 && span >= stallPathStep*3 {
		pts = decimateRibbon(pts, 4)
		pts = smoothCenterline(pts, 1, false)
		pts = removeSpikes(pts, false)
		return pts
	}
	// Keep sparse — dense points + thick paint = rectangular stamp caterpillar.
	med := medianPolylineStep(pts)
	sparse := 8.0
	if med > 0 && med < sparse {
		sparse = med * 1.35
		if sparse < 3 {
			sparse = 3
		}
	}
	// Short grow tips: don't over-decimate into a 2-point stub.
	if len(pts) < 10 {
		sparse = math.Min(sparse, 3.5)
	}
	orig := pts
	pts = decimateRibbon(pts, sparse)
	pts = smoothCenterline(pts, 3, closed)
	pts = removeSpikes(pts, closed)
	pts = smoothCenterline(pts, 2, closed)
	pts = decimateRibbon(pts, math.Max(sparse*0.85, 3))
	if len(pts) < 3 && len(orig) >= 3 {
		// Guarantee a drawable polyline (not a 2-pt rectangle stamp).
		mid := orig[len(orig)/2]
		pts = []RibbonPoint{orig[0], mid, orig[len(orig)-1]}
	}
	if closed {
		pts = stitchClosed(pts)
	}
	return pts
}

// buildRibbons: progress-binned consensus 0→1 (DST-style). Never draw stall Path.
// Split only true teleports (spatial jump ∧ progress gap). No longest-only discard.
func buildRibbons(
	bins []binState,
	sessions int,
	trail map[cellKey]*trailCell,
	edges map[edgeKey]int,
	prior []RibbonPoint,
) []RibbonPath {
	width := ribbonWidthWorld(sessions)
	out := make([]RibbonPath, 0, 2)

	work := cloneBins(bins)
	applyHitFloor(work, sessions)

	prelim := linearRuns(work)
	wantClose := shouldCloseLap(work, prelim)
	fillSmallHoles(work, wantClose)
	prelim = linearRuns(work)
	wantClose = shouldCloseLap(work, prelim)
	smoothBins(work, 3, wantClose)

	center, binIdx := progressBinSpine(work)
	if len(center) < 2 {
		// Flat-progress hairpin: trail spatial walk only when bins can't order a road.
		if line := trailSpatialChainCenterline(trail, edges, 1); len(line) >= 8 {
			fin := finishCenterline(softSmoothOpen(removeSpikes(line, false), 2), false)
			if len(fin) >= 3 {
				return []RibbonPath{{Points: fin, Closed: false, Width: width}}
			}
		}
		return out
	}
	if len(trail) >= 12 && len(edges) >= 8 {
		center = spliceTrailDetours(center, trail, edges)
		// Detours insert points without bin ids — rebuild idx alignment loosely by recount.
		if len(center) != len(binIdx) {
			binIdx = inflateBinIdx(binIdx, len(center))
		}
	}
	center = removeSpikes(center, false)
	center = removeSpikes(center, false)

	med := medianPolylineStep(center)
	maxJump := med * jumpBreakScale
	if maxJump < stallPathStep*3 {
		maxJump = stallPathStep * 3
	}
	if maxJump > stallPathStep*8 {
		maxJump = stallPathStep * 8 // figure-8 crossover steps can be large
	}
	segs := dropTinySegments(splitTeleports(center, binIdx, maxJump, maxHoleBridge+1))
	if len(segs) == 0 {
		return out
	}

	coverageOK := wantClose && len(segs) == 1
	for _, seg := range segs {
		best := softSmoothOpen(seg, 2)
		best = snapRibbonToPrior(best, prior)
		canClose := earnedClose(best, work, coverageOK)
		fin := finishCenterline(best, canClose)
		if len(fin) >= 2 {
			out = append(out, RibbonPath{Points: fin, Closed: canClose, Width: width})
		}
	}
	return out
}

// progressBinSpine: occupied bins in lapProgress order (0→1) — primary any-track centerline.
func progressBinSpine(bins []binState) (pts []RibbonPoint, binIdx []int) {
	for i := 0; i < binCount; i++ {
		if !bins[i].occupied || bins[i].Hits < 1 {
			continue
		}
		pts = append(pts, RibbonPoint{X: bins[i].X, Y: bins[i].Y, Z: bins[i].Z})
		binIdx = append(binIdx, i)
	}
	return pts, binIdx
}

// splitTeleports splits only when spatial jump AND progress-bin gap (empty progress).
// Adjacent progress bins with a large XZ step (figure-8 crossover) stay connected.
func splitTeleports(pts []RibbonPoint, binIdx []int, maxJump float64, maxBinGap int) [][]RibbonPoint {
	if len(pts) < 2 {
		if len(pts) == 0 {
			return nil
		}
		return [][]RibbonPoint{pts}
	}
	if len(binIdx) != len(pts) {
		// Fallback: progress unknown — do not spatial-split (avoids bow-tie truncate).
		return [][]RibbonPoint{pts}
	}
	if maxBinGap < 1 {
		maxBinGap = 1
	}
	var segs [][]RibbonPoint
	cur := []RibbonPoint{pts[0]}
	for i := 1; i < len(pts); i++ {
		spatial := math.Hypot(pts[i].X-pts[i-1].X, pts[i].Z-pts[i-1].Z)
		gap := binIdx[i] - binIdx[i-1]
		if gap < 0 {
			gap = -gap
		}
		teleport := spatial > maxJump && gap > maxBinGap
		if teleport {
			if len(cur) >= 2 {
				segs = append(segs, cur)
			}
			cur = []RibbonPoint{pts[i]}
			continue
		}
		cur = append(cur, pts[i])
	}
	if len(cur) >= 2 {
		segs = append(segs, cur)
	}
	return segs
}

// inflateBinIdx pads bin indices after trail detour inserts (best-effort; avoids false teleports).
func inflateBinIdx(idx []int, n int) []int {
	if n <= len(idx) {
		return idx[:n]
	}
	out := make([]int, n)
	if len(idx) == 0 {
		return out
	}
	for i := 0; i < n; i++ {
		j := i * (len(idx) - 1) / (n - 1)
		out[i] = idx[j]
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
