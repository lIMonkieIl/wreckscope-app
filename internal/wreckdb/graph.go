package wreckdb

import "math"

const (
	graphCellSize   = 6.0
	graphMinEdge    = 1
	graphMaxWalk    = 800
	graphMinSection = 8
)

type gNode struct {
	X, Y, Z float64
	Hits    int
}

type gEdge struct {
	To     cellKey
	Weight int
}

// Section is one traversable piece of track (graph edge-chain geometry).
type Section struct {
	Points []RibbonPoint
	Closed bool
	Hits   int
	Width  float64
}

func graphKey(x, z float64) cellKey {
	return cellKey{
		CX: int(math.Floor(x / graphCellSize)),
		CZ: int(math.Floor(z / graphCellSize)),
	}
}

// buildSectionsFromJourneys: occupancy corridor → centreline + envelope width.
// Proper usable road from journey evidence (any track journeys cover).
func buildSectionsFromJourneys(journeys []*Journey, sessions int) []Section {
	return corridorRoad(journeys, sessions)
}

func pickWalkStart(remain map[cellKey]map[cellKey]int, nodes map[cellKey]*gNode) (cellKey, bool) {
	// Prefer a node with exactly one remaining out-edge (endpoint); else heaviest node.
	var best cellKey
	bestScore := -1
	foundEnd := false
	have := false
	for k, outs := range remain {
		if len(outs) == 0 {
			continue
		}
		if len(outs) == 1 {
			if !foundEnd || cellKeyLess(k, best) {
				best = k
				foundEnd = true
				have = true
			}
			continue
		}
		if foundEnd {
			continue
		}
		score := 0
		if n := nodes[k]; n != nil {
			score = n.Hits
		}
		for _, w := range outs {
			score += w
		}
		if !have || score > bestScore || (score == bestScore && cellKeyLess(k, best)) {
			bestScore = score
			best = k
			have = true
		}
	}
	if foundEnd {
		return best, true
	}
	if !have {
		return cellKey{}, false
	}
	return best, true
}

func walkSection(
	remain map[cellKey]map[cellKey]int,
	nodes map[cellKey]*gNode,
	start cellKey,
) (pts []RibbonPoint, closed bool, hits int) {
	cur := start
	visitedEdge := map[[2]cellKey]bool{}
	if n := nodes[start]; n != nil {
		pts = append(pts, RibbonPoint{X: n.X, Y: n.Y, Z: n.Z})
		hits += n.Hits
	}
	for step := 0; step < graphMaxWalk; step++ {
		outs := remain[cur]
		bestTo := cellKey{}
		bestW := 0
		found := false
		for to, w := range outs {
			if w < 1 {
				continue
			}
			ek := [2]cellKey{cur, to}
			if visitedEdge[ek] {
				continue
			}
			if !found || w > bestW || (w == bestW && cellKeyLess(to, bestTo)) {
				bestW = w
				bestTo = to
				found = true
			}
		}
		if !found {
			break
		}
		visitedEdge[[2]cellKey{cur, bestTo}] = true
		outs[bestTo]--
		if outs[bestTo] <= 0 {
			delete(outs, bestTo)
		}
		if len(outs) == 0 {
			delete(remain, cur)
		}
		n := nodes[bestTo]
		if n != nil {
			pts = append(pts, RibbonPoint{X: n.X, Y: n.Y, Z: n.Z})
			hits += n.Hits
		}
		cur = bestTo
		if cur == start && len(pts) >= graphMinSection {
			closed = true
			break
		}
	}
	// Soft close if ends near and path is long (oval).
	if !closed && len(pts) >= 24 {
		d := math.Hypot(pts[0].X-pts[len(pts)-1].X, pts[0].Z-pts[len(pts)-1].Z)
		if d <= graphCellSize*2.5 {
			closed = true
			pts[len(pts)-1] = pts[0]
		}
	}
	return pts, closed, hits
}

func mergeTinySections(in []Section) []Section {
	if len(in) <= 1 {
		return in
	}
	out := make([]Section, 0, len(in))
	for _, s := range in {
		if polylineLength(s.Points) < graphCellSize*6 && len(out) > 0 {
			continue // drop crumbs; keep substantial sections
		}
		out = append(out, s)
	}
	if len(out) == 0 {
		return in
	}
	return out
}

// Section seeding as synthetic journeys was removed — it restacked overlapping ribbons on reload.
// Progressive continuity comes from persisted journeys + section display fallback only.
