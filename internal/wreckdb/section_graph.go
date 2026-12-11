package wreckdb

import "math"

const (
	crossoverDist        = 14.0 // self-approach closer than this may be a junction
	crossoverAlignDot    = 0.70 // |t·t| below → clear crossing (Gerono ~0.59)
	crossoverShallowDot  = 0.98 // same-direction parallel only (signed +dot)
	crossoverShallowDist = 8.0  // anti-parallel bone pinch (smoke ~5.5–7.5m); not 10–14m run
	crossoverMinSep      = 10   // index separation along polyline
	neckMergeDist     = 20.0 // neck shared-asphalt merge (203148 double-strip)
	junctionDegMin    = 3    // undirected neighbours → junction node
	lobeExcursionMin  = 18.0 // metres — real figure-8 lobe vs oval seam/chord
)

// materializeSectionsFromSpine: neck collapse → split at crossovers → junction-snapped sections.
// Turns a self-intersecting bow-tie ribbon into arcs that share junction nodes (no stacked fill).
func materializeSectionsFromSpine(spine []RibbonPoint, width float64, hits int, closed bool) []Section {
	if len(spine) < graphMinSection {
		return nil
	}
	// Stronger neck pass — trails show one corridor; stacked fill was the 203148 fail.
	spine = collapseNeckCorridor(spine, neckMergeDist)
	spine = collapseNeckCorridor(spine, neckMergeDist*0.85)
	// Split even when refine marked "closed" — bow-tie ends often meet at the neck and
	// were falsely closed, leaving one self-crossing ribbon (stacked tubes at crossover).
	arcs, junctions := splitAtCrossovers(spine, closed)
	if len(arcs) <= 1 || len(junctions) == 0 {
		s := polishSection(Section{Points: spine, Closed: closed, Hits: hits, Width: width})
		return []Section{s}
	}
	// Oval seam false-positive only — a real + / X cross must still split when falsely closed.
	if closed && len(junctions) == 1 && !arcsFormDistinctLobes(arcs, spine) {
		s := polishSection(Section{Points: spine, Closed: true, Hits: hits, Width: width})
		return []Section{s}
	}
	out := make([]Section, 0, len(arcs))
	for _, arc := range arcs {
		if len(arc) < graphMinSection {
			continue
		}
		arc = snapArcToJunctions(arc, junctions)
		cl := false
		if len(arc) >= 3 {
			d := math.Hypot(arc[0].X-arc[len(arc)-1].X, arc[0].Z-arc[len(arc)-1].Z)
			if d <= junctionSnapMetres {
				cl = true
				arc[len(arc)-1] = arc[0]
			}
		}
		sec := polishSection(Section{Points: arc, Closed: cl, Hits: hits, Width: width})
		// finishCenterline can over-decimate short cross arcs — keep pre-polish geometry.
		if len(sec.Points) < graphMinSection {
			sec.Points = arc
			sec.Closed = cl
		}
		if len(sec.Points) < graphMinSection {
			continue
		}
		out = append(out, sec)
	}
	if len(out) == 0 {
		s := polishSection(Section{Points: spine, Closed: closed, Hits: hits, Width: width})
		return []Section{s}
	}
	return unionSectionJunctions(out, junctionSnapMetres)
}

// collapseNeckCorridor merges polyline revisits that share asphalt at the figure-8 neck
// (anti-parallel or shallow parallel), without collapsing true perpendicular crossovers.
func collapseNeckCorridor(pts []RibbonPoint, maxDist float64) []RibbonPoint {
	if len(pts) < 20 || maxDist < 1 {
		return pts
	}
	pts = resamplePolyline(append([]RibbonPoint(nil), pts...), minInt(len(pts), 140))
	orig := append([]RibbonPoint(nil), pts...)
	n := len(pts)
	tans := polylineTangents(pts)
	drop := make([]bool, n)
	for i := 0; i < n; i++ {
		if drop[i] {
			continue
		}
		for j := i + crossoverMinSep; j < n; j++ {
			if drop[j] {
				continue
			}
			d := math.Hypot(pts[i].X-pts[j].X, pts[i].Z-pts[j].Z)
			if d > maxDist {
				continue
			}
			dot := tans[i][0]*tans[j][0] + tans[i][1]*tans[j][1]
			// Perpendicular crossover — keep both (split later).
			if math.Abs(dot) < crossoverAlignDot {
				continue
			}
			// Shared neck asphalt — median into earlier, drop revisit.
			pts[i] = RibbonPoint{
				X: (pts[i].X + pts[j].X) * 0.5,
				Y: (pts[i].Y + pts[j].Y) * 0.5,
				Z: (pts[i].Z + pts[j].Z) * 0.5,
			}
			drop[j] = true
		}
	}
	out := make([]RibbonPoint, 0, n)
	for i := 0; i < n; i++ {
		if !drop[i] {
			out = append(out, pts[i])
		}
	}
	if len(out) < graphMinSection {
		return orig
	}
	return softSmoothOpen(out, 2)
}

// splitAtCrossovers finds perpendicular self-approaches and cuts the path into junction-sharing arcs.
// closed=true uses circular index separation so the seam of a loop is not a false crossover.
func splitAtCrossovers(pts []RibbonPoint, closed bool) (arcs [][]RibbonPoint, junctions []RibbonPoint) {
	if len(pts) < 24 {
		return [][]RibbonPoint{pts}, nil
	}
	n := len(pts)
	tans := polylineTangents(pts)
	type cut struct {
		i, j int
		mid  RibbonPoint
		d    float64
	}
	var cuts []cut
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			sep := j - i
			if closed {
				if n-sep < sep {
					sep = n - sep
				}
			}
			if sep < crossoverMinSep {
				continue
			}
			d := math.Hypot(pts[i].X-pts[j].X, pts[i].Z-pts[j].Z)
			if d > crossoverDist {
				continue
			}
			// Open polylines: skip end↔end lap seams (false X near path tips).
			if !closed {
				guard := crossoverMinSep
				if guard < 8 {
					guard = 8
				}
				if i < guard || j > n-1-guard {
					continue
				}
			}
			dot := tans[i][0]*tans[j][0] + tans[i][1]*tans[j][1]
			dotAbs := math.Abs(dot)
			// Same-direction parallel only — anti-parallel (|dot|~1, signed negative) is a
			// bone pinch / double-strip and must reach the shallow-meet check below.
			if dot >= crossoverShallowDot {
				continue
			}
			// Shallow anti-parallel neck runs stay uncut unless arms nearly meet (bone X).
			if dotAbs >= crossoverAlignDot && d > crossoverShallowDist {
				continue
			}
			mid := RibbonPoint{
				X: (pts[i].X + pts[j].X) * 0.5,
				Y: (pts[i].Y + pts[j].Y) * 0.5,
				Z: (pts[i].Z + pts[j].Z) * 0.5,
			}
			// Oval seam/chord cuts have tiny excursion; figure-8 lobes swing far from mid.
			if !hasLobeExcursion(pts, i, j, mid, closed) {
				continue
			}
			cuts = append(cuts, cut{i, j, mid, d})
		}
	}
	if len(cuts) == 0 {
		return [][]RibbonPoint{pts}, nil
	}
	// Cluster nearby cuts into one junction each — raw pairs explode into tiny arcs.
	type cluster struct {
		mid     RibbonPoint
		i, j    int
		d       float64
		n       int
		sumX, sumY, sumZ float64
	}
	var clusters []cluster
	for _, c := range cuts {
		placed := false
		for k := range clusters {
			cl := &clusters[k]
			if math.Hypot(c.mid.X-cl.mid.X, c.mid.Z-cl.mid.Z) <= junctionSnapMetres {
				cl.sumX += c.mid.X
				cl.sumY += c.mid.Y
				cl.sumZ += c.mid.Z
				cl.n++
				cl.mid = RibbonPoint{X: cl.sumX / float64(cl.n), Y: cl.sumY / float64(cl.n), Z: cl.sumZ / float64(cl.n)}
				if c.d < cl.d {
					cl.d = c.d
					cl.i, cl.j = c.i, c.j
				}
				placed = true
				break
			}
		}
		if !placed {
			clusters = append(clusters, cluster{
				mid: c.mid, i: c.i, j: c.j, d: c.d, n: 1,
				sumX: c.mid.X, sumY: c.mid.Y, sumZ: c.mid.Z,
			})
		}
	}
	// Prefer the tightest real X — many shallow neck hits over-fragment bone/figure-8.
	if len(clusters) > 2 {
		for a := 0; a < len(clusters); a++ {
			for b := a + 1; b < len(clusters); b++ {
				if clusters[b].d < clusters[a].d {
					clusters[a], clusters[b] = clusters[b], clusters[a]
				}
			}
		}
		clusters = clusters[:2]
	}
	cutAt := map[int]RibbonPoint{}
	for _, cl := range clusters {
		junctions = append(junctions, cl.mid)
		cutAt[cl.i] = cl.mid
		cutAt[cl.j] = cl.mid
	}
	var idxs []int
	for i := range cutAt {
		idxs = append(idxs, i)
	}
	for a := 0; a < len(idxs); a++ {
		for b := a + 1; b < len(idxs); b++ {
			if idxs[b] < idxs[a] {
				idxs[a], idxs[b] = idxs[b], idxs[a]
			}
		}
	}
	// Dedupe nearly-identical indices after clustering.
	uniq := idxs[:0]
	for _, ci := range idxs {
		if len(uniq) > 0 && ci-uniq[len(uniq)-1] < graphMinSection/2 {
			// Keep the later index; share the same junction point.
			cutAt[uniq[len(uniq)-1]] = cutAt[ci]
			uniq[len(uniq)-1] = ci
			continue
		}
		uniq = append(uniq, ci)
	}
	idxs = uniq
	start := 0
	for _, ci := range idxs {
		if ci-start >= graphMinSection-1 {
			arc := append([]RibbonPoint(nil), pts[start:ci+1]...)
			arc[0] = cutAtOr(pts[start], cutAt, start)
			arc[len(arc)-1] = cutAt[ci]
			arcs = append(arcs, arc)
		}
		start = ci
	}
	if len(pts)-start >= graphMinSection {
		arc := append([]RibbonPoint(nil), pts[start:]...)
		if j, ok := cutAt[start]; ok {
			arc[0] = j
		}
		arcs = append(arcs, arc)
	}
	if len(arcs) == 0 {
		return [][]RibbonPoint{pts}, junctions
	}
	return arcs, junctions
}

func cutAtOr(fallback RibbonPoint, cutAt map[int]RibbonPoint, i int) RibbonPoint {
	if j, ok := cutAt[i]; ok {
		return j
	}
	return fallback
}

// hasLobeExcursion: true when the path between i and j swings far from the junction
// (real figure-8 lobe), not a short oval seam/chord.
func hasLobeExcursion(pts []RibbonPoint, i, j int, mid RibbonPoint, closed bool) bool {
	fwd, back := lobeExcursions(pts, i, j, mid)
	if closed {
		return fwd >= lobeExcursionMin || back >= lobeExcursionMin
	}
	return fwd >= lobeExcursionMin
}

// hasBothLobeExcursions: true figure-8 / bone X — both arcs swing out AND their
// centroids sit on opposite sides of the meet (not an oval out-and-back strip).
func hasBothLobeExcursions(pts []RibbonPoint, i, j int, mid RibbonPoint) bool {
	fwd, back := lobeExcursions(pts, i, j, mid)
	if fwd < lobeExcursionMin || back < lobeExcursionMin {
		return false
	}
	n := len(pts)
	if i > j {
		i, j = j, i
	}
	c1 := arcCentroid(pts, i, j)
	// Complement arc j→…→i
	var sx, sz float64
	var m int
	for k := j; k < n; k++ {
		sx += pts[k].X
		sz += pts[k].Z
		m++
	}
	for k := 0; k <= i; k++ {
		sx += pts[k].X
		sz += pts[k].Z
		m++
	}
	if m == 0 {
		return false
	}
	c2x, c2z := sx/float64(m), sz/float64(m)
	return math.Hypot(c1.X-c2x, c1.Z-c2z) >= lobeExcursionMin*1.2
}

func arcCentroid(pts []RibbonPoint, from, to int) RibbonPoint {
	if to < from || from < 0 || to >= len(pts) {
		return RibbonPoint{}
	}
	var sx, sy, sz float64
	n := to - from + 1
	for k := from; k <= to; k++ {
		sx += pts[k].X
		sy += pts[k].Y
		sz += pts[k].Z
	}
	return RibbonPoint{X: sx / float64(n), Y: sy / float64(n), Z: sz / float64(n)}
}

func lobeExcursions(pts []RibbonPoint, i, j int, mid RibbonPoint) (fwd, back float64) {
	n := len(pts)
	if n < 8 || i == j {
		return 0, 0
	}
	if i > j {
		i, j = j, i
	}
	maxAlong := func(from, to int) float64 {
		best := 0.0
		for k := from; k <= to; k++ {
			d := math.Hypot(pts[k].X-mid.X, pts[k].Z-mid.Z)
			if d > best {
				best = d
			}
		}
		return best
	}
	fwd = maxAlong(i, j)
	for k := j; k < n; k++ {
		d := math.Hypot(pts[k].X-mid.X, pts[k].Z-mid.Z)
		if d > back {
			back = d
		}
	}
	for k := 0; k <= i; k++ {
		d := math.Hypot(pts[k].X-mid.X, pts[k].Z-mid.Z)
		if d > back {
			back = d
		}
	}
	return fwd, back
}

func arcsFormDistinctLobes(arcs [][]RibbonPoint, spine []RibbonPoint) bool {
	if len(arcs) < 2 {
		return false
	}
	span := pathSpanXZ(spine)
	if span < 40 {
		return false
	}
	type cxy struct{ x, z float64 }
	cents := make([]cxy, 0, len(arcs))
	for _, a := range arcs {
		if len(a) == 0 {
			continue
		}
		sx, sz := 0.0, 0.0
		for _, p := range a {
			sx += p.X
			sz += p.Z
		}
		n := float64(len(a))
		cents = append(cents, cxy{sx / n, sz / n})
	}
	minSep := span * 0.30
	if minSep < lobeExcursionMin {
		minSep = lobeExcursionMin
	}
	for i := 0; i < len(cents); i++ {
		for j := i + 1; j < len(cents); j++ {
			if math.Hypot(cents[i].x-cents[j].x, cents[i].z-cents[j].z) >= minSep {
				return true
			}
		}
	}
	return false
}

func snapArcToJunctions(arc []RibbonPoint, junctions []RibbonPoint) []RibbonPoint {
	if len(arc) < 2 || len(junctions) == 0 {
		return arc
	}
	for _, end := range []int{0, len(arc) - 1} {
		best := junctions[0]
		bestD := math.Hypot(arc[end].X-best.X, arc[end].Z-best.Z)
		for _, j := range junctions[1:] {
			d := math.Hypot(arc[end].X-j.X, arc[end].Z-j.Z)
			if d < bestD {
				bestD = d
				best = j
			}
		}
		if bestD <= junctionSnapMetres*1.5 {
			arc[end] = best
		}
	}
	return arc
}

func polylineTangents(pts []RibbonPoint) [][2]float64 {
	n := len(pts)
	tans := make([][2]float64, n)
	for i := 0; i < n; i++ {
		var a, b RibbonPoint
		if i == 0 {
			a, b = pts[0], pts[minInt(1, n-1)]
		} else if i == n-1 {
			a, b = pts[n-2], pts[n-1]
		} else {
			a, b = pts[i-1], pts[i+1]
		}
		dx, dz := b.X-a.X, b.Z-a.Z
		seg := math.Hypot(dx, dz)
		if seg < 1e-9 {
			tans[i] = [2]float64{1, 0}
			continue
		}
		tans[i] = [2]float64{dx / seg, dz / seg}
	}
	return tans
}

const junctionEdgeMinWeight = 2 // suppress degree noise from single-pass fringe

// extractJunctionKeys: cells with undirected degree ≥ 3 (confident edges only).
func extractJunctionKeys(adj map[cellKey][]gEdge) []cellKey {
	nbrs := map[cellKey]map[cellKey]bool{}
	ensure := func(k cellKey) {
		if nbrs[k] == nil {
			nbrs[k] = map[cellKey]bool{}
		}
	}
	for from, edges := range adj {
		ensure(from)
		for _, e := range edges {
			if e.Weight < junctionEdgeMinWeight {
				continue
			}
			ensure(e.To)
			nbrs[from][e.To] = true
			nbrs[e.To][from] = true
		}
	}
	var out []cellKey
	for k, ns := range nbrs {
		if len(ns) >= junctionDegMin {
			out = append(out, k)
		}
	}
	// Stable order.
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if cellKeyLess(out[j], out[i]) {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

// walkSectionsBetweenJunctions: proper section-edge walks (junction → junction).
func walkSectionsBetweenJunctions(
	nodes map[cellKey]*gNode,
	adj map[cellKey][]gEdge,
	junctions []cellKey,
) [][]RibbonPoint {
	if len(junctions) == 0 {
		return nil
	}
	isJ := map[cellKey]bool{}
	for _, k := range junctions {
		isJ[k] = true
	}
	used := map[[2]cellKey]bool{}
	var out [][]RibbonPoint
	for _, start := range junctions {
		for _, e := range adj[start] {
			ek := [2]cellKey{start, e.To}
			if used[ek] || e.Weight < junctionEdgeMinWeight {
				continue
			}
			path := []cellKey{start, e.To}
			used[ek] = true
			cur := e.To
			for step := 0; step < graphMaxWalk; step++ {
				if isJ[cur] && len(path) > 2 {
					break
				}
				bestTo := cellKey{}
				bestW := 0
				found := false
				for _, ne := range adj[cur] {
					ue := [2]cellKey{cur, ne.To}
					if used[ue] || ne.Weight < 1 {
						continue
					}
					if ne.To == path[len(path)-2] {
						continue // no immediate reverse
					}
					// Prefer reinforced transitions (junction confidence).
					if !found || ne.Weight > bestW || (ne.Weight == bestW && cellKeyLess(ne.To, bestTo)) {
						bestW = ne.Weight
						bestTo = ne.To
						found = true
					}
				}
				if !found {
					break
				}
				used[[2]cellKey{cur, bestTo}] = true
				path = append(path, bestTo)
				cur = bestTo
				if isJ[cur] {
					break
				}
			}
			if len(path) < graphMinSection {
				continue
			}
			pts := make([]RibbonPoint, 0, len(path))
			for _, k := range path {
				if n := nodes[k]; n != nil {
					pts = append(pts, RibbonPoint{X: n.X, Y: n.Y, Z: n.Z})
				}
			}
			if len(pts) >= graphMinSection {
				out = append(out, pts)
			}
		}
	}
	return out
}
