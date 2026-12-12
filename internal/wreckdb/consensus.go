package wreckdb

import "math"

const (
	consensusBins        = 144 // denser — match trail polyline quality (203148)
	consensusMinJourneys = 1
	minLateralWidth      = 3.5
	maxLateralWidth      = 12.0 // trail-pack hug — was 16–28 bloating
	parallelHausdorff    = 26.0 // leftover sections closer than this collapse into main
	parallelCollapseDist = 16.0 // self-overlap corridor merge (anti/parallel)
	parallelMinSepPts    = 10   // don't merge local bends; only distant revisits
	parallelAlignDot     = 0.55 // |tangent·tangent|; low keeps figure-8 crossovers
	elevSepMetres        = 3.8  // |ΔY| above this → other elev layer (Phase C: catch more over/under)
	junctionSnapMetres   = 16.0 // end↔end and T-junction snap
	corridorAbsorbDist   = 32.0 // mean-nearest under this → never emit second ribbon (kills multi-strip)
	gapFillDist          = 12.0 // journey samples farther from spine get spliced in
	gapFillMax           = 45.0 // ignore teleport junk beyond this
)

// consensusRoad is the learn emit entry — occupancy corridor road.
// Graph-spine helpers remain for tests / absorb utilities; they are not the draw path.
func consensusRoad(journeys []*Journey, sessions int) []Section {
	return corridorRoad(journeys, sessions)
}

// blendSectionsProgressive softly pulls new consensus toward prior-race ribbons where they
// already agree on asphalt. Makes session 2+ look cleaner without inventing geometry.
func blendSectionsProgressive(prev, next []Section, sessions int) []Section {
	if len(prev) == 0 || len(next) == 0 || sessions < 2 {
		return next
	}
	w := 0.20
	if sessions >= 5 {
		w = 0.34
	} else if sessions >= 3 {
		w = 0.28
	} else if sessions >= 2 {
		w = 0.22
	}
	out := make([]Section, len(next))
	copy(out, next)
	for i := range out {
		bestPrev := -1
		bestD := math.MaxFloat64
		for j := range prev {
			if elevLayerDistinct(out[i].Points, prev[j].Points) {
				continue
			}
			d := meanNearestDist(out[i].Points, prev[j].Points)
			if d < bestD {
				bestD = d
				bestPrev = j
			}
		}
		if bestPrev < 0 || bestD > corridorAbsorbDist*0.85 {
			continue
		}
		out[i].Points = softPullPolyline(out[i].Points, prev[bestPrev].Points, w)
		if prev[bestPrev].Hits > out[i].Hits {
			out[i].Hits = (out[i].Hits + prev[bestPrev].Hits) / 2
		}
		// Promote toward denser asphalt measure; soft-unlock fence-fat prev width.
		nw, pw := out[i].Width, prev[bestPrev].Width
		if nw <= 0 {
			nw = pw
		}
		if nw >= pw {
			out[i].Width = nw
		} else if pw > 0 {
			shrink := 0.18
			if sessions >= 5 {
				shrink = 0.30
			} else if sessions >= 3 {
				shrink = 0.24
			}
			out[i].Width = pw - (pw-nw)*shrink
		}
	}
	return out
}

func softPullPolyline(cur, toward []RibbonPoint, w float64) []RibbonPoint {
	if len(cur) < 2 || len(toward) < 2 || w <= 0 {
		return cur
	}
	if w > 0.4 {
		w = 0.4
	}
	out := make([]RibbonPoint, len(cur))
	for i, p := range cur {
		np, d := nearestPriorOnSegment(toward, p.X, p.Z)
		if d > priorActivateR*1.2 {
			out[i] = p
			continue
		}
		bw := w * (1 - d/(priorActivateR*1.2))
		if bw < 0.04 {
			bw = 0.04
		}
		out[i] = RibbonPoint{
			X: p.X*(1-bw) + np.X*bw,
			Y: p.Y*(1-bw) + np.Y*bw,
			Z: p.Z*(1-bw) + np.Z*bw,
		}
	}
	return softSmoothOpen(out, 1)
}

// dedupeOverlappingSections keeps the highest-hit section when corridors overlap (same asphalt).
func dedupeOverlappingSections(secs []Section) []Section {
	if len(secs) <= 1 {
		return secs
	}
	out := make([]Section, 0, len(secs))
	for _, s := range secs {
		dup := false
		for i := range out {
			if sectionOverlapsCorridor(out[i].Points, s.Points) && !elevLayerDistinct(out[i].Points, s.Points) {
				if s.Hits > out[i].Hits {
					out[i] = s
				}
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, s)
		}
	}
	return out
}

func consensusOneLayer(usable []*Journey, sessions int) []Section {
	nodes, adj := journeyEdgeGraph(usable)
	if len(nodes) < graphMinSection {
		return nil
	}
	spine := extractMainSpine(nodes, adj)
	if len(spine) < graphMinSection {
		return nil
	}
	// Prefer dense journey polylines (same samples that draw trails) when they
	// already cover the spine corridor — trail quality over coarse cell walk.
	spine = preferTrailQualitySpine(spine, usable)
	spine = collapseAntiParallelCorridors(spine, parallelCollapseDist)
	spine = collapseNeckCorridor(spine, neckMergeDist)
	// Absorb / gap-fill once the spine is established (avoid wiping short grow tips).
	if len(spine) >= 24 {
		spine = absorbNearWalks(nodes, adj, spine)
		spine = fillSpineGaps(spine, usable)
		spine = collapseAntiParallelCorridors(spine, parallelCollapseDist)
		spine = collapseNeckCorridor(spine, neckMergeDist)
	}

	// Primary geometry always from the main spine (neck + crossover materialize).
	// Junction walks only add true branch corridors that don't sit on that asphalt —
	// preferring walks first fractured ovals into multi-strip junk (degree noise).
	center, width, closed, hits := refineConsensus(spine, usable, sessions)
	if len(center) < 3 {
		return nil
	}
	out := materializeSectionsFromSpine(center, width, hits, closed)
	if len(out) == 0 {
		return nil
	}

	appendIfFar := func(path []RibbonPoint) {
		path = collapseAntiParallelCorridors(path, parallelCollapseDist)
		path = collapseNeckCorridor(path, neckMergeDist)
		c, w, cl, h := refineConsensus(path, usable, sessions)
		if len(c) < graphMinSection {
			return
		}
		for _, sec := range materializeSectionsFromSpine(c, w, h, cl) {
			overlap := false
			for _, m := range out {
				// Closed main corridors absorb partial arcs that still sit on the same ring.
				near := meanNearestDist(m.Points, sec.Points) < corridorAbsorbDist
				partial := m.Closed && meanNearestDist(sec.Points, m.Points) < corridorAbsorbDist*0.75
				if sectionOverlapsCorridor(m.Points, sec.Points) || near || partial {
					overlap = true
					break
				}
			}
			if !overlap {
				out = append(out, sec)
			}
		}
	}

	jKeys := extractJunctionKeys(adj)
	if len(jKeys) >= 2 {
		for _, path := range walkSectionsBetweenJunctions(nodes, adj, jKeys) {
			appendIfFar(path)
		}
	}

	mainPts := out[0].Points
	for _, path := range extractLeftoverFar(nodes, adj, mainPts) {
		appendIfFar(path)
	}
	return out
}

// partitionElevBands splits journeys by median Y when an overpass-sized gap exists.
func partitionElevBands(journeys []*Journey) (ground, elevated []*Journey) {
	if len(journeys) < 2 {
		return journeys, nil
	}
	ys := make([]float64, 0, len(journeys))
	type tagged struct {
		j *Journey
		y float64
	}
	all := make([]tagged, 0, len(journeys))
	for _, j := range journeys {
		y := journeyMedianY(j)
		all = append(all, tagged{j, y})
		ys = append(ys, y)
	}
	med := medianFloat(ys)
	for _, t := range all {
		if t.y >= med+elevSepMetres*0.5 {
			elevated = append(elevated, t.j)
		} else {
			ground = append(ground, t.j)
		}
	}
	if len(elevated) == 0 || len(ground) == 0 {
		return journeys, nil
	}
	// Require a real elev gap between band medians.
	if math.Abs(journeySetMedianY(ground)-journeySetMedianY(elevated)) < elevSepMetres {
		return journeys, nil
	}
	return ground, elevated
}

func journeyMedianY(j *Journey) float64 {
	if j == nil || len(j.Samples) == 0 {
		return 0
	}
	ys := make([]float64, 0, len(j.Samples))
	for _, s := range j.Samples {
		ys = append(ys, s.Y)
	}
	return medianFloat(ys)
}

func journeySetMedianY(js []*Journey) float64 {
	ys := make([]float64, 0, len(js))
	for _, j := range js {
		ys = append(ys, journeyMedianY(j))
	}
	return medianFloat(ys)
}

func sectionOverlapsCorridor(main, other []RibbonPoint) bool {
	if hausdorffApprox(main, other) < parallelHausdorff {
		return true
	}
	// Same asphalt only when EACH path is mostly covered by the other.
	// Mean-nearest alone killed complementary bone-lobe spines that share a neck
	// (hausdorff ~70m, mean ~20m) and left half the trail pack uncovered.
	return sectionMostlyCoveredBy(main, other, corridorAbsorbDist*0.5) &&
		sectionMostlyCoveredBy(other, main, corridorAbsorbDist*0.5)
}

func sectionMostlyCoveredBy(main, other []RibbonPoint, dist float64) bool {
	if len(other) == 0 {
		return true
	}
	if len(main) < 2 {
		return false
	}
	near := 0
	for _, p := range other {
		if nearestPriorDist(main, p.X, p.Z) <= dist {
			near++
		}
	}
	return float64(near)/float64(len(other)) >= 0.72
}

func elevLayerDistinct(main, other []RibbonPoint) bool {
	if len(main) == 0 || len(other) == 0 {
		return false
	}
	my := medianPolylineY(main)
	oy := medianPolylineY(other)
	return math.Abs(my-oy) >= elevSepMetres
}

func medianPolylineY(pts []RibbonPoint) float64 {
	ys := make([]float64, 0, len(pts))
	for _, p := range pts {
		ys = append(ys, p.Y)
	}
	return medianFloat(ys)
}

// unionSectionJunctions: end↔end snap + T-junction (open end → nearest point on other section).
func unionSectionJunctions(secs []Section, dist float64) []Section {
	if len(secs) == 0 || dist < 1 {
		return secs
	}
	// End ↔ end for open sections.
	type endRef struct{ si, pi int }
	var ends []endRef
	for i, s := range secs {
		if len(s.Points) < 2 || s.Closed {
			continue
		}
		ends = append(ends, endRef{i, 0}, endRef{i, len(s.Points) - 1})
	}
	for a := 0; a < len(ends); a++ {
		for b := a + 1; b < len(ends); b++ {
			ea, eb := ends[a], ends[b]
			if ea.si == eb.si {
				continue
			}
			if elevLayerDistinct(secs[ea.si].Points, secs[eb.si].Points) {
				continue
			}
			pa := secs[ea.si].Points[ea.pi]
			pb := secs[eb.si].Points[eb.pi]
			if math.Hypot(pa.X-pb.X, pa.Z-pb.Z) > dist {
				continue
			}
			// XZ midpoint only — never average Y across bands / keep each end's elev.
			mx := (pa.X + pb.X) * 0.5
			mz := (pa.Z + pb.Z) * 0.5
			secs[ea.si].Points[ea.pi] = RibbonPoint{X: mx, Y: pa.Y, Z: mz}
			secs[eb.si].Points[eb.pi] = RibbonPoint{X: mx, Y: pb.Y, Z: mz}
		}
	}
	// T-junction: open end near another section's body → snap onto that body.
	for i := range secs {
		if secs[i].Closed || len(secs[i].Points) < 2 {
			continue
		}
		for _, pi := range []int{0, len(secs[i].Points) - 1} {
			p := secs[i].Points[pi]
			bestD := dist
			best := RibbonPoint{}
			found := false
			for j := range secs {
				if i == j || len(secs[j].Points) < 2 {
					continue
				}
				if elevLayerDistinct(secs[i].Points, secs[j].Points) {
					continue
				}
				q, d := nearestPointOnPolyline(secs[j].Points, p.X, p.Z)
				if d < bestD {
					bestD = d
					best = q
					found = true
				}
			}
			if found {
				// Snap XZ only — preserve elev band Y.
				best.Y = p.Y
				secs[i].Points[pi] = best
				blend := 4
				if pi == 0 {
					for k := 1; k <= blend && k < len(secs[i].Points)-1; k++ {
						t := float64(k) / float64(blend+1)
						secs[i].Points[k] = RibbonPoint{
							X: best.X*(1-t) + secs[i].Points[k].X*t,
							Y: secs[i].Points[k].Y,
							Z: best.Z*(1-t) + secs[i].Points[k].Z*t,
						}
					}
				} else {
					n := len(secs[i].Points)
					for k := 1; k <= blend && k < n-1; k++ {
						idx := n - 1 - k
						t := float64(k) / float64(blend+1)
						secs[i].Points[idx] = RibbonPoint{
							X: best.X*(1-t) + secs[i].Points[idx].X*t,
							Y: secs[i].Points[idx].Y,
							Z: best.Z*(1-t) + secs[i].Points[idx].Z*t,
						}
					}
				}
			}
		}
	}
	return secs
}

func lerpRibbon(a, b RibbonPoint, t float64) RibbonPoint {
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	return RibbonPoint{
		X: a.X*(1-t) + b.X*t,
		Y: a.Y*(1-t) + b.Y*t,
		Z: a.Z*(1-t) + b.Z*t,
	}
}

func nearestPointOnPolyline(pts []RibbonPoint, x, z float64) (RibbonPoint, float64) {
	if len(pts) == 0 {
		return RibbonPoint{}, math.MaxFloat64
	}
	best := pts[0]
	bestD := math.Hypot(pts[0].X-x, pts[0].Z-z)
	for i := 0; i < len(pts)-1; i++ {
		a, b := pts[i], pts[i+1]
		dx, dz := b.X-a.X, b.Z-a.Z
		len2 := dx*dx + dz*dz
		t := 0.0
		if len2 > 1e-9 {
			t = ((x-a.X)*dx + (z-a.Z)*dz) / len2
			if t < 0 {
				t = 0
			} else if t > 1 {
				t = 1
			}
		}
		px, pz := a.X+t*dx, a.Z+t*dz
		d := math.Hypot(x-px, z-pz)
		if d < bestD {
			bestD = d
			best = RibbonPoint{X: px, Y: a.Y*(1-t) + b.Y*t, Z: pz}
		}
	}
	return best, bestD
}

// absorbNearWalks folds leftover graph walks that hug the main spine into it (no second strip).
func absorbNearWalks(nodes map[cellKey]*gNode, adj map[cellKey][]gEdge, spine []RibbonPoint) []RibbonPoint {
	if len(spine) < graphMinSection {
		return spine
	}
	// Tight cover so near-parallel walks still appear as candidates to fold in.
	extra := extractLeftoverCandidates(nodes, adj, spine, 1, false)
	out := append([]RibbonPoint(nil), spine...)
	for _, path := range extra {
		if len(path) < graphMinSection {
			continue
		}
		if meanNearestDist(spine, path) > corridorAbsorbDist {
			continue // true alternate route — leave for leftover emit
		}
		for _, p := range path {
			if nearestPriorDist(out, p.X, p.Z) > gapFillDist*0.6 {
				out = insertPointNearSpine(out, p)
			}
		}
	}
	if len(out) < graphMinSection {
		return spine
	}
	return softSmoothOpen(out, 1)
}

// fillSpineGaps splices journey samples that lie off the spine but on-track into the centreline.
func fillSpineGaps(spine []RibbonPoint, journeys []*Journey) []RibbonPoint {
	if len(spine) < graphMinSection {
		return spine
	}
	out := append([]RibbonPoint(nil), spine...)
	added := 0
	for _, j := range journeys {
		if j == nil {
			continue
		}
		pts := decimateJourneySamples(j.Samples, journeyMinStep)
		for _, s := range pts {
			d := nearestPriorDist(out, s.X, s.Z)
			if d <= gapFillDist || d > gapFillMax {
				continue
			}
			out = insertPointNearSpine(out, RibbonPoint{X: s.X, Y: s.Y, Z: s.Z})
			added++
			if added > 80 {
				break
			}
		}
		if added > 80 {
			break
		}
	}
	if added == 0 {
		return spine
	}
	return softSmoothOpen(decimateRibbon(out, 3.5), 2)
}

func insertPointNearSpine(spine []RibbonPoint, p RibbonPoint) []RibbonPoint {
	if len(spine) < 2 {
		return append(spine, p)
	}
	bestI := 0
	bestD := math.MaxFloat64
	for i := 0; i < len(spine)-1; i++ {
		a, b := spine[i], spine[i+1]
		dx, dz := b.X-a.X, b.Z-a.Z
		len2 := dx*dx + dz*dz
		t := 0.0
		if len2 > 1e-9 {
			t = ((p.X-a.X)*dx + (p.Z-a.Z)*dz) / len2
			if t < 0 {
				t = 0
			} else if t > 1 {
				t = 1
			}
		}
		px, pz := a.X+t*dx, a.Z+t*dz
		d := math.Hypot(p.X-px, p.Z-pz)
		if d < bestD {
			bestD = d
			bestI = i
		}
	}
	// Insert after bestI so the gap arc is represented.
	out := make([]RibbonPoint, 0, len(spine)+1)
	out = append(out, spine[:bestI+1]...)
	out = append(out, p)
	out = append(out, spine[bestI+1:]...)
	return out
}

// polishSection: second-pass parallel collapse + junction soften + finish.
// Does not shrink envelope width below corridor cover needs (clamped only to max).
func polishSection(s Section) Section {
	if len(s.Points) < 3 {
		return s
	}
	pts := s.Points
	// Wide anti-parallel collapse eats figure-8 opposite straights (2129).
	// Keep only tight same-asphalt merge; skip entirely on self-crossing spines.
	if !corridorHasCrossover(pts) {
		pts = collapseAntiParallelCorridors(pts, corridorCollapseDist)
	}
	pts = softenSharpCorners(pts, s.Closed)
	pts = finishCenterline(pts, s.Closed)
	if s.Width > maxLateralWidth {
		s.Width = maxLateralWidth
	}
	if s.Width > 0 && s.Width < minLateralWidth {
		s.Width = minLateralWidth
	}
	s.Points = pts
	return s
}

// collapseAntiParallelCorridors merges later path samples that revisit an earlier
// corridor with parallel or anti-parallel tangents into one median line.
// Near-perpendicular revisits (figure-8 crossover) are kept.
func collapseAntiParallelCorridors(pts []RibbonPoint, maxDist float64) []RibbonPoint {
	if len(pts) < 16 || maxDist < 1 {
		return pts
	}
	pts = resamplePolyline(append([]RibbonPoint(nil), pts...), minInt(len(pts), 120))
	orig := append([]RibbonPoint(nil), pts...)
	n := len(pts)
	tans := make([][2]float64, n)
	for i := 0; i < n; i++ {
		var a, b RibbonPoint
		if i == 0 {
			a, b = pts[0], pts[1]
		} else if i == n-1 {
			a, b = pts[n-2], pts[n-1]
		} else {
			a, b = pts[i-1], pts[i+1]
		}
		dx, dz := b.X-a.X, b.Z-a.Z
		segLen := math.Hypot(dx, dz)
		if segLen < 1e-9 {
			tans[i] = [2]float64{1, 0}
			continue
		}
		tans[i] = [2]float64{dx / segLen, dz / segLen}
	}
	drop := make([]bool, n)
	minSep := parallelMinSepPts
	if minSep < 6 {
		minSep = 6
	}
	for i := 0; i < n; i++ {
		if drop[i] {
			continue
		}
		for j := i + minSep; j < n; j++ {
			if drop[j] {
				continue
			}
			d := math.Hypot(pts[i].X-pts[j].X, pts[i].Z-pts[j].Z)
			if d > maxDist {
				continue
			}
			dot := tans[i][0]*tans[j][0] + tans[i][1]*tans[j][1]
			// Anti-parallel only (outbound vs inbound on same asphalt).
			// Same-direction parallels are handled by median consensus; merging those
			// ate figure-8 lobes in smoke/unit tests.
			if dot > -parallelAlignDot {
				continue // crossing, unrelated, or same-direction — keep
			}
			// Median merge into earlier sample; drop the inbound revisit.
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

func softenSharpCorners(pts []RibbonPoint, closed bool) []RibbonPoint {
	if len(pts) < 4 {
		return pts
	}
	n := len(pts)
	out := make([]RibbonPoint, 0, n+8)
	for i := 0; i < n; i++ {
		if !closed && (i == 0 || i == n-1) {
			out = append(out, pts[i])
			continue
		}
		prev := pts[(i-1+n)%n]
		cur := pts[i]
		next := pts[(i+1)%n]
		ax, az := cur.X-prev.X, cur.Z-prev.Z
		bx, bz := next.X-cur.X, next.Z-cur.Z
		la, lb := math.Hypot(ax, az), math.Hypot(bx, bz)
		if la < 1e-9 || lb < 1e-9 {
			out = append(out, cur)
			continue
		}
		dot := (ax*bx + az*bz) / (la * lb)
		// Sharp kink / junction step — insert bevel points instead of a spike.
		if dot < -0.15 {
			out = append(out,
				RibbonPoint{X: 0.65*prev.X + 0.35*cur.X, Y: 0.65*prev.Y + 0.35*cur.Y, Z: 0.65*prev.Z + 0.35*cur.Z},
				RibbonPoint{X: 0.35*cur.X + 0.65*next.X, Y: 0.35*cur.Y + 0.65*next.Y, Z: 0.35*cur.Z + 0.65*next.Z},
			)
			continue
		}
		out = append(out, cur)
	}
	return out
}

func meanNearestDist(a, b []RibbonPoint) float64 {
	if len(a) == 0 || len(b) == 0 {
		return math.MaxFloat64
	}
	sum := 0.0
	step := 1
	if len(b) > 48 {
		step = len(b) / 48
	}
	n := 0
	for i := 0; i < len(b); i += step {
		sum += nearestPriorDist(a, b[i].X, b[i].Z)
		n++
	}
	if n == 0 {
		return math.MaxFloat64
	}
	return sum / float64(n)
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// preferTrailQualitySpine: if the longest usable journeys already trace the track
// (trail look), densify/replace a coarse graph spine with that polyline consensus.
func preferTrailQualitySpine(spine []RibbonPoint, journeys []*Journey) []RibbonPoint {
	if len(spine) < graphMinSection || len(journeys) == 0 {
		return spine
	}
	best := (*Journey)(nil)
	bestLen := 0.0
	for _, j := range journeys {
		if j == nil {
			continue
		}
		pts := decimateJourneySamples(j.Samples, journeyMinStep*0.9)
		l := journeyLength(pts)
		if l > bestLen {
			bestLen = l
			best = j
		}
	}
	if best == nil || bestLen < graphCellSize*12 {
		return spine
	}
	trail := journeyRibbon(best)
	if len(trail) < graphMinSection {
		return spine
	}
	// Only adopt when the trail already sits on the graph spine corridor.
	if meanNearestDist(spine, trail) > corridorAbsorbDist*0.55 {
		return spine
	}
	if pathSpanXZ(trail) < pathSpanXZ(spine)*0.85 {
		return spine
	}
	// Merge: denser trail scaffold, then pull toward spine where they agree.
	out := resamplePolyline(trail, minInt(len(trail), consensusBins))
	for i := range out {
		np, d := nearestPriorOnSegment(spine, out[i].X, out[i].Z)
		if d < priorActivateR {
			w := 0.22 * (1 - d/priorActivateR)
			out[i] = RibbonPoint{
				X: out[i].X*(1-w) + np.X*w,
				Y: out[i].Y*(1-w) + np.Y*w,
				Z: out[i].Z*(1-w) + np.Z*w,
			}
		}
	}
	return softSmoothOpen(out, 1)
}

func filterUsableJourneys(journeys []*Journey) []*Journey {
	out := make([]*Journey, 0, len(journeys))
	for _, j := range journeys {
		if j == nil || len(j.Samples) < 4 {
			continue
		}
		pts := decimateJourneySamples(j.Samples, journeyMinStep)
		if len(pts) < 4 {
			continue
		}
		if journeyLength(pts) < graphCellSize*8 {
			continue
		}
		out = append(out, j)
	}
	return out
}

func journeyLength(samples []JourneySample) float64 {
	if len(samples) < 2 {
		return 0
	}
	sum := 0.0
	for i := 1; i < len(samples); i++ {
		sum += math.Hypot(samples[i].X-samples[i-1].X, samples[i].Z-samples[i-1].Z)
	}
	return sum
}

func journeyEdgeGraph(journeys []*Journey) (map[cellKey]*gNode, map[cellKey][]gEdge) {
	nodes := map[cellKey]*gNode{}
	adj := map[cellKey][]gEdge{}
	add := func(a, b RibbonPoint) {
		ka, kb := graphKey(a.X, a.Z), graphKey(b.X, b.Z)
		if ka == kb {
			return
		}
		reinforceNode(nodes, ka, a)
		reinforceNode(nodes, kb, b)
		edges := adj[ka]
		for i := range edges {
			if edges[i].To == kb {
				edges[i].Weight++
				adj[ka] = edges
				return
			}
		}
		adj[ka] = append(edges, gEdge{To: kb, Weight: 1})
	}
	for _, j := range journeys {
		pts := decimateJourneySamples(j.Samples, journeyMinStep)
		for i := 0; i < len(pts)-1; i++ {
			add(
				RibbonPoint{X: pts[i].X, Y: pts[i].Y, Z: pts[i].Z},
				RibbonPoint{X: pts[i+1].X, Y: pts[i+1].Y, Z: pts[i+1].Z},
			)
		}
	}
	return nodes, adj
}

func reinforceNode(nodes map[cellKey]*gNode, k cellKey, p RibbonPoint) {
	n := nodes[k]
	if n == nil {
		nodes[k] = &gNode{X: p.X, Y: p.Y, Z: p.Z, Hits: 1}
		return
	}
	w := float64(n.Hits)
	n.X = (n.X*w + p.X) / (w + 1)
	n.Y = (n.Y*w + p.Y) / (w + 1)
	n.Z = (n.Z*w + p.Z) / (w + 1)
	n.Hits++
}

// extractMainSpine: one heaviest walk/cycle — do not peel the graph into many overlapping sections.
func extractMainSpine(nodes map[cellKey]*gNode, adj map[cellKey][]gEdge) []RibbonPoint {
	if len(adj) == 0 {
		return nil
	}
	starts := spineStartCandidates(nodes, adj)
	bestKeys := []cellKey{}
	for _, start := range starts {
		for _, cycle := range []bool{true, false} {
			pathKeys := walkHeaviest(adj, start, cycle)
			if len(pathKeys) > len(bestKeys) {
				bestKeys = pathKeys
			}
		}
	}
	out := make([]RibbonPoint, 0, len(bestKeys))
	for _, k := range bestKeys {
		if n := nodes[k]; n != nil {
			out = append(out, RibbonPoint{X: n.X, Y: n.Y, Z: n.Z})
		}
	}
	return out
}

// spineStartCandidates: heaviest node + open-path sources (fewest ins, has outs).
func spineStartCandidates(nodes map[cellKey]*gNode, adj map[cellKey][]gEdge) []cellKey {
	inDeg := map[cellKey]int{}
	for _, edges := range adj {
		for _, e := range edges {
			inDeg[e.To]++
		}
	}
	seen := map[cellKey]bool{}
	var out []cellKey
	add := func(k cellKey) {
		if seen[k] || len(adj[k]) == 0 {
			return
		}
		seen[k] = true
		out = append(out, k)
	}
	add(heaviestNode(nodes, adj))
	// Prefer sources / endpoints so open arcs aren't walked from the tip backward one step.
	type ranked struct {
		k     cellKey
		score int
	}
	var ends []ranked
	for k, edges := range adj {
		if len(edges) == 0 {
			continue
		}
		score := len(edges)*10 - inDeg[k]
		if n := nodes[k]; n != nil {
			score += n.Hits
		}
		ends = append(ends, ranked{k, score})
	}
	for i := 0; i < len(ends); i++ {
		for j := i + 1; j < len(ends); j++ {
			if ends[j].score > ends[i].score || (ends[j].score == ends[i].score && cellKeyLess(ends[j].k, ends[i].k)) {
				ends[i], ends[j] = ends[j], ends[i]
			}
		}
	}
	for i := 0; i < len(ends) && i < 6; i++ {
		add(ends[i].k)
	}
	return out
}

func cellKeyLess(a, b cellKey) bool {
	if a.CX != b.CX {
		return a.CX < b.CX
	}
	return a.CZ < b.CZ
}

func heaviestNode(nodes map[cellKey]*gNode, adj map[cellKey][]gEdge) cellKey {
	best := cellKey{}
	bestScore := -1
	have := false
	for k, edges := range adj {
		score := 0
		if n := nodes[k]; n != nil {
			score += n.Hits
		}
		for _, e := range edges {
			score += e.Weight
		}
		if !have || score > bestScore || (score == bestScore && cellKeyLess(k, best)) {
			bestScore = score
			best = k
			have = true
		}
	}
	return best
}

func walkHeaviest(adj map[cellKey][]gEdge, start cellKey, preferCycle bool) []cellKey {
	cur := start
	visited := map[[2]cellKey]bool{}
	path := []cellKey{start}
	for step := 0; step < graphMaxWalk; step++ {
		edges := adj[cur]
		bestTo := cellKey{}
		bestW := 0
		found := false
		for _, e := range edges {
			if e.Weight < 1 {
				continue
			}
			ek := [2]cellKey{cur, e.To}
			if visited[ek] {
				continue
			}
			if !found || e.Weight > bestW || (e.Weight == bestW && cellKeyLess(e.To, bestTo)) {
				bestW = e.Weight
				bestTo = e.To
				found = true
			}
		}
		if !found {
			break
		}
		visited[[2]cellKey{cur, bestTo}] = true
		path = append(path, bestTo)
		cur = bestTo
		if preferCycle && cur == start && len(path) >= graphMinSection {
			return path
		}
	}
	return path
}

func refineConsensus(spine []RibbonPoint, journeys []*Journey, sessions int) ([]RibbonPoint, float64, bool, int) {
	spine = softSmoothOpen(removeSpikes(spine, false), 1)
	if len(spine) < 3 {
		return nil, 0, false, 0
	}
	resampled := resamplePolyline(spine, consensusBins)
	if len(resampled) < 3 {
		return nil, 0, false, 0
	}

	type binAcc struct {
		xs, zs, ys []float64
		lats       []float64
		n          int
	}
	bins := make([]binAcc, len(resampled))
	hits := 0

	for _, j := range journeys {
		pts := decimateJourneySamples(j.Samples, journeyMinStep*0.85)
		for _, s := range pts {
			idx, lat, ok := projectToPolyline(resampled, s.X, s.Z)
			if !ok {
				continue
			}
			// Elevation gate: overpass / stacked routes don't smear into this layer.
			if math.Abs(s.Y-resampled[idx].Y) >= elevSepMetres {
				continue
			}
			bins[idx].xs = append(bins[idx].xs, s.X)
			bins[idx].zs = append(bins[idx].zs, s.Z)
			bins[idx].ys = append(bins[idx].ys, s.Y)
			bins[idx].lats = append(bins[idx].lats, lat)
			bins[idx].n++
			hits++
		}
	}

	center := make([]RibbonPoint, 0, len(resampled))
	allAbsLat := make([]float64, 0, hits)
	for i := range bins {
		if bins[i].n == 0 {
			center = append(center, resampled[i])
			continue
		}
		center = append(center, RibbonPoint{
			X: medianFloat(bins[i].xs),
			Y: medianFloat(bins[i].ys),
			Z: medianFloat(bins[i].zs),
		})
		for _, lat := range bins[i].lats {
			allAbsLat = append(allAbsLat, math.Abs(lat))
		}
	}
	// Trail-quality: light smooth, keep density close to journey polylines.
	center = softSmoothOpen(removeSpikes(center, false), 1)
	center = decimateRibbon(center, 2.2)

	width := ribbonWidthWorld(sessions)
	if len(allAbsLat) >= 8 {
		// Cover the trail envelope (cars sit on asphalt) — not a skinny centre stripe.
		p := percentileFloat(allAbsLat, 0.82)
		w := p * 2.45
		if w < minLateralWidth {
			w = minLateralWidth
		}
		if w > maxLateralWidth {
			w = maxLateralWidth
		}
		width = w
	}

	closed := false
	if len(center) >= 24 {
		d := math.Hypot(center[0].X-center[len(center)-1].X, center[0].Z-center[len(center)-1].Z)
		med := medianPolylineStep(center)
		if d <= med*2.2 && d <= graphCellSize*3 {
			closed = true
			center = finishCenterline(center, true)
		} else {
			center = finishCenterline(center, false)
		}
	} else {
		center = finishCenterline(center, false)
	}
	if hits < 1 {
		hits = len(center)
	}
	return center, width, closed, hits
}

func extractLeftoverFar(nodes map[cellKey]*gNode, adj map[cellKey][]gEdge, main []RibbonPoint) [][]RibbonPoint {
	// Wide cover + skip near corridors → only true alternate routes emit.
	return extractLeftoverCandidates(nodes, adj, main, 3, true)
}

func extractLeftoverCandidates(
	nodes map[cellKey]*gNode,
	adj map[cellKey][]gEdge,
	main []RibbonPoint,
	coverRadius int,
	skipNear bool,
) [][]RibbonPoint {
	// Spatial corridor cover (not just cell radius) so main-oval fringe stubs
	// don't steal leftover walks from true far components.
	nearDist := float64(coverRadius+1) * graphCellSize
	if skipNear {
		nearDist = corridorAbsorbDist
	}
	if nearDist < graphCellSize {
		nearDist = graphCellSize
	}
	nodeNear := func(k cellKey) bool {
		n := nodes[k]
		if n == nil {
			return false
		}
		return nearestPriorDist(main, n.X, n.Z) < nearDist
	}
	remain := map[cellKey]map[cellKey]int{}
	for from, edges := range adj {
		if nodeNear(from) {
			continue
		}
		m := map[cellKey]int{}
		for _, e := range edges {
			if nodeNear(e.To) || e.Weight < 1 {
				continue
			}
			m[e.To] = e.Weight
		}
		if len(m) > 0 {
			remain[from] = m
		}
	}
	var out [][]RibbonPoint
	for try := 0; try < 6; try++ {
		start, ok := pickWalkStart(remain, nodes)
		if !ok {
			break
		}
		path, _, _ := walkSection(remain, nodes, start)
		if len(path) < graphMinSection {
			// Drop exhausted stub so we can reach far components.
			delete(remain, start)
			continue
		}
		if skipNear && meanNearestDist(main, path) < corridorAbsorbDist {
			continue
		}
		out = append(out, path)
	}
	return out
}

func resamplePolyline(pts []RibbonPoint, n int) []RibbonPoint {
	if len(pts) < 2 || n < 2 {
		return pts
	}
	total := polylineLength(pts)
	if total < 1 {
		return pts
	}
	out := make([]RibbonPoint, 0, n)
	out = append(out, pts[0])
	for i := 1; i < n-1; i++ {
		target := total * float64(i) / float64(n-1)
		out = append(out, pointAtArcLength(pts, target))
	}
	out = append(out, pts[len(pts)-1])
	return out
}

func pointAtArcLength(pts []RibbonPoint, target float64) RibbonPoint {
	if len(pts) == 0 {
		return RibbonPoint{}
	}
	if target <= 0 {
		return pts[0]
	}
	acc := 0.0
	for i := 0; i < len(pts)-1; i++ {
		a, b := pts[i], pts[i+1]
		seg := math.Hypot(b.X-a.X, b.Z-a.Z)
		if acc+seg >= target {
			t := 0.0
			if seg > 1e-9 {
				t = (target - acc) / seg
			}
			return RibbonPoint{
				X: a.X*(1-t) + b.X*t,
				Y: a.Y*(1-t) + b.Y*t,
				Z: a.Z*(1-t) + b.Z*t,
			}
		}
		acc += seg
	}
	return pts[len(pts)-1]
}

func projectToPolyline(pts []RibbonPoint, x, z float64) (idx int, lateral float64, ok bool) {
	if len(pts) < 2 {
		return 0, 0, false
	}
	bestD := math.MaxFloat64
	bestI := 0
	bestLat := 0.0
	cum := 0.0
	bestCum := 0.0
	segStarts := make([]float64, len(pts))
	for i := 0; i < len(pts)-1; i++ {
		segStarts[i] = cum
		a, b := pts[i], pts[i+1]
		dx, dz := b.X-a.X, b.Z-a.Z
		len2 := dx*dx + dz*dz
		t := 0.0
		if len2 > 1e-9 {
			t = ((x-a.X)*dx + (z-a.Z)*dz) / len2
			if t < 0 {
				t = 0
			} else if t > 1 {
				t = 1
			}
		}
		px, pz := a.X+t*dx, a.Z+t*dz
		d := math.Hypot(x-px, z-pz)
		// signed lateral via cross product
		lat := 0.0
		if len2 > 1e-9 {
			lat = ((x-a.X)*(-dz) + (z-a.Z)*dx) / math.Sqrt(len2)
		}
		if d < bestD {
			bestD = d
			bestI = i
			bestLat = lat
			bestCum = segStarts[i] + t*math.Sqrt(len2)
		}
		cum += math.Hypot(dx, dz)
	}
	if bestD > parallelHausdorff*1.5 {
		return 0, 0, false
	}
	// Map arc position to resampled index.
	total := cum
	if total < 1e-9 {
		return 0, bestLat, true
	}
	idx = int((bestCum / total) * float64(len(pts)-1))
	if idx < 0 {
		idx = 0
	}
	if idx >= len(pts) {
		idx = len(pts) - 1
	}
	_ = bestI
	return idx, bestLat, true
}

func hausdorffApprox(a, b []RibbonPoint) float64 {
	if len(a) == 0 || len(b) == 0 {
		return math.MaxFloat64
	}
	maxAB := 0.0
	step := 1
	if len(a) > 40 {
		step = len(a) / 40
	}
	for i := 0; i < len(a); i += step {
		d := nearestPriorDist(b, a[i].X, a[i].Z)
		if d > maxAB {
			maxAB = d
		}
	}
	maxBA := 0.0
	if len(b) > 40 {
		step = len(b) / 40
	} else {
		step = 1
	}
	for i := 0; i < len(b); i += step {
		d := nearestPriorDist(a, b[i].X, b[i].Z)
		if d > maxBA {
			maxBA = d
		}
	}
	if maxAB > maxBA {
		return maxAB
	}
	return maxBA
}

func medianFloat(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	c := append([]float64(nil), v...)
	for i := 1; i < len(c); i++ {
		x := c[i]
		j := i
		for j > 0 && c[j-1] > x {
			c[j] = c[j-1]
			j--
		}
		c[j] = x
	}
	return c[len(c)/2]
}

func percentileFloat(v []float64, p float64) float64 {
	if len(v) == 0 {
		return 0
	}
	c := append([]float64(nil), v...)
	for i := 1; i < len(c); i++ {
		x := c[i]
		j := i
		for j > 0 && c[j-1] > x {
			c[j] = c[j-1]
			j--
		}
		c[j] = x
	}
	if p < 0 {
		p = 0
	}
	if p > 1 {
		p = 1
	}
	i := int(p * float64(len(c)-1))
	return c[i]
}
