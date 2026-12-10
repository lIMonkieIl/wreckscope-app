package wreckdb

import "math"

const (
	trailCellSize   = 5.0
	maxTrailCells   = 6000
	trailEdgeMin    = 2 // consensus: at least 2 passes (or reinforced)
	clusterSepWorld = 16.0
	detourRatio     = 1.18 // trail longer than chord × this → prefer trail
	maxDetourSteps  = 48
)

type cellKey struct {
	CX, CZ int
}

type trailCell struct {
	X, Y, Z  float64
	Hits     int
	ProgSum  float64
	ProgN    int
	LastHit  int64
}

type edgeKey struct {
	From, To cellKey
}

func cellKeyOf(x, z float64) cellKey {
	return cellKey{
		CX: int(math.Floor(x / trailCellSize)),
		CZ: int(math.Floor(z / trailCellSize)),
	}
}

func (c cellKey) center() (float64, float64) {
	return (float64(c.CX)+0.5)*trailCellSize, (float64(c.CZ)+0.5)*trailCellSize
}

func reinforceTrail(
	cells map[cellKey]*trailCell,
	edges map[edgeKey]int,
	prev *[2]float64,
	x, y, z, progress float64,
	hasProg bool,
	nowUnix int64,
) (changed bool) {
	if cells == nil {
		return false
	}
	k := cellKeyOf(x, z)
	tc := cells[k]
	if tc == nil {
		if len(cells) >= maxTrailCells {
			return false
		}
		tc = &trailCell{X: x, Y: y, Z: z, Hits: 1, LastHit: nowUnix}
		if hasProg {
			tc.ProgSum = progress
			tc.ProgN = 1
		}
		cells[k] = tc
		changed = true
	} else {
		w := float64(tc.Hits)
		tc.X = (tc.X*w + x) / (w + 1)
		tc.Y = (tc.Y*w + y) / (w + 1)
		tc.Z = (tc.Z*w + z) / (w + 1)
		tc.Hits++
		tc.LastHit = nowUnix
		if hasProg {
			tc.ProgSum += progress
			tc.ProgN++
		}
		// Only signal rebuild periodically via hits milestones so UI doesn't thrash.
		if tc.Hits <= 3 || tc.Hits%8 == 0 {
			changed = true
		}
	}
	if prev == nil || edges == nil {
		return changed
	}
	pk := cellKeyOf(prev[0], prev[1])
	if pk == k {
		return changed
	}
	ek := edgeKey{From: pk, To: k}
	edges[ek]++
	if edges[ek] <= 3 || edges[ek]%6 == 0 {
		changed = true
	}
	return changed
}

func meanProg(tc *trailCell) (float64, bool) {
	if tc == nil || tc.ProgN < 1 {
		return 0, false
	}
	return tc.ProgSum / float64(tc.ProgN), true
}

// trailDetour finds a consensus trail path from a→b when cars drive a loop/ear
// instead of the progress-chord. Returns nil if no useful detour.
func trailDetour(
	cells map[cellKey]*trailCell,
	edges map[edgeKey]int,
	a, b RibbonPoint,
) []RibbonPoint {
	if len(cells) < 4 || len(edges) < 3 {
		return nil
	}
	start, goal := cellKeyOf(a.X, a.Z), cellKeyOf(b.X, b.Z)
	if start == goal {
		return nil
	}
	chord := math.Hypot(b.X-a.X, b.Z-a.Z)
	if chord < stallPathStep*2 {
		return nil
	}

	// Greedy walk: from current, pick strongest outgoing edge that reduces
	// distance-to-goal while preferring high-hit cells (pack consensus).
	type step struct {
		k    cellKey
		via  []cellKey
		cost float64
	}
	bestVia := []cellKey(nil)
	bestLen := 0.0
	queue := []step{{k: start, via: []cellKey{start}, cost: 0}}
	seen := map[cellKey]float64{start: 0}

	for len(queue) > 0 && len(queue) < 400 {
		cur := queue[0]
		queue = queue[1:]
		if len(cur.via) > maxDetourSteps {
			continue
		}
		if cur.k == goal && len(cur.via) >= 3 {
			// Path length in world approx
			plen := 0.0
			for i := 1; i < len(cur.via); i++ {
				x0, z0 := cur.via[i-1].center()
				x1, z1 := cur.via[i].center()
				plen += math.Hypot(x1-x0, z1-z0)
			}
			if plen > chord*detourRatio && (bestVia == nil || plen < bestLen*1.05 && len(cur.via) >= len(bestVia)) {
				// Prefer longer detour that still reaches goal (loop), but not absurd.
				if plen < chord*6 {
					bestVia = append([]cellKey(nil), cur.via...)
					bestLen = plen
				}
			}
			continue
		}
		// Explore neighbours by edge strength.
		type cand struct {
			to   cellKey
			hits int
		}
		var cands []cand
		for e, hits := range edges {
			if e.From != cur.k || hits < trailEdgeMin {
				continue
			}
			if cells[e.To] == nil || cells[e.To].Hits < 1 {
				continue
			}
			cands = append(cands, cand{to: e.To, hits: hits})
		}
		// Strongest first.
		for i := 1; i < len(cands); i++ {
			for j := i; j > 0 && cands[j].hits > cands[j-1].hits; j-- {
				cands[j], cands[j-1] = cands[j-1], cands[j]
			}
		}
		gx, gz := goal.center()
		limit := 6
		if limit > len(cands) {
			limit = len(cands)
		}
		for _, c := range cands[:limit] {
			cx, cz := c.to.center()
			distG := math.Hypot(cx-gx, cz-gz)
			prevX, prevZ := cur.k.center()
			stepLen := math.Hypot(cx-prevX, cz-prevZ)
			cost := cur.cost + stepLen + distG*0.15 - float64(c.hits)*0.5
			if prev, ok := seen[c.to]; ok && prev <= cost {
				continue
			}
			// Avoid immediate revisit.
			revisit := false
			for _, v := range cur.via {
				if v == c.to {
					revisit = true
					break
				}
			}
			if revisit && c.to != goal {
				continue
			}
			seen[c.to] = cost
			via := append(append([]cellKey{}, cur.via...), c.to)
			queue = append(queue, step{k: c.to, via: via, cost: cost})
		}
	}

	if bestVia == nil {
		// Fallback: DFS-ish longest high-hit walk that gets within reach of goal.
		return trailGreedyArc(cells, edges, start, goal, chord)
	}
	out := make([]RibbonPoint, 0, len(bestVia))
	for _, k := range bestVia {
		tc := cells[k]
		if tc == nil {
			x, z := k.center()
			out = append(out, RibbonPoint{X: x, Z: z})
			continue
		}
		out = append(out, RibbonPoint{X: tc.X, Y: tc.Y, Z: tc.Z})
	}
	return out
}

func trailGreedyArc(
	cells map[cellKey]*trailCell,
	edges map[edgeKey]int,
	start, goal cellKey,
	chord float64,
) []RibbonPoint {
	cur := start
	via := []cellKey{start}
	used := map[cellKey]bool{start: true}
	gx, gz := goal.center()
	for step := 0; step < maxDetourSteps; step++ {
		var best cellKey
		bestScore := -1e18
		found := false
		for e, hits := range edges {
			if e.From != cur || hits < trailEdgeMin || used[e.To] {
				continue
			}
			tc := cells[e.To]
			if tc == nil {
				continue
			}
			cx, cz := tc.X, tc.Z
			// Favour continuing the arc (high hits) even if briefly away from goal.
			away := math.Hypot(cx-gx, cz-gz)
			score := float64(hits)*3 + float64(tc.Hits) - away*0.05
			if score > bestScore {
				bestScore = score
				best = e.To
				found = true
			}
		}
		if !found {
			break
		}
		via = append(via, best)
		used[best] = true
		cur = best
		if cur == goal {
			break
		}
	}
	if len(via) < 4 {
		return nil
	}
	plen := 0.0
	for i := 1; i < len(via); i++ {
		x0, z0 := via[i-1].center()
		x1, z1 := via[i].center()
		plen += math.Hypot(x1-x0, z1-z0)
	}
	if plen < chord*detourRatio {
		return nil
	}
	out := make([]RibbonPoint, 0, len(via))
	for _, k := range via {
		tc := cells[k]
		if tc == nil {
			continue
		}
		out = append(out, RibbonPoint{X: tc.X, Y: tc.Y, Z: tc.Z})
	}
	if len(out) < 3 {
		return nil
	}
	return out
}

// spliceTrailDetours replaces long progress-chords with pack trail loops/ears.
func spliceTrailDetours(
	pts []RibbonPoint,
	cells map[cellKey]*trailCell,
	edges map[edgeKey]int,
) []RibbonPoint {
	if len(pts) < 2 || len(cells) == 0 {
		return pts
	}
	out := make([]RibbonPoint, 0, len(pts)*2)
	out = append(out, pts[0])
	for i := 0; i < len(pts)-1; i++ {
		a, b := pts[i], pts[i+1]
		chord := math.Hypot(b.X-a.X, b.Z-a.Z)
		if chord >= stallPathStep*3 {
			if det := trailDetour(cells, edges, a, b); len(det) >= 3 {
				// Skip detour endpoints (a/b duplicates); keep interior.
				for j := 1; j < len(det)-1; j++ {
					out = append(out, det[j])
				}
			}
		}
		out = append(out, b)
	}
	return out
}

// orderClusters picks the spatial cluster nearest to prev so crossovers don't average.
func orderClusters(prev RibbonPoint, hasPrev bool, clusters [][]RibbonPoint) []RibbonPoint {
	if len(clusters) == 0 {
		return nil
	}
	if len(clusters) == 1 {
		return clusters[0]
	}
	remaining := append([][]RibbonPoint(nil), clusters...)
	var out []RibbonPoint
	cur := prev
	usePrev := hasPrev
	for len(remaining) > 0 {
		bestI := 0
		bestD := math.MaxFloat64
		for i, cl := range remaining {
			if len(cl) == 0 {
				continue
			}
			d := 0.0
			if usePrev {
				d = math.Hypot(cl[0].X-cur.X, cl[0].Z-cur.Z)
			}
			if d < bestD {
				bestD = d
				bestI = i
			}
		}
		cl := remaining[bestI]
		out = append(out, cl...)
		cur = cl[len(cl)-1]
		usePrev = true
		remaining = append(remaining[:bestI], remaining[bestI+1:]...)
	}
	return out
}

// splitPathClusters splits a stall path into spatial clusters when progress overlaps
// (same bin, disconnected geometry — crossover / double-visit / smashy ear).
func splitPathClusters(path []RibbonPoint) [][]RibbonPoint {
	if len(path) < 2 {
		if len(path) == 1 {
			return [][]RibbonPoint{path}
		}
		return nil
	}
	var clusters [][]RibbonPoint
	cur := []RibbonPoint{path[0]}
	for i := 1; i < len(path); i++ {
		prev := cur[len(cur)-1]
		p := path[i]
		gap := math.Hypot(p.X-prev.X, p.Z-prev.Z)
		if gap > clusterSepWorld {
			if len(cur) >= 1 {
				clusters = append(clusters, cur)
			}
			cur = []RibbonPoint{p}
			continue
		}
		cur = append(cur, p)
	}
	if len(cur) >= 1 {
		clusters = append(clusters, cur)
	}
	return clusters
}
